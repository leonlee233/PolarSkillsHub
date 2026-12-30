package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// All Git traffic stays on disk; no agent home or global Git identity is used.
func sandbox(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "DSH_HOME"} {
		t.Setenv(key, filepath.Join(dir, key))
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	for _, purpose := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+purpose+"_NAME", "Test")
		t.Setenv("GIT_"+purpose+"_EMAIL", "test@example.invalid")
	}
	t.Setenv("PSH_ROOT", filepath.Join(dir, "device A"))
	remote := filepath.Join(dir, "private.git")
	gitRun(t, dir, "init", "--bare", "-b", "main", remote)
	return remote
}
func gitRun(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return string(out)
}
func ok(t *testing.T, args ...string) {
	t.Helper()
	if err := run(args); err != nil {
		t.Fatalf("psh %v: %v", args, err)
	}
}
func fail(t *testing.T, args ...string) {
	t.Helper()
	if err := run(args); err == nil {
		t.Fatalf("psh %v unexpectedly succeeded", args)
	}
}
func write(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) string {
	t.Helper()
	v, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(v)
}
func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected no file at %s, got %v", path, err)
	}
}
func sample(name string) string {
	return "---\nname: " + name + "\ndescription: Review changes\n---\nCheck the diff.\n"
}

func TestTwoDevices(t *testing.T) {
	remote := sandbox(t)
	base := filepath.Dir(remote)
	a := os.Getenv("PSH_ROOT")
	b := filepath.Join(base, "device B")
	src := filepath.Join(base, "source")
	file := filepath.Join(src, "SKILL.md")
	write(t, file, sample("review"))
	write(t, filepath.Join(src, "docs", "notes.txt"), "hello")
	write(t, filepath.Join(src, "._SKILL.md"), "mac metadata")
	ok(t, "init", remote)
	fail(t, "init", remote)
	ok(t, "save", src, "--profile", "work", "--dry-run")
	absent(t, filepath.Join(a, "skills"))
	ok(t, "save", src, "--profile", "work")
	ok(t, "profile")
	ok(t, "status")
	ok(t, "list", "--profile", "work")
	ok(t, "search", "diff")
	ok(t, "show", "review")
	t.Setenv("PSH_ROOT", b)
	ok(t, "init", remote)
	project := filepath.Join(base, "project")
	gitRun(t, base, "init", project)
	target := filepath.Join(project, ".agents", "skills", "review")
	use := []string{"use", "work", "--agent", "codex", "--project", project}
	ok(t, append(use, "--dry-run")...)
	absent(t, target)
	absent(t, filepath.Join(b, ".git", "psh"))
	ok(t, use...)
	ok(t, use...)
	if read(t, filepath.Join(target, "SKILL.md")) != sample("review") || read(t, filepath.Join(target, "docs", "notes.txt")) != "hello" {
		t.Fatal("incomplete install")
	}
	if out := gitRun(t, project, "status", "--porcelain"); out != "" {
		t.Fatalf("project exposes private files: %s", out)
	}
	ok(t, "scan", "--project", project)
	ok(t, "status", "--agent", "codex", "--project", project)
	write(t, filepath.Join(b, ".git", "psh", "device", "review.md"), "Use local paths.")
	ok(t, "install", "review", "--agent", "dsh")
	local := filepath.Join(os.Getenv("DSH_HOME"), "skills", "review", "SKILL.md")
	if !strings.Contains(read(t, local), "local paths") || strings.Contains(read(t, filepath.Join(b, "skills", "review", "SKILL.md")), "local paths") {
		t.Fatal("device customization leaked")
	}
	fail(t, "save", filepath.Dir(local), "--update")
	t.Setenv("PSH_ROOT", a)
	write(t, file, sample("review")+"v2")
	fail(t, "save", src)
	ok(t, "save", src, "--update", "--profile", "work", "--local")
	ok(t, "push")
	t.Setenv("PSH_ROOT", b)
	ok(t, "sync")
	if strings.Contains(read(t, local), "v2") {
		t.Fatal("sync modified install")
	}
	ok(t, "use", "work", "--agent", "dsh")
	if !strings.Contains(read(t, local), "v2") {
		t.Fatal("not updated")
	}
	ok(t, "install", "review", "--agent", "claude")
	ok(t, "remove", "review", "--agent", "claude")
	write(t, local, "local edits")
	fail(t, "remove", "review", "--agent", "dsh")
	if read(t, local) != "local edits" {
		t.Fatal("lost edits")
	}
}

