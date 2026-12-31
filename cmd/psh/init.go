package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/leonlee233/PolarSkillsHub/internal/psh"
)

func githubAPI(args ...string) (string, error) {
	cmd := exec.Command("gh", append([]string{"api", "--hostname", "github.com"}, args...)...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func initWizard(c psh.Context, in io.Reader, api func(...string) (string, error)) error {
	if _, err := os.Lstat(c.Root); !os.IsNotExist(err) {
		return errors.New("library path already exists or is inaccessible; check psh doctor or choose --root DIR")
	}
	if err := psh.CheckGit(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(in)
	ask := func(prompt string) string {
		fmt.Print(prompt)
		if !scanner.Scan() {
			return ""
		}
		return strings.TrimSpace(scanner.Text())
	}
	fmt.Println("Connect a dedicated private repository (GitHub or self-hosted). Never paste tokens or passwords.")
	fmt.Println("No skills will be uploaded, installed or linked. No service will start.")
	remote := ask("Git URL or local path, or 'new' to create a private GitHub repository with gh: ")
	cancelled := errors.New("setup cancelled; nothing changed")
	switch remote {
	case "":
		return cancelled
	case "new":
		owner, err := api("user", "--jq", ".login")
		if err != nil || !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]*$`).MatchString(owner) {
			return errors.New("install GitHub CLI and run gh auth login for github.com, or connect an existing repository")
		}
		name := ask("Repository name: ")
		if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$`).MatchString(name) {
			return errors.New("enter a repository name starting with a letter or digit (no owner or URL)")
		}
		slug := owner + "/" + name
		if ask("Create private github.com/"+slug+" and clone it here? Type yes: ") != "yes" {
			return cancelled
		}
		// POST only on explicit consent. Never fall back to cloning an existing
		// repository if creation or the returned visibility cannot be verified.
		created, err := api("user/repos", "--method", "POST", "-f", "name="+name, "-F", "private=true", "--jq", `select(.private and .visibility == "private") | .full_name`)
		if err != nil || created != slug {
			return errors.New("could not confirm creation of a private repository; check GitHub before retrying")
		}
		fmt.Println("Created private GitHub repository:", slug)
		remote = "https://github.com/" + slug + ".git"
	default:
		if ask("Have you verified this is a dedicated private repository? Type yes to clone: ") != "yes" {
			return cancelled
		}
	}
	if err := psh.Init(c, remote); err != nil {
		// Git errors can echo the entire URL. Never print it from the wizard.
		return errors.New("could not connect; check Git access, URL and repository layout, then retry with psh init REMOTE")
	}
	fmt.Println("Next: psh doctor to check your setup, psh scan to find skills or psh profile to see saved profiles.")
	return nil
}
