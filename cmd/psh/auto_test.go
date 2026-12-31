package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstTrialStatus(t *testing.T) {
	remote := sandbox(t)
	path := filepath.Join(autoDevice(t, remote, "trial device"), "review.md")
	write(t, path, sample("review"))
	check := func(args []string, want ...string) {
		t.Helper()
		f, err := os.CreateTemp(t.TempDir(), "stdout")
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stdout
		os.Stdout = f
		defer func() { os.Stdout = old; f.Close() }()
		ok(t, args...)
		out := read(t, f.Name())
		for _, text := range want {
			if !strings.Contains(out, text) {
				t.Fatalf("psh %v: expected %q in %q", args, text, out)
			}
		}
	}
	check([]string{"version"}, "psh 0.1.0-alpha.2-dev")
	check([]string{"notify", "--help"}, "psh notify PATH")
	ok(t, "init", remote)
	status := []string{"status", "--agent", "dsh"}
	check(status, "Tracking: 0 linked | Candidates: 0", "Managed installations: 0")
	check([]string{"notify", path}, "Candidate only: review", "Not uploaded", "psh status")
	check([]string{"untrack", "review", "--dry-run"}, "Dismiss local candidate", "Preview only")
	check(status, "Candidate: review", "psh save PATH --profile NAME --dry-run", "psh untrack SKILL")
	if gitRun(t, remote, "for-each-ref") != "" {
		t.Fatal("candidate should not create a remote ref")
	}
	ok(t, "save", path, "--profile", "work")
	ok(t, "track", "review", "--agent", "dsh", "--profile", "work", "--dry-run")
	check(status, "Tracking: 0 linked | Candidates: 1 (local only)", "Saving does not link", "psh track SKILL --agent AGENT --profile NAME --dry-run")
	ok(t, "track", "review", "--agent", "dsh", "--profile", "work")
	check(status, "Tracking: 1 linked | Candidates: 0", "Linked: review [profile: work] unchanged locally", "does not start a watcher")
	write(t, path, sample("review")+"revision")
	check(status, "Linked: review [profile: work] local edit")
	if gitRun(t, remote, "show", "main:skills/review/SKILL.md") != sample("review") {
		t.Fatal("status published a local edit")
	}
	ok(t, "watch", "--once")
	check(status, "Last full check:", "unchanged locally")
}

