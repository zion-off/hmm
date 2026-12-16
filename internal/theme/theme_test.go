package theme

import (
	"testing"

	"charm.land/lipgloss/v2"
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
