package context

import (
	"slices"

	"hmm/internal/domain"
)

// boundary decides insertion eligibility at the cursor: whether an
// insertion may land there, why not, and the byte offset it would land
// at. regionEnd is the end of the command being edited: the line's end
// for the last pipeline stage, the pipe's offset for any earlier one,
// so an insertion never lands in a later stage.
func boundary(src string, words []word, existing []Present, classes []classified, grammar Grammar, facts docFacts, cursor, regionEnd int) (bool, string, int) {
	switch grammar {
	case GrammarGrep:
		return boundaryGrep(src, words, existing, classes, cursor, regionEnd)
	case GrammarFind:
		return boundaryFind(src, words, existing, classes, cursor, regionEnd)
	default:
		return boundaryGeneric(src, words, existing, classes, facts, cursor, regionEnd)
	}
}

// blockedAfter reports whether the cursor sits at or after the end of a
// flag whose interpretation is not settled: an unknown spelling, a
// read-only declaration, or a value that has not arrived yet. Nothing
// may be inserted where it could become part of that flag.
func blockedAfter(existing []Present, cursor int) bool {
	for _, p := range existing {
		if !p.Certain && cursor >= p.Span.End {
			return true
		}
	}
	return false
}

// slotOK reports whether the cursor falls between tokens rather than
// inside one, and never between a flag and the value it owns.
func slotOK(words []word, existing []Present, cursor int) bool {
	for _, w := range words {
		if cursor > w.span.Start && cursor < w.span.End {
			return false
		}
	}
	for _, p := range existing {
		if p.HasValue && p.Arity == domain.ArityRequired && p.Join == domain.JoinSeparate {
			if cursor >= p.Span.End && cursor < p.ValueSpan.End {
				return false
			}
		}
	}
	return true
}

// optionRegion returns the end of the command word and the byte offset
// where the first operand or separator begins, or the region's end
// when there is none.
func optionRegion(regionEnd int, words []word, classes []classified) (int, int) {
	commandEnd := words[0].span.End
	operandStart := regionEnd
	for i := 1; i < len(words); i++ {
		if classes[i].kind == tokOperand || classes[i].kind == tokSeparator {
			operandStart = words[i].span.Start
			break
		}
	}
	return commandEnd, operandStart
}

// boundaryGrep places insertions after the command and before the
// first operand or separator, never splitting a token or an option
// from its value. A cursor past that point is not a refusal: the
// insertion lands at the first operand, where options belong.
func boundaryGrep(src string, words []word, existing []Present, classes []classified, cursor, regionEnd int) (bool, string, int) {
	_ = src
	commandEnd, operandStart := optionRegion(regionEnd, words, classes)
	if cursor < commandEnd {
		return false, "the cursor is inside or before the command name", commandEnd
	}
	at := min(cursor, operandStart)
	if !slotOK(words, existing, at) {
		return false, "the cursor would split a token or an option from its value", at
	}
	if blockedAfter(existing, at) {
		return false, "an option before the cursor is unknown or incomplete", at
	}
	return true, "", at
}

// A list of subcommands without flags needs no leading option slot.
func boundaryGeneric(src string, words []word, existing []Present, classes []classified, facts docFacts, cursor, regionEnd int) (bool, string, int) {
	commandsOnly := facts.doc != nil && len(facts.doc.Subcommands) > 0 &&
		!slices.ContainsFunc(facts.doc.Options, func(o domain.Option) bool { return o.ID.Scope == "" })
	if !commandsOnly && !facts.leadingOptions() {
		return false, "the manual does not show options before operands; browse only", cursor
	}
	return boundaryGrep(src, words, existing, classes, cursor, regionEnd)
}

// boundaryFind places insertions at the end of a line that has exactly
// one literal starting path and complete predicates, with no grouping,
// boolean operators or actions.
func boundaryFind(src string, words []word, existing []Present, classes []classified, cursor, regionEnd int) (bool, string, int) {
	_ = src
	if cursor != regionEnd {
		return false, "find predicates are added at the end of the line", regionEnd
	}
	if len(words) < 2 {
		return false, "find needs a starting path before it can take predicates", regionEnd
	}
	path := words[1]
	if isFlagShaped(path.text) || path.text == "--" {
		return false, "the starting path is missing; find needs one literal path", regionEnd
	}
	if path.globbing {
		return false, "the starting path contains glob characters and is not a literal path", regionEnd
	}
	paths := 0
	for i := 1; i < len(words); i++ {
		switch classes[i].kind {
		case tokOperand:
			paths++
		case tokUnclassified:
			return false, "the line contains syntax find cannot place predicates after", regionEnd
		}
	}
	if paths != 1 {
		return false, "find takes exactly one starting path in this version", regionEnd
	}
	for _, p := range existing {
		if isFindOperator(p.Spelling) || isFindAction(p.Spelling) {
			return false, "grouping, boolean operators and actions make the line read-only", regionEnd
		}
	}
	if blockedAfter(existing, cursor) {
		return false, "an option on the line is unknown or incomplete", regionEnd
	}
	return true, "", regionEnd
}
