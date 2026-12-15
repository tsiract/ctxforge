package externalskills

import "testing"

func TestAllOptionsAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, o := range All() {
		if o.ID == "" || o.DisplayName == "" || o.Vendor == "" || o.Purpose == "" || o.Install == "" {
			t.Errorf("option %q is missing an identity or install field: %+v", o.ID, o)
		}
		switch o.Kind {
		case KindSkill, KindMCP, KindBoth:
		default:
			t.Errorf("option %q has an unknown kind %q", o.ID, o.Kind)
		}
		if len(o.Triggers) == 0 {
			t.Errorf("option %q has no triggers", o.ID)
		}
		if len(o.Documentation) == 0 {
			t.Errorf("option %q has no documentation", o.ID)
		}
		if o.VerifiedDate == "" || o.Verification == "" {
			t.Errorf("option %q is not labelled with a verification date and note", o.ID)
		}
		if seen[o.ID] {
			t.Errorf("duplicate option id %q", o.ID)
		}
		seen[o.ID] = true
	}
}

func TestFind(t *testing.T) {
	if o, ok := Find("rea"); !ok || o.ID != "rea" {
		t.Errorf("expected to find rea, got %+v ok=%v", o, ok)
	}
	if _, ok := Find("does-not-exist"); ok {
		t.Error("expected an unknown id to miss")
	}
}

func TestSuggestMatchesBySignal(t *testing.T) {
	cases := []struct {
		name    string
		signals []string
		want    []string
	}{
		{"artifact-only", []string{"binary-artifact"}, []string{"rea"}},
		{"game-archive", []string{"game-archive"}, []string{"rea"}},
		{"xbox", []string{"xbox-series"}, []string{"rea"}},
		{"go-project", []string{"go-project"}, []string{"rust-anything", "jscpd"}},
		{"js-duplication", []string{"javascript-package"}, []string{"rust-anything", "fallow", "jscpd"}},
		{"python-project", []string{"python-project"}, []string{"rust-anything", "jscpd"}},
		{"design", []string{"figma"}, []string{"figma"}},
		{"design-topic", []string{"design-and-product-sources"}, []string{"figma"}},
		{"tracker", []string{"jira", "confluence"}, []string{"atlassian"}},
		{"github", []string{"github"}, []string{"github"}},
		{"unity-engine", []string{"unity"}, []string{"unity"}},
		{"unreal-engine", []string{"unreal"}, []string{"unreal"}},
		{"godot-engine", []string{"godot"}, []string{"godot"}},
		{"qt-app", []string{"qt"}, []string{"qt"}},
		{"front-end", []string{"front-end"}, []string{"dashboard-design", "build-admin-panel"}},
		{"svelte-ui", []string{"svelte"}, []string{"dashboard-design", "build-admin-panel"}},
		{"laravel-admin", []string{"laravel"}, []string{"build-admin-panel"}},
		{"empty", nil, nil},
		{"unrelated", []string{"web-application"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Suggest(c.signals)
			if len(got) != len(c.want) {
				t.Fatalf("expected %v, got %d matches: %+v", c.want, len(got), got)
			}
			for i, id := range c.want {
				if got[i].Option.ID != id {
					t.Errorf("position %d: expected %s, got %s", i, id, got[i].Option.ID)
				}
				if len(got[i].Evidence) == 0 {
					t.Errorf("option %s has no evidence", id)
				}
			}
		})
	}
}

func TestSuggestKeepsCatalogOrder(t *testing.T) {
	got := Suggest([]string{"github", "figma", "binary-artifact"})
	want := []string{"rea", "figma", "github"}
	if len(got) != len(want) {
		t.Fatalf("expected %d matches, got %d: %+v", len(want), len(got), got)
	}
	for i := range want {
		if got[i].Option.ID != want[i] {
			t.Errorf("position %d: expected %s, got %s", i, want[i], got[i].Option.ID)
		}
	}
}

func TestSuggestReportsMatchedEvidence(t *testing.T) {
	got := Suggest([]string{"jira", "confluence", "github"})
	if len(got) != 2 {
		t.Fatalf("expected 2 matches, got %+v", got)
	}
	if got[0].Option.ID != "atlassian" || len(got[0].Evidence) != 2 {
		t.Errorf("atlassian should match both jira and confluence, got %+v", got[0])
	}
}
