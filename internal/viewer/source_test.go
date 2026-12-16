package viewer

import (
	"strings"
	"testing"

	"hmm/internal/domain"
)

func TestNewSourceSplitsDisplayLines(t *testing.T) {
	src := newSource("one\r\n\ttab\nbell\x07\x1b[31m\n\n")
	want := []string{"one", "        tab", "bell??[31m", ""}
	if len(src.lines) != len(want) {
		t.Fatalf("got %d lines, want %d: %q", len(src.lines), len(want), src.lines)
	}
	for i, w := range want {
		if got := string(src.lines[i]); got != w {
			t.Errorf("line %d = %q, want %q", i, got, w)
		}
	}
}

func TestNewSourceEmptyText(t *testing.T) {
	if src := newSource(""); len(src.lines) != 0 {
		t.Fatalf("empty text produced lines: %q", src.lines)
	}
}

func TestTabsExpandToNextStop(t *testing.T) {
	if got := string(displayRunes("ab\tc")); got != "ab      c" {
		t.Fatalf("got %q", got)
	}
}

func TestStartLine(t *testing.T) {
	text := "NAME\n  tool\nOPTIONS\n  -v  verbose\n"
	src := newSource(text)
	at := strings.Index(text, "-v")
	cases := []struct {
		name  string
		start Start
		want  int
	}{
		{"beginning", FromBeginning(), 0},
		{"excerpt", AtExcerpt(domain.Span{Start: at, End: at + 2}), 3},
		{"excerpt at line start", AtExcerpt(domain.Span{Start: strings.Index(text, "OPTIONS"), End: len(text)}), 2},
		{"zero span is unknown", AtExcerpt(domain.Span{}), 0},
		{"empty span is unknown", AtExcerpt(domain.Span{Start: at, End: at}), 0},
		{"past the end", AtExcerpt(domain.Span{Start: at, End: len(text) + 1}), 0},
		{"negative", AtExcerpt(domain.Span{Start: -1, End: 3}), 0},
	}
	for _, tc := range cases {
		if got := tc.start.line(text, src); got != tc.want {
			t.Errorf("%s: line = %d, want %d", tc.name, got, tc.want)
		}
	}
}
