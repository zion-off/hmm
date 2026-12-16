package context

import (
	"strings"

	"hmm/internal/domain"

	"mvdan.cc/sh/v3/syntax"
)

// word is one parsed word of a simple command: its literal value, its
// original bytes, and whether any part of it was quoted.
type word struct {
	text   string
	span   domain.Span
	quoted bool
}

// parseSimple parses text as the supported shell subset: one simple
// command with a literal name, ordinary words, escapes, and balanced
// single or double quotes. Everything else — assignments, comments,
// multiple lines, operators, redirections, expansions, and unsupported
// syntax — is a rejection. A POSIX parse alone is not accepted as proof
// of safe Zsh placement: the shape below is deliberately narrower.
func parseSimple(text string) ([]word, Rejection) {
	if strings.TrimSpace(text) == "" {
		return nil, reject(RejectEmpty, "the line is empty")
	}
	if strings.Contains(text, "\n") {
		return nil, reject(RejectMultiple, "multiple lines are not supported")
	}
	parser := syntax.NewParser(syntax.KeepComments(true))
	file, err := parser.Parse(strings.NewReader(text), "hmm")
	if err != nil {
		return nil, reject(RejectParse, "the line is not complete, supported shell syntax")
	}
	if hasComment(file) {
		return nil, reject(RejectComment, "comments are not supported")
	}
	if len(file.Stmts) != 1 {
		return nil, reject(RejectMultiple, "only one simple command is supported")
	}
	stmt := file.Stmts[0]
	if len(stmt.Redirs) > 0 {
		return nil, reject(RejectOperator, "redirections are not supported")
	}
	if stmt.Negated || stmt.Background || stmt.Coprocess || stmt.Semicolon.IsValid() {
		return nil, reject(RejectOperator, "negation, backgrounding and command separators are not supported")
	}
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok {
		return nil, reject(RejectOperator, "pipelines and command lists are not supported")
	}
	if len(call.Assigns) > 0 {
		return nil, reject(RejectAssignment, "assignments are not supported")
	}
	if len(call.Args) == 0 {
		return nil, reject(RejectEmpty, "the line is empty")
	}
	words := make([]word, 0, len(call.Args))
	for _, arg := range call.Args {
		value, quoted, r := literalValue(arg)
		if !r.OK() {
			return nil, r
		}
		span := spanOf(arg)
		raw := text[span.Start:span.End]
		if incompleteEscape(raw) {
			return nil, reject(RejectParse, "the line is not complete, supported shell syntax")
		}
		if strings.HasPrefix(raw, "~") {
			return nil, reject(RejectExpansion, "tilde expansion is not supported")
		}
		if !quoted && isBraceExpansion(raw) {
			return nil, reject(RejectExpansion, "brace expansion is not supported")
		}
		words = append(words, word{
			text:   value,
			span:   span,
			quoted: quoted,
		})
	}
	return words, Rejection{}
}

func hasComment(file *syntax.File) bool {
	found := false
	syntax.Walk(file, func(n syntax.Node) bool {
		if _, ok := n.(*syntax.Comment); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

// literalValue returns the literal value of a word after quote removal,
// and whether any part of it was quoted. Words containing expansions are
// rejected rather than guessed at.
func literalValue(w *syntax.Word) (string, bool, Rejection) {
	var sb strings.Builder
	quoted := false
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			sb.WriteString(decodeLit(p.Value))
		case *syntax.SglQuoted:
			if p.Dollar {
				return "", false, reject(RejectExpansion, "ANSI-C quoting is not supported")
			}
			quoted = true
			sb.WriteString(p.Value)
		case *syntax.DblQuoted:
			if p.Dollar {
				return "", false, reject(RejectExpansion, "locale-specific quoting is not supported")
			}
			quoted = true
			for _, dp := range p.Parts {
				lit, ok := dp.(*syntax.Lit)
				if !ok {
					return "", false, reject(RejectExpansion, "expansions inside quotes are not supported")
				}
				sb.WriteString(decodeQuotedLit(lit.Value))
			}
		default:
			return "", false, reject(RejectExpansion, "variable and command expansions are not supported")
		}
	}
	return sb.String(), quoted, Rejection{}
}

// decodeLit removes backslash escapes from an unquoted literal: a
// backslash makes the byte that follows literal.
func decodeLit(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// decodeQuotedLit removes backslash escapes from a literal inside double
// quotes, where a backslash is special only before $, backquote, double
// quote, backslash, and a newline.
func decodeQuotedLit(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '$', '`', '"', '\\', '\n':
				i++
			}
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// spanOf converts a word's parser offsets into a domain span. This is the
// one place parser offsets cross into domain values; offsets of a parsed
// word always fit an int.
func spanOf(w *syntax.Word) domain.Span {
	return domain.Span{
		Start: int(w.Pos().Offset()),
		End:   int(w.End().Offset()),
	}
}

// incompleteEscape reports whether raw ends with a backslash that escapes
// nothing: an incomplete word, not a literal one. A word ending in quotes
// never ends in a backslash, so the raw bytes decide.
func incompleteEscape(raw string) bool {
	n := 0
	for i := len(raw) - 1; i >= 0 && raw[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

// isBraceExpansion reports whether an unquoted word carries brace
// expansion: a braced list {a,b} or range {a..b}. A brace without a
// comma or a range stays literal, as it does in Zsh.
func isBraceExpansion(raw string) bool {
	if !strings.Contains(raw, "{") || !strings.Contains(raw, "}") {
		return false
	}
	return strings.Contains(raw, ",") || strings.Contains(raw, "..")
}
