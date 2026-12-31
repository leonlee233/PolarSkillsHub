package psh

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemdStateOutput(t *testing.T) {
	if _, _, _, _, err := parseUserUnitState("", "probe.service"); err == nil {
		t.Fatal("accepted an empty manager response")
	}
	load, active, enabled, source, err := parseUserUnitState("LoadState=not-found\nActiveState=inactive\nFragmentPath=\nUnitFileState=\n", "probe.service")
	if err != nil || load != "not-found" || active != "inactive" || enabled != "" || source != "" {
		t.Fatalf("unexpected fresh-unit state: %q %q %q %q %v", load, active, enabled, source, err)
	}
	_, _, _, _, err = parseUserUnitState("LoadState=loaded\nActiveState=active\nFragmentPath=/a\nFragmentPath=/b\n", "probe.service")
	if err == nil {
		t.Fatal("accepted conflicting unit fragments")
	}
	_, _, _, _, err = parseUserUnitState("LoadState=not-found\nActiveState=inactive\nUnitFileState=\nFragmentPath=\n", "probe.service")
	if err != nil {
		t.Fatalf("fresh inactive unit rejected with trailing newline: %v", err)
	}
	if _, _, _, _, err := parseUserUnitState("LoadState=loaded\nActiveState=active\nUnitFileState=\nFragmentPath=\n", "probe.service"); err != nil {
		t.Fatalf("valid memory-only unit: %v", err)
	}
}

func TestSystemdRejectsMalformedManagerResultWithoutOSProbe(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("TZ", "UTC")
	t.Setenv("PATH", bin)
	// Only this test invokes our own shim, never a system service manager.
	for name, response := range map[string]string{
		"exit":       "printf '%s\\n' 'LoadState=loaded' 'ActiveState=failed' >&2; exit 7",
		"duplicates": "printf '%s\\n' 'LoadState=loaded' 'LoadState=loaded' 'ActiveState=active'; exit 0",
		"garbage":    "printf '%s\\n' 'LoadState=loaded' 'ActiveState=active' 'Unexpected=secret input'; exit 0",
	} {
		script := "#!/bin/sh\n" + response + "\n"
		if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		if _, _, _, _, err := userUnitState("com.leonlee233.psh.0000000000000000.service"); err == nil {
			t.Errorf("%s: invalid output accepted", name)
		}
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "bad\naddress")
	_, err := userSystemd("daemon-reload")
	if err == nil || strings.Contains(err.Error(), "bad") {
		t.Fatalf("invalid bus address was accepted or leaked: %v", err)
	}
	_, _, _, _, err = userUnitState("com.leonlee233.psh.0000000000000000.service")
	if err == nil || strings.Contains(err.Error(), "bad") {
		t.Fatalf("invalid bus address was accepted or leaked by show: %v", err)
	}
}

func TestSystemdPrequotedArgs(t *testing.T) {
	exe := `/opt/PSH 工具/bin` + `\quoted\psh`
	unsafe := `/bin/$HOME`
	root := `/srv/skills & "notes" $X %s\quoted`
	data := systemdUnitText("com.leonlee233.psh.0123.service", unsafe, root)
	gotExe, gotRoot := savedServicePaths(data)
	if gotExe != unsafe || gotRoot != root {
		t.Fatalf("path did not round trip: %q != %q or %q != %q", gotExe, unsafe, gotRoot, root)
	}
	if !bytes.Contains(data, []byte("ExecStart=\"/bin/$$HOME\"")) ||
		!bytes.Equal(data, systemdUnitText("com.leonlee233.psh.0123.service", gotExe, gotRoot)) ||
		!strings.Contains(string(data), `$$HOME`) || !strings.Contains(string(data), `$$X`) || !strings.Contains(string(data), `%%s`) {
		t.Fatalf("unexpected unit quoting: %s", data)
	}
	if gotExe, gotRoot := savedServicePaths(systemdUnitText("com.leonlee233.psh.0123.service", exe, root)); gotExe != exe || gotRoot != root {
		t.Fatalf("application path did not round trip: %q, %q", gotExe, gotRoot)
	}
	for name, original := range map[string]func() []byte{
		"unwanted flag":   func() []byte { return bytes.Replace(data, []byte("watch"), []byte("watch --extra"), 1) },
		"extra exec":      func() []byte { return append(bytes.Clone(data), []byte("ExecStart=/bin/false\n")...) },
		"shell expansion": func() []byte { return bytes.Replace(data, []byte("--root"), []byte("--root=absolute"), 1) },
		"comment":         func() []byte { return append([]byte("# "), data...) },
		"newline": func() []byte {
			return bytes.Replace(data, []byte("ExecStart"), []byte("ExecStart=/bin/true\nExecStart"), 1)
		},
	} {
		split := bytes.SplitN(original(), []byte("\n"), 2)
		exe, root := savedServicePaths(original())
		if len(split) > 1 && exe != "" && root != "" && bytes.Equal(original(), systemdUnitText("com.leonlee233.psh.0123.service", exe, root)) {
			t.Fatalf("unit edit %s passed exact verification", name)
		}
	}
	for _, line := range []string{`"abc" tail`, `abc`, `"abc\q"`, `"abc`} {
		if _, ok := decodeQuotedArgs(line); ok {
			t.Errorf("malformed quoted argument accepted: %q", line)
		}
	}
}
