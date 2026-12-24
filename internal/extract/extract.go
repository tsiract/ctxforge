// Package extract collects language-neutral facts about a project from file
// names, small text files, dependency manifests and a bounded set of source
// files read for endpoint and schema patterns. It does not compile or execute
// code, so the same procedure applies to any language or platform.
package extract

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tsiract/ctxforge/internal/githistory"
	"github.com/tsiract/ctxforge/internal/repository"
)

// Facts is a deterministic, evidence-labelled summary. Every item names the file
// it came from so an agent can cite it. Values are observations, not proof.
type Facts struct {
	SchemaVersion  int                 `json:"schema_version"`
	Classification string              `json:"classification"`
	Root           string              `json:"root"`
	Limitations    []string            `json:"limitations"`
	Platforms      []Platform          `json:"platforms"`
	Languages      []Count             `json:"languages"`
	Manifests      []Manifest          `json:"manifests"`
	Dependencies   []Dep               `json:"dependencies"`
	Frameworks     []Framework         `json:"frameworks"`
	Purpose        Purpose             `json:"purpose"`
	Versions       []Version           `json:"versions"`
	Workspaces     []Workspace         `json:"workspaces"`
	Routes         []Route             `json:"routes"`
	Tables         []Table             `json:"tables"`
	Git            *githistory.History `json:"git,omitempty"`
	Topics         []Topic             `json:"topics"`
	Documents      []string            `json:"documents"`
	ConfigFiles    []string            `json:"config_files"`
	ExternalTools  []string            `json:"external_tools_evidence"`
	Totals         Totals              `json:"totals"`
}

// Platform is one detected application or system kind, with the files that prove it.
type Platform struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Confidence string   `json:"confidence"`
	Evidence   []string `json:"evidence"`
	Notes      []string `json:"notes,omitempty"`
}

// Count is a labelled number; for languages it is files per language.
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Manifest records a recognised dependency or build manifest.
type Manifest struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Parsed bool   `json:"parsed"`
	Note   string `json:"note,omitempty"`
}

// Dep is one dependency group found in a manifest.
type Dep struct {
	Manifest string   `json:"manifest"`
	Group    string   `json:"group"`
	Names    []string `json:"names"`
	Note     string   `json:"note,omitempty"`
}

// Topic is a capability signal: file names that suggest where to look next.
type Topic struct {
	Topic string   `json:"topic"`
	Hits  int      `json:"hits"`
	Files []string `json:"files"`
}

// Totals counts scanned entries.
type Totals struct {
	Files     int   `json:"files"`
	Bytes     int64 `json:"bytes"`
	Truncated bool  `json:"truncated"`
}

const (
	maxTopicFiles = 25
	maxRead       = 1 << 20
)

// Options bounds the scan so a large repository stays cheap.
type Options struct {
	MaxFiles int
}

