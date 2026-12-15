package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// RepairManaged must surface a MkdirAll failure when a tracked resource's
// parent directory is a dangling symlink: the leaf lookup reports "not exist",
// so it falls into the create path, and MkdirAll then fails.
func TestRepairManagedMkdirFailure(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	sub := filepath.Join(dir, "references")
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing-target"), sub); err != nil {
		t.Skip(err)
	}
	if _, err := RepairManaged(root, a, "project"); err == nil {
		t.Fatal("RepairManaged should fail when the resource directory cannot be created")
	}
}

// writeManifest must surface the write error when the manifest path is a
// directory rather than a file.
func TestWriteManifestWriteFailure(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if err := os.MkdirAll(manifestPath(root, a), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeManifest(root, a, Manifest{SchemaVersion: 2}); err == nil {
		t.Fatal("writeManifest must fail when the manifest path is a directory")
	}
}

// prepUninstallWithProc symlinks an intermediate component of the skill
// directory to a procfs directory and records a single tracked file whose path
// traverses that link. Lstat follows intermediate symlinks, so the leaf under
// /proc looks like a regular file while operations on it behave specially.
func prepUninstallWithProc(t *testing.T, link, name, hash string) (string, Adapter) {
	t.Helper()
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := skillDir(root, a)
	if err := os.Symlink(link, filepath.Join(dir, "x")); err != nil {
		t.Skip(err)
	}
	m, err := readManifest(root, a)
	if err != nil {
		t.Fatal(err)
	}
	m.Files = map[string]string{name: hash}
	if err := writeManifest(root, a, m); err != nil {
		t.Fatal(err)
	}
	return root, a
}

// UninstallManaged must surface an os.ReadFile error for a tracked path that is
// a regular file by metadata yet unreadable in practice.
func TestUninstallManagedReadFileFailure(t *testing.T) {
	info, err := os.Lstat("/proc/self/mem")
	if err != nil || !info.Mode().IsRegular() {
		t.Skip("/proc/self/mem is not a regular file in this environment")
	}
	if _, err := os.ReadFile("/proc/self/mem"); err == nil {
		t.Skip("/proc/self/mem is readable in this environment")
	}
	root, a := prepUninstallWithProc(t, "/proc/self", "x/mem", "unused")
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("UninstallManaged must surface a ReadFile error")
	}
}

// UninstallManaged must surface an os.Remove error when a tracked file verifies
// but cannot be unlinked (a procfs entry).
func TestUninstallManagedRemoveFailure(t *testing.T) {
	info, err := os.Lstat("/proc/version")
	if err != nil || !info.Mode().IsRegular() {
		t.Skip("/proc/version is not a regular file in this environment")
	}
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		t.Skip(err)
	}
	root, a := prepUninstallWithProc(t, "/proc", "x/version", hashBytes(data))
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("UninstallManaged must surface an os.Remove error")
	}
}

// RepairManaged must surface a create error when a missing resource directory
// resolves to procfs: MkdirAll sees an existing directory but the leaf file
// cannot be created there.
func TestRepairManagedCreateFailure(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(skillDir(root, a), "references")
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/proc", sub); err != nil {
		t.Skip(err)
	}
	if _, err := RepairManaged(root, a, "project"); err == nil {
		t.Fatal("RepairManaged must surface a create error for a resource file")
	}
}
