//go:build linux

package psh

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSystemd is an isolated manager shim. Tests point PATH at this script and
// never invoke the host's systemctl or register a unit with its user manager.
type fakeSystemd struct {
	config  string
	runtime string
	path    string
	label   string
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func newFakeSystemd(t *testing.T, root string) *fakeSystemd {
	t.Helper()
	base := t.TempDir()
	config := filepath.Join(base, "config")
	runtime := filepath.Join(base, "runtime")
	bin := filepath.Join(base, "bin")
	for _, dir := range []string{config, runtime, bin} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256([]byte(root))
	label := fmt.Sprintf("com.leonlee233.psh.%x.service", sum[:8])
	unit := filepath.Join(config, "systemd", "user", label)
	script := fmt.Sprintf(`#!/bin/sh
set -eu
state="${XDG_RUNTIME_DIR:?}"
printf '%%s\n' "$*" >> "$state/calls"
if [ "${1:-}" = "--user" ]; then shift; fi
cmd="${1:-}"
shift
unit=%s
label=%s
case "$cmd" in
  show)
    [ "$#" -ge 1 ] || exit 92
    [ "$1" = "$label" ] || exit 93
    if [ -f "$unit" ]; then
      load=loaded
      if [ -f "$state/unit_state" ]; then unitfile=$(cat "$state/unit_state"); elif [ -f "$state/enabled" ] && [ "$(cat "$state/enabled")" = 1 ]; then unitfile=enabled; else unitfile=disabled; fi
      fragment="$unit"
    else
      load=not-found; unitfile=''; fragment=''
    fi
    active=inactive
    if [ -f "$state/active" ]; then active=$(cat "$state/active"); fi
    printf 'LoadState=%%s\nActiveState=%%s\nUnitFileState=%%s\nFragmentPath=%%s\n' "$load" "$active" "$unitfile" "$fragment"
    ;;
  daemon-reload)
    if [ -f "$state/fail_reload" ]; then echo 'synthetic discovery failure' >&2; exit 1; fi
    ;;
  enable)
    [ "$#" -eq 2 ] && [ "$1" = "--now" ] && [ "$2" = "$label" ] || exit 96
    [ -f "$unit" ] || { echo 'unit file missing' >&2; exit 91; }
    if [ -f "$state/enable_fail_first" ]; then
      rm "$state/enable_fail_first"
      printf 1 > "$state/enabled"
      printf active > "$state/active"
      echo 'synthetic registration failure' >&2
      exit 1
    fi
    mode=ok
    if [ -f "$state/enable_mode" ]; then mode=$(cat "$state/enable_mode"); fi
    case "$mode" in
      ok) printf 1 > "$state/enabled"; printf active > "$state/active" ;;
      ok-inactive) printf 1 > "$state/enabled"; printf inactive > "$state/active" ;;
      fail-created) printf 1 > "$state/enabled"; printf failed > "$state/active"; echo 'synthetic start failure' >&2; exit 1 ;;
      active-disabled) printf 0 > "$state/enabled"; printf active > "$state/active" ;;
      *) echo 'unexpected fake enable mode' >&2; exit 94 ;;
    esac
    ;;
  stop)
    [ "$#" -eq 1 ] && [ "$1" = "$label" ] || exit 95
    if [ -f "$state/fail_stop" ]; then echo 'synthetic stop failure' >&2; exit 1; fi
    printf inactive > "$state/active"
    ;;
  disable)
    [ "$#" -eq 1 ] && [ "$1" = "$label" ] || exit 95
    if [ -f "$state/fail_disable" ]; then echo 'synthetic disable failure' >&2; exit 1; fi
    printf 0 > "$state/enabled"
    if [ -f "$state/fail_disable_once" ]; then
      rm "$state/fail_disable_once"
      printf disabled > "$state/unit_state"
      echo 'synthetic delayed disable' >&2
      exit 1
    fi
    ;;
  *)
    echo "unexpected systemctl command: $cmd" >&2
    exit 99
    ;;
esac
`, shellQuote(unit), shellQuote(label))
	if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("HOME", base)
	t.Setenv("PATH", bin)
	return &fakeSystemd{config: config, runtime: runtime, path: unit, label: label}
}

func (f *fakeSystemd) writeState(t *testing.T, active string, enabled bool) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.runtime, "active"), []byte(active), 0600); err != nil {
		t.Fatal(err)
	}
	value := "0"
	if enabled {
		value = "1"
	}
	if err := os.WriteFile(filepath.Join(f.runtime, "enabled"), []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeSystemd) state(t *testing.T) (string, bool) {
	t.Helper()
	active, err := os.ReadFile(filepath.Join(f.runtime, "active"))
	if err != nil {
		active = []byte("inactive")
	}
	enabled, err := os.ReadFile(filepath.Join(f.runtime, "enabled"))
	if err != nil {
		return string(active), false
	}
	return string(active), string(enabled) == "1"
}

