package psh

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// A short-lived index gives us a single atomic Git batch containing ONLY the
// selected manifests. Until the push succeeds neither HEAD nor the user's
// index is changed. A rejected/offline push needs no reset or retry queue:
// the next pass re-derives the pending work from the original files.
func pushEdits(c Context, s tracking, parent string, edits map[string][]byte) error {
	dir, err := os.MkdirTemp(c.state(), "watch-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	index := filepath.Join(dir, "index")
	run := func(data []byte, args ...string) (string, error) {
		out, err := gitInput(c.Root, index, data, args...)
		return strings.TrimSpace(out), err
	}
	if _, err = run(nil, "read-tree", parent); err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(edits))
	for _, name := range names {
		path := "skills/" + name + "/SKILL.md"
		mode, err := run(nil, "ls-files", "--stage", "--", path)
		if err != nil {
			return err
		}
		m, _, _ := strings.Cut(mode, " ")
		if m != "100644" && m != "100755" {
			return fmt.Errorf("expected tracked manifest for %s", name)
		}
		blob, err := run(edits[name], "hash-object", "-w", "--stdin")
		if err != nil {
			return err
		}
		if _, err = run(nil, "update-index", "--cacheinfo", m, blob, path); err != nil {
			return err
		}
	}
	tree, err := run(nil, "write-tree")
	if err != nil {
		return err
	}
	commit, err := run(nil, "commit-tree", tree, "-p", parent, "-m", "psh: sync "+strings.Join(names, ", "))
	if err != nil {
		return err
	}
	ref, err := checkDestination(c, s)
	if err != nil {
		return err
	}
	if _, err = git(c.Root, "push", "--no-follow-tags", "origin", commit+":"+ref); err != nil {
		return err
	}
	if _, err = git(c.Root, "merge", "--ff-only", commit); err != nil {
		return err
	}
	fmt.Println("Uploaded:", strings.Join(names, ", "))
	return nil
}

// All tracked sources are single manifests. Keep the source's layout and
// permissions, and verify the prior contents again just before replacing it.
func restoreManifest(l link, b Bundle) error {
	path := l.Source
	if filepath.Base(path) == b.Name {
		path = filepath.Join(path, "SKILL.md")
	}
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".psh-incoming-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b.Files["SKILL.md"])
	if err = errors.Join(err, f.Chmod(st.Mode().Perm()), f.Close()); err != nil {
		return err
	}
	if _, err := installPath(path); err != nil {
		return err
	}
	before, err := ReadBundle(path)
	if err != nil || before.Digest != l.Base {
		return errors.New("local edit during refresh; retry")
	}
	return os.Rename(f.Name(), path)
}

// Local ledger updates follow successful file changes. If interrupted, equal
// contents on the next pass finish acknowledging the same revision.
func acknowledge(c Context, name string, l link, digest string) error {
	if l.ManagedRoot == "" {
		return nil
	}
	root := filepath.Dir(l.Source)
	path := ledger(c, l.ManagedRoot)
	owned, err := readLedger(path, root)
	if err != nil {
		return err
	}
	if owned[name] == digest {
		return nil
	}
	if owned[name] != l.Base {
		return errors.New("installation ownership changed; review before relinking")
	}
	owned[name] = digest
	return writeJSON(path, ownershipLedger{root, owned})
}

func (l link) plan(c Context, name string, stable map[string]string) (Bundle, string, error) {
	p, err := loadProfile(c, l.Profile)
	if err != nil || !slices.Contains(p.Skills, name) {
		return Bundle{}, "", errors.New("no longer in saved profile")
	}
	local, err := l.local(name)
	if err != nil {
		return Bundle{}, "", err
	}
	remote, err := c.bundle(name)
	if err != nil {
		return Bundle{}, "", err
	}
	if err = single(name, remote); err != nil {
		return Bundle{}, "", err
	}
	if l.ManagedRoot != "" {
		root := filepath.Dir(l.Source)
		owned, err := readLedger(ledger(c, l.ManagedRoot), root)
		if err != nil || (owned[name] != l.Base && owned[name] != local.Digest) {
			return Bundle{}, "", errors.New("installation changed or removed; review before relinking")
		}
	}
	switch {
	case local.Digest == remote.Digest:
		return local, "equal", nil
	case local.Digest == l.Base:
		return remote, "download", nil
	case remote.Digest != l.Base:
		return Bundle{}, "", errors.New("conflict: local and remote both changed; review both copies")
	case stable != nil && stable[name] != local.Digest:
		return Bundle{}, "wait", nil
	default:
		return local, "upload", nil
	}
}

