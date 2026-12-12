package devserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/registry"
)

// The skills editor is a window onto the project's real AI tool directory, not
// a ctxforge-owned copy. `ctxforge init` installs the bundled skill into
// <tooldir>/skills/ctxforge-analyze/; any other skill the project already has
// lives beside it. The UI lists the whole folder so the user sees every skill,
// not only ours, and no skill is ever stored inside ctxforge.

// skillSlug is the canonical skill bundled with ctxforge.
const skillSlug = "ctxforge-analyze"

// skillNode is one folder or file in the tool's skills tree.
type skillNode struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"` // relative to the tool's skills dir
	Dir      bool        `json:"dir"`
	Size     int64       `json:"size,omitempty"`
	Children []skillNode `json:"children,omitempty"`
}

// skillToolView describes one selectable tool and whether the project uses it.
type skillToolView struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Directory string `json:"directory"` // e.g. .claude (relative to the project root)
	Present   bool   `json:"present"`   // the tool's project directory exists
	Installed bool   `json:"installed"` // <dir>/skills/ctxforge-analyze/SKILL.md exists
}

// resolveSkillTool picks the tool whose skills to browse. An explicit, known
// ?tool= wins; otherwise the first tool already present in the project; else
// Claude Code as the documented default.
func (s *Server) resolveSkillTool(id string) registry.Target {
	if t, ok := registry.Find(strings.TrimSpace(id)); ok {
		return t
	}
	for _, t := range registry.All() {
		if dirExists(filepath.Join(s.root, t.ProjectDirectory)) {
			return t
		}
	}
	t, _ := registry.Find("claude")
	return t
}

func (s *Server) skillTools() []skillToolView {
	out := []skillToolView{}
	for _, t := range registry.All() {
		dir := filepath.Join(s.root, t.ProjectDirectory)
		installed := fileExists(filepath.Join(dir, "skills", skillSlug, "SKILL.md"))
		out = append(out, skillToolView{
			ID:        t.ID,
			Label:     t.DisplayName,
			Directory: filepath.ToSlash(t.ProjectDirectory),
			Present:   dirExists(dir),
			Installed: installed,
		})
	}
	return out
}

// handleSkillsList returns the tool's skills folder as a tree plus the list of
// tools the UI can switch between.
func (s *Server) handleSkillsList(w http.ResponseWriter, r *http.Request) {
	t := s.resolveSkillTool(r.URL.Query().Get("tool"))
	dir := filepath.Join(s.root, t.ProjectDirectory, "skills")
	tree, err := skillTree(dir, "")
	if err != nil && !os.IsNotExist(err) {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tool":      t.ID,
		"label":     t.DisplayName,
		"directory": filepath.ToSlash(filepath.Join(t.ProjectDirectory, "skills")),
		"absDir":    filepath.ToSlash(dir),
		"present":   dirExists(dir),
		"tree":      tree,
		"tools":     s.skillTools(),
	})
}

// skillTree walks the skills directory into a nested, sorted node list. It never
// follows symlinks, so a skill cannot point outside the project.
func skillTree(base, rel string) ([]skillNode, error) {
	dir := base
	if rel != "" {
		dir = filepath.Join(base, filepath.FromSlash(rel))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	nodes := []skillNode{}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		if e.IsDir() {
			children, err := skillTree(base, childRel)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, skillNode{Name: name, Path: childRel, Dir: true, Children: children})
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		nodes = append(nodes, skillNode{Name: name, Path: childRel, Size: info.Size()})
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Dir != nodes[j].Dir {
			return nodes[i].Dir
		}
		return nodes[i].Name < nodes[j].Name
	})
	return nodes, nil
}

func (s *Server) handleSkillGet(w http.ResponseWriter, r *http.Request) {
	rel, ok := safeRelPath(r.PathValue("path"))
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("invalid skill path"))
		return
	}
	t := s.resolveSkillTool(r.URL.Query().Get("tool"))
	target := filepath.Join(s.root, t.ProjectDirectory, "skills", filepath.FromSlash(rel))
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		writeErr(w, http.StatusNotFound, errors.New("skill file not found"))
		return
	}
	if info.Size() > 2<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("file too large to edit in the browser"))
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     rel,
		"tool":     t.ID,
		"editable": strings.HasSuffix(strings.ToLower(rel), ".md"),
		"content":  string(data),
	})
}

type skillSaveRequest struct {
	Content string `json:"content"`
}

func (s *Server) handleSkillPut(w http.ResponseWriter, r *http.Request) {
	rel, ok := safeSkillPath(r.PathValue("path"))
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("only relative .md skill paths are writable"))
		return
	}
	var body skillSaveRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid body"))
		return
	}
	t := s.resolveSkillTool(r.URL.Query().Get("tool"))
	if dirExists(filepath.Join(s.root, t.ProjectDirectory)) == false {
		writeErr(w, http.StatusBadRequest, errors.New("the project does not use "+t.DisplayName))
		return
	}
	target := filepath.Join(s.root, t.ProjectDirectory, "skills", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := os.WriteFile(target, []byte(body.Content), 0o600); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.record("skill.save", "save skill file", "done", filepath.ToSlash(filepath.Join(t.ProjectDirectory, "skills", rel)), "")
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "bytes": len(body.Content)})
}

func (s *Server) handleSkillDelete(w http.ResponseWriter, r *http.Request) {
	rel, ok := safeSkillPath(r.PathValue("path"))
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("only relative .md skill paths can be removed"))
		return
	}
	t := s.resolveSkillTool(r.URL.Query().Get("tool"))
	target := filepath.Join(s.root, t.ProjectDirectory, "skills", filepath.FromSlash(rel))
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.record("skill.delete", "remove skill file", "done", filepath.ToSlash(filepath.Join(t.ProjectDirectory, "skills", rel)), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// safeRelPath accepts any relative path without traversal segments.
func safeRelPath(p string) (string, bool) {
	p = strings.TrimSpace(filepath.ToSlash(p))
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return "", false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return p, true
}

// safeSkillPath is safeRelPath restricted to Markdown, the only skill files the
// UI writes.
func safeSkillPath(p string) (string, bool) {
	rel, ok := safeRelPath(p)
	if !ok || !strings.HasSuffix(strings.ToLower(rel), ".md") {
		return "", false
	}
	return rel, true
}

func dirExists(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.IsDir()
}

func fileExists(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}
