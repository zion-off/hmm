package context

import (
	"hmm/internal/domain"
)

// level is one command within a segment: the segment's root command, or
// the command a wrapper rule or a confirmed subcommand chain leads to.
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

// levelsOf walks a segment's words from its root command into levels and
// returns the pending words that could extend the deepest chain. The
// root word must be a literal, simple program name. A wrapper whose own
// words classify an inner command word descends to it. A subcommand
// chain descends one word at a time, and a word is a subcommand only
// when its own documentation confirms it: its manual exists, or its
// help names the full command. Unconfirmed words stay operands of the
// deepest confirmed level, and they are returned as the pending chain a
// probe may resolve.
func levelsOf(docs DocLookup, seg segment) ([]level, []string, Rejection) {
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
					return nil, nil, reject(RejectNotSimple, "the command name must be an unquoted literal")
				}
				return nil, nil, reject(RejectNotSimple, "the command name must be a simple program name, not a path or shell fragment")
			}
			// Not a command word: the level above keeps the target.
			return levels, nil, Rejection{}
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
				return nil, nil, reject(RejectWrapper, "wrapped commands such as "+lvl.command+" are not supported; edit the inner command instead")
			}
			at := firstOperand(lvl.classes)
			if at < 0 {
				// Nothing wrapped on the line yet: the wrapper keeps
				// the target, and the boundary pass reports it
				// read-only.
				return levels, nil, Rejection{}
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

		candidates := candidateWords(lvl)
		if len(candidates) == 0 {
			return levels, nil, Rejection{}
		}
		at, _ := confirmingDoc(docs, lvl.root, lvl.chain, candidates)
		if at < 0 {
			// A document exists for the candidate chain but names
			// none of it: the first candidate is settled as an
			// operand, and nothing probes.
			return levels, nil, Rejection{}
		}
		if at == 0 {
			if lvl.doc != nil && !lvl.doc.MayTakeSubcommand() {
				// The level's own document shows operands and no
				// place for a subcommand: the candidates are its
				// operands, and nothing probes.
				return levels, nil, Rejection{}
			}
			// No level of the chain is documented: the candidates
			// stay operands, and the deepest chain plus them is the
			// probe's target.
			return levels, candidateTexts(candidates), Rejection{}
		}
		// The document confirms the first at candidates: descend.
		lvl.words = lvl.words[:candidates[0].at]
		lvl.classes = lvl.classes[:candidates[0].at]
		levels[len(levels)-1] = lvl
		for k := 1; k < at; k++ {
			levels = append(levels, level{
				root:    root,
				chain:   append(append([]string{}, chain...), candidateTexts(candidates[:k])...),
				command: candidates[k-1].text,
				start:   start + candidates[k-1].at,
				words:   []word{candidates[k-1].word},
				classes: []classified{{kind: tokCommand, present: -1}},
			})
		}
		chain = append(append([]string{}, chain...), candidateTexts(candidates[:at])...)
		words = words[candidates[at-1].at:]
		start += candidates[at-1].at
		fresh = false
	}
}

// candidateWord is one plain word that could extend the chain, with its
// index in the level's words.
type candidateWord struct {
	text string
	word word
	at   int
}

// candidateWords collects the plain words that could extend the chain:
// from the level's first operand, after its own options, consecutive
// unquoted simple names, stopping at the first word that is not one.
// The grep and find grammars know what their first operand is, so their
// words are never candidates.
func candidateWords(lvl level) []candidateWord {
	if lvl.grammar != GrammarGeneric || len(lvl.words) < 2 {
		return nil
	}
	var out []candidateWord
	for i := 1; i < len(lvl.words); i++ {
		switch lvl.classes[i].kind {
		case tokOperand:
			w := lvl.words[i]
			if w.quoted || !domain.ValidCommandName(w.text) {
				return out
			}
			out = append(out, candidateWord{text: w.text, word: w, at: i})
		case tokFlag, tokValue:
			// The level's own options, before any operand.
		default:
			return out
		}
	}
	return out
}

// confirmingDoc asks the documentation for each prefix of the
// candidate words and returns where the chain is confirmed, with the
// document that confirms it. A manual confirms its own chain. Probed
// help confirms the longest prefix of candidates it names. A document
// that confirms nothing settles the first candidate as an operand:
// at is -1. No document at all leaves the chain pending: at is 0.
func confirmingDoc(docs DocLookup, root string, chain []string, candidates []candidateWord) (int, *domain.Document) {
	for k := range candidates {
		words := make([]string, 0, k+1)
		words = append(words, chain...)
		for _, c := range candidates[:k+1] {
			words = append(words, c.text)
		}
		doc := docs(root, words)
		if doc == nil {
			continue
		}
		if doc.Source == domain.SourceManual {
			return k + 1, doc
		}
		if extra := namedExtra(doc, root, chain, candidates); extra >= 1 {
			return extra, doc
		}
		return -1, nil
	}
	return 0, nil
}

// namedExtra returns how many of the candidate words the document names
// as subcommands: the largest count where the document names the root,
// the confirmed chain and that many candidates.
func namedExtra(doc *domain.Document, root string, chain []string, candidates []candidateWord) int {
	named := 0
	full := make([]string, 0, len(chain)+len(candidates))
	full = append(full, chain...)
	for _, c := range candidates {
		full = append(full, c.text)
		if doc.NamesCommand(root, full) {
			named = len(full)
		}
	}
	return named - len(chain)
}

func candidateTexts(candidates []candidateWord) []string {
	out := make([]string, len(candidates))
	for i, c := range candidates {
		out[i] = c.text
	}
	return out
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
