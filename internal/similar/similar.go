// Package similar builds a small local lexical index of a repository and ranks
// files by similarity to a text query. It uses the standard library only:
// signed feature hashing over TF-IDF weighted tokens, plus a built-in synonym
// lexicon that maps interchangeable words (auth/login, cache/memcached, ...) to
// a shared concept for extra recall. There is no model, no network call and no
// source parsing, so it works for any language.
package similar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const (
	// SchemaVersion changes when the cache layout or the algorithm changes.
	SchemaVersion = 2
	// Dim is the number of hash buckets. Collisions are acceptable because
	// ranking only needs relative order.
	Dim = 1024
	// keepTerms is the number of buckets kept per file after scoring.
	keepTerms = 96
	// maxFileBytes bounds one indexed file.
	maxFileBytes = 256 << 10
	// maxTokens bounds the work spent on one file.
	maxTokens = 30000
	// defaultMaxFiles bounds the walk.
	defaultMaxFiles = 20000
)

// Term is one bucket and its raw token count.
type Term struct {
	B int `json:"b"`
	C int `json:"c"`
}

// Entry is one indexed file. Size and ModTime allow a cheap reuse test.
type Entry struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time"`
	SHA256  string `json:"sha256"`
	Terms   []Term `json:"terms"`
}

// Stats reports what the build did.
type Stats struct {
	Files    int   `json:"files"`
	Indexed  int   `json:"indexed"`
	Reused   int   `json:"reused"`
	Skipped  int   `json:"skipped"`
	Bytes    int64 `json:"bytes"`
	CacheHit bool  `json:"cache_used"`
}

// Index is the on-disk cache and the in-memory query structure.
type Index struct {
	Schema int     `json:"schema"`
	Dim    int     `json:"dim"`
	Method string  `json:"method"`
	Root   string  `json:"root"`
	Built  string  `json:"built"`
	Files  []Entry `json:"files"`
	Stats  Stats   `json:"stats"`

	idf  []float32
	vecs [][]pair
}

type pair struct {
	b int
	w float32
}

// Hit is one ranked file.
type Hit struct {
	Path  string  `json:"path"`
	Score float64 `json:"score"`
}

// Options bounds the build.
type Options struct {
	MaxFiles int
	Cache    string
}

// CachePath returns the default cache file for a root.
func CachePath(root string) string {
	return filepath.Join(root, ".ai-context", "cache", "similar.json")
}

