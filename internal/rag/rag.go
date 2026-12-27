// Package rag implements a local, retrieval-augmented pipeline: extract text
// from documents, split it into overlapping chunks, and produce embeddings via
// a local LLM server that speaks the Ollama HTTP API. It performs no network
// calls of its own.
package rag

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/tsiract/ctxforge/internal/store"
)

// EmbeddingVersion identifies the embedding payload/index layout. It is
// recorded alongside the model and dimension so a layout change is detectable.
// Bump it only when the meaning of a stored embedding or its payload changes.
const EmbeddingVersion = 1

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

// Chunk is one embedded slice of a document. Metadata is optional per-chunk
// provenance (e.g. a Go symbol's package, kind and line range); it is merged
// onto the document metadata when the chunk is stored.
type Chunk struct {
	ID         string
	DocumentID string
	Content    string
	Embedding  []float32
	Scope      Scope
	Ord        int
	Metadata   map[string]string
}

// Pipeline turns documents into embedded chunks using the configured embedding
// backend.
type Pipeline struct {
	LLM *LLMClient
	// embedCfg is the resolved embedding selection. It supplies the default
	// model when a caller does not pass one; the zero value keeps the local
	// Ollama default.
	embedCfg EmbedConfig
}

// NewPipeline builds a pipeline rooted at a local LLM URL (the Ollama path).
func NewPipeline(llmURL string) *Pipeline {
	return &Pipeline{LLM: NewLLMClient(llmURL)}
}

// NewPipelineWithEmbed builds a pipeline whose embedding calls go to the
// configured provider (Ollama, Gemini, Cloudflare Workers AI, Jina AI or any
// OpenAI-compatible endpoint).
func NewPipelineWithEmbed(cfg EmbedConfig) *Pipeline {
	cfg = cfg.Normalize()
	return &Pipeline{LLM: NewLLMClientEmbed(cfg), embedCfg: cfg}
}

// NewPipelineWithRouter builds a pipeline whose embeddings are dispatched
// across an ordered chain of providers, with the configured strategy and a
// usage ledger. llmURL is the local Ollama URL also used for the chat,
// vision-OCR and model-listing endpoints; a local Ollama chain entry with no
// base URL of its own inherits it, so --ollama / OLLAMA_URL steers local
// embeddings too and a stub server keeps working in tests.
func NewPipelineWithRouter(rc RouterConfig, llmURL string) (*Pipeline, error) {
	if strings.TrimSpace(llmURL) == "" {
		llmURL = ollamaDefaultURL
	}
	chain := append([]EmbedConfig(nil), rc.Chain...)
	if len(chain) == 0 {
		chain = []EmbedConfig{{Provider: ProviderOllama, BaseURL: llmURL}}
	} else {
		for i := range chain {
			p := strings.ToLower(strings.TrimSpace(chain[i].Provider))
			if p != "" && p != ProviderOllama {
				continue
			}
			// Normalize may already have filled the Ollama default; treat that
			// as "unset" so the resolved OLLAMA_URL applies, while still
			// honouring an explicit endpoint override.
			if b := strings.TrimSpace(chain[i].BaseURL); b == "" || b == ollamaDefaultURL {
				chain[i].BaseURL = llmURL
			}
		}
	}
	rc.Chain = chain
	embedder, err := newRouterEmbedder(rc)
	if err != nil {
		return nil, err
	}
	p := &Pipeline{LLM: NewLLMClientWith(llmURL, embedder)}
	// A local Ollama chain entry follows the client's live base URL, so a
	// runtime change to the LLM endpoint (the settings API, or a test stub)
	// steers embeddings too, not just the chat/OCR endpoints.
	embedder.localURL = func() string { return p.LLM.BaseURL }
	p.embedCfg = chain[0].Normalize()
	return p, nil
}

// EmbeddingModel is the model the pipeline embeds with when a caller does not
// override it. It is the configured model, or the local Ollama default.
func (p *Pipeline) EmbeddingModel() string {
	if p.embedCfg.Model != "" {
		return p.embedCfg.Model
	}
	return ollamaDefaultModel
}

