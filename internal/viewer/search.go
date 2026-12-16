package viewer

import "unicode"

// match is a half-open rune range [start, end) within one display line.
type match struct {
	start int
	end   int
}

// findMatches returns the leftmost non-overlapping occurrences of query in
// line, compared rune by rune with Unicode case folding. The query is
// literal text: no pattern syntax and no synonyms.
func findMatches(line, query []rune) []match {
	if len(query) == 0 || len(query) > len(line) {
		return nil
	}
	var found []match
	for i := 0; i+len(query) <= len(line); {
		if foldedPrefix(line[i:], query) {
			found = append(found, match{start: i, end: i + len(query)})
			i += len(query)
			continue
		}
		i++
	}
	return found
}

func foldedPrefix(text, prefix []rune) bool {
	for i, r := range prefix {
		if !foldEqual(text[i], r) {
			return false
		}
	}
	return true
}

// foldEqual reports whether a and b are equal under simple Unicode case
// folding, such as k, K and the Kelvin sign.
func foldEqual(a, b rune) bool {
	if a == b {
		return true
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

// matchingLines returns the indexes of the lines that contain query.
func matchingLines(lines [][]rune, query []rune) []int {
	if len(query) == 0 {
		return nil
	}
	var found []int
	for i, line := range lines {
		if containsFolded(line, query) {
			found = append(found, i)
		}
	}
	return found
}

func containsFolded(line, query []rune) bool {
	for i := 0; i+len(query) <= len(line); i++ {
		if foldedPrefix(line[i:], query) {
			return true
		}
	}
	return false
}
