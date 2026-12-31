package psh

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Links are local to this checkout. A profile selects names once; neither a
// new local file nor a future profile addition grants permission to publish.
type link struct {
	Source, Profile, Base string
	// Install indexes ledgers by the original target path, which can differ
	// from the normalized source parent (e.g. /var vs /private/var on macOS).
	ManagedRoot string `json:",omitempty"`
	Issue       string `json:",omitempty"`
}

type tracking struct {
	Destination string
	Links       map[string]link
	LastCheck   string            `json:",omitempty"`
	Incomplete  bool              `json:",omitempty"`
	Candidates  map[string]string `json:",omitempty"`
}

func (c Context) trackingPath() string { return filepath.Join(c.state(), "tracking.json") }

func readTracking(c Context) (tracking, error) {
	s := tracking{Links: map[string]link{}}
	path, err := installPath(c.trackingPath())
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil || s.Links == nil {
		return s, errors.New("invalid local tracking state")
	}
	for name, l := range s.Links {
		if !validName(name) || !validName(l.Profile) || len(l.Base) != 64 || !filepath.IsAbs(l.Source) || (filepath.Base(l.Source) != name && filepath.Base(l.Source) != name+".md") {
			return s, fmt.Errorf("invalid local link: %q", name)
		}
	}
	return s, nil
}

func writeJSON(path string, v any) error {
	if _, err := installPath(path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".psh-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(v), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Pin the effective publish destination without storing a remote URL or credentials.
func destination(c Context) (string, string, error) {
	branch, err := git(c.Root, "symbolic-ref", "HEAD")
	if err != nil {
		return "", "", err
	}
	fetch, err := git(c.Root, "remote", "get-url", "origin")
	if err != nil {
		return "", "", err
	}
	push, err := git(c.Root, "remote", "get-url", "--push", "--all", "origin")
	if err != nil || push != fetch {
		return "", "", errors.New("tracking needs one matching origin fetch and push destination")
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(branch+fetch))), strings.TrimSpace(branch), nil
}

func checkDestination(c Context, s tracking) (string, error) {
	id, ref, err := destination(c)
	if err != nil {
		return "", err
	}
	if id != s.Destination {
		return "", errors.New("origin or branch changed; restore the original destination or untrack and select again")
	}
	return ref, nil
}

func CheckTracking(c Context) error {
	if err := c.check(); err != nil {
		return err
	}
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	if len(s.Links) == 0 {
		return errors.New("no linked skills; preview with psh track SKILL --agent AGENT --profile NAME --dry-run")
	}
	_, err = checkDestination(c, s)
	return err
}

func single(name string, b Bundle) error {
	if b.Name != name || len(b.Files) != 1 || bytes.Contains(b.Files["SKILL.md"], []byte(deviceMarker)) {
		return errors.New("expected a matching single Markdown skill without attachments or device notes")
	}
	return nil
}

func (l link) local(name string) (Bundle, error) {
	path, err := installPath(l.Source)
	if err != nil {
		return Bundle{}, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return Bundle{}, err
	}
	base := filepath.Join(filepath.Dir(path), name)
	other := base + ".md"
	if path != base {
		other = base
	}
	if _, err := os.Lstat(other); !os.IsNotExist(err) || st.IsDir() != (path == base) {
		return Bundle{}, errors.New("ambiguous or changed source layout")
	}
	b, err := ReadBundle(path)
	if err != nil {
		return b, err
	}
	return b, single(name, b)
}

func Track(c Context, names []string) error {
	if err := c.check(); err != nil {
		return err
	}
	if err := clean(c); err != nil {
		return err
	}
	if err := requirePublished(c); err != nil {
		return err
	}
	target, err := targetRoot(c)
	if err != nil {
		return err
	}
	root, err := installPath(target)
	if err != nil {
		return err
	}
	if c.Profile == "" {
		return errors.New("select a saved --profile NAME")
	}
	p, err := loadProfile(c, c.Profile)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		names = p.Skills
	}
	if len(names) == 0 {
		return errors.New("empty profile")
	}
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	if len(s.Links) == 0 {
		s.Destination, _, err = destination(c)
	} else {
		_, err = checkDestination(c, s)
	}
	if err != nil {
		return err
	}
	owned, err := Owned(ledger(c, target))
	if err != nil {
		return err
	}
	for _, name := range names {
		if !validName(name) {
			return fmt.Errorf("invalid skill name %q", name)
		}
		if !slices.Contains(p.Skills, name) {
			return fmt.Errorf("%s is not in profile %s", name, c.Profile)
		}
		path := filepath.Join(root, name)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			path += ".md"
		}
		if old, ok := s.Links[name]; ok {
			if old.Source != path || old.Profile != c.Profile {
				return fmt.Errorf("%s already linked elsewhere; untrack first", name)
			}
			fmt.Println("Already linked:", name)
			continue
		}
		l := link{Source: path, Profile: c.Profile}
		if owned[name] != "" {
			l.ManagedRoot = target
		}
		local, err := l.local(name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		b, err := c.bundle(name)
		if err != nil {
			return err
		}
		if b.Digest != local.Digest || l.ManagedRoot != "" && (owned[name] != local.Digest || filepath.Base(path) != name) {
			return fmt.Errorf("%s differs before first link; review both copies and reconcile first", name)
		}
		l.Base = b.Digest
		s.Links[name] = l
		delete(s.Candidates, name)
		fmt.Printf("Link both ways: %s <-> origin / skills/%s/SKILL.md\n", path, name)
	}
	if c.DryRun {
		fmt.Println("Preview only. No links changed.")
		return nil
	}
	fmt.Println("Selected sources can now sync via notify or watch.")
	return writeJSON(c.trackingPath(), s)
}

