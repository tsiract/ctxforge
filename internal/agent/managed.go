package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/tsiract/ctxforge/skills"
	"os"
	"path/filepath"
	"reflect"
	"time"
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
		sum := sha256.Sum256(b)
		result[p] = hex.EncodeToString(sum[:])
	}
	return result, nil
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
	f, err := os.OpenFile(manifestPath(root, a), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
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
