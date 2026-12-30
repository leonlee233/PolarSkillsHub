package psh

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func installBundle(t *testing.T, name, body string) Bundle {
	t.Helper()
	dir := t.TempDir()
	manifest := "---\nname: " + name + "\ndescription: Fixture skill for installation.\n---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "resource.txt"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := ReadBundle(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func installPaths(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "skills"), filepath.Join(dir, "private", "state", "owned.json")
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected absence of %s, got %v", path, err)
	}
}

func assertOwned(t *testing.T, ledger string, want map[string]string) {
	t.Helper()
	got, err := Owned(ledger)
	if err != nil || got == nil || !maps.Equal(got, want) {
		t.Fatalf("Owned = %v, %v; want %v", got, err, want)
	}
}

func TestApplyManagedSet(t *testing.T) {
	root, ledger := installPaths(t)
	a := installBundle(t, "alpha", "first")
	b := installBundle(t, "bravo", "second")
	both := map[string]Bundle{a.Name: a, b.Name: b}
	assertOwned(t, ledger, nil)
	if err := Apply(root, ledger, both, true, "", true); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, root)
	assertMissing(t, filepath.Dir(ledger))
	if err := Apply(root, ledger, both, true, "", false); err != nil {
		t.Fatal(err)
	}
	assertOwned(t, ledger, map[string]string{a.Name: a.Digest, b.Name: b.Digest})
	if err := Apply(root+"-other", ledger, both, true, "", false); err == nil {
		t.Fatal("accepted ledger from a different root")
	}
	if err := os.RemoveAll(filepath.Join(root, a.Name)); err != nil {
		t.Fatal(err)
	}
	status, err := InstallStatus(root, ledger)
	if err != nil || !maps.Equal(status, map[string]string{a.Name: "missing", b.Name: "ok"}) {
		t.Fatalf("status: %v, %v", status, err)
	}
	if err := Apply(root, ledger, both, true, "", false); err != nil {
		t.Fatal(err)
	}
	if copyStatus(filepath.Join(root, a.Name), a.Digest) != "ok" {
		t.Fatal("missing skill was not restored")
	}
	a = installBundle(t, "alpha", "updated")
	if err := Apply(root, ledger, map[string]Bundle{a.Name: a}, false, "", false); err != nil {
		t.Fatal(err)
	}
	assertOwned(t, ledger, map[string]string{a.Name: a.Digest, b.Name: b.Digest})
	if err := Apply(root, ledger, map[string]Bundle{b.Name: b}, true, "", false); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, filepath.Join(root, a.Name))
	assertOwned(t, ledger, map[string]string{b.Name: b.Digest})
	if err := Apply(root, ledger, nil, false, b.Name, false); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, filepath.Join(root, b.Name))
	assertOwned(t, ledger, nil)
}

func TestApplyConflictsAreReadOnly(t *testing.T) {
	root, ledger := installPaths(t)
	a := installBundle(t, "alpha", "original")
	b := installBundle(t, "bravo", "hand edited")
	if err := Apply(root, ledger, map[string]Bundle{a.Name: a}, false, "", false); err != nil {
		t.Fatal(err)
	}
	if err := b.Write(filepath.Join(root, b.Name)); err != nil {
		t.Fatal(err)
	}
	if err := Apply(root, ledger, map[string]Bundle{b.Name: b}, true, "", false); err == nil || !strings.Contains(err.Error(), "unmanaged") {
		t.Fatalf("expected unmanaged conflict, got %v", err)
	}
	if err := Apply(root, ledger, nil, false, b.Name, false); err == nil {
		t.Fatal("allowed removal of unmanaged copy")
	}
	assertOwned(t, ledger, map[string]string{a.Name: a.Digest})
	if copyStatus(filepath.Join(root, a.Name), a.Digest) != "ok" || copyStatus(filepath.Join(root, b.Name), b.Digest) != "ok" {
		t.Fatal("preflight failure modified target")
	}
	if err := os.WriteFile(filepath.Join(root, a.Name, "resource.txt"), []byte("hand edited"), 0600); err != nil {
		t.Fatal(err)
	}
	status, err := InstallStatus(root, ledger)
	if err != nil || status[a.Name] != "drift" {
		t.Fatalf("status: %v, %v", status, err)
	}
	for _, dry := range []bool{true, false} {
		if err := Apply(root, ledger, map[string]Bundle{a.Name: a}, true, "", dry); err == nil {
			t.Fatal("allowed overwrite of drifted copy")
		}
		if err := Apply(root, ledger, nil, false, a.Name, dry); err == nil {
			t.Fatal("allowed removal of drifted copy")
		}
	}
	c := installBundle(t, "charlie", "separate")
	if err := Apply(root, ledger, map[string]Bundle{c.Name: c}, false, "", false); err != nil {
		t.Fatal(err)
	}
	assertOwned(t, ledger, map[string]string{a.Name: a.Digest, c.Name: c.Digest})
}

func TestApplySymlinks(t *testing.T) {
	root, ledger := installPaths(t)
	b := installBundle(t, "alpha", "original")
	set := map[string]Bundle{b.Name: b}
	outside := t.TempDir()
	if err := os.Symlink(outside, root); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	for _, pair := range [][2]string{{root, ledger}, {filepath.Join(root, "subdir"), ledger}, {ledger, filepath.Join(root, "ledger.json")}} {
		if err := Apply(pair[0], pair[1], set, true, "", false); err == nil {
			t.Fatal("accepted symlink")
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("changed symlink target: %v %v", entries, err)
	}
}

func TestApplyRollback(t *testing.T) {
	root, ledger := installPaths(t)
	a := installBundle(t, "alpha", "first")
	if err := Apply(root, ledger, map[string]Bundle{a.Name: a}, true, "", false); err != nil {
		t.Fatal(err)
	}
	updated := installBundle(t, "alpha", "updated")
	b := installBundle(t, "bravo", "local")
	// Simulate an unmanaged path appearing between preflight and publication.
	if err := b.Write(filepath.Join(root, b.Name)); err != nil {
		t.Fatal(err)
	}
	old := map[string]string{a.Name: a.Digest}
	next := map[string]string{a.Name: updated.Digest, b.Name: b.Digest}
	changes := []installChange{{a.Name, "update", true}, {b.Name, "install", false}}
	if err := applyChanges(root, ledger, old, next, changes, map[string]Bundle{a.Name: updated, b.Name: b}); err == nil {
		t.Fatal("expected publish collision")
	}
	assertOwned(t, ledger, old)
	assertMissing(t, ledger+".lock")
	if copyStatus(filepath.Join(root, a.Name), a.Digest) != "ok" || copyStatus(filepath.Join(root, b.Name), b.Digest) != "ok" {
		t.Fatal("rollback lost original or unmanaged copy")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatalf("staging residue: %v %v", entries, err)
	}
}
