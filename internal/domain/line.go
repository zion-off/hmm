package domain

// Token is one parsed word of a line: its literal value and the original
// bytes it came from.
type Token struct {
	Text   string // literal value after quote removal
	Span   Span   // original bytes within Line.Text
	Quoted bool   // the word came from quoted text
}

// Line is a shell line under inspection. Text holds the original bytes
// and Cursor is a UTF-8 byte offset, derived from the byte length of the
// left part of the buffer. Tokens are filled by the shell parser. Display
// widths belong to rendering, never to these offsets.
type Line struct {
	Text   string
	Cursor int
	Tokens []Token
}
