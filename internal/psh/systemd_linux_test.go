//go:build linux

package psh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func checkSystemdUnit(t *testing.T, exe, library string) error {
	t.Helper()
	if _, err := exec.LookPath("systemd-analyze"); err != nil {
		t.Skip("systemd-analyze is not installed")
	}
	dir := t.TempDir()
	// A deliberately isolated dependency graph; no system targets are loaded.
	// This preserves offline semantic verification and does not start a unit.
	for _, target := range []string{"sysinit.target", "basic.target", "shutdown.target", "slices.target"} {
		text := "[Unit]\nDescription=PSH offline unit validation\nDefaultDependencies=no\n"
		if err := os.WriteFile(filepath.Join(dir, target), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	label := "com.leonlee233.psh.0123456789abcdef.service"
	unit := filepath.Join(dir, label)
	if err := os.WriteFile(unit, systemdUnitText(label, exe, library), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("systemd-analyze", "verify", "--man=no", "--generators=no", unit)
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "XDG_RUNTIME_DIR=" + dir,
		"SYSTEMD_UNIT_PATH=" + dir + ":", "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native unit verification: %v: %s", err, out)
	}
	if strings.Contains(string(out), label) {
		t.Fatalf("native verifier reported this generated unit: %s", out)
	}
	return nil
}

func TestSystemdGeneratedUnitSyntax(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin with spaces")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "psh")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, `skills & "设备" $X %s`) + `\quoted`
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	checkSystemdUnit(t, exe, root)
}

func TestSystemdOrdinaryPathsStillLoad(t *testing.T) {
	dir := t.TempDir()
	library := filepath.Join(dir, "library")
	if err := os.Mkdir(library, 0700); err != nil {
		t.Fatal(err)
	}
	checkSystemdUnit(t, "/usr/bin/true", library)
}
