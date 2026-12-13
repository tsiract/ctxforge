package extract

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func platformIDs(f Facts) map[string]Platform {
	m := map[string]Platform{}
	for _, p := range f.Platforms {
		m[p.ID] = p
	}
	return m
}

func TestExtractNodeAndServerless(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"dependencies":{"react":"18","@aws-sdk/client-lambda":"3"},"devDependencies":{"vite":"5","aws-cdk-lib":"2"},"scripts":{"build":"vite build"}}`)
	write(t, root, "src/App.tsx", "export default null\n")
	write(t, root, "serverless.yml", "service: api\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"javascript-package", "react", "front-end", "aws-lambda", "aws-cdk", "serverless"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if !HasTag(f, "node") {
		t.Errorf("expected node language tag from package.json")
	}
	if ids["react"].Kind != "web-application" {
		t.Errorf("unexpected react kind %q", ids["react"].Kind)
	}
}

func TestExtractMobileJavaScriptAndBun(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"dependencies":{"react-native":"0.74","express":"4"}}`)
	write(t, root, "bun.lockb", "")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"react-native", "nodejs-backend", "bun-project"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if _, ok := ids["front-end"]; ok {
		t.Errorf("a native app is not a browser front end")
	}
	if ids["nodejs-backend"].Kind != "web-application" {
		t.Errorf("unexpected backend kind %q", ids["nodejs-backend"].Kind)
	}
}

