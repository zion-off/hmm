package context

import (
	"strings"
	"unicode"

	"hmm/internal/domain"
)

// docFacts is the documented knowledge the classifier consults. A nil
// document reports every spelling as undocumented and no synopsis
// evidence.
type docFacts struct {
	doc      *domain.Document
	grouping bool // a dash followed by several letters may be grouped one-letter options
}

func newDocFacts(doc *domain.Document) docFacts {
	return docFacts{doc: doc, grouping: groupsShortOptions(doc)}
}

// groupsShortOptions reports whether the command can read a dash
// followed by several letters as grouped one-letter options, the way
// getopt does. A manual that documents a single-dash word option, such
// as find's -name or gcc's -Wall, reads such words whole. Placeholders
// such as grep's -NUM and numbers such as ps's -123 are not words.
func groupsShortOptions(doc *domain.Document) bool {
	if doc == nil {
		return false
	}
	for i := range doc.Options {
		for _, sp := range doc.Options[i].Spellings {
			if sp.ReadOnly != domain.ReadOnlyPlaceholder && isSingleDashWord(sp.Text) {
				return false
			}
		}
	}
	return true
}

func isSingleDashWord(text string) bool {
	if len(text) < 3 || text[0] != '-' || text[1] == '-' {
		return false
	}
	letters := 0
	for _, r := range text[1:] {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2
}

// spelling returns the documented facts for an exact spelling.
func (f docFacts) spelling(s string) (domain.Spelling, bool) {
	if f.doc == nil {
		return domain.Spelling{}, false
	}
	for i := range f.doc.Options {
		if sp, ok := f.doc.Options[i].FindSpelling(s); ok {
			return sp, true
		}
	}
	return domain.Spelling{}, false
}

// leadingOptions reports whether the documented synopsis shows options
// before operands, the evidence the generic grammar needs before it
// allows an insertion. Any usage line counts.
func (f docFacts) leadingOptions() bool {
	if f.doc == nil {
		return false
	}
	for _, line := range strings.Split(f.doc.Synopsis, "\n") {
		if showsLeadingOptions(line) {
			return true
		}
	}
	return false
}

// showsLeadingOptions reports whether a usage line puts options first:
// after the program name, whatever it is called, comes a bracketed group
// that starts with a dash or mentions options, such as [--compact],
// [-abc], [OPTION]... or [ POSIX or GNU style options ], or a bare
// OPTION word or option such as --env <env>. The program name is skipped by position because a manual
// may name the program differently from the command typed, as gawk's
// does for awk.
func showsLeadingOptions(line string) bool {
	rest := strings.TrimSpace(line)
	// Skip the program name, however many words it takes: a synopsis
	// names the full command, as git log's does, and may name the
	// program differently from the command typed, as gawk's does for
	// awk.
	operandFirst := false
	for rest != "" && !strings.HasPrefix(rest, "[") && !strings.HasPrefix(rest, "-") &&
		!strings.HasPrefix(strings.ToUpper(rest), "OPTION") {
		i := strings.IndexFunc(rest, unicode.IsSpace)
		if i < 0 {
			return false
		}
		operandFirst = operandFirst || looksLikeOperand(rest[:i])
		rest = strings.TrimSpace(rest[i:])
	}
	if group, ok := strings.CutPrefix(rest, "["); ok {
		end := strings.Index(group, "]")
		if end < 0 {
			return false
		}
		group = strings.TrimSpace(group[:end])
		return strings.HasPrefix(group, "-") || strings.Contains(strings.ToLower(group), "option")
	}
	if first, _, _ := strings.Cut(rest, " "); !operandFirst && first != "--" && isFlagShaped(first) {
		return true
	}
	return strings.HasPrefix(strings.ToUpper(rest), "OPTION")
}

// looksLikeOperand reports whether a synopsis word is an operand
// placeholder rather than part of the command's name: a <name>, a
// repeated word, or one written with capitals such as FILE.
func looksLikeOperand(word string) bool {
	return strings.HasPrefix(word, "<") || strings.HasSuffix(word, "...") || word != strings.ToLower(word)
}

// tokenKind classifies one token during the walk.
type tokenKind uint8

const (
	tokCommand tokenKind = iota
	tokFlag
	tokValue
	tokSeparator
	tokOperand
	tokUnclassified
)

// classified is one token's walk result.
type classified struct {
	kind    tokenKind
	present int // index into the returned Existing slice; -1 otherwise
}

// isFlagShaped reports whether text looks like an option: a dash
// followed by more, but never the bare "-" operand.
func isFlagShaped(text string) bool {
	return len(text) > 1 && text[0] == '-'
}

// classify walks the words after the command and returns the flags
// already present with each token's classification. The grammar selects
// the command-specific rule set.
func classify(words []word, grammar Grammar, facts docFacts) ([]Present, []classified) {
	if grammar == GrammarFind {
		return classifyFind(words, facts)
	}
	return classifyGrepGeneric(words, facts)
}

// classifyGrepGeneric reads the option region the way grep and generic
// commands lay it out: options, then a separator, then operands. Once
// the first operand appears, every later word is an operand, even one
// shaped like a flag. A flag whose interpretation is uncertain makes
// every later plain word unclassified rather than guessed at.
func classifyGrepGeneric(words []word, facts docFacts) ([]Present, []classified) {
	classes := make([]classified, len(words))
	for i := range classes {
		classes[i] = classified{present: -1}
	}
	classes[0] = classified{kind: tokCommand}
	existing := []Present{}
	uncertain := false
	separator := false
	operandSeen := false
	for i := 1; i < len(words); i++ {
		if uncertain {
			// nothing after an uncertain flag can be labelled with
			// confidence: a later word may still be its value
			classes[i] = classified{kind: tokUnclassified, present: -1}
			continue
		}
		if separator {
			classes[i] = classified{kind: tokOperand, present: -1}
			continue
		}
		if operandSeen {
			// after the first operand, a flag-shaped word is not an
			// operand with a known role: the command may reorder it
			kind := tokOperand
			if isFlagShaped(words[i].text) {
				kind = tokUnclassified
			}
			classes[i] = classified{kind: kind, present: -1}
			continue
		}
		flagAt := i
		w := words[i]
		if w.text == "--" {
			classes[i] = classified{kind: tokSeparator, present: -1}
			separator = true
			continue
		}
		if !isFlagShaped(w.text) {
			operandSeen = true
			classes[i] = classified{kind: tokOperand, present: -1}
			continue
		}
		p, certain := classifyFlag(w, facts)
		flagIdx := len(existing)
		if p.Arity == domain.ArityRequired && p.Join == domain.JoinSeparate && !p.HasValue && i+1 < len(words) {
			// a required separate value takes the next word unconditionally,
			// even one shaped like a flag or a separator
			i++
			p.HasValue = true
			p.ValueText = words[i].text
			p.ValueSpan = words[i].span
			classes[i] = classified{kind: tokValue, present: flagIdx}
		}
		if !p.HasValue && p.Arity == domain.ArityRequired && p.Join == domain.JoinSeparate {
			// the value has not arrived yet: a later word may become it
			certain = false
		}
		p.Certain = certain
		existing = append(existing, p)
		classes[flagAt] = classified{kind: tokFlag, present: flagIdx}
		if !certain {
			uncertain = true
		}
	}
	return existing, classes
}

// classifyFlag classifies one flag-shaped word against the documented
// facts. certain reports whether the word's own interpretation is
// settled: undocumented spellings, unknown arity, and an attached value
// that never arrived are not.
func classifyFlag(w word, facts docFacts) (Present, bool) {
	if sp, ok := facts.spelling(w.text); ok {
		if sp.Arity == domain.ArityRequired && (sp.Join == domain.JoinAttached || sp.Join == domain.JoinEquals) {
			// the attached or inline value is missing: incomplete, not
			// literal, and a later word may complete it
			return Present{Spelling: w.text, Span: w.span, Documented: true, Arity: sp.Arity, Join: sp.Join}, false
		}
		certain := sp.Arity != domain.ArityUnknown &&
			!(sp.Arity == domain.ArityOptional && sp.Join == domain.JoinSeparate) &&
			!sp.IsReadOnly()
		return Present{Spelling: w.text, Span: w.span, Documented: true, Arity: sp.Arity, Join: sp.Join}, certain
	}
	if eq := strings.IndexByte(w.raw, '='); eq > 0 {
		if sp, ok := facts.spelling(w.raw[:eq]); ok && acceptsInlineValue(sp) {
			return Present{
				Spelling:   w.raw[:eq],
				Span:       domain.Span{Start: w.span.Start, End: w.span.Start + eq},
				ValueText:  w.text[eq+1:],
				ValueSpan:  domain.Span{Start: w.span.Start + eq + 1, End: w.span.End},
				HasValue:   true,
				Documented: true,
				Arity:      sp.Arity,
				Join:       domain.JoinEquals,
			}, sp.Arity != domain.ArityUnknown && !sp.IsReadOnly()
		}
	}
	if sp, rest, ok := attachedMatch(w, facts); ok {
		return Present{
			Spelling:   sp.Text,
			Span:       domain.Span{Start: w.span.Start, End: w.span.Start + len(sp.Text)},
			ValueText:  rest,
			ValueSpan:  domain.Span{Start: w.span.Start + len(sp.Text), End: w.span.End},
			HasValue:   true,
			Documented: true,
			Arity:      sp.Arity,
			Join:       sp.Join,
		}, sp.Arity != domain.ArityUnknown && !sp.IsReadOnly()
	}
	if facts.grouping {
		if p, certain, ok := groupMatch(w, facts); ok {
			return p, certain
		}
	}
	return Present{Spelling: w.text, Span: w.span, Arity: domain.ArityUnknown}, false
}

// A long option documented as "--name VALUE" can appear as "--name=VALUE"
// in the input. Keep the documented join for composing new arguments.
func acceptsInlineValue(sp domain.Spelling) bool {
	return sp.Join == domain.JoinEquals ||
		(sp.Join == domain.JoinSeparate && sp.Arity == domain.ArityRequired && strings.HasPrefix(sp.Text, "--"))
}

// attachedMatch reports the longest documented attached-join spelling
// that prefixes the word, with the literal value that follows it.
func attachedMatch(w word, facts docFacts) (domain.Spelling, string, bool) {
	if facts.doc == nil {
		return domain.Spelling{}, "", false
	}
	var best domain.Spelling
	found := false
	for i := range facts.doc.Options {
		for _, sp := range facts.doc.Options[i].Spellings {
			if sp.Join != domain.JoinAttached || sp.Arity != domain.ArityRequired {
				continue
			}
			if len(sp.Text) > 1 && strings.HasPrefix(w.raw, sp.Text) && len(w.raw) > len(sp.Text) {
				if !found || len(sp.Text) > len(best.Text) {
					best, found = sp, true
				}
			}
		}
	}
	if !found {
		return domain.Spelling{}, "", false
	}
	return best, w.text[len(best.Text):], true
}

// groupMatch splits a grouped short-option word the way getopt reads
// it: each letter is a documented one-letter option, and the first
// member that takes a value ends the group. The rest of the word is
// that value; when nothing is left, a required value is the next word.
// A group with an undocumented or read-only member, or one whose arity
// is unknown, is not split.
func groupMatch(w word, facts docFacts) (Present, bool, bool) {
	if len(w.text) <= 2 || w.text[0] != '-' || w.text[1] == '-' {
		return Present{}, false, false
	}
	p := Present{Spelling: w.text, Span: w.span, Documented: true, Arity: domain.ArityNone}
	for i := 1; i < len(w.text); i++ {
		c := w.text[i]
		if !isASCIILetter(c) || i >= len(w.raw) || w.raw[i] != c {
			return Present{}, false, false
		}
		member := "-" + string(c)
		sp, ok := facts.spelling(member)
		if !ok || sp.IsReadOnly() || sp.Arity == domain.ArityUnknown {
			return Present{}, false, false
		}
		p.Group = append(p.Group, member)
		if sp.Arity == domain.ArityNone {
			continue
		}
		p.Arity = sp.Arity
		if i+1 < len(w.text) {
			p.Join = domain.JoinAttached
			p.HasValue = true
			p.ValueText = w.text[i+1:]
			p.ValueSpan = domain.Span{Start: w.span.Start + i + 1, End: w.span.End}
			return p, true, true
		}
		if sp.Arity == domain.ArityRequired {
			p.Join = domain.JoinSeparate
			return p, true, true
		}
		p.Join = sp.Join
		return p, sp.Join != domain.JoinSeparate, true
	}
	return p, true, true
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
