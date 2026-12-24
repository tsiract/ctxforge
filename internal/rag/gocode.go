package rag

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"github.com/tsiract/ctxforge/internal/gostructure"
)

// GoSymbol is one indexed Go declaration together with the source text it
// spans. It preserves the package, kind, receiver, symbol name, file path and
// line range so a retrieved chunk can be cited and traced back to a file.
type GoSymbol struct {
	Kind      string
	Name      string
	Receiver  string
	Package   string
	Path      string
	StartLine int
	EndLine   int
	Content   string
	Imports   []string
}

// Metadata renders the symbol as chunk metadata, which is denormalized onto
// the chunk row so retrieval can read it without a join. Values are short.
func (s GoSymbol) Metadata() map[string]string {
	m := map[string]string{
		"language":    "go",
		"symbol":      s.Name,
		"symbol_kind": s.Kind,
		"package":     s.Package,
		"start_line":  strconv.Itoa(s.StartLine),
		"end_line":    strconv.Itoa(s.EndLine),
	}
	if s.Receiver != "" {
		m["receiver"] = s.Receiver
	}
	if s.Path != "" {
		m["path"] = s.Path
	}
	if len(s.Imports) > 0 {
		m["imports"] = strings.Join(s.Imports, ",")
	}
	return m
}

// GoSymbols parses Go source and returns one GoSymbol per top-level
// declaration: functions, methods, types, interfaces, constants and variables.
// Each symbol carries its full source text and line range, and the file's
// imports are attached so a symbol is indexed with its dependencies.
//
// It uses the standard library parser only: no type checking, import
// resolution, call graph, cgo or project code execution. A file that does not
// parse returns an error so the caller can fall back to text chunking rather
// than index a partial or invented structure.
func GoSymbols(path, src string) ([]GoSymbol, error) {
	fs := token.NewFileSet()
	tree, err := parser.ParseFile(fs, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(src, "\n")
	imports := importPaths(tree)
	pkg := tree.Name.Name
	var out []GoSymbol
	add := func(kind, name, receiver string, node ast.Node) {
		start := fs.Position(node.Pos()).Line
		end := fs.Position(node.End()).Line
		out = append(out, GoSymbol{
			Kind:      kind,
			Name:      name,
			Receiver:  receiver,
			Package:   pkg,
			Path:      path,
			StartLine: start,
			EndLine:   end,
			Content:   sliceLines(lines, start, end),
			Imports:   imports,
		})
	}
	for _, decl := range tree.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			kind, receiver := "function", ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind, receiver = "method", gostructure.ReceiverName(d.Recv.List[0].Type)
			}
			add(kind, d.Name.Name, receiver, d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					kind := "type"
					if _, ok := s.Type.(*ast.InterfaceType); ok {
						kind = "interface"
					}
					add(kind, s.Name.Name, "", s)
				case *ast.ValueSpec:
					kind := "variable"
					if d.Tok == token.CONST {
						kind = "constant"
					}
					for _, n := range s.Names {
						add(kind, n.Name, "", s)
					}
				}
			}
		}
	}
	return out, nil
}

// importPaths returns the file's imported paths, so a symbol can be indexed
// with the dependencies declared alongside it.
func importPaths(tree *ast.File) []string {
	var out []string
	for _, imp := range tree.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p != "" {
			out = append(out, p)
		}
	}
	return out
}

// sliceLines returns lines [start, end] (1-based, inclusive) of the source,
// clamped to the available lines. It reads from the text the caller supplied
// so the stored chunk matches the file byte for byte.
func sliceLines(lines []string, start, end int) string {
	if start < 1 {
		start = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start > len(lines) || start > end {
		return ""
	}
	return strings.Join(lines[start-1:end], "\n")
}
