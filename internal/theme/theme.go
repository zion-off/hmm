// Package theme is the shared look of hmm's terminal views, modeled on
// fzf's default colors: plain rows, a dark bar under the current row,
// matched text in green and little else. Colors come from the 256-color
// palette; Bubble Tea reduces them to what the terminal supports and
// drops them under NO_COLOR. Every glyph differs in shape as well as
// color, so the views still read without color.
package theme

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Glyphs. Each is one cell wide.
const (
	Pointer    = "▌"
	Marker     = "┃"
	PromptMark = ">"
	Separator  = " • "
)

const (
	colorPrompt       = "110"
	colorPointer      = "161"
	colorMarker       = "168"
	colorMatch        = "108"
	colorMatchCurrent = "151"
	colorInfo         = "144"
	colorCurrentBg    = "236"
	colorCurrentFg    = "254"
	colorBad          = "167"
	colorPlaceholder  = "243"
)

// Plain is unstyled text.
func Plain() lipgloss.Style { return lipgloss.NewStyle() }

// Prompt styles the prompt glyph.
func Prompt() lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(colorPrompt)) }

// PointerStyle styles the pointer on the current row.
func PointerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colorPointer))
}

// MarkerStyle styles the mark of a selected row.
func MarkerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colorMarker))
}

// Match styles text the search query matched.
func Match() lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(colorMatch)) }

// Info styles counts and other status text.
func Info() lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(colorInfo)) }

// Bad styles warnings and refusals.
func Bad() lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(colorBad)) }

// Bold styles the main text of a line, such as a command name or result.
func Bold() lipgloss.Style { return lipgloss.NewStyle().Bold(true) }

// Placeholder styles the hint an empty input shows. It is a gray rather
// than faint text, so it stays dim on the current-row bar too.
func Placeholder() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colorPlaceholder))
}

// TextCursor is the terminal's own cursor, as a bar, at x and y in the
// view. Bubble Tea puts the terminal's cursor shape back when it exits.
func TextCursor(x, y int) *tea.Cursor {
	c := tea.NewCursor(x, y)
	c.Shape = tea.CursorBar
	return c
}

// Faint styles secondary text.
func Faint() lipgloss.Style { return lipgloss.NewStyle().Faint(true) }

// MatchCurrent styles matched text on the current row.
func MatchCurrent() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colorMatchCurrent))
}

// Current puts s on the current row: the dark bar, with bright bold text
// where s sets no color. Faint text would be hard to read on the bar, so
// the current row drops faintness.
func Current(s lipgloss.Style) lipgloss.Style {
	s = s.Background(lipgloss.Color(colorCurrentBg)).Faint(false).Bold(true)
	if s.GetForeground() == (lipgloss.NoColor{}) {
		s = s.Foreground(lipgloss.Color(colorCurrentFg))
	}
	return s
}

// Key is one entry of a help line: the key to press and what it does.
type Key struct {
	Key, Action string
}

// Help renders keys as one faint line, such as "tab select • esc cancel".
func Help(keys []Key) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k.Key + " " + k.Action
	}
	return Faint().Render(strings.Join(parts, Separator))
}

// HelpWidth is the display width of Help(keys).
func HelpWidth(keys []Key) int {
	w := 0
	for i, k := range keys {
		if i > 0 {
			w += lipgloss.Width(Separator)
		}
		w += lipgloss.Width(k.Key) + 1 + lipgloss.Width(k.Action)
	}
	return w
}
