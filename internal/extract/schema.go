package extract

import (
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Column is one column declared in a table body or a mapped model, read from
// the statement text. It records names, declared types and flags only: it is
// evidence that the column is declared, not that it exists in a running
// database or that its type matches.
type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type,omitempty"`
	NotNull    bool   `json:"not_null,omitempty"`
	PrimaryKey bool   `json:"primary_key,omitempty"`
	Unique     bool   `json:"unique,omitempty"`
	Default    string `json:"default,omitempty"`
	References string `json:"references,omitempty"`
}

// Constraint is one table-level key, uniqueness, check or index rule declared
// in a table body. It is read by pattern, not resolved against a database.
type Constraint struct {
	Kind    string   `json:"kind"` // primary_key, foreign_key, unique, index, check
	Columns []string `json:"columns,omitempty"`
	Refers  string   `json:"references,omitempty"`
	Check   string   `json:"check,omitempty"`
}

// Table is one database table or mapped model read from the text of a DDL,
// migration or model file. It records the file and line so an agent can cite
// it. For raw SQL DDL and Prisma models it also carries the declared columns
// and table constraints; for the other ORM patterns it records the name only.
// It is evidence that a table is declared somewhere; it does not prove the
// table exists in a running database, and no code is compiled or executed.
type Table struct {
	Name        string       `json:"name"`
	File        string       `json:"file"`
	Line        int          `json:"line"`
	Framework   string       `json:"framework,omitempty"`
	Columns     []Column     `json:"columns,omitempty"`
	Constraints []Constraint `json:"constraints,omitempty"`
}

const (
	maxSchemaFiles = 400
	maxSchemaBytes = 256 << 10
	maxTables      = 2000
	maxColumns     = 300
	maxConstraints = 200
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
	// body is true when the matched statement carries a column/constraint body
	// this package can read (raw DDL and Prisma models).
	sqlBody    bool
	prismaBody bool
}

var tableRules = []tableRule{
	// Raw DDL.
	{framework: "sql-ddl", exts: []string{".sql"}, re: regexp.MustCompile(`(?i)\bCREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[\x60"'\[\]]?([A-Za-z_][A-Za-z0-9_.$]*)`), table: 1, sqlBody: true},
	// ORM and migration mappings.
	{framework: "prisma", bases: []string{"schema.prisma"}, re: regexp.MustCompile(`(?m)^\s*model\s+([A-Za-z_][A-Za-z0-9_]*)`), table: 1, prismaBody: true},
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
				tbl := Table{Name: value, File: p, Line: line, Framework: r.framework}
				switch {
				case r.sqlBody:
					tbl.Columns, tbl.Constraints = parseDDLBody(text, m[1])
				case r.prismaBody:
					tbl.Columns, tbl.Constraints = parsePrismaBody(text, m[1])
				}
				tables = append(tables, tbl)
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

// identPat matches a quoted or bare SQL identifier (double quote, backtick or
// bracket quoting).
const identPat = `(?:"[^"]+"|\x60[^\x60]+\x60|\[[^\]]+\]|[A-Za-z_][A-Za-z0-9_$]*)`

var (
	reConstraintName = regexp.MustCompile(`(?is)^\s*CONSTRAINT\s+` + identPat + `\s+`)
	rePrimaryKey     = regexp.MustCompile(`(?is)^\s*(?:UNIQUE\s+)?PRIMARY\s+KEY\s*(?:USING\s+\w+\s*)?\(([^)]*)\)`)
	reForeignKey     = regexp.MustCompile(`(?is)^\s*FOREIGN\s+KEY\s*\(([^)]*)\)\s*REFERENCES\s+(?:"([^"]+)"|\x60([^\x60]+)\x60|\[([^\]]+)\]|([A-Za-z_][A-Za-z0-9_.]*))\s*(?:\(([^)]*)\))?`)
	reUniqueKey      = regexp.MustCompile(`(?is)^\s*UNIQUE\s*(?:KEY\s+)?(?:` + identPat + `\s*)?\(([^)]*)\)`)
	reIndex          = regexp.MustCompile(`(?is)^\s*(?:KEY|INDEX)\s+` + identPat + `\s*\(([^)]*)\)`)
	reCheck          = regexp.MustCompile(`(?is)^\s*CHECK\s*\((.*)\)\s*$`)
)

// parseDDLBody reads the parenthesised body of a CREATE TABLE whose name match
// ended at from, and returns its columns and table constraints.
func parseDDLBody(text string, from int) ([]Column, []Constraint) {
	open := strings.IndexByte(text[from:], '(')
	if open < 0 {
		return nil, nil
	}
	body, ok := balancedParens(text, from+open)
	if !ok {
		return nil, nil
	}
	return parseSchemaItems(stripSQLComments(body))
}

// stripSQLComments removes -- line comments and /* */ block comments from DDL
// text, leaving quoted strings untouched so a comma inside a comment or default
// does not split a definition.
func stripSQLComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"', '\x60':
			j := skipQuoted(s, i)
			b.WriteString(s[i : j+1])
			i = j
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
					b.WriteByte('\n')
					i += j
				} else {
					i = len(s)
				}
			} else {
				b.WriteByte(s[i])
			}
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				if j := strings.Index(s[i+2:], "*/"); j >= 0 {
					i += 2 + j + 1
				} else {
					i = len(s)
				}
			} else {
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// parseSchemaItems splits a column list into its top-level items and classifies
// each as a table constraint or a column definition.
func parseSchemaItems(body string) ([]Column, []Constraint) {
	var columns []Column
	var constraints []Constraint
	for _, item := range splitTopLevel(body) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if c, ok := parseConstraint(item); ok {
			if len(constraints) < maxConstraints {
				constraints = append(constraints, c)
			}
			continue
		}
		if col, ok := parseColumnDef(item); ok {
			if len(columns) < maxColumns {
				columns = append(columns, col)
			}
		}
	}
	return columns, constraints
}

