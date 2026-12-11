package agent

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInstallAllAndPreserve(t *testing.T) {
	for _, a := range All() {
		t.Run(a.Name, func(t *testing.T) {
			root := t.TempDir()
			created, err := Install(root, a)
			if err != nil || !created {
				t.Fatalf("%v %v", created, err)
			}
			created, err = Install(root, a)
			if err != nil || created {
				t.Fatalf("%v %v", created, err)
			}
			path := SkillPath(root, a)
			if err := os.WriteFile(path, []byte("user edits"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = Install(root, a); err == nil {
				t.Fatal("must refuse overwrite")
			}
			b, _ := os.ReadFile(path)
			if string(b) != "user edits" {
				t.Fatal("lost edits")
			}
			if err = Verify(root, a); err == nil {
				t.Fatal("must reject edited skill")
			}
		})
	}
}
func TestSymlinkBlocked(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, a.Directory)); err != nil {
		t.Skip(err)
	}
	if _, err := Install(root, a); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("verified symlink")
	}
}
func TestArguments(t *testing.T) {
	tests := []struct {
		name, model, effort string
		prefix              []string
	}{{"claude", "sonnet", "high", []string{"--model", "sonnet", "--effort", "high"}}, {"codex", "m", "medium", []string{"--model", "m", "-c", `model_reasoning_effort="medium"`}}, {"copilot", "m", "", []string{"--model", "m", "-i"}}, {"kiro", "m", "", []string{"chat", "--model", "m"}}}
	for _, tc := range tests {
		a, _ := Find(tc.name)
		args, err := Args(a, tc.model, tc.effort)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(args[:len(tc.prefix)], tc.prefix) || !strings.Contains(args[len(args)-1], "ctxforge-analyze") {
			t.Fatalf("%s: %#v", tc.name, args)
		}
	}
	a, _ := Find("copilot")
	if _, err := Args(a, "", "high"); err == nil {
		t.Fatal("unsupported effort accepted")
	}
	a, _ = Find("claude")
	if _, err := Args(a, "--danger", ""); err == nil {
		t.Fatal("option injection accepted")
	}
}
