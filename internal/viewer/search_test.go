package viewer

import (
	"reflect"
	"testing"
)

func TestFindMatchesIsLiteralAndCaseInsensitive(t *testing.T) {
	cases := []struct {
		line, query string
		want        []match
	}{
		{"Omit Blank lines", "blank", []match{{5, 10}}},
		{"OMIT BLANK", "Blank", []match{{5, 10}}},
		{"aaaa", "aa", []match{{0, 2}, {2, 4}}},
		{"abc", "a.c", nil},
		{"a.c and abc", "a.c", []match{{0, 3}}},
		{"use [x] here", "[x]", []match{{4, 7}}},
		{"x*", ".*", nil},
		{"temperature 5\u212a", "5k", []match{{12, 14}}}, // Kelvin sign folds to k
		{"Straße", "STRASSE", nil},                       // no multi-rune folding
		{"short", "longer query", nil},
		{"anything", "", nil},
	}
	for _, tc := range cases {
		got := findMatches([]rune(tc.line), []rune(tc.query))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("findMatches(%q, %q) = %v, want %v", tc.line, tc.query, got, tc.want)
		}
	}
}

func TestMatchingLines(t *testing.T) {
	lines := [][]rune{[]rune("Alpha"), []rune("beta"), []rune("ALPHABET"), []rune("")}
	if got := matchingLines(lines, []rune("alpha")); !reflect.DeepEqual(got, []int{0, 2}) {
		t.Fatalf("got %v", got)
	}
	if got := matchingLines(lines, nil); got != nil {
		t.Fatalf("empty query matched %v", got)
	}
}
