// Package lineview draws on the shell line while a session runs below
// it: the picker's live preview of the edited line, or Explain's marks
// under the selected part. It is a terminal adapter: it asks the
// terminal where the cursor is, reserves rows under the line, and writes
// at that fixed place. Callers pass display-safe text.
package lineview

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/clipperhouse/displaywidth"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

var (
	// ErrNoReport means the terminal didn't report the cursor position
	// in time, so the line can't be found on screen.
	ErrNoReport = errors.New("the terminal did not report the cursor position")
	// ErrScrolledOff means making room for the picker scrolled the line
	// off the top of the screen.
	ErrScrolledOff = errors.New("the edited line scrolled off the screen")
	// ErrWrapped means the line takes more than one row, so no single
	// row runs under all of it.
	ErrWrapped = errors.New("the edited line takes more than one row")
)

const reportTimeout = 500 * time.Millisecond

// Anchor is where drawing starts, at or left of where the shell's cursor
// sat, and how many cells follow it in the rows kept for the line: the
// rest of the line's rows and one spare row to grow into.
type Anchor struct {
	row, col int // 1-based screen position
	capacity int
	original string
	lead     int // cells between the anchor and the shell's cursor
}

// Size reports the terminal's width and height in cells.
func Size(tty *os.File) (width, height int, err error) {
	width, height, err = term.GetSize(int(tty.Fd()))
	if err != nil {
		return 0, 0, fmt.Errorf("reading the terminal size: %w", err)
	}
	return width, height, nil
}

// Reserve finds the cursor, moves below the line and its spare row, and
// makes room for a picker of frameHeight rows so drawing it never
// scrolls the line away. It leaves the cursor on the picker's first row.
// before is the displayed text left of the cursor that a preview also
// redraws, and after is the right half as displayed; the anchor sits at
// the start of before, and a line whose before does not fit on the
// cursor's row returns ErrWrapped.
func Reserve(tty *os.File, before, after string, frameHeight int) (Anchor, error) {
	return reserve(tty, before, after, frameHeight, func(int, int) error { return nil })
}

// Under is a line that fits on one row, with the row beneath it, the
// line's spare row, free for marks lined up with the line's cells.
type Under struct {
	Anchor
	start int // 1-based column of the line's first cell
}

// ReserveUnder is Reserve for a line whose parts are marked from the row
// beneath it. left is the line's left half as displayed. A line on more
// than one row returns ErrWrapped before anything is drawn.
func ReserveUnder(tty *os.File, left, right string, frameHeight int) (Under, error) {
	start := 0
	a, err := reserve(tty, "", right, frameHeight, func(col, width int) error {
		var err error
		start, err = lineStart(col, displaywidth.String(left), displaywidth.String(right), width)
		return err
	})
	if err != nil {
		return Under{}, err
	}
	return Under{Anchor: a, start: start}, nil
}

// Draw returns the sequence that writes marks on the row under the line,
// starting beneath its first cell, over whatever the row held, leaving
// the cursor where it was.
func (u Under) Draw(marks string) string {
	return "\x1b7" + cursorTo(u.row+1, 1) + "\x1b[2K" + cursorTo(u.row+1, u.start) + marks + "\x1b8"
}

// Finish clears the marks and puts the cursor back at the anchor, so the
// shell's redraw finds the line as it left it.
func (u Under) Finish(w io.Writer) error {
	if _, err := io.WriteString(w, cursorTo(u.row+1, 1)+"\x1b[2K"); err != nil {
		return fmt.Errorf("clearing the marks: %w", err)
	}
	return u.Anchor.Finish(w)
}

// lineStart returns the 1-based column of a line's first cell from the
// cursor's column after its left half, or ErrWrapped when the line
// doesn't fit on the cursor's row.
func lineStart(col, leftWidth, rightWidth, width int) (int, error) {
	start := col - leftWidth
	if start < 1 || col-1+rightWidth > width {
		return 0, ErrWrapped
	}
	return start, nil
}