func TestDivergedAndDirty(t *testing.T) {
	remote := sandbox(t)
	a := os.Getenv("PSH_ROOT")
	b := a + "2"
	file := a + ".md"
	write(t, file, sample("demo"))
	ok(t, "init", remote)
	ok(t, "save", file)
	t.Setenv("PSH_ROOT", b)
	ok(t, "init", remote)
	ok(t, "profile", "other", "demo", "--local")
	fail(t, "profile", "accidental", "demo")
	absent(t, filepath.Join(b, "profiles", "accidental.yaml"))
	t.Setenv("PSH_ROOT", a)
	ok(t, "profile", "new", "demo")
	t.Setenv("PSH_ROOT", b)
	before := gitRun(t, b, "rev-parse", "HEAD")
	fail(t, "push")
	fail(t, "sync")
	if before != gitRun(t, b, "rev-parse", "HEAD") {
		t.Fatal("divergence overwrote local history")
	}
	write(t, filepath.Join(b, "unrelated"), "do not stage")
	fail(t, "profile", "bad", "demo")
	fail(t, "sync")
	absent(t, filepath.Join(b, "profiles", "bad.yaml"))
}

func TestReadmeExamples(t *testing.T) {
	remote := sandbox(t)
	ok(t, "init", remote)
	ok(t, "save", "../../examples/review-notes", "--profile", "work", "--dry-run")
	ok(t, "save", "../../examples/review-notes", "--profile", "work")
	ok(t, "save", "../../skills/manage-psh", "--profile", "tools")
	ok(t, "use", "work", "--agent", "dsh")
	ok(t, "use", "tools", "--agent", "dsh")
	absent(t, filepath.Join(os.Getenv("DSH_HOME"), "skills", "review-notes"))
	read(t, filepath.Join(os.Getenv("DSH_HOME"), "skills", "manage-psh", "SKILL.md"))
	fail(t, "status", "--root", "../..")
}

func TestProjectConflictAndIgnoredFiles(t *testing.T) {
	remote := sandbox(t)
	root := os.Getenv("PSH_ROOT")
	file := root + ".md"
	write(t, file, sample("demo"))
	ok(t, "init", remote)
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	write(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0700); err != nil {
		t.Fatal(err)
	}
	ok(t, "save", file)
	project := root + "-project"
	gitRun(t, filepath.Dir(root), "init", project)
	exclude := filepath.Join(project, ".git", "info", "exclude")
	write(t, exclude, "# local settings\n")
	write(t, filepath.Join(project, ".claude", "skills", "demo", "other.txt"), "user work")
	fail(t, "install", "demo", "--agent", "claude", "--project", project)
	if read(t, exclude) != "# local settings\n" {
		t.Fatal("conflict changed project exclusions")
	}
	write(t, filepath.Join(root, ".git", "info", "exclude"), "*.local\n")
	private := filepath.Join(root, "skills", "demo", "unsaved.local")
	write(t, private, "preserve")
	write(t, file, sample("demo")+"changed")
	fail(t, "save", file, "--update")
	if read(t, private) != "preserve" {
		t.Fatal("lost ignored file")
	}
}

func TestInvalidCLI(t *testing.T) {
	remote := sandbox(t)
	fail(t, "init", remote+"missing")
	absent(t, os.Getenv("PSH_ROOT"))
	fail(t, "init", "https://user:pass@example.invalid/repo")
	fail(t, "save", "path", "--dryrun")
	fail(t, "scan", "--agent", "none")
	fail(t, "push", "--dry-run")
	fail(t, "list", "--profile")
	fail(t, "profile", "only-name")
	fail(t, "unknown")
	ok(t, "help")
	ok(t, "version")
}
