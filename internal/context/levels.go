package context

import (
	"slices"

	"hmm/internal/domain"
)

// level is one command within a segment: the segment's root command, or
// the command a wrapper rule or a documented subcommand chain leads to.
// A level owns the words from its command word up to the next level's,
// classified on its own manual.
type level struct {
	root     string   // the root command of the level's chain: "git", "find"
	chain    []string // the subcommand words from the root to this level
	command  string   // the level's own command word, as typed
	start    int      // the command word's index within the segment
	words    []word   // the words the level owns, its command word first
	doc      *domain.Document
	grammar  Grammar
	existing []Present
	classes  []classified
}

// levelsOf walks a segment's words from its root command into levels.
// The root word must be a literal, simple program name. A wrapper whose
// own words classify an inner command word descends to it, and the walk
// repeats there on the inner command's manual. A command whose manual
// lists a word as a subcommand descends to it, on the subcommand's own
// manual; past a subcommand without a manual of its own the chain still
// extends through plain words, so the probe can resolve the rest. A
// disabled wrapper is a rejection; a wrapper with no inner command on
// the line stays the target, read-only.
func levelsOf(docs DocLookup, seg segment) ([]level, Rejection) {
	var levels []level
	words := seg.words
	start := 0
	root := ""
	chain := []string{}
	fresh := true // the next level starts a new command chain
	for {
		head := words[0]
		if head.quoted || !domain.ValidCommandName(head.text) {
			if len(levels) == 0 {
				if head.quoted {
					return nil, reject(RejectNotSimple, "the command name must be an unquoted literal")
				}
				return nil, reject(RejectNotSimple, "the command name must be a simple program name, not a path or shell fragment")
			}
			// Not a command word: the level above keeps the target.
			return levels, Rejection{}
		}
		if fresh {
			root, chain = head.text, []string{}
		}
		lvl := level{
			root:    root,
			chain:   chain,
			command: head.text,
			start:   start,
			words:   words,
		}
		lvl.doc = docs(root, chain)
		lvl.grammar = grammarFor(ManualOf(root, chain))
		lvl.existing, lvl.classes = classify(lvl.words, lvl.grammar, newDocFacts(lvl.doc))
		levels = append(levels, lvl)

		if rule, wraps := wrappers[lvl.command]; wraps {
			if !rule.enabled {
				return nil, reject(RejectWrapper, "wrapped commands such as "+lvl.command+" are not supported; edit the inner command instead")
			}
			at := firstOperand(lvl.classes)
			if at < 0 {
				// Nothing wrapped on the line yet: the wrapper keeps
				// the target, and the boundary pass reports it
				// read-only.
				return levels, Rejection{}
			}
			// The words from the inner command on belong to the next
			// level; classification is left to right, so the prefix
			// stands.
			lvl.words = lvl.words[:at]
			lvl.classes = lvl.classes[:at]
			levels[len(levels)-1] = lvl
			words = words[at:]
			start += at
			fresh = true
			continue
		}
		at, word := subcommandAt(lvl)
		if at < 0 {
			return levels, Rejection{}
		}
		lvl.words = lvl.words[:at]
		lvl.classes = lvl.classes[:at]
		levels[len(levels)-1] = lvl
		words = words[at:]
		start += at
		chain = append(slices.Clone(chain), word)
		fresh = false
	}
}

// subcommandAt returns where this level's own documentation says the
// next subcommand word sits: the word's index within the level's words
// and the word itself, or -1 when the level ends the chain. A level
// with a manual descends only at a word the manual lists as a
// subcommand; its other words are operands. A subcommand without a
// manual of its own cannot be verified, so the chain extends through
// the leading plain words and the probe resolves the rest; the root
// never extends blindly.
func subcommandAt(lvl level) (int, string) {
	if lvl.doc != nil {
		for i, c := range lvl.classes {
			if i > 0 && c.kind == tokOperand {
				if listsSubcommand(lvl.doc, lvl.words[i].text) {
					return i, lvl.words[i].text
				}
				return -1, ""
			}
		}
		return -1, ""
	}
	if len(lvl.chain) == 0 || len(lvl.words) < 2 {
		return -1, ""
	}
	w := lvl.words[1]
	if w.quoted || !domain.ValidCommandName(w.text) || isFlagShaped(w.text) {
		return -1, ""
	}
	return 1, w.text
}

// listsSubcommand reports whether doc lists name as a subcommand.
func listsSubcommand(doc *domain.Document, name string) bool {
	for _, s := range doc.Subcommands {
		if s.Name == name {
			return true
		}
	}
	return false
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