// Extract walks root without executing anything and returns observed facts.
func Extract(root string, opts Options) (Facts, error) {
	info, err := os.Stat(root)
	if err != nil {
		return Facts{}, fmt.Errorf("inspect root: %w", err)
	}
	if !info.IsDir() {
		return Facts{}, fmt.Errorf("root is not a directory")
	}
	inv, err := repository.Scan(root)
	if err != nil {
		return Facts{}, err
	}
	f := Facts{
		SchemaVersion:  1,
		Classification: "observed",
		Root:           root,
		Platforms:      []Platform{},
		Languages:      []Count{},
		Manifests:      []Manifest{},
		Dependencies:   []Dep{},
		Frameworks:     []Framework{},
		Purpose:        Purpose{Kind: "unknown", Confidence: "low", Reasons: []string{}},
		Versions:       []Version{},
		Workspaces:     []Workspace{},
		Routes:         []Route{},
		Tables:         []Table{},
		Topics:         []Topic{},
		Documents:      []string{},
		ConfigFiles:    []string{},
		ExternalTools:  []string{},
		Limitations: []string{
			"File names, extension labels and manifest text; source is not compiled or executed and is read only for declared endpoint and schema patterns.",
			"Routes are read by common framework patterns from a bounded set of source files; they are text evidence and do not prove the route is mounted, reachable or still used.",
			"Tables are read by common DDL, migration and ORM patterns from a bounded set of source files. Raw SQL DDL and Prisma models also yield the declared columns, types, keys and constraints read from the statement text; every other ORM pattern records the name only. None of it proves a table exists in a running database, or that the declared schema matches one.",
			"Platform detection means evidence was found; it does not prove the product runs, is current or is complete.",
			"Dependency groups are top-level keys of the named manifest; lockfiles and transitive resolution are not inspected.",
			"Resolved versions come from lockfiles and pinned requirements only. They record what those files state, not what is installed, and the dependency graph and hashes are not resolved.",
			"Workspaces come from declared globs (npm, pnpm, go.work) resolved against scanned manifests; a unit without a recognised manifest is not listed.",
			"External tool evidence (design, tracker, wiki) is a reference file or a declared dependency. Its content is not read and is a documented claim, not observed behavior.",
			"Compiled and packaged artifacts (executables, libraries, installers, game archives) are recorded by file name only; their bytes are not read, so an artifact is a routing hint for disassembly or extraction, not observed behavior.",
			"Git facts (file creation and last change) are read from the local repository with go-git only; no remote is fetched and renames are attributed to the current path.",
			"Skipped directories: .git, node_modules, vendor, Pods, build, dist, .build, target, .gradle, .next, .nuxt, .venv, venv, __pycache__, DerivedData and root .ai-context.",
		},
	}
	paths := make([]string, 0, len(inv.Files))
	for _, entry := range inv.Files {
		if entry.Kind == "file" {
			paths = append(paths, entry.Path)
		}
	}
	if opts.MaxFiles > 0 && len(paths) > opts.MaxFiles {
		paths = paths[:opts.MaxFiles]
		f.Totals.Truncated = true
		f.Limitations = append(f.Limitations, fmt.Sprintf("Scan truncated at %d files; results are partial.", opts.MaxFiles))
	}
	f.Totals.Files = len(paths)

	langs := map[string]int{}
	det := newDetector()
	deps := newCollector()
	for _, p := range paths {
		base := path.Base(p)
		ext := strings.ToLower(path.Ext(p))
		if name := languageName(ext); name != "" {
			langs[name]++
		}
		det.see(p, base, ext)
		if isDocument(base, ext) {
			f.Documents = append(f.Documents, p)
		} else if isConfig(base, ext) {
			f.ConfigFiles = append(f.ConfigFiles, p)
		}
		if isExternalTool(base, ext) {
			f.ExternalTools = append(f.ExternalTools, p)
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			f.Totals.Bytes += info.Size()
		}
		if lk := lockfileKind(base); lk != "" {
			data, err := readLimited(filepath.Join(root, filepath.FromSlash(p)))
			if err != nil {
				f.Manifests = append(f.Manifests, Manifest{Path: p, Kind: "lockfile", Note: lk + ": unreadable: " + err.Error()})
				continue
			}
			f.Manifests = append(f.Manifests, Manifest{Path: p, Kind: "lockfile", Parsed: true, Note: lk})
			versions, truncated := parseLockfile(lk, data)
			for i := range versions {
				versions[i].Source = p
				versions[i].Kind = "lockfile"
			}
			f.Versions = append(f.Versions, versions...)
			if truncated {
				f.Limitations = append(f.Limitations, fmt.Sprintf("Resolved versions truncated at %d entries in %s.", maxVersions, p))
			}
			continue
		}
		kind := manifestKind(p, base)
		if kind == "" {
			continue
		}
		data, err := readLimited(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			f.Manifests = append(f.Manifests, Manifest{Path: p, Kind: kind, Note: "unreadable: " + err.Error()})
			continue
		}
		f.Manifests = append(f.Manifests, Manifest{Path: p, Kind: kind, Parsed: true})
		if kind == "npm" {
			langs["Node.js"]++
			det.seePackageJSON(p, data)
		}
		groups := parseManifest(kind, data)
		for _, d := range groups {
			d.Manifest = p
			if d.Names == nil {
				d.Names = []string{}
			}
			f.Dependencies = append(f.Dependencies, d)
		}
		deps.seeManifest(kind, p, data, groups)
		if kind == "requirements" {
			for _, v := range parseRequirementPins(data) {
				v.Source = p
				v.Kind = "manifest-pin"
				f.Versions = append(f.Versions, v)
			}
		}
	}
	f.Platforms = det.platforms()
	f.Frameworks = deps.list()
	f.Workspaces = detectWorkspaces(root, paths, f.Manifests)
	f.Routes = extractRoutes(root, paths)
	f.Tables = extractTables(root, paths)
	if gh, err := githistory.Read(root, githistory.Options{MaxCommits: 1000, MaxFiles: 2000}); err == nil && gh.Available {
		f.Git = gh
	}
	for name, n := range langs {
		f.Languages = append(f.Languages, Count{Name: name, Count: n})
	}
	sort.Slice(f.Languages, func(i, j int) bool {
		if f.Languages[i].Count != f.Languages[j].Count {
			return f.Languages[i].Count > f.Languages[j].Count
		}
		return f.Languages[i].Name < f.Languages[j].Name
	})
	// Purpose reads the language counts and platform kinds, so it runs last.
	f.Purpose = inferPurpose(f, deps)
	f.Topics = detectTopics(paths)
	sort.Strings(f.Documents)
	sort.Strings(f.ConfigFiles)
	sort.Strings(f.ExternalTools)
	return f, nil
}

