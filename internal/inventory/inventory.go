// Package inventory records the third-party services a project depends on and
// how each one is meant to be replaced. Like the rewrite board and the n8n
// registry it is a project file under .ai-context, so the CLI, the tooling UI
// and the analysis read one source of truth without touching the flat database.
package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DirName is the folder, under .ai-context, that holds the service inventory.
const DirName = "inventory"

// Host labels the inventory file so a reader can tell it apart from the other
// project files under .ai-context.
const Host = "inventory"

// SchemaVersion changes when the on-disk layout changes.
const SchemaVersion = 1

// servicesFile is the inventory's project file inside Dir.
const servicesFile = "services.json"

// Entry is one third-party service a project depends on: what it does, the
// evidence for it, and the replacement the rewrite should target. Unknowns are
// left empty rather than invented.
type Entry struct {
	ID             string `json:"id"`
	Service        string `json:"service"`
	Responsibility string `json:"responsibility,omitempty"`
	Source         string `json:"source,omitempty"`
	Note           string `json:"note,omitempty"`
	Replacement    string `json:"replacement,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

// File is the whole service inventory for one project.
type File struct {
	Host    string  `json:"host"`
	Schema  int     `json:"schema_version"`
	Entries []Entry `json:"entries"`
}

// Dir returns the inventory directory for a project root.
func Dir(root string) string { return filepath.Join(root, ".ai-context", DirName) }

// filePath returns the project file that holds the inventory.
func filePath(root string) string { return filepath.Join(Dir(root), servicesFile) }

// Load reads the inventory. A missing file is not an error: it returns an empty
// inventory so the page opens before anything is recorded.
func Load(root string) (File, error) {
	data, err := os.ReadFile(filePath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return File{Host: Host, Schema: SchemaVersion, Entries: []Entry{}}, nil
		}
		return File{}, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, fmt.Errorf("read inventory: %w", err)
	}
	f.Host = Host
	f.Schema = SchemaVersion
	if f.Entries == nil {
		f.Entries = []Entry{}
	}
	return f, nil
}

// Save writes the inventory atomically so a crash cannot truncate it. Host and
// Schema are forced to the constants so an edited file cannot drift.
func Save(root string, f File) error {
	f.Host = Host
	f.Schema = SchemaVersion
	if f.Entries == nil {
		f.Entries = []Entry{}
	}
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := filePath(root)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Upsert adds or edits one service. A blank service is rejected; a blank id is
// derived from the service name. An existing entry with the same id is replaced
// in place so its position stays stable.
func Upsert(root string, e Entry) (File, error) {
	e.Service = strings.TrimSpace(e.Service)
	if e.Service == "" {
		return File{}, fmt.Errorf("service name is required")
	}
	e.ID = strings.TrimSpace(e.ID)
	e.Responsibility = strings.TrimSpace(e.Responsibility)
	e.Source = strings.TrimSpace(e.Source)
	e.Note = strings.TrimSpace(e.Note)
	e.Replacement = strings.TrimSpace(e.Replacement)
	if e.ID == "" {
		e.ID = Slug(e.Service)
	}
	e.UpdatedAt = now()
	f, err := Load(root)
	if err != nil {
		return File{}, err
	}
	replaced := false
	for i := range f.Entries {
		if f.Entries[i].ID == e.ID {
			f.Entries[i] = e
			replaced = true
			break
		}
	}
	if !replaced {
		f.Entries = append(f.Entries, e)
	}
	return f, Save(root, f)
}

// Remove deletes one entry by id.
func Remove(root, id string) (File, error) {
	f, err := Load(root)
	if err != nil {
		return File{}, err
	}
	kept := f.Entries[:0]
	found := false
	for _, e := range f.Entries {
		if e.ID == id {
			found = true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return File{}, fmt.Errorf("no inventory entry %q", id)
	}
	f.Entries = kept
	return f, Save(root, f)
}

// Slug reduces a service name to a stable id: lowercase [a-z0-9-], with spaces
// and underscores joined by a single dash. An empty result falls back to
// "service".
func Slug(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == ' ' || r == '_' || r == '-':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "service"
	}
	return out
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
