package picker

import (
	"slices"
	"testing"
)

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
