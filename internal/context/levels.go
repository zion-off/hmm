package context

import "hmm/internal/domain"

// level is one command within a segment: the segment's root command, or
// the command a wrapper rule leads to. A level owns the words from its
// command word up to the next level's, classified on its own manual.
type level struct {
	manual   string // the manual that documents the level: "sudo", "find"
	command  string // the level's command word, as typed
	start    int    // the command word's index within the segment
	words    []word // the words the level owns, its command word first
	doc      *domain.Document
	grammar  Grammar
	existing []Present
	classes  []classified
}

// levelsOf walks a segment's words from its root command into levels.
// The root word must be a literal, simple program name. A wrapper whose
// own words classify an inner command word descends to it, and the walk
// repeats on the inner command's manual; a wrapper with no inner
// command on the line stays the target, read-only. A disabled wrapper
// is a rejection.
func levelsOf(docs DocLookup, seg segment) ([]level, Rejection) {
	var levels []level
	words := seg.words
	start := 0
	root := true
	for {
		first := words[0]
		if first.quoted || !domain.ValidCommandName(first.text) {
			if root {
				if first.quoted {
					return nil, reject(RejectNotSimple, "the command name must be an unquoted literal")
				}
				return nil, reject(RejectNotSimple, "the command name must be a simple program name, not a path or shell fragment")
			}
			// Not a command word: the wrapper above keeps the target.
			return levels, Rejection{}
		}
		lvl := level{
			manual:  first.text,
			command: first.text,
			start:   start,
			words:   words,
			doc:     docs(first.text),
		}
		lvl.grammar = grammarFor(lvl.manual)
		lvl.existing, lvl.classes = classify(lvl.words, lvl.grammar, newDocFacts(lvl.doc))
		rule, wraps := wrappers[lvl.command]
		if !wraps {
			levels = append(levels, lvl)
			return levels, Rejection{}
		}
		if !rule.enabled {
			return nil, reject(RejectWrapper, "wrapped commands such as "+lvl.command+" are not supported; edit the inner command instead")
		}
		at := firstOperand(lvl.classes)
		if at < 0 {
			// Nothing wrapped on the line yet: the wrapper keeps the
			// target, and the boundary pass reports it read-only.
			levels = append(levels, lvl)
			return levels, Rejection{}
		}
		// The words from the inner command on belong to the next level;
		// classification is left to right, so the prefix stands.
		lvl.words = lvl.words[:at]
		lvl.classes = lvl.classes[:at]
		levels = append(levels, lvl)
		words = words[at:]
		start += at
		root = false
	}
}

// firstOperand returns the index of the first word classified as an
// operand, or -1 when there is none.
func firstOperand(classes []classified) int {
	for i, c := range classes {
		if i > 0 && c.kind == tokOperand {
			return i
		}
	}
	return -1
}
