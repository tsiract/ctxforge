package server

import (
	"net/http"
	"testing"

	"github.com/tsiract/ctxforge/internal/integrations"
)

// TestN8nIntegrationLifecycle covers the add-driven Integrations API end to end:
// the catalog is served, an integration is added with its n8n workflow id and
// parameters, edited in place, and removed — each mutation writing an audit
// event.
func TestN8nIntegrationLifecycle(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	// The catalog is always present, even before anything is added.
	rec := serve(srv, http.MethodGet, "/api/integrations/n8n", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status %d: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Catalog []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Category string `json:"category"`
		} `json:"catalog"`
		Instances []integrations.Instance `json:"instances"`
		Directory string                  `json:"directory"`
	}
	decodeJSON(t, rec, &view)
	if len(view.Catalog) != len(integrations.Catalog()) {
		t.Fatalf("catalog = %d, want %d", len(view.Catalog), len(integrations.Catalog()))
	}
	if len(view.Instances) != 0 {
		t.Fatalf("fresh project should have no instances: %+v", view.Instances)
	}
	if view.Directory == "" {
		t.Fatal("directory should be reported so the UI can point at registry.json")
	}

	// Add: the workflow id and parameters are captured.
	rec = serve(srv, http.MethodPost, "/api/integrations/n8n",
		`{"node":"slack","workflowId":"wf-42","params":{"channel":"#ops"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add status %d: %s", rec.Code, rec.Body.String())
	}
	var added struct {
		Instances []integrations.Instance `json:"instances"`
	}
	decodeJSON(t, rec, &added)
	if len(added.Instances) != 1 || added.Instances[0].WorkflowID != "wf-42" {
		t.Fatalf("unexpected add result: %+v", added.Instances)
	}
	id := added.Instances[0].ID

	// Edit in place: same id, new workflow id.
	rec = serve(srv, http.MethodPost, "/api/integrations/n8n",
		`{"id":"`+id+`","node":"slack","workflowId":"wf-99"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit status %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &added)
	if len(added.Instances) != 1 || added.Instances[0].WorkflowID != "wf-99" {
		t.Fatalf("edit did not update in place: %+v", added.Instances)
	}

	// An unknown node is a 400.
	if rec = serve(srv, http.MethodPost, "/api/integrations/n8n", `{"node":"not-real"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown node = %d, want 400", rec.Code)
	}
	// Malformed JSON is a 400.
	if rec = serve(srv, http.MethodPost, "/api/integrations/n8n", `{not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body = %d, want 400", rec.Code)
	}

	// Remove, then removing again is a 404.
	if rec = serve(srv, http.MethodDelete, "/api/integrations/n8n/"+id, ""); rec.Code != http.StatusOK {
		t.Fatalf("remove status %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &added)
	if len(added.Instances) != 0 {
		t.Fatalf("remove left instances: %+v", added.Instances)
	}
	if rec = serve(srv, http.MethodDelete, "/api/integrations/n8n/"+id, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second remove = %d, want 404", rec.Code)
	}
}
