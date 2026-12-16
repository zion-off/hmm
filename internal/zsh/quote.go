// Package zsh renders structured command arguments as Zsh text. It owns
// quoting and spacing for both standalone prefixes and widget insertions.
// Every function here is pure: no I/O, no terminal state, no parsing of
// rendered text back into arguments.
package zsh

import "strings"

// Quote renders one literal argument so Zsh reads it back as exactly that
// argument, with no expansion. Safe ASCII words matching
// [A-Za-z0-9_./,+-]+ stay unquoted. Anything else is wrapped in single
// quotes; an embedded single quote closes the quote, emits \' and reopens
// it. The empty argument renders as a pair of single quotes, so it
// stays one argument.
//
// Quote renders exactly one word. Rendering an option together with its
// value is the caller's job, so the separator never ends up quoted.
func Quote(token string) string {
	if isSafeWord(token) {
		return token
	}
	return singleQuote(token)
}

// singleQuote wraps s in single quotes. Each embedded single quote closes
// the quote, emits a backslash-escaped quote and reopens. It works on
// bytes, so the content is preserved exactly, whatever its encoding.
func singleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// isSafeWord reports whether s is a nonempty run of [A-Za-z0-9_./,+-].
func isSafeWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isSafeByte(s[i]) {
			return false
		}
	}
	return true
}

func isSafeByte(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	switch c {
	case '_', '.', '/', ',', '+', '-':
		return true
	}
	return false
}
