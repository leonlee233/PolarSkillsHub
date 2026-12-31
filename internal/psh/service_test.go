package psh

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestLoginAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_ASKPASS", "never-copy-me")
	c := Context{Root: "my & <private> '库'", DryRun: true}
	exe := filepath.Join(home, `my & "personal" psh`)
	root, err := filepath.Abs(c.Root)
	if err != nil {
		t.Fatal(err)
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	var path, target string
	var loaded bool
	var calls []string
	var fail string
	ctl := func(args ...string) error {
		calls = append(calls, args[0])
		if args[0] == fail {
			return errors.New("mock " + fail)
		}
		switch args[0] {
		case "print":
			target = args[1]
			if !loaded {
				return os.ErrNotExist
			}
		case "bootstrap":
			path = args[2]
			if args[1] != domain || target != domain+"/"+strings.TrimSuffix(filepath.Base(path), ".plist") {
				t.Fatalf("unexpected target %q: %q", target, args)
			}
			loaded = true
		case "bootout":
			if len(args) != 2 || args[1] != target {
				t.Fatalf("unexpected bootout %q", args)
			}
			loaded = false
		default:
			t.Fatalf("unexpected launchctl %q", args)
		}
		return nil
	}
	act := func(action string, want ...string) {
		t.Helper()
		calls = nil
		if err := loginAgent(c, action, exe, ctl); err != nil || !slices.Equal(calls, want) {
			t.Fatalf("%s calls %v, expected %v: %v", action, calls, want, err)
		}
	}
	act("start")
	if _, err := os.Stat(filepath.Join(home, "Library")); !os.IsNotExist(err) {
		t.Fatal("preview created a directory")
	}
	c.DryRun = false
	act("status", "print")
	act("start", "print", "bootstrap")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Args []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(data, &p); err != nil || !slices.Equal(p.Args, []string{exe, "watch", "--root", root}) {
		t.Fatalf("invalid plist: %q, %v", p.Args, err)
	}
	if bytes.Contains(data, []byte("never-copy-me")) || !bytes.Contains(data, []byte("<key>GIT_TERMINAL_PROMPT</key><string>0</string>")) {
		t.Fatal("unexpected environment")
	}
	act("start", "print")
	act("status", "print")
	c.DryRun = true
	act("stop")
	c.DryRun = false
	fail = "bootout"
	if loginAgent(c, "stop", exe, ctl) == nil || !loaded {
		t.Fatal("bootout failure ignored")
	}
	fail = ""
	exe += "-moved"
	act("stop", "print", "bootout") // no checkout and executable moved
	act("stop", "print")
	fail = "bootstrap"
	if loginAgent(c, "start", exe, ctl) == nil {
		t.Fatal("bootstrap failure ignored")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected login registration after failed bootstrap")
	}
	modified := append(data, ' ')
	if err := os.WriteFile(path, modified, 0600); err != nil {
		t.Fatal(err)
	}
	fail = ""
	calls = nil
	for _, action := range []string{"start", "stop"} {
		if loginAgent(c, action, exe, ctl) == nil || len(calls) != 0 {
			t.Fatalf("%s accepted modified plist", action)
		}
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, modified) {
		t.Fatal("modified plist was not preserved")
	}
	if err := loginAgent(c, "restart", exe, ctl); err == nil || len(calls) != 0 {
		t.Fatal("unsupported action reached launchctl")
	}
	c.Root += "\x01"
	if err := loginAgent(c, "start", exe, ctl); err == nil || len(calls) != 0 {
		t.Fatal("lossy XML path reached launchctl")
	}
}

func TestServicePlatform(t *testing.T) {
	switch runtime.GOOS {
	case "darwin":
	case "linux":
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
		if err := Service(Context{Root: t.TempDir(), DryRun: true}, "start"); err != nil {
			t.Fatalf("Linux dry-run preview failed: %v", err)
		}
	default:
		if err := Service(Context{DryRun: true}, "start"); err == nil {
			t.Fatal("expected macOS or Linux login service")
		}
	}
}

func TestDoctorServiceDiagnostic(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux-only status reporting check")
	}
	library := filepath.Join(t.TempDir(), "configured")
	config, runtimeDir := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("HOME", config)
	t.Setenv("PSH_ROOT", library)
	t.Setenv("PWD", config)
	t.Setenv("DSH_HOME", filepath.Join(t.TempDir(), "dsh"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "Fixture")
	t.Setenv("GIT_COMMITTER_NAME", "Fixture")
	t.Setenv("GIT_AUTHOR_EMAIL", "fixture@example.invalid")
	t.Setenv("GIT_COMMITTER_EMAIL", "fixture@example.invalid")
	if err := os.MkdirAll(library, 0700); err != nil {
		t.Fatal(err)
	}
	gitrun := func(args ...string) {
		t.Helper()
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir = library
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git fixture %s: %v %s", args, err, out)
		}
	}
	gitrun("init", "-q", "--bare", "origin")
	gitrun("init", "-q")
	gitrun("config", "psh.format", "1")
	gitrun("remote", "add", "origin", filepath.Join(library, "origin"))
	report, err := os.CreateTemp(t.TempDir(), "diagnostic")
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	if err := doctor(Context{Root: library}, report, true, func(c Context) error {
		if c.Root != library {
			t.Fatalf("wrong root: %s", c.Root)
		}
		return errors.New("private systemctl error")
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(report.Name())
	if err != nil || !strings.Contains(string(got), "Optional login service: unavailable; check psh service status") ||
		strings.Contains(string(got), "private systemctl error") {
		t.Fatalf("unexpected service diagnostic: %s, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(config, "systemd")); !os.IsNotExist(err) {
		t.Fatalf("doctor changed service configuration: %v", err)
	}
}
