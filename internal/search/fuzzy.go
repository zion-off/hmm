package search

import "slices"

// minFuzzyRunes is the shortest query word, in characters, that the fuzzy
// tier considers. Shorter words would match too much by accident.
const minFuzzyRunes = 4

// withinOneEdit reports whether a and b differ by at most one inserted,
// deleted or substituted character. It compares characters, not bytes,
// so a non-ASCII letter counts as one edit.
func withinOneEdit(a, b string) bool {
	if a == b {
		return true
	}
	short, long := []rune(a), []rune(b)
	if len(short) > len(long) {
		short, long = long, short
	}
	if len(long)-len(short) > 1 {
		return false
	}
	i := 0
	for i < len(short) && short[i] == long[i] {
		i++
	}
	if len(short) == len(long) {
		return slices.Equal(short[i+1:], long[i+1:])
	}
	return slices.Equal(short[i:], long[i+1:])
}