// BuildOptions tune extraction and chunking.
type BuildOptions struct {
	EmbeddingModel string
	OCREngine      string // "plain" (local image→text), "vision" (local LLM vision model) or "cloud" (paid provider)
	OCRModel       string
	// CloudOCR configures the opt-in paid/cloud vision OCR provider used when
	// OCREngine is "cloud". The image is sent to it only when the user selects
	// that engine.
	CloudOCR  CloudOCRConfig
	ChunkSize int
	Overlap   int
	// EmbedConcurrency bounds how many embedding requests run at once. It
	// keeps a large document from firing one request per chunk serially while
	// never spawning an unbounded number of goroutines.
	EmbedConcurrency int
	// EmbedBatchSize is how many chunks are embedded in one /api/embed request
	// when the server supports it. One falls back to a per-chunk request.
	EmbedBatchSize int
}

// DefaultBuildOptions returns sensible defaults for code and prose. The default
// OCR engine is the local image-to-text one, which is deterministic and needs no
// model; switch to a vision model only when a description is required.
func DefaultBuildOptions() BuildOptions {
	return BuildOptions{
		EmbeddingModel:   "nomic-embed-text",
		OCREngine:        "plain",
		OCRModel:         "llava",
		ChunkSize:        1200,
		Overlap:          200,
		EmbedConcurrency: 4,
		EmbedBatchSize:   16,
	}
}

