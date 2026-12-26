package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// Embedding carries a map, so the structs are not comparable with ==.
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("expected defaults, got %+v", cfg)
	}
}

func TestLoadOverridesAndFallsBackOnInvalid(t *testing.T) {
	root := t.TempDir()
	body := `{"host":"0.0.0.0","port":9001,"webPort":0,"e2ePort":70000}`
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Host != "0.0.0.0" || cfg.Port != 9001 {
		t.Fatalf("expected host/port override, got %+v", cfg)
	}
	// A zero or out-of-range port falls back to the default, not to zero.
	if cfg.WebPort != Defaults().WebPort || cfg.E2EPort != Defaults().E2EPort {
		t.Fatalf("expected invalid ports to default, got %+v", cfg)
	}
}

func TestLoadMalformedFileIsAnError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("expected an error for a malformed ctxforge.config.json")
	}
}

func TestBaseURLRewritesWildcard(t *testing.T) {
	c := Defaults()
	if got := c.BaseURL(); got != "http://127.0.0.1:7717" {
		t.Fatalf("base url: %s", got)
	}
	c.Host = "0.0.0.0"
	if got := c.BaseURL(); got != "http://127.0.0.1:7717" {
		t.Fatalf("wildcard base url: %s", got)
	}
}

func TestLoadEnvFile(t *testing.T) {
	const preset = "CTXFORGE_CONFIG_TEST_PRESET"
	t.Setenv(preset, "from-env")

	const fresh = "CTXFORGE_CONFIG_TEST_FRESH"
	_ = os.Unsetenv(fresh)
	t.Cleanup(func() { _ = os.Unsetenv(fresh) })

	root := t.TempDir()
	body := "# a comment\n" +
		preset + "=from-file\n" +
		"\n" +
		"export " + fresh + " = \"quoted value\"\n" +
		"1INVALID=x\n"
	if err := os.WriteFile(filepath.Join(root, EnvFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	LoadEnvFile(root)

	if got := os.Getenv(preset); got != "from-env" {
		t.Fatalf("an existing env var must win, got %q", got)
	}
	if got := os.Getenv(fresh); got != "quoted value" {
		t.Fatalf("expected the file to set the fresh var, got %q", got)
	}
	if _, ok := os.LookupEnv("1INVALID"); ok {
		t.Fatal("an invalid key must be skipped")
	}
}

func TestLoadEnvFileMissingIsSilent(t *testing.T) {
	LoadEnvFile(t.TempDir()) // must not panic or set anything
}

func TestScaffoldWritesOnlyMissingFiles(t *testing.T) {
	root := t.TempDir()
	created, err := Scaffold(root)
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	if len(created) != 2 {
		t.Fatalf("expected two files written, got %v", created)
	}
	// The scaffolded config must load back to the documented defaults.
	cfg, err := Load(root)
	if err != nil {
		t.Fatalf("load scaffolded config: %v", err)
	}
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("scaffolded config is not the default, got %+v", cfg)
	}
	// A second run must not overwrite an edited file.
	edited := []byte("# edited\n")
	if err := os.WriteFile(filepath.Join(root, EnvFileName), edited, 0o600); err != nil {
		t.Fatal(err)
	}
	created, err = Scaffold(root)
	if err != nil {
		t.Fatalf("rescaffold: %v", err)
	}
	if len(created) != 0 {
		t.Fatalf("rescaffold should write nothing, wrote %v", created)
	}
	got, err := os.ReadFile(filepath.Join(root, EnvFileName))
	if err != nil || string(got) != string(edited) {
		t.Fatalf("scaffold overwrote the file: %v %q", err, got)
	}
}
