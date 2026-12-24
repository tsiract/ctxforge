package extract

import (
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Table is one database table or mapped model read from the text of a DDL,
// migration or model file. It records the file and line so an agent can cite
// it. It is evidence that a table is declared somewhere; it does not prove the
// table exists in a running database, that its columns or constraints match,
// and no code is compiled or executed.
type Table struct {
	Name      string `json:"name"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Framework string `json:"framework,omitempty"`
}

const (
	maxSchemaFiles = 400
	maxSchemaBytes = 256 << 10
	maxTables      = 2000
)

// tableRule matches one declared table or mapped model in one family of
// frameworks. table is the submatch index that holds the name. When bases is
// non-empty the rule applies only to those file base names; otherwise it
// applies to every file with one of exts.
type tableRule struct {
	framework string
	exts      []string
	bases     []string
	re        *regexp.Regexp
	table     int
}

var tableRules = []tableRule{
	// Raw DDL.
	{framework: "sql-ddl", exts: []string{".sql"}, re: regexp.MustCompile(`(?i)\bCREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[\x60"'\[\]]?([A-Za-z_][A-Za-z0-9_.$]*)`), table: 1},
	// ORM and migration mappings.
	{framework: "prisma", bases: []string{"schema.prisma"}, re: regexp.MustCompile(`(?m)^\s*model\s+([A-Za-z_][A-Za-z0-9_]*)`), table: 1},
	{framework: "django-orm", bases: []string{"models.py"}, re: regexp.MustCompile(`(?m)^\s*class\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*[^)]*\bModel\b[^)]*\)`), table: 1},
	{framework: "sqlalchemy", exts: []string{".py"}, re: regexp.MustCompile(`__tablename__\s*=\s*['"]([^'"]+)['"]`), table: 1},
	{framework: "rails-ar", exts: []string{".rb"}, re: regexp.MustCompile(`\bcreate_table\s*\(?\s*[:'"]([A-Za-z_][A-Za-z0-9_]*)`), table: 1},
	{framework: "laravel", exts: []string{".php"}, re: regexp.MustCompile(`Schema::(?:create|table)\(\s*['"]([^'"]+)['"]`), table: 1},
	{framework: "sequelize", exts: []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".mts"}, re: regexp.MustCompile(`\.define\(\s*['"]([^'"]+)['"]`), table: 1},
	{framework: "knex", exts: []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".mts"}, re: regexp.MustCompile(`createTable(?:IfNotExists)?\(\s*['"]([^'"]+)['"]`), table: 1},
	{framework: "typeorm", exts: []string{".ts", ".tsx", ".mts"}, re: regexp.MustCompile(`@Entity\([^)]*\)\s*(?:@[A-Za-z]+\([^)]*\)\s*)*(?:export\s+)?class\s+([A-Za-z_][A-Za-z0-9_]*)`), table: 1},
	{framework: "ecto", exts: []string{".ex", ".exs"}, re: regexp.MustCompile(`\bschema\s+"([^"]+)"\s+do`), table: 1},
	{framework: "gorm", exts: []string{".go"}, re: regexp.MustCompile(`\bTableName\(\)\s*string\s*\{\s*return\s+['"]([^'"]+)['"]`), table: 1},
}

// extractTables reads a bounded set of source files and lists declared tables.
func extractTables(root string, paths []string) []Table {
	tables := []Table{}
	seen := map[string]bool{}
	scanned := 0
	for _, p := range paths {
		if len(tables) >= maxTables || scanned >= maxSchemaFiles {
			break
		}
		if routeTestPath.MatchString(p) {
			continue
		}
		base := path.Base(p)
		ext := strings.ToLower(path.Ext(p))
		var matched []tableRule
		for _, r := range tableRules {
			if len(r.bases) > 0 {
				if hasExt(r.bases, base) {
					matched = append(matched, r)
				}
				continue
			}
			if hasExt(r.exts, ext) {
				matched = append(matched, r)
			}
		}
		if len(matched) == 0 {
			continue
		}
		data, err := readLimited(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || len(data) > maxSchemaBytes {
			continue
		}
		scanned++
		text := string(data)
		for _, r := range matched {
			for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
				value := ""
				if r.table < len(m)/2 && m[2*r.table] >= 0 {
					value = text[m[2*r.table]:m[2*r.table+1]]
				}
				if value == "" {
					continue
				}
				line := strings.Count(text[:m[0]], "\n") + 1
				key := r.framework + "\x00" + value + "\x00" + p
				if seen[key] {
					continue
				}
				seen[key] = true
				tables = append(tables, Table{Name: value, File: p, Line: line, Framework: r.framework})
				if len(tables) >= maxTables {
					break
				}
			}
		}
	}
	sort.Slice(tables, func(i, j int) bool {
		if tables[i].File != tables[j].File {
			return tables[i].File < tables[j].File
		}
		if tables[i].Line != tables[j].Line {
			return tables[i].Line < tables[j].Line
		}
		return tables[i].Name < tables[j].Name
	})
	return tables
}
