// Package githistory reads a bounded, simplified view of a repository's local
// Git history using go-git (github.com/go-git/go-git/v5), a pure-Go Git
// implementation. It records, per file, when it was first added and when it last
// changed, plus how every tracked file looks now. It never fetches from a
// remote, never checks out and never runs repository code or hooks.
package githistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const (
	// SchemaVersion changes when the cache layout or the algorithm changes.
	SchemaVersion = 1
	// Method names the algorithm so a changed method invalidates a cached file.
	Method = "go-git-log-file-stats"

	defaultMaxCommits = 2000
	defaultMaxFiles   = 5000
)

// FileInfo is one path seen in the walked history or present in the current tree.
// Created is the oldest walked commit that touched the path; Modified is the
// newest. Both are empty when the walk window did not reach them.
type FileInfo struct {
	Path           string `json:"path"`
	Created        string `json:"created,omitempty"`
	CreatedCommit  string `json:"created_commit,omitempty"`
	Modified       string `json:"modified,omitempty"`
	ModifiedCommit string `json:"modified_commit,omitempty"`
	Commits        int    `json:"commits"`
	Status         string `json:"status"`
}

// History is the JSON artifact. Available is false when root is not a Git
// repository or has no commit yet; Reason then states why.
type History struct {
	Schema      int        `json:"schema"`
	Method      string     `json:"method"`
	Root        string     `json:"root"`
	Built       string     `json:"built"`
	Available   bool       `json:"available"`
	Reason      string     `json:"reason,omitempty"`
	Head        string     `json:"head,omitempty"`
	Branch      string     `json:"branch,omitempty"`
	FirstCommit string     `json:"first_commit,omitempty"`
	LastCommit  string     `json:"last_commit,omitempty"`
	Commits     int        `json:"commits"`
	Authors     int        `json:"authors"`
	Files       []FileInfo `json:"files"`
	MaxCommits  int        `json:"max_commits"`
	MaxFiles    int        `json:"max_files"`
	Truncated   bool       `json:"truncated"`
	CacheHit    bool       `json:"cache_used"`
	Limitations []string   `json:"limitations"`
}

// Options bounds the walk.
type Options struct {
	MaxCommits int
	MaxFiles   int
	Cache      string
}

// CachePath returns the default cache file for a root.
func CachePath(root string) string {
	return filepath.Join(root, ".ai-context", "cache", "githistory.json")
}

var limitations = []string{
	"Git facts come from the local repository only: no remote is fetched, no commit is created and no hook or repository code is run.",
	"Created is the oldest walked commit that touched a path and Modified is the newest; renames are attributed to the current path and history older than the walk window is left unknown.",
	"Status reflects the worktree at read time: tracked, modified (uncommitted change) or deleted; untracked files are not listed.",
}

func unavailable(root, reason string) *History {
	return &History{Schema: SchemaVersion, Method: Method, Root: root, Built: time.Now().UTC().Format(time.RFC3339), Available: false, Reason: reason, Files: []FileInfo{}, Limitations: copyLimitations()}
}

// copyLimitations returns a fresh copy so callers can append without mutating
// the shared package slice.
func copyLimitations() []string {
	return append([]string{}, limitations...)
}

