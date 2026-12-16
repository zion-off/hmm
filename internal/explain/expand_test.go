package explain

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
)

var (
	keyShiftRight = tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
	keyShiftLeft  = tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift}
	keyRight      = tea.KeyPressMsg{Code: tea.KeyRight}
)

const longLabel = "Write output to a local file named like the remote file we get, using only the file part of the remote URL and cutting off any path"

// longDoc is grepDoc with -i described at length.
func longDoc() *domain.Document {
	doc := grepDoc()
	doc.Options[0].Description = longLabel
	return doc
}

// sized opens the standalone view of line on a terminal of the size,
// with the selection on row.
func sized(t *testing.T, line string, doc *domain.Document, width, height, row int) model {
	t.Helper()
	m, _ := send(t, newModel(session(t, ModeStandalone, at(line), doc)), tea.WindowSizeMsg{Width: width, Height: height})
	for range row {
		m, _ = send(t, m, keyDown)
	}
	return m
}

func TestWideTerminalCapsTheView(t *testing.T) {
	m := sized(t, "grep -in TODO README.md", longDoc(), 180, 30, 1)
	for _, l := range strings.Split(content(m), "\n") {
		if w := displaywidth.String(l); w > maxContentWidth {
			t.Fatalf("line is %d cells wide, more than %d:\n%s", w, maxContentWidth, content(m))
		}
	}
	if !strings.Contains(content(m), "...") {
		t.Fatalf("the long label is not cut at the cap:\n%s", content(m))
	}
}

func TestShiftRightExpandsTheSelectedLabel(t *testing.T) {
	m := sized(t, "grep -in TODO README.md", longDoc(), 80, 30, 1)
	if !strings.Contains(content(m), "shift+→ more") {
		t.Fatalf("a cut label offers no way to read more:\n%s", content(m))
	}
	collapsed := strings.Count(content(m), "\n")

	m, _ = send(t, m, keyShiftRight)
	view := content(m)
	if got := strings.Join(strings.Fields(view), " "); !strings.Contains(got, longLabel) {
		t.Fatalf("the expanded view doesn't show the whole label:\n%s", view)
	}
	if !strings.Contains(view, "shift+← less") {
		t.Fatalf("an expanded label offers no way back:\n%s", view)
	}
	if strings.Count(view, "\n") <= collapsed {
		t.Fatalf("expanding added no lines:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	for i, l := range lines {
		if strings.Contains(l, "Write output") {
			if i+1 >= len(lines) || column(lines[i+1], "using") != column(l, "Write") {
				t.Fatalf("the wrapped label doesn't line up with the label column:\n%s", view)
			}
		}
	}

	m, _ = send(t, m, keyShiftLeft)
	if got := strings.Count(content(m), "\n"); got != collapsed || strings.Contains(content(m), "remote URL") {
		t.Fatalf("collapsing didn't restore the view:\n%s", content(m))
	}
}

func TestPlainArrowsDoNotExpand(t *testing.T) {
	m := sized(t, "grep -in TODO README.md", longDoc(), 80, 30, 1)
	before := content(m)
	m, _ = send(t, m, keyRight)
	if content(m) != before {
		t.Fatalf("a plain right arrow changed the view:\n%s", content(m))
	}
}

func TestExpansionStaysWithinTheRoom(t *testing.T) {
	m := sized(t, "grep -in TODO README.md", longDoc(), 40, 8, 1)
	m, _ = send(t, m, keyShiftRight)
	view := content(m)
	if lines := strings.Count(view, "\n") + 1; lines > 8 {
		t.Fatalf("the expanded view takes %d lines on an 8-line terminal:\n%s", lines, view)
	}
	if !strings.Contains(view, "-i") || !strings.Contains(view, "...") {
		t.Fatalf("the selected row or the cut mark is missing:\n%s", view)
	}
}

func TestShortLabelsOfferNoExpansion(t *testing.T) {
	m := sized(t, "grep -in TODO README.md", grepDoc(), 80, 30, 1)
	if strings.Contains(content(m), "more") {
		t.Fatalf("a label that fits offers more:\n%s", content(m))
	}
}

// column is the display column where sub starts in line.
func column(line, sub string) int {
	return displaywidth.String(line[:strings.Index(line, sub)])
}
