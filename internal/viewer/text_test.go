package viewer

import (
	"testing"

	"github.com/clipperhouse/displaywidth"
)

func TestTruncate(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"right fits", TruncateRight("hello", 5), "hello"},
		{"right cut", TruncateRight("hello world", 8), "hello..."},
		{"right cut at the start", TruncateRight("-i  Ignore case distinctions", 12), "-i  Ignor..."},
		{"right tiny", TruncateRight("hello", 2), "he"},
		{"right at the ellipsis width", TruncateRight("README.md", 3), "REA"},
		{"right zero", TruncateRight("hello", 0), ""},
		{"right wide", TruncateRight("日本語", 5), "日..."},
		{"right wide zero", TruncateRight("日本語", 0), ""},
		{"left fits", TruncateLeft("query", 5), "query"},
		{"left cut", TruncateLeft("a long query", 8), "...query"},
		{"left cut keeps the end", TruncateLeft("a long query text", 10), "...ry text"},
		{"left tiny", TruncateLeft("query", 2), "ry"},
		{"left zero", TruncateLeft("query", 0), ""},
		{"left wide", TruncateLeft("日本語", 5), "...語"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if got := TruncateRight("日本語テキスト", 7); displaywidth.String(got) > 7 {
		t.Fatalf("TruncateRight(%q) is %d cells wide", got, displaywidth.String(got))
	}
}

func TestDisplayTextShowsInputAsText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"escape sequence and line break", "a\x1b[31mb\nc", "a?[31mb?c"},
		{"tab", "a\tb", "a b"},
		{"carriage return and bell", "a\r\x07b", "a??b"},
		{"C1 control", "a\u009bb", "a?b"},
		{"invalid bytes", "a\xffb\xc3", "a\uFFFDb\uFFFD"},
		{"bidirectional override and isolate", "a\u202eb\u2066c\u2069", "a?b?c?"},
		{"direction marks", "\u200ea\u200f\u061c", "?a??"},
		{"plain and wide text", "grep 日本", "grep 日本"},
	}
	for _, tc := range cases {
		if got := DisplayText(tc.in); got != tc.want {
			t.Errorf("%s: DisplayText(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestQueryTextFoldsToOneLine(t *testing.T) {
	if got := QueryText("each\nstep\r\tnow\x1b[2J"); got != "each step  now[2J" {
		t.Fatalf("QueryText = %q", got)
	}
}
