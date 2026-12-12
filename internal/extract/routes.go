package extract

import (
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Route is one endpoint or handler path read from the text of a source file. It
// records the file and line so an agent can cite it. It is evidence that a route
// is declared somewhere; it does not prove the route is mounted, reachable or
// still used, and no code is compiled or executed.
type Route struct {
	Method    string `json:"method,omitempty"`
	Path      string `json:"path"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Framework string `json:"framework,omitempty"`
}

const (
	maxRouteFiles = 400
	maxRouteBytes = 256 << 10
	maxRoutes     = 2000
)

// routeRule matches one declared route in one family of frameworks. method and
// path are submatch indexes; a zero method index means the rule captures only a
// path (for example net/http HandleFunc).
type routeRule struct {
	framework string
	exts      []string
	re        *regexp.Regexp
	method    int
	path      int
}

var routeRules = []routeRule{
	{framework: "net/http", exts: []string{".go"}, re: regexp.MustCompile(`\bHandleFunc\(\s*"([^"]+)"`), path: 1},
	{framework: "go-router", exts: []string{".go"}, re: regexp.MustCompile(`\.(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|Get|Post|Put|Patch|Delete|Options|Head)\(\s*"([^"]+)"`), method: 1, path: 2},
	{framework: "node-router", exts: []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".mts"}, re: regexp.MustCompile(`\b(?:app|router|server|api|route)\.(get|post|put|patch|delete|all|use|head|options)\(\s*[\x60'"]([^\x60'"]+)[\x60'"]`), method: 1, path: 2},
	{framework: "python-router", exts: []string{".py"}, re: regexp.MustCompile(`@(?:app|router|api)\.(get|post|put|patch|delete|route)\(\s*['"]([^'"]+)['"]`), method: 1, path: 2},
	{framework: "django", exts: []string{".py"}, re: regexp.MustCompile(`\b(?:path|re_path)\(\s*r?['"]([^'"]*)['"]`), path: 1},
	{framework: "laravel", exts: []string{".php"}, re: regexp.MustCompile(`Route::(get|post|put|patch|delete|options|any|match|resource)\(\s*['"]([^'"]+)['"]`), method: 1, path: 2},
	{framework: "spring", exts: []string{".java", ".kt", ".kts"}, re: regexp.MustCompile(`@(Get|Post|Put|Patch|Delete|Request)Mapping\(\s*(?:value\s*=\s*)?["']([^"']+)["']`), method: 1, path: 2},
}

// railsRule is gated on the conventional config/routes.rb file name.
var railsRule = routeRule{framework: "rails", re: regexp.MustCompile(`^\s*(get|post|put|patch|delete)\s+['"]([^'"]+)['"]`), method: 1, path: 2}

var routeTestPath = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|spec)/|_test\.|\.test\.|\.spec\.|_spec\.`)

// extractRoutes reads a bounded set of source files and lists declared routes.
func extractRoutes(root string, paths []string) []Route {
	routes := []Route{}
	seen := map[string]bool{}
	scanned := 0
	for _, p := range paths {
		if len(routes) >= maxRoutes || scanned >= maxRouteFiles {
			break
		}
		if routeTestPath.MatchString(p) {
			continue
		}
		ext := strings.ToLower(path.Ext(p))
		var matched []routeRule
		for _, r := range routeRules {
			if hasExt(r.exts, ext) {
				matched = append(matched, r)
			}
		}
		if base := path.Base(p); base == "routes.rb" {
			matched = append(matched, railsRule)
		}
		if len(matched) == 0 {
			continue
		}
		data, err := readLimited(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || len(data) > maxRouteBytes {
			continue
		}
		scanned++
		text := string(data)
		for _, r := range matched {
			for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
				value := ""
				if r.path < len(m)/2 && m[2*r.path] >= 0 {
					value = text[m[2*r.path]:m[2*r.path+1]]
				}
				if value == "" {
					continue
				}
				method := ""
				if r.method > 0 && 2*r.method+1 < len(m) && m[2*r.method] >= 0 {
					method = strings.ToUpper(text[m[2*r.method]:m[2*r.method+1]])
				}
				line := strings.Count(text[:m[0]], "\n") + 1
				key := r.framework + "\x00" + method + "\x00" + value + "\x00" + p
				if seen[key] {
					continue
				}
				seen[key] = true
				routes = append(routes, Route{Method: method, Path: value, File: p, Line: line, Framework: r.framework})
				if len(routes) >= maxRoutes {
					break
				}
			}
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].File != routes[j].File {
			return routes[i].File < routes[j].File
		}
		if routes[i].Line != routes[j].Line {
			return routes[i].Line < routes[j].Line
		}
		return routes[i].Path < routes[j].Path
	})
	return routes
}

func hasExt(list []string, ext string) bool {
	for _, e := range list {
		if e == ext {
			return true
		}
	}
	return false
}
