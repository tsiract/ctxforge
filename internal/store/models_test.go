package store

import "testing"

func TestModelCatalogueCRUD(t *testing.T) {
	st := openTestStore(t)

	if list, err := st.ListModels(); err != nil || len(list) != 0 {
		t.Fatalf("fresh list = %+v, %v", list, err)
	}
	if n, err := st.CountModels(); err != nil || n != 0 {
		t.Fatalf("fresh count = %d, %v", n, err)
	}

	for _, m := range []Model{
		{ID: "e1", Kind: "embedding", Name: "nomic-embed-text", IsDefault: true},
		{ID: "c1", Kind: "chat", Name: "llama3", IsDefault: true},
		{ID: "c2", Kind: "chat", Name: "qwen2"},
	} {
		if err := st.SaveModel(m); err != nil {
			t.Fatalf("save %s: %v", m.ID, err)
		}
	}
	if n, err := st.CountModels(); err != nil || n != 3 {
		t.Fatalf("count = %d, %v", n, err)
	}

	// The default of a kind resolves, and switching it clears the previous one.
	if m, ok, err := st.DefaultModel("chat"); err != nil || !ok || m.ID != "c1" {
		t.Fatalf("default chat = %+v ok=%v err=%v", m, ok, err)
	}
	if err := st.SetModelDefault("c2"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	if m, _, _ := st.DefaultModel("chat"); m.ID != "c2" {
		t.Fatalf("default chat after switch = %s", m.ID)
	}
	if c1, _ := st.GetModel("c1"); c1.IsDefault {
		t.Fatal("c1 should no longer be default")
	}

	// Saving an existing model as default clears the other of the same kind.
	if err := st.SaveModel(Model{ID: "c1", Kind: "chat", Name: "llama3", IsDefault: true}); err != nil {
		t.Fatalf("re-save default: %v", err)
	}
	if c2, _ := st.GetModel("c2"); c2.IsDefault {
		t.Fatal("c2 should have been cleared")
	}

	if err := st.DeleteModel("c2"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GetModel("c2"); err == nil {
		t.Fatal("expected c2 to be gone")
	}

	// A kind with no rows reports no default rather than an error.
	if m, ok, err := st.DefaultModel("vision"); err != nil || ok {
		t.Fatalf("vision default = %+v ok=%v err=%v", m, ok, err)
	}
}
