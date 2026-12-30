package psh

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Bundle keeps the original bytes, including frontmatter, at slash-separated paths.
type Bundle struct {
	Name, Description, Digest string
	Files                     map[string][]byte
	Executable                map[string]bool
}

const (
	maxFiles       = 1024
	maxFileBytes   = 10 << 20
	maxTotalBytes  = 32 << 20
	maxFrontmatter = 64 << 10
)

var (
	skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	reserved  = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³]|conin\$|conout\$) *(\.|$)`)
	forbidden = regexp.MustCompile(`(?i)^(\.git(attributes|ignore|modules|config|-credentials)?|git~1|\.hg|\.svn|\.ssh|\.aws|\.gnupg|\.netrc|\.npmrc|\.pypirc|\.docker|\.kube|` +
		`(\.env|credentials?|secrets?|id_(rsa|dsa|ed25519|ecdsa))(\..*)?|.*\.(pem|key|p12|pfx|jks))$`)
	badChars = regexp.MustCompile(`[<>:"\\|?*[:cntrl:]]|[. ]$`)
	// This is a guardrail against accidental disclosure, not a substitute for review.
	secretLiteral = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|\b(AKIA|ASIA)[0-9A-Z]{16}\b|` +
		`\b(gh[pousr]_|github_pat_|sk-|xox[baprs]-)[A-Za-z0-9_-]{16,}|(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{20,}|` +
		`\b([a-z0-9]+_)*(api[_-]?key|token|password|secret)["']?\s*[:=]\s*["']?[A-Za-z0-9._~+/=-]{12,}`)
)

func validName(s string) bool {
	return len(s) <= 64 && skillName.MatchString(s) && !reserved.MatchString(s)
}

func macMetadata(name string) bool {
	return name == ".DS_Store" || strings.HasPrefix(name, "._")
}

// Remember component spellings, including directories, to detect collisions
// before moving a bundle from a case-sensitive to a case-insensitive host.
type bundlePaths map[string]string

func (seen bundlePaths) check(rel string) error {
	if !fs.ValidPath(rel) || rel == "." || len(rel) > 240 {
		return fmt.Errorf("unsafe bundle path %q", rel)
	}
	for p := rel; p != "."; p = path.Dir(p) {
		name := path.Base(p)
		if macMetadata(name) || badChars.MatchString(name) || reserved.MatchString(name) || forbidden.MatchString(name) {
			return fmt.Errorf("nonportable or sensitive bundle path %q", rel)
		}
		key := strings.ToUpper(p)
		if other, ok := seen[key]; ok {
			if other != p {
				return fmt.Errorf("case collision: %q and %q", p, other)
			}
			break
		}
		seen[key] = p
	}
	return nil
}

// ReadBundle accepts a directory containing SKILL.md or one flat Markdown skill.
func ReadBundle(root string) (Bundle, error) {
	root = filepath.Clean(root)
	b := Bundle{Files: make(map[string][]byte), Executable: make(map[string]bool)}
	seen := make(bundlePaths)
	empty := make(map[string]bool)
	remaining := maxTotalBytes
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file == root && d.IsDir() {
			return nil
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("symlink or special file not allowed: %q", file)
		}
		// Never skip a directory; it could contain untracked user data.
		if file != root && macMetadata(d.Name()) && !d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if file == root {
			if !strings.EqualFold(filepath.Ext(file), ".md") || forbidden.MatchString(d.Name()) || macMetadata(d.Name()) {
				return errors.New("expected a skill directory or flat .md file")
			}
			rel = "SKILL.md"
		}
		if err := seen.check(rel); err != nil {
			return err
		}
		delete(empty, path.Dir(rel))
		if d.IsDir() {
			empty[rel] = true
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		limit := min(remaining, maxFileBytes)
		if !info.Mode().IsRegular() || len(b.Files) >= maxFiles || info.Size() > int64(limit) {
			return fmt.Errorf("not a regular file or bundle limit exceeded at %q", rel)
		}
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		if current, err := f.Stat(); err != nil || !os.SameFile(info, current) {
			return fmt.Errorf("file changed while opening %q", rel)
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
		if err != nil {
			return err
		}
		if len(data) > limit {
			return fmt.Errorf("bundle limit exceeded at %q", rel)
		}
		if secretLiteral.Match(data) {
			return fmt.Errorf("possible secret in %q; review before saving", rel)
		}
		remaining -= len(data)
		b.Files[rel] = data
		b.Executable[rel] = info.Mode()&0111 != 0
		return nil
	})
	if err != nil {
		return Bundle{}, err
	}
	for dir := range empty {
		return Bundle{}, fmt.Errorf("cannot preserve empty directory %q", dir)
	}
	if err := b.parseManifest(); err != nil {
		return Bundle{}, err
	}
	b.Digest = b.Hash()
	return b, nil
}

func (b *Bundle) parseManifest() error {
	data := b.Files["SKILL.md"]
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return errors.New("SKILL.md must be UTF-8 text")
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first, rest, ok := bytes.Cut(data, []byte("\n"))
	if !ok || string(bytes.TrimRight(first, " \t\r")) != "---" {
		return errors.New("expected SKILL.md with YAML frontmatter")
	}
	header := rest
	for len(rest) > 0 && len(header)-len(rest) <= maxFrontmatter {
		line, after, _ := bytes.Cut(rest, []byte("\n"))
		if string(bytes.TrimRight(line, " \t\r")) == "---" {
			var fields map[string]any
			if yaml.Unmarshal(header[:len(header)-len(rest)], &fields) != nil {
				return errors.New("invalid SKILL.md YAML frontmatter")
			}
			b.Name, _ = fields["name"].(string)
			b.Description, _ = fields["description"].(string)
			b.Description = strings.TrimSpace(b.Description)
			if !validName(b.Name) {
				return errors.New("invalid skill name: use 1–64 lowercase letters, digits and single internal hyphens; avoid device names")
			}
			if b.Description == "" || utf8.RuneCountInString(b.Description) > 1024 {
				return errors.New("expected a description of 1–1024 characters")
			}
			return nil
		}
		rest = after
	}
	return errors.New("unterminated or oversized SKILL.md frontmatter")
}

// Hash length-frames paths and contents. Modes are not portable across filesystems.
func (b Bundle) Hash() string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(b.Files)) {
		fmt.Fprintf(h, "%d:%s%d:", len(p), p, len(b.Files[p]))
		h.Write(b.Files[p])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Write materializes a previously read bundle in a new or empty trusted staging directory.
func (b Bundle) Write(dir string) error {
	seen := make(bundlePaths)
	for p := range b.Files {
		if err := seen.check(p); err != nil {
			return err
		}
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return errors.New("expected a non-symlink staging directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("staging directory must be empty")
	}
	for p, data := range b.Files {
		target := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		if b.Executable[p] {
			mode = 0700
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
