package integrations

import "testing"

// TestCatalogIsSortedAndComplete checks the catalog is stable (category then
// name) and that every entry is fully described, so the UI never shows a blank
// row and two runs produce the same order.
func TestCatalogIsSortedAndComplete(t *testing.T) {
	got := Catalog()
	if len(got) != len(catalog) {
		t.Fatalf("catalog = %d nodes, want %d", len(got), len(catalog))
	}
	for i, n := range got {
		if n.ID == "" || n.Name == "" || n.Category == "" || n.Docs == "" {
			t.Fatalf("node %d incomplete: %+v", i, n)
		}
		// A nil Params marshals to JSON null; the UI reads it as a list, so it
		// must always be a non-nil slice (Code legitimately declares none).
		if n.Params == nil {
			t.Fatalf("node %s has nil Params; want an empty slice so JSON is []", n.ID)
		}
		for j, p := range n.Params {
			if p.Key == "" || p.Label == "" || p.Type == "" {
				t.Fatalf("node %s param %d incomplete: %+v", n.ID, j, p)
			}
		}
		if i == 0 {
			continue
		}
		prev := got[i-1]
		if n.Category < prev.Category || (n.Category == prev.Category && n.Name < prev.Name) {
			t.Fatalf("catalog not sorted at %d: %+v before %+v", i, prev, n)
		}
	}

	// Catalog returns a copy: mutating the result must not corrupt the source.
	got[0].Name = "mutated"
	if Catalog()[0].Name == "mutated" {
		t.Fatal("Catalog must return a copy")
	}
}

// TestPreCreatedServicesHaveParams checks the ten services the product
// pre-creates each declare their own typed parameters instead of free-form rows.
func TestPreCreatedServicesHaveParams(t *testing.T) {
	for _, id := range []string{
		"jira-software", "confluence", "trello", "google-drive", "notion",
		"asana", "postgres", "mysql", "mongodb", "dropbox",
	} {
		n, ok := NodeByID(id)
		if !ok {
			t.Fatalf("pre-created service %q is missing from the catalog", id)
		}
		if len(n.Params) == 0 {
			t.Fatalf("pre-created service %q declares no parameters", id)
		}
	}
}

func TestNodeByID(t *testing.T) {
	if n, ok := NodeByID("slack"); !ok || n.Name != "Slack" {
		t.Fatalf("NodeByID(slack) = %+v, %v", n, ok)
	}
	if _, ok := NodeByID("not-a-node"); ok {
		t.Fatal("NodeByID should reject an unknown id")
	}
}

// TestAddInstanceRoundTrip covers add → edit (one config per node, AddedAt
// kept, workflow id derived) → toggle → remove, and that an unknown node is
// refused before anything is written.
func TestAddInstanceRoundTrip(t *testing.T) {
	root := t.TempDir()

	// A missing registry loads as an empty one.
	reg, err := LoadRegistry(root)
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}
	if reg.Host != Host || len(reg.Instances) != 0 {
		t.Fatalf("empty registry = %+v", reg)
	}

	// An unknown node is refused.
	if _, err := AddInstance(root, Instance{Node: "not-real"}); err == nil {
		t.Fatal("AddInstance should reject an unknown node")
	}

	// Enable: the id and workflow id are derived from the node, the timestamp
	// is stamped, and the enabled flag is preserved.
	reg, err = AddInstance(root, Instance{Node: "slack", Enabled: true, Params: map[string]string{"channel": "#ops"}})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if len(reg.Instances) != 1 {
		t.Fatalf("instances = %d, want 1", len(reg.Instances))
	}
	added := reg.Instances[0]
	if added.ID != "slack" || added.WorkflowID != "ctxforge-slack" || !added.Enabled || added.Params["channel"] != "#ops" {
		t.Fatalf("unexpected instance: %+v", added)
	}
	if added.AddedAt == "" {
		t.Fatal("AddedAt should be stamped on add")
	}

	// Editing the same node updates it in place: one config per node, AddedAt
	// preserved.
	reg, err = AddInstance(root, Instance{Node: "slack", Enabled: true, Params: map[string]string{"channel": "#general"}})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if len(reg.Instances) != 1 {
		t.Fatalf("instances after edit = %d, want 1", len(reg.Instances))
	}
	if reg.Instances[0].Params["channel"] != "#general" || reg.Instances[0].AddedAt != added.AddedAt {
		t.Fatalf("edit did not update in place: %+v", reg.Instances[0])
	}

	// Toggling keeps the parameters and only flips the flag.
	reg, err = SetEnabled(root, "slack", false)
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if reg.Instances[0].Enabled || reg.Instances[0].Params["channel"] != "#general" {
		t.Fatalf("disable did not keep params: %+v", reg.Instances[0])
	}
	if _, err := SetEnabled(root, "not-there", true); err == nil {
		t.Fatal("toggling an unknown node should error")
	}

	// A second, different node coexists.
	reg, err = AddInstance(root, Instance{Node: "notion", Enabled: true})
	if err != nil {
		t.Fatalf("second add: %v", err)
	}
	if len(reg.Instances) != 2 {
		t.Fatalf("instances = %d, want 2", len(reg.Instances))
	}

	// Reload proves the file round-trips.
	reg, err = LoadRegistry(root)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reg.Instances) != 2 {
		t.Fatalf("reloaded instances = %d, want 2", len(reg.Instances))
	}

	// Remove, then removing again is an error.
	reg, err = RemoveInstance(root, "slack")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(reg.Instances) != 1 || reg.Instances[0].ID != "notion" {
		t.Fatalf("after remove: %+v", reg.Instances)
	}
	if _, err := RemoveInstance(root, "slack"); err == nil {
		t.Fatal("removing a missing instance should error")
	}
}
