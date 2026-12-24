package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAvailableReflectsPath(t *testing.T) {
	// With an empty PATH nothing with an executable can be found.
	t.Setenv("PATH", "")
	if got := Available(); len(got) != 0 {
		t.Fatalf("expected no available adapters with an empty PATH, got %d", len(got))
	}

	// The true branch: place a known CLI executable on PATH.
	var target Adapter
	for _, a := range All() {
		if a.Executable != "" {
			target = a
			break
		}
	}
	if target.Executable == "" {
		t.Skip("no adapter declares an executable")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, target.Executable), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	found := false
	for _, a := range Available() {
		if a.Name == target.Name {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s should be found on PATH", target.Name)
	}
}

func TestFindUnknown(t *testing.T) {
	if _, ok := Find("definitely-not-a-target"); ok {
		t.Fatal("expected Find to reject an unknown name")
	}
}

func TestArgsUnsupportedAndErrors(t *testing.T) {
	// An adapter with no executable cannot be launched.
	noCLI := Adapter{Name: "claude", Executable: ""}
	if _, err := Args(noCLI, "", ""); err == nil {
		t.Fatal("an adapter with no executable must not produce args")
	}

	// A name that is not in the registry hits the default branch.
	unknown := Adapter{Name: "definitely-not-a-tool", Executable: "x"}
	if _, err := Args(unknown, "", ""); err == nil {
		t.Fatal("an unknown launcher must produce an error")
	}

	// A tool with no documented headless prompt is rejected with a clear reason.
	zed, ok := Find("zed")
	if !ok {
		t.Fatal("expected zed in the registry")
	}
	if _, err := Args(zed, "", ""); err == nil {
		t.Fatal("zed must report that it has no headless prompt")
	}

	// Effort validation for each supported launcher.
	claude, _ := Find("claude")
	if _, err := Args(claude, "", "extreme"); err == nil {
		t.Fatal("claude should reject an unknown effort")
	}
	codex, _ := Find("codex")
	if _, err := Args(codex, "", "extreme"); err == nil {
		t.Fatal("codex should reject an unknown effort")
	}
	copilot, _ := Find("copilot")
	if _, err := Args(copilot, "m", "high"); err == nil {
		t.Fatal("copilot should reject an effort")
	}
	kiro, _ := Find("kiro")
	if _, err := Args(kiro, "", "high"); err == nil {
		t.Fatal("kiro should reject an effort")
	}
	// kiro without an effort still produces a launch with the chat subcommand.
	args, err := Args(kiro, "m", "")
	if err != nil || args[0] != "chat" {
		t.Fatalf("kiro args = %v, %v", args, err)
	}
}

func TestValidBundlePathAndSafeJoin(t *testing.T) {
	bad := []string{"", "a\\b", "a//b", "./a", "a/../b", "a/."}
	for _, name := range bad {
		if validBundlePath(name) {
			t.Errorf("validBundlePath(%q) = true, want false", name)
		}
	}
	if !validBundlePath("references/01.md") {
		t.Error("a normal relative path must be valid")
	}
	if _, err := safeJoin("/tmp/x", "../escape.md"); err == nil {
		t.Fatal("safeJoin must refuse traversal")
	}
	got, err := safeJoin("/tmp/x", "references/01.md")
	if err != nil || got != filepath.Join("/tmp/x", "references", "01.md") {
		t.Fatalf("safeJoin = %q, %v", got, err)
	}
}

func TestOneOf(t *testing.T) {
	if !oneOf("high", "low", "medium", "high") {
		t.Fatal("expected a match")
	}
	if oneOf("nope", "low", "high") {
		t.Fatal("expected no match")
	}
}

func TestReadManifestRejectsBadFiles(t *testing.T) {
	a, _ := Find("cursor")
	root := t.TempDir()
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	path := manifestPath(root, a)

	// Oversized manifest.
	big := make([]byte, 70000)
	for i := range big {
		big[i] = 'x'
	}
	if err := os.WriteFile(path, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(root, a); err == nil {
		t.Fatal("oversized manifest must be rejected")
	}

	// Invalid JSON.
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(root, a); err == nil {
		t.Fatal("invalid JSON manifest must be rejected")
	}

	// Bad timestamp.
	m := Manifest{SchemaVersion: 2, Target: a.Name, Scope: "project", Skill: "ctxforge-analyze", Destination: "SKILL.md", InstalledAt: "not-a-time"}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(root, a); err == nil {
		t.Fatal("a manifest with a bad timestamp must be rejected")
	}
}

func TestUpdateManagedRewritesStaleOwnership(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	// Drop one recorded hash so the manifest no longer matches the bundle while
	// the files on disk still verify. This exercises the update write path.
	m, err := readManifest(root, a)
	if err != nil {
		t.Fatal(err)
	}
	for k := range m.Files {
		delete(m.Files, k)
		break
	}
	if err := writeManifest(root, a, m); err != nil {
		t.Fatal(err)
	}
	status, err := UpdateManaged(root, a, "project")
	if err != nil || status != "updated" {
		t.Fatalf("UpdateManaged = %q, %v", status, err)
	}
	if err := ValidateManaged(root, a, "project"); err != nil {
		t.Fatalf("updated install should validate: %v", err)
	}
}

// A managed install that a newer bundle has not yet reached — the files on disk
// match the manifest, but both differ from the embedded bundle — must update
// rather than refuse, while a post-install edit still blocks it.
func TestUpdateManagedAcceptsAdvancedBundle(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("codex")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(root, a)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(SkillPath(root, a))
	ref := filepath.Join(dir, "references", "01-investigation-and-evidence.md")
	// Simulate a newer bundle: change the file and its recorded hash together so
	// the install stays internally consistent while trailing the embedded one.
	body := []byte("newer bundle content\n")
	if err := os.WriteFile(ref, body, 0o600); err != nil {
		t.Fatal(err)
	}
	m.Files["references/01-investigation-and-evidence.md"] = hashBytes(body)
	if err := writeManifest(root, a, m); err != nil {
		t.Fatal(err)
	}
	status, err := UpdateManaged(root, a, "project")
	if err != nil || status != "updated" {
		t.Fatalf("UpdateManaged = %q, %v", status, err)
	}
	if err := ValidateManaged(root, a, "project"); err != nil {
		t.Fatalf("updated install should validate: %v", err)
	}
	if got, _ := os.ReadFile(ref); string(got) == string(body) {
		t.Fatal("update did not restore the bundled file")
	}
}

func TestManagedScopeAndManifestErrors(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")

	// Unsupported scope for every managed entry point.
	if _, err := UpdateManaged(root, a, "bogus"); err == nil {
		t.Fatal("UpdateManaged should reject an unsupported scope")
	}
	if _, err := UninstallManaged(root, a, "bogus"); err == nil {
		t.Fatal("UninstallManaged should reject an unsupported scope")
	}
	if _, err := RepairManaged(root, a, "bogus"); err == nil {
		t.Fatal("RepairManaged should reject an unsupported scope")
	}
	if _, err := InstallManaged(root, a, "bogus"); err == nil {
		t.Fatal("InstallManaged should reject an unsupported scope")
	}

	// A missing manifest is an error, not a silent success.
	if _, err := UpdateManaged(root, a, "project"); err == nil {
		t.Fatal("UpdateManaged should fail without a manifest")
	}
	if _, err := RepairManaged(root, a, "project"); err == nil {
		t.Fatal("RepairManaged should fail without a manifest")
	}

	// Scope mismatch.
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateManaged(root, a, "user"); err == nil {
		t.Fatal("UpdateManaged should reject a scope mismatch")
	}
	if _, err := RepairManaged(root, a, "user"); err == nil {
		t.Fatal("RepairManaged should reject a scope mismatch")
	}
}

// A tampered manifest that names a path outside the skill directory must be
// refused by the traversal guard rather than acted on.
func TestManagedRefusesTraversalNames(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(root, a)
	if err != nil {
		t.Fatal(err)
	}
	m.Files = map[string]string{"../escape.md": "deadbeef"}
	if err := writeManifest(root, a, m); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("UninstallManaged must refuse a traversal name")
	}
	// RepairManaged filters through the bundle first, so an unknown name is
	// skipped rather than reaching the traversal guard.
	if _, err := RepairManaged(root, a, "project"); err != nil {
		t.Fatalf("RepairManaged should skip an unknown traversal name: %v", err)
	}
}

func TestInstallRejectsBadRoot(t *testing.T) {
	a, _ := Find("claude")
	if _, err := Install(filepath.Join(t.TempDir(), "absent"), a); err == nil {
		t.Fatal("Install should fail on a missing root")
	}
	if err := Verify(filepath.Join(t.TempDir(), "absent"), a); err == nil {
		t.Fatal("Verify should fail on a missing root")
	}
}

func TestRepairReportsCurrentWhenClean(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("kiro")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	status, err := RepairManaged(root, a, "project")
	if err != nil || status != "current" {
		t.Fatalf("RepairManaged on a clean install = %q, %v", status, err)
	}
}

func TestRepairSkipsUnknownRecordedFiles(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(root, a)
	if err != nil {
		t.Fatal(err)
	}
	// A recorded name that is not part of the current bundle is skipped.
	m.Files["references/removed.md"] = strings.Repeat("0", 64)
	if err := writeManifest(root, a, m); err != nil {
		t.Fatal(err)
	}
	if _, err := RepairManaged(root, a, "project"); err != nil {
		t.Fatalf("RepairManaged should skip an unknown recorded file: %v", err)
	}
}

func TestValidateManagedErrors(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	path := manifestPath(root, a)

	// Missing manifest.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("ValidateManaged should fail without a manifest")
	}

	// Oversized manifest.
	big := make([]byte, 70000)
	if err := os.WriteFile(path, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("ValidateManaged should reject an oversized manifest")
	}

	// Invalid JSON.
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("ValidateManaged should reject invalid JSON")
	}

	// Otherwise valid manifest with a bad timestamp.
	hashes, err := bundleHashes()
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{SchemaVersion: 2, Target: a.Name, Scope: "project", Skill: "ctxforge-analyze", Destination: "SKILL.md", Source: "bundled canonical skill", SHA256: hashes["SKILL.md"], Files: hashes, AdapterVersion: 2, InstalledAt: "not-a-time"}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManaged(root, a, "project"); err == nil {
		t.Fatal("ValidateManaged should reject a bad timestamp")
	}
}

