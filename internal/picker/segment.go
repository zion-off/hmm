package picker

import (
	"charm.land/lipgloss/v2"

	"hmm/internal/search"
	"hmm/internal/theme"
	"hmm/internal/viewer"
)

// segment is a piece of a picker line; see theme.Segment.
type segment = theme.Segment

func plain(text string) segment { return theme.Text(text) }

func styled(text string, style lipgloss.Style) segment { return theme.Styled(text, style) }

func segmentsWidth(segs []segment) int { return theme.Width(segs) }

func render(segs []segment, width int) string { return theme.Line(segs, width) }

func renderCurrent(segs []segment, width int) string { return theme.CurrentLine(segs, width) }

// matchSegments splits text into segments, styling the spans the search
// matched with match and the rest with base. Spans are rune offsets into
// text before display sanitizing, which keeps rune positions.
func matchSegments(text string, spans []search.Span, base, match lipgloss.Style) []segment {
	runes := []rune(viewer.DisplayText(text))
	return rangeSegments(runes, runeRange{0, len(runes)}, spans, base, match)
}

// runeRange is a half-open range of rune offsets.
type runeRange struct {
	start, end int
}

// rangeSegments is matchSegments for the runes in r alone.
func rangeSegments(runes []rune, r runeRange, spans []search.Span, base, match lipgloss.Style) []segment {
	var segs []segment
	at := r.start
	for _, sp := range spans {
		start, end := min(max(sp.Start, at), r.end), min(sp.End, r.end)
		if start >= end {
			continue
		}
		if start > at {
			segs = append(segs, styled(string(runes[at:start]), base))
		}
		segs = append(segs, styled(string(runes[start:end]), match))
		at = end
	}
	if at < r.end {
		segs = append(segs, styled(string(runes[at:r.end]), base))
	}
	return segs
}

// wrapRunes breaks runes into lines, the first at most first cells wide
// and the rest at most rest cells, after the last space that fits and
// inside a word only when one word is wider than a line. Lines keep their
// offsets into runes, so match spans still line up.
func wrapRunes(runes []rune, first, rest int) []runeRange {
	var lines []runeRange
	start := 0
	for start < len(runes) {
		for start < len(runes) && runes[start] == ' ' {
			start++
		}
		if start == len(runes) {
			break
		}
		width := rest
		if len(lines) == 0 {
			width = first
		}
		width = max(width, 1)
		end, used, lastSpace := start, 0, -1
		for end < len(runes) {
			rw := textWidth(string(runes[end]))
			if used+rw > width {
				break
			}
			if runes[end] == ' ' {
				lastSpace = end
			}
			used += rw
			end++
		}
		if end < len(runes) && lastSpace > start {
			end = lastSpace
		}
		if end == start {
			end++
		}
		lines = append(lines, runeRange{start, end})
		start = end
	}
	return lines
}
