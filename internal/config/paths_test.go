package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePaths(t *testing.T) {
	type want struct{ settings, enhancements, cache string }
	tests := []struct {
		name       string
		home       string // "@" is replaced by a temp dir; "" unsets HOME
		configHome string // "@" is replaced by a temp dir
		cacheHome  string
		want       func(home, configHome, cacheHome string) want
	}{
		{
			name: "defaults under home",
			home: "@",
			want: func(h, _, _ string) want {
				return want{
					filepath.Join(h, ".config", "hmm", "config.toml"),
					filepath.Join(h, ".config", "hmm", "enhancements"),
					filepath.Join(h, ".cache", "hmm"),
				}
			},
		},
		{
			name: "absolute XDG bases", home: "@", configHome: "@", cacheHome: "@",
			want: func(_, c, k string) want {
				return want{
					filepath.Join(c, "hmm", "config.toml"),
					filepath.Join(c, "hmm", "enhancements"),
					filepath.Join(k, "hmm"),
				}
			},
		},
		{
			name: "relative XDG bases behave as unset", home: "@", configHome: "rel/config", cacheHome: "./cache",
			want: func(h, _, _ string) want {
				return want{
					filepath.Join(h, ".config", "hmm", "config.toml"),
					filepath.Join(h, ".config", "hmm", "enhancements"),
					filepath.Join(h, ".cache", "hmm"),
				}
			},
		},
		{
			name: "each base resolves independently", home: "@", configHome: "@", cacheHome: "relative",
			want: func(h, c, _ string) want {
				return want{
					filepath.Join(c, "hmm", "config.toml"),
					filepath.Join(c, "hmm", "enhancements"),
					filepath.Join(h, ".cache", "hmm"),
				}
			},
		},
		{
			name: "no home keeps absolute XDG bases", configHome: "@", cacheHome: "@",
			want: func(_, c, k string) want {
				return want{
					filepath.Join(c, "hmm", "config.toml"),
					filepath.Join(c, "hmm", "enhancements"),
					filepath.Join(k, "hmm"),
				}
			},
		},
		{
			name: "no home skips only the locations that need it", cacheHome: "@",
			want: func(_, _, k string) want {
				return want{"", "", filepath.Join(k, "hmm")}
			},
		},
		{
			name: "relative home counts as no home", home: "relative-home", configHome: "x",
			want: func(_, _, _ string) want { return want{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			// Run from an empty working directory to prove nothing
			// resolves against it.
			cwd := t.TempDir()
			t.Chdir(cwd)
			expand := func(v string) string {
				if v == "@" {
					return t.TempDir()
				}
				return v
			}
			home, configHome, cacheHome := expand(tt.home), expand(tt.configHome), expand(tt.cacheHome)
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", configHome)
			t.Setenv("XDG_CACHE_HOME", cacheHome)

			p := ResolvePaths()
			w := tt.want(home, configHome, cacheHome)
			check := func(label, want string, got string, ok bool) {
				t.Helper()
				if ok != (want != "") || got != want {
					t.Errorf("%s = %q, %v; want %q", label, got, ok, want)
				}
			}
			got, ok := p.Settings.Path()
			check("settings", w.settings, got, ok)
			got, ok = p.Enhancements.Path()
			check("enhancements", w.enhancements, got, ok)
			got, ok = p.Cache.Path()
			check("cache", w.cache, got, ok)

			for _, dir := range []string{cwd, home, configHome, cacheHome} {
				if !filepath.IsAbs(dir) {
					continue
				}
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != 0 {
					t.Errorf("%s gained entries: %v", dir, entries)
				}
			}
		})
	}
}

func TestUnavailableLocationLoadsDefaults(t *testing.T) {
	isolate(t)
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "")
	s, diag := Load(ResolvePaths().Settings)
	if diag != nil {
		t.Fatalf("diagnostic %v", diag)
	}
	if s != Defaults() {
		t.Fatalf("settings = %+v, want defaults", s)
	}
}
