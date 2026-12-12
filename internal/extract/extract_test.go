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
