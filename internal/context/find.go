package context

import "hmm/internal/domain"

// find grammar facts: the starting path, the predicates composition can
// insert, and the tokens that make an edit read-only.

const findPathLabel = "Starting path"

// isFindSupported reports whether a predicate is one whose argument the
// grammar itself knows about and may insert.
func isFindSupported(spelling string) bool {
	switch spelling {
	case "-name", "-type", "-size", "-mtime":
		return true
	}
	return false
}

// isFindOperator reports whether a token is a grouping or boolean
// operator.
func isFindOperator(text string) bool {
	switch text {
	case "(", ")", "!", "-a", "-o", "-and", "-or", "-not":
		return true
	}
	return false
}

// isFindAction reports whether a spelling is an action predicate: any of
// them makes the line read-only.
func isFindAction(spelling string) bool {
	switch spelling {
	case "-delete", "-exec", "-execdir", "-ok", "-okdir",
		"-print", "-print0", "-printf", "-ls", "-fls",
		"-fprint", "-fprintf", "-fprint0", "-quit", "-prune":
		return true
	}
	return false
}

// classifyFind reads a find line: a starting path, then predicates whose
// documented separate value, when required, is the next word. Grouping, boolean operators and
// actions are classified for display but make the line read-only, which
// the boundary pass enforces.
func classifyFind(words []word, facts docFacts) ([]Present, []classified) {
	classes := make([]classified, len(words))
	for i := range classes {
		classes[i] = classified{present: -1}
	}
	classes[0] = classified{kind: tokCommand}
	existing := []Present{}
	uncertain := false
	for i := 1; i < len(words); i++ {
		if uncertain {
			// nothing after an uncertain flag can be labelled with
			// confidence: a later word may still be its value
			classes[i] = classified{kind: tokUnclassified, present: -1}
			continue
		}
		flagAt := i
		w := words[i]
		if !isFlagShaped(w.text) {
			if isFindOperator(w.text) {
				classes[i] = classified{kind: tokUnclassified, present: -1}
				continue
			}
			classes[i] = classified{kind: tokOperand, present: -1}
			continue
		}
		p, certain := classifyFlag(w, GrammarFind, facts)
		flagIdx := len(existing)
		// Only a documented required separate value consumes the next
		// word; an undocumented predicate's arity stays unknown.
		needsValue := p.Documented && p.Arity == domain.ArityRequired && p.Join == domain.JoinSeparate
		if needsValue && !p.HasValue && i+1 < len(words) {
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
