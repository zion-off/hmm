package search

import "testing"

func TestWithinOneEdit(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"line", "line", true},
		{"lime", "line", true},  // substitution
		{"lne", "line", true},   // insertion
		{"linee", "line", true}, // deletion
		{"directory", "drectory", true},
		{"line", "lines", true},
		{"line", "linear", false}, // two insertions
		{"lnie", "line", false},   // transposition is two edits
		{"lime", "lines", false},  // substitution plus insertion
		{"", "a", true},
		{"", "ab", false},
		{"café", "cafe", true}, // one character, two bytes
		{"naïve", "naive", true},
		{"naïve", "nave", true},
		{"naïve", "nive", false},
	}
	for _, c := range cases {
		if got := withinOneEdit(c.a, c.b); got != c.want {
			t.Errorf("withinOneEdit(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := withinOneEdit(c.b, c.a); got != c.want {
			t.Errorf("withinOneEdit(%q, %q) = %v, want %v", c.b, c.a, got, c.want)
		}
	}
}
