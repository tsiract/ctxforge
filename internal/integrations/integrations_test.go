package integrations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplatesStable(t *testing.T) {
	got := Templates()
	if len(got) != len(specs) {
		t.Fatalf("templates = %d, want %d", len(got), len(specs))
	}
	for i, t2 := range got {
		if t2.Host != Host || t2.File == "" || t2.Trigger == "" || t2.Command == "" {
			t.Fatalf("template %d incomplete: %+v", i, t2)
		}
	}
}

func TestContentIsValidJSONAndFindWorks(t *testing.T) {
	for _, s := range specs {
		data, err := Content(s.name)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s is not valid JSON: %v", s.name, err)
		}
		if _, ok := Find(s.name); !ok {
			t.Fatalf("Find(%q) failed", s.name)
		}
	}
	if _, err := Content("missing"); err == nil {
		t.Fatal("expected error for unknown template")
	}
}

func TestPlanDoesNotWrite(t *testing.T) {
	root := t.TempDir()
	results, err := Plan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(specs) {
		t.Fatalf("plan results = %d, want %d", len(results), len(specs))
	}
	if _, err := os.Stat(Dir(root)); !os.IsNotExist(err) {
		t.Fatal("plan must not create files")
	}
}

func TestInstallCreatesFilesAndSecondInstallPreserves(t *testing.T) {
	root := t.TempDir()
	results, err := Install(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(specs) {
		t.Fatalf("results = %d, want %d", len(results), len(specs))
	}
	for _, r := range results {
		if r.Status != "created" {
			t.Fatalf("%s status = %q, want created", r.Name, r.Status)
		}
		if _, err := os.Stat(r.Path); err != nil {
			t.Fatalf("%s not written: %v", r.Name, err)
		}
	}

	// A user edit must survive a re-install.
	edited := filepath.Join(Dir(root), "search.workflow.json")
	if err := os.WriteFile(edited, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	results, err = Install(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Path == edited && r.Status != "already present (left unchanged)" {
			t.Fatalf("edited file status = %q", r.Status)
		}
	}
	data, _ := os.ReadFile(edited)
	if string(data) != "{}\n" {
		t.Fatalf("edited file was overwritten: %q", data)
	}
}

func TestInstallSelectedAndUnknown(t *testing.T) {
	root := t.TempDir()
	results, err := Install(root, []string{"search", "extract"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	if _, err := Install(root, []string{"nope"}); err == nil {
		t.Fatal("expected error for unknown template name")
	}
}