func readLimited(p string) ([]byte, error) {
	file, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > maxRead {
		return nil, fmt.Errorf("file exceeds %d bytes", maxRead)
	}
	buf := make([]byte, info.Size())
	read, err := file.Read(buf)
	if err != nil && read == 0 {
		return nil, err
	}
	return buf[:read], nil
}

var languageByExt = map[string]string{
	".go": "Go", ".ts": "TypeScript", ".mts": "TypeScript", ".tsx": "TypeScript", ".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript",
	".py": "Python", ".rs": "Rust", ".php": "PHP", ".rb": "Ruby", ".java": "Java", ".kt": "Kotlin", ".kts": "Kotlin", ".swift": "Swift", ".m": "Objective-C",
	".cs": "C#", ".c": "C", ".h": "C", ".cpp": "C++", ".cc": "C++", ".hpp": "C++", ".dart": "Dart", ".vue": "Vue", ".svelte": "Svelte",
	".ex": "Elixir", ".exs": "Elixir", ".scala": "Scala", ".lua": "Lua", ".sql": "SQL", ".sh": "Shell", ".ps1": "PowerShell", ".s": "Assembly", ".asm": "Assembly",
}

func languageName(ext string) string { return languageByExt[ext] }

func isDocument(base, ext string) bool {
	switch ext {
	case ".md", ".mdx", ".adoc", ".rst":
		return true
	case ".txt":
		return strings.EqualFold(base, "readme.txt") || strings.EqualFold(base, "notice.txt")
	}
	return false
}

func isConfig(base, ext string) bool {
	switch ext {
	case ".yml", ".yaml", ".toml", ".ini", ".properties", ".plist", ".entitlements", ".tf", ".gradle", ".xcconfig", ".xml":
		return true
	}
	if strings.HasPrefix(base, "Dockerfile") || strings.HasPrefix(base, "docker-compose") {
		return true
	}
	switch base {
	case ".env", "nginx.conf", "go.mod", "package.json", "tsconfig.json", "vite.config.ts", "composer.json", "pom.xml", "Cargo.toml", "artisan", "Kconfig":
		return true
	}
	return false
}

// externalToolByExt lists reference files that point at a design, tracker or
// knowledge tool. The file only shows the tool is used; its content is not read.
var externalToolByExt = map[string]string{
	".fig": "design-file", ".sketch": "design-file", ".penpot": "design-file",
	".jira": "work-items", ".trello": "work-items", ".linear": "work-items",
	".confluence": "knowledge-base", ".notion": "knowledge-base",
}

func isExternalTool(base, ext string) bool {
	if _, ok := externalToolByExt[ext]; ok {
		return true
	}
	switch base {
	case "figma.config.json", ".jira.yml", ".jira.yaml", "trello.json", ".trello.yml", "confluence.yml", ".linear.yml":
		return true
	}
	return false
}

func manifestKind(p, base string) string {
	if strings.HasSuffix(strings.ToLower(base), ".csproj") || strings.HasSuffix(strings.ToLower(base), ".fsproj") {
		return "csproj"
	}
	if strings.HasSuffix(strings.ToLower(base), ".sln") {
		return ""
	}
	switch base {
	case "package.json":
		return "npm"
	case "composer.json":
		return "composer"
	case "go.mod":
		return "go.mod"
	case "Cargo.toml":
		return "cargo"
	case "pyproject.toml":
		return "pyproject"
	case "requirements.txt":
		return "requirements"
	case "Gemfile":
		return "gemfile"
	case "pom.xml":
		return "maven"
	case "build.gradle", "build.gradle.kts":
		return "gradle"
	case "Package.swift":
		return "swiftpm"
	case "pubspec.yaml":
		return "pubspec"
	case "tauri.conf.json":
		return "tauri"
	}
	return ""
}

type jsonManifest struct {
	Dependencies         map[string]json.RawMessage `json:"dependencies"`
	DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
	PeerDependencies     map[string]json.RawMessage `json:"peerDependencies"`
	OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
	Scripts              map[string]json.RawMessage `json:"scripts"`
	Require              map[string]json.RawMessage `json:"require"`
	RequireDev           map[string]json.RawMessage `json:"require-dev"`
}

func sortedKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func matches(re *regexp.Regexp, data string, group int) []string {
	out := []string{}
	for _, m := range re.FindAllStringSubmatch(data, -1) {
		if len(m) > group {
			out = append(out, m[group])
		}
	}
	return out
}

func parseManifest(kind string, data []byte) []Dep {
	text := string(data)
	deps := []Dep{}
	switch kind {
	case "npm":
		var m jsonManifest
		if err := json.Unmarshal(data, &m); err != nil {
			return []Dep{{Group: "unreadable", Note: "invalid JSON"}}
		}
		for _, g := range []struct {
			group string
			value map[string]json.RawMessage
		}{{"dependencies", m.Dependencies}, {"devDependencies", m.DevDependencies}, {"peerDependencies", m.PeerDependencies}, {"optionalDependencies", m.OptionalDependencies}} {
			if v := sortedKeys(g.value); len(v) > 0 {
				deps = append(deps, Dep{Group: g.group, Names: v})
			}
		}
		if v := sortedKeys(m.Scripts); len(v) > 0 {
			deps = append(deps, Dep{Group: "scripts", Names: v, Note: "script names only; command bodies not read"})
		}
	case "composer":
		var m jsonManifest
		if err := json.Unmarshal(data, &m); err != nil {
			return []Dep{{Group: "unreadable", Note: "invalid JSON"}}
		}
		if v := sortedKeys(m.Require); len(v) > 0 {
			deps = append(deps, Dep{Group: "require", Names: v})
		}
		if v := sortedKeys(m.RequireDev); len(v) > 0 {
			deps = append(deps, Dep{Group: "require-dev", Names: v})
		}
		if v := sortedKeys(m.Scripts); len(v) > 0 {
			deps = append(deps, Dep{Group: "scripts", Names: v})
		}
	case "tauri":
		var m map[string]json.RawMessage
		if err := json.Unmarshal(data, &m); err != nil {
			return []Dep{{Group: "unreadable", Note: "invalid JSON"}}
		}
		deps = append(deps, Dep{Group: "config_keys", Names: sortedKeys(m), Note: "top-level configuration keys"})
		if raw, ok := m["tauri"]; ok {
			var inner map[string]json.RawMessage
			if json.Unmarshal(raw, &inner) == nil {
				deps = append(deps, Dep{Group: "tauri_keys", Names: sortedKeys(inner)})
			}
		}
	case "go.mod":
		deps = append(deps, Dep{Group: "require", Names: matches(regexp.MustCompile(`(?m)^\s*(?:require\s+)?([a-z0-9.\-]+\.[a-z]{2,}/\S+)\s+v\S+`), text, 1)})
	case "requirements":
		names := []string{}
		line := regexp.MustCompile(`^[A-Za-z0-9_.\-]+`)
		for _, raw := range strings.Split(text, "\n") {
			raw = strings.TrimSpace(raw)
			if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "-") {
				continue
			}
			if name := line.FindString(raw); name != "" {
				names = append(names, name)
			}
		}
		deps = append(deps, Dep{Group: "requirements", Names: names})
	case "gemfile":
		deps = append(deps, Dep{Group: "gems", Names: matches(regexp.MustCompile(`(?m)^\s*gem\s+['"]([^'"]+)['"]`), text, 1)})
	case "cargo":
		deps = append(deps, Dep{Group: "sections", Names: matches(regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]`), text, 1), Note: "TOML section names; crate versions not resolved"})
	case "pyproject":
		deps = append(deps, Dep{Group: "sections", Names: matches(regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]`), text, 1), Note: "TOML section names; dependency versions not resolved"})
		if names := pyprojectDependencies(text); len(names) > 0 {
			deps = append(deps, Dep{Group: "dependencies", Names: names, Note: "declared names only; versions not resolved"})
		}
	case "pubspec":
		deps = append(deps, Dep{Group: "sections", Names: matches(regexp.MustCompile(`(?m)^\s*\[([^\]]+)\]`), text, 1), Note: "YAML section names; dependency versions not resolved"})
	case "csproj":
		deps = append(deps, Dep{Group: "targets", Names: matches(regexp.MustCompile(`<TargetFramework[s]?>([^<]+)</TargetFramework[s]?>`), text, 1)})
		deps = append(deps, Dep{Group: "packages", Names: matches(regexp.MustCompile(`<PackageReference\s+Include="([^"]+)"`), text, 1)})
		if fw := matches(regexp.MustCompile(`<FrameworkReference\s+Include="([^"]+)"`), text, 1); len(fw) > 0 {
			deps = append(deps, Dep{Group: "frameworkReferences", Names: fw})
		}
	case "maven":
		deps = append(deps, Dep{Group: "artifacts", Names: matches(regexp.MustCompile(`<artifactId>([^<]+)</artifactId>`), text, 1)})
	case "gradle":
		deps = append(deps, Dep{Group: "dependencies", Names: matches(regexp.MustCompile(`(?m)^\s*(?:implementation|api|testImplementation|compileOnly|runtimeOnly|kapt)\s*\(?\s*['"]([^'"]+)['"]`), text, 1)})
	case "swiftpm":
		deps = append(deps, Dep{Group: "packages", Names: matches(regexp.MustCompile(`\.package\s*\(\s*(?:name:\s*"[^"]*"\s*,\s*)?url:\s*"([^"]+)"`), text, 1)})
	}
	return deps
}

