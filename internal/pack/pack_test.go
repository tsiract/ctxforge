package pack

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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

func TestBuildPrefersManifestAndReadme(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "# Demo\n")
	write(t, root, "package.json", `{"name":"demo"}`)
	write(t, root, "src/deep/nested/file.ts", strings.Repeat("export const value = 1\n", 5))
	res, err := Build(root, Options{Budget: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("expected three selected files, got %+v", res.Files)
	}
	if res.Files[0].Path != "README.md" {
		t.Fatalf("expected README.md first, got %s", res.Files[0].Path)
	}
	if res.Estimate <= 0 {
		t.Fatalf("expected a token estimate, got %d", res.Estimate)
	}
}

func TestBudgetOmitsFilesAndSaysSo(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "# Demo\n")
	write(t, root, "big.txt", strings.Repeat("a", 20000))
	res, err := Build(root, Options{Budget: 4000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Omitted) == 0 {
		t.Fatal("expected at least one omitted file")
	}
	if res.Bytes > 4000 {
		t.Fatalf("budget exceeded: %d", res.Bytes)
	}
	var buf bytes.Buffer
	if err = Write(&buf, root, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Not selected") {
		t.Fatal("expected an omitted-file section")
	}
	if !strings.Contains(buf.String(), "not a list of important code") {
		t.Fatal("expected the heuristic disclaimer")
	}
}

func TestQueryRanksMatchingEntryPoint(t *testing.T) {
	root := t.TempDir()
	write(t, root, "billing/invoice.go", "package billing\n\nfunc SendInvoice() {}\n")
	write(t, root, "ui/theme.css", ".button { color: red }\n")
	res, err := Build(root, Options{Budget: 100000, Query: "send invoice"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) == 0 || res.Files[0].Path != "billing/invoice.go" {
		t.Fatalf("expected the invoice file first, got %+v", res.Files)
	}
	if res.Files[0].Why != "query match" {
		t.Fatalf("expected a query reason, got %q", res.Files[0].Why)
	}
}
