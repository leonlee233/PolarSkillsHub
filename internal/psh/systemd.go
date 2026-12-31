package psh

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// systemctl --user operates only on this user's manager. Preserve its session
// addresses (including XDG_RUNTIME_DIR for a rootless socket), never the
// caller's PATH, credentials or arbitrary environment.
func userSystemd(args ...string) (string, error) {
	env := []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	for _, name := range []string{"DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if value := os.Getenv(name); value != "" {
			if strings.ContainsAny(value, "\r\n\x00") {
				return "", errors.New("invalid systemd session address")
			}
			env = append(env, name+"="+value)
		}
	}
	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("systemctl --user %s exited %d; check systemd user session: %s",
				args[0], exit.ExitCode(), strings.TrimSpace(string(out)))
		}
		return "", errors.New("systemd --user unavailable; use psh watch in the foreground")
	}
	return strings.TrimSpace(string(out)), nil
}

// Properties are requested independently so a partially understood status can
// never be mistaken for ownership or successful startup.
func userUnitState(label string) (loaded, active, enabled, source string, err error) {
	out, err := userSystemd("show", label,
		"--property=LoadState", "--property=ActiveState", "--property=UnitFileState", "--property=FragmentPath")
	if err != nil {
		return "", "", "", "", err
	}
	return parseUserUnitState(out, label)
}

func parseUserUnitState(out, label string) (loaded, active, enabled, source string, err error) {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if len(values) == 4 && line == "" {
			continue // final newline emitted by systemctl
		}
		key, value, ok := strings.Cut(line, "=")
		if _, seen := values[key]; !ok || seen {
			return "", "", "", "", fmt.Errorf("invalid systemd state for %s", label)
		}
		values[key] = value
	}
	if len(values) != 4 {
		return "", "", "", "", fmt.Errorf("incomplete systemd state for %s", label)
	}
	loaded, active, enabled, source = values["LoadState"], values["ActiveState"], values["UnitFileState"], values["FragmentPath"]
	// Inactive fresh units legitimately report an empty UnitFileState and
	// FragmentPath. A loaded unit from a user unit file still has that file.
	if loaded == "" || active == "" {
		return "", "", "", "", fmt.Errorf("incomplete systemd state for %s", label)
	}
	return
}

func systemdUnitText(label, exe, root string) []byte {
	argv := []string{unitExec(exe, "watch", "--root", root)}
	return fmt.Appendf(nil,
		"# PolarSkillsHub %[1]s\n[Unit]\nDescription=PolarSkillsHub watcher\nStartLimitIntervalSec=0\nStartLimitBurst=0\n"+
			"[Service]\nType=simple\nExecStart=%[2]s\nEnvironment=GIT_TERMINAL_PROMPT=0 GCM_INTERACTIVE=Never SSH_ASKPASS_REQUIRE=never\n"+
			"Restart=on-failure\nRestartSec=30\n[Install]\nWantedBy=default.target\n", label, argv[0])
}

func unitExec(args ...string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `$$`, `%`, `%%`)
	for i, value := range args {
		args[i] = `"` + r.Replace(value) + `"`
	}
	return strings.Join(args, " ")
}

