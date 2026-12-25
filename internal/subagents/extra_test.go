package subagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeNilRoles(t *testing.T) {
	var c Config
	c.Normalize()
	if c.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d, want %d", c.SchemaVersion, SchemaVersion)
	}
	if c.Roles == nil {
		t.Fatalf("normalize must create the roles map")
	}
	if got := c.ModelFor("coder"); got != string(TierSmall) {
		t.Fatalf("coder = %q, want %q", got, TierSmall)
	}
}

func TestModelForFallsBackToDefaults(t *testing.T) {
	c := Config{Roles: map[string]RoleSetting{}}
	if got := c.ModelFor("coder"); got != string(TierSmall) {
		t.Fatalf("a role with no setting should use its default tier, got %q", got)
	}
	if got := c.ModelFor("nobody"); got != string(TierInherit) {
		t.Fatalf("an unknown role should inherit, got %q", got)
	}
	// An explicitly empty model also falls back.
	c.Roles["coder"] = RoleSetting{Model: ""}
	if got := c.ModelFor("coder"); got != string(TierSmall) {
		t.Fatalf("an empty model should fall back to the tier, got %q", got)
	}
}

func TestLoadConfigRejectsBadJSON(t *testing.T) {
	root := t.TempDir()
	path := ConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{ not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(root); err == nil {
		t.Fatalf("invalid JSON must error")
	}
}

func TestLoadOrConfigReturnsStoredConfig(t *testing.T) {
	root := t.TempDir()
	cfg := DefaultConfig()
	cfg.MainModel = "opus"
	if err := SaveConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadOrConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.MainModel != "opus" {
		t.Fatalf("stored config should be returned, got %+v", got)
	}
}

func TestSaveConfigReportsMkdirFailure(t *testing.T) {
	root := t.TempDir()
	// A regular file where the .ai-context directory should be blocks MkdirAll.
	if err := os.WriteFile(filepath.Join(root, ".ai-context"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(root, DefaultConfig()); err == nil {
		t.Fatalf("save should fail when the directory cannot be created")
	}
}

func TestMustJSONFallbackOnMarshalError(t *testing.T) {
	if got := string(mustJSON(make(chan int))); got != "{}\n" {
		t.Fatalf("an unmarshalable value should yield the empty object, got %q", got)
	}
}

func TestWriteNewReportsOpenError(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A file as a parent directory yields a non-IsExist open error.
	if _, err := writeNew(filepath.Join(blocker, "child"), []byte("x")); err == nil {
		t.Fatalf("writing under a file should error")
	}
}

func TestFrontmatterSkipsEmptyValue(t *testing.T) {
	got := frontmatter([][2]string{{"name", "role"}, {"model", ""}})
	if got != "---\nname: \"role\"\n---\n" {
		t.Fatalf("an empty value must be skipped, got %q", got)
	}
}

func TestBuildFactoryDefaultsToInherit(t *testing.T) {
	r, _ := RoleByID("coder")
	if got := buildFactory(r, ""); !strings.Contains(got, `model: "inherit"`) {
		t.Fatalf("an unset factory model should default to inherit:\n%s", got)
	}
}

func TestPlanStatuses(t *testing.T) {
	root := t.TempDir()
	// Nothing exists yet: role files would be created, the config would be written.
	results, _, err := Plan(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(results, ConfigPath(root), "would write") {
		t.Fatalf("config should be planned as written; got %+v", results)
	}
	coder := filepath.Join(root, ".claude/agents/coder.md")
	if !hasStatus(results, coder, "would create") {
		t.Fatalf("a missing role file should be planned as create; got %+v", results)
	}

	// After install, identical files are recognised.
	if _, _, err := Install(root, "claude", "project", DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	results, _, err = Plan(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(results, coder, "already present (identical)") {
		t.Fatalf("an identical file should be recognised; got %+v", results)
	}

	// An edited file is left unchanged.
	if err := os.WriteFile(coder, []byte("edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	results, _, err = Plan(root, "claude", "project", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(results, coder, "exists (left unchanged)") {
		t.Fatalf("an edited file should be left unchanged; got %+v", results)
	}
}

func hasStatus(results []Result, path, status string) bool {
	for _, r := range results {
		if r.Path == path && r.Status == status {
			return true
		}
	}
	return false
}

func TestPlanNonNativeTargetWritesPortableOnly(t *testing.T) {
	root := t.TempDir()
	results, sup, err := Plan(root, "codex", "project", DefaultConfig())
	if err != nil {
		t.Fatalf("planning a non-native target must not error: %v", err)
	}
	if sup.Native {
		t.Fatalf("codex should not be native: %+v", sup)
	}
	if !hasStatus(results, ConfigPath(root), "would write") {
		t.Fatalf("config should be planned as written; got %+v", results)
	}
	if !hasStatus(results, PortablePath(root), "would create") {
		t.Fatalf("portable contract should be planned; got %+v", results)
	}
	if len(results) != 2 {
		t.Fatalf("a non-native target writes only the config and the portable contract; got %+v", results)
	}
}

func TestPlanUserScopeRequiresUserDir(t *testing.T) {
	for _, target := range []string{"copilot", "kilo"} {
		if _, _, err := Plan(t.TempDir(), target, "user", DefaultConfig()); err == nil {
			t.Fatalf("%s should reject user scope in plan", target)
		}
	}
}

func TestPlanUserScopeHomeError(t *testing.T) {
	t.Setenv("HOME", "")
	if _, _, err := Plan(t.TempDir(), "claude", "user", DefaultConfig()); err == nil {
		t.Fatalf("plan should fail when home cannot be resolved")
	}
}

func TestPlanUserScopeUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	results, _, err := Plan(t.TempDir(), "claude", "user", DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !hasStatus(results, filepath.Join(home, ".claude/agents/coder.md"), "would create") {
		t.Fatalf("plan should target the home directory; got %+v", results)
	}
}

func TestInstallMkdirFailure(t *testing.T) {
	root := t.TempDir()
	// A file where the tool's directory should be blocks MkdirAll.
	if err := os.WriteFile(filepath.Join(root, ".claude"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Install(root, "claude", "project", DefaultConfig()); err == nil {
		t.Fatalf("install should fail when the target directory cannot be created")
	}
}

func TestInstallSaveConfigFailure(t *testing.T) {
	root := t.TempDir()
	// The tool directory is fine but the config directory is blocked, so the
	// failure surfaces when SaveConfig runs.
	if err := os.WriteFile(filepath.Join(root, ".ai-context"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Install(root, "claude", "project", DefaultConfig()); err == nil {
		t.Fatalf("install should fail when the config cannot be saved")
	}
}

func TestInstallUserScopeHomeError(t *testing.T) {
	t.Setenv("HOME", "")
	if _, _, err := Install(t.TempDir(), "claude", "user", DefaultConfig()); err == nil {
		t.Fatalf("install should fail when home cannot be resolved")
	}
}
