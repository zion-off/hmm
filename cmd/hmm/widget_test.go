package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadWidgetInput(t *testing.T) {
	in, err := readWidgetInput(strings.NewReader("grep -i \x00\"TODO\" ./src\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if in.left != "grep -i " || in.right != "\"TODO\" ./src" {
		t.Fatalf("halves = %+v", in)
	}
	line := in.line()
	if line.Text != `grep -i "TODO" ./src` || line.Cursor != 8 {
		t.Fatalf("line = %+v", line)
	}
}

func TestReadWidgetInputRejections(t *testing.T) {
	cases := []struct{ name, input string }{
		{"empty", ""},
		{"missing final NUL", "left\x00right"},
		{"one field only", "left\x00"},
		{"three fields", "a\x00b\x00c\x00"},
		{"invalid utf-8 in left", "\xff\x00ok\x00"},
		{"invalid utf-8 in right", "ok\x00\xff\x00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := readWidgetInput(strings.NewReader(tc.input)); err == nil {
				t.Fatal("accepted invalid widget input")
			}
		})
	}
}

func TestWidgetCursorIsTheByteLengthOfTheLeftHalf(t *testing.T) {
	in, err := readWidgetInput(strings.NewReader("grep 'туды' \x00x\x00"))
	if err != nil {
		t.Fatal(err)
	}
	line := in.line()
	if line.Cursor != len("grep 'туды' ") {
		t.Fatalf("cursor = %d, want the byte length %d", line.Cursor, len("grep 'туды' "))
	}
}

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	return home
}

func TestWidgetBindingsDefaultToStockKeys(t *testing.T) {
	isolateHome(t)
	var out, errb bytes.Buffer
	if got := runWidget([]string{"--bindings"}, &out, &errb); got != exitOK {
		t.Fatalf("exit = %d, stderr = %q", got, errb.String())
	}
	if got, want := out.String(), "^Xo\x00^Xx\x00"; got != want {
		t.Fatalf("bindings = %q, want %q", got, want)
	}
}

func TestWidgetBindingsReadTheSettingsFile(t *testing.T) {
	home := isolateHome(t)
	dir := filepath.Join(home, ".config", "hmm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[zsh]\npick_key = '^Kp'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if got := runWidget([]string{"--bindings"}, &out, &errb); got != exitOK {
		t.Fatalf("exit = %d, stderr = %q", got, errb.String())
	}
	if got, want := out.String(), "^Kp\x00^Xx\x00"; got != want {
		t.Fatalf("bindings = %q, want %q", got, want)
	}
}

func TestWidgetBindingsFallBackOnInvalidSettings(t *testing.T) {
	home := isolateHome(t)
	dir := filepath.Join(home, ".config", "hmm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("this is not toml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if got := runWidget([]string{"--bindings"}, &out, &errb); got != exitOK {
		t.Fatalf("exit = %d", got)
	}
	if got, want := out.String(), "^Xo\x00^Xx\x00"; got != want {
		t.Fatalf("bindings = %q, want the defaults", got)
	}
	if errb.Len() == 0 || !strings.Contains(errb.String(), "warning") {
		t.Fatalf("stderr = %q, want one warning", errb.String())
	}
}
