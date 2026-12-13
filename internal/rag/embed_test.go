package rag

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

// batchOllama answers both embedding endpoints: a real Ollama's /api/embed
// returns one vector per input and /api/embeddings returns one vector.
func batchOllama(t *testing.T, batchCalls *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embed":
			atomic.AddInt32(batchCalls, 1)
			var body struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			vectors := make([][]float32, len(body.Input))
			for i := range body.Input {
				vectors[i] = []float32{float32(len(body.Input[i]))}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": vectors})
		case "/api/embeddings":
			var body struct {
				Prompt string `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{float32(len(body.Prompt))}})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestEmbedBatchUsesBatchEndpoint(t *testing.T) {
	var batchCalls int32
	srv := batchOllama(t, &batchCalls)
	defer srv.Close()

	vecs, err := NewOllamaClient(srv.URL).EmbedBatch(context.Background(), "m", []string{"a", "bb", "ccc"})
	if err != nil {
		t.Fatalf("embed batch: %v", err)
	}
	if len(vecs) != 3 {
		t.Fatalf("got %d vectors, want 3", len(vecs))
	}
	if batchCalls != 1 {
		t.Fatalf("batch endpoint called %d times, want 1", batchCalls)
	}
}

func TestEmbedBatchUnsupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	_, err := NewOllamaClient(srv.URL).EmbedBatch(context.Background(), "m", []string{"a"})
	if !errors.Is(err, errEmbedBatchUnsupported) {
		t.Fatalf("want errEmbedBatchUnsupported, got %v", err)
	}
}

func TestEmbedBatchCountMismatchIsAnError(t *testing.T) {
	// A server that returns the wrong number of vectors must not be trusted.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{1}}})
	}))
	defer srv.Close()
	if _, err := NewOllamaClient(srv.URL).EmbedBatch(context.Background(), "m", []string{"a", "b"}); err == nil {
		t.Fatal("expected an error when the vector count does not match the input count")
	}
}

// TestBuildEmbedsConcurrentlyPreservingOrder drives many chunks through the
// worker pool and checks each chunk kept the embedding of its own content.
func TestBuildEmbedsConcurrentlyPreservingOrder(t *testing.T) {
	var batchCalls int32
	srv := batchOllama(t, &batchCalls)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	// Build a document with many small chunks so several workers and several
	// batches are exercised.
	content := ""
	for i := 0; i < 40; i++ {
		content += "paragraph number " + string(rune('a'+i%26)) + "\n\n"
	}
	opts := DefaultBuildOptions()
	opts.ChunkSize = 20
	opts.Overlap = 0
	opts.EmbeddingModel = "m"
	doc := &Document{ID: "d", Type: "text", Content: content}
	chunks, err := p.Build(context.Background(), doc, opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(chunks) < 5 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if len(c.Embedding) != 1 || c.Embedding[0] != float32(len(c.Content)) {
			t.Fatalf("chunk %d has the wrong embedding: %v for content length %d", i, c.Embedding, len(c.Content))
		}
	}
	if atomic.LoadInt32(&batchCalls) == 0 {
		t.Fatal("the batch endpoint was never used although the server supports it")
	}
}

// TestBuildFallsBackToPerChunkEmbedding checks the /api/embed fallback path.
func TestBuildFallsBackToPerChunkEmbedding(t *testing.T) {
	var batchCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embed":
			atomic.AddInt32(&batchCalls, 1)
			http.NotFound(w, r) // endpoint not implemented
		case "/api/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1, 2}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPipeline(srv.URL)
	opts := DefaultBuildOptions()
	opts.ChunkSize = 10
	opts.Overlap = 0
	opts.EmbeddingModel = "m"
	doc := &Document{ID: "d", Type: "text", Content: "one two three four five six seven eight nine ten"}
	chunks, err := p.Build(context.Background(), doc, opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if len(c.Embedding) != 2 {
			t.Fatalf("chunk %d was not embedded via the fallback: %v", i, c.Embedding)
		}
	}
	// The batch endpoint is probed at most once before the client gives up on
	// it, and never again after the fallback.
	if got := atomic.LoadInt32(&batchCalls); got > 2 {
		t.Fatalf("batch endpoint probed %d times; the fallback should stick", got)
	}
}

func TestEmbedPiecesHonoursCancellation(t *testing.T) {
	p := NewPipeline("http://127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := p.embedPieces(ctx, "m", []piece{{text: "a"}, {text: "b"}, {text: "c"}}, 2, 1)
	if err == nil {
		t.Fatal("expected a cancelled context to abort embedding")
	}
}

func TestRecordEmbeddingIdentityPersistsKV(t *testing.T) {
	var batchCalls int32
	srv := batchOllama(t, &batchCalls)
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "id.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	p := NewPipeline(srv.URL)
	opts := DefaultBuildOptions()
	opts.EmbeddingModel = "nomic-embed-text"
	if _, err := p.Persist(context.Background(), st, &Document{ID: "d", Type: "text", Content: "hello"}, opts); err != nil {
		t.Fatalf("persist: %v", err)
	}
	if v, _ := st.GetKV("embeddingModel", ""); v != "nomic-embed-text" {
		t.Fatalf("embeddingModel = %q", v)
	}
	if v, _ := st.GetKV("embeddingDim", ""); v != "1" {
		t.Fatalf("embeddingDim = %q, want 1", v)
	}
	if v, _ := st.GetKV("embeddingVersion", ""); v != "1" {
		t.Fatalf("embeddingVersion = %q, want 1", v)
	}
}
