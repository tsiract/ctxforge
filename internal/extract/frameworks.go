package extract

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Framework is a declared framework, library set or toolchain found in a
// manifest or configuration file. It records intent, not proof of use.
type Framework struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Ecosystem  string   `json:"ecosystem"`
	Confidence string   `json:"confidence"`
	Evidence   []string `json:"evidence"`
	Notes      []string `json:"notes,omitempty"`
}

// Purpose is an inference about what the project is for, with the reasons that
// support it. It is a label for orientation, not a statement of fact.
type Purpose struct {
	Kind        string   `json:"kind"`
	Confidence  string   `json:"confidence"`
	Reasons     []string `json:"reasons"`
	Limitations []string `json:"limitations,omitempty"`
}

var ecosystemByManifest = map[string]string{
	"npm": "node", "requirements": "python", "pyproject": "python", "gemfile": "ruby",
	"composer": "php", "go.mod": "go", "cargo": "rust", "maven": "jvm", "gradle": "jvm",
	"csproj": "dotnet", "swiftpm": "swift", "pubspec": "dart", "tauri": "rust",
}

// frameworkRule matches one declared dependency name inside one ecosystem.
// kind is the project shape the framework implies, so extract can reuse it.
type frameworkRule struct {
	id, name, ecosystem, kind, note string
	names                           []string
}

