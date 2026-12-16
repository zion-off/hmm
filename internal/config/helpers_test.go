package config

import (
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
