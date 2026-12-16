package zsh

import (
	"fmt"
	"strconv"
	"strings"

	"hmm/internal/domain"
)

// RenderStandalone renders the accepted standalone prefix: the command
// name, rendered by renderCommand, followed by each composed argument,
// rendered by renderArg and separated by single spaces. It adds no
// trailing newline; the entry point writes that.
func RenderStandalone(command string, ins domain.Insertion) string {
	if len(ins.Args) == 0 {
		return renderCommand(command)
	}
	return renderCommand(command) + " " + renderArgs(ins.Args)
}

// renderCommand renders a command name in command position. A name that
// is a Zsh reserved word is always single-quoted, so Zsh reads it as a
// command name rather than as syntax; any other name goes through Quote.
func renderCommand(command string) string {
	if isReservedWord(command) {
		return singleQuote(command)
	}
	return Quote(command)
}

// RenderInsertion renders the text the widget inserts at line.Cursor: the
// composed arguments, rendered by renderArg and separated by single
// spaces, plus only the separators the edit needs. It adds one leading space when the text left of the cursor
// ends in a token, and one trailing space unless the text right of the
// cursor already begins with whitespace. Existing text on either side is
// never trimmed or altered; the caller inserts the result at line.Cursor.
// An empty insertion renders as the empty string.
//
// A cursor outside the line is clamped to its nearest end.
func RenderInsertion(line domain.Line, ins domain.Insertion) string {
	if len(ins.Args) == 0 {
		return ""
	}
	text := renderArgs(ins.Args)

	cursor := min(max(line.Cursor, 0), len(line.Text))
	if leftEndsInToken(line, cursor) {
		text = " " + text
	}
	if !startsWithBlank(line.Text[cursor:]) {
		text += " "
	}
	return text
}

// replySeparator ends the byte count that precedes an insertion landing
// left of the cursor. The control character cannot start a rendered
// insertion.
const replySeparator = "\x1f"

// RenderReply is the widget's stdout line for an insertion that belongs
// back bytes left of the cursor: the count, a separator and the text.
// With back at zero the text is the reply as it is, and hmm-pick inserts
// it at the cursor.
func RenderReply(back int, text string) string {
	if back <= 0 {
		return text
	}
	return strconv.Itoa(back) + replySeparator + text
}

// renderArg renders one composed argument. Quote applies to the literal
// word and to the value, never to the separator between an option and its
// value:
//
//	LiteralArg("*.go")                        '*.go'
//	OptionArg("-i", JoinSeparate, "")          -i
//	OptionArg("-name", JoinSeparate, "*.go")   -name '*.go'
//	OptionArg("-I", JoinAttached, "my dir")    -I'my dir'
//	OptionArg("--output", JoinEquals, "a b")   --output='a b'
//
// A non-empty Word wins; an arg with neither Word nor Spelling is the
// literal empty word and renders as a pair of single quotes. The spelling goes through Quote as
// well, which leaves every safe-word spelling unchanged and keeps a
// spelling such as -? from being read as a glob. Join is a closed set; an
// undeclared Join value is a programming error and panics rather than
// guessing a placement.
func renderArg(arg domain.Arg) string {
	if arg.Word != "" || arg.Spelling == "" {
		return Quote(arg.Word)
	}
	spelling := Quote(arg.Spelling)
	if arg.Value == "" {
		return spelling
	}
	value := Quote(arg.Value)
	switch arg.Join {
	case domain.JoinSeparate:
		return spelling + " " + value
	case domain.JoinAttached:
		return spelling + value
	case domain.JoinEquals:
		return spelling + "=" + value
	default:
		panic(fmt.Sprintf("zsh: undeclared join %d for %q", arg.Join, arg.Spelling))
	}
}

func renderArgs(args []domain.Arg) string {
	words := make([]string, len(args))
	for i, arg := range args {
		words[i] = renderArg(arg)
	}
	return strings.Join(words, " ")
}

// leftEndsInToken reports whether the text before cursor ends in a word:
// either its last byte is not a blank, or a parsed token ends exactly at
// the cursor (a word whose last character is an escaped blank).
func leftEndsInToken(line domain.Line, cursor int) bool {
	if cursor > 0 && !isBlank(line.Text[cursor-1]) {
		return true
	}
	for _, tok := range line.Tokens {
		if tok.Span.Start < tok.Span.End && tok.Span.End == cursor {
			return true
		}
	}
	return false
}

func startsWithBlank(s string) bool {
	return s != "" && isBlank(s[0])
}

// isBlank reports whether c separates words in a Zsh command line.
func isBlank(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n'
}