// frameworkRules is ordered by ecosystem. A rule matches when a declared name
// equals a pattern, ends with "/" plus the pattern, or starts with the pattern
// plus a dot. That covers npm, Go module paths, Composer vendor names and JVM
// group IDs without version parsing.
var frameworkRules = []frameworkRule{
	// Node.js and browser.
	{"react", "React", "node", "web-application", "declared dependency; components and routes not proven", []string{"react"}},
	{"nextjs", "Next.js", "node", "web-application", "declared dependency; rendering mode and routes not proven", []string{"next"}},
	{"vue", "Vue", "node", "web-application", "declared dependency; rendering model not proven", []string{"vue", "@vue/core"}},
	{"nuxt", "Nuxt", "node", "web-application", "declared dependency; rendering mode not proven", []string{"nuxt"}},
	{"svelte", "Svelte", "node", "web-application", "declared dependency; rendering model not proven", []string{"svelte"}},
	{"sveltekit", "SvelteKit", "node", "web-application", "declared dependency; routes and rendering not proven", []string{"@sveltejs/kit"}},
	{"solid", "Solid", "node", "web-application", "declared dependency; rendering model not proven", []string{"solid-js"}},
	{"angular", "Angular", "node", "web-application", "declared dependency; routes and modules not proven", []string{"@angular/core"}},
	{"astro", "Astro", "node", "web-application", "declared dependency; page generation mode not proven", []string{"astro"}},
	{"remix", "Remix", "node", "web-application", "declared dependency; routes and loaders not proven", []string{"@remix-run/react", "@remix-run/node"}},
	{"qwik", "Qwik", "node", "web-application", "declared dependency; rendering model not proven", []string{"@builder.io/qwik"}},
	{"lit", "Lit", "node", "web-application", "declared dependency; component set not proven", []string{"lit"}},
	{"ember", "Ember", "node", "web-application", "declared dependency; routes not proven", []string{"ember-source"}},
	{"preact", "Preact", "node", "web-application", "declared dependency; rendering model not proven", []string{"preact"}},
	{"react-native", "React Native", "node", "mobile-app", "declared dependency; native build not proven", []string{"react-native"}},
	{"expo", "Expo", "node", "mobile-app", "declared dependency; build and store state not proven", []string{"expo"}},
	{"electron", "Electron", "node", "desktop-app", "declared dependency; targets not proven", []string{"electron"}},
	{"tauri", "Tauri", "node", "desktop-app", "declared dependency; targets not proven", []string{"@tauri-apps/api", "@tauri-apps/cli"}},
	{"capacitor", "Capacitor", "node", "mobile-app", "declared dependency; native projects not proven", []string{"@capacitor/core"}},
	{"ionic", "Ionic", "node", "mobile-app", "declared dependency; platform targets not proven", []string{"@ionic/core", "@ionic/react"}},
	{"express", "Express", "node", "web-application", "declared dependency; routes not proven", []string{"express"}},
	{"fastify", "Fastify", "node", "web-application", "declared dependency; routes not proven", []string{"fastify"}},
	{"koa", "Koa", "node", "web-application", "declared dependency; routes not proven", []string{"koa"}},
	{"hono", "Hono", "node", "web-application", "declared dependency; routes not proven", []string{"hono"}},
	{"nestjs", "NestJS", "node", "web-application", "declared dependency; modules and routes not proven", []string{"@nestjs/core"}},
	{"restify", "Restify", "node", "web-application", "declared dependency; routes not proven", []string{"restify"}},
	{"apollo", "Apollo Server", "node", "web-application", "declared dependency; schema not read", []string{"apollo-server", "@apollo/server"}},
	{"trpc", "tRPC", "node", "library-or-service", "declared dependency; procedures not proven", []string{"@trpc/server"}},
	{"prisma", "Prisma", "node", "library-or-service", "declared dependency; schema and database state not proven", []string{"prisma", "@prisma/client"}},
	{"drizzle", "Drizzle ORM", "node", "library-or-service", "declared dependency; schema not proven", []string{"drizzle-orm"}},
	{"typeorm", "TypeORM", "node", "library-or-service", "declared dependency; entities not proven", []string{"typeorm"}},
	{"sequelize", "Sequelize", "node", "library-or-service", "declared dependency; models not proven", []string{"sequelize"}},
	{"mongoose", "Mongoose", "node", "library-or-service", "declared dependency; models not proven", []string{"mongoose"}},
	{"aws-lambda", "AWS Lambda", "node", "library-or-service", "declared dependency; deployed function not proven", []string{"aws-sdk", "@aws-sdk/client-lambda"}},
	{"aws-cdk", "AWS CDK", "node", "deployment", "declared dependency; deployed stack not proven", []string{"aws-cdk-lib", "@aws-cdk/core"}},
	{"serverless-framework", "Serverless Framework", "node", "deployment", "declared dependency; deployment state not proven", []string{"serverless"}},
	{"sst", "SST", "node", "deployment", "declared dependency; deployment state not proven", []string{"sst"}},
	{"wrangler", "Cloudflare Workers", "node", "deployment", "declared dependency; deployed worker not proven", []string{"wrangler"}},
	{"vercel", "Vercel", "node", "deployment", "declared tooling; deployment state not proven", []string{"vercel"}},
	{"jest", "Jest", "node", "tests", "declared tooling; test coverage not proven", []string{"jest"}},
	{"vitest", "Vitest", "node", "tests", "declared tooling; test coverage not proven", []string{"vitest"}},
	{"mocha", "Mocha", "node", "tests", "declared tooling; test coverage not proven", []string{"mocha"}},
	{"playwright", "Playwright", "node", "tests", "declared tooling; test coverage not proven", []string{"@playwright/test", "playwright"}},
	{"cypress", "Cypress", "node", "tests", "declared tooling; test coverage not proven", []string{"cypress"}},
	{"openai-sdk", "OpenAI API client", "node", "library-or-service", "declared dependency; prompts and models not proven", []string{"openai"}},
	{"langchain", "LangChain", "node", "library-or-service", "declared dependency; chains not proven", []string{"langchain", "@langchain/core"}},

	// Python.
	{"django", "Django", "python", "web-application", "declared dependency; apps and routes not proven", []string{"django"}},
	{"flask", "Flask", "python", "web-application", "declared dependency; blueprints not proven", []string{"flask"}},
	{"fastapi", "FastAPI", "python", "web-application", "declared dependency; routes not proven", []string{"fastapi"}},
	{"starlette", "Starlette", "python", "web-application", "declared dependency; routes not proven", []string{"starlette"}},
	{"tornado", "Tornado", "python", "web-application", "declared dependency; handlers not proven", []string{"tornado"}},
	{"pyramid", "Pyramid", "python", "web-application", "declared dependency; routes not proven", []string{"pyramid"}},
	{"celery", "Celery", "python", "library-or-service", "declared dependency; tasks not proven", []string{"celery"}},
	{"sqlalchemy", "SQLAlchemy", "python", "library-or-service", "declared dependency; models not proven", []string{"sqlalchemy"}},
	{"pydantic", "Pydantic", "python", "library-or-service", "declared dependency; contracts not proven", []string{"pydantic"}},
	{"pytest", "pytest", "python", "tests", "declared tooling; test coverage not proven", []string{"pytest"}},
	{"scrapy", "Scrapy", "python", "library-or-service", "declared dependency; spiders not proven", []string{"scrapy"}},
	{"airflow", "Airflow", "python", "deployment", "declared dependency; pipelines not proven", []string{"apache-airflow"}},
	{"pyspark", "PySpark", "python", "library-or-service", "declared dependency; jobs not proven", []string{"pyspark"}},
	{"torch", "PyTorch", "python", "library-or-service", "declared dependency; models not read", []string{"torch", "pytorch"}},
	{"tensorflow", "TensorFlow", "python", "library-or-service", "declared dependency; models not read", []string{"tensorflow"}},

	// Ruby.
	{"rails", "Ruby on Rails", "ruby", "web-application", "declared dependency; routes and models not proven", []string{"rails"}},
	{"sinatra", "Sinatra", "ruby", "web-application", "declared dependency; routes not proven", []string{"sinatra"}},
	{"rspec", "RSpec", "ruby", "tests", "declared tooling; test coverage not proven", []string{"rspec"}},
	{"sidekiq", "Sidekiq", "ruby", "library-or-service", "declared dependency; jobs not proven", []string{"sidekiq"}},

	// PHP.
	{"laravel", "Laravel", "php", "web-application", "declared dependency; routes and models not proven", []string{"laravel/framework", "laravel/lumen-framework"}},
	{"symfony", "Symfony", "php", "web-application", "declared dependency; bundles not proven", []string{"symfony/framework-bundle"}},
	{"slim", "Slim", "php", "web-application", "declared dependency; routes not proven", []string{"slim/slim"}},
	{"phpunit", "PHPUnit", "php", "tests", "declared tooling; test coverage not proven", []string{"phpunit/phpunit"}},
	{"doctrine", "Doctrine", "php", "library-or-service", "declared dependency; entities not proven", []string{"doctrine/orm"}},
	{"livewire", "Livewire", "php", "web-application", "declared dependency; components not proven", []string{"livewire/livewire"}},

	// Go.
	{"gin", "Gin", "go", "web-application", "declared module; routes not proven", []string{"github.com/gin-gonic/gin"}},
	{"echo", "Echo", "go", "web-application", "declared module; routes not proven", []string{"github.com/labstack/echo", "github.com/labstack/echo/v4"}},
	{"fiber", "Fiber", "go", "web-application", "declared module; routes not proven", []string{"github.com/gofiber/fiber", "github.com/gofiber/fiber/v2"}},
	{"chi", "Chi", "go", "web-application", "declared module; routes not proven", []string{"github.com/go-chi/chi", "github.com/go-chi/chi/v5"}},
	{"gorilla-mux", "Gorilla Mux", "go", "web-application", "declared module; routes not proven", []string{"github.com/gorilla/mux"}},
	{"grpc", "gRPC", "go", "library-or-service", "declared module; services not proven", []string{"google.golang.org/grpc"}},
	{"gorm", "GORM", "go", "library-or-service", "declared module; models not proven", []string{"gorm.io/gorm"}},
	{"cobra", "Cobra", "go", "cli-tool", "declared module; commands not proven", []string{"github.com/spf13/cobra"}},
	{"bubbletea", "Bubble Tea", "go", "cli-tool", "declared module; screens not proven", []string{"github.com/charmbracelet/bubbletea"}},
	{"aws-sdk-go", "AWS SDK for Go", "go", "library-or-service", "declared module; services used not proven", []string{"github.com/aws/aws-sdk-go", "github.com/aws/aws-sdk-go-v2"}},
	{"testify", "Testify", "go", "tests", "declared module; test coverage not proven", []string{"github.com/stretchr/testify"}},

	// Rust.
	{"actix", "Actix Web", "rust", "web-application", "declared dependency; routes not proven", []string{"actix-web"}},
	{"axum", "Axum", "rust", "web-application", "declared dependency; routes not proven", []string{"axum"}},
	{"rocket", "Rocket", "rust", "web-application", "declared dependency; routes not proven", []string{"rocket"}},
	{"warp", "Warp", "rust", "web-application", "declared dependency; filters not proven", []string{"warp"}},
	{"bevy", "Bevy", "rust", "game", "declared dependency; scenes not proven", []string{"bevy"}},
	{"tokio", "Tokio", "rust", "library-or-service", "declared dependency; runtime use not proven", []string{"tokio"}},
	{"diesel", "Diesel", "rust", "library-or-service", "declared dependency; schema not proven", []string{"diesel"}},
	{"serde", "Serde", "rust", "library-or-service", "declared dependency; formats not proven", []string{"serde"}},

	// JVM.
	{"spring-boot", "Spring Boot", "jvm", "web-application", "declared dependency; components and routes not proven", []string{"spring-boot-starter", "org.springframework.boot"}},
	{"quarkus", "Quarkus", "jvm", "web-application", "declared dependency; extensions not proven", []string{"quarkus"}},
	{"micronaut", "Micronaut", "jvm", "web-application", "declared dependency; routes not proven", []string{"micronaut"}},
	{"ktor", "Ktor", "jvm", "web-application", "declared dependency; routes not proven", []string{"ktor"}},
	{"android", "Android SDK", "jvm", "mobile-app", "declared dependency; screens not proven", []string{"androidx", "com.android"}},
	{"junit", "JUnit", "jvm", "tests", "declared dependency; test coverage not proven", []string{"junit"}},

	// .NET.
	{"aspnet", "ASP.NET Core", "dotnet", "web-application", "declared framework; routes not proven", []string{"Microsoft.AspNetCore.App"}},
	{"wpf", "WPF", "dotnet", "desktop-app", "declared framework; windows not proven", []string{"Microsoft.WindowsDesktop.App.WPF"}},
	{"winforms", "Windows Forms", "dotnet", "desktop-app", "declared framework; forms not proven", []string{"Microsoft.WindowsDesktop.App.WindowsForms"}},
	{"maui", ".NET MAUI", "dotnet", "mobile-app", "declared framework; targets not proven", []string{"Microsoft.Maui"}},
	{"efcore", "Entity Framework Core", "dotnet", "library-or-service", "declared package; models not proven", []string{"Microsoft.EntityFrameworkCore"}},

	// Dart and Swift.
	{"flutter", "Flutter", "dart", "mobile-app", "declared dependency; targets not proven", []string{"flutter"}},
	{"vapor", "Vapor", "swift", "web-application", "declared package; routes not proven", []string{"vapor"}},
}

