package psh

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type ownershipLedger struct {
	Root  string            `json:"root"`
	Owned map[string]string `json:"owned"`
}

// installPath rejects symlinks in existing components, including the leaf.
func installPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty install or ledger path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// macOS exposes the system temporary directory through these aliases.
	if runtime.GOOS == "darwin" && (strings.HasPrefix(abs, "/var/") || strings.HasPrefix(abs, "/tmp/")) {
		abs = "/private" + abs
	}
	cur := filepath.VolumeName(abs) + string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(abs, cur), string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing symlink: %s", cur)
		}
		if cur != abs && !info.IsDir() {
			return "", fmt.Errorf("not a directory: %s", cur)
		}
	}
	return abs, nil
}

func readLedger(path, root string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular ledger file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var ledger ownershipLedger
	if err := json.Unmarshal(data, &ledger); err != nil || !filepath.IsAbs(ledger.Root) || ledger.Owned == nil {
		return nil, fmt.Errorf("invalid ownership ledger: %s", path)
	}
	if root != "" && root != ledger.Root {
		return nil, fmt.Errorf("ownership ledger belongs to a different target: %s", ledger.Root)
	}
	for name, digest := range ledger.Owned {
		if _, err := hex.DecodeString(digest); err != nil || len(digest) != 64 || !validName(name) {
			return nil, fmt.Errorf("invalid ownership entry: %q", name)
		}
	}
	return ledger.Owned, nil
}

// Owned returns recorded digests, not hashes of potentially edited copies.
func Owned(ledgerPath string) (map[string]string, error) {
	path, err := installPath(ledgerPath)
	if err != nil {
		return nil, err
	}
	return readLedger(path, "")
}

// Check absence separately: a directory missing its manifest is drift, not absent.
func copyStatus(path, digest string) string {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return "missing"
	}
	if digest == "" {
		return "unmanaged"
	}
	if b, err := ReadBundle(path); err != nil || b.Digest != digest {
		return "drift"
	}
	return "ok"
}

// InstallStatus returns "ok", "missing", or "drift" for each managed skill.
func InstallStatus(root, ledgerPath string) (map[string]string, error) {
	root, err := installPath(root)
	if err != nil {
		return nil, err
	}
	ledgerPath, err = installPath(ledgerPath)
	if err != nil {
		return nil, err
	}
	owned, err := readLedger(ledgerPath, root)
	if err != nil {
		return nil, err
	}
	for name, digest := range owned {
		owned[name] = copyStatus(filepath.Join(root, name), digest)
	}
	return owned, nil
}

type installChange struct {
	name, action string
	present      bool
}

// Apply reconciles the whole managed set only for prune. Incremental actions
// neither inspect nor change unrelated skills, including locally edited ones.
func Apply(root, ledgerPath string, desired map[string]Bundle, prune bool, remove string, dry bool) error {
	return applyWithGuard(root, ledgerPath, desired, prune, remove, dry, nil)
}