// parseConstraint classifies a table-level constraint statement.
func parseConstraint(item string) (Constraint, bool) {
	s := reConstraintName.ReplaceAllString(item, "")
	if m := rePrimaryKey.FindStringSubmatch(s); m != nil {
		return Constraint{Kind: "primary_key", Columns: columnNames(m[1])}, true
	}
	if m := reForeignKey.FindStringSubmatch(s); m != nil {
		ref := firstNonEmpty(m[2], m[3], m[4], m[5])
		if m[6] != "" {
			ref += "(" + strings.Join(columnNames(m[6]), ", ") + ")"
		}
		return Constraint{Kind: "foreign_key", Columns: columnNames(m[1]), Refers: ref}, true
	}
	if m := reUniqueKey.FindStringSubmatch(s); m != nil {
		return Constraint{Kind: "unique", Columns: columnNames(m[1])}, true
	}
	if m := reIndex.FindStringSubmatch(s); m != nil {
		return Constraint{Kind: "index", Columns: columnNames(m[1])}, true
	}
	if m := reCheck.FindStringSubmatch(s); m != nil {
		return Constraint{Kind: "check", Check: strings.TrimSpace(m[1])}, true
	}
	return Constraint{}, false
}

// colTypeStop ends the declared type and starts the modifiers of a column.
var colTypeStop = map[string]bool{
	"NOT": true, "NULL": true, "DEFAULT": true, "PRIMARY": true, "UNIQUE": true,
	"REFERENCES": true, "CHECK": true, "AUTO_INCREMENT": true, "AUTOINCREMENT": true,
	"GENERATED": true, "COLLATE": true, "COMMENT": true, "CONSTRAINT": true,
	"IDENTITY": true, "AS": true,
}

// parseColumnDef reads one column definition: name, declared type and flags.
func parseColumnDef(item string) (Column, bool) {
	tokens := splitColumnTokens(item)
	if len(tokens) == 0 {
		return Column{}, false
	}
	name := stripIdent(tokens[0])
	if !validIdent(name) {
		return Column{}, false
	}
	col := Column{Name: name}
	i := 1
	var typeParts []string
	for ; i < len(tokens); i++ {
		if colTypeStop[strings.ToUpper(tokens[i])] {
			break
		}
		typeParts = append(typeParts, tokens[i])
	}
	col.Type = strings.Join(typeParts, " ")
	for ; i < len(tokens); i++ {
		switch strings.ToUpper(tokens[i]) {
		case "NOT":
			if i+1 < len(tokens) && strings.EqualFold(tokens[i+1], "NULL") {
				col.NotNull = true
			}
		case "PRIMARY":
			if i+1 < len(tokens) && strings.EqualFold(tokens[i+1], "KEY") {
				col.PrimaryKey = true
			}
		case "UNIQUE":
			col.Unique = true
		case "DEFAULT":
			if i+1 < len(tokens) {
				col.Default = tokens[i+1]
			}
		case "REFERENCES":
			if i+1 < len(tokens) {
				ref := stripIdent(tokens[i+1])
				if i+2 < len(tokens) && strings.HasPrefix(tokens[i+2], "(") {
					ref += tokens[i+2]
				}
				col.References = ref
			}
		}
	}
	return col, true
}

var (
	rePrismaDefault = regexp.MustCompile(`@default\(((?:[^()]|\([^()]*\))*)\)`)
	rePrismaRefs    = regexp.MustCompile(`@relation\((?:[^()]|\([^()]*\))*references:\s*\[([^\]]*)\]`)
	reBracketList   = regexp.MustCompile(`\[([^\]]*)\]`)
)

