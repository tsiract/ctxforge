package rag

import "testing"

func TestQuotaStatusCloudflareUsesNeuronsAndBlocksAtGuard(t *testing.T) {
	stat := UsageStat{Provider: ProviderCloudflare, Day: "2026-01-01", Neurons: 9600, Requests: 250, Source: "cloudflare-analytics"}
	st := QuotaStatusFor(ProviderCloudflare, stat, 0)
	if st.Unit != "neurons" {
		t.Fatalf("unit = %q, want neurons", st.Unit)
	}
	if st.Limit != CloudflareDefaultDailyNeurons {
		t.Fatalf("limit = %v, want %v", st.Limit, float64(CloudflareDefaultDailyNeurons))
	}
	// 9600/10000 = 0.96 >= 0.95, so the guard fires.
	if !st.Blocked {
		t.Fatalf("expected blocked at %.1f%%", st.Fraction*100)
	}
	err := st.Guard()
	if err == nil {
		t.Fatalf("Guard() = nil, want a QuotaError")
	}
	if _, ok := err.(*QuotaError); !ok {
		t.Fatalf("Guard() error = %T, want *QuotaError", err)
	}
}

func TestQuotaStatusCloudflareRemainsOpenBelowGuard(t *testing.T) {
	stat := UsageStat{Provider: ProviderCloudflare, Neurons: 4224, Source: "cloudflare-analytics"}
	st := QuotaStatusFor(ProviderCloudflare, stat, 0)
	if st.Blocked {
		t.Fatalf("expected not blocked at %.1f%%", st.Fraction*100)
	}
	if st.Remaining != 5776 {
		t.Fatalf("remaining = %v, want 5776", st.Remaining)
	}
	if st.Guard() != nil {
		t.Fatalf("Guard() must be nil below the threshold")
	}
}

func TestQuotaStatusRequestsUseConfiguredLimit(t *testing.T) {
	stat := UsageStat{Provider: ProviderGemini, Requests: 95, Source: "local-ledger"}
	st := QuotaStatusFor(ProviderGemini, stat, 100)
	if st.Unit != "requests" {
		t.Fatalf("unit = %q, want requests", st.Unit)
	}
	if !st.Blocked {
		t.Fatalf("expected blocked at 95%% of a 100-request cap")
	}
}

func TestQuotaStatusNoCapNeverBlocks(t *testing.T) {
	stat := UsageStat{Provider: ProviderOllama, Requests: 100000, Source: "local-ledger"}
	st := QuotaStatusFor(ProviderOllama, stat, 0)
	if st.Limit != 0 || st.Blocked || st.Guard() != nil {
		t.Fatalf("an uncapped provider must never block: %+v", st)
	}
}
