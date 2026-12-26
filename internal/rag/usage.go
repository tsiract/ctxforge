package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// Cloudflare Workers AI publishes a free allowance of 10,000 neurons per
// account per day, shared across every model, resetting at 00:00 UTC. It is the
// budget the Cloudflare usage checker measures against.
const CloudflareDefaultDailyNeurons = 10000

// CloudflareTokensPerNeuron converts inference tokens to neurons for a local
// estimate. Cloudflare bills Workers AI in neurons derived from tokens; the
// exact rate is model-specific and not published per model, so this is the
// empirical rate for the BGE text-embedding models (measured against the
// account's own analytics). It exists so the guard has a *timely* floor: the
// Analytics API is daily-granular and eventually consistent, so today's figure
// lags by minutes and cannot stop a fast batch on its own.
const CloudflareTokensPerNeuron = 112.0

// NeuronsFromTokens estimates Cloudflare neurons from a token count. It is an
// approximation used only as a lower bound alongside the provider's own figure.
func NeuronsFromTokens(tokens int64) float64 {
	if tokens <= 0 {
		return 0
	}
	return float64(tokens) / CloudflareTokensPerNeuron
}

// UsageModel is one model's slice of a provider's daily usage.
type UsageModel struct {
	Model    string  `json:"model"`
	Requests int64   `json:"requests"`
	Neurons  float64 `json:"neurons,omitempty"`
}

// UsageStat is a provider's measured usage for one UTC day. Source records where
// the number came from: "cloudflare-analytics" is the provider's own
// authoritative figure; "local-ledger" is our own count, used for the providers
// that expose no usage API.
type UsageStat struct {
	Provider string       `json:"provider"`
	Day      string       `json:"day"`
	Requests int64        `json:"requests"`
	Neurons  float64      `json:"neurons,omitempty"`
	Models   []UsageModel `json:"models,omitempty"`
	Source   string       `json:"source"`
}

// cloudflareUsageQuery reads the AI inference totals grouped by day and model.
// aiInferenceAdaptiveGroups is the Workers AI dataset; totalNeurons is the metered
// unit that the free allowance is expressed in. The date filter is inclusive and
// in UTC.
const cloudflareUsageQuery = `query Usage($account: String!, $from: String!, $to: String!) {
  viewer {
    accounts(filter: {accountTag: $account}) {
      aiInferenceAdaptiveGroups(limit: 100, filter: {date_geq: $from, date_leq: $to}, orderBy: [date_ASC]) {
        count
        sum { totalNeurons }
        dimensions { date modelId }
      }
    }
  }
}`

// CloudflareUsage reads one UTC day's Workers AI inference totals from the
// Cloudflare GraphQL Analytics API. It is the authoritative, provider-side
// counterpart to the local ledger.
//
// It needs a token with the "Account Analytics: Read" scope — distinct from the
// "Workers AI: Read" scope used for inference. Results are daily-granular and
// eventually consistent, so today's figure may lag by a few minutes.
func CloudflareUsage(ctx context.Context, baseURL, accountID, apiToken string, day time.Time) (UsageStat, error) {
	day = day.UTC()
	stats, err := CloudflareUsageRange(ctx, baseURL, accountID, apiToken, day, day)
	if err != nil {
		return UsageStat{}, err
	}
	if len(stats) == 0 {
		return UsageStat{Provider: ProviderCloudflare, Day: day.Format("2006-01-02"), Source: "cloudflare-analytics"}, nil
	}
	return stats[0], nil
}

// CloudflareUsageRange reads inference totals for the inclusive UTC day range
// [from, to], one UsageStat per day that recorded any usage.
func CloudflareUsageRange(ctx context.Context, baseURL, accountID, apiToken string, from, to time.Time) ([]UsageStat, error) {
	baseURL = orDefault(baseURL, cloudflareDefaultURL)
	if accountID == "" {
		return nil, fmt.Errorf("cloudflare usage: missing account id (set CTXFORGE_CF_ACCOUNT_ID)")
	}
	if apiToken == "" {
		return nil, fmt.Errorf("cloudflare usage: missing API token (set CTXFORGE_EMBED_API_KEY or CLOUDFLARE_API_TOKEN)")
	}
	payload := map[string]any{
		"query": cloudflareUsageQuery,
		"variables": map[string]any{
			"account": accountID,
			"from":    from.UTC().Format("2006-01-02"),
			"to":      to.UTC().Format("2006-01-02"),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, baseURL+"/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloudflare usage: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEmbedResponse))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloudflare usage: %s: %s", resp.Status, truncate(string(data), 300))
	}
	var res struct {
		Data struct {
			Viewer struct {
				Accounts []struct {
					Groups []struct {
						Count int `json:"count"`
						Sum   struct {
							TotalNeurons float64 `json:"totalNeurons"`
						} `json:"sum"`
						Dimensions struct {
							Date    string `json:"date"`
							ModelID string `json:"modelId"`
						} `json:"dimensions"`
					} `json:"aiInferenceAdaptiveGroups"`
				} `json:"accounts"`
			} `json:"viewer"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("cloudflare usage: %w", err)
	}
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("cloudflare usage: %s", res.Errors[0].Message)
	}
	if len(res.Data.Viewer.Accounts) == 0 {
		return nil, fmt.Errorf("cloudflare usage: account %s not visible to this token (needs Account Analytics: Read)", accountID)
	}
	byDay := map[string]*UsageStat{}
	var order []string
	for _, acc := range res.Data.Viewer.Accounts {
		for _, g := range acc.Groups {
			day := g.Dimensions.Date
			if day == "" {
				continue
			}
			st, ok := byDay[day]
			if !ok {
				st = &UsageStat{Provider: ProviderCloudflare, Day: day, Source: "cloudflare-analytics"}
				byDay[day] = st
				order = append(order, day)
			}
			st.Requests += int64(g.Count)
			st.Neurons += g.Sum.TotalNeurons
			st.Models = append(st.Models, UsageModel{
				Model:    g.Dimensions.ModelID,
				Requests: int64(g.Count),
				Neurons:  g.Sum.TotalNeurons,
			})
		}
	}
	sort.Strings(order)
	out := make([]UsageStat, 0, len(order))
	for _, day := range order {
		st := byDay[day]
		sort.Slice(st.Models, func(i, j int) bool { return st.Models[i].Neurons > st.Models[j].Neurons })
		out = append(out, *st)
	}
	return out, nil
}

// truncate shortens a string for an error message.
func truncate(s string, n int) string {
	s = string(bytes.TrimSpace([]byte(s)))
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// orDefault returns v, or def when v is blank.
func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
