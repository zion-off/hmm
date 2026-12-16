package picker

import (
	"slices"
	"testing"
)

func TestTruncateKeepsTheImportantEnd(t *testing.T) {
	if got := truncateRight("-i  Ignore case distinctions", 12); got != "-i  Ignor..." {
		t.Fatalf("truncateRight = %q", got)
	}
	if got := truncateLeft("a long query text", 10); got != "...ry text" {
		t.Fatalf("truncateLeft = %q", got)
	}
	if got := truncateRight("short", 10); got != "short" {
		t.Fatalf("truncateRight changed fitting text: %q", got)
	}
	if got := truncateRight("日本語テキスト", 7); textWidth(got) > 7 {
		t.Fatalf("truncateRight(%q) is %d cells wide", got, textWidth(got))
	}
}

func TestWrapBreaksAtSpacesWithinWidth(t *testing.T) {
	got := wrap("reads every file below the directory", 14, "  ")
	want := []string{"reads every", "  file below", "  the", "  directory"}
	if !slices.Equal(got, want) {
		t.Fatalf("wrap = %q, want %q", got, want)
	}
	for _, line := range wrap("supercalifragilistic", 5, "") {
		if textWidth(line) > 5 {
			t.Fatalf("long word line %q exceeds the width", line)
		}
	}
	if got := wrap("x", 0, "    "); !slices.Equal(got, []string{"x"}) {
		t.Fatalf("wrap at width 0 = %q", got)
	}
}

func TestHardWrapPreservesEverySpace(t *testing.T) {
	got := hardWrap("grep -e 'a  b'", 8, "")
	if joined := got[0] + got[1]; joined != "grep -e 'a  b'" {
		t.Fatalf("hardWrap lost characters: %q", got)
	}
}

func TestDisplayTextNeutralizesControls(t *testing.T) {
	if got := displayText("a\x1b[31mb\nc"); got != "a?[31mb?c" {
		t.Fatalf("displayText = %q", got)
	}
}