// pyprojectDependencies reads declared package names from PEP 621 arrays and
// Poetry tables. It does not resolve versions or markers.
func pyprojectDependencies(text string) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, block := range []string{"dependencies", "dev-dependencies", "optional-dependencies"} {
		re := regexp.MustCompile(`(?ms)^\s*` + block + `\s*=\s*\[(.*?)\]`)
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			for _, item := range strings.Split(m[1], "\n") {
				name := regexp.MustCompile(`^\s*["']([A-Za-z0-9_.\-]+)`).FindStringSubmatch(item)
				if len(name) == 2 && !seen[strings.ToLower(name[1])] {
					seen[strings.ToLower(name[1])] = true
					names = append(names, name[1])
				}
			}
		}
	}
	sort.Strings(names)
	return names
}

func detectTopics(paths []string) []Topic {
	rules := []struct {
		topic string
		re    *regexp.Regexp
	}{
		{"routes-or-endpoints", regexp.MustCompile(`(?i)(route|router|routing|urls\.py|web\.php|/api/|api\.|controllers?/)`)},
		{"data-model-or-migrations", regexp.MustCompile(`(?i)(migration|migrate|schema|models?/|entity|orm|\.sql$)`)},
		{"authentication-and-authorization", regexp.MustCompile(`(?i)(auth|login|session|token|permission|polic(y|ies)|rbac|acl|guard)`)},
		{"background-jobs-and-schedules", regexp.MustCompile(`(?i)(jobs?/|queue|worker|consumer|schedul|cron|tasks?/)`)},
		{"external-integrations", regexp.MustCompile(`(?i)(client|integration|webhook|provider|gateway|sdk|connector|services?/)`)},
		{"configuration-and-secrets", regexp.MustCompile(`(?i)(config|settings|/\.env|secret|credential)`)},
		{"tests-and-fixtures", regexp.MustCompile(`(?i)(tests?/|_test\.|\.test\.|\.spec\.|fixture|mock)`)},
		{"database-access", regexp.MustCompile(`(?i)(repositor(y|ies)|dao|quer(y|ies)|databases?|db/)`)},
		{"user-interface", regexp.MustCompile(`(?i)(views?/|components?/|screens?/|templates?/|pages?/|widgets?/|layouts?/)`)},
		{"infrastructure-and-deploy", regexp.MustCompile(`(?i)(docker|deploy|k8s|kubernetes|terraform|helm|ansible|pipeline|\.github/workflows|serverless|cdk\.json|cloudformation)`)},
		{"design-and-product-sources", regexp.MustCompile(`(?i)(figma|\.fig$|design/|wireframe|mockup|user-?flow|jira|trello|confluence)`)},
	}
	topics := make([]Topic, 0, len(rules))
	for _, rule := range rules {
		t := Topic{Topic: rule.topic, Files: []string{}}
		for _, p := range paths {
			if rule.re.MatchString(p) {
				t.Hits++
				if len(t.Files) < maxTopicFiles {
					t.Files = append(t.Files, p)
				}
			}
		}
		topics = append(topics, t)
	}
	return topics
}

// HasTag reports whether a language name or a platform kind or ID matches tag,
// ignoring case. It lets an agent check an expected technology without parsing.
func HasTag(f Facts, tag string) bool {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return false
	}
	for _, l := range f.Languages {
		name := strings.ToLower(l.Name)
		if name == tag {
			return true
		}
		// Compare the short form too, so "node" matches "Node.js" and
		// "typescript" matches the extension label.
		if short := strings.TrimSuffix(strings.SplitN(name, " ", 2)[0], ".js"); short == tag {
			return true
		}
	}
	for _, p := range f.Platforms {
		if strings.ToLower(p.Kind) == tag || strings.ToLower(p.ID) == tag || strings.ToLower(p.Name) == tag {
			return true
		}
	}
	return false
}

