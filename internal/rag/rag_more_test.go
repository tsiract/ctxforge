package rag

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

// withFakeBin installs a single executable named name into a fresh directory and
// points PATH at it, so external tools can be stubbed deterministically.
func withFakeBin(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

// ---- OCR plain --------------------------------------------------------------

func TestOCRPlainMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no tesseract in an empty directory
	if _, err := OCRPlain(context.Background(), base64.StdEncoding.EncodeToString([]byte("img"))); err == nil {
		t.Fatal("expected an error when tesseract is not on PATH")
	}
}

func TestOCRPlainSuccess(t *testing.T) {
	withFakeBin(t, "tesseract", "#!/bin/sh\necho recognized\n")
	out, err := OCRPlain(context.Background(), base64.StdEncoding.EncodeToString([]byte("img")))
	if err != nil {
		t.Fatalf("ocr: %v", err)
	}
	if out != "recognized" {
		t.Fatalf("ocr text = %q, want %q", out, "recognized")
	}
}

func TestOCRPlainCommandFailure(t *testing.T) {
	withFakeBin(t, "tesseract", "#!/bin/sh\nexit 3\n")
	if _, err := OCRPlain(context.Background(), base64.StdEncoding.EncodeToString([]byte("img"))); err == nil {
		t.Fatal("expected an error when tesseract exits non-zero")
	}
}

// ---- ExtractText image branches --------------------------------------------

func TestExtractTextVisionDefaultModel(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	doc := &Document{ID: "img", Type: "image", Content: base64.StdEncoding.EncodeToString([]byte("raw"))}
	opts := DefaultBuildOptions()
	opts.OCREngine = "vision"
	opts.OCRModel = "" // exercise the default-model branch
	if err := p.ExtractText(context.Background(), doc, opts); err != nil {
		t.Fatalf("vision extract: %v", err)
	}
	if doc.Content != "vision text" {
		t.Fatalf("content = %q", doc.Content)
	}
}

func TestExtractTextVisionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "model missing"})
	}))
	defer srv.Close()

	p := NewPipeline(srv.URL)
	doc := &Document{ID: "img", Type: "image", Content: base64.StdEncoding.EncodeToString([]byte("raw"))}
	opts := DefaultBuildOptions()
	opts.OCREngine = "vision"
	if err := p.ExtractText(context.Background(), doc, opts); err == nil {
		t.Fatal("expected an error when the vision model fails")
	}
}

func TestExtractTextPlainOCR(t *testing.T) {
	withFakeBin(t, "tesseract", "#!/bin/sh\necho plain text\n")
	p := NewPipeline("")
	doc := &Document{ID: "img", Type: "image", Content: base64.StdEncoding.EncodeToString([]byte("raw"))}
	opts := DefaultBuildOptions()
	opts.OCREngine = "plain"
	if err := p.ExtractText(context.Background(), doc, opts); err != nil {
		t.Fatalf("plain extract: %v", err)
	}
	if doc.Content != "plain text" {
		t.Fatalf("content = %q", doc.Content)
	}
}

func TestExtractTextPlainOCRError(t *testing.T) {
	withFakeBin(t, "tesseract", "#!/bin/sh\nexit 1\n")
	p := NewPipeline("")
	doc := &Document{ID: "img", Type: "image", Content: base64.StdEncoding.EncodeToString([]byte("raw"))}
	opts := DefaultBuildOptions()
	opts.OCREngine = "plain"
	if err := p.ExtractText(context.Background(), doc, opts); err == nil {
		t.Fatal("expected an error when plain OCR fails")
	}
}

// ---- PDF --------------------------------------------------------------------

func TestExtractPDFNoTool(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(src, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir()) // no pdftotext
	if err := extractPDF(context.Background(), &Document{Source: src}); err == nil {
		t.Fatal("expected an error when pdftotext is missing")
	}
}

