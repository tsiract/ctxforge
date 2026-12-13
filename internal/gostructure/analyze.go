// Package gostructure extracts syntactic declarations and imports from Go source.
// It deliberately does not type-check, resolve imports, or infer runtime behavior.
package gostructure

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tsiract/ctxforge/internal/repository"
)

const maxSourceBytes = 4 << 20

type Evidence struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Line     int    `json:"line"`
	Analyzer string `json:"analyzer"`
}
type Symbol struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	Receiver       string   `json:"receiver,omitempty"`
	Package        string   `json:"package"`
	Classification string   `json:"classification"`
	Evidence       Evidence `json:"evidence"`
}
type Import struct {
	Path           string   `json:"path"`
	Alias          string   `json:"alias,omitempty"`
	Classification string   `json:"classification"`
	Evidence       Evidence `json:"evidence"`
}
type Issue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}
type Report struct {
	SchemaVersion int      `json:"schema_version"`
	Symbols       []Symbol `json:"symbols"`
	Imports       []Import `json:"imports"`
	Issues        []Issue  `json:"issues"`
	Limitations   []string `json:"limitations"`
}

// Analyze re-reads inventory Go files and verifies their content hash before parsing.
// Malformed or oversized files are reported as issues instead of partial declarations.
func Analyze(root string, inv repository.Inventory) (Report, error) {
	r := Report{SchemaVersion: 1, Symbols: []Symbol{}, Imports: []Import{}, Issues: []Issue{}, Limitations: []string{"Go syntax only; no type checking, call graph, build constraint evaluation, dependency resolution, or runtime behavior.", "Includes tests, generated files and files excluded by Go build constraints.", "Invalid or oversized files are listed as issues and contribute no declarations.", "Import paths and identifiers are source-derived and may themselves contain sensitive data."}}
	for _, file := range inv.Files {
		if file.Kind != "file" || !strings.HasSuffix(file.Path, ".go") {
			continue
		}
		// Paths originate in Scan, but reject unsafe input if this package is reused.
		p := filepath.FromSlash(file.Path)
		if filepath.IsAbs(p) || filepath.Clean(p) != p || p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) {
			return Report{}, fmt.Errorf("invalid inventory path")
		}
		path := filepath.Join(root, p)
		info, err := os.Lstat(path)
		if err != nil {
			return Report{}, fmt.Errorf("inspect Go file %q: %w", file.Path, err)
		}
		if !info.Mode().IsRegular() {
			return Report{}, fmt.Errorf("go file %q changed type", file.Path)
		}
		if info.Size() > maxSourceBytes {
			r.Issues = append(r.Issues, Issue{file.Path, "source exceeds 4 MiB limit"})
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			return Report{}, fmt.Errorf("open Go file %q: %w", file.Path, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(f, maxSourceBytes+1))
		closeErr := f.Close()
		if readErr != nil {
			return Report{}, fmt.Errorf("read Go file %q: %w", file.Path, readErr)
		}
		if closeErr != nil {
			return Report{}, closeErr
		}
		if len(data) > maxSourceBytes {
			r.Issues = append(r.Issues, Issue{file.Path, "source exceeds 4 MiB limit"})
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != file.SHA256 {
			return Report{}, fmt.Errorf("go file %q changed during analysis", file.Path)
		}
		fs := token.NewFileSet()
		tree, err := parser.ParseFile(fs, file.Path, data, parser.SkipObjectResolution)
		if err != nil {
			r.Issues = append(r.Issues, Issue{file.Path, "invalid Go syntax"})
			continue
		}
		evidence := func(pos token.Pos) Evidence { return Evidence{file.Path, file.SHA256, fs.Position(pos).Line, "go/ast"} }
		// Stable for distinct declarations in a file; an ordinal disambiguates duplicates.
		counts := map[string]int{}
		add := func(kind, name, receiver string, pos token.Pos) {
			key := file.Path + "\x00" + kind + "\x00" + receiver + "\x00" + name
			ordinal := counts[key]
			counts[key]++
			hash := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", key, ordinal)))
			r.Symbols = append(r.Symbols, Symbol{hex.EncodeToString(hash[:]), kind, name, receiver, tree.Name.Name, "observed", evidence(pos)})
		}
		for _, decl := range tree.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				receiver := ""
				kind := "function"
				if d.Recv != nil && len(d.Recv.List) > 0 {
					kind = "method"
					receiver = receiverName(d.Recv.List[0].Type)
				}
				add(kind, d.Name.Name, receiver, d.Pos())
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						add("type", s.Name.Name, "", s.Pos())
					case *ast.ValueSpec:
						kind := "variable"
						if d.Tok == token.CONST {
							kind = "constant"
						}
						for _, n := range s.Names {
							add(kind, n.Name, "", n.Pos())
						}
					case *ast.ImportSpec:
						value, err := strconv.Unquote(s.Path.Value)
						if err != nil || !safeImport(value) {
							r.Issues = append(r.Issues, Issue{file.Path, "unsafe or invalid import path omitted"})
							continue
						}
						alias := ""
						if s.Name != nil {
							alias = s.Name.Name
						}
						r.Imports = append(r.Imports, Import{value, alias, "observed", evidence(s.Pos())})
					}
				}
			}
		}
	}
	sort.Slice(r.Symbols, func(i, j int) bool {
		a, b := r.Symbols[i], r.Symbols[j]
		if a.Evidence.Path != b.Evidence.Path {
			return a.Evidence.Path < b.Evidence.Path
		}
		if a.Evidence.Line != b.Evidence.Line {
			return a.Evidence.Line < b.Evidence.Line
		}
		return a.ID < b.ID
	})
	return r, nil
}

func receiverName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.StarExpr:
		return "*" + receiverName(v.X)
	case *ast.IndexExpr:
		return receiverName(v.X)
	case *ast.IndexListExpr:
		return receiverName(v.X)
	case *ast.ParenExpr:
		return receiverName(v.X)
	}
	return ""
}

// ReceiverName renders a method receiver type as a stable string (for example
// "*Worker[T]"). It is exported so the RAG symbol index shares exactly the same
// receiver naming as the structure report instead of diverging.
func ReceiverName(e ast.Expr) string { return receiverName(e) }

// Do not surface URL credentials, control characters, or arbitrary string literals as imports.
func safeImport(s string) bool {
	if s == "" || len(s) > 512 || strings.HasPrefix(s, "/") || strings.Contains(s, "..") {
		return false
	}
	for _, c := range s {
		valid := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~/+", c)
		if !valid {
			return false
		}
	}
	return true
}
