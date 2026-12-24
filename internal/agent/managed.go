package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/tsiract/ctxforge/skills"
)

type Manifest struct {
	SchemaVersion  int               `json:"schema_version"`
	Target         string            `json:"target"`
	Scope          string            `json:"scope"`
	Skill          string            `json:"skill"`
	Destination    string            `json:"destination"`
	Source         string            `json:"source"`
	SHA256         string            `json:"sha256"`
	Files          map[string]string `json:"files"`
	AdapterVersion int               `json:"adapter_version"`
	InstalledAt    string            `json:"installed_at"`
}

func bundleHashes() (map[string]string, error) {
	files, err := skills.Files()
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(files))
	for p, b := range files {
		result[p] = hashBytes(b)
	}
	return result, nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func skillDir(root string, a Adapter) string {
	return filepath.Dir(SkillPath(root, a))
}

// safeJoin resolves a bundle-relative name under dir, refusing traversal.
func safeJoin(dir, name string) (string, error) {
	if !validBundlePath(name) {
		return "", fmt.Errorf("refusing unsafe path %q", name)
	}
	return filepath.Join(dir, filepath.FromSlash(name)), nil
}

// readManifest loads an ownership manifest without trusting any path it contains.
func readManifest(root string, a Adapter) (Manifest, error) {
	path := manifestPath(root, a)
	info, err := os.Lstat(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("no ctxforge manifest; %s is not managed here", a.Name)
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return Manifest{}, fmt.Errorf("invalid manifest")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("invalid manifest")
	}
	if m.SchemaVersion != 2 || m.Skill != "ctxforge-analyze" || m.Destination != "SKILL.md" || m.Target != a.Name {
		return Manifest{}, fmt.Errorf("manifest does not describe this installation")
	}
	if _, err = time.Parse(time.RFC3339, m.InstalledAt); err != nil {
		return Manifest{}, fmt.Errorf("invalid manifest timestamp")
	}
	return m, nil
}

func writeManifest(root string, a Adapter, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(manifestPath(root, a), data, 0o600)
}

// verifyManifestFiles reports whether every file the manifest records is still
// present and unedited. It compares against the recorded hashes, not the
// embedded bundle, so an install that a newer bundle has not yet reached stays
// updatable while any post-install local edit still blocks the update.
func verifyManifestFiles(root string, a Adapter, m Manifest) error {
	dir := skillDir(root, a)
	for name, expected := range m.Files {
		path, err := safeJoin(dir, name)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("skill file missing or inaccessible: %s", path)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if hashBytes(data) != expected {
			return fmt.Errorf("local changes in %s; preserve and review before update", path)
		}
	}
	return nil
}

// UninstallManaged removes only files recorded in the manifest and only when
// they still match their recorded hash. Edited or untracked files are preserved.
func UninstallManaged(root string, a Adapter, scope string) (string, error) {
	if scope != "project" && scope != "user" {
		return "", fmt.Errorf("unsupported scope")
	}
	m, err := readManifest(root, a)
	if err != nil {
		return "", err
	}
	if m.Scope != scope {
		return "", fmt.Errorf("manifest scope %q does not match %q", m.Scope, scope)
	}
	dir := skillDir(root, a)
	for name := range m.Files {
		path, err := safeJoin(dir, name)
		if err != nil {
			return "", err
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("refusing to remove non-regular file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if hashBytes(data) != m.Files[name] {
			return "", fmt.Errorf("local changes in %s; preserve and review before uninstall", path)
		}
		if err = os.Remove(path); err != nil {
			return "", err
		}
	}
	removeEmptyTree(dir)
	if err = os.Remove(manifestPath(root, a)); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return "uninstalled", nil
}

// RepairManaged restores tracked files that are missing. It never overwrites an
// existing file, so local edits are preserved and reported.
func RepairManaged(root string, a Adapter, scope string) (string, error) {
	if scope != "project" && scope != "user" {
		return "", fmt.Errorf("unsupported scope")
	}
	m, err := readManifest(root, a)
	if err != nil {
		return "", err
	}
	if m.Scope != scope {
		return "", fmt.Errorf("manifest scope %q does not match %q", m.Scope, scope)
	}
	files, err := skills.Files()
	if err != nil {
		return "", err
	}
	dir := skillDir(root, a)
	restored, preserved := 0, 0
	for name := range m.Files {
		expected, ok := files[name]
		if !ok {
			continue
		}
		path, err := safeJoin(dir, name)
		if err != nil {
			return "", err
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return "", err
			}
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return "", err
			}
			_, writeErr := f.Write(expected)
			closeErr := f.Close()
			if writeErr != nil {
				return "", writeErr
			}
			if closeErr != nil {
				return "", closeErr
			}
			restored++
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("refusing non-regular file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if hashBytes(data) != m.Files[name] {
			preserved++
		}
	}
	switch {
	case restored == 0 && preserved == 0:
		return "current", nil
	case preserved > 0:
		return fmt.Sprintf("repaired %d, preserved %d modified", restored, preserved), nil
	default:
		return fmt.Sprintf("repaired %d", restored), nil
	}
}