// detector accumulates platform evidence from file and directory names.
type detector struct{ hits map[string]*Platform }

func newDetector() *detector { return &detector{hits: map[string]*Platform{}} }

func (d *detector) add(id, name, kind, confidence, evidence string, notes ...string) {
	p, ok := d.hits[id]
	if !ok {
		p = &Platform{ID: id, Name: name, Kind: kind, Confidence: confidence, Evidence: []string{}, Notes: []string{}}
		d.hits[id] = p
	}
	for _, e := range p.Evidence {
		if e == evidence {
			return
		}
	}
	if len(p.Evidence) < 5 {
		p.Evidence = append(p.Evidence, evidence)
	}
	for _, n := range notes {
		dup := false
		for _, existing := range p.Notes {
			if existing == n {
				dup = true
			}
		}
		if !dup {
			p.Notes = append(p.Notes, n)
		}
	}
}

func (d *detector) see(p, base, ext string) {
	lower := strings.ToLower(p)
	if ext == ".bun" || base == "bun.lock" || base == "bun.lockb" || base == "bunfig.toml" {
		d.add("bun-project", "Bun project", "library-or-service", "medium", p, "Bun marker found; runtime and deploy target not proven")
	}
	switch ext {
	case ".tsx", ".jsx":
		d.add("react", "React front end", "web-application", "low", p, "component file extension; rendering model not proven")
	case ".svelte":
		d.add("svelte", "Svelte front end", "web-application", "low", p, "component file extension; rendering model not proven")
	case ".vue":
		d.add("vue", "Vue front end", "web-application", "low", p, "component file extension; rendering model not proven")
	}
	switch base {
	case "artisan":
		d.add("laravel", "Laravel web application", "web-application", "high", p, "console entry point found")
	case "composer.json":
		d.add("php-composer", "PHP project (Composer)", "web-application", "medium", p, "framework not proven by this file alone")
	case "package.json":
		d.add("javascript-package", "JavaScript or TypeScript package", "library-or-service", "low", p, "package manifest; application kind not proven")
	case "serverless.yml", "serverless.yaml", "serverless.ts", "sam.yaml", "samconfig.toml", "template.yaml", "template.yml":
		d.add("serverless", "Serverless or function deployment", "deployment", "high", p, "deployment manifest found; compiled handler path not proven")
	case "cdk.json", "sst.config.ts", "sst.config.js":
		d.add("infrastructure-as-code", "Infrastructure as code", "deployment", "medium", p, "infrastructure definition found; deployed state not proven")
	case "Info.plist":
		d.add("apple-bundle", "Apple application bundle", "mobile-app", "medium", p, "bundle property list; target platform not proven")
	case "Package.swift":
		d.add("swift-package", "Swift package", "library-or-service", "medium", p)
	case "project.godot":
		d.add("godot", "Godot game", "game", "high", p, "project file found")
	case "tauri.conf.json":
		d.add("tauri", "Tauri desktop application", "desktop-app", "high", p, "Tauri configuration found")
	case "AndroidManifest.xml":
		d.add("android", "Android application", "mobile-app", "high", p)
	case "pubspec.yaml":
		d.add("flutter", "Flutter or Dart application", "mobile-app", "medium", p, "target platforms unknown")
	case "Kconfig":
		d.add("kernel", "Kernel or driver source tree", "system", "high", p, "kernel configuration file found")
	case "Cargo.toml":
		d.add("rust-project", "Rust project", "library-or-service", "medium", p)
	case "pom.xml":
		d.add("java-maven", "Java project (Maven)", "web-application", "medium", p)
	case "build.gradle", "build.gradle.kts":
		d.add("java-gradle", "JVM project (Gradle)", "web-application", "medium", p)
	case "go.mod":
		d.add("go-project", "Go project", "library-or-service", "medium", p)
	case "requirements.txt", "pyproject.toml":
		d.add("python-project", "Python project", "library-or-service", "medium", p)
	case "Gemfile":
		d.add("ruby-project", "Ruby project", "web-application", "medium", p)
	case "next.config.js", "next.config.mjs", "next.config.ts":
		d.add("nextjs", "Next.js application", "web-application", "high", p, "framework configuration found; deploy target not proven")
	case "nuxt.config.ts", "nuxt.config.js":
		d.add("nuxt", "Nuxt application", "web-application", "high", p)
	case "svelte.config.js", "svelte.config.ts":
		d.add("svelte", "Svelte front end", "web-application", "high", p, "framework configuration found; rendering model not proven")
	case "vite.config.ts", "vite.config.js", "vite.config.mts":
		d.add("vite-build", "Vite build", "library-or-service", "medium", p, "build tool only; framework not proven")
	case "angular.json":
		d.add("angular", "Angular front end", "web-application", "high", p)
	case "manage.py":
		d.add("django", "Django application", "web-application", "high", p, "management entry point found; apps and routes not proven")
	case "Procfile":
		d.add("procfile", "Process declaration (Procfile)", "deployment", "high", p, "process names only; runtime and scaling not proven")
	case "wrangler.toml":
		d.add("cloudflare-workers", "Cloudflare Workers project", "deployment", "high", p, "worker configuration found; deployed state not proven")
	case "vercel.json", "netlify.toml", "fly.toml", "railway.json", "render.yaml", "app.yaml":
		d.add("hosted-deployment", "Hosted deployment configuration", "deployment", "medium", p, "hosting configuration found; deployed state not proven")
	case "Chart.yaml":
		d.add("helm", "Helm chart", "deployment", "high", p)
	case "compose.yaml", "compose.yml":
		d.add("container", "Container build or composition", "deployment", "high", p)
	case "firebase.json":
		d.add("firebase", "Firebase project", "deployment", "medium", p, "Firebase configuration found; deployed state not proven")
	case "dbt_project.yml":
		d.add("dbt", "dbt data project", "library-or-service", "high", p, "dbt project descriptor found; models not read")
	}
	switch {
	case strings.HasSuffix(lower, ".uproject") || strings.HasSuffix(lower, ".uplugin"):
		d.add("unreal", "Unreal Engine game", "game", "high", p, "Unreal descriptor found; modules and maps not proven")
	case ext == ".pro" || ext == ".pri" || strings.HasSuffix(lower, ".qrc"):
		d.add("qt", "Qt application", "desktop-app", "medium", p, "qmake project or Qt resource found; widgets and targets not proven")
	case strings.HasSuffix(lower, "prisma/schema.prisma"):
		d.add("prisma", "Prisma data layer", "library-or-service", "high", p, "schema found; database state not proven")
	case strings.HasSuffix(lower, ".xcodeproj/project.pbxproj") || strings.Contains(lower, ".xcodeproj/"):
		d.add("ios", "iOS application (Xcode project)", "mobile-app", "high", p)
	case strings.HasSuffix(lower, ".xcworkspace/contents.xcworkspacedata"):
		d.add("ios", "iOS application (Xcode project)", "mobile-app", "high", p)
	case strings.HasSuffix(lower, ".csproj"):
		d.add("dotnet", ".NET project", "web-application", "high", p)
	case strings.HasSuffix(lower, ".unity") || strings.HasSuffix(lower, ".unitypackage") || strings.HasSuffix(lower, "projectsettings/projectversion.txt") || strings.Contains(lower, "assets/") && strings.Contains(lower, "projectsettings/"):
		d.add("unity", "Unity game", "game", "high", p)
	case base == "Dockerfile" || strings.HasPrefix(base, "docker-compose"):
		d.add("container", "Container build or composition", "deployment", "high", p)
	case strings.HasSuffix(lower, ".tf"):
		d.add("terraform", "Infrastructure as code (Terraform)", "deployment", "medium", p)
	case strings.HasPrefix(lower, ".github/workflows/"):
		d.add("ci-github", "CI pipeline (GitHub Actions)", "deployment", "high", p)
	case base == ".gitlab-ci.yml":
		d.add("ci-gitlab", "CI pipeline (GitLab)", "deployment", "high", p)
	case strings.HasSuffix(lower, ".deps.json") || strings.HasSuffix(lower, ".runtimeconfig.json"):
		d.add("dotnet", ".NET project", "web-application", "medium", p, "managed runtime descriptor found; framework-dependent or self-contained is not proven")
	case base == "game_scarlett_master.exe":
		d.add("xbox-series", "Xbox Series game build", "game", "medium", p, "Scarlett executable name; a Windows compatibility layer can run it from a game the user owns")
	case isBinaryArtifact(ext):
		d.add("native-binary", "Compiled executable or library", "binary-artifact", "medium", p, "a compiled artifact with no source beside it; managed or native is not proven by the name, so analysis routes to disassembly or metadata inspection")
	case isInstallablePackage(ext):
		d.add("binary-package", "Installable package or bundle", "binary-artifact", "medium", p, "a packaged build; unpack to a bounded member inventory before analysis")
	case isGameArchive(ext):
		d.add("game-archive", "Game archive or asset bundle", "binary-artifact", "medium", p, "packaged game content; the archive is not read, so analysis routes to format-specific extraction")
	}
}

