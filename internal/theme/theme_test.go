package theme

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// Placeholder text stays gray on the current-row bar, which drops
// faintness from everything else.
func TestPlaceholderStaysDimOnTheCurrentRow(t *testing.T) {
	if got := Current(Placeholder()).GetForeground(); got != lipgloss.Color(colorPlaceholder) {
		t.Fatalf("placeholder on the bar has foreground %v, want %v", got, lipgloss.Color(colorPlaceholder))
	}
	if Current(Faint()).GetFaint() {
		t.Fatal("faint text stays faint on the bar")
	}
}

func TestForProfileDropsColorWithoutColorSupport(t *testing.T) {
	styled := PointerStyle().Render("^^")
	if got := ForProfile(styled, colorprofile.TrueColor); got != styled {
		t.Fatalf("a true-color terminal changed the text: %q", got)
	}
	if got := ForProfile(styled, colorprofile.Ascii); strings.Contains(got, "38;") || ansi.Strip(got) != "^^" {
		t.Fatalf("ForProfile under NO_COLOR = %q, want uncolored ^^", got)
	}
}
