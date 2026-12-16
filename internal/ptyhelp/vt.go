// Package ptyhelp is a reusable pseudoterminal harness for interactive
// tests. This file holds a small terminal emulator: it replays what a
// program wrote to a pseudoterminal into a grid of cells, so assertions
// can check what a user would see rather than how a renderer chose to
// draw it. Inline renderers redraw only changed cells, so raw output
// cannot be searched for on-screen text.
package ptyhelp

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// vt is a small terminal emulator for tests. It replays what a program
// wrote to a pseudoterminal into a grid of cells, so assertions can check
// what a user would see rather than how the renderer chose to draw it.
// It implements the cursor, erase, insert/delete, scroll and repeat
// controls an inline renderer uses and ignores modes, queries, colors and
// string sequences. Unhandled controls are collected in unknown.
type VT struct {
	rows, cols int
	grid       [][]rune
	row, col   int
	saveRow    int
	saveCol    int
	top, bot   int // scroll region, inclusive
	autowrap   bool
	pendWrap   bool
	last       rune
	unknown    []string
}

func NewVT(rows, cols int) *VT {
	v := &VT{rows: rows, cols: cols, autowrap: true}
	v.grid = make([][]rune, rows)
	for i := range v.grid {
		v.grid[i] = blankRow(cols)
	}
	v.top, v.bot = 0, rows-1
	return v
}

func blankRow(cols int) []rune {
	r := make([]rune, cols)
	for i := range r {
		r[i] = ' '
	}
	return r
}

// resize changes the grid size without reflowing, as xterm does.
func (v *VT) Resize(rows, cols int) {
	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = blankRow(cols)
		if i < v.rows {
			copy(grid[i], v.grid[i])
		}
	}
	v.grid, v.rows, v.cols = grid, rows, cols
	v.top, v.bot = 0, rows-1
	v.row = min(v.row, rows-1)
	v.col = min(v.col, cols-1)
	v.pendWrap = false
}

// lines returns the screen rows with trailing blanks removed.
func (v *VT) Lines() []string {
	out := make([]string, v.rows)
	for i, r := range v.grid {
		out[i] = strings.TrimRight(strings.ReplaceAll(string(r), "\x00", ""), " ")
	}
	return out
}

func (v *VT) Text() string {
	return strings.Join(v.Lines(), "\n")
}

func (v *VT) Write(s string) {
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == 0x1b:
			i = v.escape(s, i)
			continue
		case c == '\r':
			v.col, v.pendWrap = 0, false
		case c == '\n', c == 0x0b, c == 0x0c:
			v.lineFeed()
		case c == '\b':
			v.col, v.pendWrap = max(v.col-1, 0), false
		case c == '\t':
			v.col = min((v.col/8+1)*8, v.cols-1)
		case c < 0x20 || c == 0x7f:
			// other controls, including BEL, are ignored
		default:
			r, size := utf8.DecodeRuneInString(s[i:])
			v.put(r)
			i += size
			continue
		}
		i++
	}
}

func (v *VT) put(r rune) {
	w := displaywidth.Rune(r)
	if w == 0 {
		return
	}
	if v.pendWrap && v.autowrap {
		v.col = 0
		v.lineFeed()
	}
	v.pendWrap = false
	if v.col+w > v.cols {
		if !v.autowrap {
			v.col = v.cols - w
		} else {
			v.col = 0
			v.lineFeed()
		}
	}
	v.grid[v.row][v.col] = r
	if w == 2 && v.col+1 < v.cols {
		v.grid[v.row][v.col+1] = 0
	}
	v.last = r
	if v.col+w >= v.cols {
		v.col = v.cols - 1
		v.pendWrap = true
		return
	}
	v.col += w
}

func (v *VT) lineFeed() {
	v.pendWrap = false
	if v.row == v.bot {
		v.scrollUp(1)
		return
	}
	v.row = min(v.row+1, v.rows-1)
}

func (v *VT) scrollUp(n int) {
	for range n {
		copy(v.grid[v.top:v.bot], v.grid[v.top+1:v.bot+1])
		v.grid[v.bot] = blankRow(v.cols)
	}
}

func (v *VT) scrollDown(n int) {
	for range n {
		copy(v.grid[v.top+1:v.bot+1], v.grid[v.top:v.bot])
		v.grid[v.top] = blankRow(v.cols)
	}
}

// escape handles the sequence starting at s[i] and returns the index
// just past it.
func (v *VT) escape(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[':
		return v.csi(s, i+2)
	case ']', 'P', '_', '^', 'X':
		return skipString(s, i+2)
	case '7':
		v.saveRow, v.saveCol = v.row, v.col
	case '8':
		v.row, v.col = v.saveRow, v.saveCol
	case 'M':
		if v.row == v.top {
			v.scrollDown(1)
		} else {
			v.row = max(v.row-1, 0)
		}
	case 'D':
		v.lineFeed()
	case 'E':
		v.col = 0
		v.lineFeed()
	case '(', ')', '*', '+', '#', '%', ' ':
		return min(i+3, len(s)) // designations take one more byte
	}
	return i + 2
}

