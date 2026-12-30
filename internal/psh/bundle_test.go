package psh

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bundleDoc = "---\nname: example-2\ndescription: >-\n  多行\n  details: here\nmetadata: {version: 1}\n---\n# Body\n"

func bundleFile(t *testing.T, root, file string, data []byte) string {
	t.Helper()
	p := filepath.Join(root, file)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0700); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBundleRoundTrip(t *testing.T) {
	root := t.TempDir()
	source := bundleFile(t, root, "SKILL.md", []byte(strings.ReplaceAll(bundleDoc, "\n", "\r\n")))
	flat, err := ReadBundle(source)
	if err != nil || flat.Name != "example-2" || flat.Description != "多行 details: here" {
		t.Fatalf("flat skill: %+v, %v", flat, err)
	}
	for _, name := range []string{".DS_Store", "._SKILL.md"} {
		bundleFile(t, root, name, nil)
	}
	if b, err := ReadBundle(root); err != nil || b.Digest != flat.Digest {
		t.Fatalf("unexpected directory digest: %s, %v", b.Digest, err)
	}
	bundleFile(t, root, ".notes", nil)
	if b, err := ReadBundle(root); err != nil || b.Digest == flat.Digest {
		t.Fatalf("hidden file failed to trigger drift: %s, %v", b.Digest, err)
	}
	p := bundleFile(t, root, "scripts/run", []byte{0, 255, 2})
	b, err := ReadBundle(root)
	if err != nil || len(b.Files) != 3 || len(b.Digest) != 64 || b.Digest != b.Hash() {
		t.Fatalf("read bundle: %+v, %v", b, err)
	}
	st, err := os.Stat(p)
	if err != nil || b.Executable["scripts/run"] != (st.Mode()&0111 != 0) {
		t.Fatalf("incorrect executable bit: %v", err)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := b.Write(stage); err != nil {
		t.Fatal(err)
	}
	if err := b.Write(stage); err == nil {
		t.Fatal("accepted nonempty destination")
	}
	copy, err := ReadBundle(stage)
	if err != nil || copy.Digest != b.Digest || copy.Executable["scripts/run"] != b.Executable["scripts/run"] {
		t.Fatalf("round trip: %+v, %v", copy, err)
	}
	for name, data := range b.Files {
		if !bytes.Equal(copy.Files[name], data) {
			t.Fatalf("%q changed", name)
		}
	}
	b.Files["scripts/run"][0]++
	if b.Hash() == b.Digest {
		t.Fatal("digest failed to track byte change")
	}
}

func TestBundleInvalidManifest(t *testing.T) {
	root := t.TempDir()
	for _, yaml := range []string{
		"name: valid", "name: valid\ndescription: []", "name: [\ndescription: x",
		"description: ok", "name: a\nname: b\ndescription: ok", "name: a\ndescription: '   '",
		"name: valid\ndescription: " + strings.Repeat("字", 1025),
		"name: valid\ndescription: ok\n#" + strings.Repeat("x", maxFrontmatter),
	} {
		file := bundleFile(t, root, "flat.md", []byte("---\n"+yaml+"\n---\n"))
		if _, err := ReadBundle(file); err == nil {
			t.Fatalf("accepted invalid frontmatter %.60q", yaml)
		}
	}
	for _, bad := range []string{"", "A", "a_b", "-lead", "end-", "a--b", "a/b", "nul", strings.Repeat("x", 65)} {
		if validName(bad) {
			t.Errorf("accepted invalid name %q", bad)
		}
	}
}

func TestBundleRefusesUnsafePaths(t *testing.T) {
	for _, name := range []string{"../out", "a/./b", "/x", `a\b`, "C:/file", "con.txt", "AUX", "trailing.", "bad\nname", "scripts/.GIT/hooks/run", ".gitmodules", ".env.dev", "credentials.json", "id_ed25519", "key.pem"} {
		b := Bundle{Files: map[string][]byte{name: nil}}
		if err := b.Write(t.TempDir()); err == nil {
			t.Errorf("accepted path %q", name)
		}
	}
	b := Bundle{Files: map[string][]byte{"A/file": nil, "a/second": nil}}
	if err := b.Write(t.TempDir()); err == nil {
		t.Fatal("accepted case collision")
	}
	for _, name := range []string{".env", ".git-credentials", ".git/config", ".config/credentials.json", "a/b/.DS_Store", "._dir/file"} {
		root := t.TempDir()
		bundleFile(t, root, "SKILL.md", []byte(bundleDoc))
		bundleFile(t, root, name, nil)
		if _, err := ReadBundle(root); err == nil {
			t.Errorf("accepted %q or empty parent directory", name)
		}
	}
}

func TestBundleRefusesSymlinks(t *testing.T) {
	root := t.TempDir()
	source := bundleFile(t, root, "SKILL.md", []byte(bundleDoc))
	link := filepath.Join(root, "._link.md")
	if err := os.Symlink(source, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, p := range []string{root, link} {
		if _, err := ReadBundle(p); err == nil {
			t.Errorf("accepted symlink via %q", p)
		}
	}
}

func TestBundleLimitsAndSecrets(t *testing.T) {
	root := t.TempDir()
	for _, literal := range []string{"-----BEGIN OPENSSH PRIVATE KEY-----", "ghp_" + strings.Repeat("a", 30), `api_key="` + strings.Repeat("z", 24) + `"`} {
		file := bundleFile(t, root, "SKILL.md", []byte(bundleDoc+literal))
		if _, err := ReadBundle(file); err == nil || strings.Contains(err.Error(), literal) {
			t.Fatalf("missed or echoed secret: %v", err)
		}
	}
	bundleFile(t, root, "SKILL.md", []byte(bundleDoc))
	file := bundleFile(t, root, "huge", nil)
	if err := os.Truncate(file, maxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("accepted oversized attachment")
	}
}
