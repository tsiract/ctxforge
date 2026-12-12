// Package rag implements a local, retrieval-augmented pipeline: extract text
// from documents, split it into overlapping chunks, and produce embeddings via
// a local Ollama server. It performs no network calls of its own.
package rag

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsiract/ctxforge/internal/store"
)

// Scope controls who may retrieve a document or chunk. An empty role list means
// the content is public within the project.
type Scope struct {
	ID    string   `json:"id"`
	Roles []string `json:"roles"`
}

// Document is an input to the pipeline, from a file or an external tool.
type Document struct {
	ID        string            `json:"id"`
	Source    string            `json:"source"`
	Type      string            `json:"type"` // text, pdf, image, jira, confluence
	Content   string            `json:"content"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	Scope     Scope             `json:"scope"`
	CreatedAt time.Time         `json:"created_at"`
}

// Chunk is one embedded slice of a document.
type Chunk struct {
	ID         string
	DocumentID string
	Content    string
	Embedding  []float32
	Scope      Scope
	Ord        int
}

// Pipeline turns documents into embedded chunks using a local Ollama server.
type Pipeline struct {
	Ollama *OllamaClient
}

// NewPipeline builds a pipeline rooted at an Ollama URL.
func NewPipeline(ollamaURL string) *Pipeline {
	return &Pipeline{Ollama: NewOllamaClient(ollamaURL)}
}

// BuildOptions tune extraction and chunking.
type BuildOptions struct {
	EmbeddingModel string
	OCREngine      string // "plain" (local tesseract image→text) or "vision" (Ollama vision model)
	OCRModel       string
	ChunkSize      int
	Overlap        int
}

// DefaultBuildOptions returns sensible defaults for code and prose. The default
// OCR engine is the local image-to-text one, which is deterministic and needs no
// model; switch to a vision model only when a description is required.
func DefaultBuildOptions() BuildOptions {
	return BuildOptions{
		EmbeddingModel: "nomic-embed-text",
		OCREngine:      "plain",
		OCRModel:       "llava",
		ChunkSize:      1200,
		Overlap:        200,
	}
}

// ExtractText fills Document.Content for non-text inputs: PDF via pdftotext and
// images via the local image-to-text engine or a vision model.
func (p *Pipeline) ExtractText(ctx context.Context, doc *Document, opts BuildOptions) error {
	switch doc.Type {
	case "text", "jira", "confluence", "github", "gitlab", "trello":
		if doc.Content == "" {
			return fmt.Errorf("%s document has no content", doc.Type)
		}
		return nil
	case "pdf":
		if doc.Content != "" {
			return nil
		}
		return extractPDF(ctx, doc)
	case "image":
		if doc.Content == "" {
			return fmt.Errorf("image document has no data")
		}
		if opts.OCREngine == "vision" {
			ocrModel := opts.OCRModel
			if ocrModel == "" {
				ocrModel = "llava"
			}
			text, err := p.Ollama.OCR(ctx, ocrModel, doc.Content)
			if err != nil {
				return err
			}
			doc.Content = text
			return nil
		}
		text, err := OCRPlain(ctx, doc.Content)
		if err != nil {
			return err
		}
		doc.Content = text
		return nil
	default:
		return fmt.Errorf("unsupported document type: %q", doc.Type)
	}
}

// extractPDF shells out to pdftotext when available.
func extractPDF(ctx context.Context, doc *Document) error {
	if doc.Source == "" {
		return fmt.Errorf("pdf document has no source path")
	}
	if _, err := os.Stat(doc.Source); err != nil {
		return fmt.Errorf("pdf source not accessible: %w", err)
	}
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return fmt.Errorf("pdftotext is required for PDF extraction but was not found on PATH")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-layout", doc.Source, "-").Output()
	if err != nil {
		return fmt.Errorf("pdftotext failed: %w", err)
	}
	doc.Content = string(out)
	return nil
}

// DecodeImageBase64 converts raw image bytes to the base64 form Ollama expects.
func DecodeImageBase64(raw []byte) string {
	return base64.StdEncoding.EncodeToString(raw)
}

// Split breaks text into overlapping chunks on paragraph and sentence
// boundaries, falling back to a hard cut for very long runs of text.
func Split(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if size <= 0 {
		size = 1200
	}
	if overlap < 0 || overlap >= size {
		overlap = size / 6
	}
	if utf8.RuneCountInString(text) <= size {
		return []string{text}
	}

	runes := []rune(text)
	var chunks []string
	start := 0
	for start < len(runes) {
		end := start + size
		if end >= len(runes) {
			chunks = append(chunks, strings.TrimSpace(string(runes[start:])))
			break
		}
		cut := boundary(runes, start, end)
		chunks = append(chunks, strings.TrimSpace(string(runes[start:cut])))
		next := cut - overlap
		if next <= start {
			next = cut
		}
		start = next
	}
	// Drop empty chunks that can appear after trimming.
	out := chunks[:0]
	for _, c := range chunks {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

// boundary finds a clean split point at or before end: a blank line, a newline,
// or a sentence terminator, whichever is closest without dropping content.
func boundary(runes []rune, start, end int) int {
	limit := end - (end-start)/3 // never cut more than a third short
	for _, marker := range []rune{'\n'} {
		for i := end - 1; i > limit; i-- {
			if runes[i] == marker {
				return i + 1
			}
		}
	}
	for _, marker := range []rune{'.', '!', '?', '。', '！', '？'} {
		for i := end - 1; i > limit; i-- {
			if runes[i] == marker {
				return i + 1
			}
		}
	}
	return end
}

// Build extracts, splits and embeds a document into ready-to-store chunks.
func (p *Pipeline) Build(ctx context.Context, doc *Document, opts BuildOptions) ([]Chunk, error) {
	if err := p.ExtractText(ctx, doc, opts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(doc.Content) == "" {
		return nil, fmt.Errorf("document %q produced no extractable text", doc.ID)
	}
	pieces := Split(doc.Content, opts.ChunkSize, opts.Overlap)
	chunks := make([]Chunk, 0, len(pieces))
	for i, piece := range pieces {
		vec, err := p.Ollama.Embed(ctx, opts.EmbeddingModel, piece)
		if err != nil {
			return nil, fmt.Errorf("embedding chunk %d: %w", i, err)
		}
		chunks = append(chunks, Chunk{
			ID:         fmt.Sprintf("%s#%d", doc.ID, i),
			DocumentID: doc.ID,
			Content:    piece,
			Embedding:  vec,
			Scope:      doc.Scope,
			Ord:        i,
		})
	}
	return chunks, nil
}

// Persist builds a document and writes its chunks through the given store. It is
// the single indexing path shared by the CLI and the local dev UI.
func (p *Pipeline) Persist(ctx context.Context, st *store.Store, doc *Document, opts BuildOptions) (store.DocumentInfo, error) {
	chunks, err := p.Build(ctx, doc, opts)
	if err != nil {
		return store.DocumentInfo{}, err
	}
	scope := store.Scope{ID: doc.Scope.ID, Roles: doc.Scope.Roles}
	stored := make([]store.Chunk, len(chunks))
	for i, c := range chunks {
		stored[i] = store.Chunk{
			ID:         c.ID,
			DocumentID: c.DocumentID,
			Content:    c.Content,
			Embedding:  c.Embedding,
			Scope:      scope,
			Ord:        c.Ord,
		}
	}
	info := store.DocumentInfo{
		ID:        doc.ID,
		Source:    doc.Source,
		Type:      doc.Type,
		Scope:     scope,
		Chunks:    len(stored),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Metadata:  doc.Metadata,
	}
	if err := st.SaveDocument(info, stored); err != nil {
		return store.DocumentInfo{}, err
	}
	return info, nil
}