func TestUninstallManagedEdges(t *testing.T) {
	// Missing manifest.
	a, _ := Find("claude")
	if _, err := UninstallManaged(t.TempDir(), a, "project"); err == nil {
		t.Fatal("UninstallManaged should fail without a manifest")
	}

	// A tracked file that was already removed is skipped.
	root := t.TempDir()
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(SkillPath(root, a)); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallManaged(root, a, "project"); err != nil {
		t.Fatalf("UninstallManaged should skip a missing tracked file: %v", err)
	}

	// A tracked path that is now a symlink is refused.
	root2 := t.TempDir()
	if _, err := InstallManaged(root2, a, "project"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(SkillPath(root2, a)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), SkillPath(root2, a)); err != nil {
		t.Skip(err)
	}
	if _, err := UninstallManaged(root2, a, "project"); err == nil {
		t.Fatal("UninstallManaged should refuse a non-regular tracked file")
	}
}

func TestRepairManagedRefusesNonRegular(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(SkillPath(root, a)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), SkillPath(root, a)); err != nil {
		t.Skip(err)
	}
	if _, err := RepairManaged(root, a, "project"); err == nil {
		t.Fatal("RepairManaged should refuse a non-regular tracked file")
	}
}

// A crafted adapter whose project directory lives under a missing parent makes
// the first mkdir fail; this exercises Install's create-error path and the
// InstallManaged path that reports an Install failure.
func TestInstallReportsMkdirFailure(t *testing.T) {
	root := t.TempDir()
	a := Adapter{Name: "nested", Directory: "a/b"}
	if _, err := Install(root, a); err == nil {
		t.Fatal("Install should fail when the intermediate directory is missing")
	}
	if _, err := InstallManaged(root, a, "project"); err == nil {
		t.Fatal("InstallManaged should surface an Install failure")
	}
}

