package gostructure

import (
	"go/ast"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsiract/ctxforge/internal/repository"
)

func TestReceiverNameVariants(t *testing.T) {
	cases := []struct {
		name string
		e    ast.Expr
		want string
	}{
		{"ident", &ast.Ident{Name: "T"}, "T"},
		{"pointer", &ast.StarExpr{X: &ast.Ident{Name: "T"}}, "*T"},
		{"index", &ast.IndexExpr{X: &ast.Ident{Name: "T"}}, "T"},
		{"indexlist", &ast.IndexListExpr{X: &ast.Ident{Name: "T"}}, "T"},
		{"paren", &ast.ParenExpr{X: &ast.StarExpr{X: &ast.Ident{Name: "T"}}}, "*T"},
		{"unsupported", &ast.BasicLit{Value: "1"}, ""},
	}
	for _, c := range cases {
		if got := receiverName(c.e); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestSafeImportRejects(t *testing.T) {
	for _, s := range []string{"", "/abs/path", "a..b", "bad char", strings.Repeat("x", 513)} {
		if safeImport(s) {
			t.Errorf("safeImport(%q) = true, want false", s)
		}
	}
	if !safeImport("example.org/pkg") {
		t.Error("expected example.org/pkg to be safe")
	}
}

func TestAnalyzeSortsAcrossFiles(t *testing.T) {
	root := t.TempDir()
	// a.go declares two names on one line (same path and line) to exercise the
	// identifier tie-breaker; b.go adds a different path to exercise the path key.
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package p\n\nvar x, y int\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte("package p\n\nfunc Z() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inv, err := repository.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(root, inv)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Symbols) != 3 {
		t.Fatalf("symbols = %d, want 3", len(r.Symbols))
	}
	for i := 1; i < len(r.Symbols); i++ {
		a, b := r.Symbols[i-1], r.Symbols[i]
		if a.Evidence.Path > b.Evidence.Path {
			t.Fatalf("symbols not sorted by path: %v > %v", a.Evidence.Path, b.Evidence.Path)
		}
	}
}
