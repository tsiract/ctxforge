package registry

import (
	"strings"
	"testing"
)

func TestAllNonEmpty(t *testing.T) {
	all := All()
	if len(all) == 0 {
		t.Fatal("All() returned no targets")
	}
	seen := map[string]bool{}
	for _, tgt := range all {
		if tgt.ID == "" {
			t.Errorf("target has an empty ID: %+v", tgt)
		}
		if seen[tgt.ID] {
			t.Errorf("duplicate target ID %q", tgt.ID)
		}
		seen[tgt.ID] = true
		if tgt.DisplayName == "" {
			t.Errorf("%s has an empty DisplayName", tgt.ID)
		}
		if tgt.ProjectDirectory == "" {
			t.Errorf("%s has an empty ProjectDirectory", tgt.ID)
		}
		if tgt.Format == "" {
			t.Errorf("%s has an empty Format", tgt.ID)
		}
		if tgt.RegistryVersion != 1 {
			t.Errorf("%s RegistryVersion = %d, want 1", tgt.ID, tgt.RegistryVersion)
		}
		if tgt.VerifiedDate == "" {
			t.Errorf("%s has an empty VerifiedDate", tgt.ID)
		}
		if len(tgt.Capabilities) == 0 {
			t.Errorf("%s has no Capabilities", tgt.ID)
		}
	}
}

func TestFindKnownTargets(t *testing.T) {
	for _, id := range []string{"claude", "copilot", "cursor"} {
		tgt, ok := Find(id)
		if !ok {
			t.Errorf("Find(%q) reported not found", id)
			continue
		}
		if tgt.ID != id {
			t.Errorf("Find(%q).ID = %q", id, tgt.ID)
		}
	}
}

func TestFindUnknownTarget(t *testing.T) {
	if tgt, ok := Find("nonexistent"); ok {
		t.Fatalf("Find(nonexistent) = %+v, want not found", tgt)
	}
}

func TestCapabilitiesHaveSkills(t *testing.T) {
	for _, tgt := range All() {
		cap, ok := tgt.Capabilities["skills"]
		if !ok {
			t.Errorf("%s has no skills capability", tgt.ID)
			continue
		}
		if strings.TrimSpace(cap) == "" {
			t.Errorf("%s has an empty skills capability", tgt.ID)
		}
	}
}
