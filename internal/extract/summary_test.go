package extract

import (
	"strings"
	"testing"
)

func TestSummaryListsPurposeAndCounts(t *testing.T) {
	f := Facts{
		Root:      "/x",
		Purpose:   Purpose{Kind: "web-application", Confidence: "high", Reasons: []string{"manage.py found"}},
		Languages: []Count{{Name: "PHP", Count: 2}},
		Platforms: []Platform{{ID: "laravel", Kind: "web-application", Confidence: "high"}},
		Topics:    []Topic{{Topic: "routes-or-endpoints", Hits: 3}},
		Totals:    Totals{Files: 4, Bytes: 128},
	}
	s := Summary(f)
	for _, want := range []string{
		"root: /x",
		"purpose: web-application (high confidence)",
		"manage.py found",
		"PHP (2)",
		"laravel (web-application, high)",
		"routes-or-endpoints (3)",
		"files scanned: 4, bytes: 128",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("Summary missing %q\n%s", want, s)
		}
	}
}

func TestSummaryMarksEmptyAndTruncated(t *testing.T) {
	s := Summary(Facts{Purpose: Purpose{Kind: "unknown", Confidence: "low", Reasons: []string{}}, Totals: Totals{Truncated: true}})
	if !strings.Contains(s, "languages: none") {
		t.Errorf("expected empty languages to render as none\n%s", s)
	}
	if !strings.Contains(s, "(truncated)") {
		t.Errorf("expected a truncation marker\n%s", s)
	}
}

func TestCompareReportsAddedAndRemoved(t *testing.T) {
	prev := Facts{
		Root:      "/a",
		Languages: []Count{{Name: "PHP", Count: 3}},
		Platforms: []Platform{{ID: "laravel"}},
		Documents: []string{"README.md"},
	}
	curr := Facts{
		Root:      "/b",
		Languages: []Count{{Name: "TypeScript", Count: 5}, {Name: "PHP", Count: 2}},
		Platforms: []Platform{{ID: "laravel"}, {ID: "svelte"}},
		Documents: []string{"README.md", "docs/guide.md"},
	}
	d := Compare(prev, curr)
	if d.PrevRoot != "/a" || d.CurrRoot != "/b" {
		t.Errorf("unexpected roots: %+v", d)
	}
	byField := map[string]Change{}
	for _, c := range d.Changes {
		byField[c.Field] = c
	}
	if c, ok := byField["languages"]; !ok || len(c.Added) != 1 || c.Added[0] != "TypeScript" || len(c.Removed) != 0 {
		t.Errorf("languages change = %+v", byField["languages"])
	}
	if c, ok := byField["platforms"]; !ok || len(c.Added) != 1 || c.Added[0] != "svelte" {
		t.Errorf("platforms change = %+v", byField["platforms"])
	}
	if c, ok := byField["documents"]; !ok || len(c.Added) != 1 || c.Added[0] != "docs/guide.md" {
		t.Errorf("documents change = %+v", byField["documents"])
	}
	// A language present in both snapshots must not be reported.
	if c := byField["languages"]; len(c.Removed) != 0 {
		t.Errorf("PHP is in both snapshots and must not be reported as removed: %+v", c)
	}
}

func TestCompareAndRenderNoChanges(t *testing.T) {
	f := Facts{Root: "/a", Languages: []Count{{Name: "Go", Count: 1}}}
	d := Compare(f, f)
	if len(d.Changes) != 0 {
		t.Fatalf("identical snapshots must have no changes, got %+v", d.Changes)
	}
	if out := RenderDiff(d); !strings.Contains(out, "No changes.") {
		t.Errorf("RenderDiff = %q", out)
	}
}

func TestRenderDiffShowsAddAndRemove(t *testing.T) {
	d := Compare(
		Facts{Root: "/a", Platforms: []Platform{{ID: "laravel"}}},
		Facts{Root: "/b", Platforms: []Platform{{ID: "svelte"}}},
	)
	out := RenderDiff(d)
	for _, want := range []string{"Facts diff: /a -> /b", "platforms:", "+ svelte", "- laravel"} {
		if !strings.Contains(out, want) {
			t.Errorf("RenderDiff missing %q\n%s", want, out)
		}
	}
}
