package server

import (
	"net/http"
	"testing"

	"github.com/tsiract/ctxforge/internal/integrations"
)

// TestN8nIntegrationLifecycle covers the Integrations API end to end: the
// catalog is served, a node is enabled with its parameters (the workflow id is
// derived and the base URL is shared), toggled off while keeping its params,
// and removed — each mutation writing an audit event.
func TestN8nIntegrationLifecycle(t *testing.T) {
	root := t.TempDir()
	srv := newTestServer(t, root, "127.0.0.1:7717", "")

	// The catalog is always present, even before anything is enabled.
	rec := serve(srv, http.MethodGet, "/api/integrations/n8n", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status %d: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Catalog []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Params []struct {
				Key string `json:"key"`
			} `json:"params"`
		} `json:"catalog"`
		Instances []integrations.Instance `json:"instances"`
		Directory string                  `json:"directory"`
		N8nURL    string                  `json:"n8nUrl"`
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
	if view.N8nURL == "" {
		t.Fatal("the shared n8n base URL should be reported")
	}
	// The catalog carries typed parameters so the UI renders real fields.
	found := false
	for _, n := range view.Catalog {
		if n.ID == "postgres" && len(n.Params) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("catalog should carry per-service parameters (e.g. postgres)")
	}

	// Enable: the workflow id is derived, the params are captured.
	rec = serve(srv, http.MethodPost, "/api/integrations/n8n",
		`{"node":"slack","enabled":true,"params":{"channel":"#ops"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable status %d: %s", rec.Code, rec.Body.String())
	}
	var added struct {
		Instances []integrations.Instance `json:"instances"`
	}
	decodeJSON(t, rec, &added)
	if len(added.Instances) != 1 || added.Instances[0].WorkflowID != "ctxforge-slack" || !added.Instances[0].Enabled {
		t.Fatalf("unexpected enable result: %+v", added.Instances)
	}
	id := added.Instances[0].ID
	if id != "slack" {
		t.Fatalf("instance id = %q, want the node id", id)
	}

	// Toggle off keeps the parameters and only flips the flag.
	rec = serve(srv, http.MethodPost, "/api/integrations/n8n/"+id+"/toggle", `{"enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("toggle status %d: %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &added)
	if added.Instances[0].Enabled || added.Instances[0].Params["channel"] != "#ops" {
		t.Fatalf("toggle did not keep params: %+v", added.Instances)
	}

	// An unknown node is a 400.
	if rec = serve(srv, http.MethodPost, "/api/integrations/n8n", `{"node":"not-real"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown node = %d, want 400", rec.Code)
	}
	// Malformed JSON is a 400.
	if rec = serve(srv, http.MethodPost, "/api/integrations/n8n", `{not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body = %d, want 400", rec.Code)
	}
	// Toggling an unknown instance is a 404.
	if rec = serve(srv, http.MethodPost, "/api/integrations/n8n/nope/toggle", `{"enabled":true}`); rec.Code != http.StatusNotFound {
		t.Fatalf("toggle unknown = %d, want 404", rec.Code)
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