func matchesDeclared(names []string, patterns []string) (string, bool) {
	for _, n := range names {
		lower := strings.ToLower(n)
		for _, p := range patterns {
			p = strings.ToLower(p)
			if lower == p || strings.HasSuffix(lower, "/"+p) || strings.HasPrefix(lower, p+".") {
				return n, true
			}
		}
	}
	return "", false
}

// collector accumulates declared frameworks and package signals.
type collector struct {
	hits    map[string]*Framework
	signals map[string][]string
}

func newCollector() *collector {
	return &collector{hits: map[string]*Framework{}, signals: map[string][]string{}}
}

func (c *collector) add(id, name, ecosystem, confidence, evidence, note string) {
	fw, ok := c.hits[id]
	if !ok {
		fw = &Framework{ID: id, Name: name, Ecosystem: ecosystem, Confidence: confidence, Evidence: []string{}, Notes: []string{}}
		c.hits[id] = fw
	}
	for _, e := range fw.Evidence {
		if e == evidence {
			return
		}
	}
	if len(fw.Evidence) < 4 {
		fw.Evidence = append(fw.Evidence, evidence)
	}
	if confidence == "high" {
		fw.Confidence = "high"
	}
	for _, n := range fw.Notes {
		if n == note {
			return
		}
	}
	if note != "" {
		fw.Notes = append(fw.Notes, note)
	}
}

