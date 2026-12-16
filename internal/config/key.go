package config

import (
	"errors"
	"unicode/utf8"
)

// Key is a widget key sequence in bindkey notation, such as ^Xo. The zero
// Key leaves its widget unbound.
type Key struct{ notation string }

// Bound reports whether the key binds its widget.
func (k Key) Bound() bool { return k.notation != "" }

// String returns the key in bindkey notation, or "" when unbound.
func (k Key) String() string { return k.notation }

// SameSequence reports whether both keys are bound and bind the same key
// sequence, however each is spelled: ^Xo, ^xo and \C-xo are one key.
func (k Key) SameSequence(other Key) bool {
	return k.Bound() && other.Bound() && k.sequence() == other.sequence()
}

var errKeyNotation = errors.New("must contain only printable ASCII characters without whitespace")

// parseKey validates a configured key. An empty string is the unbound
// key; anything else must be printable ASCII without whitespace.
func parseKey(s string) (Key, error) {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c <= ' ' || c > '~' {
			return Key{}, errKeyNotation
		}
	}
	return Key{s}, nil
}

// metaOrder records a pending meta modifier and whether it was requested
// after a pending control modifier, which decides the order Zsh applies
// them in.
type metaOrder uint8

const (
	metaNone         metaOrder = iota
	metaFirst                  // \M- before any pending control
	metaAfterControl           // \M- while control is pending
)

// sequence decodes the notation into the bytes Zsh's bindkey binds. It
// follows Zsh's key string rules for bindkey: ^X sets control on the next
// character (^? is DEL), \C- and \M- set control and meta, \e and \E are
// ESC, \a \b \f \n \r \t \v are their control characters, \NNN is up to
// three octal digits, \xNN up to two characters read as a signed hex
// number, \uNNNN and \UNNNNNNNN are UTF-8 encoded code points, any
// other escaped character stands for itself, and a trailing lone \ or ^
// is literal. It is used only to compare keys; the notation itself is
// what the widgets bind.
func (k Key) sequence() string {
	n := k.notation
	out := make([]byte, 0, len(n))
	control := false
	meta := metaNone
	for i := 0; i < len(n); i++ {
		c := n[i]
		switch {
		case c == '\\' && i+1 < len(n):
			i++
			switch e := n[i]; e {
			case 'a':
				out = append(out, '\a')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'v':
				out = append(out, '\v')
			case 'e', 'E':
				out = append(out, 0x1b)
			case 'C':
				i = skipDash(n, i)
				control = true
				continue
			case 'M':
				i = skipDash(n, i)
				meta = metaFirst
				if control {
					meta = metaAfterControl
				}
				continue
			case 'u', 'U':
				// Zsh inserts the code point and leaves pending
				// modifiers for the next character.
				var r []byte
				r, i = codePoint(n, i)
				out = append(out, r...)
				continue
			case 'x':
				var b byte
				b, i = hexByte(n, i)
				out = append(out, b)
			case '0', '1', '2', '3', '4', '5', '6', '7':
				var b byte
				b, i = octalByte(n, i)
				out = append(out, b)
			default:
				out = append(out, e)
			}
		case c == '^' && !control && i+1 < len(n):
			control = true
			continue
		default:
			out = append(out, c)
		}
		last := &out[len(out)-1]
		if meta == metaAfterControl {
			*last |= 0x80
			meta = metaNone
		}
		if control {
			if *last == '?' {
				*last = 0x7f
			} else {
				*last &= 0x9f
			}
			control = false
		}
		if meta == metaFirst {
			*last |= 0x80
			meta = metaNone
		}
	}
	return string(out)
}

// skipDash steps over the optional dash of \C- or \M- at n[i+1].
func skipDash(n string, i int) int {
	if i+1 < len(n) && n[i+1] == '-' {
		return i + 1
	}
	return i
}

// octalByte reads the octal escape whose first digit is at n[i]: up to
// three octal digits. It returns the byte they denote, truncated as Zsh
// stores it in a char, and the index of the last digit.
func octalByte(n string, i int) (byte, int) {
	v, end := digits(n, i, 3, 8)
	return byte(v & 0xff), end - 1
}

// hexByte reads the \x escape whose x is at n[i]. Like Zsh, it parses the
// next two characters at most, as strtol does: an optional sign, then hex
// digits. It returns the byte, wrapped as Zsh stores a negative value in
// a char, and the index of the last character consumed. No digits denote
// NUL.
func hexByte(n string, i int) (byte, int) {
	start := i + 1
	end := min(start+2, len(n))
	negative := false
	if start < end && (n[start] == '-' || n[start] == '+') {
		negative = n[start] == '-'
		start++
	}
	v, stop := digits(n[:end], start, end-start, 16)
	b := byte(v & 0xff)
	if negative {
		b = -b
	}
	return b, stop - 1
}

// digits accumulates up to limit digits of the given base starting at
// n[start]. It returns their value and the index after the last digit.
// At most eight hex digits are read, so the value fits in 32 bits.
func digits(n string, start, limit int, base uint32) (uint32, int) {
	var v uint32
	end := start
	for ; end < len(n) && end-start < limit; end++ {
		d, ok := digitValue(n[end])
		if !ok || d >= base {
			break
		}
		v = v*base + d
	}
	return v, end
}

func digitValue(c byte) (uint32, bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0'), true
	case c >= 'a' && c <= 'f':
		return uint32(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return uint32(c-'A') + 10, true
	}
	return 0, false
}

// codePoint reads the hex digits of \u (up to four) or \U (up to eight)
// whose letter is at n[i] and returns the UTF-8 bytes and the index of
// the last character consumed. No digits denote NUL. Zsh refuses a
// surrogate and encodes a code point above U+10FFFF as extended UTF-8,
// which no terminal sends; the escape text of either is kept so it never
// compares equal to a different escape.
func codePoint(n string, i int) ([]byte, int) {
	limit := 4
	if n[i] == 'U' {
		limit = 8
	}
	v, end := digits(n, i+1, limit, 16)
	switch {
	case end == i+1:
		return []byte{0}, i
	case v > utf8.MaxRune || !utf8.ValidRune(rune(v)):
		return []byte(n[i-1 : end]), end - 1
	}
	return utf8.AppendRune(nil, rune(v)), end - 1
}