// Read opens the repository, walks a bounded number of commits from HEAD and
// returns the simplified history. A non-repository root is not an error: it
// returns Available=false so a caller can continue.
func Read(root string, opts Options) (*History, error) {
	if opts.MaxCommits <= 0 {
		opts.MaxCommits = defaultMaxCommits
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = defaultMaxFiles
	}
	repo, err := git.PlainOpenWithOptions(root, &git.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return unavailable(root, "not a git repository: "+err.Error()), nil
	}
	head, err := repo.Head()
	if err != nil {
		return unavailable(root, "no commit yet: "+err.Error()), nil
	}
	cache := opts.Cache
	if cache == "" {
		cache = CachePath(root)
	}
	if prev, err := Load(cache); err == nil && prev.Schema == SchemaVersion && prev.Method == Method &&
		prev.Head == head.Hash().String() && prev.MaxCommits == opts.MaxCommits && prev.MaxFiles == opts.MaxFiles {
		prev.Root = root
		prev.CacheHit = true
		return prev, nil
	}

	h := &History{
		Schema: SchemaVersion, Method: Method, Root: root,
		Built: time.Now().UTC().Format(time.RFC3339), Available: true,
		Head: head.Hash().String(), Branch: head.Name().Short(),
		Files: []FileInfo{}, MaxCommits: opts.MaxCommits, MaxFiles: opts.MaxFiles,
		Limitations: copyLimitations(),
	}
	if isShallow(root) {
		h.Limitations = append(h.Limitations, "This looks like a shallow clone (.git/shallow): commits older than the clone boundary are absent, so Created may be unknown and file counts are a lower bound.")
	}
	recs := map[string]*FileInfo{}
	authors := map[string]struct{}{}
	iter, err := repo.Log(&git.LogOptions{From: head.Hash()})
	if err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	stop := errors.New("bound reached")
	count := 0
	walkErr := iter.ForEach(func(c *object.Commit) error {
		if count >= opts.MaxCommits {
			h.Truncated = true
			return stop
		}
		count++
		when := c.Committer.When.UTC().Format(time.RFC3339)
		if h.LastCommit == "" || when > h.LastCommit {
			h.LastCommit = when
		}
		if h.FirstCommit == "" || when < h.FirstCommit {
			h.FirstCommit = when
		}
		if c.Author.Name != "" {
			authors[c.Author.Name] = struct{}{}
		}
		stats, err := c.Stats()
		if err != nil {
			// A commit that cannot be diffed (for example the root) is skipped.
			return nil
		}
		short := c.Hash.String()
		if len(short) > 12 {
			short = short[:12]
		}
		for _, st := range stats {
			rec := recs[st.Name]
			if rec == nil {
				// Newest sighting is the first; keep it as Modified.
				rec = &FileInfo{Path: st.Name, Modified: when, ModifiedCommit: short}
				recs[st.Name] = rec
			}
			rec.Commits++
			// Older sightings overwrite Created, so it ends as the oldest.
			rec.Created = when
			rec.CreatedCommit = short
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, stop) {
		// A shallow clone or a grafted history reaches a commit whose parent
		// object is absent. Keep what was walked and record the boundary
		// rather than failing the whole read.
		if errors.Is(walkErr, plumbing.ErrObjectNotFound) || count > 0 {
			h.Truncated = true
			h.Limitations = append(h.Limitations, "The history walk stopped before the root commit ("+walkErr.Error()+"): commits older than that point are absent, so Created is unknown for some files.")
		} else {
			return nil, walkErr
		}
	}
	h.Commits = count
	h.Authors = len(authors)

	tree := map[string]struct{}{}
	if commit, err := repo.CommitObject(head.Hash()); err == nil {
		if t, err := commit.Tree(); err == nil {
			_ = t.Files().ForEach(func(f *object.File) error {
				tree[f.Name] = struct{}{}
				return nil
			})
		}
	}
	modified := map[string]struct{}{}
	if w, err := repo.Worktree(); err == nil {
		if s, err := w.Status(); err == nil {
			for p := range s {
				modified[p] = struct{}{}
			}
		}
	}
	// Every current tracked file is listed, even when the walk did not reach it.
	for name := range tree {
		if recs[name] == nil {
			recs[name] = &FileInfo{Path: name}
		}
	}
	for name, rec := range recs {
		switch {
		case !inSet(tree, name):
			rec.Status = "deleted"
		case inSet(modified, name):
			rec.Status = "modified"
		default:
			rec.Status = "tracked"
		}
	}

	files := make([]FileInfo, 0, len(recs))
	for _, rec := range recs {
		files = append(files, *rec)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) > opts.MaxFiles {
		files = files[:opts.MaxFiles]
		h.Truncated = true
	}
	h.Files = files
	return h, nil
}

func inSet(set map[string]struct{}, name string) bool {
	_, ok := set[name]
	return ok
}

// recencyHalfLifeDays is how long it takes the recency boost to halve. Recent
// changes matter more, but an old repository still gets a usable gradient.
const recencyHalfLifeDays = 60

// Weights returns a per-path multiplier that nudges a lexical ranking with the
// simplified history: a file that changed more recently than the newest change
// in the set is boosted, and a file that is gone from the worktree is damped.
// strength scales the effect (for example 0.5 for a modest nudge); a
// non-positive strength, an unavailable history or an empty file list returns
// nil so the caller can keep the plain ranking. Paths are matched exactly, so a
// history path and a search path describe the same file.
func (h *History) Weights(strength float64) map[string]float64 {
	if h == nil || !h.Available || strength <= 0 || len(h.Files) == 0 {
		return nil
	}
	modified := map[string]time.Time{}
	var newest time.Time
	for _, f := range h.Files {
		if f.Modified == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, f.Modified)
		if err != nil {
			continue
		}
		modified[f.Path] = t
		if t.After(newest) {
			newest = t
		}
	}
	weights := make(map[string]float64, len(h.Files))
	for _, f := range h.Files {
		if f.Status == "deleted" {
			// A deleted file is evidence of where behavior used to live, not
			// where it lives now, so it is ranked below its surviving peers.
			weights[f.Path] = math.Max(0.1, 1-0.5*strength)
			continue
		}
		w := 1.0
		if t, ok := modified[f.Path]; ok && !newest.IsZero() {
			ageDays := newest.Sub(t).Hours() / 24
			w = 1 + strength*math.Exp(-ageDays/recencyHalfLifeDays)
		}
		weights[f.Path] = w
	}
	return weights
}

// isShallow reports whether root (or an ancestor) has a .git directory holding
// a shallow boundary file. A shallow clone omits older objects, which the log
// walk cannot traverse.
func isShallow(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		dir = root
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git", "shallow")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// Save writes the history to path atomically. The parent directory is created.
func Save(h *History, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".githistory-*.tmp")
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
func Load(path string) (*History, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var h History
	if err = json.Unmarshal(data, &h); err != nil {
		return nil, err
	}
	if h.Schema != SchemaVersion || h.Method != Method {
		return nil, fmt.Errorf("incompatible cache schema")
	}
	return &h, nil
}