func TestExtractVueSvelteAndExternalTools(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"devDependencies":{"vue":"3","svelte":"4"}}`)
	write(t, root, "src/Card.vue", "<template></template>\n")
	write(t, root, "src/Panel.svelte", "<div></div>\n")
	write(t, root, "design/home.fig", "binary")
	write(t, root, "docs/confluence.yml", "space: ENG\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"vue", "svelte", "front-end"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if len(f.ExternalTools) != 2 {
		t.Errorf("expected two external tool files, got %v", f.ExternalTools)
	}
	found := false
	for _, topic := range f.Topics {
		if topic.Topic == "design-and-product-sources" && topic.Hits > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a design-and-product-sources topic")
	}
	if !HasTag(f, "Vue") || !HasTag(f, "Svelte") {
		t.Errorf("expected Vue and Svelte language tags")
	}
}

func frameworkIDs(f Facts) map[string]Framework {
	m := map[string]Framework{}
	for _, fw := range f.Frameworks {
		m[fw.ID] = fw
	}
	return m
}

func TestExtractDjangoPurposeAndFrameworks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "manage.py", "#!/usr/bin/env python\n")
	write(t, root, "requirements.txt", "Django==5.0\ncelery==5.3\npytest==8.0\n")
	write(t, root, "app/views.py", "from django.http import HttpResponse\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	fws := frameworkIDs(f)
	for _, id := range []string{"django", "celery", "pytest"} {
		if _, ok := fws[id]; !ok {
			t.Errorf("missing framework %s; got %v", id, fws)
		}
	}
	if fws["django"].Ecosystem != "python" {
		t.Errorf("unexpected ecosystem %q", fws["django"].Ecosystem)
	}
	if f.Purpose.Kind != "web-application" {
		t.Errorf("expected a web-application purpose, got %+v", f.Purpose)
	}
	if f.Purpose.Confidence != "high" {
		t.Errorf("expected high confidence from manage.py, got %+v", f.Purpose)
	}
	if len(f.Purpose.Reasons) == 0 {
		t.Error("purpose needs at least one reason")
	}
}

func TestExtractPurposeCliAndMonorepo(t *testing.T) {
	cliRoot := t.TempDir()
	write(t, cliRoot, "package.json", `{"bin":{"demo":"./cli.js"},"dependencies":{"commander":"12"}}`)
	write(t, cliRoot, "cli.js", "#!/usr/bin/env node\n")
	cliFacts, err := Extract(cliRoot, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if cliFacts.Purpose.Kind != "cli-tool" {
		t.Errorf("expected cli-tool purpose, got %+v", cliFacts.Purpose)
	}

	monoRoot := t.TempDir()
	write(t, monoRoot, "package.json", `{"workspaces":["apps/*"],"private":true}`)
	write(t, monoRoot, "apps/web/package.json", `{"dependencies":{"react":"18"}}`)
	monoFacts, err := Extract(monoRoot, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if monoFacts.Purpose.Kind != "monorepo" {
		t.Errorf("expected monorepo purpose, got %+v", monoFacts.Purpose)
	}
}

func TestExtractPurposeUsesLanguageCounts(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/x\n\ngo 1.23\n")
	write(t, root, "main.go", "package main\n\nfunc main() {}\n")
	write(t, root, "README.md", "# X\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Purpose.Kind == "documentation-only" {
		fatalf(t, "a repository with source code is not documentation-only: %+v", f.Purpose)
	}
	if f.Purpose.Kind != "library-or-service" {
		t.Errorf("expected library-or-service, got %+v", f.Purpose)
	}
}

func fatalf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Fatalf(format, args...)
}

func TestExtractPyprojectAndDotnetFrameworks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pyproject.toml", "[project]\nname = \"api\"\ndependencies = [\n  \"FastAPI>=0.110\",\n  \"uvicorn\",\n]\n")
	write(t, root, "Web/Web.csproj", `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net8.0</TargetFramework></PropertyGroup><ItemGroup><PackageReference Include="Microsoft.EntityFrameworkCore" Version="8.0.0" /></ItemGroup></Project>`)
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	fws := frameworkIDs(f)
	for _, id := range []string{"fastapi", "efcore"} {
		if _, ok := fws[id]; !ok {
			t.Errorf("missing framework %s; got %v", id, fws)
		}
	}
	if f.Purpose.Kind != "web-application" {
		t.Errorf("unexpected purpose %+v", f.Purpose)
	}
}

func TestExtractLaravel(t *testing.T) {
	root := t.TempDir()
	write(t, root, "artisan", "#!/usr/bin/env php\n")
	write(t, root, "composer.json", `{"require":{"php":"^8.2","laravel/framework":"^10.0"},"scripts":{"test":"phpunit"}}`)
	write(t, root, "app/Models/User.php", "<?php\n")
	write(t, root, "routes/web.php", "<?php\n")
	write(t, root, "README.md", "# App\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"laravel", "php-composer", "container"} {
		if id == "container" {
			continue
		}
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if ids["laravel"].Kind != "web-application" {
		t.Errorf("unexpected kind %q", ids["laravel"].Kind)
	}
	if len(f.Dependencies) == 0 || f.Dependencies[0].Group != "require" {
		t.Errorf("expected composer require groups, got %v", f.Dependencies)
	}
	if !HasTag(f, "PHP") {
		t.Errorf("expected PHP language tag")
	}
	if HasTag(f, "Swift") {
		t.Errorf("did not expect Swift tag")
	}
}

func TestExtractIOSAndTauriAndDocker(t *testing.T) {
	root := t.TempDir()
	write(t, root, "App.xcodeproj/project.pbxproj", "// Xcode\n")
	write(t, root, "App/Info.plist", "<plist/>\n")
	write(t, root, "src-tauri/tauri.conf.json", `{"build":{},"tauri":{"windows":["main"]}}`)
	write(t, root, "docker-compose.yml", "services: {}\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"ios", "tauri", "container", "apple-bundle"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if !HasTag(f, "desktop-app") || !HasTag(f, "mobile-app") {
		t.Errorf("expected mobile and desktop tags")
	}
}

func TestExtractGameAndTruncation(t *testing.T) {
	root := t.TempDir()
	write(t, root, "project.godot", "config_version=5\n")
	write(t, root, "scenes/main.tscn", "\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := platformIDs(f)["godot"]; !ok {
		t.Errorf("expected godot platform, got %v", f.Platforms)
	}
	small, err := Extract(root, Options{MaxFiles: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !small.Totals.Truncated || small.Totals.Files != 1 {
		t.Errorf("expected truncation at one file, got %+v", small.Totals)
	}
}

func TestExtractRejectsMissingRoot(t *testing.T) {
	if _, err := Extract(filepath.Join(t.TempDir(), "absent"), Options{}); err == nil {
		t.Fatal("expected error for absent root")
	}
}

func TestExtractBinariesOnlyRoutesToBinaryArtifact(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app.exe", "MZ")
	write(t, root, "libcore.so", "\x7fELF")
	write(t, root, "data.pak", "PAK")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	for _, id := range []string{"native-binary", "game-archive"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing platform %s; got %v", id, ids)
		}
	}
	if f.Purpose.Kind != "binary-artifact" {
		t.Errorf("expected a binary-artifact purpose, got %+v", f.Purpose)
	}
}

func TestExtractXboxSeriesGameBuild(t *testing.T) {
	root := t.TempDir()
	write(t, root, "game_scarlett_master.exe", "MZ")
	write(t, root, "common.rpf", "RPF")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ids := platformIDs(f)
	if _, ok := ids["xbox-series"]; !ok {
		t.Errorf("missing xbox-series platform; got %v", ids)
	}
	if ids["xbox-series"].Kind != "game" {
		t.Errorf("unexpected kind %q", ids["xbox-series"].Kind)
	}
	if f.Purpose.Kind != "game" {
		t.Errorf("expected a game purpose, got %+v", f.Purpose)
	}
}

func TestExtractManagedRuntimeDescriptor(t *testing.T) {
	root := t.TempDir()
	write(t, root, "App/App.deps.json", "{}\n")
	write(t, root, "App/App.runtimeconfig.json", "{}\n")
	f, err := Extract(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := platformIDs(f)["dotnet"]; !ok {
		t.Errorf("expected a dotnet platform; got %v", f.Platforms)
	}
}
