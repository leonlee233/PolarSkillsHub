package psh

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// Service registers watch for this library in the current user's GUI session.
// Neither status nor stop needs a working checkout (it may have been moved).
func Service(c Context, action string) error {
	if runtime.GOOS == "linux" {
		return systemdLogin(c, action)
	}
	if runtime.GOOS != "darwin" {
		return errors.New("login service requires macOS; use psh watch in the foreground")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return loginAgent(c, action, exe, func(args ...string) error {
		out, err := exec.Command("/bin/launchctl", args...).CombinedOutput()
		if err == nil {
			return nil
		}
		// launchctl print returns 113 for an unknown service in a valid domain.
		if e, ok := err.(*exec.ExitError); ok && args[0] == "print" && e.ExitCode() == 113 {
			return os.ErrNotExist
		}
		return fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	})
}

// launchd discards stdout/stderr by default. Use the watcher's local status,
// not an ever-growing log of paths or Git output. Never persist the caller's env.
func agentPlist(label, exe, root string) []byte {
	var args bytes.Buffer
	for _, value := range []string{exe, "watch", "--root", root} {
		args.WriteString("<string>")
		xml.EscapeText(&args, []byte(value))
		args.WriteString("</string>")
	}
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array>%s</array>
<key>EnvironmentVariables</key><dict>
<key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
<key>GIT_TERMINAL_PROMPT</key><string>0</string>
<key>GCM_INTERACTIVE</key><string>Never</string>
<key>SSH_ASKPASS_REQUIRE</key><string>never</string>
</dict>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><true/>
<key>ThrottleInterval</key><integer>30</integer>
</dict></plist>
`, label, args.String())
}

func loginAgent(c Context, action, exe string, ctl func(...string) error) error {
	if action != "start" && action != "stop" && action != "status" {
		return errors.New("expected service start, stop or status")
	}
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(root))
	label := fmt.Sprintf("com.leonlee233.psh.%x", sum[:8])
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	target := domain + "/" + label
	path, err := installPath(filepath.Join(home, "Library", "LaunchAgents", label+".plist"))
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	data := agentPlist(label, exe, root)
	if exists {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular LaunchAgent: %s", path)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	}
	// Check paths round-trip through XML. A moved executable must not prevent
	// stopping the agent; leave hand-edited or unrelated plists untouched.
	var p struct {
		Args []string `xml:"dict>array>string"`
	}
	if xml.Unmarshal(data, &p) != nil || len(p.Args) != 4 || p.Args[3] != root || !bytes.Equal(data, agentPlist(label, p.Args[0], root)) {
		return fmt.Errorf("invalid or unrecognized LaunchAgent: %s", path)
	}
	if action == "start" && p.Args[0] != exe {
		return errors.New("service uses a different executable; stop it before starting again")
	}
	if !utf8.ValidString(exe+root) || strings.ContainsAny(exe+root, "\x00\r\n") || !filepath.IsAbs(exe) || !filepath.IsAbs(root) {
		return errors.New("service needs valid absolute executable and library paths without control characters")
	}
	if c.DryRun {
		fmt.Printf("Preview: service %s for %s (%s)\n", action, root, path)
		return nil
	}
	err = ctl("print", target)
	loaded := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	switch action {
	case "start":
		if loaded && !exists {
			return fmt.Errorf("service label already in use: %s", target)
		}
		if !exists {
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			_, err = f.Write(data)
			if err = errors.Join(err, f.Close()); err != nil {
				return errors.Join(err, os.Remove(path))
			}
		}
		if !loaded {
			if err := ctl("bootstrap", domain, path); err != nil {
				if !exists {
					return errors.Join(err, os.Remove(path))
				}
				return err
			}
		}
		fmt.Println("PSH service loaded; starts at login:", path)
	case "stop":
		if loaded {
			if !exists {
				return fmt.Errorf("cannot verify ownership of %s without %s", target, path)
			}
			if err := ctl("bootout", target); err != nil {
				return err
			}
		}
		if exists {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		fmt.Println("PSH service stopped.")
	case "status":
		fmt.Printf("PSH service: loaded=%t, login=%t (%s)\n", loaded, exists, path)
	}
	return nil
}
