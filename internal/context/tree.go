package context

import (
	"strings"

	"hmm/internal/domain"

	"mvdan.cc/sh/v3/syntax"
)

// form names one shell form the command search may walk into. Forms are
// gated so widening the accepted syntax enables a form rather than
// rewriting the search.
type form uint8

const (
	formPipeline form = iota
)

// formsEnabled is the closed set of shell forms the search walks into
// today. A form not enabled here is refused with its own message.
var formsEnabled = map[form]bool{
	formPipeline: true,
}

// segment is one simple command of a line: its parsed words and the byte
// range they occupy.
type segment struct {
	words []word
	start int
	end   int
}

// lineTree is the parsed shape of a line: its simple-command segments in
// line order and the pipe operators between them.
type lineTree struct {
	segments []segment
	pipes    []domain.Span
}

// parseLine parses text as the supported shell subset and returns its
// shape. Everything outside the enabled forms — assignments, comments,
// multiple lines, operators, redirections, expansions and unsupported
// syntax — is a rejection. A POSIX parse alone is not accepted as proof
// of safe Zsh placement: the shape below is deliberately narrower.
func parseLine(text string) (lineTree, Rejection) {
	if strings.TrimSpace(text) == "" {
		return lineTree{}, reject(RejectEmpty, "the line is empty")
	}
	if strings.Contains(text, "\n") {
		return lineTree{}, reject(RejectMultiple, "multiple lines are not supported")
	}
	parser := syntax.NewParser(syntax.KeepComments(true))
	file, err := parser.Parse(strings.NewReader(text), "hmm")
	if err != nil {
		return lineTree{}, reject(RejectParse, "the line is not complete, supported shell syntax")
	}
	if hasComment(file) {
		return lineTree{}, reject(RejectComment, "comments are not supported")
	}
	if len(file.Stmts) != 1 {
		return lineTree{}, reject(RejectMultiple, "only one simple command is supported")
	}
	var tree lineTree
	if r := collectStmt(text, &tree, file.Stmts[0]); !r.OK() {
		return lineTree{}, r
	}
	return tree, Rejection{}
}

// collectStmt walks one statement into the tree, refusing the statement
// shapes no enabled form covers.
func collectStmt(text string, tree *lineTree, stmt *syntax.Stmt) Rejection {
	if len(stmt.Redirs) > 0 {
		return reject(RejectOperator, "redirections are not supported")
	}
	if stmt.Negated || stmt.Background || stmt.Coprocess || stmt.Semicolon.IsValid() {
		return reject(RejectOperator, "negation, backgrounding and command separators are not supported")
	}
	return collectCommand(text, tree, stmt.Cmd)
}

// collectCommand walks one command node into the tree. The enabled forms
// decide which compound shapes are searched; every other shape is a
// rejection, so a line is never guessed at.
func collectCommand(text string, tree *lineTree, cmd syntax.Command) Rejection {
	switch c := cmd.(type) {
	case *syntax.CallExpr:
		return collectCall(text, tree, c)
	case *syntax.BinaryCmd:
		if c.Op == syntax.Pipe && formsEnabled[formPipeline] {
			if r := collectStmt(text, tree, c.X); !r.OK() {
				return r
			}
			tree.pipes = append(tree.pipes, pipeSpan(c.OpPos))
			return collectStmt(text, tree, c.Y)
		}
		if c.Op == syntax.PipeAll {
			return reject(RejectOperator, "the |& operator is not supported")
		}
		return reject(RejectOperator, "command lists are not supported")
	default:
		return reject(RejectOperator, "subshells, groups and compound commands are not supported")
	}
}

// collectCall appends one simple command's words as a segment. The words
// themselves are literal or quoted: a word carrying an expansion or an
// incomplete escape is a rejection.
func collectCall(text string, tree *lineTree, call *syntax.CallExpr) Rejection {
	if len(call.Assigns) > 0 {
		return reject(RejectAssignment, "assignments are not supported")
	}
	if len(call.Args) == 0 {
		return reject(RejectEmpty, "the line is empty")
	}
	words, r := wordsOf(text, call.Args)
	if !r.OK() {
		return r
	}
	tree.segments = append(tree.segments, segment{
		words: words,
		start: words[0].span.Start,
		end:   words[len(words)-1].span.End,
	})
	return Rejection{}
}

// segmentAt returns the segment the cursor targets. Each segment owns
// everything from its first word up to the next segment's first word,
// and the last owns the rest of the line; a cursor before every word
// targets the first segment, where the boundary rules refuse it.
func (t lineTree) segmentAt(cursor int) int {
	for i := range t.segments {
		if i+1 == len(t.segments) || cursor < t.segments[i+1].start {
			return i
		}
	}
	return len(t.segments) - 1
}

// pipeText is the literal text of a pipe operator token.
const pipeText = "|"

// pipeSpan is the byte span of a pipe operator.
func pipeSpan(pos syntax.Pos) domain.Span {
	at := int(pos.Offset())
	return domain.Span{Start: at, End: at + len("|")}
}
