// Package search ranks one document's options against a typed query.
//
// Ranking is pure: it reads a domain.Document snapshot, performs no I/O,
// keeps no state between calls and never tracks popularity, so the same
// query over the same document always yields the same order. Results
// refer to options by index into Document.Options; they never copy or
// modify an option.
package search

import (
	"cmp"
	"slices"

	"hmm/internal/domain"
)

// Settings holds the search settings resolved by the entry point. Pass
// the resolved value explicitly; the zero value disables fuzzy matching.
type Settings struct {
	// Fuzzy enables the last ranking tier, which tolerates one edit in
	// query words of four or more characters.
	Fuzzy bool
}

// Tier is how strongly an option matched a query. Lower tiers rank first.
// The numbering follows the search specification.
type Tier uint8

const (
	// TierListed marks an option listed for a blank query; nothing
	// was matched.
	TierListed Tier = iota
	// TierExact is an exact flag spelling, including dashes and case.
	TierExact
	// TierDirect is a flag spelling prefix or case variant, or a curated
	// keyword or documented description containing the query text.
	TierDirect
	// TierSynonym is a match through a shared intent synonym.
	TierSynonym
	// TierFuzzy is a description or keyword word within one edit.
	TierFuzzy
)

// Result is one ranked option.
type Result struct {
	// Option indexes Document.Options.
	Option int
	// Spelling indexes the option's Spellings: the spelling that matched
	// the query, or the first declared spelling when the match came from
	// intent text. It is the spelling to keep visible.
	Spelling int
	Tier     Tier
	// Backed reports that the match rests on a flag spelling or a curated
	// keyword rather than only on documented description text. Within a
	// tier, backed matches rank first.
	Backed bool
	// Phrase reports that a multiword query matched as a whole phrase.
	// Within a tier and backing, phrase matches rank first.
	Phrase bool
	// Highlights are the places in the option's description where a
	// query word or the whole phrase appears, ignoring case.
	Highlights []Span
}

// Span is a half-open range of rune offsets into a description. Rune
// offsets survive display sanitizing, which maps each rune to one rune.
type Span struct {
	Start, End int
}

// Rank orders doc's options for query. Surrounding whitespace is trimmed
// and inner runs collapsed for matching only. A blank query lists curated
// common options first, then the rest, each group in source order.
// Otherwise every query term must match; the weakest term sets the tier
// and backing, and equal results keep source order. Each option appears
// at most once. Options without any spelling cannot be shown and are
// skipped. A query that matches nothing returns no results.
func Rank(query string, doc domain.Document, settings Settings) []Result {
	q := parseQuery(query)
	if len(q.terms) == 0 {
		return listAll(doc.Options)
	}
	var results []Result
	for i := range doc.Options {
		opt := &doc.Options[i]
		if len(opt.Spellings) == 0 {
			continue
		}
		m, ok := q.match(opt.Spellings, newIntent(opt), settings)
		if !ok {
			continue
		}
		results = append(results, Result{
			Option:     i,
			Spelling:   m.spelling,
			Tier:       m.strength.tier,
			Backed:     m.strength.backed,
			Phrase:     m.phrase,
			Highlights: q.highlights(opt.Description),
		})
	}
	slices.SortFunc(results, compareResults)
	return results
}

// listAll lists every showable option for a blank query: curated common
// options first, then the rest, each in source order.
func listAll(options []domain.Option) []Result {
	results := make([]Result, 0, len(options))
	for _, common := range []bool{true, false} {
		for i, opt := range options {
			if len(opt.Spellings) == 0 || opt.Enhancement.Common != common {
				continue
			}
			results = append(results, Result{Option: i, Tier: TierListed})
		}
	}
	return results
}

// compareResults orders by strength (tier, then backed matches first),
// then phrase matches first, then source order.
func compareResults(a, b Result) int {
	if c := (strength{tier: a.Tier, backed: a.Backed}).compare(strength{tier: b.Tier, backed: b.Backed}); c != 0 {
		return c
	}
	if c := trueFirst(a.Phrase, b.Phrase); c != 0 {
		return c
	}
	return cmp.Compare(a.Option, b.Option)
}

// strength is how strongly something matched: its tier, then whether it
// is backed by a flag spelling or curated keyword. The zero value ranks
// before every real match.
type strength struct {
	tier   Tier
	backed bool
}

// compare orders s before o when s is stronger.
func (s strength) compare(o strength) int {
	if c := cmp.Compare(s.tier, o.tier); c != 0 {
		return c
	}
	return trueFirst(s.backed, o.backed)
}

// trueFirst orders true before false.
func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}
