package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoSettingsGivesDefaultsAndCreatesNothing(t *testing.T) {
	home := isolate(t)
	before := snapshot(t, home)

	s, diag := loadFrom(t)
	if diag != nil {
		t.Fatalf("diagnostic %v", diag)
	}
	want := Settings{
		Cache:     CacheSettings{Enabled: true},
		Search:    SearchSettings{Fuzzy: true},
		Discovery: DiscoverySettings{HelpProbe: HelpProbeAuto},
		Zsh:       ZshSettings{PickKey: Key{"^Xo"}, ExplainKey: Key{"^Xx"}},
	}
	if s != want || Defaults() != want {
		t.Fatalf("settings = %+v, defaults = %+v; want %+v", s, Defaults(), want)
	}
	assertUnchanged(t, before, snapshot(t, home))
	if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
		t.Fatalf("configuration directory exists: %v", err)
	}
}

func TestAbsoluteXDGConfigHomeIsRead(t *testing.T) {
	home := isolate(t)
	// A settings file under the home default must be ignored when an
	// absolute XDG_CONFIG_HOME is set.
	writeSettings(t, home, "[search]\nfuzzy = true\n")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if err := os.MkdirAll(filepath.Join(xdg, "hmm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xdg, "hmm", "config.toml"), []byte("[search]\nfuzzy = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, diag := loadFrom(t)
	if diag != nil || s.Search.Fuzzy {
		t.Fatalf("settings = %+v, %v; want fuzzy false from XDG_CONFIG_HOME", s, diag)
	}
}

func TestRelativeXDGConfigHomeIsIgnored(t *testing.T) {
	home := isolate(t)
	writeSettings(t, home, "[search]\nfuzzy = false\n")
	cwd := t.TempDir()
	t.Chdir(cwd)
	// A settings file reachable through the relative value must not be
	// read: relative bases behave as unset.
	if err := os.MkdirAll(filepath.Join(cwd, "rel", "hmm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "rel", "hmm", "config.toml"), []byte("[cache]\nenabled = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", "rel")
	s, diag := loadFrom(t)
	if diag != nil {
		t.Fatalf("diagnostic %v", diag)
	}
	if s.Search.Fuzzy || !s.Cache.Enabled {
		t.Fatalf("settings = %+v; want the home file, not the relative one", s)
	}
}

func TestEachBooleanIndependently(t *testing.T) {
	tests := []struct {
		name    string
		toml    string
		mutate  func(*Settings)
		warm    bool
		manuals bool
	}{
		{"cache disabled with a warm cache", "[cache]\nenabled = false\n", func(s *Settings) { s.Cache.Enabled = false }, true, true},
		{"cache disabled with a missing manual", "[cache]\nenabled = false\n", func(s *Settings) { s.Cache.Enabled = false }, false, false},
		{"fuzzy disabled with a warm cache", "[search]\nfuzzy = false\n", func(s *Settings) { s.Search.Fuzzy = false }, true, true},
		{"fuzzy disabled with a missing manual", "[search]\nfuzzy = false\n", func(s *Settings) { s.Search.Fuzzy = false }, false, false},
		{"help probe off with a warm cache", "[discovery]\nhelp_probe = \"off\"\n", func(s *Settings) { s.Discovery.HelpProbe = HelpProbeOff }, true, true},
		{"help probe off with a missing manual", "[discovery]\nhelp_probe = \"off\"\n", func(s *Settings) { s.Discovery.HelpProbe = HelpProbeOff }, false, false},
		{"help probe ask", "[discovery]\nhelp_probe = \"ask\"\n", func(s *Settings) { s.Discovery.HelpProbe = HelpProbeAsk }, false, true},
		{"explicit default values", "[cache]\nenabled = true\n[search]\nfuzzy = true\n[discovery]\nhelp_probe = \"auto\"\n", func(*Settings) {}, true, true},
		{"empty tables inherit", "[cache]\n[search]\n[discovery]\n[zsh]\n", func(*Settings) {}, false, true},
		{"empty file", "", func(*Settings) {}, false, false},
		{"comments only", "# nothing here\n", func(*Settings) {}, false, false},
		{"dotted keys", "cache.enabled = false\n", func(s *Settings) { s.Cache.Enabled = false }, true, false},
		{"inline table", "search = { fuzzy = false }\n", func(s *Settings) { s.Search.Fuzzy = false }, false, true},
		{"everything off", "[cache]\nenabled = false\n[search]\nfuzzy = false\n[discovery]\nhelp_probe = \"off\"\n", func(s *Settings) {
			s.Cache.Enabled, s.Search.Fuzzy, s.Discovery.HelpProbe = false, false, HelpProbeOff
		}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			writeSettings(t, home, tt.toml)
			if tt.warm {
				cache := filepath.Join(home, ".cache", "hmm")
				if err := os.MkdirAll(cache, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(cache, "grep.json"), []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tt.manuals {
				man := filepath.Join(os.Getenv("MANPATH"), "man1")
				if err := os.MkdirAll(man, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(man, "grep.1"), []byte(".TH GREP 1\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, home)

			s, diag := loadFrom(t)
			if diag != nil {
				t.Fatalf("diagnostic %v", diag)
			}
			want := Defaults()
			tt.mutate(&want)
			if s != want {
				t.Fatalf("settings = %+v; want %+v", s, want)
			}
			assertUnchanged(t, before, snapshot(t, home))
		})
	}
}

func TestInvalidSettingsFallBackWithOneDiagnostic(t *testing.T) {
	tests := []struct {
		name   string
		toml   string
		line   int
		field  string
		reason string
	}{
		{"syntax error", "[cache\nenabled = false\n", 1, "", "expected ']' to close table name"},
		{"misspelled boolean", "[cache]\nenabled = fals\n", 2, "", "expected keyword \"false\""},
		{"unknown root table", "[cache]\nenabled = false\n[telemetry]\nenabled = true\n", 3, "telemetry", "unknown setting"},
		{"unknown nested key", "[search]\nfuzzy = false\nfuzzyness = 2\n", 3, "search.fuzzyness", "unknown setting"},
		{"unknown root key", "verbose = true\n", 1, "verbose", "unknown setting"},
		{"no setting authorizes launching a target", "[discovery]\nhelp_probe = \"ask\"\nrun_help_probe = true\n", 3, "discovery.run_help_probe", "unknown setting"},
		{"the old probe switch", "[discovery]\noffer_help_probe = false\n", 2, "discovery.offer_help_probe", "unknown setting"},
		{"duplicate key", "[cache]\nenabled = false\nenabled = true\n", 3, "", "key enabled is already defined"},
		{"duplicate table", "[cache]\nenabled = false\n[cache]\n", 3, "", "table cache already exists"},
		{"string false", "[cache]\nenabled = \"false\"\n", 2, "cache.enabled", "wrong type, found a TOML string, expected a boolean"},
		{"string true", "[search]\nfuzzy = \"true\"\n", 2, "search.fuzzy", "wrong type, found a TOML string, expected a boolean"},
		{"integer boolean", "[cache]\nenabled = 0\n", 2, "cache.enabled", "wrong type, found a TOML integer, expected a boolean"},
		{"boolean help probe", "[discovery]\nhelp_probe = false\n", 2, "discovery.help_probe", "wrong type, found a TOML boolean, expected a string"},
		{"integer key", "[zsh]\npick_key = 15\n", 2, "zsh.pick_key", "wrong type, found a TOML integer, expected a string"},
		{"boolean key", "[zsh]\nexplain_key = false\n", 2, "zsh.explain_key", "wrong type, found a TOML boolean, expected a string"},
		{"scalar table", "cache = false\n", 1, "cache", "wrong type, found a TOML boolean, expected a table"},
		{"array table", "[[search]]\nfuzzy = false\n", 1, "search", "wrong type, found an array of tables, expected a table"},
		{"table under a boolean", "[cache]\nenabled.x = true\n", 2, "cache.enabled", "wrong type, found a TOML table, expected a boolean"},
		{"array key", "[zsh]\npick_key = ['^Xo']\n", 2, "zsh.pick_key", "wrong type, found a TOML array, expected a string"},
		{"unknown subtable", "[cache.extra]\n", 1, "cache.extra", "unknown setting"},
		{"invalid UTF-8", "[zsh]\npick_key = \"\xff\"\n", 2, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			// Put a valid override first where possible to prove the file
			// is discarded as a unit rather than partly applied.
			path := writeSettings(t, home, tt.toml)
			s, diag := loadFrom(t)
			if s != Fallback() {
				t.Fatalf("settings = %+v; want the fallback", s)
			}
			if diag == nil {
				t.Fatal("no diagnostic")
			}
			if diag.Path != path || diag.Fallback != fallbackDefaults {
				t.Errorf("diagnostic = %+v", diag)
			}
			if tt.line != 0 && diag.Line != tt.line {
				t.Errorf("line = %d, want %d", diag.Line, tt.line)
			}
			if diag.Field != tt.field {
				t.Errorf("field = %q, want %q", diag.Field, tt.field)
			}
			if tt.reason != "" && diag.Reason != tt.reason {
				t.Errorf("reason = %q, want %q", diag.Reason, tt.reason)
			}
			if diag.Reason == "" {
				t.Error("empty reason")
			}
			str := diag.String()
			if !strings.HasPrefix(str, path) || !strings.HasSuffix(str, "; "+fallbackDefaults) || strings.Contains(str, "\n") {
				t.Errorf("String() = %q", str)
			}
			if strings.Contains(str, "struct") || strings.Contains(str, "*bool") {
				t.Errorf("String() leaks Go types: %q", str)
			}
		})
	}
}

func TestDiagnosticFormat(t *testing.T) {
	d := Diagnostic{Path: "/h/.config/hmm/config.toml", Line: 3, Field: "cache.enabled", Reason: "unknown setting", Fallback: "using default settings"}
	if got, want := d.String(), "/h/.config/hmm/config.toml:3: cache.enabled: unknown setting; using default settings"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	d = Diagnostic{Path: "/h/config.toml", Reason: "cannot read: permission denied", Fallback: "using default settings"}
	if got, want := d.String(), "/h/config.toml: cannot read: permission denied; using default settings"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}

func TestDiagnosticNeverEchoesValuesOrControls(t *testing.T) {
	home := isolate(t)
	writeSettings(t, home, "[zsh]\npick_key = \"SECRET VALUE\"\n\"\\u001b[2J\" = \"SECRET\"\n")
	_, diag := loadFrom(t)
	if diag == nil {
		t.Fatal("no diagnostic")
	}
	str := diag.String()
	if strings.Contains(str, "SECRET") {
		t.Errorf("diagnostic echoes a value: %q", str)
	}
	for _, r := range str {
		if r < ' ' || r == 0x7f {
			t.Fatalf("diagnostic contains control character %q: %q", r, str)
		}
	}

	writeSettings(t, home, "\"\\u001b[2J"+strings.Repeat("k", 200)+"\" = 1\n")
	_, diag = loadFrom(t)
	if diag == nil {
		t.Fatal("no diagnostic")
	}
	str = diag.String()
	if strings.ContainsRune(str, 0x1b) || !strings.Contains(str, `\x1b[2J`) {
		t.Errorf("control character not escaped: %q", str)
	}
	if strings.Count(str, "k") > maxFieldLen {
		t.Errorf("field not truncated: %q", str)
	}
}

func TestUnreadableSettings(t *testing.T) {
	t.Run("directory at the settings path", func(t *testing.T) {
		home := isolate(t)
		path := filepath.Join(home, ".config", "hmm", "config.toml")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		s, diag := loadFrom(t)
		if s != Fallback() || diag == nil || diag.Path != path || !strings.HasPrefix(diag.Reason, "cannot read: ") {
			t.Fatalf("settings = %+v, diagnostic = %+v", s, diag)
		}
		if strings.Count(diag.String(), path) != 1 {
			t.Errorf("String() = %q", diag.String())
		}
	})
	t.Run("permission denied", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		home := isolate(t)
		path := writeSettings(t, home, "[search]\nfuzzy = false\n")
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		s, diag := loadFrom(t)
		if s != Fallback() || diag == nil || diag.Reason != "cannot read: permission denied" {
			t.Fatalf("settings = %+v, diagnostic = %+v", s, diag)
		}
	})
	t.Run("parent is a file counts as missing", func(t *testing.T) {
		home := isolate(t)
		if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".config", "hmm"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		s, diag := loadFrom(t)
		if s != Defaults() || diag != nil {
			t.Fatalf("settings = %+v, diagnostic = %+v", s, diag)
		}
	})
}

func TestUnknownHelpProbeValueDiscardsTheFile(t *testing.T) {
	s, iss := parse([]byte("[discovery]\nhelp_probe = \"never\"\n"))
	if iss == nil || iss.field != "discovery.help_probe" || iss.reason != `must be "auto", "ask" or "off"` {
		t.Fatalf("issue = %+v", iss)
	}
	if s != Fallback() {
		t.Fatalf("settings = %+v, want the fallback", s)
	}
}

// TestDiscardedFileNeverProbesUnasked: a file that is discarded, such as
// one still using offer_help_probe = false, falls back to asking before
// any probe instead of the "auto" default.
func TestDiscardedFileNeverProbesUnasked(t *testing.T) {
	home := isolate(t)
	writeSettings(t, home, "[discovery]\noffer_help_probe = false\n")
	s, diag := loadFrom(t)
	if diag == nil {
		t.Fatal("the old key must be reported")
	}
	if s.Discovery.HelpProbe != HelpProbeAsk {
		t.Fatalf("help probe = %v, want ask", s.Discovery.HelpProbe)
	}
	if !strings.Contains(diag.String(), "help probe asking first") {
		t.Fatalf("diagnostic %q doesn't say the probe asks", diag)
	}
}
