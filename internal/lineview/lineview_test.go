package lineview

import "testing"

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