// Files lists candidate files under root with the same skip rules as extract.
func Files(root string, maxFiles int) ([]string, error) {
	if maxFiles <= 0 {
		maxFiles = defaultMaxFiles
	}
	paths := []string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(paths) >= maxFiles {
			return fs.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		paths = append(paths, filepath.ToSlash(strings.TrimPrefix(p, root+string(os.PathSeparator))))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "Pods": true, "build": true,
	"dist": true, ".build": true, "target": true, ".gradle": true, ".next": true,
	".nuxt": true, ".venv": true, "venv": true, "__pycache__": true, "DerivedData": true,
	".ai-context": true, ".idea": true, ".cache": true, ".tox": true, ".mypy_cache": true,
	"bin": true, "obj": true, ".terraform": true, "coverage": true,
}

var textExt = map[string]bool{
	".md": true, ".mdx": true, ".txt": true, ".rst": true, ".adoc": true, ".go": true,
	".ts": true, ".tsx": true, ".mts": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	".py": true, ".rs": true, ".php": true, ".rb": true, ".java": true, ".kt": true, ".kts": true,
	".swift": true, ".cs": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true, ".cc": true,
	".dart": true, ".vue": true, ".svelte": true, ".ex": true, ".exs": true, ".scala": true,
	".lua": true, ".sql": true, ".sh": true, ".ps1": true, ".html": true, ".css": true,
	".scss": true, ".json": true, ".yml": true, ".yaml": true, ".toml": true, ".ini": true,
	".xml": true, ".plist": true, ".gradle": true, ".tf": true, ".env": true, ".cfg": true,
	".conf": true, ".graphql": true, ".proto": true, ".properties": true,
}

var textNames = map[string]bool{
	"Dockerfile": true, "Makefile": true, "Procfile": true, "Gemfile": true, "Rakefile": true,
	"artisan": true, ".env": true, "go.mod": true, "package.json": true, "composer.json": true,
	"Cargo.toml": true, "pyproject.toml": true, "requirements.txt": true,
}

// Build walks root and returns an index. Unchanged files reuse cached terms, so
// a second run reads only files whose size or modification time changed.
func Build(root string, opts Options) (*Index, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("inspect root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("root is not a directory")
	}
	cache := opts.Cache
	if cache == "" {
		cache = CachePath(root)
	}
	cacheAbs, _ := filepath.Abs(cache)
	old := map[string]Entry{}
	cacheUsed := false
	if prev, err := Load(cache); err == nil {
		for _, e := range prev.Files {
			old[e.Path] = e
		}
		cacheUsed = true
	}
	paths, err := Files(root, opts.MaxFiles)
	if err != nil {
		return nil, err
	}
	ix := &Index{Schema: SchemaVersion, Dim: Dim, Method: "signed-feature-hashing-tfidf+concept-lexicon", Root: root, Files: []Entry{}}
	ix.Stats.Files = len(paths)
	ix.Stats.CacheHit = cacheUsed
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		if abs, err := filepath.Abs(full); err == nil && abs == cacheAbs {
			// Never index the cache file itself.
			continue
		}
		fi, err := os.Stat(full)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFileBytes || fi.Size() == 0 {
			ix.Stats.Skipped++
			continue
		}
		if !indexable(p) {
			ix.Stats.Skipped++
			continue
		}
		mtime := fi.ModTime().UnixNano()
		if prev, ok := old[p]; ok && prev.Size == fi.Size() && prev.ModTime == mtime && len(prev.Terms) > 0 {
			ix.Files = append(ix.Files, prev)
			ix.Stats.Reused++
			ix.Stats.Bytes += fi.Size()
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil || looksBinary(data) {
			ix.Stats.Skipped++
			continue
		}
		sum := sha256.Sum256(data)
		entry := Entry{Path: p, Size: fi.Size(), ModTime: mtime, SHA256: hex.EncodeToString(sum[:]), Terms: counts(data)}
		ix.Files = append(ix.Files, entry)
		ix.Stats.Indexed++
		ix.Stats.Bytes += fi.Size()
	}
	ix.Stats.Files = len(ix.Files)
	ix.prepare()
	return ix, nil
}

func indexable(p string) bool {
	base := filepath.Base(p)
	if strings.HasPrefix(base, ".") && base != ".env" {
		return false
	}
	if textNames[base] {
		return true
	}
	return textExt[strings.ToLower(filepath.Ext(base))]
}

func looksBinary(data []byte) bool {
	limit := len(data)
	if limit > 512 {
		limit = 512
	}
	for i := 0; i < limit; i++ {
		if data[i] == 0 {
			return true
		}
	}
	return false
}

func counts(data []byte) []Term {
	tokenCounts := map[int]int{}
	n := 0
	emit := func(tok string) {
		h := fnv.New64a()
		h.Write([]byte(tok))
		tokenCounts[int(h.Sum64()%Dim)]++
		n++
	}
	for _, raw := range tokenize(data) {
		if n >= maxTokens {
			break
		}
		emit(raw)
		// Also index the shared concept so a query phrased with a synonym matches.
		for _, c := range conceptTokens(raw) {
			if n >= maxTokens {
				break
			}
			emit(c)
		}
	}
	terms := make([]Term, 0, len(tokenCounts))
	for b, c := range tokenCounts {
		terms = append(terms, Term{B: b, C: c})
	}
	sort.Slice(terms, func(i, j int) bool {
		if terms[i].C != terms[j].C {
			return terms[i].C > terms[j].C
		}
		return terms[i].B < terms[j].B
	})
	if len(terms) > keepTerms {
		terms = terms[:keepTerms]
	}
	return terms
}

// Tokenize splits text into lowercase search tokens, splitting camelCase and
// snake_case identifiers. It is exported so the chunk-level BM25 index in the
// retrieval package shares exactly the same identifier handling.
func Tokenize(text string) []string { return tokenize([]byte(text)) }

// tokenize lowercases text, splits on non-alphanumerics and splits camelCase
// and snake_case identifiers, which helps for source files.
func tokenize(data []byte) []string {
	out := []string{}
	word := make([]rune, 0, 32)
	flush := func() {
		if len(word) >= 3 {
			out = append(out, splitWord(string(word))...)
		}
		word = word[:0]
	}
	for _, r := range string(data) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word = append(word, r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func splitWord(w string) []string {
	parts := []string{}
	current := []rune{}
	runes := []rune(w)
	for i, r := range runes {
		if (r == '_' || r == '-') && len(current) > 0 {
			parts = append(parts, string(current))
			current = current[:0]
			continue
		}
		current = append(current, r)
		if i+1 < len(runes) && unicode.IsUpper(runes[i+1]) && unicode.IsLower(r) && len(current) > 1 {
			parts = append(parts, string(current))
			current = current[:0]
		}
	}
	if len(current) > 0 {
		parts = append(parts, string(current))
	}
	// Only keep pieces that still carry meaning; short pieces add noise.
	kept := parts[:0]
	for _, p := range parts {
		if len([]rune(p)) >= 3 {
			kept = append(kept, strings.ToLower(p))
		}
	}
	if len(kept) == 0 {
		return []string{strings.ToLower(w)}
	}
	return kept
}

// prepare computes bucket document frequency, inverse document frequency and
// normalised document vectors.
func (ix *Index) prepare() {
	n := len(ix.Files)
	df := make([]int, Dim)
	for _, e := range ix.Files {
		for _, t := range e.Terms {
			if t.B >= 0 && t.B < Dim {
				df[t.B]++
			}
		}
	}
	ix.idf = make([]float32, Dim)
	for b := 0; b < Dim; b++ {
		if df[b] == 0 {
			continue
		}
		// A term in more than half of all files carries no signal.
		if float64(df[b]) > 0.5*float64(n) {
			continue
		}
		v := math.Log(float64(1+n)/float64(1+df[b])) + 1
		ix.idf[b] = float32(math.Min(v, math.Log(float64(n+1))+1))
	}
	ix.vecs = make([][]pair, len(ix.Files))
	for i, e := range ix.Files {
		vec := make([]pair, 0, len(e.Terms))
		norm := float64(0)
		for _, t := range e.Terms {
			if t.B < 0 || t.B >= Dim {
				continue
			}
			w := (1 + math.Log(float64(t.C))) * float64(ix.idf[t.B])
			if w == 0 {
				continue
			}
			vec = append(vec, pair{b: t.B, w: float32(w)})
			norm += w * w
		}
		if norm == 0 {
			ix.vecs[i] = nil
			continue
		}
		scale := 1 / math.Sqrt(norm)
		for j := range vec {
			vec[j].w *= float32(scale)
		}
		sort.Slice(vec, func(a, b int) bool { return vec[a].b < vec[b].b })
		ix.vecs[i] = vec
	}
}

// Query returns the files most similar to text, best first. Zero-length and
// weakly related results are dropped.
func (ix *Index) Query(text string, limit int) []Hit {
	if limit <= 0 {
		limit = 10
	}
	q := map[int]float32{}
	norm := float64(0)
	add := func(term string) {
		h := fnv.New64a()
		h.Write([]byte(term))
		b := int(h.Sum64() % Dim)
		idf := ix.idf[b]
		if idf == 0 {
			if len(ix.Files) == 0 {
				return
			}
			idf = float32(math.Log(float64(len(ix.Files)+1)) + 1)
		}
		q[b] += idf
		norm += float64(idf) * float64(idf)
	}
	for _, term := range tokenize([]byte(text)) {
		add(term)
		for _, c := range conceptTokens(term) {
			add(c)
		}
	}
	if norm == 0 {
		return []Hit{}
	}
	scale := 1 / math.Sqrt(norm)
	for b := range q {
		q[b] *= float32(scale)
	}
	hits := []Hit{}
	for i, vec := range ix.vecs {
		score := float64(0)
		for _, p := range vec {
			if w, ok := q[p.b]; ok {
				score += float64(p.w) * float64(w)
			}
		}
		if score >= 0.05 {
			hits = append(hits, Hit{Path: ix.Files[i].Path, Score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Path < hits[j].Path
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// Boost multiplies each hit's score by a per-path factor and re-sorts, best
// first. A nil factor leaves every score unchanged; a path the factor maps to
// a non-positive value is left unchanged. It lets an external signal (such as
// Git history) nudge a purely lexical ranking without changing the index.
func Boost(hits []Hit, factor func(path string) float64) []Hit {
	if factor == nil {
		return hits
	}
	out := make([]Hit, len(hits))
	copy(out, hits)
	for i := range out {
		if f := factor(out[i].Path); f > 0 {
			out[i].Score *= f
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// Save writes the index to path atomically. The parent directory is created.
func Save(ix *Index, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}
	data, err := json.Marshal(ix)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".similar-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(name)
		return fmt.Errorf("write cache: %v", writeErr)
	}
	if err = os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("replace cache: %w", err)
	}
	return nil
}

// Load reads a cache file and rejects an incompatible layout.
func Load(path string) (*Index, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ix Index
	if err = json.Unmarshal(data, &ix); err != nil {
		return nil, err
	}
	if ix.Schema != SchemaVersion || ix.Dim != Dim {
		return nil, fmt.Errorf("incompatible cache schema")
	}
	ix.prepare()
	return &ix, nil
}
