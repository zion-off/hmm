package config

import "testing"

func TestWidgetKeysAndBindings(t *testing.T) {
	tests := []struct {
		name      string
		toml      string
		pick      string
		explain   string
		bindings  string
		wantDiag  bool
		wantField string
	}{
		{"defaults when unset", "", "^Xo", "^Xx", "^Xo\x00^Xx\x00", false, ""},
		{"empty zsh table keeps defaults", "[zsh]\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", false, ""},
		{"pick key set", "[zsh]\npick_key = '^Xp'\n", "^Xp", "^Xx", "^Xp\x00^Xx\x00", false, ""},
		{"explain key set", "[zsh]\nexplain_key = '\\ee'\n", "^Xo", `\ee`, "^Xo\x00\\ee\x00", false, ""},
		{"both keys set", "[zsh]\npick_key = '^[h'\nexplain_key = '^[H'\n", "^[h", "^[H", "^[h\x00^[H\x00", false, ""},
		{"empty pick key is unbound", "[zsh]\npick_key = ''\n", "", "^Xx", "\x00^Xx\x00", false, ""},
		{"empty explain key is unbound", "[zsh]\nexplain_key = \"\"\n", "^Xo", "", "^Xo\x00\x00", false, ""},
		{"both keys empty", "[zsh]\npick_key = ''\nexplain_key = ''\n", "", "", "\x00\x00", false, ""},
		{"equal keys rejected", "[zsh]\npick_key = '^Xk'\nexplain_key = '^Xk'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"pick key equal to the explain default", "[zsh]\npick_key = '^Xx'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"explain key equal to the pick default", "[zsh]\nexplain_key = '^Xo'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"caret and \\C- spellings of one key rejected", "[zsh]\npick_key = '^Xo'\nexplain_key = '\\C-xo'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"caret letter case is one key", "[zsh]\npick_key = '^xo'\nexplain_key = '^Xo'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"pick key spelling the explain default rejected", "[zsh]\npick_key = '\\C-xx'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh"},
		{"distinct spellings accepted", "[zsh]\npick_key = '\\C-xp'\nexplain_key = '\\M-x'\n", `\C-xp`, `\M-x`, "\\C-xp\x00\\M-x\x00", false, ""},
		{"swapped defaults are distinct", "[zsh]\npick_key = '^Xx'\nexplain_key = '^Xo'\n", "^Xx", "^Xo", "^Xx\x00^Xo\x00", false, ""},
		{"space rejected", "[zsh]\npick_key = '^X o'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.pick_key"},
		{"tab rejected", "[zsh]\nexplain_key = \"^X\\t\"\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.explain_key"},
		{"newline rejected", "[zsh]\npick_key = \"^X\\n\"\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.pick_key"},
		{"control character rejected", "[zsh]\npick_key = \"\\u0018o\"\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.pick_key"},
		{"NUL rejected", "[zsh]\nexplain_key = \"\\u0000\"\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.explain_key"},
		{"DEL rejected", "[zsh]\npick_key = \"\\u007f\"\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.pick_key"},
		{"non-ASCII rejected", "[zsh]\npick_key = '^Xé'\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.pick_key"},
		{"invalid key discards the other settings", "[cache]\nenabled = false\n[zsh]\nexplain_key = ' '\n", "^Xo", "^Xx", "^Xo\x00^Xx\x00", true, "zsh.explain_key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			writeSettings(t, home, tt.toml)
			s, diag := loadFrom(t)
			if (diag != nil) != tt.wantDiag {
				t.Fatalf("diagnostic = %v, want one: %v", diag, tt.wantDiag)
			}
			if diag != nil {
				if diag.Field != tt.wantField || diag.Fallback != "using default settings" {
					t.Errorf("diagnostic = %+v", diag)
				}
				if s != Defaults() {
					t.Errorf("settings = %+v, want defaults", s)
				}
			}
			z := s.Zsh
			if z.PickKey.String() != tt.pick || z.PickKey.Bound() != (tt.pick != "") {
				t.Errorf("pick key = %q bound=%v, want %q", z.PickKey, z.PickKey.Bound(), tt.pick)
			}
			if z.ExplainKey.String() != tt.explain || z.ExplainKey.Bound() != (tt.explain != "") {
				t.Errorf("explain key = %q bound=%v, want %q", z.ExplainKey, z.ExplainKey.Bound(), tt.explain)
			}
			if got := string(z.Bindings()); got != tt.bindings {
				t.Errorf("Bindings() = %q, want %q", got, tt.bindings)
			}
		})
	}
}

func TestParseKey(t *testing.T) {
	for _, s := range []string{"", "^Xo", `\C-x`, "~", "!", "^[[1;5A"} {
		k, err := parseKey(s)
		if err != nil || k.String() != s {
			t.Errorf("parseKey(%q) = %q, %v", s, k, err)
		}
	}
	for _, s := range []string{" ", "a b", "\t", "\x00", "\x1b", "\x7f", "é", "\xff"} {
		if k, err := parseKey(s); err == nil {
			t.Errorf("parseKey(%q) = %q, want an error", s, k)
		}
	}
}