// isBinaryArtifact reports whether an extension names a compiled executable or
// library. The name alone does not settle managed versus native.
func isBinaryArtifact(ext string) bool {
	switch ext {
	case ".exe", ".dll", ".so", ".dylib", ".elf", ".com", ".wasm":
		return true
	}
	return false
}

// isInstallablePackage reports whether an extension names an installable
// package or application bundle.
func isInstallablePackage(ext string) bool {
	switch ext {
	case ".msi", ".dmg", ".deb", ".rpm", ".apk", ".ipa", ".appx", ".msix", ".nupkg":
		return true
	}
	return false
}

// isGameArchive reports whether an extension names a packaged game archive or
// asset bundle across common engines and consoles.
func isGameArchive(ext string) bool {
	switch ext {
	case ".pak", ".rpf", ".unity3d", ".assets", ".bundle", ".pck", ".uasset", ".umap", ".wad", ".vpk":
		return true
	}
	return false
}

// frameworkMarkers maps a declared npm dependency or its config to a platform.
// A dependency proves intent. The notes state what it does not prove.
var frameworkMarkers = []struct {
	id, name, kind, note string
	pkg                  string
}{
	{"react", "React front end", "web-application", "dependency declared; imports and screens not proven", "react"},
	{"react-native", "React Native mobile app", "mobile-app", "dependency declared; native build not proven", "react-native"},
	{"expo", "Expo mobile app", "mobile-app", "dependency declared; build and store state not proven", "expo"},
	{"svelte", "Svelte front end", "web-application", "dependency declared; rendering model not proven", "svelte"},
	{"vue", "Vue front end", "web-application", "dependency declared; rendering model not proven", "vue"},
	{"solid", "Solid front end", "web-application", "dependency declared; rendering model not proven", "solid-js"},
	{"electron", "Electron desktop application", "desktop-app", "dependency declared; targets not proven", "electron"},
	{"aws-lambda", "AWS Lambda function", "library-or-service", "SDK declared; deployed function not proven", "aws-sdk"},
	{"aws-lambda", "AWS Lambda function", "library-or-service", "SDK declared; deployed function not proven", "@aws-sdk/client-lambda"},
	{"aws-cdk", "AWS CDK infrastructure", "deployment", "library declared; deployed stack not proven", "aws-cdk-lib"},
	{"prisma", "Prisma data layer", "library-or-service", "client declared; database state not proven", "@prisma/client"},
	{"figma", "Figma design reference", "library-or-service", "API client declared; design content not read", "figma-api"},
	{"jira", "Jira work-item reference", "library-or-service", "API client declared; tracker content not read", "jira-client"},
	{"confluence", "Confluence knowledge reference", "library-or-service", "API client declared; page content not read", "confluence-api"},
}