func Untrack(c Context, names []string) error {
	if err := c.check(); err != nil {
		return err
	}
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := s.Links[name]; ok {
			fmt.Println("Disconnect only (keep both copies):", name)
		} else if s.Candidates[name] != "" {
			fmt.Println("Dismiss local candidate (keep file):", name)
		} else {
			return fmt.Errorf("not linked or a candidate: %s", name)
		}
		delete(s.Links, name)
		delete(s.Candidates, name)
	}
	if c.DryRun {
		fmt.Println("Preview only. No links or candidates changed.")
		return nil
	}
	if len(s.Links) == 0 {
		s.LastCheck = ""
		s.Incomplete = false
	}
	return writeJSON(c.trackingPath(), s)
}

func trackingStatus(c Context) error {
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	fmt.Printf("Tracking: %d linked | Candidates: %d (local only)\n", len(s.Links), len(s.Candidates))
	if len(s.Candidates) > 0 {
		for _, name := range slices.Sorted(maps.Keys(s.Candidates)) {
			fmt.Printf("  Candidate: %s (%s)\n", name, s.Candidates[name])
		}
		fmt.Println("Review first. Preview a snapshot: psh save PATH --profile NAME --dry-run")
		fmt.Println("Dismiss without deleting the file: psh untrack SKILL")
	}
	if len(s.Links) == 0 || len(s.Candidates) > 0 {
		fmt.Println("Saving does not link. To preview a link to a matching published skill:")
		fmt.Println("  psh track SKILL --agent AGENT --profile NAME --dry-run")
	}
	if len(s.Links) == 0 {
		return nil
	}
	fmt.Println("Linked edits can publish via notify or watch. Linking alone does not start a watcher.")
	if s.LastCheck != "" {
		fmt.Println("Last full check:", s.LastCheck)
	}
	if s.Incomplete {
		fmt.Println("Attention: sync incomplete; check Git connectivity, branch and pending commits.")
	}
	for _, name := range slices.Sorted(maps.Keys(s.Links)) {
		l := s.Links[name]
		if l.Issue != "" {
			fmt.Printf("Attention: %s: %s\n", name, l.Issue)
		}
		b, err := l.local(name)
		status := "unchanged locally"
		if err != nil {
			status = "source unavailable or ineligible"
		} else if b.Digest != l.Base {
			status = "local edit"
		}
		fmt.Printf("  Linked: %s [profile: %s] %s (%s)\n", name, l.Profile, status, l.Source)
	}
	_, err = checkDestination(c, s)
	return err
}

// Notify is a post-write hook, not a second writer. Never accept a path as a
// replacement for a registered source simply because it claims the same name.
func Notify(c Context, source string) error {
	if err := c.check(); err != nil {
		return err
	}
	source, err := installPath(source)
	if err != nil {
		return err
	}
	if filepath.Base(source) == "SKILL.md" {
		source = filepath.Dir(source)
	}
	b, err := ReadBundle(source)
	if err != nil {
		return err
	}
	name := b.Name
	if err = single(name, b); err != nil {
		return err
	}
	// A post-write caller can pin the exact bytes it observed. A later edit
	// between its final check and this process opening the file is not ours.
	if expected, ok := os.LookupEnv("PSH_NOTIFY_SHA256"); ok && expected != fmt.Sprintf("%x", sha256.Sum256(b.Files["SKILL.md"])) {
		return errors.New("source changed since notification; review before retrying")
	}
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	if l, ok := s.Links[name]; ok {
		if l.Source != source {
			return fmt.Errorf("%s is linked to a different source", name)
		}
		if b.Digest == l.Base {
			fmt.Println("No memory change:", name)
			return nil
		}
		if c.DryRun {
			fmt.Println("Would check linked edit against origin:", name)
			return nil
		}
		return syncLinks(c, &s, map[string]string{name: b.Digest}, name)
	}
	if filepath.Base(source) != name && filepath.Base(source) != name+".md" {
		return errors.New("expected <name>.md or <name>/SKILL.md")
	}
	if s.Candidates == nil {
		s.Candidates = map[string]string{}
	}
	s.Candidates[name] = source
	if c.DryRun {
		fmt.Println("Would record local proposal (not uploaded):", name)
		return nil
	}
	if err := writeJSON(c.trackingPath(), s); err != nil {
		return err
	}
	fmt.Printf("Candidate only: %s. Not uploaded. See psh status for next steps.\n", name)
	return nil
}
