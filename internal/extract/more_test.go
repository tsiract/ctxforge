package extract

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoreParseLockfileDispatch(t *testing.T) {
	cases := []struct {
		kind string
		data string
		ok   bool
	}{
		{"go.sum", "example.com/x v1.0.0 h1:abc=\n", true},
		{"package-lock.json", `{"dependencies":{"left-pad":{"version":"1.0.0"}}}`, true},
		{"yarn.lock", "\"left-pad@^1.0.0\":\n  version \"1.0.0\"\n", true},
		{"pnpm-lock.yaml", "  /left-pad@1.0.0:\n", true},
		{"Cargo.lock", "[[package]]\nname = \"serde\"\nversion = \"1.0.0\"\n", true},
		{"poetry.lock", "[[package]]\nname = \"click\"\nversion = \"8.0.0\"\n", true},
		{"composer.lock", `{"packages":[{"name":"a/b","version":"1.0"}]}`, true},
		{"Gemfile.lock", "GEM\n  specs:\n    rails (7.0.0)\n", true},
		{"Pipfile.lock", `{"default":{"flask":{"version":"==2.0"}}}`, true},
		{"unknown", "anything", false},
	}
	for _, c := range cases {
		versions, truncated := parseLockfile(c.kind, []byte(c.data))
		if (len(versions) > 0) != c.ok {
			t.Errorf("parseLockfile(%q) returned %d versions (truncated=%v), want ok=%v", c.kind, len(versions), truncated, c.ok)
		}
	}
}

func TestMoreParsePnpmLock(t *testing.T) {
	text := "# comment\n" +
		"  /left-pad@1.3.0:\n" +
		"    resolution: {integrity: sha}\n" +
		"  /right-pad@2.0.0:\n" +
		"    version: 2.0.1\n"
	versions, truncated := parsePnpmLock(text)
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
	// A following "version:" line overrides the header version.
	if got["right-pad"] != "2.0.1" {
		t.Errorf("right-pad version = %q", got["right-pad"])
	}
}

func TestMoreParseComposerLock(t *testing.T) {
	versions, truncated := parseComposerLock([]byte(`{
		"packages": [{"name": "a/b", "version": "1.0.0"}],
		"packages-dev": [{"name": "c/d", "version": "2.0.0"}, {"name": "", "version": "x"}]
	}`))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["a/b"] != "1.0.0" || got["c/d"] != "2.0.0" {
		t.Errorf("composer versions = %+v", got)
	}
	if v, _ := parseComposerLock([]byte("not json")); len(v) != 0 {
		t.Errorf("expected invalid JSON to yield no versions, got %+v", v)
	}
}

func TestMoreParseGemfileLock(t *testing.T) {
	text := "GEM\n" +
		"  remote: https://rubygems.org/\n" +
		"  specs:\n" +
		"    rails (7.0.0)\n" +
		"    rack (2.2.0)\n" +
		"\n" +
		"PLATFORMS\n" +
		"  ruby\n"
	versions, truncated := parseGemfileLock(text)
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["rails"] != "7.0.0" || got["rack"] != "2.2.0" {
		t.Errorf("gem versions = %+v", got)
	}
}

func TestMoreParsePipfileLock(t *testing.T) {
	versions, truncated := parsePipfileLock([]byte(`{
		"default": {"flask": {"version": "==2.0.1"}},
		"develop": {"pytest": {"version": "==7.0.0"}}
	}`))
	if truncated {
		t.Fatal("did not expect truncation")
	}
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["flask"] != "2.0.1" || got["pytest"] != "7.0.0" {
		t.Errorf("pipfile versions = %+v", got)
	}
	if v, _ := parsePipfileLock([]byte("{bad")); len(v) != 0 {
		t.Errorf("expected invalid JSON to yield no versions, got %+v", v)
	}
}