func reconcile(c Context, s *tracking, stable map[string]string, only string) (err error) {
	if _, err = checkDestination(c, *s); err != nil {
		return err
	}
	parent, err := refresh(c)
	if err != nil {
		return err
	}
	head, err := git(c.Root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != parent {
		return errors.New("unpublished local commits: review before pushing manually")
	}
	if err = clean(c); err != nil {
		return err
	}
	edits := map[string][]byte{}
	next := map[string]string{}
	report := func(name string, e error) {
		l := s.Links[name]
		l.Issue = e.Error()
		s.Links[name] = l
	}
	for _, name := range slices.Sorted(maps.Keys(s.Links)) {
		if only != "" && only != name {
			continue
		}
		l := s.Links[name]
		l.Issue = ""
		s.Links[name] = l
		b, action, e := l.plan(c, name, stable)
		if e != nil {
			report(name, e)
			continue
		}
		if only != "" && (action == "wait" || action == "download") {
			report(name, errors.New("source changed during notification; retry"))
			continue
		}
		switch action {
		case "wait":
			continue
		case "upload":
			edits[name] = b.Files["SKILL.md"]
			next[name] = b.Digest
			continue
		case "download":
			if e = restoreManifest(l, b); e != nil {
				report(name, e)
				continue
			}
			fmt.Println("Refreshed:", name)
		}
		if b.Digest != l.Base {
			next[name] = b.Digest
		}
	}
	if len(edits) > 0 {
		err = pushEdits(c, *s, parent, edits)
	}
	for name, digest := range next {
		if err != nil && edits[name] != nil {
			continue
		}
		l := s.Links[name]
		if e := acknowledge(c, name, l, digest); e != nil {
			report(name, e)
			continue
		}
		l.Base = digest
		s.Links[name] = l
	}
	return err
}

// Check local sources every 30 s. Two identical reads debounce multi-write
// saves. At rest, contact the remote only at startup and every five minutes.
type watcher struct {
	previous  map[string]string
	attempted map[string]string
	last      time.Time
}

// Only a newly stable edit needs an early fetch. Persistent conflicts and
// offline retries use the regular remote interval, not every local sample.
func (w *watcher) sample(links map[string]link, now time.Time) (map[string]string, bool) {
	current, stable := map[string]string{}, map[string]string{}
	due := w.last.IsZero() || now.Sub(w.last) >= 5*time.Minute
	for name, l := range links {
		b, err := l.local(name)
		if err != nil || b.Digest == l.Base {
			continue
		}
		current[name] = b.Digest
		if w.previous[name] == b.Digest {
			stable[name] = b.Digest
			if w.attempted[name] != b.Digest {
				due = true
			}
		}
	}
	w.previous, w.attempted = current, stable
	if due {
		w.last = now
	}
	return stable, due
}

func (w *watcher) pass(c Context, now time.Time, once bool) error {
	unlock, err := c.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	if len(s.Links) == 0 {
		if !once {
			*w = watcher{}
			return nil
		}
		return errors.New("no linked skills; select sources with psh track")
	}
	var stable map[string]string
	if !once {
		var due bool
		stable, due = w.sample(s.Links, now)
		if !due {
			return nil
		}
	}
	return syncLinks(c, &s, stable, "")
}

func syncLinks(c Context, s *tracking, stable map[string]string, only string) error {
	err := reconcile(c, s, stable, only)
	if only == "" {
		s.Incomplete = err != nil
		s.LastCheck = time.Now().Format(time.RFC3339)
	} else if err != nil {
		l := s.Links[only]
		l.Issue = "notification incomplete; review Git state and retry"
		s.Links[only] = l
	}
	if e := writeJSON(c.trackingPath(), s); e != nil {
		return errors.Join(err, e)
	}
	for name, l := range s.Links {
		if (only == "" || name == only) && l.Issue != "" {
			err = errors.Join(err, fmt.Errorf("%s: %s", name, l.Issue))
		}
	}
	return err
}

func Watch(c Context, once bool) error {
	if err := c.check(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var w watcher
	for {
		err := w.pass(c, time.Now(), once)
		if once {
			return err
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "psh watch:", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(30 * time.Second):
		}
	}
}
