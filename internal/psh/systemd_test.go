package psh

import (
	"bytes"
	"strings"
	"testing"
)

func TestSystemdPrequotedArgs(t *testing.T) {
	exe := `/opt/PSH 工具/"bin" $HOME %h\psh`
	root := `/srv/skills & "notes" $X %s\quoted`
	data := systemdUnitText("com.leonlee233.psh.0123.service", exe, root)
	gotExe, gotRoot := savedServicePaths(data)
	if gotExe != exe || gotRoot != root {
		t.Fatalf("path did not round trip: %q != %q or %q != %q", gotExe, exe, gotRoot, root)
	}
	if !bytes.Contains(data, []byte("ExecStart=\"/opt/PSH ")) ||
		!bytes.Equal(data, systemdUnitText("com.leonlee233.psh.0123.service", gotExe, gotRoot)) ||
		!strings.Contains(string(data), `\$HOME`) || !strings.Contains(string(data), `%%h`) {
		t.Fatalf("unexpected unit quoting: %s", data)
	}
	for name, original := range map[string]func() []byte{
		"unwanted flag": func() []byte { return bytes.Replace(data, []byte("watch"), []byte("watch --extra"), 1) },
		"extra exec": func() []byte { return append(bytes.Clone(data), []byte("ExecStart=/bin/false\n")...) },
		"shell expansion": func() []byte { return bytes.Replace(data, []byte("--root"), []byte("--root=absolute"), 1) },
		"comment": func() []byte { return append([]byte("# "), data...) },
		"newline": func() []byte { return bytes.Replace(data, []byte("ExecStart"), []byte("ExecStart=/bin/true\nExecStart"), 1) },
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
