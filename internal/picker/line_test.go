package picker

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// liveWidget opens a widget session whose line preview records every
// suffix it is asked to draw.
func liveWidget(t *testing.T, line string) (model, *[]string) {
	t.Helper()
	doc := grepDoc()
	s := widget(t, doc, line)
	var drawn []string
	s.Line = &LinePreview{
		Draw:   func(suffix string) string { drawn = append(drawn, suffix); return "" },
		Width:  80,
		Height: 24,
	}
	return testModel(t, s), &drawn
}

// The shell line follows what Enter would insert: the highlighted option
// at first, then exactly the selections, with the text right of the
// cursor kept after the insertion.
func TestLinePreviewFollowsTheResult(t *testing.T) {
	m, drawn := liveWidget(t, `grep |"TODO" ./src`)
	m = drive(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = drive(t, m, tab)
	m = drive(t, m, keys("line numbers")...)
	m = drive(t, m, tab)
	want := []string{`-i "TODO" ./src`, `-i -n "TODO" ./src`}
	if !slices.Equal(*drawn, want) {
		t.Fatalf("drawn = %q, want %q", *drawn, want)
	}
}

// A resize moves the line on screen: the preview puts the original text
// back once and stops drawing.
func TestLinePreviewStopsOnResize(t *testing.T) {
	m, drawn := liveWidget(t, `grep |`)
	m = drive(t, m, tab)
	m = drive(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m = drive(t, m, keys("line numbers")...)
	m = drive(t, m, tab)
	want := []string{"-i ", ""}
	if !slices.Equal(*drawn, want) {
		t.Fatalf("drawn = %q, want %q", *drawn, want)
	}
}

// Cancelling draws nothing more: the entry point puts the line back.
func TestLinePreviewDrawsNothingOnCancel(t *testing.T) {
	m, drawn := liveWidget(t, `grep |`)
	m = drive(t, m, tab)
	before := len(*drawn)
	m = drive(t, m, esc)
	if len(*drawn) != before || m.result().Outcome != OutcomeCancelled {
		t.Fatalf("cancel drew %q", (*drawn)[before:])
	}
}
