package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"github.com/tsiract/ctxforge/internal/extract"
)

// MemoryFileName is the per-project record of what ctxforge observed. It sits
// beside setup.json under .ai-context.
const MemoryFileName = "memory.json"

// memorySchema versions the on-disk memory record so a reader can migrate it.
const memorySchema = 1

// maxObservations bounds the history so the file cannot grow without limit.
const maxObservations = 50

// maxMemoryFiles bounds the extract a memory refresh runs.
const maxMemoryFiles = 20000

// ErrNoProjectState reports that the project has not been set up, so no memory
// is kept. A caller that treats memory as auxiliary can ignore it.
var ErrNoProjectState = errors.New("project is not initialized")

// Memory is the local, evidence-only record of how ctxforge learned about a
// project. It holds the same structural facts `extract` reports — language,
// platform and framework names, counts, and the project folder name — and no
// file path, secret or source text, so it is safe to keep and to share.
type Memory struct {
	Schema       int        `json:"schema"`
	Project      string     `json:"project"`
	Created      string     `json:"created"`
	Updated      string     `json:"updated"`
	Observations []Snapshot `json:"observations"`
}

// Snapshot is one observation: what a single analysis pass saw. It mirrors the
// extract facts that are safe to share and drops the file-level evidence.
type Snapshot struct {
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
// observation log rather than configuration.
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

// RecordMemory observes the project with a bounded extract and appends what it
// saw to the local memory; when facts is nil it runs the extract itself. It is
// safe to call repeatedly: a pass that observed nothing new only bumps the
// timestamp, and the history is capped at maxObservations.
//
// It refuses to record anything for a project that has not been set up, so a
// bare `ctxforge extract` never creates a state directory on its own.
func RecordMemory(root, version string, facts *extract.Facts) (Snapshot, error) {
	if info, err := os.Stat(filepath.Join(root, StateDirName)); err != nil || !info.IsDir() {
		return Snapshot{}, ErrNoProjectState
	}
	f := facts
	if f == nil {
		got, err := extract.Extract(root, extract.Options{MaxFiles: maxMemoryFiles})
		if err != nil {
			return Snapshot{}, err
		}
		f = &got
	}
	now := time.Now().UTC().Format(time.RFC3339)
	snap := snapshotFrom(*f, version, now)

	m := readMemory(root)
	m.Schema = memorySchema
	m.Project = projectName(root)
	if m.Created == "" {
		m.Created = now
	}
	m.Updated = now
	if n := len(m.Observations); n > 0 && sameObservation(m.Observations[n-1], snap) {
		m.Observations[n-1].At = now
	} else {
		m.Observations = append(m.Observations, snap)
	}
	if len(m.Observations) > maxObservations {
		m.Observations = m.Observations[len(m.Observations)-maxObservations:]
	}
	if err := writeMemory(root, m); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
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

// snapshotFrom reduces facts to the safe, structural subset. File paths and
// per-item evidence are dropped so the record never leaks a path or source.
func snapshotFrom(f extract.Facts, version, now string) Snapshot {
	s := Snapshot{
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
		s.Languages = append(s.Languages, l)
	}
	for _, p := range f.Platforms {
		s.Platforms = append(s.Platforms, p.ID)
	}
	for _, fw := range f.Frameworks {
		s.Frameworks = append(s.Frameworks, fw.ID)
	}
	sort.Strings(s.Platforms)
	sort.Strings(s.Frameworks)
	return s
}

// sameObservation compares two snapshots ignoring the timestamp, so an
// unchanged project does not add a duplicate history line.
func sameObservation(a, b Snapshot) bool {
	a.At, b.At = "", ""
	return reflect.DeepEqual(a, b)
}

// projectName is the folder name only; never an absolute or relative path.
func projectName(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return filepath.Base(abs)
}
