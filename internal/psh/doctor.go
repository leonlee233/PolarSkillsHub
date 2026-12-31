package psh

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// CheckGit is also a preflight before creating a remote repository.
func CheckGit() error {
	out, err := git("", "--version")
	var major, minor int
	if n, _ := fmt.Sscanf(out, "git version %d.%d", &major, &minor); err != nil || n != 2 || major < 2 || major == 2 && minor < 30 {
		return errors.New("install Git 2.30 or newer and make sure git is on PATH")
	}
	fmt.Printf("Git: %d.%d (OK)\n", major, minor)
	return nil
}

// Doctor is local-only. In particular, do not probe a remote, invoke credential
// helpers, read skill content, or print the remote URL or commit identity.
func Doctor(c Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Printf("PSH %s: %s\n", Version, exe)
	if err := CheckGit(); err != nil {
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
			fmt.Printf("%s skills: not created\n", a)
		case err != nil || !info.IsDir():
			fmt.Printf("%s skills: unavailable; check %s\n", a, path)
		default:
			fmt.Printf("%s skills: %s\n", a, path)
		}
	}
	if _, err := os.Lstat(c.Root); os.IsNotExist(err) {
		fmt.Println("Library: not connected. Run psh init to get started.")
		return nil
	}
	if err := c.check(); err != nil {
		return err
	}
	if _, err := git(c.Root, "remote", "get-url", "origin"); err != nil {
		return errors.New("check the library's origin remote")
	}
	fmt.Println("Library:", c.Root, "(local checks only; access and visibility not tested)")
	s, err := readTracking(c)
	if err != nil {
		return err
	}
	fmt.Printf("Tracking: %d linked | %d candidates\n", len(s.Links), len(s.Candidates))
	if len(s.Links) > 0 {
		if _, err := checkDestination(c, s); err != nil {
			return errors.New("check the tracked branch and origin with psh status")
		}
		if s.Incomplete {
			fmt.Println("Last sync incomplete. Review psh status before retrying.")
		}
	}
	if runtime.GOOS == "darwin" {
		if err := Service(c, "status"); err != nil {
			fmt.Println("Optional login service: unavailable; check psh service status")
		}
	}
	for _, key := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := git(c.Root, "var", key); err != nil {
			return errors.New("set Git user.name and user.email before saving skills")
		}
	}
	fmt.Println("Git commit identity: available")
	return nil
}
