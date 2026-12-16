package viewer

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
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

// TestSearchWrapsLongLineInLinearTime renders a line of half a million
// identical runes searched with a one-rune query, so every rune is a
// match and the line wraps into tens of thousands of rows. Work that
// rescans the match list per rune or per row takes minutes here; the
// bound is generous so only that kind of regression fails.
func TestSearchWrapsLongLineInLinearTime(t *testing.T) {
	const runes = 500_000
	doc := domain.Document{
		Command: "reporter",
		Source:  domain.SourceManual,
		Label:   "reporter(1)",
		Text:    strings.Repeat("a", runes),
	}
	m := New(doc, FromBeginning(), ModeEmbedded).WithSize(80, 20)
	type rendered struct {
		view string
		cmd  tea.Cmd
	}
	done := make(chan rendered, 1)
	go func() {
		m, cmd := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		done <- rendered{view: m.View(), cmd: cmd}
	}()
	select {
	case got := <-done:
		if got.cmd != nil {
			t.Fatal("typing the query returned a command")
		}
		if !strings.Contains(got.view, markOpen+"aaa") {
			t.Fatalf("view does not mark the matches:\n%s", got.view)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("rendering a fully matched long line took more than 5 seconds")
	}
}
