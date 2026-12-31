// Package psh manages a local Git library independently from agent installations.
package psh

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

var Version = "0.1.0-alpha.2-dev"

// Root is always the library checkout, not an agent's skills directory.
type Context struct {
	Root, Profile, Agent, Project string
	DryRun, Local, Update         bool
}

func (c Context) state() string { return filepath.Join(c.Root, ".git", "psh") }

func (c Context) check() error {
	for _, name := range []string{"", ".git", "skills", "profiles"} {
		path := filepath.Join(c.Root, name)
		st, err := os.Lstat(path)
		if os.IsNotExist(err) && (name == "skills" || name == "profiles") {
			continue
		}
		if err != nil || !st.IsDir() {
			return fmt.Errorf("expected a library directory at %s; run psh init first", path)
		}
	}
	marker, err := git(c.Root, "config", "--local", "--get", "psh.format")
	if err != nil || strings.TrimSpace(marker) != "1" {
		return errors.New("not a PSH checkout; use psh init with a dedicated remote")
	}
	return nil
}

// Lock one library across Git and destination changes, including concurrent agent calls.
func (c Context) Lock() (func(), error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	path := filepath.Join(c.Root, ".git", "psh.lock")
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, fmt.Errorf("cannot lock library (check for an active psh process): %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
}

func (c Context) bundle(name string) (Bundle, error) {
	if !validName(name) {
		return Bundle{}, fmt.Errorf("invalid skill name %q", name)
	}
	b, err := ReadBundle(filepath.Join(c.Root, "skills", name))
	if err != nil {
		return b, err
	}
	if b.Name != name {
		return b, fmt.Errorf("expected skill %s, found %s", name, b.Name)
	}
	return b, nil
}

func entries(dir string) ([]os.DirEntry, error) {
	items, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return items, err
}

func List(c Context, query string) error {
	if err := c.check(); err != nil {
		return err
	}
	var names []string
	if c.Profile != "" {
		p, err := loadProfile(c, c.Profile)
		if err != nil {
			return err
		}
		names = p.Skills
	} else {
		items, err := entries(filepath.Join(c.Root, "skills"))
		if err != nil {
			return err
		}
		for _, d := range items {
			if !macMetadata(d.Name()) {
				names = append(names, d.Name())
			}
		}
	}
	for _, n := range names {
		b, err := c.bundle(n)
		if err != nil {
			return err
		}
		if query != "" && !strings.Contains(strings.ToLower(n+" "+b.Description+" "+string(b.Files["SKILL.md"])), strings.ToLower(query)) {
			continue
		}
		fmt.Printf("%-24s %s\n", n, strings.Join(strings.Fields(b.Description), " "))
	}
	return nil
}

func Show(c Context, name string) error {
	if err := c.check(); err != nil {
		return err
	}
	b, err := c.bundle(name)
	if err != nil {
		return err
	}
	fmt.Print(string(b.Files["SKILL.md"]))
	return nil
}

var agents = map[string]string{"claude": ".claude", "codex": ".agents", "dsh": ".dsh"}

func targetRoot(c Context) (string, error) {
	dir, ok := agents[c.Agent]
	if !ok {
		return "", errors.New("select --agent claude, codex or dsh (codex uses the shared .agents directory)")
	}
	base := c.Project
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = home
		if c.Agent == "dsh" && os.Getenv("DSH_HOME") != "" {
			return filepath.Abs(filepath.Join(os.Getenv("DSH_HOME"), "skills"))
		}
	} else if _, err := os.Lstat(filepath.Join(base, ".git")); err != nil {
		return "", fmt.Errorf("--project requires a Git checkout root: %w", err)
	}
	return filepath.Abs(filepath.Join(base, dir, "skills"))
}

// Scan prints paths only; unlike save, this never imports any content.
func Scan(c Context) error {
	for _, a := range []string{"claude", "codex", "dsh"} {
		if c.Agent != "" && c.Agent != a {
			continue
		}
		d := c
		d.Agent = a
		root, err := targetRoot(d)
		if err != nil {
			return err
		}
		items, err := entries(root)
		if err != nil {
			return err
		}
		for _, item := range items {
			if strings.HasPrefix(item.Name(), ".") {
				continue
			}
			p := filepath.Join(root, item.Name())
			if item.IsDir() {
				if _, e := os.Lstat(filepath.Join(p, "SKILL.md")); e != nil {
					continue
				}
			} else if a != "dsh" || !strings.HasSuffix(item.Name(), ".md") {
				continue
			}
			fmt.Printf("%-7s %s\n", a, p)
		}
	}
	return nil
}

func ledger(c Context, root string) string {
	return filepath.Join(c.state(), fmt.Sprintf("%x.json", sha256.Sum256([]byte(root))))
}

// Local instructions are only appended to installed copies. The marker prevents
// accidentally reimporting a rendered copy into the source repository.
const deviceMarker = "<!-- psh:device-local -->"

func (c Context) render(b Bundle) (Bundle, error) {
	path := filepath.Join(c.state(), "device", b.Name+".md")
	if _, err := installPath(path); err != nil {
		return b, err
	}
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || info.Size() > maxFrontmatter) {
		return b, errors.New("expected a device note up to 64 KiB")
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 || secretLiteral.Match(data) {
		return b, errors.New("device note must be UTF-8 text without credentials")
	}
	b.Files["SKILL.md"] = append(b.Files["SKILL.md"], []byte("\n\n"+deviceMarker+"\n"+string(data)+"\n")...)
	b.Digest = b.Hash()
	return b, nil
}

func Install(c Context, names []string, prune bool, remove string) error {
	if err := c.check(); err != nil {
		return err
	}
	root, err := targetRoot(c)
	if err != nil {
		return err
	}
	if c.Agent == "codex" {
		fmt.Println("Shared .agents destination: also discoverable by DSH and other compatible agents.")
	}
	fmt.Println("Target:", root)
	if prune {
		p, err := loadProfile(c, c.Profile)
		if err != nil {
			return err
		}
		names = p.Skills
		if len(names) == 0 {
			return errors.New("refusing to apply an empty profile")
		}
	}
	desired := map[string]Bundle{}
	for _, name := range names {
		b, err := c.bundle(name)
		if err != nil {
			return err
		}
		b, err = c.render(b)
		if err != nil {
			return err
		}
		desired[name] = b
	}
	if remove != "" && !validName(remove) {
		return fmt.Errorf("invalid skill name %q", remove)
	}
	path := ledger(c, root)
	var guard func(map[string]bool) error
	if c.Project != "" {
		guard = func(touched map[string]bool) error { return protectProject(c, touched) }
	}
	return applyWithGuard(root, path, desired, prune, remove, c.DryRun, guard)
}

func Status(c Context) error {
	if err := c.check(); err != nil {
		return err
	}
	out, err := git(c.Root, "status", "--short", "--branch")
	if err != nil {
		return err
	}
	fmt.Printf("Library: %s\n%s", c.Root, out)
	if err := trackingStatus(c); err != nil {
		return err
	}
	if c.Agent == "" {
		return nil
	}
	root, err := targetRoot(c)
	if err != nil {
		return err
	}
	state, err := InstallStatus(root, ledger(c, root))
	if err != nil {
		return err
	}
	fmt.Printf("Managed installations: %d (%s)\n", len(state), root)
	keys := make([]string, 0, len(state))
	for name := range state {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		fmt.Printf("%-24s %s\n", name, state[name])
	}
	return nil
}