func TestExtractPDFSuccess(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(src, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	withFakeBin(t, "pdftotext", "#!/bin/sh\necho extracted pdf\n")
	doc := &Document{Source: src}
	if err := extractPDF(context.Background(), doc); err != nil {
		t.Fatalf("extractPDF: %v", err)
	}
	if !strings.Contains(doc.Content, "extracted pdf") {
		t.Fatalf("content = %q", doc.Content)
	}
}

// ---- Build / Persist --------------------------------------------------------

func TestSplitOverlapForcesForwardProgress(t *testing.T) {
	// A large overlap with a boundary near the start of the window makes
	// cut-overlap fall at or before the current start, so the splitter must not
	// step backwards.
	got := Split("aaaaaaa\nbbbb", 9, 8)
	if len(got) == 0 {
		t.Fatal("expected at least one chunk")
	}
	for _, c := range got {
		if strings.TrimSpace(c) == "" {
			t.Fatalf("blank chunk produced: %#v", got)
		}
	}
}

func TestBuildExtractError(t *testing.T) {
	p := NewPipeline("")
	if _, err := p.Build(context.Background(), &Document{ID: "d", Type: "nope", Content: "x"}, DefaultBuildOptions()); err == nil {
		t.Fatal("expected an error for an unsupported document type")
	}
}

func TestPersistBuildError(t *testing.T) {
	p := NewPipeline("")
	st, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := p.Persist(context.Background(), st, &Document{ID: "d", Type: "nope", Content: "x"}, DefaultBuildOptions()); err == nil {
		t.Fatal("expected Persist to fail when Build fails")
	}
}

func TestPersistSaveError(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	st, err := store.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	opts := DefaultBuildOptions()
	opts.EmbeddingModel = "m"
	_, err = p.Persist(context.Background(), st, &Document{ID: "d", Type: "text", Content: "hello"}, opts)
	if err == nil {
		t.Fatal("expected Persist to fail when the store is closed")
	}
}

// ---- Ollama client error branches ------------------------------------------

func TestOllamaRequestConstructionErrors(t *testing.T) {
	bad := &OllamaClient{BaseURL: "http://\x00bad"}
	if _, err := bad.Embed(context.Background(), "m", "p"); err == nil {
		t.Error("Embed should reject an invalid URL")
	}
	if _, err := bad.OCR(context.Background(), "m", "img"); err == nil {
		t.Error("OCR should reject an invalid URL")
	}
	if err := bad.GenerateStream(context.Background(), "m", "p", func(string) error { return nil }); err == nil {
		t.Error("GenerateStream should reject an invalid URL")
	}
	if _, err := bad.Tags(context.Background()); err == nil {
		t.Error("Tags should reject an invalid URL")
	}
}

func TestOllamaTransportErrors(t *testing.T) {
	dead := &OllamaClient{BaseURL: "http://127.0.0.1:0"}
	if _, err := dead.Embed(context.Background(), "m", "p"); err == nil {
		t.Error("Embed should fail when the server is unreachable")
	}
	if _, err := dead.OCR(context.Background(), "m", "img"); err == nil {
		t.Error("OCR should fail when the server is unreachable")
	}
	if err := dead.GenerateStream(context.Background(), "m", "p", func(string) error { return nil }); err == nil {
		t.Error("GenerateStream should fail when the server is unreachable")
	}
	if _, err := dead.Tags(context.Background()); err == nil {
		t.Error("Tags should fail when the server is unreachable")
	}
}

func TestOllamaDecodeErrors(t *testing.T) {
	notJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer notJSON.Close()
	c := NewOllamaClient(notJSON.URL)
	if _, err := c.OCR(context.Background(), "m", "img"); err == nil {
		t.Error("OCR should fail on malformed JSON")
	}
	if _, err := c.Tags(context.Background()); err == nil {
		t.Error("Tags should fail on malformed JSON")
	}
}

func TestGenerateStreamStatusCodeAndDelta(t *testing.T) {
	// Non-200 responses are surfaced as errors.
	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srvErr.Close()
	if err := NewOllamaClient(srvErr.URL).GenerateStream(context.Background(), "m", "x", func(string) error { return nil }); err == nil {
		t.Fatal("expected an error on a non-200 stream response")
	}

	// Blank lines are skipped; an onDelta error aborts the stream.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("\n" + `{"response":"x","done":false}` + "\n"))
	}))
	defer srv.Close()
	sentinel := context.Canceled
	err := NewOllamaClient(srv.URL).GenerateStream(context.Background(), "m", "x", func(string) error { return sentinel })
	if err != sentinel {
		t.Fatalf("onDelta error not propagated: %v", err)
	}
}

// ---- connector error branches ----------------------------------------------

func TestAtlassianGetRequestError(t *testing.T) {
	if _, err := (atlassianAuth{}).get(context.Background(), "http://\x00"); err == nil {
		t.Fatal("expected a request construction error")
	}
}

