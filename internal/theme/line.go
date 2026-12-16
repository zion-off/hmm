package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/clipperhouse/displaywidth"
)

// CutMark ends a line cut to fit.
const CutMark = "..."

// Segment is a piece of a line and its style. Layout measures the plain
// text and the style is applied only when the line is rendered, so widths
// never count escape sequences.
type Segment struct {
	Text  string
	Style lipgloss.Style
}

// Text is an unstyled segment.
func Text(s string) Segment { return Segment{Text: s, Style: Plain()} }

// Styled is a segment drawn with style.
func Styled(s string, style lipgloss.Style) Segment { return Segment{Text: s, Style: style} }

// Width is the display width of segs.
func Width(segs []Segment) int {
	w := 0
	for _, s := range segs {
		w += displaywidth.String(s.Text)
	}
	return w
}

// Line renders segs, cut to width cells with a faint "..." when they
// don't fit.
func Line(segs []Segment, width int) string {
	return join(fit(segs, width))
}

// CurrentLine renders segs as the current row: padded to the full width
// and drawn on the current-row bar.
func CurrentLine(segs []Segment, width int) string {
	segs = fit(segs, width)
	if gap := width - Width(segs); gap > 0 {
		segs = append(segs, Text(strings.Repeat(" ", gap)))
	}
	for i := range segs {
		segs[i].Style = Current(segs[i].Style)
	}
	return join(segs)
}

// fit cuts segs to width cells, ending with a faint "..." when they
// don't fit.
func fit(segs []Segment, width int) []Segment {
	if Width(segs) <= width {
		return segs
	}
	limit := max(width-displaywidth.String(CutMark), 0)
	out := make([]Segment, 0, len(segs)+1)
	used := 0
	for _, s := range segs {
		text := cut(s.Text, limit-used)
		if text == "" {
			break
		}
		used += displaywidth.String(text)
		out = append(out, Segment{Text: text, Style: s.Style})
	}
	if width >= displaywidth.String(CutMark) {
		out = append(out, Styled(CutMark, Faint()))
	}
	return out
}

// cut returns the longest prefix of s that fits width cells.
func cut(s string, width int) string {
	w := 0
	for i, r := range s {
		rw := displaywidth.Rune(r)
		if w+rw > width {
			return s[:i]
		}
		w += rw
	}
	return s
}

func join(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		if s.Text != "" {
			b.WriteString(s.Style.Render(s.Text))
		}
	}
	return b.String()
}

// ForProfile converts styled text for a terminal's color profile. Text
// the renderer draws is converted already; this is for styled text
// written to the terminal directly.
func ForProfile(s string, p colorprofile.Profile) string {
	var b strings.Builder
	w := &colorprofile.Writer{Forward: &b, Profile: p}
	_, _ = w.WriteString(s)
	return b.String()
}
