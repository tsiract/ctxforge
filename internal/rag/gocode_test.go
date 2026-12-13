package rag

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/store"
)

const sampleGo = `package sample

import (
	"context"
	"fmt"
)

// Greeter greets.
type Greeter interface {
	Greet(ctx context.Context) string
}

type Worker struct{ n int }

const maxRetries = 3

var defaultName = "x"

func Run(ctx context.Context) string { return fmt.Sprint(maxRetries) }

func (w *Worker) Start() {}
`

func symbolsByName(syms []GoSymbol) map[string]GoSymbol {
	m := make(map[string]GoSymbol, len(syms))
	for _, s := range syms {
		m[s.Name] = s
	}
	return m
}

func TestGoSymbolsExtractsDeclarations(t *testing.T) {
	syms, err := GoSymbols("sample.go", sampleGo)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(syms) != 6 {
		t.Fatalf("got %d symbols, want 6: %+v", len(syms), syms)
	}
	byName := symbolsByName(syms)

	cases := []struct {
		name, kind, receiver string
	}{
		{"Greeter", "interface", ""},
		{"Worker", "type", ""},
		{"maxRetries", "constant", ""},
		{"defaultName", "variable", ""},
		{"Run", "function", ""},
		{"Start", "method", "*Worker"},
	}
	for _, c := range cases {
		s, ok := byName[c.name]
		if !ok {
			t.Fatalf("symbol %q missing", c.name)
		}
		if s.Kind != c.kind || s.Receiver != c.receiver {
			t.Fatalf("%s: kind=%q receiver=%q, want kind=%q receiver=%q", c.name, s.Kind, s.Receiver, c.kind, c.receiver)
		}
		if s.Package != "sample" {
			t.Fatalf("%s: package=%q", c.name, s.Package)
		}
		if s.Path != "sample.go" {
			t.Fatalf("%s: path=%q", c.name, s.Path)
		}
		if s.StartLine <= 0 || s.EndLine < s.StartLine {
			t.Fatalf("%s: bad line range %d-%d", c.name, s.StartLine, s.EndLine)
		}
		if !strings.Contains(s.Content, c.name) {
			t.Fatalf("%s: content does not contain the declaration:\n%s", c.name, s.Content)
		}
	}

	// The file's imports are attached to every symbol as dependencies.
	run := byName["Run"]
	want := map[string]bool{"context": true, "fmt": true}
	for _, imp := range run.Imports {
		delete(want, imp)
	}
	if len(want) != 0 {
		t.Fatalf("Run did not carry all imports: have %v", run.Imports)
	}

	// The method's content is exactly its source span, brace included.
	start := byName["Start"]
	if !strings.Contains(start.Content, "func (w *Worker) Start() {}") {
		t.Fatalf("method content = %q", start.Content)
	}
}

func TestGoSymbolsRejectsUnparseableSource(t *testing.T) {
	if _, err := GoSymbols("broken.go", "func broken( {"); err == nil {
		t.Fatal("expected a parse error for invalid source")
	}
}

func TestGoSymbolMetadata(t *testing.T) {
	syms, err := GoSymbols("sample.go", sampleGo)
	if err != nil {
		t.Fatal(err)
	}
	start := symbolsByName(syms)["Start"]
	md := start.Metadata()
	if md["language"] != "go" || md["symbol"] != "Start" || md["symbol_kind"] != "method" {
		t.Fatalf("unexpected metadata: %v", md)
	}
	if md["receiver"] != "*Worker" || md["package"] != "sample" || md["path"] != "sample.go" {
		t.Fatalf("unexpected metadata: %v", md)
	}
	if md["start_line"] == "" || md["end_line"] == "" {
		t.Fatalf("line range missing: %v", md)
	}
}

func TestBuildIndexesGoBySymbol(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	p := NewPipeline(srv.URL)
	opts := DefaultBuildOptions()
	opts.EmbeddingModel = "m"
	doc := &Document{ID: "sample.go", Source: "sample.go", Type: "go", Content: sampleGo}
	chunks, err := p.Build(context.Background(), doc, opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(chunks) != 6 {
		t.Fatalf("got %d chunks, want one per symbol (6)", len(chunks))
	}
	seen := map[string]bool{}
	for _, c := range chunks {
		sym := c.Metadata["symbol"]
		if sym == "" || c.Metadata["language"] != "go" {
			t.Fatalf("chunk %s lost its symbol metadata: %v", c.ID, c.Metadata)
		}
		if !strings.Contains(c.Content, sym) {
			t.Fatalf("chunk for %s does not contain the symbol source", sym)
		}
		seen[sym] = true
	}
	if !seen["Run"] || !seen["Start"] || !seen["Greeter"] {
		t.Fatalf("missing expected symbols: %v", seen)
	}
}

func TestGoSymbolMetadataReachesStore(t *testing.T) {
	srv := newFakeOllama(t)
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "go.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	p := NewPipeline(srv.URL)
	opts := DefaultBuildOptions()
	opts.EmbeddingModel = "m"
	doc := &Document{ID: "sample.go", Source: "sample.go", Type: "go", Content: sampleGo}
	if _, err := p.Persist(context.Background(), st, doc, opts); err != nil {
		t.Fatalf("persist: %v", err)
	}
	records, err := st.ChunksByDocument("sample.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 6 {
		t.Fatalf("got %d stored chunks, want 6", len(records))
	}
	found := false
	for _, r := range records {
		if r.Metadata["symbol"] == "Run" {
			found = true
			if r.Metadata["symbol_kind"] != "function" {
				t.Fatalf("symbol_kind = %q", r.Metadata["symbol_kind"])
			}
		}
	}
	if !found {
		t.Fatal("the symbol metadata did not survive the store round-trip")
	}
}