func TestPlanRejectsNonDirectoryRoot(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, _ := Find("cursor")
	if _, err := Plan(file, a); err == nil {
		t.Fatal("Plan must reject a root that is not a directory")
	}
}

// A component path under an existing regular file yields a non-NotExist Lstat
// error, which Plan must return rather than treating as "create".
func TestPlanComponentTraversalError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Adapter{Name: "nested", Directory: "x/y"}
	if _, err := Plan(root, a); err == nil {
		t.Fatal("Plan must return the component lookup error")
	}
}

// Replacing a bundled resource directory with a regular file makes Verify fail
// on the intermediate component rather than on a leaf.
func TestVerifyRejectsResourceDirectoryAsFile(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := Install(root, a); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, a.Directory, "skills", "ctxforge-analyze", "references")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("Verify must reject a bundle directory replaced by a file")
	}
}

// A skill file whose bytes changed but whose length is unchanged must be
// detected by the content comparison, not the size check.
func TestVerifyRejectsChangedContent(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	if _, err := Install(root, a); err != nil {
		t.Fatal(err)
	}
	path := SkillPath(root, a)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("unexpected empty skill file")
	}
	data[0] ^= 0x20
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("Verify must detect changed content of equal size")
	}
}

// A manifest that does not describe this installation is rejected by
// readManifest.
func TestReadManifestRejectsWrongDescriptor(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	path := manifestPath(root, a)
	m := Manifest{SchemaVersion: 1, Target: a.Name, Scope: "project", Skill: "ctxforge-analyze", Destination: "SKILL.md", InstalledAt: "2020-01-01T00:00:00Z"}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readManifest(root, a); err == nil {
		t.Fatal("readManifest must reject a manifest that does not describe this install")
	}
}

