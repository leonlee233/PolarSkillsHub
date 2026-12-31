package psh

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Never inherit a parent checkout's index or execute repository hooks.
func git(root string, args ...string) (string, error) {
	return gitInput(root, "", nil, args...)
}

func gitInput(root, index string, input []byte, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.autocrlf=false", "-c", "protocol.ext.allow=never"}, args...)...)
	cmd.Dir = root
	cmd.Stdin = bytes.NewReader(input)
	for _, v := range os.Environ() {
		key, _, _ := strings.Cut(v, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	if index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", args[0], msg)
	}
	return out.String(), nil
}

func Init(c Context, remote string) error {
	if remote == "" || strings.HasPrefix(remote, "-") || strings.Contains(remote, "::") || strings.ContainsAny(remote, "\r\n") {
		return errors.New("invalid Git remote")
	}
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil || !(u.Scheme == "https" || u.Scheme == "ssh" || u.Scheme == "file") || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("use HTTPS, SSH or a local Git remote")
		}
		if _, hasPass := u.User.Password(); hasPass || (u.User != nil && u.Scheme != "ssh") {
			return errors.New("use Git credentials, not a token or password in the URL")
		}
	}
	if _, err := os.Stat(remote); err == nil {
		abs, err := filepath.Abs(remote)
		if err != nil {
			return err
		}
		remote = abs
	}
	if _, err := os.Lstat(c.Root); !os.IsNotExist(err) {
		return fmt.Errorf("refusing to replace existing library path: %s", c.Root)
	}
	parent := filepath.Dir(c.Root)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".psh-init-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if _, err := git(parent, "clone", "--no-local", "--", remote, stage); err != nil {
		return err
	}
	items, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, item := range items {
		switch item.Name() {
		case ".git", "skills", "profiles", "README.md", "LICENSE", ".gitignore":
			continue
		}
		if !macMetadata(item.Name()) {
			return fmt.Errorf("unexpected entry %q: choose an empty or dedicated skills repository", item.Name())
		}
	}
	if _, err := git(stage, "config", "--local", "psh.format", "1"); err != nil {
		return err
	}
	test := c
	test.Root = stage
	if err := test.check(); err != nil {
		return err
	}
	refs, err := git(stage, "branch", "-r")
	if err != nil {
		return err
	}
	if _, err := git(stage, "rev-parse", "--verify", "HEAD"); err != nil {
		if refs != "" {
			return errors.New("remote has branches but no default HEAD; fix the default branch first")
		}
		if _, err := git(stage, "symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
			return err
		}
	}
	if _, err := git(stage, "config", "core.autocrlf", "false"); err != nil {
		return err
	}
	if err := os.Rename(stage, c.Root); err != nil {
		return err
	}
	fmt.Println("Connected:", c.Root)
	return nil
}

func clean(c Context) error {
	out, err := git(c.Root, "status", "--porcelain", "-z", "--ignored", "--untracked-files=all")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\x00") {
		if line == "" || (strings.HasPrefix(line, "?? ") || strings.HasPrefix(line, "!! ")) && macMetadata(filepath.Base(line[3:])) {
			continue
		}
		return fmt.Errorf("library has uncommitted changes; review with git -C %q status before continuing", c.Root)
	}
	return nil
}

// A normal save must not implicitly publish earlier offline work.
func requirePublished(c Context) error {
	local, err := git(c.Root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil
	}
	upstream, err := git(c.Root, "rev-parse", "--verify", "@{upstream}")
	if err != nil || local != upstream {
		return errors.New("unpublished commits or stale branch: inspect psh status, then psh push or psh sync; use --local to keep working offline")
	}
	return nil
}

func Push(c Context) error {
	if err := c.check(); err != nil {
		return err
	}
	if _, err := git(c.Root, "push", "--set-upstream", "origin", "HEAD"); err != nil {
		return fmt.Errorf("commit retained locally; check remote and retry psh push: %w", err)
	}
	fmt.Println("Pushed to origin.")
	return nil
}
func Sync(c Context) error {
	if _, err := refresh(c); err != nil {
		return err
	}
	fmt.Println("Library synced. Agent directories unchanged; use psh use or psh install to refresh.")
	return nil
}

func refresh(c Context) (string, error) {
	if err := c.check(); err != nil {
		return "", err
	}
	if err := clean(c); err != nil {
		return "", err
	}
	branch, err := git(c.Root, "symbolic-ref", "HEAD")
	if err != nil {
		return "", err
	}
	ref := strings.TrimSpace(branch)
	if _, err := git(c.Root, "fetch", "--no-tags", "origin", ref); err != nil {
		return "", err
	}
	fetched, err := git(c.Root, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return "", err
	}
	if _, err := git(c.Root, "merge", "--ff-only", strings.TrimSpace(fetched)); err != nil {
		return "", fmt.Errorf("sync stopped; inspect both histories (no force or rebase): %w", err)
	}
	return strings.TrimSpace(fetched), c.check()
}

// Never install into a tracked project path. Exclude only the individual skill,
// not the entire agent directory that might also include shared project files.
func protectProject(c Context, names map[string]bool) error {
	dir := agents[c.Agent] + "/skills/"
	top, err := git(c.Project, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	project, err := filepath.EvalSymlinks(c.Project)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(strings.TrimSpace(top)), abs) {
		return errors.New("project path must be the Git root")
	}
	for _, part := range []string{agents[c.Agent], dir} {
		st, err := os.Lstat(filepath.Join(c.Project, part))
		if err == nil && !st.IsDir() {
			return errors.New("project agent path is not a real directory")
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	common, err := git(c.Project, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	base := strings.TrimSpace(common)
	if !filepath.IsAbs(base) {
		base = filepath.Join(c.Project, base)
	}
	path := filepath.Join(base, "info", "exclude")
	if _, err := installPath(path); err != nil {
		return err
	}
	if s, e := os.Lstat(path); e == nil && !s.Mode().IsRegular() {
		return errors.New("unsafe Git exclude file")
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var add string
	for name := range names {
		if !validName(name) {
			return errors.New("invalid managed skill name")
		}
		rel := dir + name
		out, err := git(c.Project, "ls-files", "--", rel)
		if err != nil {
			return err
		}
		if out != "" {
			return fmt.Errorf("project tracks %s", rel)
		}
		pattern := "/" + rel + "/"
		if !strings.Contains("\n"+string(data)+"\n", "\n"+pattern+"\n") {
			add += pattern + "\n"
		}
	}
	if c.DryRun {
		return nil
	}
	if add != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString("\n# PolarSkillsHub local installs\n" + add)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	for name := range names {
		if _, err := git(c.Project, "check-ignore", "-q", "--", dir+name+"/SKILL.md"); err != nil {
			return fmt.Errorf("project rules do not ignore %s%s; refusing installation", dir, name)
		}
	}
	return nil
}
