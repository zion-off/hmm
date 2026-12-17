package search

import (
	"cmp"
	"slices"

	"hmm/internal/domain"
)

// SubcommandResult is one ranked subcommand of a command's list of
// commands.
type SubcommandResult struct {
	// Subcommand indexes Document.Subcommands.
	Subcommand int
	Tier       Tier
	// Backed reports that the match rests on the subcommand's name
	// rather than only on its description.
	Backed bool
	// Phrase reports that a multiword query matched the name and
	// description as a whole phrase.
	Phrase bool
	// Highlights are the places in the description where a query word
	// or the whole phrase appears.
	Highlights []Span
}

// RankSubcommands orders doc's listed subcommands for query, the same
// way Rank orders options: a subcommand's name plays the role of its
// spelling and its description the role of the description. A blank
// query lists them in the order the documentation lists them.
func RankSubcommands(query string, doc domain.Document, settings Settings) []SubcommandResult {
	q := parseQuery(query)
	var out []SubcommandResult
	for i, sub := range doc.Subcommands {
		if len(q.terms) == 0 {
			out = append(out, SubcommandResult{Subcommand: i, Tier: TierListed})
			continue
		}
		pseudo := &domain.Option{
			Spellings:   []domain.Spelling{{Text: sub.Name}},
			Description: sub.Description,
		}
		m, ok := q.match(pseudo, settings)
		if !ok {
			continue
		}
		out = append(out, SubcommandResult{
			Subcommand: i,
			Tier:       m.strength.tier,
			Backed:     m.strength.backed,
			Phrase:     m.phrase,
			Highlights: q.highlights(sub.Description),
		})
	}
	slices.SortFunc(out, compareSubcommandResults)
	return out
}

// compareSubcommandResults orders by strength (tier, then backed
// matches first), then phrase matches first, then source order.
func compareSubcommandResults(a, b SubcommandResult) int {
	if c := (strength{tier: a.Tier, backed: a.Backed}).compare(strength{tier: b.Tier, backed: b.Backed}); c != 0 {
		return c
	}
	if c := trueFirst(a.Phrase, b.Phrase); c != 0 {
		return c
	}
	return cmp.Compare(a.Subcommand, b.Subcommand)
}
