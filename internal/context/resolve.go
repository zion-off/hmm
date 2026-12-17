package context

import (
	"slices"
	"strings"

	"hmm/internal/domain"
)

// DocLookup returns the document for one command, or one command with
// a subcommand chain, or nil when none was found. Resolution calls it as
// the walk meets the commands of a line; it never runs anything.
type DocLookup func(command string, words []string) *domain.Document

// SingleDoc returns a lookup that answers with doc for the one manual
// it documents, and nothing for any other command or chain.
func SingleDoc(doc *domain.Document) DocLookup {
	return func(command string, words []string) *domain.Document {
		if doc != nil && ManualOf(command, words) == doc.Command {
			return doc
		}
		return nil
	}
}

// ManualOf names the manual that documents one command, or one command
// with a subcommand chain: git-log for git log.
func ManualOf(command string, words []string) string {
	return strings.Join(append([]string{command}, words...), "-")
}

// DisplayOf names one command with a subcommand chain the way it is
// typed: git log, docker compose up.
func DisplayOf(command string, words []string) string {
	return strings.Join(append([]string{command}, words...), " ")
}

// Resolve interprets one shell line against the documentation the
// lookup supplies, which may be nil for commands with no manual: the
// line is still parsed and its structure returned, but every spelling
// of an undocumented command reads as unknown. Every command of the
// line is classified, so Explain can label them all; composition and
// Explain consume the result, and neither decides command grammar
// itself.
//
// In a pipeline the cursor picks the stage: the target's grammar,
// flags and boundary all read that stage, while the roles still cover
// every token of the line.
func Resolve(line domain.Line, docs DocLookup) (Resolved, Rejection) {
	return resolveLine(line, docs, true)
}

// ResolveTarget is Resolve for the picker: only the command the cursor
// targets is classified, and the lookup is never asked about another
// command of the line. The roles still cover every token, but outside
// the target they only name command words.
func ResolveTarget(line domain.Line, docs DocLookup) (Resolved, Rejection) {
	return resolveLine(line, docs, false)
}

func resolveLine(line domain.Line, docs DocLookup, whole bool) (Resolved, Rejection) {
	tree, r := parseLine(line.Text)
	if !r.OK() {
		return Resolved{}, r
	}
	target := tree.segmentAt(line.Cursor)
	levels, pending, r := levelsOf(docs, tree.segments[target])
	if !r.OK() {
		return Resolved{}, r
	}
	goal, goalAt := levelAtCursor(levels, line.Cursor)
	resolved := Resolved{
		Line:     domain.Line{Text: line.Text, Cursor: line.Cursor, Tokens: tokensOf(tree)},
		Command:  DisplayOf(goal.root, goal.chain),
		Root:     goal.root,
		Words:    slices.Clone(goal.chain),
		Grammar:  goal.grammar,
		Existing: goal.existing,
		Target:   tokenOf(tree, target, goal.start),
		Doc:      goal.doc,
	}
	// The probe's candidates belong to the level that owns them: an
	// offer is made only when the cursor targets that level.
	if goalAt == len(levels)-1 {
		resolved.Pending = pending
	}
	if whole {
		resolved.Roles = rolesOfLine(tree, target, levels, docs)
	} else {
		resolved.Roles = rolesOfTarget(tree, target, levels)
	}
	facts := newDocFacts(goal.doc)
	resolved.Editable, resolved.Reason, resolved.Boundary = boundary(line.Text, goal.words, goal.existing, goal.classes, goal.grammar, facts, line.Cursor, regionEnd(tree, target, len(line.Text)))
	if IsWrapper(goal.command) {
		// A wrapper is never the edit target: without the command it
		// wraps on the line, there is nothing to edit.
		resolved.Editable = false
		resolved.Reason = goal.command + " wraps another command, which is not on the line; add it to edit its options"
	}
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

// levelAtCursor returns the level the cursor targets and its index:
// each level owns the bytes from its command word up to the next
// level's command word, and the last owns the rest of the segment.
func levelAtCursor(levels []level, cursor int) (level, int) {
	for i := range levels {
		if i+1 == len(levels) || cursor < levels[i+1].words[0].span.Start {
			return levels[i], i
		}
	}
	return levels[len(levels)-1], len(levels) - 1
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

// tokenOf returns the token index of one word of a segment.
func tokenOf(tree lineTree, segment, word int) int {
	index := 0
	for i := range tree.segments {
		if i > 0 {
			index++ // the pipe before this segment
		}
		if i == segment {
			return index + word
		}
		index += len(tree.segments[i].words)
	}
	return index
}

// rolesOfLine returns one role per line token, in order. The target
// segment keeps the classification the walk made, level by level;
// every other segment is classified on its own grammar and its own
// documentation, so Explain can label every command of the line. Pipe
// operators are separators. Roles outside the target never index
// Resolved.Existing, so they carry Present -1; their labels were
// already computed from their own classification.
func rolesOfLine(tree lineTree, target int, levels []level, docs DocLookup) []Role {
	var out []Role
	for i, seg := range tree.segments {
		if i > 0 {
			out = append(out, Role{Kind: RolePipe, Present: -1})
		}
		if i == target {
			out = append(out, levelRoles(levels)...)
			continue
		}
		otherName := seg.words[0].text
		otherGrammar := grammarFor(otherName)
		otherExisting, otherClasses := classify(seg.words, otherGrammar, newDocFacts(docs(otherName, nil)))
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

// levelRoles returns the roles of the target segment's levels in word
// order. Only the deepest level is the target: the levels above it
// wrap it, and their roles never index Resolved.Existing.
func levelRoles(levels []level) []Role {
	var out []Role
	goal := len(levels) - 1
	for i, lvl := range levels {
		part := roles(lvl.classes, lvl.existing, lvl.grammar)
		if i != goal {
			for j := range part {
				part[j].Present = -1
			}
		}
		out = append(out, part...)
	}
	return out
}

// rolesOfTarget covers every token of the line without consulting
// documentation outside the target segment: the picker never reads
// those roles, so nothing outside the target is looked up. The target
// keeps its classification; other segments name their command word and
// leave the rest unclassified.
func rolesOfTarget(tree lineTree, target int, levels []level) []Role {
	var out []Role
	for i, seg := range tree.segments {
		if i > 0 {
			out = append(out, Role{Kind: RolePipe, Present: -1})
		}
		if i == target {
			out = append(out, levelRoles(levels)...)
			continue
		}
		for j := range seg.words {
			role := Role{Kind: RoleUnclassified, Present: -1}
			if j == 0 {
				role.Kind = RoleCommand
			}
			out = append(out, role)
		}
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