// seePackageJSON reads the manifest text for declared frameworks. It never
// executes anything and records no versions.
func (d *detector) seePackageJSON(p string, data []byte) {
	var m jsonManifest
	if json.Unmarshal(data, &m) != nil {
		return
	}
	declared := map[string]bool{}
	for _, group := range []map[string]json.RawMessage{m.Dependencies, m.DevDependencies, m.PeerDependencies, m.OptionalDependencies} {
		for name := range group {
			declared[name] = true
		}
	}
	for _, marker := range frameworkMarkers {
		if declared[marker.pkg] {
			d.add(marker.id, marker.name, marker.kind, "medium", p, marker.note)
		}
	}
	if !declared["react-native"] && !declared["expo"] {
		if declared["next"] || declared["react-scripts"] || declared["@remix-run/react"] || declared["astro"] || declared["@sveltejs/kit"] || declared["nuxt"] || declared["vue"] || declared["@angular/core"] || declared["react"] {
			d.add("front-end", "Browser front end", "web-application", "medium", p, "a browser framework is declared; rendering model and routes not proven")
		}
	}
	if declared["express"] || declared["fastify"] || declared["koa"] || declared["hono"] || declared["@nestjs/core"] || declared["@hapi/hapi"] {
		d.add("nodejs-backend", "Node.js server application", "web-application", "medium", p, "a server framework is declared; routes and deploy target not proven")
	}
}

func (d *detector) platforms() []Platform {
	result := make([]Platform, 0, len(d.hits))
	for _, p := range d.hits {
		result = append(result, *p)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Kind != result[j].Kind {
			return result[i].Kind < result[j].Kind
		}
		return result[i].ID < result[j].ID
	})
	return result
}
