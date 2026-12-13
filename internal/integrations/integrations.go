// Package integrations ships small, editable boilerplate that lets an external
// automation host trigger ctxforge. It ships n8n workflow templates today.
//
// ctxforge stays the pure local compute step. The host owns triggers,
// credentials and delivery, because those belong to one person's environment
// and a per-project CLI cannot own them without becoming a daemon or a secret
// store. Every template only runs a documented ctxforge command.
package integrations

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed n8n/*.workflow.json
var bundled embed.FS

// SchemaVersion changes when the template set or layout changes.
const SchemaVersion = 1

// Host is the automation host these templates target.
const Host = "n8n"

// Dir is where templates are written inside a project.
func Dir(root string) string {
	return filepath.Join(root, ".ai-context", "integrations", Host)
}

// Template is one boilerplate workflow.
type Template struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	File        string `json:"file"`
	Trigger     string `json:"trigger"`
	Command     string `json:"command"`
	Description string `json:"description"`
}

// Result reports one written or planned file.
type Result struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

type spec struct {
	name    string
	file    string
	trigger string
	command string
}

var specs = []spec{
	{"search", "search.workflow.json", "webhook POST /ctxforge/search", "ctxforge search --git --query ..."},
	{"extract", "extract.workflow.json", "webhook POST /ctxforge/extract", "ctxforge extract"},
	{"pack", "pack.workflow.json", "webhook POST /ctxforge/pack", "ctxforge pack --query ..."},
	{"nightly-refresh", "nightly-refresh.workflow.json", "schedule every 24 hours", "ctxforge search --git --query ..."},
	{"rewrite", "rewrite.workflow.json", "schedule every 5 minutes", "ctxforge rewrite pickup"},
}

// Templates returns every bundled template in a stable order.
func Templates() []Template {
	out := make([]Template, 0, len(specs))
	for _, s := range specs {
		t := Template{Name: s.name, Host: Host, File: s.file, Trigger: s.trigger, Command: s.command}
		if data, err := fs.ReadFile(bundled, "n8n/"+s.file); err == nil {
			var doc struct {
				Name string `json:"name"`
				Meta struct {
					Description string `json:"description"`
				} `json:"meta"`
			}
			if json.Unmarshal(data, &doc) == nil {
				if doc.Name != "" {
					t.Name = doc.Name
				}
				t.Description = doc.Meta.Description
			}
		}
		out = append(out, t)
	}
	return out
}

// Find returns one template by its short name (for example "search").
func Find(name string) (Template, bool) {
	for _, s := range specs {
		if s.name == name {
			for _, t := range Templates() {
				if t.File == s.file {
					return t, true
				}
			}
		}
	}
	return Template{}, false
}

// Content returns the raw workflow JSON for a template.
func Content(name string) ([]byte, error) {
	for _, s := range specs {
		if s.name == name {
			return fs.ReadFile(bundled, "n8n/"+s.file)
		}
	}
	return nil, fmt.Errorf("unknown template %q", name)
}

// names resolves a selection. An empty selection or "all" means every template.
func names(selected []string) ([]spec, error) {
	if len(selected) == 0 {
		return specs, nil
	}
	if len(selected) == 1 && selected[0] == "all" {
		return specs, nil
	}
	chosen := make([]spec, 0, len(selected))
	seen := map[string]bool{}
	for _, raw := range selected {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			found := false
			for _, s := range specs {
				if s.name == part {
					chosen = append(chosen, s)
					seen[part] = true
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("unknown template %q", part)
			}
		}
	}
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].name < chosen[j].name })
	return chosen, nil
}

// Plan reports what Install would do without writing anything.
func Plan(root string, selected []string) ([]Result, error) {
	chosen, err := names(selected)
	if err != nil {
		return nil, err
	}
	dir := Dir(root)
	out := make([]Result, 0, len(chosen))
	for _, s := range chosen {
		data, err := fs.ReadFile(bundled, "n8n/"+s.file)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, s.file)
		status := "would create"
		if existing, err := os.ReadFile(path); err == nil {
			if bytes.Equal(existing, data) {
				status = "already present (identical)"
			} else {
				status = "exists (left unchanged)"
			}
		}
		out = append(out, Result{Name: s.name, Path: path, Status: status})
	}
	return out, nil
}

// Install writes the selected templates exclusively. An identical existing file
// is left alone; a differing file is never overwritten.
func Install(root string, selected []string) ([]Result, error) {
	chosen, err := names(selected)
	if err != nil {
		return nil, err
	}
	dir := Dir(root)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(chosen))
	for _, s := range chosen {
		data, err := fs.ReadFile(bundled, "n8n/"+s.file)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, s.file)
		created, err := writeNew(path, data)
		if err != nil {
			return nil, err
		}
		status := "created"
		if !created {
			status = "already present (left unchanged)"
		}
		out = append(out, Result{Name: s.name, Path: path, Status: status})
	}
	return out, nil
}

// writeNew writes data only when path does not exist. It reports whether it
// created the file. An existing file is never replaced.
func writeNew(path string, data []byte) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return false, nil
		}
		return false, err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return false, fmt.Errorf("write %s: %v", path, writeErr)
	}
	return true, nil
}
