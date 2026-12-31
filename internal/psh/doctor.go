package psh

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
)

// CheckGit is also a preflight before creating a remote repository.
func CheckGit() error {
	return checkGit(os.Stdout)
}

func checkGit(w io.Writer) error {
	out, err := git("", "--version")
	var major, minor int
	if n, _ := fmt.Sscanf(out, "git version %d.%d", &major, &minor); err != nil || n != 2 || major < 2 || major == 2 && minor < 30 {
		return errors.New("install Git 2.30 or newer and make sure git is on PATH")
	}
	fmt.Fprintf(w, "Git: %d.%d (OK)\n", major, minor)
	return nil
}

// Doctor is local-only. In particular, do not probe a remote, invoke credential
// helpers, read skill content, or print the remote URL or commit identity.
// Service diagnostics use the read-only status path and never enable a unit.
func Doctor(c Context) error {
	return doctor(c, os.Stdout, runtime.GOOS == "darwin" || runtime.GOOS == "linux", func(c Context) error {
		return Service(c, "status")
	})
}

func doctor(c Context, out io.Writer, reportService bool, serviceStatus func(Context) error) error {
	write := func(format string, args ...any) { _, _ = fmt.Fprintf(out, format, args...) }
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	write("PSH %s: %s\n", Version, exe)
	if err := checkGit(out); err != nil {
		return err
	}
	for _, a := range []string{"claude", "codex", "dsh"} {
		path, err := targetRoot(Context{Agent: a})
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		switch {
		case os.IsNotExist(err):
			write("%s skills: not created\n", a)
		case err != nil || !info.IsDir():
			write("%s skills: unavailable; check %s\n", a, path)
		default:
			write("%s skills: %s\n", a, path)
		}
	}
	if _, err := os.Lstat(c.Root); os.IsNotExist(err) {
		write("Library: not connected. Run psh init to get started.\n")
		return nil
	}
	if err := c.check(); err != nil {
		return err
	}
	if _, err := git(c.Root, "remote", "get-url", "origin"); err != nil {
		return errors.New("check the library's origin remote")
	}
	write("Library: %s (local checks only; access and visibility not tested)\n", c.Root)
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	write("Tracking: %d linked | %d candidates\n", len(s.Links), len(s.Candidates))
	if len(s.Links) > 0 {
		if _, err := checkDestination(c, s); err != nil {
			return errors.New("check the tracked branch and origin with psh status")
		}
		if s.Incomplete {
			write("Last sync incomplete. Review psh status before retrying.\n")
		}
	}
	if reportService {
		if err := serviceStatus(c); err != nil {
			write("Optional login service: unavailable; check psh service status\n")
		}
	}
	for _, key := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := git(c.Root, "var", key); err != nil {
			return errors.New("set Git user.name and user.email before saving skills")
		}
	}
	write("Git commit identity: available\n")
	return nil
}
