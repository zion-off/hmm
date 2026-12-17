package config

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// fallbackDefaults is the fallback for every settings problem: the file
// is discarded as a unit.
const fallbackDefaults = "using default settings, with the help probe asking first"

// maxFieldLen bounds how much of a user-written key a diagnostic repeats.
const maxFieldLen = 64

// Diagnostic describes why config.toml was discarded. Line and Field are
// zero when unknown. It never carries setting values or file contents.
type Diagnostic struct {
	Path     string // the settings file
	Line     int    // 1-based line, or 0 when unknown
	Field    string // dotted setting name, such as zsh.pick_key, or ""
	Reason   string
	Fallback string
}

// String renders the diagnostic as one line, such as
//
//	/home/u/.config/hmm/config.toml:3: cache.enabled: wrong type, found a TOML string, expected a boolean; using default settings, with the help probe asking first
//
// Non-printable characters are escaped so the line is safe to show on a
// terminal. The caller adds any program prefix.
func (d Diagnostic) String() string {
	var b strings.Builder
	b.WriteString(printable(d.Path))
	if d.Line > 0 {
		b.WriteString(":")
		b.WriteString(strconv.Itoa(d.Line))
	}
	b.WriteString(": ")
	if d.Field != "" {
		b.WriteString(printable(truncate(d.Field, maxFieldLen)))
		b.WriteString(": ")
	}
	b.WriteString(printable(d.Reason))
	if d.Fallback != "" {
		b.WriteString("; ")
		b.WriteString(d.Fallback)
	}
	return b.String()
}

// printable escapes invalid UTF-8 and non-printable runes.
func printable(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b.WriteString(`\x`)
			b.WriteString(strconv.FormatUint(uint64(s[i]), 16))
		case !unicode.IsPrint(r):
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// truncate shortens s to at most n bytes on a rune boundary, marking the
// cut with "...".
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}