// skipString skips an OSC, DCS, APC, PM or SOS string ended by BEL or ST.
func skipString(s string, i int) int {
	for ; i < len(s); i++ {
		if s[i] == 0x07 {
			return i + 1
		}
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}

func (v *VT) csi(s string, i int) int {
	start := i
	private := byte(0)
	if i < len(s) && strings.IndexByte("?<=>", s[i]) >= 0 {
		private = s[i]
		i++
	}
	paramStart := i
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == ';' || s[i] == ':') {
		i++
	}
	params := s[paramStart:i]
	interStart := i
	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}
	if i >= len(s) {
		return len(s)
	}
	final := s[i]
	if private != 0 || i > interStart {
		return i + 1 // modes, queries and other private controls
	}
	n := func(idx, def int) int {
		fields := strings.Split(params, ";")
		if idx >= len(fields) || fields[idx] == "" {
			return def
		}
		value, err := strconv.Atoi(strings.SplitN(fields[idx], ":", 2)[0])
		if err != nil || value == 0 {
			return def
		}
		return value
	}
	v.pendWrap = false
	switch final {
	case 'A':
		v.row = max(v.row-n(0, 1), 0)
	case 'B':
		v.row = min(v.row+n(0, 1), v.rows-1)
	case 'C':
		v.col = min(v.col+n(0, 1), v.cols-1)
	case 'D':
		v.col = max(v.col-n(0, 1), 0)
	case 'E':
		v.row, v.col = min(v.row+n(0, 1), v.rows-1), 0
	case 'F':
		v.row, v.col = max(v.row-n(0, 1), 0), 0
	case 'G', '`':
		v.col = min(n(0, 1)-1, v.cols-1)
	case 'd':
		v.row = min(n(0, 1)-1, v.rows-1)
	case 'H', 'f':
		v.row, v.col = min(n(0, 1)-1, v.rows-1), min(n(1, 1)-1, v.cols-1)
	case 'J':
		v.eraseDisplay(n(0, 0))
	case 'K':
		v.eraseLine(n(0, 0))
	case 'X':
		for c := v.col; c < min(v.col+n(0, 1), v.cols); c++ {
			v.grid[v.row][c] = ' '
		}
	case '@':
		k := min(n(0, 1), v.cols-v.col)
		line := v.grid[v.row]
		copy(line[v.col+k:], line[v.col:v.cols-k])
		for c := v.col; c < v.col+k; c++ {
			line[c] = ' '
		}
	case 'P':
		k := min(n(0, 1), v.cols-v.col)
		line := v.grid[v.row]
		copy(line[v.col:], line[v.col+k:])
		for c := v.cols - k; c < v.cols; c++ {
			line[c] = ' '
		}
	case 'L', 'M':
		top := v.top
		v.top = v.row
		if final == 'L' {
			v.scrollDown(n(0, 1))
		} else {
			v.scrollUp(n(0, 1))
		}
		v.top = top
	case 'S':
		v.scrollUp(n(0, 1))
	case 'T':
		v.scrollDown(n(0, 1))
	case 'b':
		for range n(0, 1) {
			v.put(v.last)
		}
	case 'I':
		v.col = min((v.col/8+n(0, 1))*8, v.cols-1)
	case 'Z':
		v.col = max(((v.col+7)/8-n(0, 1))*8, 0)
	case 'r':
		v.top, v.bot = n(0, 1)-1, min(n(1, v.rows), v.rows)-1
		v.row, v.col = 0, 0
	case 'm', 'n', 'c', 't', 'q':
		// styles, reports and window operations do not change cells
	default:
		v.unknown = append(v.unknown, "CSI "+s[start:i+1])
	}
	return i + 1
}

func (v *VT) eraseDisplay(mode int) {
	switch mode {
	case 0:
		v.eraseLine(0)
		for r := v.row + 1; r < v.rows; r++ {
			v.grid[r] = blankRow(v.cols)
		}
	case 1:
		v.eraseLine(1)
		for r := 0; r < v.row; r++ {
			v.grid[r] = blankRow(v.cols)
		}
	case 2, 3:
		for r := range v.grid {
			v.grid[r] = blankRow(v.cols)
		}
	}
}

func (v *VT) eraseLine(mode int) {
	line := v.grid[v.row]
	from, to := v.col, v.cols
	switch mode {
	case 1:
		from, to = 0, v.col+1
	case 2:
		from = 0
	}
	for c := from; c < min(to, v.cols); c++ {
		line[c] = ' '
	}
}

// Unknown lists control sequences the emulator does not implement, so a
// test can report them instead of silently misrendering.
func (v *VT) Unknown() []string { return v.unknown }
