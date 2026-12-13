package detection

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := Environment{OS: "linux", Home: home, Path: bin1 + ":" + bin2}
	r := get(t, Detect(e), "claude")
	if !r.ConfigDirectoryExists || r.InstalledEvidence {
		t.Fatalf("false positive: %+v", r)
	}
	for _, p := range []string{bin1, bin2} {
		if err := os.WriteFile(filepath.Join(p, "claude"), []byte("not executed"), 0o700); err != nil {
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
	_ = os.WriteFile(filepath.Join(bin, "codex.exe"), []byte("never execute"), 0o600)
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
	_ = os.WriteFile(filepath.Join(bin, "codex"), []byte("x"), 0o700)
	r := Detect(Environment{OS: "linux", Home: home, Path: bin})
	if !get(t, r, "codex").InstalledEvidence || get(t, r, "copilot").InstalledEvidence {
		t.Fatal("invented relationship")
	}
}

func TestPackageManagerBinDetection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable fixture")
	}
	home := t.TempDir()
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localBin, "claude"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	// PATH is empty; the tool is found only through the package-manager bin dirs.
	r := get(t, Detect(Environment{OS: "linux", Home: home}), "claude")
	if !r.InstalledEvidence || len(r.CLIExecutables) != 1 {
		t.Fatalf("package-manager bin not detected: %+v", r)
	}
}

func TestRunningProbeNeverExecutes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/proc probe is Linux-only")
	}
	if got := runningProbe("ctxforge-definitely-not-running"); got != "not-detected" {
		t.Fatalf("expected not-detected, got %q", got)
	}
	if got := runningProbe(""); got != "unknown" {
		t.Fatalf("expected unknown for empty name, got %q", got)
	}
}

func TestLinuxIDECandidates(t *testing.T) {
	p := ideCandidates(Environment{OS: "linux", Home: "/h"}, "zed")
	want := filepath.Join("/opt", "Zed", "zed")
	found := false
	for _, v := range p {
		if v == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing %q in %v", want, p)
	}
}

func TestWindowsStartMenuCandidates(t *testing.T) {
	env := Environment{OS: "windows", LocalAppData: "LAD", ProgramFiles: "PF", AppData: "AD", ProgramData: "PD"}
	got := strings.Join(ideCandidates(env, "cursor"), "|")
	want := []string{
		filepath.Join("LAD", "Programs", "Cursor", "Cursor.exe"),
		filepath.Join("PF", "Cursor", "Cursor.exe"),
		filepath.Join("PD", "Microsoft", "Windows", "Start Menu", "Programs", "Cursor"),
		filepath.Join("AD", "Microsoft", "Windows", "Start Menu", "Programs", "Cursor"),
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %q", w, got)
		}
	}
}
