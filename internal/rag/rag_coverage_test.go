package rag

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

// ---- pure helpers -----------------------------------------------------------

func TestPlainOCRWarningNonEmpty(t *testing.T) {
	if strings.TrimSpace(PlainOCRWarning) == "" {
		t.Fatal("PlainOCRWarning must not be empty")
	}
	if !strings.Contains(strings.ToLower(PlainOCRWarning), "vision") {
		t.Fatalf("warning should point users at the vision model: %q", PlainOCRWarning)
	}
}

func TestDecodeImageBase64(t *testing.T) {
	raw := []byte{0x00, 0x01, 0x02, 0xff}
	got := DecodeImageBase64(raw)
	want := base64.StdEncoding.EncodeToString(raw)
	if got != want {
		t.Fatalf("DecodeImageBase64 = %q, want %q", got, want)
	}
}

func TestOCRPlainAvailableDoesNotPanic(t *testing.T) {
	_ = OCRPlainAvailable()
}

func TestOCRPlainRejectsBadBase64(t *testing.T) {
	// Whether tesseract is installed or not, garbage input must error rather
	// than silently succeed.
	if _, err := OCRPlain(context.Background(), "!!!not base64!!!"); err == nil {
		t.Fatal("expected an error for invalid base64 image data")
	}
}

func TestSplitExactBoundaryIsSingleChunk(t *testing.T) {
	text := strings.Repeat("a", 50)
	got := Split(text, 50, 10)
	if len(got) != 1 || got[0] != text {
		t.Fatalf("expected a single chunk at the exact boundary, got %d chunks", len(got))
	}
}

func TestSplitNonPositiveSizeDefaults(t *testing.T) {
	text := strings.Repeat("b", 100)
	got := Split(text, 0, 0)
	if len(got) != 1 || got[0] != text {
		t.Fatalf("expected a single chunk when size<=0 and text is short, got %#v", got)
	}
}

func TestSplitOverlapLargerThanSize(t *testing.T) {
	text := strings.Repeat("c", 500)
	got := Split(text, 100, 500)
	if len(got) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(got))
	}
}

func TestSplitHardCutWithoutBoundaries(t *testing.T) {
	text := strings.Repeat("x", 1000)
	got := Split(text, 100, 0)
	if len(got) != 10 {
		t.Fatalf("expected 10 non-overlapping hard-cut chunks, got %d", len(got))
	}
	for i, c := range got {
		if len([]rune(c)) != 100 {
			t.Fatalf("chunk %d has %d runes, want 100", i, len([]rune(c)))
		}
	}
}

func TestBoundary(t *testing.T) {
	cases := []struct {
		name string
		in   string
		end  int
		want int
	}{
		{"newline", "abcdefghijkl\nmnop", 15, 13},
		{"sentence", "abcdefghijkl.mno", 15, 13},
		{"no marker returns end", "abcdefghijklmnop", 15, 15},
	}
	for _, c := range cases {
		if got := boundary([]rune(c.in), 0, c.end); got != c.want {
			t.Errorf("%s: boundary = %d, want %d", c.name, got, c.want)
		}
	}
}

// ---- ticket classification helpers -----------------------------------------

func TestHasLabel(t *testing.T) {
	labels := []string{"Backend", "Epic"}
	if !hasLabel(labels, "epic") {
		t.Fatal("expected case-insensitive label match")
	}
	if hasLabel(labels, "frontend") {
		t.Fatal("did not expect a match")
	}
	if hasLabel(nil, "epic") {
		t.Fatal("nil labels must never match")
	}
}

