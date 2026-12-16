package discovery

import (
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"overstrike bold", "-\b--\b-c\bco\bom\bmp\bpa\bac\bct\bt", "--compact"},
		{"overstrike underline before", "_\bF_\bI_\bL_\bE", "FILE"},
		{"overstrike underline after", "F\b_I\b_", "FI"},
		{"ansi sgr", "\x1b[1m--compact\x1b[0m  Omit", "--compact  Omit"},
		{"osc hyperlink", "\x1b]8;;http://x\x07link\x1b]8;;\x1b\\ text", "link text"},
		{"c1 csi", "a\u009b31mb", "ab"},
		{"crlf and cr", "one\r\ntwo\rthree", "one\ntwo\nthree"},
		{"tabs expand", "-a\tall\n\tdesc", "-a      all\n        desc"},
		{"typographic hyphens", "\u2010\u2010color \u2212v non\u2011breaking", "--color -v non-breaking"},
		{"no-break space and soft hyphen", "a\u00a0b co\u00adlor", "a b color"},
		{"controls dropped", "a\x01b\x7fc\u200bd\u202ee\ufefff", "abcdef"},
		{"bidirectional controls dropped", "a\u061cb\u200ec\u200fd\u202ae\u2067f\u2069g", "abcdefg"},
		{"invalid utf-8", "ok \xff end", "ok \ufffd end"},
		{"trailing spaces and blank edges", "\n\n  text   \n\n", "  text"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitize([]byte(tc.raw)); got != tc.want {
				t.Fatalf("sanitize(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestSanitizeLeavesNoControls(t *testing.T) {
	raw := "\x1b[31mred\x1b[0m \x1b(B\x1b7 \x9b2J \x00\x07\x1b"
	got := sanitize([]byte(raw))
	for _, r := range got {
		if isControl(r) && r != '\n' {
			t.Fatalf("sanitize left control %U in %q", r, got)
		}
	}
	if !strings.Contains(got, "red") {
		t.Fatalf("sanitize dropped text: %q", got)
	}
}