func (f *fakeSystemd) calls(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.runtime, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (f *fakeSystemd) writeUnit(t *testing.T, exe, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.path, systemdUnitText(f.label, exe, root), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSystemdFakeManagerLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	unrelated := filepath.Join(f.config, "systemd", "user", "unrelated.service")
	unrelatedText := []byte("[Unit]\nDescription=unrelated synthetic unit\n")
	if err := os.MkdirAll(filepath.Dir(unrelated), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, unrelatedText, 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := systemdLogin(Context{Root: root}, "start"); err != nil {
		t.Fatalf("start: %v", err)
	}
	data, err := os.ReadFile(f.path)
	if err != nil || !bytes.Equal(data, systemdUnitText(f.label, exe, root)) {
		t.Fatalf("unexpected generated unit: %v", err)
	}
	if active, enabled := f.state(t); active != "active" || !enabled {
		t.Fatalf("after start: active=%q enabled=%t", active, enabled)
	}
	if err := systemdLogin(Context{Root: root}, "start"); err != nil {
		t.Fatalf("idempotent start: %v", err)
	}
	if err := systemdLogin(Context{Root: root}, "status"); err != nil {
		t.Fatalf("status: %v", err)
	}
	if err := systemdLogin(Context{Root: root}, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("unit file remains after stop: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || enabled {
		t.Fatalf("after stop: active=%q enabled=%t", active, enabled)
	}
	if got, err := os.ReadFile(unrelated); err != nil || !bytes.Equal(got, unrelatedText) {
		t.Fatalf("unrelated unit was changed: %v", err)
	}
	calls := f.calls(t)
	for _, want := range []string{"show " + f.label + " --property=LoadState", "daemon-reload", "enable --now " + f.label, "stop " + f.label, "disable " + f.label} {
		if !strings.Contains(calls, want) {
			t.Errorf("manager calls do not contain %q:\n%s", want, calls)
		}
	}
}

func TestSystemdFakeStartRollback(t *testing.T) {
	for _, tc := range []struct {
		name, mode   string
		stopped, off bool
	}{
		{name: "failed start after enable", mode: "fail-created", stopped: true, off: true},
		{name: "no active unit after enable", mode: "ok-inactive", stopped: false, off: true},
		{name: "active but not enabled", mode: "active-disabled", stopped: true, off: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "library")
			f := newFakeSystemd(t, root)
			if err := os.WriteFile(filepath.Join(f.runtime, "enable_mode"), []byte(tc.mode), 0600); err != nil {
				t.Fatal(err)
			}
			err := systemdLogin(Context{Root: root}, "start")
			if err == nil || !strings.Contains(err.Error(), "removed the new unit after the failed start") {
				t.Fatalf("start error = %v", err)
			}
			if _, statErr := os.Lstat(f.path); !os.IsNotExist(statErr) {
				t.Fatalf("new unit remains after failed start: %v", statErr)
			}
			if active, enabled := f.state(t); active != "inactive" || enabled {
				t.Fatalf("rollback state: active=%q enabled=%t", active, enabled)
			}
			calls := f.calls(t)
			if strings.Contains(calls, "disable "+f.label) != tc.off {
				t.Fatalf("disable invoked=%t, expected %t:\n%s", !tc.off, tc.off, calls)
			}
			hasStop := strings.Contains(calls, "stop "+f.label)
			if hasStop != tc.stopped {
				t.Fatalf("stop called=%t, want %t:\n%s", hasStop, tc.stopped, calls)
			}
			if got := strings.Count(calls, "daemon-reload"); got != 2 {
				t.Fatalf("daemon-reload count = %d, want 2:\n%s", got, calls)
			}
		})
	}
}

func TestSystemdFakeStartKeepsUnitWhenRollbackFails(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	for name, value := range map[string]string{"enable_mode": "fail-created", "fail_stop": "1"} {
		if err := os.WriteFile(filepath.Join(f.runtime, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	err := systemdLogin(Context{Root: root}, "start")
	if err == nil || !strings.Contains(err.Error(), "left") || !strings.Contains(err.Error(), "review") {
		t.Fatalf("start error = %v", err)
	}
	if _, statErr := os.Lstat(f.path); statErr != nil {
		t.Fatalf("unit file was not kept for review: %v", statErr)
	}
	if active, enabled := f.state(t); active != "failed" || enabled {
		t.Fatalf("failed rollback discarded manager state: active=%q enabled=%t", active, enabled)
	}
}

func TestSystemdFakeStopAfterExecutableMove(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	oldExe := filepath.Join(t.TempDir(), "old", "psh")
	f.writeUnit(t, oldExe, root)
	f.writeState(t, "active", true)
	if err := systemdLogin(Context{Root: root}, "start"); err == nil || !strings.Contains(err.Error(), "different executable") {
		t.Fatalf("start with moved executable: %v", err)
	}
	if active, enabled := f.state(t); active != "active" || !enabled {
		t.Fatalf("failed start changed the manager: active=%q enabled=%t", active, enabled)
	}
	if err := systemdLogin(Context{Root: root}, "stop"); err != nil {
		t.Fatalf("stop after move: %v", err)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("unit file remains after stop: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || enabled {
		t.Fatalf("after stop: active=%q enabled=%t", active, enabled)
	}
}

func TestSystemdFakeStopKeepsUnitWhenDisableFails(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.writeUnit(t, exe, root)
	f.writeState(t, "active", true)
	if err := os.WriteFile(filepath.Join(f.runtime, "fail_disable"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := systemdLogin(Context{Root: root}, "stop"); err == nil || !strings.Contains(err.Error(), "synthetic disable failure") {
		t.Fatalf("stop error: %v", err)
	}
	if got, err := os.ReadFile(f.path); err != nil || !bytes.Equal(got, systemdUnitText(f.label, exe, root)) {
		t.Fatalf("stop failed without disabling; unit should be retained: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || !enabled {
		t.Fatalf("stop changed manager state after disabling failed: active=%q enabled=%t", active, enabled)
	}
}

func TestSystemdFakeStopResetsFailedUnit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.writeUnit(t, exe, root)
	f.writeState(t, "failed", true)
	if err := systemdLogin(Context{Root: root}, "stop"); err != nil {
		t.Fatalf("stop of failed unit: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || enabled {
		t.Fatalf("after stop: active=%q enabled=%t", active, enabled)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("unit file remains after stopping failed unit: %v", err)
	}
}

func TestSystemdRefusesUnrelatedOrEditedUnits(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	exe := filepath.Join(t.TempDir(), "psh")
	for name, data := range map[string]string{
		"unrelated": "[Unit]\nDescription=Synthetic foreign unit\n",
		"edited":    "# edited by the user\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeSystemd(t, root)
			f.writeUnit(t, exe, root)
			if err := os.WriteFile(f.path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			for _, action := range []string{"start", "status", "stop"} {
				err := systemdLogin(Context{Root: root}, action)
				if err == nil || !strings.Contains(err.Error(), "unrecognized systemd user unit") {
					t.Fatalf("%s: error %v", action, err)
				}
			}
			got, err := os.ReadFile(f.path)
			if err != nil || string(got) != data {
				t.Fatalf("unit file changed: %q, %v", got, err)
			}
			if _, err := os.Lstat(filepath.Join(f.runtime, "calls")); os.IsNotExist(err) {
				return // refused before manager access
			}
			t.Fatal("unrecognized unit reached the manager")
		})
	}
}

func TestSystemdFakeStartReloadFailurePreservesExistingUnit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	for name, existing := range map[string]bool{"new-unit": false, "previously-enabled": true} {
		t.Run(name, func(t *testing.T) {
			f := newFakeSystemd(t, root)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if existing {
				f.writeUnit(t, exe, root)
				f.writeState(t, "active", true)
			}
			if err := os.WriteFile(filepath.Join(f.runtime, "fail_reload"), []byte("1"), 0600); err != nil {
				t.Fatal(err)
			}
			err = systemdLogin(Context{Root: root}, "start")
			if err == nil || !strings.Contains(err.Error(), "synthetic discovery failure") {
				t.Fatalf("start error = %v", err)
			}
			if !existing {
				if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
					t.Fatalf("new failed unit was retained: %v", err)
				}
				return
			}
			if active, enabled := f.state(t); active != "active" || !enabled {
				t.Fatalf("failed reload changed existing service: active=%q enabled=%t", active, enabled)
			}
			if data, err := os.ReadFile(f.path); err != nil || !bytes.Equal(data, systemdUnitText(f.label, exe, root)) {
				t.Fatalf("failed reload changed the existing unit file: %v", err)
			}
		})
	}
}

func TestSystemdFakeStartRegistrationFailureCanBeReenabled(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.writeUnit(t, exe, root)
	f.writeState(t, "active", true)
	if err := os.WriteFile(filepath.Join(f.runtime, "enable_fail_first"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := systemdLogin(Context{Root: root}, "start"); err == nil || !strings.Contains(err.Error(), "synthetic registration failure") {
		t.Fatalf("failed existing start: %v", err)
	}
	if data, err := os.ReadFile(f.path); err != nil || !bytes.Equal(data, systemdUnitText(f.label, exe, root)) {
		t.Fatalf("registration failure dropped existing unit: %v", err)
	}
	if active, enabled := f.state(t); active != "active" || !enabled {
		t.Fatalf("registration failure changed existing service: active=%q enabled=%t", active, enabled)
	}
	if err := systemdLogin(Context{Root: root}, "start"); err != nil {
		t.Fatalf("retry existing start: %v", err)
	}
	if active, enabled := f.state(t); active != "active" || !enabled {
		t.Fatalf("retry did not leave service running: active=%q enabled=%t", active, enabled)
	}
}

func TestSystemdFakeStopDisableFailureCanBeRetried(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	f := newFakeSystemd(t, root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.writeUnit(t, exe, root)
	f.writeState(t, "active", true)
	if err := os.WriteFile(filepath.Join(f.runtime, "fail_disable_once"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := systemdLogin(Context{Root: root}, "stop"); err == nil || !strings.Contains(err.Error(), "synthetic delayed disable") {
		t.Fatalf("first stop error: %v", err)
	}
	if data, err := os.ReadFile(f.path); err != nil || !bytes.Equal(data, systemdUnitText(f.label, exe, root)) {
		t.Fatalf("unreported disable failure removed the unit file: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || enabled {
		t.Fatalf("unit state after ambiguous disable: active=%q enabled=%t", active, enabled)
	}
	if err := systemdLogin(Context{Root: root}, "stop"); err != nil {
		t.Fatalf("stop retry: %v", err)
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatalf("second stop left the unit file: %v", err)
	}
	if active, enabled := f.state(t); active != "inactive" || enabled {
		t.Fatalf("second stop left manager state: active=%q enabled=%t", active, enabled)
	}
}