// UpdateManaged rewrites the bundled skill only when the current installation is
// clean; local edits block the update so nothing is lost.
func UpdateManaged(root string, a Adapter, scope string) (string, error) {
	if scope != "project" && scope != "user" {
		return "", fmt.Errorf("unsupported scope")
	}
	m, err := readManifest(root, a)
	if err != nil {
		return "", err
	}
	if m.Scope != scope {
		return "", fmt.Errorf("manifest scope %q does not match %q", m.Scope, scope)
	}
	if err = verifyManifestFiles(root, a, m); err != nil {
		return "", fmt.Errorf("local changes present; repair or review before update: %w", err)
	}
	hashes, err := bundleHashes()
	if err != nil {
		return "", err
	}
	if reflect.DeepEqual(m.Files, hashes) {
		return "current", nil
	}
	files, err := skills.Files()
	if err != nil {
		return "", err
	}
	dir := skillDir(root, a)
	for name, body := range files {
		path, err := safeJoin(dir, name)
		if err != nil {
			return "", err
		}
		if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return "", err
		}
		if err = os.WriteFile(path, body, 0o600); err != nil {
			return "", err
		}
	}
	m.Files = hashes
	m.SHA256 = hashes["SKILL.md"]
	m.AdapterVersion = 2
	m.InstalledAt = time.Now().UTC().Format(time.RFC3339)
	if err = writeManifest(root, a, m); err != nil {
		return "", err
	}
	return "updated", nil
}

// removeEmptyTree deletes the subtree at dir, keeping any directory that still
// holds content.
func removeEmptyTree(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			removeEmptyTree(filepath.Join(dir, e.Name()))
		}
	}
	if entries, err = os.ReadDir(dir); err == nil && len(entries) == 0 {
		os.Remove(dir)
	}
}

func manifestPath(root string, a Adapter) string {
	return filepath.Join(filepath.Dir(SkillPath(root, a)), ".ctxforge-manifest.json")
}

// Plan checks existing path components without creating them or following final-component symlinks.
func Plan(root string, a Adapter) (string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("root must be a real directory")
	}
	dir := root
	for _, part := range []string{a.Directory, "skills", "ctxforge-analyze"} {
		dir = filepath.Join(dir, part)
		info, err = os.Lstat(dir)
		if os.IsNotExist(err) {
			return "create", nil
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("refusing non-directory or symlink: %s", dir)
		}
	}
	path := SkillPath(root, a)
	_, err = os.Lstat(path)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("skill directory already exists without SKILL.md; review %s", dir)
	}
	if err != nil {
		return "", err
	}
	if err = Verify(root, a); err != nil {
		return "", err
	}
	return "current", nil
}

// InstallManaged never adopts an existing untracked file and never replaces existing content.
func InstallManaged(root string, a Adapter, scope string) (string, error) {
	if scope != "project" && scope != "user" {
		return "", fmt.Errorf("unsupported scope")
	}
	plan, err := Plan(root, a)
	if err != nil {
		return "", err
	}
	if plan == "current" {
		if err := ValidateManaged(root, a, scope); err == nil {
			return "current (managed)", nil
		}
		return "current (ownership not verified)", nil
	}
	created, err := Install(root, a)
	if err != nil {
		return "", err
	}
	if !created {
		return "current (ownership not verified)", nil
	}
	hashes, err := bundleHashes()
	if err != nil {
		return "", err
	}
	m := Manifest{SchemaVersion: 2, Target: a.Name, Scope: scope, Skill: "ctxforge-analyze", Destination: "SKILL.md", Source: "bundled canonical skill", SHA256: hashes["SKILL.md"], Files: hashes, AdapterVersion: 2, InstalledAt: time.Now().UTC().Format(time.RFC3339)}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(manifestPath(root, a), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("skill created but manifest could not be created: %w", err)
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return "", fmt.Errorf("skill created but manifest write failed: %w", writeErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("skill created but manifest close failed: %w", closeErr)
	}
	return "installed", nil
}

// ValidateManaged verifies a manifest and its current file without trusting paths from the manifest.
func ValidateManaged(root string, a Adapter, scope string) error {
	if err := Verify(root, a); err != nil {
		return err
	}
	path := manifestPath(root, a)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return fmt.Errorf("invalid manifest")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var m Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("invalid manifest")
	}
	hashes, err := bundleHashes()
	if err != nil {
		return err
	}
	if m.SchemaVersion != 2 || m.Target != a.Name || m.Scope != scope || m.Skill != "ctxforge-analyze" || m.Destination != "SKILL.md" || m.Source != "bundled canonical skill" || m.SHA256 != hashes["SKILL.md"] || !reflect.DeepEqual(m.Files, hashes) || m.AdapterVersion != 2 || m.InstalledAt == "" {
		return fmt.Errorf("manifest does not match installation")
	}
	if _, err = time.Parse(time.RFC3339, m.InstalledAt); err != nil {
		return fmt.Errorf("invalid manifest timestamp")
	}
	return nil
}
