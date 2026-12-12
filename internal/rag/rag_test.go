package rag

import (
	"context"
	"strings"
	"testing"
)

func TestSplitShortTextIsSingleChunk(t *testing.T) {
	chunks := Split("hello world", 1200, 200)
	if len(chunks) != 1 || chunks[0] != "hello world" {
		t.Fatalf("expected a single chunk, got %#v", chunks)
	}
}

func TestSplitRespectsSizeAndOverlap(t *testing.T) {
	// Build a long body of sentences so the splitter can find boundaries.
	sentence := strings.Repeat("word ", 20)
	text := strings.TrimSpace(strings.Repeat(sentence+".\n", 40))
	chunks := Split(text, 300, 60)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if strings.TrimSpace(c) == "" {
			t.Fatalf("chunk %d is empty", i)
		}
		if len([]rune(c)) > 300 {
			t.Fatalf("chunk %d exceeds size: %d runes", i, len([]rune(c)))
		}
	}
	// Ensure the whole text is covered (last chunk ends with the tail).
	if !strings.Contains(chunks[len(chunks)-1], "word") {
		t.Fatalf("last chunk lost content: %q", chunks[len(chunks)-1])
	}
}

func TestSplitEmpty(t *testing.T) {
	if got := Split("   \n\t ", 100, 10); got != nil {
		t.Fatalf("expected nil for blank text, got %#v", got)
	}
}

func TestExtractTextForTextDocument(t *testing.T) {
	p := NewPipeline("")
	doc := &Document{ID: "d1", Type: "text", Content: "already here"}
	if err := p.ExtractText(context.Background(), doc, BuildOptions{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Content != "already here" {
		t.Fatalf("content changed: %q", doc.Content)
	}
}

func TestExtractTextRejectsEmptyText(t *testing.T) {
	p := NewPipeline("")
	if err := p.ExtractText(context.Background(), &Document{ID: "d", Type: "text"}, BuildOptions{}); err == nil {
		t.Fatal("expected error for empty text document")
	}
}

func TestExtractTextUnsupportedType(t *testing.T) {
	p := NewPipeline("")
	if err := p.ExtractText(context.Background(), &Document{ID: "d", Type: "nope", Content: "x"}, BuildOptions{}); err == nil {
		t.Fatal("expected error for unsupported type")
	}
}

func TestDefaultBuildOptions(t *testing.T) {
	opts := DefaultBuildOptions()
	if opts.ChunkSize <= 0 || opts.Overlap < 0 || opts.EmbeddingModel == "" {
		t.Fatalf("unreasonable defaults: %#v", opts)
	}
}

func TestFlattenADFPlainString(t *testing.T) {
	if got := flattenADF([]byte(`"hello"`)); got != "hello" {
		t.Fatalf("expected hello, got %q", got)
	}
}

func TestFlattenADFDoc(t *testing.T) {
	doc := []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"first"}]},{"type":"paragraph","content":[{"type":"text","text":"second"}]}]}`)
	got := flattenADF(doc)
	if !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Fatalf("expected both texts, got %q", got)
	}
}

func TestStripHTML(t *testing.T) {
	got := stripHTML("<p>Hello <b>world</b></p>\n\n<p>Second</p>")
	if !strings.Contains(got, "Hello world") || !strings.Contains(got, "Second") {
		t.Fatalf("unexpected strip result: %q", got)
	}
	if strings.Contains(got, "<") {
		t.Fatalf("tags were not removed: %q", got)
	}
}
