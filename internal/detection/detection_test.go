package detection

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func get(t *testing.T, r []Result, id string) Result {
	t.Helper()
	for _, v := range r {
		if v.ID == id {
			return v
		}
	}
	t.Fatal("missing target")
	return Result{}
}
func TestOfflineDetectionDistinguishesConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH fixture")
	}
	home := t.TempDir()
	bin1 := t.TempDir()
	bin2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	e := Environment{OS: "linux", Home: home, Path: bin1 + ":" + bin2}
	r := get(t, Detect(e), "claude")
	if !r.ConfigDirectoryExists || r.InstalledEvidence {
		t.Fatalf("false positive: %+v", r)
	}
	for _, p := range []string{bin1, bin2} {
		if err := os.WriteFile(filepath.Join(p, "claude"), []byte("not executed"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	r = get(t, Detect(e), "claude")
	if len(r.CLIExecutables) != 2 || !r.InstalledEvidence || r.Version != "unknown" {
		t.Fatalf("%+v", r)
	}
}
func TestWindowsExecutableWithoutConfig(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex.exe"), []byte("never execute"), 0600)
	r := get(t, Detect(Environment{OS: "windows", Home: home, Path: bin}), "codex")
	if len(r.CLIExecutables) != 1 || r.ConfigDirectoryExists {
		t.Fatalf("%+v", r)
	}
}
func TestMacBundleCandidates(t *testing.T) {
	p := ideCandidates(Environment{OS: "darwin", Home: "/example"}, "cursor")
	if len(p) != 2 || p[0] != filepath.Join("/Applications", "Cursor.app", "Contents", "MacOS", "Cursor") {
		t.Fatalf("%v", p)
	}
}
func TestNoUnrelatedAgentsInferred(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH fixture")
	}
	home := t.TempDir()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex"), []byte("x"), 0700)
	r := Detect(Environment{OS: "linux", Home: home, Path: bin})
	if !get(t, r, "codex").InstalledEvidence || get(t, r, "copilot").InstalledEvidence {
		t.Fatal("invented relationship")
	}
}
