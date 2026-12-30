package psh

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type profileFile struct {
	Skills []string `yaml:"skills"`
}

func loadProfile(c Context, name string) (profileFile, error) {
	var p profileFile
	if !validName(name) {
		return p, fmt.Errorf("invalid profile name %q", name)
	}
	path := filepath.Join(c.Root, "profiles", name+".yaml")
	st, err := os.Lstat(path)
	if err != nil {
		return p, err
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return p, fmt.Errorf("invalid profile file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&p); err != nil {
		return p, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return p, errors.New("expected one YAML document")
	}
	for _, n := range p.Skills {
		if !validName(n) {
			return p, fmt.Errorf("invalid skill name %q in profile %s", n, name)
		}
	}
	return p, nil
}

func Profiles(c Context) error {
	if err := c.check(); err != nil {
		return err
	}
	items, err := entries(filepath.Join(c.Root, "profiles"))
	if err != nil {
		return err
	}
	for _, item := range items {
		if macMetadata(item.Name()) || !strings.HasSuffix(item.Name(), ".yaml") {
			continue
		}
		n := strings.TrimSuffix(item.Name(), ".yaml")
		p, err := loadProfile(c, n)
		if err != nil {
			return err
		}
		fmt.Printf("%-20s %s\n", n, strings.Join(p.Skills, ", "))
	}
	return nil
}

// SetProfile replaces membership; Save instead adds one skill to a profile.
func SetProfile(c Context, names []string) error {
	if err := c.check(); err != nil {
		return err
	}
	for _, name := range names {
		if _, err := c.bundle(name); err != nil {
			return err
		}
	}
	return publish(c, nil, profileFile{Skills: names})
}

func Save(c Context, source string) error {
	if err := c.check(); err != nil {
		return err
	}
	b, err := ReadBundle(source)
	if err != nil {
		return err
	}
	for _, contents := range b.Files {
		if bytes.Contains(contents, []byte(deviceMarker)) {
			return errors.New("device-local instructions detected: save the unrendered source instead")
		}
	}
	if c.Profile == "" {
		c.Profile = "default"
	}
	p, err := loadProfile(c, c.Profile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !slices.Contains(p.Skills, b.Name) {
		p.Skills = append(p.Skills, b.Name)
	}
	path := filepath.Join(c.Root, "skills", b.Name)
	if _, err := os.Lstat(path); err == nil {
		before, err := c.bundle(b.Name)
		if err != nil {
			return err
		}
		if before.Digest != b.Digest && !c.Update {
			return fmt.Errorf("skill %s already exists and differs; review with --update --dry-run first", b.Name)
		}
		if before.Digest == b.Digest {
			return publish(c, nil, p)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return publish(c, &b, p)
}

// Stage reviewed files under .git, then replace only the selected bundle and profile.
// Roll back the filesystem and index on commit failure. A failed push keeps the commit.
func publish(c Context, b *Bundle, p profileFile) (err error) {
	if !validName(c.Profile) {
		return fmt.Errorf("invalid profile %q", c.Profile)
	}
	if err = c.check(); err != nil {
		return err
	}
	if err = clean(c); err != nil {
		return err
	}
	slices.Sort(p.Skills)
	p.Skills = slices.Compact(p.Skills)
	profile := "profiles/" + c.Profile + ".yaml"
	paths := []string{profile}
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	if _, err = loadProfile(c, c.Profile); err != nil && !os.IsNotExist(err) {
		return err
	}
	old, err := os.ReadFile(filepath.Join(c.Root, profile))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if b == nil && bytes.Equal(data, old) {
		fmt.Println("Already saved. Use psh push for any pending commits.")
		return nil
	}
	fmt.Printf("Profile %s: %s\n", c.Profile, strings.Join(p.Skills, ", "))
	if b != nil {
		paths = append(paths, "skills/"+b.Name)
		files := make([]string, 0, len(b.Files))
		for f := range b.Files {
			files = append(files, f)
		}
		slices.Sort(files)
		for _, f := range files {
			fmt.Printf("  %s/%s (%d bytes)\n", paths[1], f, len(b.Files[f]))
		}
	}
	if c.DryRun {
		fmt.Println("Preview only. No commit or push.")
		return nil
	}
	if !c.Local {
		if err = requirePublished(c); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp(filepath.Join(c.Root, ".git"), "psh-save-")
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(tmp)
		}
	}()
	if err = os.WriteFile(filepath.Join(tmp, "new0"), data, 0600); err != nil {
		return err
	}
	if b != nil {
		if err = b.Write(filepath.Join(tmp, "new1")); err != nil {
			return err
		}
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = git(c.Root, append([]string{"reset", "-q", "--"}, paths...)...)
		}
	}()
	for i, rel := range paths {
		dest := filepath.Join(c.Root, rel)
		backup := filepath.Join(tmp, fmt.Sprintf("old%d", i))
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if _, e := os.Lstat(dest); e == nil {
			if err = os.Rename(dest, backup); err != nil {
				return err
			}
			defer func() {
				if !committed {
					if e := os.Rename(backup, dest); e != nil {
						keep = true
						err = errors.Join(err, fmt.Errorf("recover previous copy from %s: %w", backup, e))
					}
				}
			}()
		}
		if err = os.Rename(filepath.Join(tmp, fmt.Sprintf("new%d", i)), dest); err != nil {
			return err
		}
		defer func() {
			if !committed {
				err = errors.Join(err, os.RemoveAll(dest))
			}
		}()
	}
	if _, err = git(c.Root, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return err
	}
	// Refuse to publish incomplete bundles when ignore rules omit an attachment.
	if b != nil {
		indexed, e := git(c.Root, "ls-files", "-z", "--", paths[1])
		if e != nil {
			return e
		}
		if strings.Count(indexed, "\x00") != len(b.Files) {
			return errors.New("Git index differs from reviewed bundle; check ignore rules or filesystem metadata")
		}
	}
	if _, err = git(c.Root, "commit", "-m", "psh: update "+c.Profile+" profile"); err != nil {
		return err
	}
	committed = true
	if c.Local {
		fmt.Println("Committed locally. Publish with psh push.")
		return nil
	}
	return Push(c)
}
