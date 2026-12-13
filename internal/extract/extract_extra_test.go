package extract

import (
	"os"
	"path/filepath"
	"testing"
)

func readTestFile(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func TestExtraParseGoSum(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.sum",
		"github.com/pkg/errors v0.9.1 h1:FEBLx1zS214owpjy7qsBeixbURkuhQAwrK5UwLGTwt4=\n"+
			"github.com/pkg/errors v0.9.1/go.mod h1:bwawxfHBFNV+L2hUp1rHADufV3IMtnDRdf1r5NINEl0=\n"+
			"golang.org/x/text v0.3.0 h1:abcdef=\n")

	versions, truncated := parseGoSum(readTestFile(t, root, "go.sum"))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	if len(versions) != 2 {
		t.Fatalf("expected two modules (the /go.mod duplicate dropped), got %+v", versions)
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["github.com/pkg/errors"] != "v0.9.1" {
		t.Errorf("errors version = %q", got["github.com/pkg/errors"])
	}
	if got["golang.org/x/text"] != "v0.3.0" {
		t.Errorf("text version = %q", got["golang.org/x/text"])
	}
}

func TestExtraParsePackageLock(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package-lock.json", `{
		"lockfileVersion": 3,
		"packages": {
			"": {"version": "1.0.0"},
			"node_modules/left-pad": {"version": "1.3.0"},
			"node_modules/@scope/pkg": {"version": "2.0.0"}
		}
	}`)

	versions, truncated := parsePackageLock(readTestFile(t, root, "package-lock.json"))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["left-pad"] != "1.3.0" {
		t.Errorf("left-pad version = %q", got["left-pad"])
	}
	if got["@scope/pkg"] != "2.0.0" {
		t.Errorf("@scope/pkg version = %q", got["@scope/pkg"])
	}
	if len(got) != 2 {
		t.Errorf("expected two packages, got %+v", got)
	}
}

func TestExtraParseYarnLock(t *testing.T) {
	root := t.TempDir()
	write(t, root, "yarn.lock",
		"# yarn lockfile v1\n\n"+
			"\"left-pad@^1.3.0\":\n  version \"1.3.0\"\n  resolved \"https://example/left-pad\"\n\n"+
			"\"@scope/pkg@^2.0.0\":\n  version \"2.0.0\"\n")

	versions, truncated := parseYarnLock(string(readTestFile(t, root, "yarn.lock")))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["left-pad"] != "1.3.0" {
		t.Errorf("left-pad version = %q", got["left-pad"])
	}
	if got["@scope/pkg"] != "2.0.0" {
		t.Errorf("@scope/pkg version = %q", got["@scope/pkg"])
	}
	if len(got) != 2 {
		t.Errorf("expected two packages, got %+v", got)
	}
}

func TestExtraParseTOMLPackages(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Cargo.lock",
		"[[package]]\nname = \"serde\"\nversion = \"1.0.0\"\n\n"+
			"[[package]]\nname = \"tokio\"\nversion = \"1.30.0\"\n")

	versions, truncated := parseTOMLPackages(string(readTestFile(t, root, "Cargo.lock")))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["serde"] != "1.0.0" {
		t.Errorf("serde version = %q", got["serde"])
	}
	if got["tokio"] != "1.30.0" {
		t.Errorf("tokio version = %q", got["tokio"])
	}
	if len(got) != 2 {
		t.Errorf("expected two packages, got %+v", got)
	}
}

func TestExtraManifestKind(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"package.json", "npm"},
		{"composer.json", "composer"},
		{"go.mod", "go.mod"},
		{"Cargo.toml", "cargo"},
		{"pyproject.toml", "pyproject"},
		{"requirements.txt", "requirements"},
		{"Gemfile", "gemfile"},
		{"pom.xml", "maven"},
		{"build.gradle", "gradle"},
		{"build.gradle.kts", "gradle"},
		{"Package.swift", "swiftpm"},
		{"pubspec.yaml", "pubspec"},
		{"tauri.conf.json", "tauri"},
		{"App.csproj", "csproj"},
		{"App.fsproj", "csproj"},
		{"App.sln", ""},
		{"notes.txt", ""},
	}
	for _, c := range cases {
		if got := manifestKind(c.base, c.base); got != c.want {
			t.Errorf("manifestKind(%q) = %q, want %q", c.base, got, c.want)
		}
	}
}

func TestExtraParseManifestNpm(t *testing.T) {
	body := `{"dependencies":{"react":"18"},"devDependencies":{"vite":"5"},"scripts":{"test":"vitest","build":"vite build"}}`
	groups := map[string][]string{}
	for _, d := range parseManifest("npm", []byte(body)) {
		groups[d.Group] = d.Names
	}
	if got := groups["dependencies"]; len(got) != 1 || got[0] != "react" {
		t.Errorf("dependencies = %+v", got)
	}
	if got := groups["devDependencies"]; len(got) != 1 || got[0] != "vite" {
		t.Errorf("devDependencies = %+v", got)
	}
	// Script names are sorted and their bodies are not read.
	if got := groups["scripts"]; len(got) != 2 || got[0] != "build" || got[1] != "test" {
		t.Errorf("scripts = %+v", got)
	}

	// Invalid JSON is reported rather than panicking.
	bad := parseManifest("npm", []byte("not json"))
	if len(bad) != 1 || bad[0].Group != "unreadable" {
		t.Errorf("invalid JSON should be unreadable: %+v", bad)
	}
}

func TestExtraExtractRoutes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.go", "package main\n\nfunc main() {\n\thttp.HandleFunc(\"/health\", h)\n\tmux.HandleFunc(\"/users\", h)\n}\n")
	write(t, root, "server.js", "const app = express();\napp.get('/api/users', h);\napp.post('/api/users', h);\n")
	write(t, root, "api.py", "@app.get('/items')\ndef items(): ...\n")
	// Route patterns inside test files must be ignored.
	write(t, root, "routes_test.go", "package main\n\nfunc x() { http.HandleFunc(\"/ignored\", h) }\n")

	paths := []string{"main.go", "server.js", "api.py", "routes_test.go"}
	found := map[string]bool{}
	for _, r := range extractRoutes(root, paths) {
		found[r.Framework+"\x00"+r.Method+"\x00"+r.Path] = true
	}

	for _, want := range []struct{ framework, method, path string }{
		{"net/http", "", "/health"},
		{"net/http", "", "/users"},
		{"node-router", "GET", "/api/users"},
		{"node-router", "POST", "/api/users"},
		{"python-router", "GET", "/items"},
	} {
		key := want.framework + "\x00" + want.method + "\x00" + want.path
		if !found[key] {
			t.Errorf("missing route %s %s (%s)", want.method, want.path, want.framework)
		}
	}
	if found["net/http\x00\x00/ignored"] {
		t.Error("routes in test files should be skipped")
	}
}

func TestExtraWorkspacePatterns(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"workspaces":["packages/*","apps/web"]}`)
	write(t, root, "pnpm-workspace.yaml", "packages:\n  - 'tools/*'\n  - services/api\n")
	write(t, root, "go.work", "go 1.23\n\nuse (\n\t./mod/a\n\t./mod/b\n)\n")

	got := workspacePatterns(root)
	want := []string{"packages/*", "apps/web", "tools/*", "services/api", "./mod/a", "./mod/b"}
	if len(got) != len(want) {
		t.Fatalf("workspacePatterns = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("workspacePatterns[%d] = %q, want %q (all: %v)", i, got[i], want[i], got)
		}
	}

	// The object form of the npm "workspaces" field is also accepted.
	objRoot := t.TempDir()
	write(t, objRoot, "package.json", `{"workspaces":{"packages":["lib/*"]}}`)
	if got := workspacePatterns(objRoot); len(got) != 1 || got[0] != "lib/*" {
		t.Fatalf("object-form workspaces = %v, want [lib/*]", got)
	}
}