// A tracked path whose parent is a regular file produces a non-NotExist lookup
// error that UninstallManaged must surface.
func TestUninstallManagedSurfacesLookupError(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, a.Directory, "skills", "ctxforge-analyze", "references")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallManaged(root, a, "project"); err == nil {
		t.Fatal("UninstallManaged must surface a lookup error for a tracked path")
	}
}

// RepairManaged must surface the same lookup error for a tracked path whose
// parent became a regular file.
func TestRepairManagedSurfacesLookupError(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("cursor")
	if _, err := InstallManaged(root, a, "project"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, a.Directory, "skills", "ctxforge-analyze", "references")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RepairManaged(root, a, "project"); err == nil {
		t.Fatal("RepairManaged must surface a lookup error for a tracked path")
	}
}

// removeEmptyTree tolerates a path that is not a directory.
func TestRemoveEmptyTreeToleratesNonDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	removeEmptyTree(file)
	if _, err := os.Stat(file); err != nil {
		t.Fatal("removeEmptyTree must not touch a non-directory")
	}
}

func TestVerifyRejectsFileComponent(t *testing.T) {
	root := t.TempDir()
	a, _ := Find("claude")
	// Make the "skills" component a regular file, not a directory.
	if err := os.MkdirAll(filepath.Join(root, a.Directory), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, a.Directory, "skills"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(root, a); err == nil {
		t.Fatal("Verify should reject a non-directory path component")
	}
}
