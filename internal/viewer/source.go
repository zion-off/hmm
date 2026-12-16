package viewer

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
)

// tabStop is the column multiple a tab advances to when source text is
// laid out for display.
const tabStop = 8

// replacement stands in for a control character so that source text is
// always displayed as text, never interpreted as a terminal control.
const replacement = '?'

// source is a document's sanitized text split into display lines. Each
// line is safe to print: tabs are expanded and remaining control
// characters are replaced. Search and rendering both operate on these
// display lines, so a highlighted match is exactly what was searched.
type source struct {
	lines  [][]rune
	starts []int // byte offset in the document text where each line begins
}

func newSource(text string) source {
	var src source
	if text == "" {
		return src
	}
	offset := 0
	raw := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for _, line := range raw {
		src.starts = append(src.starts, offset)
		src.lines = append(src.lines, displayRunes(strings.TrimSuffix(line, "\r")))
		offset += len(line) + 1
	}
	return src
}

// displayRunes expands tabs and replaces control characters so the line
// can be printed verbatim.
func displayRunes(line string) []rune {
	out := make([]rune, 0, utf8.RuneCountInString(line))
	col := 0
	for _, r := range line {
		switch {
		case r == '\t':
			pad := tabStop - col%tabStop
			for range pad {
				out = append(out, ' ')
			}
			col += pad
		case unicode.IsControl(r) || r == utf8.RuneError:
			out = append(out, replacement)
			col++
		default:
			out = append(out, r)
			col += displaywidth.Rune(r)
		}
	}
	return out
}

// lineAt returns the index of the display line containing the byte
// offset, which must lie within the document text.
func (s source) lineAt(offset int) int {
	line := 0
	for i, start := range s.starts {
		if start > offset {
			break
		}
		line = i
	}
	return line
}

// Start says where a viewer visit begins: at a known excerpt, or at the
// beginning of the source.
type Start struct {
	excerpt domain.Span
	known   bool
}

// FromBeginning starts a visit at the first line of the source.
func FromBeginning() Start {
	return Start{}
}

// AtExcerpt starts a visit at the line containing the excerpt's first
// byte. An empty excerpt, or one outside the document text, is treated as
// unknown and the visit starts at the beginning instead.
func AtExcerpt(excerpt domain.Span) Start {
	return Start{excerpt: excerpt, known: true}
}

// line resolves the start against the document text and its display
// lines.
func (st Start) line(text string, src source) int {
	if !st.known || len(src.lines) == 0 {
		return 0
	}
	span := st.excerpt
	if span.Start < 0 || span.Start >= span.End || span.End > len(text) {
		return 0
	}
	return src.lineAt(span.Start)
}
