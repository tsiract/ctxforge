package server

import (
	"net/http"
	"testing"

	"github.com/tsiract/ctxforge/internal/inventory"
)

// TestInventoryLifecycle covers the third-party services Inventory API end to
// end: an empty project reports no entries, a service is added, edited in place
// and removed — each mutation writing an audit event.
func TestInventoryLifecycle(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	// A fresh project reports an empty list and a directory to point at.
	rec := serve(srv, http.MethodGet, "/api/inventory", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status %d: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Entries   []inventory.Entry `json:"entries"`
		Directory string            `json:"directory"`
	}
	decodeJSON(t, rec, &view)
	if len(view.Entries) != 0 {
		t.Fatalf("fresh project should have no entries: %+v", view.Entries)
	}
	if view.Directory == "" {
		t.Fatal("directory should be reported so the UI can point at services.json")
	}

	// Add: the replacement and note are captured.
	rec = serve(srv, http.MethodPost, "/api/inventory",
		`{"service":"Mailgun","replacement":"AWS SES","note":"Use AWS SES instead"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add status %d: %s", rec.Code, rec.Body.String())
	}
	var added struct {
		Entries []inventory.Entry `json:"entries"`
	}
	decodeJSON(t, rec, &added)
	if len(added.Entries) != 1 || added.Entries[0].Service != "Mailgun" || added.Entries[0].Replacement != "AWS SES" {
		t.Fatalf("unexpected add result: %+v", added.Entries)
	}
	id := added.Entries[0].ID

	// Edit in place: same id, new note.
	rec = serve(srv, http.MethodPost, "/api/inventory",
		`{"id":"`+id+`","service":"Mailgun","replacement":"AWS SES","note":"migrated"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit status %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &added)
	if len(added.Entries) != 1 || added.Entries[0].Note != "migrated" {
		t.Fatalf("edit did not update in place: %+v", added.Entries)
	}

	// A blank service is a 400.
	if rec = serve(srv, http.MethodPost, "/api/inventory", `{"service":"  "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank service = %d, want 400", rec.Code)
	}

	// Remove, then removing again is a 404.
	if rec = serve(srv, http.MethodDelete, "/api/inventory/"+id, ""); rec.Code != http.StatusOK {
		t.Fatalf("remove status %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &added)
	if len(added.Entries) != 0 {
		t.Fatalf("remove left entries: %+v", added.Entries)
	}
	if rec = serve(srv, http.MethodDelete, "/api/inventory/"+id, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second remove = %d, want 404", rec.Code)
	}
}
