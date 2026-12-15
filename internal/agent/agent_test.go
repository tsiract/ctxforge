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
			if err := os.WriteFile(path, []byte("user edits"), 0o600); err != nil {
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
	}{{"claude", "sonnet", "high", []string{"--model", "sonnet", "--effort", "high"}}, {"codex", "m", "medium", []string{"--model", "m", "-c", `model_reasoning_effort="medium"`}}, {"copilot", "m", "", []string{"--model", "m", "-p"}}, {"kiro", "m", "", []string{"chat", "--no-interactive", "--model", "m"}}}
	for _, tc := range tests {
		a, _ := Find(tc.name)
		args, err := Args(a, tc.model, tc.effort, "")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(args[:len(tc.prefix)], tc.prefix) || !strings.Contains(args[len(args)-1], "ctxforge-analyze") {
			t.Fatalf("%s: %#v", tc.name, args)
		}
	}
	a, _ := Find("copilot")
	if _, err := Args(a, "", "high", ""); err == nil {
		t.Fatal("unsupported effort accepted")
	}
	a, _ = Find("claude")
	if _, err := Args(a, "--danger", "", ""); err == nil {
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
	_ = os.WriteFile(SkillPath(root, a), []byte("my edits"), 0o600)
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
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "notes.md"), []byte("user"), 0o600)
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
	_ = os.WriteFile(path, []byte(`{"schema_version":1,"destination":"../../outside"}`), 0o600)
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("accepted tampered manifest")
	}
	s, err := InstallManaged(root, a, "project")
	if err != nil || s != "current (ownership not verified)" {
		t.Fatalf("%s %v", s, err)
	}
}

func TestReferenceFilesInstalledAndProtected(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	ref := filepath.Join(dir, "references", "07-blueprint-and-readiness.md")
	contents, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "without reading the original implementation") {
		t.Fatal("missing reconstruction reference")
	}
	if err = os.WriteFile(ref, []byte("my reference edits"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = Verify(root, a); err == nil {
		t.Fatal("modified reference accepted")
	}
	if err = ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("modified managed reference accepted")
	}
	if _, err = InstallManaged(root, a, "project"); err == nil {
		t.Fatal("overwrote modified reference")
	}
	got, _ := os.ReadFile(ref)
	if string(got) != "my reference edits" {
		t.Fatal("user edit lost")
	}
}

func TestMissingAndSymlinkedReferenceRejected(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := Install(root, a); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(filepath.Dir(SkillPath(root, a)), "references")
	path := filepath.Join(dir, "01-investigation-and-evidence.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("missing reference accepted")
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "target"), path); err != nil {
		t.Skip(err)
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("symlink reference accepted")
	}
}

func TestPreviousSingleFileSkillPreserved(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("kiro")
	path := SkillPath(root, a)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	old := []byte("previous skill, possibly edited")
	_ = os.WriteFile(path, old, 0o600)
	if _, err := Install(root, a); err == nil {
		t.Fatal("expected upgrade conflict")
	}
	got, _ := os.ReadFile(path)
	if !reflect.DeepEqual(old, got) {
		t.Fatal("previous skill overwritten")
	}
}

func TestUninstallManagedRemovesTrackedOnly(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	untracked := filepath.Join(dir, "user-notes.md")
	if err := os.WriteFile(untracked, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := UninstallManaged(root, a, "project")
	if err != nil || status != "uninstalled" {
		t.Fatalf("%s %v", status, err)
	}
	if _, err := os.Stat(SkillPath(root, a)); !os.IsNotExist(err) {
		t.Fatal("tracked skill file survived uninstall")
	}
	if b, err := os.ReadFile(untracked); err != nil || string(b) != "keep me" {
		t.Fatal("untracked user file not preserved")
	}
	if _, err := os.Stat(manifestPath(root, a)); !os.IsNotExist(err) {
		t.Fatal("manifest survived uninstall")
	}
}

func TestUninstallRefusesEditedFile(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(SkillPath(root, a), []byte("my edits"), 0o600)
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("uninstall removed an edited file")
	}
	if b, _ := os.ReadFile(SkillPath(root, a)); string(b) != "my edits" {
		t.Fatal("edited file lost")
	}
}

func TestUninstallRefusesUnmanaged(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := Install(root, a); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("uninstalled an unmanaged skill")
	}
	if _, err := os.Stat(SkillPath(root, a)); err != nil {
		t.Fatal("unmanaged skill removed")
	}
}

func TestRepairRestoresMissingFile(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	ref := filepath.Join(dir, "references", "01-investigation-and-evidence.md")
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}
	status, err := RepairManaged(root, a, "project")
	if err != nil || !strings.HasPrefix(status, "repaired 1") {
		t.Fatalf("%s %v", status, err)
	}
	if err := ValidateManaged(root, a, "project"); err != nil {
		t.Fatalf("repair did not restore a valid install: %v", err)
	}
}

func TestRepairPreservesEditsAndReports(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	ref := filepath.Join(dir, "references", "02-capabilities-and-workflows.md")
	if err := os.WriteFile(ref, []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := RepairManaged(root, a, "project")
	if err != nil || !strings.Contains(status, "preserved 1") {
		t.Fatalf("%s %v", status, err)
	}
	if b, _ := os.ReadFile(ref); string(b) != "edited" {
		t.Fatal("repair overwrote a user edit")
	}
}

func TestUpdateRefusesDirtyInstall(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("kiro")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(SkillPath(root, a), []byte("edited"), 0o600)
	if _, err := UpdateManaged(root, a, "project"); err == nil {
		t.Fatal("update overwrote local edits")
	}
}

func TestUpdateCleanInstallIsCurrent(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("kiro")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	status, err := UpdateManaged(root, a, "project")
	if err != nil || status != "current" {
		t.Fatalf("%s %v", status, err)
	}
	if err := ValidateManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
}

func TestScopeMismatchRejected(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallManaged(root, a, "user"); err == nil {
		t.Fatal("accepted mismatched scope")
	}
	if err := ValidateManaged(root, a, "project"); err != nil {
		t.Fatal("mismatched scope damaged the install")
	}
}
