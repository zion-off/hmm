package discovery

import (
	"strings"

	"hmm/internal/domain"
)

// Only list placeholders with both a positional usage and a definition.
// Keep synopsis order even when the reference lists them differently.
func documentedArguments(synopsis string, lines []textLine, options []domain.Option) []domain.Argument {
	var order []string
	slots := make(map[string]domain.Argument)
	for form := range strings.SplitSeq(synopsis, "\n") {
		words := strings.Fields(form)
		for i := 1; i < len(words); i++ {
			name := domain.ArgumentName(words[i])
			if _, seen := slots[name]; name != "" && !seen && !takesUsageValue(words[i-1], options) {
				order = append(order, name)
				slots[name] = domain.Argument{}
			}
		}
	}
	if len(order) == 0 {
		return nil
	}
	var scope parser
	for i, line := range lines {
		if line.blank() {
			continue
		}
		// Projected command sections retain the manual's indentation.
		if line.indent == 0 || scope.section != sectionCommands && isArgumentSectionHeading(line.body) {
			line.indent = 0
			scope.context(i, line)
			continue
		}
		if scope.headingScope != "" || scope.section != sectionArguments && scope.section != sectionOther {
			continue
		}
		name, inline, _, _ := cutWideGap(line.body)
		if scope.section != sectionArguments && !strings.HasPrefix(name, "<") {
			continue
		}

		if arg, ok := slots[name]; !ok || arg.Name != "" {
			continue
		}
		var desc description
		if inline != "" {
			desc.add(inline, false)
		}
		end := line.end
		for _, next := range lines[i+1:] {
			if next.indent <= line.indent || isPageFurniture(next) {
				break
			}
			if _, declaration := parseDeclLine(next.body); declaration {
				break
			}
			desc.add(next.body, false)
			end = next.end
		}
		if text := desc.String(); text != "" {
			slots[name] = domain.Argument{Name: name, Description: text, Excerpt: domain.Span{Start: line.start + line.indent, End: end}}
		}
	}
	var args []domain.Argument
	for _, name := range order {
		if arg := slots[name]; arg.Name != "" {
			args = append(args, arg)
		}
	}
	return args
}

func isArgumentSectionHeading(body string) bool {
	if optionsForHeading.MatchString(body) {
		return true
	}
	if !strings.HasSuffix(body, ":") && body != strings.ToUpper(body) {
		return false
	}
	title := strings.ToLower(strings.TrimSuffix(body, ":"))
	return argumentHeading(title) || isReferenceSection(title) || title == "examples" || title == "example" || title == "options"
}

func argumentHeading(title string) bool {
	return title == "arguments" || title == "positional arguments" || title == "operands" || title == "parameters"
}

func takesUsageValue(previous string, options []domain.Option) bool {
	flag := strings.TrimLeft(previous, "[")
	if !strings.HasPrefix(flag, "-") || flag == "--" || strings.HasSuffix(flag, "]") || strings.Contains(flag, "=") {
		return false
	}
	for _, opt := range options {
		if opt.ID.Scope != "" {
			continue
		}
		if spelling, ok := opt.FindSpelling(flag); ok {
			return spelling.Arity == domain.ArityUnknown || spelling.Join == domain.JoinSeparate
		}
	}
	return true
}
