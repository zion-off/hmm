package context

import (
	"strings"

	"hmm/internal/domain"

	"mvdan.cc/sh/v3/syntax"
)

// word is one parsed word of a simple command: its literal value, its
// original bytes (raw), whether any part of it was quoted, and whether an
// active glob character makes the shell expand it as a pattern.
type word struct {
	text     string
	raw      string
	span     domain.Span
	quoted   bool
	globbing bool
}

// wordsOf parses one simple command's argument words: their literal
// values after quote removal, their original bytes and spans. A word
// carrying an expansion, a tilde, a brace expansion or an incomplete
// escape is a rejection rather than a guess.
func wordsOf(text string, args []*syntax.Word) ([]word, Rejection) {
	words := make([]word, 0, len(args))
	for _, arg := range args {
		lit, r := literalValue(arg)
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
		if lit.braceExpansion() {
			return nil, reject(RejectExpansion, "brace expansion is not supported")
		}
		words = append(words, word{
			text:     lit.text,
			raw:      raw,
			span:     span,
			quoted:   lit.quoted,
			globbing: lit.globbing(),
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

// literal is a word's value after quote removal. active marks, byte for
// byte, the characters the shell still interprets: those neither quoted
// nor escaped by a backslash.
type literal struct {
	text   string
	active []bool
	quoted bool
}

// literalValue returns the literal value of a word after quote removal,
// recording which characters are active and whether any part of the word
// was quoted. Words containing expansions are rejected rather than
// guessed at.
func literalValue(w *syntax.Word) (literal, Rejection) {
	var sb strings.Builder
	var active []bool
	quoted := false
	inert := func(s string) {
		sb.WriteString(s)
		for range len(s) {
			active = append(active, false)
		}
	}
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			active = decodeLit(&sb, active, p.Value)
		case *syntax.SglQuoted:
			if p.Dollar {
				return literal{}, reject(RejectExpansion, "ANSI-C quoting is not supported")
			}
			quoted = true
			inert(p.Value)
		case *syntax.DblQuoted:
			if p.Dollar {
				return literal{}, reject(RejectExpansion, "locale-specific quoting is not supported")
			}
			quoted = true
			for _, dp := range p.Parts {
				lit, ok := dp.(*syntax.Lit)
				if !ok {
					return literal{}, reject(RejectExpansion, "expansions inside quotes are not supported")
				}
				inert(decodeQuotedLit(lit.Value))
			}
		default:
			return literal{}, reject(RejectExpansion, "variable and command expansions are not supported")
		}
	}
	return literal{text: sb.String(), active: active, quoted: quoted}, Rejection{}
}

// globbing reports whether an active *, ? or [ makes the shell treat the
// word as a pattern that may expand to several paths.
func (l literal) globbing() bool {
	for i := 0; i < len(l.text); i++ {
		if l.active[i] && strings.IndexByte("*?[", l.text[i]) >= 0 {
			return true
		}
	}
	return false
}

// braceExpansion reports whether the word carries brace expansion: an
// active { followed later by an active } with a comma or .. between
// them, as in {a,b} or {1..3}. It is deliberately conservative: quoting
// the separator alone does not make the braces literal here. A brace
// pair without a separator stays literal, as it does in Zsh.
func (l literal) braceExpansion() bool {
	open, separated := false, false
	for i := 0; i < len(l.text); i++ {
		c := l.text[i]
		switch {
		case !open:
			open = c == '{' && l.active[i]
		case c == ',' || (c == '.' && i+1 < len(l.text) && l.text[i+1] == '.'):
			separated = true
		case c == '}' && l.active[i] && separated:
			return true
		}
	}
	return false
}

// decodeLit appends an unquoted literal to sb with its backslash escapes
// removed, extending active: a backslash makes the byte that follows
// literal and inactive.
func decodeLit(sb *strings.Builder, active []bool, s string) []bool {
	for i := 0; i < len(s); i++ {
		escaped := s[i] == '\\' && i+1 < len(s)
		if escaped {
			i++
		}
		sb.WriteByte(s[i])
		active = append(active, !escaped)
	}
	return active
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
