package discovery

import (
	"strings"
	"unicode/utf8"

	"hmm/internal/domain"
)

const tabWidth = 8

// sanitize turns raw documentation bytes into display-safe text. It
// removes overstrike formatting, escape sequences and other terminal
// controls, normalizes line endings, expands tabs, maps typographic
// hyphens and minus signs to ASCII hyphen-minus so option spellings are
// literal, and trims trailing spaces and surrounding blank lines. Invalid
// UTF-8 becomes U+FFFD. Excerpt spans refer to the returned text.
func sanitize(raw []byte) string {
	var lines [][]rune
	var cur []rune
	col := 0
	flush := func() {
		lines = append(lines, trimRightSpaces(cur))
		cur = nil
		col = 0
	}
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRune(raw[i:])
		i += size
		switch {
		case r == '\n':
			flush()
		case r == '\r':
			if i < len(raw) && raw[i] == '\n' {
				i++
			}
			flush()
		case r == '\t':
			n := tabWidth - col%tabWidth
			for range n {
				cur = append(cur, ' ')
			}
			col += n
		case r == '\b':
			// Overstrike: "X\bX" is bold X and "_\bX" or "X\b_" is
			// underlined X. Keep the visible character once.
			if len(cur) == 0 || i >= len(raw) {
				continue
			}
			next, nsize := utf8.DecodeRune(raw[i:])
			if next == '\n' || next == '\r' || next == '\b' {
				continue
			}
			i += nsize
			if next == '_' {
				continue
			}
			if m := mapRune(next); m >= 0 && !isControl(m) {
				cur[len(cur)-1] = m
			}
		case r == 0x1b:
			i = skipEscape(raw, i)
		case r == 0x9b: // C1 CSI
			i = skipCSI(raw, i)
		case r == 0x9d: // C1 OSC
			i = skipString(raw, i)
		case isControl(r):
			// Drop remaining C0, DEL, C1 and invisible format controls.
		default:
			if m := mapRune(r); m >= 0 {
				cur = append(cur, m)
				col++
			}
		}
	}
	flush()

	start, end := 0, len(lines)
	for start < end && len(lines[start]) == 0 {
		start++
	}
	for end > start && len(lines[end-1]) == 0 {
		end--
	}
	var b strings.Builder
	for k, l := range lines[start:end] {
		if k > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(string(l))
	}
	return b.String()
}

// mapRune normalizes characters that make documented spellings differ
// from what a user types. It returns -1 to drop a rune.
func mapRune(r rune) rune {
	switch r {
	case '\u2010', '\u2011', '\u2212': // hyphen, non-breaking hyphen, minus
		return '-'
	case '\u00a0': // no-break space
		return ' '
	case '\u00ad': // soft hyphen
		return -1
	}
	return r
}

func isControl(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
		return true
	case r >= 0x200b && r <= 0x200d, // zero-width space and joiners
		r == 0xfeff, // zero-width no-break space
		domain.IsBidiControl(r):
		return true
	}
	return false
}

// skipEscape skips an escape sequence whose ESC has been consumed and
// returns the index after it.
func skipEscape(raw []byte, i int) int {
	if i >= len(raw) {
		return i
	}
	switch raw[i] {
	case '[':
		return skipCSI(raw, i+1)
	case ']', 'P', 'X', '^', '_':
		return skipString(raw, i+1)
	}
	// Two-byte sequence, possibly with intermediate bytes.
	for i < len(raw) && raw[i] >= 0x20 && raw[i] <= 0x2f {
		i++
	}
	if i < len(raw) {
		i++
	}
	return i
}

// skipCSI skips control sequence parameters through the final byte.
func skipCSI(raw []byte, i int) int {
	for i < len(raw) {
		c := raw[i]
		i++
		if c >= 0x40 && c <= 0x7e {
			return i
		}
		if c == '\n' {
			return i - 1
		}
	}
	return i
}

// skipString skips an OSC-style string through BEL or ST.
func skipString(raw []byte, i int) int {
	for i < len(raw) {
		switch raw[i] {
		case 0x07:
			return i + 1
		case 0x1b:
			if i+1 < len(raw) && raw[i+1] == '\\' {
				return i + 2
			}
		case '\n':
			return i
		}
		i++
	}
	return i
}

func trimRightSpaces(rs []rune) []rune {
	end := len(rs)
	for end > 0 && rs[end-1] == ' ' {
		end--
	}
	return rs[:end]
}