func TestMoreParsePackageLockBranches(t *testing.T) {
	// packages map: empty key (no node_modules), explicit name, entry without
	// node_modules, and an entry with no version.
	versions, _ := parsePackageLock([]byte(`{
		"packages": {
			"": {"version": "0.0.0"},
			"node_modules/a": {"version": "1.0.0"},
			"node_modules/b": {"version": "2.0.0", "name": "renamed-b"},
			"weird": {"version": "3.0.0"},
			"node_modules/noversion": {}
		}
	}`))
	got := map[string]string{}
	for _, v := range versions {
		got[v.Name] = v.Version
	}
	if got["a"] != "1.0.0" {
		t.Errorf("a version = %q", got["a"])
	}
	if got["renamed-b"] != "2.0.0" {
		t.Errorf("explicit name not used: %+v", got)
	}
	if len(got) != 2 {
		t.Errorf("expected two packages, got %+v", got)
	}

	// v1 nested dependencies map, including an empty version that is skipped.
	dep, _ := parsePackageLock([]byte(`{"dependencies":{"foo":{"version":"1.0.0"},"bar":{"version":""}}}`))
	if len(dep) != 1 || dep[0].Name != "foo" {
		t.Errorf("v1 dependencies = %+v", dep)
	}

	if v, _ := parsePackageLock([]byte("{nope")); len(v) != 0 {
		t.Errorf("expected invalid JSON to yield no versions, got %+v", v)
	}
}

func TestMoreCappedTruncation(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < maxVersions+5; i++ {
		fmt.Fprintf(&sb, "example.com/mod%d v1.0.0 h1:abc=\n", i)
	}
	versions, truncated := parseGoSum([]byte(sb.String()))
	if !truncated {
		t.Fatal("expected truncation")
	}
	if len(versions) != maxVersions {
		t.Fatalf("expected %d versions, got %d", maxVersions, len(versions))
	}
}

func TestMoreSortVersionsTie(t *testing.T) {
	v := []Version{{Name: "a", Version: "2.0.0"}, {Name: "a", Version: "1.0.0"}}
	sortVersions(v)
	if v[0].Version != "1.0.0" || v[1].Version != "2.0.0" {
		t.Errorf("versions not ordered by version: %+v", v)
	}
}

func TestMoreParseTOMLPreambleAndSections(t *testing.T) {
	// A line before any [[package]] and a following single-bracket section.
	text := "# leading comment\n" +
		"[[package]]\n" +
		"name = \"serde\"\n" +
		"version = \"1.0.0\"\n" +
		"[metadata]\n" +
		"checksum = \"abc\"\n"
	versions, _ := parseTOMLPackages(text)
	if len(versions) != 1 || versions[0].Name != "serde" || versions[0].Version != "1.0.0" {
		t.Fatalf("toml versions = %+v", versions)
	}
}