// A newly created unit must not stay enabled after a failed start. Only remove
// its file once the manager confirms that stopping/disabling succeeded; keep it
// for inspection when the manager is unreachable.
func rollbackNewSystemdUnit(label, path string) error {
	_, active, enabled, _, err := userUnitState(label)
	if err != nil {
		return fmt.Errorf("could not inspect the new systemd user service; left %s for review: %w", path, err)
	}
	var failures []error
	if active != "inactive" {
		if _, err := userSystemd("stop", label); err != nil {
			failures = append(failures, err)
		}
	}
	if enabled == "enabled" || enabled == "enabled-runtime" {
		if _, err := userSystemd("disable", label); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) != 0 {
		return errors.Join(append([]error{fmt.Errorf("could not stop and disable the new systemd user service; left %s for review", path)}, failures...)...)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if _, err := userSystemd("daemon-reload"); err != nil {
		return err
	}
	_, active, enabled, _, err = userUnitState(label)
	if err != nil {
		return err
	}
	if active != "inactive" || enabled == "enabled" || enabled == "enabled-runtime" {
		return errors.New("new systemd user service still appears active or enabled; inspect systemctl --user status")
	}
	return nil
}

func failedSystemdStart(cause error, label, path string, created bool) error {
	if !created {
		return cause
	}
	if err := rollbackNewSystemdUnit(label, path); err != nil {
		return errors.Join(cause, err)
	}
	return fmt.Errorf("%w; removed the new unit after the failed start", cause)
}

// systemdLogin reads only recognized PSH units. An unrelated file, a changed
// command, or registration from another path is not ours to replace/stop.
func systemdLogin(c Context, action string) error {
	if action != "start" && action != "stop" && action != "status" {
		return errors.New("expected service start, stop or status")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(exe) || !filepath.IsAbs(root) ||
		!utf8.ValidString(exe+root) || strings.ContainsAny(exe+root, "\x00\t\r\n") {
		return errors.New("service needs valid absolute executable and library paths without tabs or control characters")
	}
	if strings.ContainsAny(exe, "$%\"'\\") {
		return errors.New("systemd cannot safely execute this binary path; move psh to a path without quotes, dollar signs, percent signs or backslashes")
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return errors.New("cannot locate systemd user configuration directory")
	}
	if runtime.GOOS != "linux" {
		return errors.New("login service requires a Linux systemd user manager")
	}
	hash := sha256.Sum256([]byte(root))
	label := fmt.Sprintf("com.leonlee233.psh.%x.service", hash[:8])
	path, err := installPath(filepath.Join(configDir, "systemd", "user", label))
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if exists {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular systemd user unit: %s", path)
		}
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(old, fmt.Appendf(nil, "# PolarSkillsHub %s\n", label)) ||
			!bytes.HasSuffix(old, []byte("\nRestart=on-failure\nRestartSec=30\n[Install]\nWantedBy=default.target\n")) {
			return errors.New("unrecognized systemd user unit; left untouched")
		}
		// Exact comparison would not catch edits to a different executable or a
		// root. Compare against both saved values, including in dry-run and stop.
		e, r := savedServicePaths(old)
		if e == "" || r == "" || !bytes.Equal(old, systemdUnitText(label, e, r)) {
			return errors.New("unrecognized systemd user unit; left untouched")
		}
		if action == "start" && e != exe {
			return errors.New("service uses a different executable; stop it before starting again")
		}
	}
	_, savedRoot := savedServicePaths(mustReadService(path))
	if exists && savedRoot != root {
		return errors.New("service belongs to a different library")
	}
	if !exists && action != "start" {
		return errors.New("no recognized PSH service for this library")
	}
	if c.DryRun {
		fmt.Printf("Preview: systemd user service %s for %s (%s)\n", action, root, path)
		return nil
	}
	loaded, active, enabled, source, err := userUnitState(label)
	if err != nil {
		return err
	}
	if exists && source != "" && source != path {
		return errors.New("systemd registered this label from a different unit path")
	}
	if !exists && loaded != "not-found" {
		return errors.New("systemd label already registered; left untouched")
	}
	if !exists && loaded == "not-found" && source != "" {
		return errors.New("systemd label has an unexpected source; left untouched")
	}
	switch action {
	case "status":
		fmt.Printf("PSH service: loaded=%t, active=%t, login=%t (%s, %s)\n",
			loaded != "not-found", active != "inactive", enabled == "enabled", path, loaded)
		return nil
	case "stop":
		if active != "inactive" {
			if _, err := userSystemd("stop", label); err != nil {
				return err
			}
		}
		if enabled != "disabled" {
			if _, err := userSystemd("disable", label); err != nil {
				return err
			}
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		_, live, scheduled, _, err := userUnitState(label)
		if err != nil {
			return err
		}
		if live != "inactive" || (scheduled == "enabled" || scheduled == "enabled-runtime") {
			return errors.New("systemd user service still loaded or enabled; inspect systemctl --user status")
		}
		fmt.Println("PSH service stopped.")
		return nil
	case "start":
		hadFile := exists
		if !hadFile {
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			if err := os.WriteFile(path, systemdUnitText(label, exe, root), 0600); err != nil {
				_ = os.Remove(path)
				return err
			}
			exists = true
		}
		if _, err := userSystemd("daemon-reload"); err != nil {
			if !hadFile {
				if removeErr := os.Remove(path); removeErr != nil {
					return errors.Join(err, removeErr)
				}
			}
			return err
		}
		_, enableErr := userSystemd("enable", "--now", label)
		_, active, enabled, _, stateErr := userUnitState(label)
		if enableErr != nil {
			return failedSystemdStart(errors.Join(enableErr, stateErr), label, path, !hadFile)
		}
		if stateErr != nil {
			return failedSystemdStart(stateErr, label, path, !hadFile)
		}
		if active != "active" || (enabled != "enabled" && enabled != "enabled-runtime") {
			return failedSystemdStart(errors.New("systemd user service did not become enabled and active"), label, path, !hadFile)
		}
		fmt.Println("PSH service enabled; starts with the user manager:", path)
		return nil
	}
	return errors.New("unsupported service action")
}

// Parse only the two prequoted path fields produced above. No shell execution
// or inference about arbitrary unit files; caller re-validates exact contents.
func savedServicePaths(old []byte) (string, string) {
	_, rest, ok := bytes.Cut(old, []byte("\nExecStart="))
	if !ok {
		return "", ""
	}
	line, _, ok := bytes.Cut(rest, []byte("\n"))
	if !ok {
		return "", ""
	}
	values, ok := decodeQuotedArgs(string(line))
	if !ok || len(values) != 4 || values[1] != "watch" || values[2] != "--root" {
		return "", ""
	}
	return values[0], values[3]
}

func decodeQuotedArgs(line string) ([]string, bool) {
	values := []string{}
	for len(line) > 0 {
		if line[0] != '"' {
			return nil, false
		}
		var value strings.Builder
		var done bool
		for i := 1; i < len(line); i++ {
			if line[i] == '"' {
				line = line[i+1:]
				if line != "" && line[0] != ' ' {
					return nil, false
				}
				line = strings.TrimPrefix(line, " ")
				done = true
				break
			}
			if line[i] == '\\' {
				i++
				if i >= len(line) || !strings.ContainsRune(`"%\`, rune(line[i])) {
					return nil, false
				}
			} else if line[i] == '%' || line[i] == '$' {
				if i+1 >= len(line) || line[i+1] != line[i] {
					return nil, false
				}
				i++
			}
			value.WriteByte(line[i])
		}
		if !done || strings.ContainsAny(value.String(), "\x00\r\n") {
			return nil, false
		}
		values = append(values, value.String())
	}
	return values, true
}

func mustReadService(path string) []byte {
	content, _ := os.ReadFile(path)
	return content
}
