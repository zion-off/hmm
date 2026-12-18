package discovery

import (
	"regexp"
	"strings"

	"hmm/internal/domain"
)

// A bare heading alone could be a group or a builtin. Require an
// indented usage that repeats the full command path and heading.
func (p *parser) commandSection(i int, heading textLine) (domain.Subcommand, bool) {
	if !subcommandEntry.MatchString(heading.body) || len(p.commandPath()) == 0 {
		return domain.Subcommand{}, false
	}
	prefix := strings.Join(p.commandPath(), " ") + " " + heading.body
	i++
	for i < len(p.lines) && p.lines[i].blank() {
		i++
	}
	if i == len(p.lines) || p.lines[i].indent <= heading.indent {
		return domain.Subcommand{}, false
	}
	first := p.lines[i]
	span := domain.Span{Start: first.start + first.indent, End: first.end}
	depth := bracketDepth(first.body)
	i++
	for i < len(p.lines) && continuesSectionUsage(p.lines[i], first.indent, depth) {
		depth += bracketDepth(p.lines[i].body)
		span.End = p.lines[i].end
		i++
	}
	usage := collapseSpaces(p.text[span.Start:span.End])
	if usage != prefix && !strings.HasPrefix(usage, prefix+" ") {
		return domain.Subcommand{}, false
	}
	sub := domain.Subcommand{Name: heading.body, Section: span, Synopsis: usage}
	var description domain.Span
	for _, ln := range p.lines[i:] {
		if ln.blank() {
			continue
		}
		if ln.indent <= heading.indent {
			break
		}
		if !strings.HasPrefix(ln.body, "-") && (description.End == 0 || description.End+1 == ln.start) {
			if description.End == 0 {
				description.Start = ln.start
			}
			description.End = ln.end
		}
		sub.Section.End = ln.end
	}
	sub.Description = collapseSpaces(p.text[description.Start:description.End])
	if end := strings.Index(sub.Description, ". "); end >= 0 {
		sub.Description = sub.Description[:end+1]
	}
	return sub, true
}

// Some renderers wrap at the same margin, even inside a bracketed argument.
func continuesSectionUsage(line textLine, indent, depth int) bool {
	return line.continuesSynopsis(indent) || line.indent == indent && !line.blank() &&
		(strings.HasPrefix(line.body, "[") || depth > 0)
}

func bracketDepth(line string) int {
	return strings.Count(line, "[") - strings.Count(line, "]")
}

// InlineManual projects a documented command section into its own
// coordinate space, keeping only declarations belonging to that section.
func InlineManual(parent *domain.Document, name, manual string) (domain.Document, bool) {
	if parent == nil || parent.Source != domain.SourceManual {
		return domain.Document{}, false
	}
	sub, ok := parent.ListedSubcommand(name)
	span := sub.Section
	if !ok || span.End <= span.Start || span.Start < 0 || span.End > len(parent.Text) {
		return domain.Document{}, false
	}
	text := parent.Text[span.Start:span.End]
	doc := domain.Document{
		Command: manual, Source: parent.Source, Label: parent.Label, Text: text,
		Purpose: sub.Description, Synopsis: sub.Synopsis,
	}
	for _, opt := range parent.Options {
		if opt.ID.Scope != name || opt.Excerpt.Start < span.Start || opt.Excerpt.End > span.End {
			continue
		}
		opt.ID.Scope = ""
		opt.Excerpt.Start -= span.Start
		opt.Excerpt.End -= span.Start
		doc.Options = append(doc.Options, opt)
	}
	doc.Subcommands = usageCommands(doc.Synopsis, text)
	includeReferencedOptions(&doc, parent)
	doc.Arguments = documentedArguments(doc.Synopsis, splitLines(text), doc.Options)
	return doc, true
}

// A nested optional value like [url [URL]] may also be two operands.
// Require the prose to repeat the verb after its parent or quote it.
var optionalVerb = regexp.MustCompile(`^(?:` + commandWordPattern + ` )+(` + commandWordPattern + `) \[(` + commandWordPattern + `) \[[A-Z][A-Z0-9_-]*\]\]$`)

func usageCommands(usage, text string) []domain.Subcommand {
	match := optionalVerb.FindStringSubmatch(usage)
	if match == nil || commandPlaceholder[match[2]] {
		return nil
	}
	parent, verb := match[1], match[2]
	prose := " " + collapseSpaces(text) + " "
	if !strings.Contains(prose, `"`+verb+`"`) && !strings.Contains(prose, " "+parent+" "+verb+" ") {
		return nil
	}
	return []domain.Subcommand{{Name: verb, Inferred: true}}
}