func TestNotifyOnlyWrittenSkill(t *testing.T) {
	remote := sandbox(t)
	skills := autoDevice(t, remote, "home")
	root := os.Getenv("PSH_ROOT")
	state := filepath.Join(root, ".git", "psh", "tracking.json")
	path := filepath.Join(skills, "review.md")
	other := filepath.Join(skills, "other.md")
	write(t, path, sample("review"))
	write(t, other, sample("other"))
	ok(t, "init", remote)
	ok(t, "notify", path, "--dry-run")
	absent(t, state)
	ok(t, "notify", path)
	ok(t, "status")
	var s struct{ Candidates map[string]string }
	if err := json.Unmarshal([]byte(read(t, state)), &s); err != nil || filepath.Base(s.Candidates["review"]) != "review.md" || strings.Contains(read(t, state), "Check the diff") {
		t.Fatal("expected local candidate metadata only")
	}
	if gitRun(t, remote, "for-each-ref") != "" {
		t.Fatal("candidate created a remote ref")
	}
	ok(t, "untrack", "review")
	ok(t, "notify", path)
	for _, p := range []string{path, other} {
		ok(t, "save", p, "--profile", "work")
	}
	ok(t, "track", "--profile", "work", "--agent", "dsh")
	if strings.Contains(read(t, state), "Candidates") {
		t.Fatal("link did not clear candidate")
	}
	write(t, other, sample("other")+"unrelated draft")
	write(t, path, sample("review")+"finished")
	wrong := filepath.Join(filepath.Dir(remote), "review.md")
	write(t, wrong, sample("review")+"wrong location")
	head := func() string { return gitRun(t, remote, "rev-parse", "main") }
	before := head()
	t.Run("post-write content guard", func(t *testing.T) {
		t.Setenv("PSH_NOTIFY_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(sample("review")))))
		fail(t, "notify", path)
		t.Setenv("PSH_NOTIFY_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(read(t, path)))))
		ok(t, "notify", path, "--dry-run")
	})
	fail(t, "notify", wrong)
	ok(t, "notify", path, "--dry-run")
	if head() != before {
		t.Fatal("wrong path or preview published data")
	}
	ok(t, "notify", path)
	if gitRun(t, remote, "show", "main:skills/review/SKILL.md") != read(t, path) || gitRun(t, remote, "show", "main:skills/other/SKILL.md") != sample("other") {
		t.Fatal("notification did not publish exactly the requested edit")
	}
	before = head()
	ok(t, "notify", path)
	if head() != before {
		t.Fatal("duplicate notification pushed again")
	}
	for _, text := range []string{"<!-- psh:device-local -->", "token: synthetic-example-123456"} {
		write(t, path, sample("review")+text)
		fail(t, "notify", path)
	}
	write(t, path, sample("review")+"another revision")
	gitRun(t, root, "remote", "set-url", "--push", "origin", filepath.Join(filepath.Dir(remote), "different.git"))
	fail(t, "notify", path)
	fail(t, "watch", "--once")
	gitRun(t, root, "remote", "set-url", "--push", "origin", remote)
	if head() != before {
		t.Fatal("destination mismatch should block sync")
	}
	ok(t, "notify", path)
	var fullCheck struct{ Incomplete bool }
	if err := json.Unmarshal([]byte(read(t, state)), &fullCheck); err != nil || !fullCheck.Incomplete {
		t.Fatal("one notification cleared a failed full check")
	}
	before = head()
	write(t, path, sample("review")+"pending edit")
	ok(t, "save", other, "--profile", "work", "--update", "--local")
	fail(t, "notify", path)
	if head() != before {
		t.Fatal("notification published ineligible or pending work")
	}
}

func TestNotifyManagedCopy(t *testing.T) {
	remote := sandbox(t)
	a := filepath.Join(autoDevice(t, remote, "first"), "review.md")
	write(t, a, sample("review"))
	ok(t, "init", remote)
	ok(t, "save", a, "--profile", "work")
	ok(t, "track", "review", "--agent", "dsh", "--profile", "work")
	b := filepath.Join(autoDevice(t, remote, "second"), "review", "SKILL.md")
	ok(t, "init", remote)
	ok(t, "install", "review", "--agent", "dsh")
	ok(t, "track", "review", "--agent", "dsh", "--profile", "work")
	write(t, b, sample("review")+"managed edit")
	ok(t, "notify", b)
	ok(t, "install", "review", "--agent", "dsh") // ledger must acknowledge the edit
	autoDevice(t, remote, "first")
	write(t, a, sample("review")+"different edit")
	fail(t, "notify", a)
	if !strings.Contains(read(t, a), "different edit") || gitRun(t, remote, "show", "main:skills/review/SKILL.md") != read(t, b) {
		t.Fatal("conflict overwrote one side")
	}
	write(t, a, read(t, b))
	ok(t, "watch", "--once")
	write(t, a, read(t, a)+" reviewed")
	ok(t, "notify", a)
	autoDevice(t, remote, "second")
	ok(t, "watch", "--once")
	if read(t, b) != read(t, a) {
		t.Fatal("remote update missing from managed directory")
	}
	write(t, filepath.Join(filepath.Dir(b), "draft.txt"), "local attachment")
	fail(t, "notify", b)
	fail(t, "watch", "--once")
	if gitRun(t, remote, "ls-tree", "main", "--", "skills/review/draft.txt") != "" {
		t.Fatal("attachment published")
	}
}

// Switching devices between run calls exercises persistence independently of
// the in-memory state of a long-running watcher. sandbox isolates Git itself.
func autoDevice(t *testing.T, remote, name string) string {
	t.Helper()
	home := filepath.Join(filepath.Dir(remote), name)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	t.Setenv("PSH_ROOT", filepath.Join(home, ".psh", "library"))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	return filepath.Join(home, ".dsh", "skills")
}

func TestAutoWatchAcrossDevices(t *testing.T) {
	remote := sandbox(t)
	a := filepath.Join(autoDevice(t, remote, "device A"), "review.md")
	original := sample("review")
	write(t, a, original)
	ok(t, "init", remote)
	ok(t, "save", a, "--profile", "dsh")
	ok(t, "track", "--profile", "dsh", "--agent", "dsh")
	// A profile is a selection at registration time, not permanent consent
	// to automatically publish edits to skills added to that profile later.
	late := filepath.Join(filepath.Dir(a), "later.md")
	write(t, late, sample("later"))
	ok(t, "save", late, "--profile", "dsh")
	write(t, late, sample("later")+"keep local")

	// Each device starts with the same saved skill in its own DSH directory.
	b := filepath.Join(autoDevice(t, remote, "device B"), "review.md")
	ok(t, "init", remote)
	write(t, b, original)
	ok(t, "track", "--profile", "dsh", "--agent", "dsh", "review")
	head := func() string { return gitRun(t, remote, "rev-parse", "main") }
	published := func() string { return gitRun(t, remote, "show", "main:skills/review/SKILL.md") }

	autoDevice(t, remote, "device A")
	v2 := original + "From A.\n"
	write(t, a, v2)
	ok(t, "watch", "--once")
	if published() != v2 || read(t, b) != original {
		t.Fatal("A's edit should reach Git, but B has not reconciled yet")
	}
	if gitRun(t, remote, "show", "main:skills/later/SKILL.md") != sample("later") {
		t.Fatal("profile additions unexpectedly expanded the tracking selection")
	}
	before := head()
	autoDevice(t, remote, "device B")
	ok(t, "watch", "--once")
	ok(t, "watch", "--once")
	if read(t, b) != v2 || head() != before {
		t.Fatal("B must refresh its original file without echoing an update back to Git")
	}
	absent(t, filepath.Join(filepath.Dir(b), "review"))

	// The restored revision is now the common base. A and B edit independently.
	localA, localB := v2+"A's draft.\n", v2+"B's draft.\n"
	write(t, a, localA)
	write(t, b, localB)
	ok(t, "watch", "--once")
	before = head()
	autoDevice(t, remote, "device A")
	for i := 0; i < 2; i++ {
		fail(t, "watch", "--once")
		if read(t, a) != localA || published() != localB || head() != before {
			t.Fatal("a conflict must preserve both versions, including on retry")
		}
	}
}

func TestAutoTrackScopeAndUntrack(t *testing.T) {
	remote := sandbox(t)
	skills := autoDevice(t, remote, "home")
	bundle := filepath.Join(skills, "review")
	manifest := filepath.Join(bundle, "SKILL.md")
	other := filepath.Join(skills, "other.md")
	write(t, manifest, sample("review"))
	write(t, other, sample("other"))
	ok(t, "init", remote)
	ok(t, "save", bundle, "--profile", "dsh")
	ok(t, "save", other, "--profile", "dsh")
	write(t, manifest, sample("review")+"not saved yet")
	fail(t, "track", "--profile", "dsh", "--agent", "dsh", "review")
	if read(t, manifest) != sample("review")+"not saved yet" {
		t.Fatal("first-time registration overwrote an unsaved edit")
	}
	write(t, manifest, sample("review"))
	ok(t, "track", "--profile", "dsh", "--agent", "dsh", "review")
	ok(t, "track", "--profile", "dsh", "--agent", "dsh", "other", "--dry-run")
	if read(t, manifest) != sample("review") || read(t, other) != sample("other") {
		t.Fatal("preview altered the source files")
	}
	v2 := sample("review") + "second"
	write(t, manifest, v2)
	write(t, other, sample("other")+"private change")
	write(t, filepath.Join(skills, "new.md"), sample("new"))
	gitRun(t, os.Getenv("PSH_ROOT"), "branch", "local-only")
	ok(t, "watch", "--once")
	if gitRun(t, remote, "show", "main:skills/review/SKILL.md") != v2 {
		t.Fatal("a directory skill edit was missed")
	}
	if gitRun(t, remote, "show", "main:skills/other/SKILL.md") != sample("other") ||
		gitRun(t, remote, "ls-tree", "main", "--", "skills/new") != "" {
		t.Fatal("watch published an unselected or newly discovered skill")
	}
	if branches := strings.TrimSpace(gitRun(t, remote, "for-each-ref", "--format=%(refname)", "refs/heads")); branches != "refs/heads/main" {
		t.Fatalf("unexpected remote branches: %s", branches)
	}

	// Keep another link active so the watcher still has work after untracking.
	write(t, other, sample("other"))
	ok(t, "track", "--profile", "dsh", "--agent", "dsh", "other")
	ok(t, "untrack", "review")
	if read(t, manifest) != v2 {
		t.Fatal("untrack changed the original bundle")
	}
	write(t, manifest, v2+"local only")
	write(t, other, sample("other")+"selected change")
	ok(t, "watch", "--once")
	if gitRun(t, remote, "show", "main:skills/review/SKILL.md") != v2 || read(t, manifest) != v2+"local only" ||
		gitRun(t, remote, "show", "main:skills/other/SKILL.md") != sample("other")+"selected change" {
		t.Fatal("untracking must disconnect only the named source and retain its snapshot")
	}
}
