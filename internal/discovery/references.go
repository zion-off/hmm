package discovery

import (
	"regexp"
	"slices"
	"strings"

	"hmm/internal/domain"
)

const flagName = `--?[a-zA-Z0-9][a-zA-Z0-9_-]*`

var sharedFlags = regexp.MustCompile(`^(` + flagName + `(?:(?:, |,? and )` + flagName + `)*) works? as for (` + commandWordPattern + `)(?:,|$)`)
var referencedFlag = regexp.MustCompile(flagName)
var usageFlag = regexp.MustCompile(`\[(` + flagName + `(?:[ =][A-Z][A-Z0-9_-]*)?)\]`)

func usageSpellings(synopsis string) map[string]domain.Spelling {
	usage := make(map[string]domain.Spelling)
	for _, match := range usageFlag.FindAllStringSubmatch(synopsis, -1) {
		if decl, ok := parseDeclLine(match[1]); ok {
			sp := spellingFor(decl.items[0])
			usage[sp.Text] = sp
		}
	}
	return usage
}

// A matching spelling alone is not evidence that siblings share an option.
// Require both a named cross-reference and a compatible usage in this section.
func includeReferencedOptions(doc, parent *domain.Document) {
	intro := collapseSpaces(doc.Text)
	intro = strings.TrimSpace(strings.TrimPrefix(intro, doc.Synopsis))
	if !strings.Contains(intro, " as for ") {
		return
	}
	usage := usageSpellings(doc.Synopsis)
	var shared []domain.Option
	var text strings.Builder
	text.WriteString(doc.Text)
	for sentence := range strings.SplitSeq(strings.TrimSuffix(intro, "."), ". ") {
		ref := sharedFlags.FindStringSubmatch(sentence)
		if ref == nil {
			continue
		}
		for _, name := range referencedFlag.FindAllString(ref[1], -1) {
			opt, ok := referencedOption(parent, ref[2], usage[name])
			if !ok || overlaps(opt, doc.Options) || overlaps(opt, shared) {
				continue
			}
			text.WriteString("\n\n")
			start := text.Len()
			text.WriteString(parent.Text[opt.Excerpt.Start:opt.Excerpt.End])
			opt.Excerpt = domain.Span{Start: start, End: text.Len()}
			opt.ID.Scope = ""
			shared = append(shared, opt)
		}
	}
	doc.Text = text.String()
	doc.Options = append(shared, doc.Options...)
}

func referencedOption(parent *domain.Document, scope string, usage domain.Spelling) (domain.Option, bool) {
	if usage.Arity == domain.ArityUnknown {
		return domain.Option{}, false
	}
	for _, opt := range parent.Options {
		if opt.ID.Scope != scope {
			continue
		}
		if sp, ok := opt.FindSpelling(usage.Text); ok && sp.SameForm(usage) {
			return opt, true
		}
	}
	return domain.Option{}, false
}

func overlaps(opt domain.Option, options []domain.Option) bool {
	return slices.ContainsFunc(options, func(other domain.Option) bool {
		for _, sp := range opt.Spellings {
			if _, ok := other.FindSpelling(sp.Text); ok {
				return true
			}
		}
		return false
	})
}
