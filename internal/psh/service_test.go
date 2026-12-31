package psh

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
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
