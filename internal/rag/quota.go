package rag

import "fmt"

// QuotaThreshold is the fraction of a provider's daily embedding allowance at
// which ctxforge stops spending. Leaving a little headroom means a batch cannot
// tip a shared free tier over its published cap: once a provider crosses this
// line, every further embedding call is refused with a *QuotaError instead of
// quietly spending the last of the budget.
//
// It is deliberately below 100%: the provider's own counter is eventually
// consistent, so a run that hugged the limit would overshoot it in practice.
const QuotaThreshold = 0.95

// QuotaError reports that embedding was halted because a provider has reached
// QuotaThreshold of its daily allowance. The day boundary is 00:00 UTC — the
// same boundary the providers' daily quotas and the usage ledger share.
type QuotaError struct {
	Provider string  `json:"provider"`
	Used     float64 `json:"used"`
	Limit    float64 `json:"limit"`
	Unit     string  `json:"unit"`
	Fraction float64 `json:"fraction"`
	Day      string  `json:"day"`
	Source   string  `json:"source"`
}

// Error renders the halt as one actionable line: which provider, how much of its
// allowance is gone, and when it resets.
func (e *QuotaError) Error() string {
	day := e.Day
	if day == "" {
		day = utcToday()
	}
	return fmt.Sprintf(
		"embedding halted: provider %q has reached the %.0f%% daily guard (%.1f%% used — %.0f/%.0f %s for %s, source %s); embedding stops until the allowance resets at 00:00 UTC. Do other work, or switch provider, until then",
		e.Provider, QuotaThreshold*100, e.Fraction*100, e.Used, e.Limit, e.Unit, day, e.Source)
}

// QuotaStatus is one provider's daily allowance picture. It is the shared shape
// the guard, `ctxforge rag quota` and the embeddables log all render, so the
// halt rule and the reported figure can never drift apart.
type QuotaStatus struct {
	Provider  string  `json:"provider"`
	Used      float64 `json:"used"`
	Limit     float64 `json:"limit"`
	Unit      string  `json:"unit"`
	Fraction  float64 `json:"fraction"`
	Remaining float64 `json:"remaining"`
	Day       string  `json:"day"`
	Source    string  `json:"source"`
	Blocked   bool    `json:"blocked"`
}

// QuotaStatusFor reads one provider's daily usage into its allowance picture.
//
// The metered figure is neurons for Cloudflare Workers AI when the provider's
// own analytics supplied it (the free allowance is expressed in neurons), and
// requests for every other provider and every ledger-only fallback. A provider
// with no cap (limit 0) is reported but never blocks, because ctxforge has
// nothing to measure against — it does not invent a limit.
func QuotaStatusFor(provider string, stat UsageStat, configuredRequests int) QuotaStatus {
	unit := "requests"
	limit := float64(configuredRequests)
	used := float64(stat.Requests)
	if provider == ProviderCloudflare && stat.Neurons > 0 {
		unit = "neurons"
		limit = CloudflareDefaultDailyNeurons
		used = stat.Neurons
	}
	st := QuotaStatus{
		Provider: provider,
		Used:     used,
		Limit:    limit,
		Unit:     unit,
		Day:      stat.Day,
		Source:   stat.Source,
	}
	if limit > 0 {
		st.Fraction = used / limit
		st.Remaining = limit - used
		if st.Remaining < 0 {
			st.Remaining = 0
		}
		st.Blocked = st.Fraction >= QuotaThreshold
	}
	return st
}

// Guard returns a *QuotaError when the provider is at or over the guard, and nil
// otherwise, so a caller halts a batch with `if err := st.Guard(); err != nil`.
func (s QuotaStatus) Guard() error {
	if !s.Blocked {
		return nil
	}
	return &QuotaError{
		Provider: s.Provider,
		Used:     s.Used,
		Limit:    s.Limit,
		Unit:     s.Unit,
		Fraction: s.Fraction,
		Day:      s.Day,
		Source:   s.Source,
	}
}