func TestMoreParseManifestKinds(t *testing.T) {
	steps := []struct {
		kind  string
		data  string
		group string
		name  string
	}{
		{"composer", `{"require":{"laravel/framework":"^10"},"require-dev":{"phpunit/phpunit":"^10"},"scripts":{"test":"x"}}`, "require", "laravel/framework"},
		{"tauri", `{"build":{},"tauri":{"windows":["main"]}}`, "config_keys", "build"},
		{"go.mod", "module example.com/x\n\nrequire github.com/pkg/errors v0.9.1\n", "require", "github.com/pkg/errors"},
		{"requirements", "# c\nflask\ndjango==4.0\n-r other.txt\n", "requirements", "flask"},
		{"gemfile", "source 'https://rubygems.org'\ngem 'rails', '7.0'\n", "gems", "rails"},
		{"cargo", "[package]\nname = \"x\"\n[dependencies]\nserde = \"1\"\n", "sections", "package"},
		{"pyproject", "[project]\nname = \"x\"\ndependencies = [\n  \"fastapi\",\n]\n", "dependencies", "fastapi"},
		{"pubspec", "[section]\nname: x\n", "sections", "section"},
		{"csproj", `<TargetFramework>net8.0</TargetFramework><PackageReference Include="X" /><FrameworkReference Include="Y" />`, "packages", "X"},
		{"maven", "<artifactId>core</artifactId>", "artifacts", "core"},
		{"gradle", "dependencies {\n  implementation 'com.x:y:1.0'\n}\n", "dependencies", "com.x:y:1.0"},
		{"swiftpm", `.package(url: "https://github.com/x/y.git", from: "1.0.0")`, "packages", "https://github.com/x/y.git"},
	}
	for _, s := range steps {
		found := false
		for _, d := range parseManifest(s.kind, []byte(s.data)) {
			if d.Group != s.group {
				continue
			}
			for _, n := range d.Names {
				if n == s.name {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("parseManifest(%q) did not report %s/%s: %+v", s.kind, s.group, s.name, parseManifest(s.kind, []byte(s.data)))
		}
	}

	// Invalid JSON inside the JSON-based kinds is reported as unreadable.
	for _, kind := range []string{"composer", "tauri"} {
		got := parseManifest(kind, []byte("not json"))
		if len(got) != 1 || got[0].Group != "unreadable" {
			t.Errorf("parseManifest(%q) invalid JSON = %+v", kind, got)
		}
	}
}

func seeIDs(p, base, ext string) map[string]bool {
	d := newDetector()
	d.see(p, base, ext)
	ids := map[string]bool{}
	for id := range d.hits {
		ids[id] = true
	}
	return ids
}

func TestMoreSeeMarkerBranches(t *testing.T) {
	cases := []struct {
		p, base, ext, want string
	}{
		{"bunfig.toml", "bunfig.toml", "", "bun-project"},
		{"App.tsx", "App.tsx", ".tsx", "react"},
		{"Card.svelte", "Card.svelte", ".svelte", "svelte"},
		{"Card.vue", "Card.vue", ".vue", "vue"},
		{"artisan", "artisan", "", "laravel"},
		{"composer.json", "composer.json", ".json", "php-composer"},
		{"package.json", "package.json", ".json", "javascript-package"},
		{"serverless.yml", "serverless.yml", ".yml", "serverless"},
		{"cdk.json", "cdk.json", ".json", "infrastructure-as-code"},
		{"App/Info.plist", "Info.plist", ".plist", "apple-bundle"},
		{"Package.swift", "Package.swift", ".swift", "swift-package"},
		{"project.godot", "project.godot", "", "godot"},
		{"tauri.conf.json", "tauri.conf.json", ".json", "tauri"},
		{"AndroidManifest.xml", "AndroidManifest.xml", ".xml", "android"},
		{"pubspec.yaml", "pubspec.yaml", ".yaml", "flutter"},
		{"Kconfig", "Kconfig", "", "kernel"},
		{"Cargo.toml", "Cargo.toml", ".toml", "rust-project"},
		{"pom.xml", "pom.xml", ".xml", "java-maven"},
		{"build.gradle", "build.gradle", ".gradle", "java-gradle"},
		{"go.mod", "go.mod", ".mod", "go-project"},
		{"requirements.txt", "requirements.txt", ".txt", "python-project"},
		{"Gemfile", "Gemfile", "", "ruby-project"},
		{"next.config.js", "next.config.js", ".js", "nextjs"},
		{"nuxt.config.ts", "nuxt.config.ts", ".ts", "nuxt"},
		{"svelte.config.js", "svelte.config.js", ".js", "svelte"},
		{"vite.config.ts", "vite.config.ts", ".ts", "vite-build"},
		{"angular.json", "angular.json", ".json", "angular"},
		{"manage.py", "manage.py", ".py", "django"},
		{"Procfile", "Procfile", "", "procfile"},
		{"wrangler.toml", "wrangler.toml", ".toml", "cloudflare-workers"},
		{"vercel.json", "vercel.json", ".json", "hosted-deployment"},
		{"Chart.yaml", "Chart.yaml", ".yaml", "helm"},
		{"compose.yaml", "compose.yaml", ".yaml", "container"},
		{"firebase.json", "firebase.json", ".json", "firebase"},
		{"dbt_project.yml", "dbt_project.yml", ".yml", "dbt"},
		{"Game.uproject", "Game.uproject", "", "unreal"},
		{"x.pro", "x.pro", ".pro", "qt"},
		{"prisma/schema.prisma", "schema.prisma", ".prisma", "prisma"},
		{"App.xcodeproj/project.pbxproj", "project.pbxproj", ".pbxproj", "ios"},
		{"App.xcworkspace/contents.xcworkspacedata", "contents.xcworkspacedata", "", "ios"},
		{"Web.csproj", "Web.csproj", ".csproj", "dotnet"},
		{"Assets/x.unity", "x.unity", ".unity", "unity"},
		{"Dockerfile", "Dockerfile", "", "container"},
		{"infra/main.tf", "main.tf", ".tf", "terraform"},
		{".github/workflows/ci.yml", "ci.yml", ".yml", "ci-github"},
		{".gitlab-ci.yml", ".gitlab-ci.yml", ".yml", "ci-gitlab"},
		{"App.deps.json", "App.deps.json", ".json", "dotnet"},
		{"App.runtimeconfig.json", "App.runtimeconfig.json", ".json", "dotnet"},
		{"game_scarlett_master.exe", "game_scarlett_master.exe", ".exe", "xbox-series"},
		{"app.exe", "app.exe", ".exe", "native-binary"},
		{"libfoo.so", "libfoo.so", ".so", "native-binary"},
		{"mod.wasm", "mod.wasm", ".wasm", "native-binary"},
		{"setup.msi", "setup.msi", ".msi", "binary-package"},
		{"pkg.apk", "pkg.apk", ".apk", "binary-package"},
		{"common.rpf", "common.rpf", ".rpf", "game-archive"},
		{"data.pak", "data.pak", ".pak", "game-archive"},
		{"level.umap", "level.umap", ".umap", "game-archive"},
	}
	for _, c := range cases {
		if !seeIDs(c.p, c.base, c.ext)[c.want] {
			t.Errorf("see(%q) did not report platform %q; got %v", c.p, c.want, seeIDs(c.p, c.base, c.ext))
		}
	}
}

func TestMoreIsConfig(t *testing.T) {
	if !isConfig("Dockerfile", "") {
		t.Error("a Dockerfile should be a config file")
	}
	if !isConfig("docker-compose", "") {
		t.Error("a docker-compose file should be a config file")
	}
	if isConfig("main.go", ".go") {
		t.Error("a Go source file is not a config file")
	}
}

func TestMoreHasTagEmpty(t *testing.T) {
	if HasTag(Facts{}, "   ") {
		t.Error("an empty tag must not match")
	}
}

func TestMoreDetectorAddDedup(t *testing.T) {
	d := newDetector()
	d.add("id", "name", "kind", "low", "evidence", "note")
	d.add("id", "name", "kind", "low", "evidence", "note") // duplicate evidence returns early
	if got := d.hits["id"]; len(got.Evidence) != 1 {
		t.Fatalf("duplicate evidence should not be appended: %+v", got.Evidence)
	}
}

func TestMoreCollectorAddBranches(t *testing.T) {
	c := newCollector()
	c.add("id", "name", "eco", "low", "evidence", "note")
	c.add("id", "name", "eco", "low", "evidence", "note") // duplicate evidence returns early
	c.add("id", "name", "eco", "high", "other", "note")   // high confidence, duplicate note returns
	fw := c.hits["id"]
	if fw.Confidence != "high" {
		t.Errorf("confidence = %q, want high", fw.Confidence)
	}
	if len(fw.Evidence) != 2 {
		t.Errorf("evidence = %+v", fw.Evidence)
	}
	if len(fw.Notes) != 1 {
		t.Errorf("notes = %+v", fw.Notes)
	}
}

func TestMoreManifestReasonsLimits(t *testing.T) {
	f := Facts{Manifests: []Manifest{
		{Path: "a", Kind: "x"},
		{Path: "b", Kind: "y"},
		{Path: "c", Kind: "z"},
		{Path: "d", Kind: "w"},
	}}
	if got := manifestReasons(f); len(got) != 3 {
		t.Fatalf("manifestReasons should stop at three, got %+v", got)
	}
}

func TestMoreInferPurposeBranches(t *testing.T) {
	cases := []struct {
		name    string
		facts   Facts
		signals map[string][]string
		want    string
	}{
		{"documentation-only", Facts{Documents: []string{"a.md"}}, nil, "documentation-only"},
		{"monorepo", Facts{Languages: []Count{{Name: "Go", Count: 2}}}, map[string][]string{"monorepo": {"package.json"}}, "monorepo"},
		{"multi-platform", Facts{Platforms: []Platform{{Kind: "web-application"}, {Kind: "game"}}, Languages: []Count{{Name: "Go", Count: 1}}}, nil, "multi-platform"},
		{"single-nonweb", Facts{Platforms: []Platform{{Kind: "game"}}, Languages: []Count{{Name: "Go", Count: 1}}}, nil, "game"},
		{"single-web-no-lib", Facts{Platforms: []Platform{{Kind: "web-application"}}, Languages: []Count{{Name: "Go", Count: 1}}}, nil, "web-application"},
		{"cli-tool", Facts{Languages: []Count{{Name: "Go", Count: 1}}}, map[string][]string{"cli": {"package.json"}}, "cli-tool"},
		{"library", Facts{Languages: []Count{{Name: "Go", Count: 1}}}, map[string][]string{"library": {"package.json"}}, "library"},
		{"library-or-service", Facts{Platforms: []Platform{{Kind: "library-or-service"}}, Languages: []Count{{Name: "Go", Count: 1}}}, nil, "library-or-service"},
		{"infrastructure", Facts{Platforms: []Platform{{Kind: "deployment"}}, Languages: []Count{{Name: "Go", Count: 1}}}, nil, "infrastructure"},
		{"single-web-with-lib", Facts{Platforms: []Platform{{Kind: "web-application"}}, Languages: []Count{{Name: "Go", Count: 1}}}, map[string][]string{"library": {"package.json"}}, "web-application"},
		{"binary-artifact", Facts{Platforms: []Platform{{Kind: "binary-artifact"}}, Languages: []Count{{Name: "C++", Count: 1}}}, nil, "binary-artifact"},
		{"unknown-code", Facts{Languages: []Count{{Name: "Go", Count: 1}}, Manifests: []Manifest{{Path: "a", Kind: "x"}, {Path: "b", Kind: "y"}, {Path: "c", Kind: "z"}, {Path: "d", Kind: "w"}}}, nil, "unknown"},
		{"unknown-empty", Facts{}, nil, "unknown"},
	}
	for _, c := range cases {
		col := newCollector()
		for k, v := range c.signals {
			col.signals[k] = v
		}
		if got := inferPurpose(c.facts, col); got.Kind != c.want {
			t.Errorf("%s: inferPurpose kind = %q, want %q (%+v)", c.name, got.Kind, c.want, got)
		}
	}
}

func TestMoreSeeManifestSignals(t *testing.T) {
	c := newCollector()
	c.seeManifest("npm", "package.json", []byte(`{"bin":{"x":"./x"},"workspaces":["a/*"],"type":"module"}`), nil)
	if len(c.signals["cli"]) == 0 || len(c.signals["monorepo"]) == 0 || len(c.signals["module-type:module"]) == 0 {
		t.Errorf("npm bin/workspaces/type signals missing: %+v", c.signals)
	}
	c.seeManifest("npm", "package.json", []byte(`{"main":"index.js"}`), nil)
	if len(c.signals["library"]) == 0 {
		t.Errorf("npm main should signal a library: %+v", c.signals)
	}
	c.seeManifest("npm", "package.json", []byte("not json"), nil) // unreadable JSON returns early
	c.seeManifest("go.mod", "go.mod", []byte("module example.com/x\n"), nil)
	if len(c.signals["go-module"]) == 0 {
		t.Errorf("go.mod module directive signal missing: %+v", c.signals)
	}
	c.seeManifest("cargo", "Cargo.toml", []byte("[[bin]]\nname = \"x\"\n"), nil)
	if len(c.signals["cli"]) == 0 {
		t.Errorf("cargo [[bin]] should signal a cli: %+v", c.signals)
	}
	c.seeManifest("cargo", "Cargo.toml", []byte("[lib]\nname = \"x\"\n"), nil)
	if len(c.signals["library"]) == 0 {
		t.Errorf("cargo [lib] should signal a library: %+v", c.signals)
	}
	c.seeManifest("csproj", "Web.csproj", []byte("<OutputType>Exe</OutputType>"), nil)
	if len(c.signals["cli"]) == 0 {
		t.Errorf("csproj Exe output should signal a cli: %+v", c.signals)
	}
}

func TestMoreExtractRoutesBranches(t *testing.T) {
	root := t.TempDir()
	// railsRule anchors with "^" (no multiline flag), so the directive must
	// begin the file text.
	write(t, root, "routes.rb", "get \"/home\", to: \"x\"\n")
	write(t, root, "urls.py", "urlpatterns = [\n  path(''),\n]\n")
	write(t, root, "dup.go", "package main\n\nfunc main() {\n\thttp.HandleFunc(\"/dup\", h)\n\thttp.HandleFunc(\"/dup\", h)\n}\n")
	write(t, root, "spring.java", "class C {\n  @GetMapping(\"/api/x\")\n  void x() {}\n}\n")
	write(t, root, "routes.php", "Route::get('/admin', 'A@b');\n")

	// A missing file exercises the readLimited error path.
	routes := extractRoutes(root, []string{"routes.rb", "urls.py", "dup.go", "spring.java", "routes.php", "ghost.go"})
	found := map[string]bool{}
	for _, r := range routes {
		found[r.Framework+"\x00"+r.Method+"\x00"+r.Path] = true
	}
	if !found["rails\x00GET\x00/home"] {
		t.Errorf("rails route missing: %+v", routes)
	}
	if !found["spring\x00GET\x00/api/x"] {
		t.Errorf("spring route missing: %+v", routes)
	}
	if !found["laravel\x00GET\x00/admin"] {
		t.Errorf("laravel route missing: %+v", routes)
	}
	// The duplicate /dup route is recorded once.
	dupCount := 0
	for _, r := range routes {
		if r.Path == "/dup" {
			dupCount++
		}
	}
	if dupCount != 1 {
		t.Errorf("duplicate route should be recorded once, got %d", dupCount)
	}

	// A source file larger than the route byte cap is skipped.
	big := strings.Repeat("app.get('/big', h)\n", (maxRouteBytes/18)+10)
	write(t, root, "big.js", big)
	if got := extractRoutes(root, []string{"big.js"}); len(got) != 0 {
		t.Errorf("oversized source file should be skipped, got %+v", got)
	}
}

func TestMoreWorkspaceGoWorkSingleLineAndMatch(t *testing.T) {
	if got := goWorkUses("use ./solo\nuse ./other\n"); len(got) != 2 || got[0] != "./solo" || got[1] != "./other" {
		t.Errorf("single-line use directives = %v", got)
	}
	if !matchWorkspace("./pkg/a", "pkg/a") {
		t.Error("a ./ stripped pattern should match the same directory")
	}
	if !matchWorkspace("packages/*", "packages/a") {
		t.Error("a glob should match its directory")
	}
	if matchWorkspace("packages/a", "packages/b") {
		t.Error("different directories must not match")
	}
}

func TestMoreWorkspacePatternsPnpmPreamble(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pnpm-workspace.yaml", "# comment\npackages:\n  - 'tools/*'\nservices:\n  - 'ignored'\n")
	got := workspacePatterns(root)
	if len(got) != 1 || got[0] != "tools/*" {
		t.Fatalf("pnpm patterns = %v, want [tools/*]", got)
	}
}

func TestMoreDetectWorkspacesBranches(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"workspaces":["packages/*"]}`)
	write(t, root, "packages/a/package.json", `{"name":"a"}`)
	write(t, root, "packages/a/index.js", "")
	write(t, root, "packages/a/main.go", "package main\n")
	write(t, root, "packages/b/package.json", `{"name":"b"}`)
	// A lockfile manifest is ignored by the workspace resolver.
	write(t, root, "packages/a/go.sum", "example.com/x v1.0.0 h1:abc=\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Workspaces) != 2 {
		t.Fatalf("expected two workspaces, got %+v", f.Workspaces)
	}
	if f.Workspaces[0].Path != "packages/a" || f.Workspaces[1].Path != "packages/b" {
		t.Fatalf("workspaces not sorted by path: %+v", f.Workspaces)
	}
	if len(f.Workspaces[0].Languages) != 2 {
		t.Errorf("packages/a languages = %+v", f.Workspaces[0].Languages)
	}

	// No directory matches the declared glob, so the result is empty.
	nomatch := t.TempDir()
	write(t, nomatch, "package.json", `{"workspaces":["nomatch/*"]}`)
	nf, err := Extract(nomatch, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(nf.Workspaces) != 0 {
		t.Errorf("expected no workspaces, got %+v", nf.Workspaces)
	}
}

func TestMoreExtractLockfilesOnDisk(t *testing.T) {
	root := t.TempDir()
	var sb strings.Builder
	for i := 0; i < maxVersions+5; i++ {
		fmt.Fprintf(&sb, "example.com/mod%d v1.0.0 h1:abc=\n", i)
	}
	write(t, root, "go.sum", sb.String())
	write(t, root, "package-lock.json", `{"packages":{"node_modules/x":{"version":"1.0.0"}}}`)
	write(t, root, "composer.lock", `{"packages":[{"name":"a/b","version":"1.0"}]}`)
	write(t, root, "Gemfile.lock", "GEM\n  specs:\n    rails (7.0.0)\n\nPLATFORMS\n")
	write(t, root, "Pipfile.lock", `{"default":{"flask":{"version":"==2.0"}}}`)
	write(t, root, "pnpm-lock.yaml", "  /left-pad@1.3.0:\n")
	write(t, root, "main.go", "package main\n\nfunc main() {}\n")
	write(t, root, "app.py", "print('hi')\n")
	// An invalid package.json yields an unreadable dependency group with no names.
	write(t, root, "sub/package.json", "not json")

	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Versions) == 0 {
		t.Fatal("expected resolved versions from lockfiles")
	}
	found := false
	for _, l := range f.Limitations {
		if strings.Contains(l, "Resolved versions truncated") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a truncation limitation, got %v", f.Limitations)
	}
	// Languages with equal counts are ordered by name (Go, Node.js, Python).
	if len(f.Languages) != 3 || f.Languages[0].Name != "Go" || f.Languages[1].Name != "Node.js" || f.Languages[2].Name != "Python" {
		t.Errorf("languages not tie-broken by name: %+v", f.Languages)
	}
}

func TestMoreExtractUnreadableFiles(t *testing.T) {
	root := t.TempDir()
	// A lockfile and a manifest larger than the read cap are reported unreadable.
	big := strings.Repeat("x", (1<<20)+16)
	write(t, root, "yarn.lock", big)
	write(t, root, "requirements.txt", big)
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	unreadable := map[string]bool{}
	for _, m := range f.Manifests {
		if strings.Contains(m.Note, "unreadable") {
			unreadable[m.Path] = true
		}
	}
	if !unreadable["yarn.lock"] || !unreadable["requirements.txt"] {
		t.Errorf("expected both files to be reported unreadable: %+v", f.Manifests)
	}
}

func TestMoreReadLimitedBranches(t *testing.T) {
	root := t.TempDir()
	// A file over the read cap is refused.
	big := filepath.Join(root, "big")
	if err := os.WriteFile(big, make([]byte, (1<<20)+8), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLimited(big); err == nil {
		t.Error("an oversized file must be refused")
	}
	// A directory is readable by open but fails on Read.
	dir := filepath.Join(root, "adir")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "child"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLimited(dir); err == nil {
		t.Error("reading a directory must fail")
	}
}

func TestMoreExtractRejectsNonDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(file, Options{}); err == nil {
		t.Fatal("expected an error for a non-directory root")
	}
}

func TestMoreExtractGitFacts(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	write(t, root, "main.go", "package main\n\nfunc main() {}\n")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	run("init")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "Test")
	run("add", "main.go")
	run("commit", "-m", "init")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Git == nil || !f.Git.Available {
		t.Errorf("expected git facts for a repository, got %+v", f.Git)
	}
}
