package search

import (
	"cmp"
	"slices"
	"strings"

	"hmm/internal/domain"
)

// NamedResult indexes the subcommands or arguments being ranked.
type NamedResult struct {
	Index int
	Tier  Tier
	// Backed reports that the match rests on the name
	// rather than only on its description.
	Backed bool
	// Phrase reports that a multiword query matched the name and
	// description as a whole phrase.
	Phrase bool
	// Highlights are the places in the description where a query word
	// or the whole phrase appears.
	Highlights []Span
}

// BeforeOption places argument help above the unfiltered options, but
// keeps spelling and keyword hits ahead of description-only matches.
func (r NamedResult) BeforeOption(opt Result) bool {
	if r.Tier == TierListed {
		return true
	}
	if c := (strength{tier: r.Tier, backed: r.Backed}).compare(strength{tier: opt.Tier, backed: opt.Backed}); c != 0 {
		return c < 0
	}
	if r.Phrase != opt.Phrase {
		return r.Phrase
	}
	return !r.Backed
}

// RankSubcommands orders doc's listed subcommands for query, the same
// way Rank orders options: a subcommand's name plays the role of its
// spelling and its description the role of the description. A blank
// query lists them in the order the documentation lists them.
func RankSubcommands(query string, doc domain.Document, settings Settings) []NamedResult {
	return rankNames(query, settings, len(doc.Subcommands), func(i int) (string, string) {
		sub := doc.Subcommands[i]
		return sub.Name, sub.Description
	})
}

func RankArguments(query string, doc domain.Document, settings Settings) []NamedResult {
	return rankNames(query, settings, len(doc.Arguments), func(i int) (string, string) {
		arg := doc.Arguments[i]
		return arg.Name, arg.Description
	})
}

func rankNames(query string, settings Settings, count int, entry func(int) (string, string)) []NamedResult {
	q := parseQuery(query)
	var out []NamedResult
	for i := range count {
		if len(q.terms) == 0 {
			out = append(out, NamedResult{Index: i, Tier: TierListed})
			continue
		}
		name, desc := entry(i)
		spellings := []domain.Spelling{{Text: name}}
		if bare := strings.Trim(name, "<>"); bare != name {
			spellings = append(spellings, domain.Spelling{Text: bare})
		}
		m, ok := q.match(spellings, &intent{description: normalize(desc)}, settings)
		if !ok {
			continue
		}
		out = append(out, NamedResult{
			Index:      i,
			Tier:       m.strength.tier,
			Backed:     m.strength.backed,
			Phrase:     m.phrase,
			Highlights: q.highlights(desc),
		})
	}
	slices.SortFunc(out, compareNamedResults)
	return out
}

// compareNamedResults orders by strength (tier, then backed
// matches first), then phrase matches first, then source order.
func compareNamedResults(a, b NamedResult) int {
	if c := (strength{tier: a.Tier, backed: a.Backed}).compare(strength{tier: b.Tier, backed: b.Backed}); c != 0 {
		return c
	}
	if c := trueFirst(a.Phrase, b.Phrase); c != 0 {
		return c
	}
	return cmp.Compare(a.Index, b.Index)
}
