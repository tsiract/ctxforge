package detection

import (
	"runtime"
	"testing"
)

func TestCurrentReadsProcessEnvironment(t *testing.T) {
	t.Setenv("PATH", "/example/bin")
	t.Setenv("LOCALAPPDATA", "/lad")
	t.Setenv("APPDATA", "/ad")
	t.Setenv("ProgramData", "/pd")
	env := Current()
	if env.OS != runtime.GOOS {
		t.Fatalf("expected OS %q, got %q", runtime.GOOS, env.OS)
	}
	if env.Path != "/example/bin" || env.LocalAppData != "/lad" || env.AppData != "/ad" || env.ProgramData != "/pd" {
		t.Fatalf("environment not read from process: %+v", env)
	}
}
