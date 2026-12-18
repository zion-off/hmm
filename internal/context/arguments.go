package context

import (
	"strings"

	"hmm/internal/domain"
)

// Use only slots shared by every compatible usage. Keep the grammar's
// own labels for specialized commands and never count flag values.
func matchArguments(lvl level, roles []Role) {
	if lvl.grammar != GrammarGeneric || lvl.doc == nil || len(lvl.doc.Arguments) == 0 {
		return
	}
	var operands []int
	for i, role := range roles {
		switch role.Kind {
		case RoleOperand:
			operands = append(operands, i)
		case RoleUnclassified:
			return
		}
	}
	if len(operands) == 0 {
		return
	}
	var agreed []string
	present := PresentOptionIDs(*lvl.doc, lvl.existing)
	prefix := DisplayOf(lvl.root, lvl.chain) + " "
	for form := range strings.SplitSeq(lvl.doc.Synopsis, "\n") {
		usage, ok := strings.CutPrefix(form, prefix)
		if !ok {
			return
		}
		names, understood := argumentSlots(usage, len(operands), lvl.doc, present)
		if !understood {
			return
		}
		if names == nil {
			continue
		}
		if agreed == nil {
			agreed = names
			continue
		}
		for i, name := range names {
			if agreed[i] != name {
				agreed[i] = ""
			}
		}
	}
	for i, name := range agreed {
		for j := range lvl.doc.Arguments {
			arg := &lvl.doc.Arguments[j]
			if arg.Name == name {
				roles[operands[i]].Argument = arg
				break
			}
		}
	}
}

// argumentSlots understands fixed sequences with trailing optional or
// repeated operands. nil, true rules out a form; false means don't guess.
func argumentSlots(usage string, count int, doc *domain.Document, present map[domain.OptionID]bool) ([]string, bool) {
	var names []string
	required, depth := 0, 0
	repeated := false
	inOption := false
	for word := range strings.FieldsSeq(usage) {
		if inOption || strings.HasPrefix(word, "[-") {
			inOption = !strings.HasSuffix(word, "]")
			continue
		}
		switch strings.ToLower(word) {
		case "[options]", "[<options>]", "[option]...", "[flags]", "--":
			continue
		}
		if strings.HasPrefix(word, "-") {
			if strings.ContainsAny(word, "=|[]") {
				return nil, false
			}
			for _, opt := range doc.Options {
				if _, ok := opt.FindSpelling(word); ok && present[opt.ID] {
					return nil, false
				}
			}
			return nil, true
		}
		name := domain.ArgumentName(word)
		if name == "" || repeated {
			return nil, false
		}
		depth += strings.Count(word, "[")
		if depth == 0 {
			if required != len(names) {
				return nil, false
			}
			required++
		} else if len(names) > required && (depth == 1 || !strings.HasPrefix(word, "[")) {
			return nil, false
		}
		names = append(names, name)
		repeated = strings.HasSuffix(strings.TrimRight(word, "]"), "...")
		depth -= strings.Count(word, "]")
	}
	if depth != 0 || inOption {
		return nil, false
	}
	if count < required || count > len(names) && !repeated {
		return nil, true
	}
	for len(names) < count {
		names = append(names, names[len(names)-1])
	}
	return names[:count], true
}