func (c *collector) signal(name, evidence string) {
	if len(c.signals[name]) < 3 {
		c.signals[name] = append(c.signals[name], evidence)
	}
}

func (c *collector) list() []Framework {
	out := make([]Framework, 0, len(c.hits))
	for _, fw := range c.hits {
		out = append(out, *fw)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Ecosystem != out[j].Ecosystem {
			return out[i].Ecosystem < out[j].Ecosystem
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// seeManifest matches declared names of one manifest against the rule table and
// records package-level signals that decide purpose, such as a bin entry.
func (c *collector) seeManifest(kind, path string, data []byte, deps []Dep) {
	eco := ecosystemByManifest[kind]
	names := []string{}
	for _, d := range deps {
		names = append(names, d.Names...)
	}
	for _, rule := range frameworkRules {
		if rule.ecosystem != eco {
			continue
		}
		if declared, ok := matchesDeclared(names, rule.names); ok {
			c.add(rule.id, rule.name, rule.ecosystem, "medium", path, rule.note+"; declared as "+declared)
		}
	}
	switch kind {
	case "npm":
		var m struct {
			Bin        json.RawMessage `json:"bin"`
			Main       string          `json:"main"`
			Module     string          `json:"module"`
			Exports    json.RawMessage `json:"exports"`
			Workspaces json.RawMessage `json:"workspaces"`
			Private    bool            `json:"private"`
			Type       string          `json:"type"`
		}
		if json.Unmarshal(data, &m) != nil {
			return
		}
		if len(m.Bin) > 0 {
			c.signal("cli", path)
			c.add("node-cli", "Node.js command-line tool", "node", "high", path, "bin entry declared; commands not read")
		}
		if len(m.Workspaces) > 0 {
			c.signal("monorepo", path)
		}
		if len(m.Exports) > 0 || m.Main != "" || m.Module != "" {
			if len(m.Bin) == 0 {
				c.signal("library", path)
			}
		}
		if m.Type != "" {
			c.signal("module-type:"+m.Type, path)
		}
	case "go.mod":
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "module ") {
				c.signal("go-module", path)
			}
		}
	case "cargo":
		text := string(data)
		if strings.Contains(text, "[[bin]]") {
			c.signal("cli", path)
		}
		if strings.Contains(text, "[lib]") && !strings.Contains(text, "[[bin]]") {
			c.signal("library", path)
		}
	case "csproj":
		text := string(data)
		if strings.Contains(text, "<OutputType>Exe</OutputType>") || strings.Contains(text, "<OutputType>WinExe</OutputType>") {
			c.signal("cli", path)
		}
	}
}

// inferPurpose turns observed markers and package signals into one orientation
// label with reasons. The label is an inference; the reasons are evidence.
func inferPurpose(f Facts, c *collector) Purpose {
	kinds := map[string]bool{}
	high := map[string]bool{}
	for _, p := range f.Platforms {
		kinds[p.Kind] = true
		if p.Confidence == "high" {
			high[p.Kind] = true
		}
	}
	codeFiles := 0
	for _, l := range f.Languages {
		switch l.Name {
		case "Shell", "PowerShell", "SQL":
			continue
		}
		codeFiles += l.Count
	}
	first := func(name string) string {
		if v := c.signals[name]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	code := func() string { return fmt.Sprintf("%d source files by extension", codeFiles) }

	if codeFiles == 0 && len(f.Documents) > 0 {
		return Purpose{
			Kind: "documentation-only", Confidence: "medium",
			Reasons:     []string{"no programming language files were found", fmt.Sprintf("%d documents found", len(f.Documents))},
			Limitations: []string{"Documents can describe a system that lives in another repository; confirm with the owner."},
		}
	}
	if name := first("monorepo"); name != "" {
		return Purpose{
			Kind: "monorepo", Confidence: "high",
			Reasons:     []string{"workspace declaration in " + name, code()},
			Limitations: []string{"One workspace declaration does not prove every unit is deployable or independent."},
		}
	}

	shapes := []string{}
	for _, kind := range []string{"web-application", "mobile-app", "desktop-app", "game", "system"} {
		if kinds[kind] {
			shapes = append(shapes, kind)
		}
	}
	cliEvidence := first("cli")
	libraryEvidence := first("library")

	switch {
	case len(shapes) > 1:
		return Purpose{
			Kind: "multi-platform", Confidence: confidenceOf(shapes, high),
			Reasons:     []string{"platform kinds found: " + strings.Join(shapes, ", "), code()},
			Limitations: []string{"One project can contain several products; split the rebuild per deployable unit."},
		}
	case len(shapes) == 1 && cliEvidence == "" && (shapes[0] != "web-application" || libraryEvidence == ""):
		return Purpose{
			Kind: shapes[0], Confidence: confidenceOf(shapes, high),
			Reasons: []string{"platform kind " + shapes[0] + " reported by extract", code()},
		}
	case cliEvidence != "" && len(shapes) == 0:
		return Purpose{
			Kind: "cli-tool", Confidence: "high",
			Reasons:     []string{"executable entry declared in " + cliEvidence, code()},
			Limitations: []string{"Commands, flags and exit codes are not read; use the root flags and the help text."},
		}
	case libraryEvidence != "" && len(shapes) == 0:
		return Purpose{
			Kind: "library", Confidence: "medium",
			Reasons: []string{"package entry point declared in " + libraryEvidence, "no application shape was detected", code()},
		}
	case kinds["library-or-service"] && codeFiles > 0:
		return Purpose{
			Kind: "library-or-service", Confidence: "medium",
			Reasons:     append([]string{"a library or service marker was found; no user-facing application shape was detected", code()}, manifestReasons(f)...),
			Limitations: []string{"A manifest alone does not show whether this is a library, a service or a command-line tool."},
		}
	case kinds["deployment"]:
		return Purpose{
			Kind: "infrastructure", Confidence: "medium",
			Reasons:     []string{"deployment or infrastructure markers found", code()},
			Limitations: []string{"Deployed state and environment values are not observed."},
		}
	case len(shapes) == 1:
		return Purpose{
			Kind: shapes[0], Confidence: confidenceOf(shapes, high),
			Reasons: []string{"platform kind " + shapes[0] + " reported by extract", code()},
		}
	case kinds["binary-artifact"]:
		return Purpose{
			Kind: "binary-artifact", Confidence: "medium",
			Reasons:     []string{"only compiled or packaged artifacts were found; no source is present", code()},
			Limitations: []string{"A rebuild must come from disassembly, metadata and runtime observation; the artifact may target another platform and the original source is unavailable."},
		}
	case codeFiles > 0:
		return Purpose{
			Kind: "unknown", Confidence: "low",
			Reasons:     append([]string{"code found without a recognised application shape", code()}, manifestReasons(f)...),
			Limitations: []string{"Purpose is still unknown; ask the owner or read the entry points before you write specifications."},
		}
	}
	return Purpose{Kind: "unknown", Confidence: "low", Reasons: []string{"no code, manifest or document evidence"}}
}

func manifestReasons(f Facts) []string {
	out := []string{}
	for _, m := range f.Manifests {
		out = append(out, "manifest "+m.Path+" ("+m.Kind+")")
		if len(out) == 3 {
			break
		}
	}
	return out
}

func confidenceOf(shapes []string, high map[string]bool) string {
	for _, s := range shapes {
		if high[s] {
			return "high"
		}
	}
	return "medium"
}