// parsePrismaBody reads the braces body of a model whose name match ended at
// from, and returns its fields and block attributes.
func parsePrismaBody(text string, from int) ([]Column, []Constraint) {
	open := strings.IndexByte(text[from:], '{')
	if open < 0 {
		return nil, nil
	}
	closeIdx := matchingBrace(text, from+open)
	if closeIdx < 0 {
		return nil, nil
	}
	body := text[from+open+1 : closeIdx]
	var columns []Column
	var constraints []Constraint
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "@@") {
			if c, ok := parsePrismaBlockAttr(line); ok && len(constraints) < maxConstraints {
				constraints = append(constraints, c)
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := stripIdent(fields[0])
		if !validIdent(name) || len(columns) >= maxColumns {
			continue
		}
		col := Column{Name: name, Type: strings.TrimRight(fields[1], "?[]")}
		rest := strings.Join(fields[2:], " ")
		if strings.Contains(rest, "@id") {
			col.PrimaryKey = true
		}
		if strings.Contains(rest, "@unique") {
			col.Unique = true
		}
		if m := rePrismaDefault.FindStringSubmatch(rest); m != nil {
			col.Default = strings.TrimSpace(m[1])
		}
		if m := rePrismaRefs.FindStringSubmatch(rest); m != nil {
			col.References = strings.Join(prismaFieldNames(m[1]), ", ")
		}
		columns = append(columns, col)
	}
	return columns, constraints
}

// parsePrismaBlockAttr reads a @@id, @@unique or @@index block attribute.
func parsePrismaBlockAttr(line string) (Constraint, bool) {
	kind := ""
	switch {
	case strings.HasPrefix(line, "@@id"):
		kind = "primary_key"
	case strings.HasPrefix(line, "@@unique"):
		kind = "unique"
	case strings.HasPrefix(line, "@@index"):
		kind = "index"
	default:
		return Constraint{}, false
	}
	if m := reBracketList.FindStringSubmatch(line); m != nil {
		return Constraint{Kind: kind, Columns: prismaFieldNames(m[1])}, true
	}
	return Constraint{Kind: kind}, true
}

// prismaFieldNames splits a Prisma field list, dropping any sort/length args.
func prismaFieldNames(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		name := strings.TrimSpace(strings.SplitN(strings.TrimSpace(part), "(", 2)[0])
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// columnNames splits a SQL column list, dropping quoting and sort direction.
func columnNames(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		if name := stripIdent(fields[0]); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// splitTopLevel splits on commas that are not inside parentheses or quotes.
func splitTopLevel(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"', '\x60':
			i = skipQuoted(s, i)
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

// splitColumnTokens splits a column definition on whitespace at depth zero so a
// parenthesised type such as NUMERIC(10, 2) or a quoted default stays whole.
func splitColumnTokens(s string) []string {
	var toks []string
	var cur strings.Builder
	depth := 0
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"', '\x60':
			j := skipQuoted(s, i)
			cur.WriteString(s[i : j+1])
			i = j
		case '(':
			depth++
			cur.WriteByte(s[i])
		case ')':
			if depth > 0 {
				depth--
			}
			cur.WriteByte(s[i])
		case ' ', '\t', '\n', '\r':
			if depth == 0 {
				flush()
			} else {
				cur.WriteByte(s[i])
			}
		default:
			cur.WriteByte(s[i])
		}
	}
	flush()
	return toks
}

// balancedParens returns the content between the parens at open, skipping
// quotes and SQL comments.
func balancedParens(text string, open int) (string, bool) {
	if open < 0 || open >= len(text) || text[open] != '(' {
		return "", false
	}
	depth := 0
	start := open + 1
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '\'', '"', '\x60':
			i = skipQuoted(text, i)
		case '-':
			if i+1 < len(text) && text[i+1] == '-' {
				if j := strings.IndexByte(text[i:], '\n'); j >= 0 {
					i += j
				} else {
					i = len(text)
				}
			}
		case '/':
			if i+1 < len(text) && text[i+1] == '*' {
				if j := strings.Index(text[i+2:], "*/"); j >= 0 {
					i += 2 + j + 1
				} else {
					i = len(text)
				}
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return text[start:i], true
			}
		}
	}
	return "", false
}

// matchingBrace returns the index of the brace that closes the one at open.
func matchingBrace(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// skipQuoted returns the index of the quote that closes the one at i.
func skipQuoted(text string, i int) int {
	q := text[i]
	for j := i + 1; j < len(text); j++ {
		if text[j] == '\\' {
			j++
			continue
		}
		if text[j] == q {
			if j+1 < len(text) && text[j+1] == q {
				j++
				continue
			}
			return j
		}
	}
	return len(text) - 1
}

// stripIdent removes SQL identifier quoting from a name.
func stripIdent(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\x60\"")
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	return strings.TrimSpace(s)
}

// validIdent reports whether s is a bare identifier.
func validIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// firstNonEmpty returns the first non-empty string.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
