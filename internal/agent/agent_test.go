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

func TestManagedInstallAndConflict(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	status, err := Plan(root, a)
	if err != nil || status != "create" {
		t.Fatalf("%s %v", status, err)
	}
	if _, err = os.Stat(filepath.Join(root, ".cursor")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote files")
	}
	status, err = InstallManaged(root, a, "project")
	if err != nil || status != "installed" {
		t.Fatalf("%s %v", status, err)
	}
	if err = ValidateManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	status, err = InstallManaged(root, a, "project")
	if err != nil || status != "current (managed)" {
		t.Fatalf("%s %v", status, err)
	}
	os.WriteFile(SkillPath(root, a), []byte("my edits"), 0600)
	if _, err = InstallManaged(root, a, "project"); err == nil {
		t.Fatal("expected conflict")
	}
	b, _ := os.ReadFile(SkillPath(root, a))
	if string(b) != "my edits" {
		t.Fatal("lost edits")
	}
}
func TestExistingSkillNotAdopted(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := Install(root, a); err != nil {
		t.Fatal(err)
	}
	s, err := InstallManaged(root, a, "project")
	if err != nil || s != "current (ownership not verified)" {
		t.Fatalf("%s %v", s, err)
	}
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("adopted old file")
	}
}
func TestExistingSkillDirectoryNotModified(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	dir := filepath.Dir(SkillPath(root, a))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "notes.md"), []byte("user"), 0600)
	if _, err := Install(root, a); err == nil {
		t.Fatal("must not take over existing skill directory")
	}
	if _, err := os.Stat(SkillPath(root, a)); !os.IsNotExist(err) {
		t.Fatal("wrote into existing skill directory")
	}
}
func TestManagedManifestTampering(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("kiro")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	path := manifestPath(root, a)
	os.WriteFile(path, []byte(`{"schema_version":1,"destination":"../../outside"}`), 0600)
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("accepted tampered manifest")
	}
	s, err := InstallManaged(root, a, "project")
	if err != nil || s != "current (ownership not verified)" {
		t.Fatalf("%s %v", s, err)
	}
}
