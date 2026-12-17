package context

import "hmm/internal/domain"

// Resolve interprets one shell line against the document snapshot,
// which may be nil when no documentation was found: the line is still
// parsed and its structure returned, but every spelling reads as
// unknown. Composition and Explain consume the result; neither decides
// command grammar itself.
//
// In a pipeline the cursor picks the stage: the target's grammar,
// flags and boundary all read that stage, while the roles still cover
// every token of the line.
func Resolve(line domain.Line, doc *domain.Document) (Resolved, Rejection) {
	tree, r := parseLine(line.Text)
	if !r.OK() {
		return Resolved{}, r
	}
	target := tree.segmentAt(line.Cursor)
	words := tree.segments[target].words
	name, r := commandOf(words)
	if !r.OK() {
		return Resolved{}, r
	}
	grammar := grammarFor(name)
	facts := newDocFacts(doc)
	existing, classes := classify(words, grammar, facts)
	resolved := Resolved{
		Line:     domain.Line{Text: line.Text, Cursor: line.Cursor, Tokens: tokensOf(tree)},
		Command:  name,
		Grammar:  grammar,
		Existing: existing,
		Roles:    rolesOfLine(tree, target, classes, existing, grammar),
		Target:   commandTokenOf(tree, target),
	}
	resolved.Editable, resolved.Reason, resolved.Boundary = boundary(line.Text, words, existing, classes, grammar, facts, line.Cursor, regionEnd(tree, target, len(line.Text)))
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

// regionEnd is the byte offset the target command owns up to: the
// line's end for the last pipeline stage, the pipe's offset for any
// earlier one, so an insertion never lands in a later stage.
func regionEnd(tree lineTree, target int, lineLen int) int {
	if target+1 < len(tree.segments) {
		return tree.pipes[target].Start
	}
	return lineLen
}

// tokensOf lays out the whole line's tokens in order: each segment's
// words, with the pipe operators between them.
func tokensOf(tree lineTree) []domain.Token {
	var tokens []domain.Token
	for i, seg := range tree.segments {
		if i > 0 {
			tokens = append(tokens, domain.Token{Text: pipeText, Span: tree.pipes[i-1]})
		}
		for _, w := range seg.words {
			tokens = append(tokens, domain.Token{Text: w.text, Span: w.span, Quoted: w.quoted})
		}
	}
	return tokens
}

// commandTokenOf returns the token index of segment i's command word.
func commandTokenOf(tree lineTree, segment int) int {
	index := 0
	for i := range tree.segments {
		if i > 0 {
			index++ // the pipe before this segment
		}
		if i == segment {
			return index
		}
		index += len(tree.segments[i].words)
	}
	return index
}

// rolesOfLine returns one role per line token, in order. The target
// segment keeps the classification the caller made; every other
// segment is classified on its own grammar with no documentation, so
// its flags read as unknown. Pipe operators are separators. Roles
// outside the target never index Resolved.Existing, so they carry
// Present -1; their labels were already computed from their own
// classification.
func rolesOfLine(tree lineTree, target int, classes []classified, existing []Present, grammar Grammar) []Role {
	var out []Role
	for i, seg := range tree.segments {
		if i > 0 {
			out = append(out, Role{Kind: RolePipe, Present: -1})
		}
		if i == target {
			out = append(out, roles(classes, existing, grammar)...)
			continue
		}
		otherGrammar := grammarFor(seg.words[0].text)
		otherExisting, otherClasses := classify(seg.words, otherGrammar, newDocFacts(nil))
		otherRoles := roles(otherClasses, otherExisting, otherGrammar)
		for j := range otherRoles {
			otherRoles[j].Present = -1
		}
		out = append(out, otherRoles...)
	}
	for i := range out {
		out[i].Token = i
	}
	return out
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
// value is a separate word or attached inside the flag's own token. It
// is the one place that label is built.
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
