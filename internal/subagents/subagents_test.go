package subagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/registry"
)

func TestRolesCoverEveryDefault(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d", cfg.SchemaVersion)
	}
	for _, r := range Roles() {
		s, ok := cfg.Roles[r.ID]
		if !ok {
			t.Fatalf("role %q missing from default config", r.ID)
		}
		if s.Model != string(r.Tier) {
			t.Fatalf("role %q model = %q, want tier %q", r.ID, s.Model, r.Tier)
		}
	}
}

func TestDefaultModelFor(t *testing.T) {
	cases := map[string]Tier{
		"researcher": TierSmall,
		"documenter": TierBalanced,
		"coder":      TierSmall,
		"reviewer":   TierBalanced,
		"operator":   TierSmall,
		"unknown":    TierInherit,
	}
	for id, want := range cases {
		if got := DefaultModelFor(id); got != want {
			t.Fatalf("DefaultModelFor(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestNormalizeFillsMissingWithoutOverwriting(t *testing.T) {
	cfg := Config{Roles: map[string]RoleSetting{"coder": {Model: "opus"}}}
	cfg.Normalize()
	if cfg.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d", cfg.SchemaVersion)
	}
	if got := cfg.ModelFor("coder"); got != "opus" {
		t.Fatalf("coder = %q, want opus (user value preserved)", got)
	}
	if got := cfg.ModelFor("reviewer"); got != string(TierBalanced) {
		t.Fatalf("reviewer = %q, want default %q", got, TierBalanced)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	root := t.TempDir()
	cfg := DefaultConfig()
	cfg.MainModel = "sonnet"
	cfg.Roles["coder"] = RoleSetting{Model: "haiku"}
	if err := SaveConfig(root, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.MainModel != "sonnet" || got.ModelFor("coder") != "haiku" {
		t.Fatalf("round trip lost values: %+v", got)
	}
}

func TestLoadOrConfigDefaultsOnMiss(t *testing.T) {
	cfg, err := LoadOrConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ModelFor("coder") != string(TierSmall) {
		t.Fatalf("expected default config, got %+v", cfg)
	}
}

func TestPortableDocContainsRoles(t *testing.T) {
	doc := portableDoc(DefaultConfig())
	if !strings.Contains(doc, marker) {
		t.Fatal("portable doc must carry the generated marker")
	}
	for _, r := range Roles() {
		if !strings.Contains(doc, r.ID) {
			t.Fatalf("portable doc missing role %q", r.ID)
		}
	}
}

func TestSupportListCoversRegistry(t *testing.T) {
	if len(SupportList()) != len(registry.All()) {
		t.Fatalf("support list %d != registry %d", len(SupportList()), len(registry.All()))
	}
}

func TestSupportsTargets(t *testing.T) {
	for _, target := range []string{"claude", "cursor", "copilot", "gemini", "opencode", "factory", "kilo"} {
		if !Supports(target) {
			t.Fatalf("%q should have a native format", target)
		}
	}
	for _, target := range []string{"codex", "zed"} {
		if Supports(target) {
			t.Fatalf("%q should not have a native format", target)
		}
		if s := SupportFor(target); s.Native || s.Note == "" {
			t.Fatalf("%q support = %+v, want non-native with a note", target, s)
		}
	}
}

func TestWriteNewNeverReplaces(t *testing.T) {
	path := ConfigPath(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if created, err := writeNew(path, []byte("first")); err != nil || !created {
		t.Fatalf("first write created=%v err=%v", created, err)
	}
	if created, err := writeNew(path, []byte("second")); err != nil || created {
		t.Fatalf("second write created=%v err=%v", created, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first" {
		t.Fatalf("content = %q, want first", data)
	}
}