// ExtractText fills Document.Content for non-text inputs: PDF via pdftotext and
// images via the local image-to-text engine or a vision model.
func (p *Pipeline) ExtractText(ctx context.Context, doc *Document, opts BuildOptions) error {
	switch doc.Type {
	case "text", "go", "jira", "confluence", "github", "gitlab", "trello":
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
		switch opts.OCREngine {
		case "vision":
			ocrModel := opts.OCRModel
			if ocrModel == "" {
				ocrModel = "llava"
			}
			text, err := p.LLM.OCR(ctx, ocrModel, doc.Content)
			if err != nil {
				return err
			}
			doc.Content = text
		case "cloud":
			text, err := OCRCloud(ctx, opts.CloudOCR, doc.Content)
			if err != nil {
				return err
			}
			doc.Content = text
		default:
			text, err := OCRPlain(ctx, doc.Content)
			if err != nil {
				return err
			}
			doc.Content = text
		}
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

// DecodeImageBase64 converts raw image bytes to the base64 form the local LLM
// and cloud vision APIs expect.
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
// Extraction and chunking are deterministic; only the embedding step talks to
// the model. Chunks are embedded with a bounded pool of workers, batched when
// the server supports it, and returned in input order.
func (p *Pipeline) Build(ctx context.Context, doc *Document, opts BuildOptions) ([]Chunk, error) {
	if err := p.ExtractText(ctx, doc, opts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(doc.Content) == "" {
		return nil, fmt.Errorf("document %q produced no extractable text", doc.ID)
	}
	pieces := p.pieces(doc, opts)
	embeddings, err := p.embedPieces(ctx, opts.EmbeddingModel, pieces, opts.EmbedConcurrency, opts.EmbedBatchSize)
	if err != nil {
		return nil, fmt.Errorf("embed document %q: %w", doc.ID, err)
	}
	chunks := make([]Chunk, 0, len(pieces))
	for i, piece := range pieces {
		chunks = append(chunks, Chunk{
			ID:         fmt.Sprintf("%s#%d", doc.ID, i),
			DocumentID: doc.ID,
			Content:    piece.text,
			Embedding:  embeddings[i],
			Scope:      doc.Scope,
			Ord:        i,
			Metadata:   piece.meta,
		})
	}
	return chunks, nil
}

// piece is one unit to embed: its text and any per-chunk metadata. A Go
// document yields one piece per declaration; everything else is text chunked.
type piece struct {
	text string
	meta map[string]string
}

// pieces splits a document into embeddable units. A Go source document is
// split on its declarations so each chunk is a whole symbol with its package,
// kind and line range preserved; any other document keeps the plain overlap
// chunking. Only Go has a structural parser today, so no other language is
// claimed to.
func (p *Pipeline) pieces(doc *Document, opts BuildOptions) []piece {
	if doc.Type == "go" || strings.HasSuffix(strings.ToLower(doc.Source), ".go") {
		if syms, err := GoSymbols(doc.Source, doc.Content); err == nil && len(syms) > 0 {
			out := make([]piece, 0, len(syms))
			for _, s := range syms {
				out = append(out, piece{text: s.Content, meta: s.Metadata()})
			}
			return out
		}
		// A file that does not parse cleanly falls back to text chunking so a
		// malformed source never blocks indexing.
	}
	texts := Split(doc.Content, opts.ChunkSize, opts.Overlap)
	out := make([]piece, len(texts))
	for i, t := range texts {
		out[i] = piece{text: t}
	}
	return out
}

// embedPieces embeds the pieces with a bounded pool of workers, using one
// batched request per range when the server supports /api/embed and falling
// back to one request per piece when it does not. It preserves input order,
// honours context cancellation, and returns the first failure.
func (p *Pipeline) embedPieces(ctx context.Context, model string, pieces []piece, concurrency, batch int) ([][]float32, error) {
	out := make([][]float32, len(pieces))
	if len(pieces) == 0 {
		return out, nil
	}
	if concurrency <= 0 {
		concurrency = 1
	}
	if batch <= 0 {
		batch = 1
	}
	var useBatch atomic.Bool
	useBatch.Store(batch > 1)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	fail := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
		cancel()
	}
	// Each range is disjoint, so writing its slice of out is race-free.
	embedRange := func(start, end int) error {
		if useBatch.Load() {
			inputs := make([]string, 0, end-start)
			for i := start; i < end; i++ {
				inputs = append(inputs, pieces[i].text)
			}
			vecs, err := p.LLM.EmbedBatch(ctx, model, inputs)
			if err == nil {
				copy(out[start:end], vecs)
				return nil
			}
			if !errors.Is(err, errEmbedBatchUnsupported) {
				return err
			}
			// The server has no batch endpoint: stop trying it for the rest.
			useBatch.Store(false)
		}
		for i := start; i < end; i++ {
			v, err := p.LLM.Embed(ctx, model, pieces[i].text)
			if err != nil {
				return err
			}
			out[i] = v
		}
		return nil
	}

	workers := concurrency
	if workers > len(pieces) {
		workers = len(pieces)
	}
	jobs := make(chan [2]int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for span := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := embedRange(span[0], span[1]); err != nil {
					fail(err)
					return
				}
			}
		}()
	}
	for start := 0; start < len(pieces); start += batch {
		end := start + batch
		if end > len(pieces) {
			end = len(pieces)
		}
		select {
		case jobs <- [2]int{start, end}:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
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
			Metadata:   c.Metadata,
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
	// Record the embedding identity so retrieval knows which collection this
	// data belongs to and can detect a model or dimension change.
	recordEmbeddingIdentity(st, opts.EmbeddingModel, stored)
	return info, nil
}

// recordEmbeddingIdentity stores the model, vector dimension and payload
// version the freshly embedded chunks were produced with. The value is only
// written when the chunks carry a usable embedding, so a failed embedding can
// never record a bogus dimension. Writes are best-effort: the authoritative
// copy still lives on the chunks themselves.
func recordEmbeddingIdentity(st *store.Store, model string, chunks []store.Chunk) {
	dim := 0
	for _, c := range chunks {
		if len(c.Embedding) > 0 {
			dim = len(c.Embedding)
			break
		}
	}
	if dim <= 0 || model == "" {
		return
	}
	_ = st.SetKV("embeddingModel", model)
	_ = st.SetKV("embeddingDim", strconv.Itoa(dim))
	_ = st.SetKV("embeddingVersion", strconv.Itoa(EmbeddingVersion))
}
