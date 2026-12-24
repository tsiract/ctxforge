package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/tsiract/ctxforge/internal/extract"
)

// MemoryFileName is the per-project record of the environment ctxforge observed.
// It sits beside setup.json under .ai-context.
const MemoryFileName = "memory.json"

// memorySchema versions the on-disk memory record so a reader can migrate it.
const memorySchema = 1

// maxMemoryFiles bounds the extract a memory refresh runs.
const maxMemoryFiles = 20000

// ErrNoProjectState reports that the project has not been set up, so no memory
// is kept. A caller that treats memory as auxiliary can ignore it.
var ErrNoProjectState = errors.New("project is not initialized")

// Memory is the local, evidence-only record of the project environment. It holds
// a single current environment — language, platform and framework names, counts
// and the project folder name — and no file path, secret or source text. It is a
// light local context record, never a history; sharing a pattern back is a
// separate, reviewed action (`ctxforge share-skill`).
type Memory struct {
	Schema      int         `json:"schema"`
	Project     string      `json:"project"`
	Created     string      `json:"created"`
	Updated     string      `json:"updated"`
	Environment Environment `json:"environment"`
}

// Environment mirrors the extract facts that are safe to keep: names and counts,
// with the file-level evidence dropped.
type Environment struct {
	At              string          `json:"observed_at"`
	CtxforgeVersion string          `json:"ctxforge_version"`
	Purpose         string          `json:"purpose"`
	Confidence      string          `json:"confidence"`
	Languages       []extract.Count `json:"languages,omitempty"`
	Platforms       []string        `json:"platforms,omitempty"`
	Frameworks      []string        `json:"frameworks,omitempty"`
	Manifests       int             `json:"manifests"`
	Workspaces      int             `json:"workspaces"`
	Routes          int             `json:"routes"`
	Tables          int             `json:"tables"`
	Files           int             `json:"files"`
	Bytes           int64           `json:"bytes"`
	Truncated       bool            `json:"truncated"`
}

// MemoryPath is the file a memory refresh writes.
func MemoryPath(root string) string {
	return filepath.Join(root, StateDirName, MemoryFileName)
}

// LoadMemory reads the project's memory record. A missing file is reported with
// fs.ErrNotExist so a caller can tell "never recorded" from "malformed".
func LoadMemory(root string) (Memory, error) {
	data, err := os.ReadFile(MemoryPath(root))
	if err != nil {
		return Memory{}, err
	}
	var m Memory
	if err := json.Unmarshal(data, &m); err != nil {
		return Memory{}, fmt.Errorf("%s: %w", MemoryFileName, err)
	}
	return m, nil
}

// readMemory is the lenient form a refresh uses: a missing or malformed file
// starts a fresh record instead of failing, since memory is a rebuildable
// environment record rather than configuration.
func readMemory(root string) Memory {
	data, err := os.ReadFile(MemoryPath(root))
	if err != nil {
		return Memory{}
	}
	var m Memory
	if err := json.Unmarshal(data, &m); err != nil {
		return Memory{}
	}
	return m
}

// RecordMemory observes the project with a bounded extract and refreshes the
// single environment block; when facts is nil it runs the extract itself. The
// previous environment is replaced, so the file never grows into a history.
//
// It refuses to record anything for a project that has not been set up, so a
// bare `ctxforge extract` never creates a state directory on its own.
func RecordMemory(root, version string, facts *extract.Facts) (Environment, error) {
	if info, err := os.Stat(filepath.Join(root, StateDirName)); err != nil || !info.IsDir() {
		return Environment{}, ErrNoProjectState
	}
	f := facts
	if f == nil {
		got, err := extract.Extract(root, extract.Options{MaxFiles: maxMemoryFiles})
		if err != nil {
			return Environment{}, err
		}
		f = &got
	}
	now := time.Now().UTC().Format(time.RFC3339)
	env := environmentFrom(*f, version, now)

	m := readMemory(root)
	m.Schema = memorySchema
	m.Project = projectName(root)
	if m.Created == "" {
		m.Created = now
	}
	m.Updated = now
	m.Environment = env
	if err := writeMemory(root, m); err != nil {
		return Environment{}, err
	}
	return env, nil
}

// writeMemory persists the record; the state directory may already exist (setup
// created it) or not, so it is created when missing.
func writeMemory(root string, m Memory) error {
	if err := os.MkdirAll(filepath.Join(root, StateDirName), 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(MemoryPath(root), append(data, '\n'), 0o600)
}

// environmentFrom reduces facts to the safe, structural subset. File paths and
// per-item evidence are dropped so the record never leaks a path or source.
func environmentFrom(f extract.Facts, version, now string) Environment {
	e := Environment{
		At:              now,
		CtxforgeVersion: version,
		Purpose:         f.Purpose.Kind,
		Confidence:      f.Purpose.Confidence,
		Manifests:       len(f.Manifests),
		Workspaces:      len(f.Workspaces),
		Routes:          len(f.Routes),
		Tables:          len(f.Tables),
		Files:           f.Totals.Files,
		Bytes:           f.Totals.Bytes,
		Truncated:       f.Totals.Truncated,
	}
	for _, l := range f.Languages {
		e.Languages = append(e.Languages, l)
	}
	for _, p := range f.Platforms {
		e.Platforms = append(e.Platforms, p.ID)
	}
	for _, fw := range f.Frameworks {
		e.Frameworks = append(e.Frameworks, fw.ID)
	}
	sort.Strings(e.Platforms)
	sort.Strings(e.Frameworks)
	return e
}

// projectName is the folder name only; never an absolute or relative path.
func projectName(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return filepath.Base(abs)
}
