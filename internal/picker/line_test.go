package picker

import (
	"slices"
	"strings"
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
		Start:  s.Resolved.InsertionStart(),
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

// With the cursor past the first operand the insertion lands before it,
// so the preview redraws from there and the line left of the cursor
// changes too.
func TestLinePreviewRedrawsFromTheInsertionPoint(t *testing.T) {
	m, drawn := liveWidget(t, `grep "TODO" ./src|`)
	m = drive(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = drive(t, m, tab)
	if want := []string{`-i "TODO" ./src`}; !slices.Equal(*drawn, want) {
		t.Fatalf("drawn = %q, want %q", *drawn, want)
	}
	if got, want := m.originalSuffix(), `"TODO" ./src`; got != want {
		t.Fatalf("original suffix = %q, want %q", got, want)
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

// The shell line shows the result, so the picker's own result row stays
// blank while the preview runs, keeping the frame's height. A blocked
// result still explains itself there, and a resize, which stops the
// preview, brings the result row back.
func TestLivePreviewReplacesTheResultLine(t *testing.T) {
	m, _ := liveWidget(t, `grep |`)
	m = drive(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	before := strings.Count(view(m), "\n")
	m = drive(t, m, tab)
	if strings.Contains(view(m), "on accept") {
		t.Fatalf("the result line repeats the live preview:\n%s", view(m))
	}
	if got := strings.Count(view(m), "\n"); got != before {
		t.Fatalf("the frame changed from %d to %d lines", before, got)
	}
	m = drive(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	mustContain(t, view(m), "on accept: grep -i")
}

func TestLivePreviewStillExplainsABlockedResult(t *testing.T) {
	m, _ := liveWidget(t, `grep -Z |`)
	m = drive(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	mustContain(t, view(m), "Read-only: an option before the cursor is unknown or incomplete")
	mustNotContain(t, view(m), "can't accept")
}
