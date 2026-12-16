package server

import (
	"net/http"
	"testing"
)

type modelRow struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
}

type modelCatalogue struct {
	Models []modelRow `json:"models"`
}

func TestModelsCRUDHandlers(t *testing.T) {
	srv := newTestServer(t, t.TempDir(), "127.0.0.1:7717", "")

	// The first GET seeds the catalogue from the effective settings, so the
	// embedding and vision defaults appear as rows.
	var seeded modelCatalogue
	decodeJSON(t, serve(srv, http.MethodGet, "/api/ai/models", ""), &seeded)
	if len(seeded.Models) < 2 {
		t.Fatalf("expected seeded rows, got %+v", seeded)
	}

	// Create a chat model as the default; the chatModel setting is synced.
	rec := serve(srv, http.MethodPost, "/api/ai/models", `{"kind":"chat","name":"llama3.1","is_default":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save status %d: %s", rec.Code, rec.Body.String())
	}
	var after modelCatalogue
	decodeJSON(t, rec, &after)
	if got := srv.setting("chatModel", ""); got != "llama3.1" {
		t.Fatalf("chatModel setting = %q, want llama3.1", got)
	}

	var chatID string
	for _, m := range after.Models {
		if m.Kind == "chat" {
			chatID = m.ID
		}
	}
	if chatID == "" {
		t.Fatalf("no chat row in %+v", after)
	}

	// Validation.
	if rec := serve(srv, http.MethodPost, "/api/ai/models", `{"kind":"bogus","name":"x"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad kind status = %d", rec.Code)
	}
	if rec := serve(srv, http.MethodPost, "/api/ai/models", `{"kind":"chat","name":"  "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty name status = %d", rec.Code)
	}

	// Set default through the dedicated endpoint.
	if rec := serve(srv, http.MethodPost, "/api/ai/models/"+chatID+"/default", ""); rec.Code != http.StatusOK {
		t.Fatalf("default status = %d: %s", rec.Code, rec.Body.String())
	}

	// Delete removes the row; deleting an unknown id is a 404.
	if rec := serve(srv, http.MethodDelete, "/api/ai/models/"+chatID, ""); rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := serve(srv, http.MethodDelete, "/api/ai/models/missing", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d", rec.Code)
	}
}
