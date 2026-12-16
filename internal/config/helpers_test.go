package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// isolate points HOME, the XDG bases, PATH and MANPATH at fresh temporary
// directories so no test can read or write the real environment. It
// returns the isolated home.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("MANPATH", t.TempDir())
	return home
}

// writeSettings writes config.toml at the default location under home.
func writeSettings(t *testing.T, home, content string) string {
	t.Helper()
	path := filepath.Join(home, ".config", "hmm", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// loadFrom resolves paths from the environment and loads the settings,
// as the entry point does.
func loadFrom(t *testing.T) (Settings, *Diagnostic) {
	t.Helper()
	return Load(ResolvePaths().Settings)
}

// snapshot lists every entry under root with its size and modification
// time, to prove a call created or changed nothing.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	entries := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entries[path] = info.Mode().String() + " " + info.ModTime().String() + " " + strconv.FormatInt(info.Size(), 10)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func assertUnchanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for path, v := range after {
		if b, ok := before[path]; !ok {
			t.Errorf("created %s", path)
		} else if b != v {
			t.Errorf("changed %s", path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("removed %s", path)
		}
	}
}
