package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDetectDocType(t *testing.T) {
	cases := map[string]string{
		"report.pdf":         "pdf",
		"photo.PNG":          "image",
		"pic.jpg":            "image",
		"anim.gif":           "image",
		"shot.webp":          "image",
		"notes.txt":          "text",
		"readme.md":          "text",
		"data.json":          "text",
		"archive.unknownext": "text",
		"noextension":        "text",
	}
	for name, want := range cases {
		if got := detectDocType(name); got != want {
			t.Errorf("detectDocType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSplitCSV(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a,b,c", []string{"a", "b", "c"}},
		{"a, b ,c", []string{"a", "b", "c"}},
		{"", nil},
		{"a", []string{"a"}},
		{"a,,b", []string{"a", "b"}},
	}
	for _, c := range cases {
		if got := splitCSV(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitCSV(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestParseScope(t *testing.T) {
	cases := []struct {
		in    string
		id    string
		roles []string
	}{
		{"", "", nil},
		{"default", "default", nil},
		{"default:admin,reader", "default", []string{"admin", "reader"}},
		{"a:b,c", "a", []string{"b", "c"}},
		// parseScope splits on the first ":" then the roles on ","; a third
		// ":" segment is not a role and is ignored.
		{"a:b:c", "a", []string{"b"}},
	}
	for _, c := range cases {
		got := parseScope(c.in)
		if got.ID != c.id {
			t.Errorf("parseScope(%q).ID = %q, want %q", c.in, got.ID, c.id)
		}
		if !reflect.DeepEqual(got.Roles, c.roles) {
			t.Errorf("parseScope(%q).Roles = %#v, want %#v", c.in, got.Roles, c.roles)
		}
	}
}

func TestFirstNonEmpty(t *testing.T) {
	cases := []struct {
		vals []string
		want string
	}{
		{[]string{"", "x", ""}, "x"},
		{[]string{"", "", ""}, ""},
		{[]string{"a", "b"}, "a"},
		{[]string{"  ", " spaced "}, "spaced"},
	}
	for _, c := range cases {
		if got := firstNonEmpty(c.vals...); got != c.want {
			t.Errorf("firstNonEmpty(%#v) = %q, want %q", c.vals, got, c.want)
		}
	}
}

func TestDefaultStorePath(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, ".ai-context", "ctxforge.db")
	if got := defaultStorePath(root); got != want {
		t.Fatalf("defaultStorePath(%q) = %q, want %q", root, got, want)
	}
}

func TestRandomSuffix(t *testing.T) {
	a := randomSuffix()
	b := randomSuffix()
	if a == "" || b == "" {
		t.Fatalf("randomSuffix returned an empty string: %q, %q", a, b)
	}
	if a == b {
		t.Fatalf("two randomSuffix calls returned the same value: %q", a)
	}
}

func TestEmitJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := emitJSON(&buf, map[string]string{"a": "b"}); err != nil {
		t.Fatalf("emitJSON: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("emitJSON wrote invalid JSON: %v\n%s", err, buf.String())
	}
	if got["a"] != "b" {
		t.Fatalf("emitJSON value = %#v", got)
	}
}

func TestQuestion(t *testing.T) {
	var out bytes.Buffer
	got, err := question(strings.NewReader("  hello world  \n"), &out, "Prompt: ")
	if err != nil {
		t.Fatalf("question: %v", err)
	}
	if got != "hello world" {
		t.Fatalf("question = %q, want %q", got, "hello world")
	}
	if !strings.Contains(out.String(), "Prompt: ") {
		t.Fatalf("prompt was not written to the output: %q", out.String())
	}

	// Input without a terminating newline ends before a response.
	if _, err := question(strings.NewReader("no newline"), &out, ""); err == nil {
		t.Fatal("question with no newline should error")
	}
	// Empty input errors before any response.
	if _, err := question(strings.NewReader(""), &out, ""); err == nil {
		t.Fatal("question with empty input should error")
	}
}

func TestWriteExclusiveMissingParent(t *testing.T) {
	var out, errout bytes.Buffer
	// A nonexistent parent directory is refused before anything is written.
	dest := filepath.Join(t.TempDir(), "missing", "file.json")
	if code := writeExclusive(dest, []byte("x"), &out, &errout); code != 1 {
		t.Fatalf("writeExclusive with a missing parent should be 1, got %d", code)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("writeExclusive created a file despite a missing parent: %v", err)
	}
}
