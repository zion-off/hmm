package lineview

import (
	"errors"
	"strings"
	"testing"
)

func TestRowsAfter(t *testing.T) {
	cases := []struct{ col, text, width, want int }{
		{10, 0, 80, 0},
		{10, 20, 80, 0},
		{10, 70, 80, 0},
		{10, 71, 80, 1},
		{0, 160, 80, 1},
		{0, 161, 80, 2},
	}
	for _, c := range cases {
		if got := rowsAfter(c.col, c.text, c.width); got != c.want {
			t.Errorf("rowsAfter(%d, %d, %d) = %d, want %d", c.col, c.text, c.width, got, c.want)
		}
	}
}

func TestDrawPadsAndRestoresTheCursor(t *testing.T) {
	a := Anchor{row: 3, col: 6, capacity: 8}
	if got, want := a.Draw("-i x"), "\x1b7\x1b[3;6H-i x    \x1b8"; got != want {
		t.Fatalf("Draw = %q, want %q", got, want)
	}
	if got, want := a.Draw("-i -n 'TODO'"), "\x1b7\x1b[3;6H-i -n '…\x1b8"; got != want {
		t.Fatalf("Draw of a long suffix = %q, want %q", got, want)
	}
}

func TestFinishLeavesTheCursorWhereTheShellHadIt(t *testing.T) {
	a := Anchor{row: 3, col: 6, capacity: 12, original: "x y", lead: 2}
	var b strings.Builder
	if err := a.Finish(&b); err != nil {
		t.Fatal(err)
	}
	if got, want := b.String(), "\x1b[3;6Hx y         \x1b[3;8H"; got != want {
		t.Fatalf("Finish = %q, want %q", got, want)
	}
}

func TestMakeRoomReservesThePickerRows(t *testing.T) {
	if got, want := makeRoom(2, 4), "\r\n\r\n\r\n\r\n\r\n\x1b[3A"; got != want {
		t.Fatalf("makeRoom(2, 4) = %q, want %q", got, want)
	}
	if got, want := makeRoom(2, 1), "\r\n\r\n"; got != want {
		t.Fatalf("makeRoom(2, 1) = %q, want %q", got, want)
	}
}

func TestParseReportTakesTheLastReport(t *testing.T) {
	row, col, ok := parseReport([]byte("typed\x1b[5;1R\x1b[12;34R"))
	if !ok || row != 12 || col != 34 {
		t.Fatalf("parseReport = %d, %d, %v", row, col, ok)
	}
	if _, _, ok := parseReport([]byte("\x1b[0;3R")); ok {
		t.Fatal("a zero row was accepted")
	}
}

func TestLineStart(t *testing.T) {
	cases := []struct {
		name                          string
		col, left, right, width, want int
		wrapped                       bool
	}{
		{"after a prompt", 13, 10, 5, 80, 3, false},
		{"at the screen edge", 11, 10, 0, 80, 1, false},
		{"filling the row", 41, 10, 40, 80, 31, false},
		{"left half wrapped from the row above", 5, 10, 0, 80, 0, true},
		{"right half running onto the next row", 75, 10, 7, 80, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := lineStart(c.col, c.left, c.right, c.width)
			if c.wrapped {
				if !errors.Is(err, ErrWrapped) {
					t.Fatalf("lineStart = %d, %v, want ErrWrapped", got, err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("lineStart = %d, %v, want %d", got, err, c.want)
			}
		})
	}
}

func TestUnderDrawsMarksOnTheRowBelow(t *testing.T) {
	u := Under{Anchor: Anchor{row: 3, col: 12, capacity: 8}, start: 3}
	if got, want := u.Draw("     ^^"), "\x1b7\x1b[4;1H\x1b[2K\x1b[4;3H     ^^\x1b8"; got != want {
		t.Fatalf("Draw = %q, want %q", got, want)
	}
	var b strings.Builder
	if err := u.Finish(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), "\x1b[4;1H\x1b[2K") || !strings.HasSuffix(b.String(), "\x1b[3;12H") {
		t.Fatalf("Finish = %q, want the marks row cleared and the cursor back at the anchor", b.String())
	}
}
