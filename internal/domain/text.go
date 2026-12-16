package domain

// IsBidiControl reports whether r is an invisible Unicode bidirectional
// formatting character: the Arabic letter mark, the left-to-right and
// right-to-left marks, the embeddings and overrides, and the isolates.
// These reorder the text around them on displays that apply the
// bidirectional algorithm, so hmm never shows them as they are.
func IsBidiControl(r rune) bool {
	switch {
	case r == 0x061c, // arabic letter mark
		r == 0x200e, r == 0x200f, // left-to-right and right-to-left marks
		r >= 0x202a && r <= 0x202e, // embeddings, pop and overrides
		r >= 0x2066 && r <= 0x2069: // isolates
		return true
	}
	return false
}
