package context

import "hmm/internal/domain"

// Resolve interprets one shell line against the document snapshot,
// which may be nil when no documentation was found: the line is still
// parsed and its structure returned, but every spelling reads as
// unknown. Composition and Explain consume the result; neither decides
// command grammar itself.
func Resolve(line domain.Line, doc *domain.Document) (Resolved, Rejection) {
	tree, r := parseLine(line.Text)
	if !r.OK() {
		return Resolved{}, r
	}
	words := tree.segments[tree.segmentAt(line.Cursor)].words
	name, r := commandOf(words)
	if !r.OK() {
		return Resolved{}, r
	}
	grammar := grammarFor(name)
	facts := newDocFacts(doc)
	existing, classes := classify(words, grammar, facts)
	resolved := Resolved{
		Line:     domain.Line{Text: line.Text, Cursor: line.Cursor, Tokens: tokensOf(words)},
		Command:  name,
		Grammar:  grammar,
		Existing: existing,
		Roles:    roles(classes, existing, grammar),
	}
	resolved.Editable, resolved.Reason, resolved.Boundary = boundary(line.Text, words, existing, classes, grammar, facts, line.Cursor)
	return resolved, Rejection{}
}

func grammarFor(name string) Grammar {
	switch name {
	case "grep":
		return GrammarGrep
	case "find":
		return GrammarFind
	default:
		return GrammarGeneric
	}
}

func tokensOf(words []word) []domain.Token {
	tokens := make([]domain.Token, len(words))
	for i, w := range words {
		tokens[i] = domain.Token{Text: w.text, Span: w.span, Quoted: w.quoted}
	}
	return tokens
}

// roles turns the walk into the per-token interpretation Explain shows.
func roles(classes []classified, existing []Present, grammar Grammar) []Role {
	out := make([]Role, len(classes))
	operandOrdinal := 0
	for i, c := range classes {
		r := Role{Token: i, Present: -1}
		switch c.kind {
		case tokCommand:
			r.Kind = RoleCommand
		case tokFlag:
			r.Kind = RoleFlag
			r.Present = c.present
		case tokValue:
			r.Kind = RoleFlagValue
			r.Present = c.present
			r.Label = ValueLabel(existing[c.present])
		case tokSeparator:
			r.Kind = RoleSeparator
		case tokOperand:
			r.Kind = RoleOperand
			r.Label = operandLabel(grammar, existing, operandOrdinal)
			operandOrdinal++
		case tokUnclassified:
			r.Kind = RoleUnclassified
		}
		out[i] = r
	}
	return out
}

const (
	genericArgumentLabel = "Argument"
	valueLabelPrefix     = "Value for "
)

// ValueLabel names the value associated with a present flag, whether the
// value is a separate word or attached inside the flag's own token. It is
// the one place that label is built.
func ValueLabel(p Present) string {
	return valueLabelPrefix + p.ValueOwner()
}

// operandLabel names an operand by position and grammar: grep's first
// operand is the pattern unless an existing option already supplies
// one; find's first operand is the starting path; the rest are generic.
func operandLabel(grammar Grammar, existing []Present, ordinal int) string {
	switch grammar {
	case GrammarGrep:
		if ordinal == 0 && !grepPatternSupplied(existing) {
			return grepPatternLabel
		}
		return grepFileLabel
	case GrammarFind:
		if ordinal == 0 {
			return findPathLabel
		}
		return genericArgumentLabel
	default:
		return genericArgumentLabel
	}
}