func TestHasNameMarker(t *testing.T) {
	cases := []struct {
		name   string
		marker string
		want   bool
	}{
		{"[EPIC] Platform", "epic", true},
		{"EPIC: Platform", "epic", true},
		{"epic platform", "epic", true},
		{"Not an epic", "epic", false},
	}
	for _, c := range cases {
		if got := hasNameMarker(c.name, c.marker); got != c.want {
			t.Errorf("hasNameMarker(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNamesFromLabelsDropsEmpty(t *testing.T) {
	got := namesFromLabels([]namedLabel{{Name: "a"}, {Name: ""}, {Name: "b"}})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("unexpected names: %#v", got)
	}
}

func TestMarkerValueTruncatesAtWhitespace(t *testing.T) {
	if got := markerValue("Parent: A B", "parent"); got != "A" {
		t.Fatalf("markerValue = %q, want A", got)
	}
}

func TestTrailingSegment(t *testing.T) {
	cases := map[string]string{
		"owner/repo/issues/42": "42",
		"trailing/slash/":      "slash",
		"noslash":              "noslash",
	}
	for in, want := range cases {
		if got := trailingSegment(in); got != want {
			t.Errorf("trailingSegment(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---- Ollama client (httptest stubs) ----------------------------------------

func TestNewOllamaClientNormalizesURL(t *testing.T) {
	if got := NewOllamaClient("http://host:1/").BaseURL; got != "http://host:1" {
		t.Fatalf("trailing slash not trimmed: %q", got)
	}
	if got := NewOllamaClient("").BaseURL; got != "http://localhost:11434" {
		t.Fatalf("empty URL did not default: %q", got)
	}
}

func TestOllamaEmbed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embeddings" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{0.5, 0.25}})
	}))
	defer srv.Close()

	c := NewOllamaClient(srv.URL)
	vec, err := c.Embed(context.Background(), "m", "hi")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	if len(vec) != 2 || vec[0] != 0.5 || vec[1] != 0.25 {
		t.Fatalf("unexpected vector: %#v", vec)
	}
}

func TestOllamaEmbedUsesDefaultClientWhenNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1}})
	}))
	defer srv.Close()

	c := &OllamaClient{BaseURL: srv.URL} // HTTPClient is nil
	if _, err := c.Embed(context.Background(), "m", "hi"); err != nil {
		t.Fatalf("embed with nil HTTPClient: %v", err)
	}
}

func TestOllamaEmbedErrors(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if _, err := NewOllamaClient(bad.URL).Embed(context.Background(), "m", "x"); err == nil {
		t.Fatal("expected error on non-200 status")
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer broken.Close()
	if _, err := NewOllamaClient(broken.URL).Embed(context.Background(), "m", "x"); err == nil {
		t.Fatal("expected error on malformed JSON")
	}
}

func TestOllamaOCR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"response": "extracted text"})
	}))
	defer srv.Close()

	text, err := NewOllamaClient(srv.URL).OCR(context.Background(), "llava", "AAAA")
	if err != nil {
		t.Fatalf("ocr: %v", err)
	}
	if text != "extracted text" {
		t.Fatalf("text = %q", text)
	}
}

func TestOllamaOCRErrors(t *testing.T) {
	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "model missing"})
	}))
	defer srvErr.Close()
	if _, err := NewOllamaClient(srvErr.URL).OCR(context.Background(), "llava", "AAAA"); err == nil {
		t.Fatal("expected error when the model reports an error")
	}

	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srvBad.Close()
	if _, err := NewOllamaClient(srvBad.URL).OCR(context.Background(), "llava", "AAAA"); err == nil {
		t.Fatal("expected error on non-200 status")
	}
}

func TestOllamaGenerateStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		lines := []string{
			`{"response":"Hel","done":false}`,
			`{"response":"lo","done":false}`,
			`garbage that should be skipped`,
			`{"response":"!","done":true}`,
		}
		for _, l := range lines {
			_, _ = w.Write([]byte(l + "\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	var out strings.Builder
	err := NewOllamaClient(srv.URL).GenerateStream(context.Background(), "m", "hi", func(delta string) error {
		out.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	if out.String() != "Hello!" {
		t.Fatalf("streamed = %q, want %q", out.String(), "Hello!")
	}
}

func TestOllamaGenerateStreamPropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"boom"}` + "\n"))
	}))
	defer srv.Close()
	err := NewOllamaClient(srv.URL).GenerateStream(context.Background(), "m", "x", func(string) error { return nil })
	if err == nil {
		t.Fatal("expected error to propagate from the stream")
	}
}

func TestOllamaTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]string{{"name": "a"}, {"name": "b"}},
		})
	}))
	defer srv.Close()

	names, err := NewOllamaClient(srv.URL).Tags(context.Background())
	if err != nil {
		t.Fatalf("tags: %v", err)
	}
	if len(names) != 2 || names[0] != "a" || names[1] != "b" {
		t.Fatalf("unexpected tags: %#v", names)
	}
}

func TestOllamaTagsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	if _, err := NewOllamaClient(srv.URL).Tags(context.Background()); err == nil {
		t.Fatal("expected error on non-200 tags response")
	}
}

// ---- connectors (httptest stubs) -------------------------------------------

func TestJiraConnector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if email, token, ok := r.BasicAuth(); !ok || email != "me@example.com" || token != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/api/3/myself"):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/rest/api/3/issue/PROJ-1"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"fields": map[string]any{
					"summary":     "Fix the thing",
					"description": "line one",
					"issuetype":   map[string]any{"name": "Story"},
					"status":      map[string]any{"name": "In Progress"},
					"labels":      []string{"backend"},
					"parent": map[string]any{
						"key":    "PROJ-100",
						"fields": map[string]any{"issuetype": map[string]any{"name": "Epic"}},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := JiraConnector{BaseURL: srv.URL, Email: "me@example.com", APIToken: "tok"}
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("verify: %v", err)
	}
	doc, err := c.FetchIssue(context.Background(), "PROJ-1")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if doc.ID != "PROJ-1" || doc.Metadata["provider"] != "jira" {
		t.Fatalf("unexpected document: %+v", doc.Metadata)
	}
	if doc.Metadata["epic"] != "PROJ-100" || doc.Metadata["project"] != "PROJ" {
		t.Fatalf("hierarchy not captured: %+v", doc.Metadata)
	}
	if !strings.Contains(doc.Content, "line one") {
		t.Fatalf("description missing from content: %q", doc.Content)
	}
	// An unknown issue key yields a non-200 and therefore an error.
	if _, err := c.FetchIssue(context.Background(), "PROJ-404"); err == nil {
		t.Fatal("expected error for an unknown issue")
	}
}

func TestJiraConnectorRequiresCredentials(t *testing.T) {
	if err := (JiraConnector{}).Verify(context.Background()); err == nil {
		t.Fatal("expected error without base URL and token")
	}
	if err := (JiraConnector{BaseURL: "http://x"}).Verify(context.Background()); err == nil {
		t.Fatal("expected error without token")
	}
}

func TestConfluenceConnector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/wiki/rest/api/user/current"):
			w.WriteHeader(http.StatusOK)
		case strings.Contains(r.URL.Path, "/wiki/api/v2/pages/123"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"title": "My Page",
				"body":  map[string]any{"storage": map[string]any{"value": "<p>Hello <b>world</b></p>"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := ConfluenceConnector{BaseURL: srv.URL, Email: "me@example.com", APIToken: "tok"}
	if err := c.Verify(context.Background()); err != nil {
		t.Fatalf("verify: %v", err)
	}
	doc, err := c.FetchPage(context.Background(), "123")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if !strings.Contains(doc.Content, "My Page") || !strings.Contains(doc.Content, "Hello world") {
		t.Fatalf("unexpected content: %q", doc.Content)
	}
	if strings.Contains(doc.Content, "<") {
		t.Fatalf("HTML tags were not stripped: %q", doc.Content)
	}
	if _, err := c.FetchPage(context.Background(), "404"); err == nil {
		t.Fatal("expected error for an unknown page")
	}
}

func TestConfluenceConnectorRequiresCredentials(t *testing.T) {
	if err := (ConfluenceConnector{}).Verify(context.Background()); err == nil {
		t.Fatal("expected error without base URL and token")
	}
}

func TestGitHubConnector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/repos/o/r/issues/10") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number":   10,
			"title":    "Big epic",
			"body":     "details",
			"state":    "open",
			"html_url": "https://github.com/o/r/issues/10",
			"type":     map[string]string{"name": "Epic"},
			"labels":   []map[string]string{{"name": "roadmap"}},
		})
	}))
	defer srv.Close()

	c := GitHubConnector{BaseURL: srv.URL, Token: "tok"}
	doc, err := c.FetchIssue(context.Background(), "o/r#10")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if doc.Metadata["kind"] != KindEpic {
		t.Fatalf("kind = %q, want epic", doc.Metadata["kind"])
	}
	if _, err := c.FetchIssue(context.Background(), "o/r#404"); err == nil {
		t.Fatal("expected error for an unknown issue")
	}
	if _, err := c.FetchIssue(context.Background(), "no-hash"); err == nil {
		t.Fatal("expected error for a malformed ref")
	}
	if _, err := c.FetchIssue(context.Background(), "justonepart#1"); err == nil {
		t.Fatal("expected error for a ref without owner/repo")
	}
}

func TestGitHubConnectorDefaultBase(t *testing.T) {
	if got := (GitHubConnector{}).base(); got != "https://api.github.com" {
		t.Fatalf("default base = %q", got)
	}
}

func TestGitLabConnector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/issues/7") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"iid":         7,
			"title":       "Do the thing",
			"description": "body",
			"state":       "opened",
			"web_url":     "https://gitlab.com/g/p/-/issues/7",
			"labels":      []string{"backend"},
			"epic":        map[string]int{"iid": 3},
		})
	}))
	defer srv.Close()

	c := GitLabConnector{BaseURL: srv.URL, Token: "tok"}
	doc, err := c.FetchIssue(context.Background(), "g/p#7")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if doc.Metadata["epic"] != "g/p&3" {
		t.Fatalf("epic = %q, want g/p&3", doc.Metadata["epic"])
	}
	if _, err := c.FetchIssue(context.Background(), "g/p#404"); err == nil {
		t.Fatal("expected error for an unknown issue")
	}
}

func TestGitLabConnectorDefaultBase(t *testing.T) {
	if got := (GitLabConnector{}).base(); got != "https://gitlab.com" {
		t.Fatalf("default base = %q", got)
	}
}

func TestTrelloConnector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/1/cards/abc123") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "abc123",
			"name":   "EPIC: Platform rewrite",
			"desc":   "umbrella",
			"url":    "https://trello.com/c/abc123",
			"closed": false,
			"labels": []map[string]string{{"name": "Roadmap"}},
			"board":  map[string]string{"name": "Delivery"},
		})
	}))
	defer srv.Close()

	c := TrelloConnector{BaseURL: srv.URL, Key: "k", Token: "t"}
	doc, err := c.FetchCard(context.Background(), "abc123")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if doc.Metadata["kind"] != KindEpic || doc.Metadata["project"] != "Delivery" {
		t.Fatalf("unexpected metadata: %+v", doc.Metadata)
	}
	if _, err := c.FetchCard(context.Background(), "  "); err == nil {
		t.Fatal("expected error for an empty card id")
	}
	if _, err := c.FetchCard(context.Background(), "missing"); err == nil {
		t.Fatal("expected error for an unknown card")
	}
}

func TestTrelloConnectorDefaultBase(t *testing.T) {
	if got := (TrelloConnector{}).base(); got != "https://api.trello.com" {
		t.Fatalf("default base = %q", got)
	}
}

// ---- extraction branches ----------------------------------------------------

func TestExtractTextPassThroughTypes(t *testing.T) {
	p := NewPipeline("")
	for _, typ := range []string{"text", "jira", "confluence", "github", "gitlab", "trello"} {
		if err := p.ExtractText(context.Background(), &Document{ID: "d", Type: typ, Content: "x"}, DefaultBuildOptions()); err != nil {
			t.Errorf("%s: unexpected error: %v", typ, err)
		}
		if err := p.ExtractText(context.Background(), &Document{ID: "d", Type: typ}, DefaultBuildOptions()); err == nil {
			t.Errorf("%s: expected error for empty content", typ)
		}
	}
}

func TestExtractTextPDFWithInlineContent(t *testing.T) {
	p := NewPipeline("")
	doc := &Document{ID: "p", Type: "pdf", Content: "already extracted"}
	if err := p.ExtractText(context.Background(), doc, DefaultBuildOptions()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Content != "already extracted" {
		t.Fatalf("content changed: %q", doc.Content)
	}
}

func TestExtractPDFMissingSource(t *testing.T) {
	p := NewPipeline("")
	if err := p.ExtractText(context.Background(), &Document{ID: "p", Type: "pdf"}, DefaultBuildOptions()); err == nil {
		t.Fatal("expected error for a pdf without a source path")
	}
}

func TestExtractPDFUnreadableSource(t *testing.T) {
	p := NewPipeline("")
	doc := &Document{ID: "p", Type: "pdf", Source: filepath.Join(t.TempDir(), "missing.pdf")}
	if err := p.ExtractText(context.Background(), doc, DefaultBuildOptions()); err == nil {
		t.Fatal("expected error for a missing pdf file")
	}
}

func TestExtractPDFWithSourceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4 stub"), 0o600); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}
	p := NewPipeline("")
	doc := &Document{ID: "p", Type: "pdf", Source: path}
	err := p.ExtractText(context.Background(), doc, DefaultBuildOptions())
	// The result depends on whether pdftotext is installed; assert only the
	// deterministic part: a missing tool must surface as an error.
	if _, lookErr := exec.LookPath("pdftotext"); lookErr != nil && err == nil {
		t.Fatal("expected an error when pdftotext is not installed")
	}
}

func TestExtractTextImageRequiresData(t *testing.T) {
	p := NewPipeline("")
	if err := p.ExtractText(context.Background(), &Document{ID: "img", Type: "image"}, DefaultBuildOptions()); err == nil {
		t.Fatal("expected error for an image without data")
	}
}

func TestExtractTextImageVision(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	doc := &Document{ID: "img", Type: "image", Content: base64.StdEncoding.EncodeToString([]byte("raw"))}
	opts := DefaultBuildOptions()
	opts.OCREngine = "vision"
	if err := p.ExtractText(context.Background(), doc, opts); err != nil {
		t.Fatalf("vision extract: %v", err)
	}
	if doc.Content != "vision text" {
		t.Fatalf("content = %q, want %q", doc.Content, "vision text")
	}
}

// ---- pipeline + store -------------------------------------------------------

// newFakeOllama returns an httptest server that answers the two endpoints the
// pipeline needs, without any real Ollama.
func newFakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1, 0, 0}})
		case "/api/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{"response": "vision text", "done": true})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestPipelineBuildAndPersist(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	opts := DefaultBuildOptions()
	opts.EmbeddingModel = "test-model"

	doc := &Document{ID: "d1", Type: "text", Content: "hello world", Scope: Scope{ID: "public"}}
	chunks, err := p.Build(context.Background(), doc, opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(chunks) != 1 || chunks[0].ID != "d1#0" {
		t.Fatalf("unexpected chunks: %#v", chunks)
	}
	if len(chunks[0].Embedding) != 3 || chunks[0].Embedding[0] != 1 {
		t.Fatalf("embedding not stored: %#v", chunks[0].Embedding)
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	info, err := p.Persist(context.Background(), st, doc, opts)
	if err != nil {
		t.Fatalf("persist: %v", err)
	}
	if info.ID != "d1" || info.Chunks != 1 {
		t.Fatalf("unexpected info: %+v", info)
	}

	docs, err := st.ListDocuments()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(docs) != 1 || docs[0].ID != "d1" {
		t.Fatalf("unexpected documents: %+v", docs)
	}
	n, err := st.CountChunks()
	if err != nil || n != 1 {
		t.Fatalf("count chunks = %d, err = %v", n, err)
	}

	hits, err := st.Search([]float32{1, 0, 0}, nil, 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 || hits[0].DocumentID != "d1" {
		t.Fatalf("unexpected hits: %+v", hits)
	}

	if err := st.DeleteDocument("d1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	docs, err = st.ListDocuments()
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(docs) != 0 {
		t.Fatalf("document not deleted: %+v", docs)
	}
}

func TestPipelineBuildEmbedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	p := NewPipeline(srv.URL)
	_, err := p.Build(context.Background(), &Document{ID: "d", Type: "text", Content: "x"}, BuildOptions{EmbeddingModel: "m"})
	if err == nil {
		t.Fatal("expected error when embedding fails")
	}
}

func TestPipelineBuildRejectsEmptyText(t *testing.T) {
	p := NewPipeline("")
	_, err := p.Build(context.Background(), &Document{ID: "d", Type: "text", Content: "   "}, DefaultBuildOptions())
	if err == nil {
		t.Fatal("expected error for whitespace-only content")
	}
}
