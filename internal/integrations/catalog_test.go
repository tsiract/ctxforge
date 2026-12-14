package integrations

import "testing"

// TestCatalogIsSortedAndComplete checks the add-catalog is stable (category then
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

func TestNodeByID(t *testing.T) {
	if n, ok := NodeByID("slack"); !ok || n.Name != "Slack" {
		t.Fatalf("NodeByID(slack) = %+v, %v", n, ok)
	}
	if _, ok := NodeByID("not-a-node"); ok {
		t.Fatal("NodeByID should reject an unknown id")
	}
}

// TestAddInstanceRoundTrip covers add → edit (id preserved, AddedAt kept) →
// remove, and that an unknown node is refused before anything is written.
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

	// Add: the id is derived from the node, the timestamp is stamped.
	reg, err = AddInstance(root, Instance{Node: "slack", WorkflowID: "wf-1", Params: map[string]string{"channel": "#ops"}})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if len(reg.Instances) != 1 {
		t.Fatalf("instances = %d, want 1", len(reg.Instances))
	}
	added := reg.Instances[0]
	if added.ID != "slack" || added.WorkflowID != "wf-1" || added.Params["channel"] != "#ops" {
		t.Fatalf("unexpected instance: %+v", added)
	}
	if added.AddedAt == "" {
		t.Fatal("AddedAt should be stamped on add")
	}

	// Edit in place: same id replaces, AddedAt is preserved.
	reg, err = AddInstance(root, Instance{ID: "slack", Node: "slack", WorkflowID: "wf-2"})
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if len(reg.Instances) != 1 {
		t.Fatalf("instances after edit = %d, want 1", len(reg.Instances))
	}
	if reg.Instances[0].WorkflowID != "wf-2" || reg.Instances[0].AddedAt != added.AddedAt {
		t.Fatalf("edit did not preserve identity: %+v", reg.Instances[0])
	}

	// A second instance of the same node gets a suffixed id.
	reg, err = AddInstance(root, Instance{Node: "slack"})
	if err != nil {
		t.Fatalf("second add: %v", err)
	}
	if len(reg.Instances) != 2 || reg.Instances[1].ID != "slack-2" {
		t.Fatalf("second instance id: %+v", reg.Instances)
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
	if len(reg.Instances) != 1 || reg.Instances[0].ID != "slack-2" {
		t.Fatalf("after remove: %+v", reg.Instances)
	}
	if _, err := RemoveInstance(root, "slack"); err == nil {
		t.Fatal("removing a missing instance should error")
	}
}
