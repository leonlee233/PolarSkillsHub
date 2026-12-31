package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leonlee233/PolarSkillsHub/internal/psh"
)

func TestWizardExistingRemote(t *testing.T) {
	remote := sandbox(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	c := psh.Context{Root: os.Getenv("PSH_ROOT")}
	start := func(input string) error {
		return initWizard(c, strings.NewReader(input), func(...string) (string, error) {
			t.Fatal("unexpected GitHub API call")
			return "", nil
		})
	}
	for _, input := range []string{"", remote + "\n", remote + "\nno\n", "https://user:placeholder@example.invalid/r\nyes\n"} {
		if err := start(input); err == nil || strings.Contains(err.Error(), "placeholder") {
			t.Fatalf("expected a safe failure, got %v", err)
		}
		absent(t, c.Root)
	}
	if err := start(remote + "\r\nyes\r\n"); err != nil {
		t.Fatal(err)
	}
	if err := start("new\n"); err == nil {
		t.Fatal("replaced a library")
	}
	if gitRun(t, remote, "for-each-ref") != "" {
		t.Fatal("wizard uploaded data")
	}
	absent(t, filepath.Join(c.Root, ".git", "psh"))
	absent(t, os.Getenv("DSH_HOME"))
}

func TestWizardGitHubConsent(t *testing.T) {
	remote := sandbox(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	c := psh.Context{Root: os.Getenv("PSH_ROOT")}
	// Redirect the post-create clone into the temporary bare repository.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+filepath.ToSlash(remote)+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/demo/notes.git")
	for _, tc := range []struct {
		input, result string
		create, ok    bool
	}{
		{"new\nnotes\n", "", false, false},
		{"new\nowner/notes\nyes\n", "", false, false},
		{"new\nnotes\nyes\n", "failed", true, false},
		{"new\nnotes\nyes\n", "", true, false},
		{"new\nnotes\nyes\n", "other/notes", true, false},
		{"new\nnotes\nyes\n", "demo/notes", true, true},
	} {
		creates := 0
		api := func(args ...string) (string, error) {
			if slices.Equal(args, []string{"user", "--jq", ".login"}) {
				return "demo", nil
			}
			creates++
			if !slices.Equal(args, []string{"user/repos", "--method", "POST", "-f", "name=notes", "-F", "private=true", "--jq", `select(.private and .visibility == "private") | .full_name`}) {
				t.Fatal("expected a private repository and visibility check")
			}
			if tc.result == "failed" {
				return "", errors.New("sensitive details")
			}
			return tc.result, nil
		}
		err := initWizard(c, strings.NewReader(tc.input), api)
		if (err == nil) != tc.ok || creates > 1 || (creates == 1) != tc.create || err != nil && strings.Contains(err.Error(), "sensitive") {
			t.Fatalf("case %+v: got %v and %d create requests", tc, err, creates)
		}
		if !tc.ok {
			absent(t, c.Root)
		}
	}
	ok(t, "status")
}

func TestWizardNoPipes(t *testing.T) {
	sandbox(t)
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	prev := os.Stdin
	os.Stdin = in
	defer func() { os.Stdin = prev }()
	out.Close()
	if err := run([]string{"init"}); err == nil || !strings.Contains(err.Error(), "psh init REMOTE") {
		t.Fatalf("missing non-interactive guidance: %v", err)
	}
	absent(t, os.Getenv("PSH_ROOT"))
}

func TestDoctorLocalOnly(t *testing.T) {
	remote := sandbox(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	root := os.Getenv("PSH_ROOT")
	ok(t, "doctor")
	absent(t, root)
	ok(t, "init", remote)
	gitRun(t, root, "remote", "set-url", "origin", "https://example.invalid/do-not-print")
	f, err := os.CreateTemp(t.TempDir(), "doctor")
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = prev; f.Close() }()
	ok(t, "doctor")
	out := read(t, f.Name())
	if strings.Contains(out, "do-not-print") || strings.Contains(out, "test@example.invalid") || !strings.Contains(out, "commit identity: available") || !strings.Contains(out, "0 linked") {
		t.Fatalf("unexpected diagnostics: %q", out)
	}
	absent(t, filepath.Join(root, ".git", "psh"))
	gitRun(t, root, "remote", "remove", "origin")
	fail(t, "doctor")
	fail(t, "doctor", "extra")
	fail(t, "update", "extra")
	t.Setenv("PATH", t.TempDir())
	fail(t, "doctor")
}