func TestJiraErrorBranches(t *testing.T) {
	// Verify: request error and non-200.
	if err := (JiraConnector{BaseURL: "http://\x00", APIToken: "t"}).Verify(context.Background()); err == nil {
		t.Fatal("expected Verify to fail on an invalid URL")
	}
	badStatus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer badStatus.Close()
	if err := (JiraConnector{BaseURL: badStatus.URL, APIToken: "t"}).Verify(context.Background()); err == nil {
		t.Fatal("expected Verify to reject non-200")
	}

	// FetchIssue: request error, decode error, and a non-epic parent.
	if _, err := (JiraConnector{BaseURL: "http://\x00", APIToken: "t"}).FetchIssue(context.Background(), "PROJ-1"); err == nil {
		t.Fatal("expected FetchIssue to fail on an invalid URL")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/issue/BADJSON"):
			_, _ = w.Write([]byte("not json"))
		case strings.HasSuffix(r.URL.Path, "/issue/PROJ-2"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"fields": map[string]any{
					"summary": "child",
					"parent": map[string]any{
						"key":    "PROJ-50",
						"fields": map[string]any{"issuetype": map[string]any{"name": "Story"}},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := JiraConnector{BaseURL: srv.URL, Email: "e", APIToken: "t"}
	if _, err := c.FetchIssue(context.Background(), "BADJSON"); err == nil {
		t.Fatal("expected a decode error")
	}
	doc, err := c.FetchIssue(context.Background(), "PROJ-2")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if doc.Metadata["parent"] != "PROJ-50" || doc.Metadata["kind"] != KindSubtask {
		t.Fatalf("non-epic parent should be a parent ref: %+v", doc.Metadata)
	}
}

func TestFlattenADFBranches(t *testing.T) {
	if got := flattenADF(nil); got != "" {
		t.Fatalf("flattenADF(nil) = %q, want empty", got)
	}
	if got := flattenADF([]byte("{not valid")); got != "" {
		t.Fatalf("flattenADF(garbage) = %q, want empty", got)
	}
	// A top-level JSON array exercises the slice branch of walkADF.
	got := flattenADF([]byte(`[{"text":"one"},{"text":"two"}]`))
	if !strings.Contains(got, "one") || !strings.Contains(got, "two") {
		t.Fatalf("array flattening lost text: %q", got)
	}
}

func TestConfluenceErrorBranches(t *testing.T) {
	if err := (ConfluenceConnector{BaseURL: "http://\x00", APIToken: "t"}).Verify(context.Background()); err == nil {
		t.Fatal("expected Verify to fail on an invalid URL")
	}
	badStatus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer badStatus.Close()
	if err := (ConfluenceConnector{BaseURL: badStatus.URL, APIToken: "t"}).Verify(context.Background()); err == nil {
		t.Fatal("expected Verify to reject non-200")
	}

	if _, err := (ConfluenceConnector{BaseURL: "http://\x00", APIToken: "t"}).FetchPage(context.Background(), "1"); err == nil {
		t.Fatal("expected FetchPage to fail on an invalid URL")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()
	if _, err := (ConfluenceConnector{BaseURL: srv.URL, APIToken: "t"}).FetchPage(context.Background(), "1"); err == nil {
		t.Fatal("expected a decode error")
	}
}

// ---- ticket helpers and connector error branches ---------------------------

func TestNewTicketDocumentWithChildren(t *testing.T) {
	doc := newTicketDocument("jira", "PROJ-1", "Title", "body", "https://x", "open", KindEpic, "", "", "PROJ", []string{"a", "b"}, []string{"PROJ-2", "PROJ-3"})
	if doc.Metadata["children"] != "PROJ-2,PROJ-3" {
		t.Fatalf("children metadata = %q", doc.Metadata["children"])
	}
	if doc.Metadata["labels"] != "a,b" {
		t.Fatalf("labels metadata = %q", doc.Metadata["labels"])
	}
}

func TestGitHubErrorBranches(t *testing.T) {
	if _, err := (GitHubConnector{BaseURL: "http://\x00"}).FetchIssue(context.Background(), "o/r#1"); err == nil {
		t.Fatal("expected a request construction error")
	}
	if _, err := (GitHubConnector{BaseURL: "http://127.0.0.1:0"}).FetchIssue(context.Background(), "o/r#1"); err == nil {
		t.Fatal("expected a transport error")
	}
	if _, err := parseGitHubIssue("o/r", []byte("{not json")); err == nil {
		t.Fatal("expected a decode error")
	}
}

func TestGitLabErrorBranches(t *testing.T) {
	if _, err := (GitLabConnector{BaseURL: "http://\x00"}).FetchIssue(context.Background(), "g/p#1"); err == nil {
		t.Fatal("expected a request construction error")
	}
	if _, err := (GitLabConnector{BaseURL: "http://127.0.0.1:0"}).FetchIssue(context.Background(), "g/p#1"); err == nil {
		t.Fatal("expected a transport error")
	}
	if _, err := parseGitLabIssue("g/p", []byte("{not json")); err == nil {
		t.Fatal("expected a decode error")
	}
}

func TestTrelloErrorBranches(t *testing.T) {
	if _, err := (TrelloConnector{BaseURL: "http://\x00"}).FetchCard(context.Background(), "x"); err == nil {
		t.Fatal("expected a request construction error")
	}
	if _, err := (TrelloConnector{BaseURL: "http://127.0.0.1:0"}).FetchCard(context.Background(), "x"); err == nil {
		t.Fatal("expected a transport error")
	}
	if _, err := parseTrelloCard([]byte("{not json")); err == nil {
		t.Fatal("expected a decode error")
	}
}
