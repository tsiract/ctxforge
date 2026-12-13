package freshness

import (
	"testing"

	"github.com/tsiract/ctxforge/internal/repository"
)

func TestCompare(t *testing.T) {
	a := repository.Inventory{SchemaVersion: 1, Classification: "observed", Files: []repository.File{{Path: "delete", Kind: "file", SHA256: "1"}, {Path: "edit", Kind: "file", SHA256: "1"}}}
	b := repository.Inventory{Files: []repository.File{{Path: "edit", Kind: "file", SHA256: "2"}, {Path: "new", Kind: "file", SHA256: "3"}}}
	r, err := Compare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Fresh || len(r.Changes) != 3 || r.Changes[0].Kind != "deleted" || r.Changes[1].Kind != "modified" || r.Changes[2].Kind != "added" {
		t.Fatalf("%+v", r)
	}
}

func TestCompareRejectsInvalid(t *testing.T) {
	a := repository.Inventory{SchemaVersion: 1, Classification: "observed", Files: []repository.File{{Path: "a"}, {Path: "a"}}}
	if _, err := Compare(a, repository.Inventory{}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Compare(repository.Inventory{}, repository.Inventory{}); err == nil {
		t.Fatal("expected error")
	}
}
