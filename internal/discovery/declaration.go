package discovery

import (
	"strings"

	"hmm/internal/domain"
)

// argForm is how one declared spelling shows its argument.
type argForm uint8

const (
	argNone             argForm = iota // --compact
	argSeparate                        // -e PATTERN
	argSeparateOptional                // -x [ARG]
	argAttached                        // -I<DIR>
	argAttachedOptional                // -C[NUM]
	argEquals                          // --output=FILE
	argEqualsOptional                  // --color[=WHEN], --colour=[when]
	argMulti                           // -exec command ;
)

// declItem is one spelling in a declaration with its argument form.
type declItem struct {
	text    string
	arg     argForm
	choices []string
}

// declLine is one parsed declaration line: its spellings in order and an
// optional same-line description starting descCol bytes into the body.
type declLine struct {
	items   []declItem
	desc    string
	descCol int
	// needsBody marks several plain lowercase argument words, which read
	// as a declaration only when an indented description follows.
	needsBody bool
}

// parseDeclLine recognizes an option declaration at the start of a
// logical line. body has no leading indentation. It accepts one or more
// spellings separated by commas or "|", each optionally followed by an
// argument, then either the end of the line or two or more spaces and a
// description. Lines that continue as prose are rejected, so flags
// mentioned in running text are never declarations.
func parseDeclLine(body string) (declLine, bool) {
	if len(body) < 2 || body[0] != '-' {
		return declLine{}, false
	}
	declPart, desc, descCol := body, "", 0
	if k := strings.Index(body, "  "); k >= 0 {
		declPart = body[:k]
		rest := strings.TrimLeft(body[k:], " ")
		desc = rest
		descCol = len(body) - len(rest)
	}

	var d declLine
	var extra []string // argument words after the first, for argMulti
	expectSpelling := true
	for _, tok := range strings.Split(declPart, " ") {
		comma := false
		if strings.HasSuffix(tok, ",") {
			comma = true
			tok = strings.TrimSuffix(tok, ",")
		}
		switch {
		case tok == "|":
			if expectSpelling || comma {
				return declLine{}, false
			}
			expectSpelling = true
			continue
		case expectSpelling:
			item, ok := parseSpellingToken(tok)
			if !ok {
				return declLine{}, false
			}
			d.items = append(d.items, item)
		default:
			if !isArgToken(tok) {
				return declLine{}, false
			}
			last := &d.items[len(d.items)-1]
			switch last.arg {
			case argNone:
				last.arg = argSeparate
				if isOptionalArg(tok) {
					last.arg = argSeparateOptional
				}
				last.choices = parseChoices(tok)
			case argSeparate, argSeparateOptional, argMulti:
				last.arg = argMulti
				extra = append(extra, tok)
			default:
				// An attached or equals argument followed by another
				// word is prose, not a declaration.
				return declLine{}, false
			}
		}
		expectSpelling = comma
	}
	if len(d.items) == 0 {
		return declLine{}, false
	}
	for _, it := range d.items {
		// Several argument words are only a declaration when nothing
		// else shares the line. Placeholders such as "-exec command ;"
		// are clear; plain words need an indented description below.
		if it.arg == argMulti {
			if desc != "" {
				return declLine{}, false
			}
			d.needsBody = !placeholderRun(extra)
		}
	}
	if desc == "" && strings.HasSuffix(declPart, ".") && !strings.HasSuffix(declPart, "...") {
		return declLine{}, false
	}
	d.desc, d.descCol = desc, descCol
	return d, true
}

// parseSpellingToken parses one spelling with any attached or equals
// argument: --name, -n, -name, --name=ARG, --name[=ARG], --name=[ARG],
// -n<ARG> and -n[ARG].
func parseSpellingToken(tok string) (declItem, bool) {
	if len(tok) < 2 || tok[0] != '-' {
		return declItem{}, false
	}
	dashes := 1
	if strings.HasPrefix(tok, "--") {
		dashes = 2
	}
	rest := tok[dashes:]
	n := 0
	for n < len(rest) && isNameByte(rest[n], n == 0) {
		n++
	}
	if n == 0 {
		// Single punctuation short options such as -? and -@.
		if dashes == 1 && len(rest) >= 1 && strings.IndexByte("?@#%", rest[0]) >= 0 {
			n = 1
		} else {
			return declItem{}, false
		}
	}
	if rest[n-1] == '-' {
		return declItem{}, false
	}
	item := declItem{text: tok[:dashes+n]}
	suffix := rest[n:]
	switch {
	case suffix == "":
		item.arg = argNone
	case strings.HasPrefix(suffix, "[=") && strings.HasSuffix(suffix, "]"):
		if !isArgBody(suffix[2 : len(suffix)-1]) {
			return declItem{}, false
		}
		item.arg = argEqualsOptional
	case strings.HasPrefix(suffix, "=[") && strings.HasSuffix(suffix, "]"):
		if !isArgBody(suffix[2 : len(suffix)-1]) {
			return declItem{}, false
		}
		item.arg = argEqualsOptional
	case strings.HasPrefix(suffix, "="):
		// GNU writes --lines=[-]NUM and --bytes=[+]NUM: the bracketed
		// sign is part of the value's syntax, not the argument's shape
		arg := strings.Trim(suffix[1:], "<>")
		arg = strings.TrimPrefix(arg, "[-]")
		arg = strings.TrimPrefix(arg, "[+]")
		if !isArgBody(arg) {
			return declItem{}, false
		}
		item.arg = argEquals
		item.choices = parseChoices(arg)
	case strings.HasPrefix(suffix, "[") && strings.HasSuffix(suffix, "]"):
		if !isArgBody(suffix[1 : len(suffix)-1]) {
			return declItem{}, false
		}
		item.arg = argAttachedOptional
	case strings.HasPrefix(suffix, "<") && strings.HasSuffix(suffix, ">"):
		if !isArgBody(suffix[1 : len(suffix)-1]) {
			return declItem{}, false
		}
		item.arg = argAttached
	default:
		return declItem{}, false
	}
	return item, true
}