// Run project protection only after all ownership and drift checks have passed.
func applyWithGuard(root, ledgerPath string, desired map[string]Bundle, prune bool, remove string, dry bool, guard func(map[string]bool) error) error {
	root, err := installPath(root)
	if err != nil {
		return err
	}
	ledgerPath, err = installPath(ledgerPath)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, ledgerPath); err == nil && filepath.IsLocal(rel) {
		return errors.New("ownership ledger must be outside install root")
	}
	old, err := readLedger(ledgerPath, root)
	if err != nil {
		return err
	}
	next := maps.Clone(old)
	touched := make(map[string]bool)
	if prune {
		clear(next)
		for name := range old {
			touched[name] = true
		}
	}
	if remove != "" {
		if prune || len(desired) != 0 || !validName(remove) || old[remove] == "" {
			return fmt.Errorf("expected one PSH-managed skill to remove, got %q", remove)
		}
		touched[remove] = true
		delete(next, remove)
	}
	for name, b := range desired {
		digest := b.Hash()
		if !validName(name) || b.Name != name || len(b.Files["SKILL.md"]) == 0 || (b.Digest != "" && b.Digest != digest) {
			return fmt.Errorf("invalid or mismatched bundle %q", name)
		}
		next[name] = digest
		touched[name] = true
	}
	var changes []installChange
	for _, name := range slices.Sorted(maps.Keys(touched)) {
		path := filepath.Join(root, name)
		if next[name] != "" {
			if _, err := os.Lstat(path + ".md"); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("unmanaged flat skill conflict: %s.md", path)
			}
		}
		status := copyStatus(path, old[name])
		switch status {
		case "unmanaged":
			return fmt.Errorf("refusing to overwrite unmanaged skill: %s", path)
		case "drift":
			return fmt.Errorf("managed skill has drifted; back up local edits before retrying: %s", path)
		}
		action := "update"
		switch {
		case next[name] == "":
			action = "remove"
		case status == "missing":
			action = "install"
		case old[name] == next[name]:
			continue
		}
		changes = append(changes, installChange{name, action, status == "ok"})
	}
	if guard != nil {
		if err := guard(touched); err != nil {
			return err
		}
	}
	if len(changes) == 0 {
		fmt.Printf("No changes: %s\n", root)
		return nil
	}
	prefix := "Would "
	if !dry {
		if err := applyChanges(root, ledgerPath, old, next, changes, desired); err != nil {
			return err
		}
		prefix = ""
	}
	for _, c := range changes {
		fmt.Printf("%s%s %s\n", prefix, c.action, filepath.Join(root, c.name))
	}
	return nil
}

func applyChanges(root, ledgerPath string, old, next map[string]string, changes []installChange, desired map[string]Bundle) error {
	if err := os.MkdirAll(filepath.Dir(ledgerPath), 0700); err != nil {
		return err
	}
	// A sibling lock doubles as the staged ledger. Keep both kinds of staging
	// on their respective filesystems so publication only needs renames.
	lock := ledgerPath + ".lock"
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("lock ownership ledger: %w", err)
	}
	defer func() {
		if lock != "" {
			os.Remove(lock)
		}
	}()
	err = json.NewEncoder(f).Encode(ownershipLedger{root, next})
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	current, err := readLedger(ledgerPath, root)
	if err != nil || !maps.Equal(current, old) {
		return errors.New("ownership ledger changed; retry")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, ".psh-*")
	if err != nil {
		return err
	}
	keepBackups := false
	defer func() {
		if !keepBackups {
			os.RemoveAll(stage)
		}
	}()
	for _, c := range changes {
		if b, ok := desired[c.name]; ok {
			p := filepath.Join(stage, "new-"+c.name)
			if err := b.Write(p); err != nil {
				return fmt.Errorf("stage %s: %w", c.name, err)
			}
			if copyStatus(p, next[c.name]) != "ok" {
				return fmt.Errorf("failed to verify staged copy of %s", c.name)
			}
		}
	}
	// Each successful rename adds its inverse. Never discard backups if an
	// inverse fails; report the recovery directory to the caller instead.
	var undo [][2]string
	rename := func(from, to string) error {
		if _, err := os.Lstat(to); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("destination is no longer available: %s", to)
		}
		return os.Rename(from, to)
	}
	move := func(from, to string) error {
		if err := rename(from, to); err != nil {
			return err
		}
		undo = append(undo, [2]string{to, from})
		return nil
	}
	rollback := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			from, to := undo[i][0], undo[i][1]
			if err := rename(from, to); err != nil {
				cause = errors.Join(cause, fmt.Errorf("rollback failed; recover from %s: %w", stage, err))
				keepBackups = true
			}
		}
		return cause
	}
	for _, c := range changes {
		dest := filepath.Join(root, c.name)
		if c.present {
			backup := filepath.Join(stage, "old-"+c.name)
			if err := move(dest, backup); err != nil {
				return rollback(err)
			}
			if copyStatus(backup, old[c.name]) != "ok" {
				return rollback(fmt.Errorf("skill changed during installation: %s", dest))
			}
		}
		if next[c.name] != "" {
			if err := move(filepath.Join(stage, "new-"+c.name), dest); err != nil {
				return rollback(err)
			}
		}
	}
	if err := os.Rename(lock, ledgerPath); err != nil {
		return rollback(err)
	}
	lock = ""
	return nil
}