// reserve finds the cursor, lets check refuse the line before anything
// is drawn, and makes room below the line's spare row. The anchor sits
// where before starts.
func reserve(tty *os.File, before, after string, frameHeight int, check func(col, width int) error) (Anchor, error) {
	fd := int(tty.Fd())
	width, _, err := Size(tty)
	if err != nil {
		return Anchor{}, err
	}
	state, err := term.MakeRaw(fd)
	if err != nil {
		return Anchor{}, fmt.Errorf("switching the terminal to raw mode: %w", err)
	}
	defer func() { _ = term.Restore(fd, state) }()

	_, col, err := position(tty)
	if err != nil {
		return Anchor{}, err
	}
	if err := check(col, width); err != nil {
		return Anchor{}, err
	}
	col -= displaywidth.String(before)
	if col < 1 {
		return Anchor{}, ErrWrapped
	}
	original := before + after
	rows := rowsAfter(col-1, displaywidth.String(original), width)
	down := rows + 2 // the line's remaining rows, the spare row, then the picker
	if _, err := io.WriteString(tty, makeRoom(down, frameHeight)); err != nil {
		return Anchor{}, fmt.Errorf("making room for the picker: %w", err)
	}
	top, _, err := position(tty)
	if err != nil {
		return Anchor{}, err
	}
	if top-down < 1 {
		return Anchor{}, ErrScrolledOff
	}
	return Anchor{
		row:      top - down,
		col:      col,
		capacity: width - (col - 1) + (rows+1)*width - 1,
		original: original,
		lead:     displaywidth.String(before),
	}, nil
}

// Draw returns the sequence that writes suffix at the anchor, padded
// over whatever was there and cut with "…" when it doesn't fit, leaving
// the cursor where it was.
func (a Anchor) Draw(suffix string) string {
	return "\x1b7" + a.moveTo() + fit(suffix, a.capacity) + "\x1b8"
}

// Finish puts the original text back and the cursor where the shell
// left it, so the shell's redraw finds the line as it left it.
func (a Anchor) Finish(w io.Writer) error {
	if _, err := io.WriteString(w, a.moveTo()+fit(a.original, a.capacity)+cursorTo(a.row, a.col+a.lead)); err != nil {
		return fmt.Errorf("restoring the line: %w", err)
	}
	return nil
}

func (a Anchor) moveTo() string {
	return cursorTo(a.row, a.col)
}

func cursorTo(row, col int) string {
	return fmt.Sprintf("\x1b[%d;%dH", row, col)
}

// rowsAfter is how many rows below the cursor's row text of the given
// width occupies when it starts at column col (0-based) on a terminal
// width cells wide.
func rowsAfter(col, textWidth, width int) int {
	if textWidth == 0 || width < 1 {
		return 0
	}
	return (col + textWidth - 1) / width
}

// makeRoom moves down so the picker's first row is down rows below the
// cursor, then reserves the picker's remaining rows and comes back up,
// scrolling the screen now rather than while the picker draws.
func makeRoom(down, frameHeight int) string {
	s := strings.Repeat("\r\n", down+max(frameHeight-1, 0))
	if frameHeight > 1 {
		s += fmt.Sprintf("\x1b[%dA", frameHeight-1)
	}
	return s
}

// fit pads s with spaces to exactly capacity cells, cutting it with "…"
// when it is wider.
func fit(s string, capacity int) string {
	if capacity < 1 {
		return ""
	}
	if displaywidth.String(s) > capacity {
		s = displaywidth.TruncateString(s, capacity, "…")
	}
	return s + strings.Repeat(" ", capacity-displaywidth.String(s))
}

var reportPattern = regexp.MustCompile(`\x1b\[(\d+);(\d+)R`)

// position asks the terminal for the cursor position and waits briefly
// for the report. The terminal must be in raw mode.
func position(tty *os.File) (row, col int, err error) {
	if _, err := io.WriteString(tty, "\x1b[6n"); err != nil {
		return 0, 0, fmt.Errorf("asking for the cursor position: %w", err)
	}
	deadline := time.Now().Add(reportTimeout)
	var got []byte
	buf := make([]byte, 64)
	for {
		if row, col, ok := parseReport(got); ok {
			return row, col, nil
		}
		left := time.Until(deadline)
		if left <= 0 || !readable(tty, left) {
			return 0, 0, ErrNoReport
		}
		n, err := tty.Read(buf)
		if err != nil {
			return 0, 0, fmt.Errorf("reading the cursor position: %w", err)
		}
		got = append(got, buf[:n]...)
	}
}

// parseReport finds the last cursor position report in b.
func parseReport(b []byte) (row, col int, ok bool) {
	all := reportPattern.FindAllSubmatch(b, -1)
	if len(all) == 0 {
		return 0, 0, false
	}
	last := all[len(all)-1]
	row, rerr := strconv.Atoi(string(last[1]))
	col, cerr := strconv.Atoi(string(last[2]))
	if rerr != nil || cerr != nil || row < 1 || col < 1 {
		return 0, 0, false
	}
	return row, col, true
}

// readable waits up to timeout for input on tty. select works on
// terminals on both Linux and macOS, where poll does not.
func readable(tty *os.File, timeout time.Duration) bool {
	fd := int(tty.Fd())
	var set unix.FdSet
	set.Set(fd)
	tv := unix.NsecToTimeval(timeout.Nanoseconds())
	n, err := unix.Select(fd+1, &set, nil, nil, &tv)
	return err == nil && n > 0
}