// parseChoices reads a documented value list such as {drop,keep,ask}.
// Anything else, including a single word in braces, names no choices.
func parseChoices(arg string) []string {
	if len(arg) < 5 || arg[0] != '{' || arg[len(arg)-1] != '}' {
		return nil
	}
	words := strings.Split(arg[1:len(arg)-1], ",")
	if len(words) < 2 {
		return nil
	}
	for _, w := range words {
		if !isChoiceWord(w) {
			return nil
		}
	}
	return words
}

func isChoiceWord(w string) bool {
	if w == "" || !isNameByte(w[0], true) {
		return false
	}
	for i := 1; i < len(w); i++ {
		if !isNameByte(w[i], false) && w[i] != '.' {
			return false
		}
	}
	return true
}

func isNameByte(c byte, first bool) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case first:
		return false
	}
	return c == '-' || c == '_'
}

// isArgBody accepts a placeholder inside brackets or after "=".
func isArgBody(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '[', ']', '<', '>':
			return false
		}
	}
	return true
}

// isArgToken accepts a separate argument placeholder such as PATTERN,
// <file>, [ARG], {a,b}, n, n[smhdw] or file... and rejects other words
// that would make the line read as prose.
func isArgToken(tok string) bool {
	if tok == "" {
		return false
	}
	switch tok[0] {
	case '<':
		return strings.HasSuffix(strings.TrimSuffix(tok, "..."), ">") && isArgBody(strings.Trim(strings.TrimSuffix(tok, "..."), "<>"))
	case '[':
		return strings.HasSuffix(tok, "]") && len(tok) > 2
	case '{':
		return strings.HasSuffix(strings.TrimSuffix(tok, "..."), "}")
	case ';', '+':
		return len(tok) == 1
	}
	c := tok[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	word := strings.TrimSuffix(tok, "...")
	if k := strings.IndexByte(word, '['); k > 0 {
		if !strings.HasSuffix(word, "]") {
			return false
		}
		word = word[:k]
	}
	for i := 0; i < len(word); i++ {
		c := word[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_-:=|,./", c) >= 0) {
			return false
		}
	}
	last := word[len(word)-1]
	return last != '.' && last != ',' && last != ':'
}

// placeholderRun reports whether extra argument words look like a
// placeholder sequence: terminated by ";" or "+", or made only of
// uppercase or bracketed placeholders. Plain lowercase words read as prose.
func placeholderRun(words []string) bool {
	if len(words) == 0 {
		return false
	}
	if last := words[len(words)-1]; last == ";" || last == "+" {
		return true
	}
	for _, w := range words {
		switch {
		case w[0] == '<', w[0] == '[', w[0] == '{':
		case strings.ToUpper(w) == w:
		default:
			return false
		}
	}
	return true
}

func isOptionalArg(tok string) bool {
	return strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]")
}

// spellingFor turns a declared argument form into the domain spelling.
// A bare spelling becomes ArityNone here; the caller revisits it using
// the whole declaration group, because an alias may show the argument.
func spellingFor(it declItem) domain.Spelling {
	s := domain.Spelling{Text: it.text}
	switch it.arg {
	case argNone:
		s.Arity = domain.ArityNone
	case argSeparate:
		s.Arity, s.Join, s.Choices = domain.ArityRequired, domain.JoinSeparate, it.choices
	case argSeparateOptional:
		s.Arity, s.Join = domain.ArityOptional, domain.JoinSeparate
	case argAttached:
		s.Arity, s.Join = domain.ArityRequired, domain.JoinAttached
	case argAttachedOptional:
		s.Arity, s.Join = domain.ArityOptional, domain.JoinAttached
	case argEquals:
		s.Arity, s.Join, s.Choices = domain.ArityRequired, domain.JoinEquals, it.choices
	case argEqualsOptional:
		s.Arity, s.Join = domain.ArityOptional, domain.JoinEquals
	case argMulti:
		// Several argument words: the value shape is not a single token.
		s.Arity, s.ReadOnly = domain.ArityUnknown, domain.ReadOnlyMultiWord
	}
	return s
}
