package viewer

import (
	"reflect"
	"testing"

	"github.com/clipperhouse/displaywidth"
)

func rowTexts(rows []row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text
	}
	return out
}

func TestWrapLineBreaksAtSpaces(t *testing.T) {
	got := rowTexts(wrapLine([]rune("omit blank lines between"), nil, 11))
	want := []string{"omit blank", "lines", "between"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWrapLineHardBreaksLongWords(t *testing.T) {
	got := rowTexts(wrapLine([]rune("abcdefghij"), nil, 4))
	want := []string{"abcd", "efgh", "ij"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWrapLineKeepsIndentationWithItsWord(t *testing.T) {
	got := rowTexts(wrapLine([]rune("    --compact"), nil, 8))
	want := []string{"    --co", "mpact"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWrapLineMarksMatches(t *testing.T) {
	rows := wrapLine([]rune("omit blank lines"), []match{{5, 10}}, 40)
	if len(rows) != 1 || rows[0].text != "omit [[blank]] lines" || !rows[0].marked {
		t.Fatalf("got %+v", rows)
	}
}

func TestWrapLineReopensMatchAcrossRows(t *testing.T) {
	line := []rune("xx abcdefghij")
	rows := wrapLine(line, []match{{3, 13}}, 9)
	got := rowTexts(rows)
	want := []string{"xx", "[[abcde]]", "[[fghij]]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if rows[0].marked || !rows[1].marked || !rows[2].marked {
		t.Fatalf("marked flags wrong: %+v", rows)
	}
}

func TestWrapLineRespectsWidth(t *testing.T) {
	line := []rune("The quick brown fox jumps over the lazy dog, 日本語のテキスト and more words")
	matches := findMatches(line, []rune("o"))
	for width := 6; width <= 40; width++ {
		for _, r := range wrapLine(line, matches, width) {
			if w := displaywidth.String(r.text); w > width {
				t.Fatalf("width %d: row %q is %d cells", width, r.text, w)
			}
		}
	}
}

func TestWrapLineProgressesAtTinyWidths(t *testing.T) {
	line := []rune("abc")
	for width := -1; width <= 2; width++ {
		rows := wrapLine(line, []match{{0, 3}}, width)
		if len(rows) != 3 {
			t.Fatalf("width %d: got %q", width, rowTexts(rows))
		}
	}
}

func TestWrapLineEmpty(t *testing.T) {
	if got := wrapLine(nil, nil, 10); len(got) != 1 || got[0].text != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"right fits", truncateRight("hello", 5), "hello"},
		{"right cut", truncateRight("hello world", 8), "hello..."},
		{"right tiny", truncateRight("hello", 2), "he"},
		{"right zero", truncateRight("hello", 0), ""},
		{"left fits", truncateLeft("query", 5), "query"},
		{"left cut", truncateLeft("a long query", 8), "...query"},
		{"left tiny", truncateLeft("query", 2), "ry"},
		{"left zero", truncateLeft("query", 0), ""},
		{"left wide", truncateLeft("日本語", 5), "...語"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
