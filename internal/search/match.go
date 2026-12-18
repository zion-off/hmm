package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"hmm/internal/domain"
)

// query is a normalized search: its terms and, for more than one term,
// the case-folded whole phrase with single spaces.
type query struct {
	terms  []term
	phrase string
}

// term is one whitespace-separated query word.
type term struct {
	text   string // as typed; flag spellings compare case-sensitively
	folded string // case-folded; intent text compares case-insensitively
	// flag marks a word typed with a leading dash. It is matched only
	// against flag spellings, never against intent text.
	flag bool
}

func parseQuery(s string) query {
	fields := strings.Fields(s)
	q := query{terms: make([]term, len(fields))}
	for i, f := range fields {
		q.terms[i] = term{text: f, folded: fold(f), flag: strings.HasPrefix(f, "-")}
	}
	if len(fields) > 1 {
		q.phrase = fold(strings.Join(fields, " "))
	}
	return q
}

// match is how one option matched a query.
type match struct {
	strength strength
	spelling int
	phrase   bool
}

// match reports whether every term matches opt, or the whole phrase
// appears in its intent text, and how strongly.
func (q query) match(opt *domain.Option, settings Settings) (match, bool) {
	in := newIntent(opt)
	visible := spellingMatch{index: -1}
	var weakest strength
	all := true
	for _, t := range q.terms {
		s, sm, ok := t.match(opt.Spellings, in, settings)
		if !ok {
			all = false
			break
		}
		if s.compare(weakest) > 0 {
			weakest = s
		}
		visible = visible.better(sm)
	}
	phrase := q.phrase != "" && in.contains(q.phrase)
	if !phrase && !all {
		return match{}, false
	}
	best := weakest
	if phrase {
		// The whole phrase appearing in intent text is a direct match
		// of every term, however the terms fared on their own.
		byPhrase := strength{tier: TierDirect, backed: in.keywordHasWhole(q.phrase)}
		if !all || byPhrase.compare(best) < 0 {
			best = byPhrase
		}
	}
	spelling := 0
	if visible.found() {
		spelling = visible.index
	}
	return match{strength: best, spelling: spelling, phrase: phrase}, true
}

// match returns the strongest tier at which t matches an option with the
// given spellings and intent text, whether a spelling or curated keyword
// backs it there, and the spelling it matched, if any.
func (t term) match(spellings []domain.Spelling, in *intent, settings Settings) (strength, spellingMatch, bool) {
	if sm := matchSpelling(t.text, spellings); sm.found() {
		return strength{tier: sm.tier, backed: true}, sm, true
	}
	none := spellingMatch{index: -1}
	if t.flag {
		return strength{}, none, false
	}
	intentMatch := in.contains(t.folded)
	for i, s := range spellings {
		name := strings.TrimLeft(s.Text, "-")
		if name != s.Text && utf8.RuneCountInString(name) > 1 && directSpelling(name, t.text) {
			// Spelling backs the rank even when intent keeps the default alias.
			visible := none
			if !intentMatch {
				visible = spellingMatch{index: i, tier: TierDirect}
			}
			return strength{tier: TierDirect, backed: true}, visible, true
		}
	}
	switch {
	case intentMatch:
		return strength{tier: TierDirect, backed: in.keywordHasWhole(t.folded)}, none, true
	case in.containsSynonymOf(t.folded):
		return strength{tier: TierSynonym, backed: in.keywordHasSynonymOf(t.folded)}, none, true
	case settings.Fuzzy && utf8.RuneCountInString(t.folded) >= minFuzzyRunes && in.hasWordNear(t.folded):
		return strength{tier: TierFuzzy, backed: in.keywordHasWordNear(t.folded)}, none, true
	}
	return strength{}, none, false
}

// spellingMatch is a matched spelling's index and tier; index -1 means
// no spelling matched.
type spellingMatch struct {
	index int
	tier  Tier
}

func (m spellingMatch) found() bool { return m.index >= 0 }

// better returns the stronger of m and o: a match beats none, a lower
// tier beats a higher one, and an earlier declaration breaks ties.
func (m spellingMatch) better(o spellingMatch) spellingMatch {
	switch {
	case !o.found():
		return m
	case !m.found(), o.tier < m.tier, o.tier == m.tier && o.index < m.index:
		return o
	}
	return m
}

// matchSpelling matches text against flag spellings: exactly for tier 1;
// by case-sensitive prefix, or as a case-only variant, for tier 2. The
// first declared spelling wins within a tier. Spellings are never matched
// fuzzily.
func matchSpelling(text string, spellings []domain.Spelling) spellingMatch {
	for i, s := range spellings {
		if s.Text == text {
			return spellingMatch{index: i, tier: TierExact}
		}
	}
	for i, s := range spellings {
		if directSpelling(s.Text, text) {
			return spellingMatch{index: i, tier: TierDirect}
		}
	}
	return spellingMatch{index: -1}
}

func directSpelling(name, text string) bool {
	return strings.HasPrefix(name, text) || strings.EqualFold(name, text)
}

// intent is an option's searchable meaning: its documented description
// and curated keywords, case-folded with whitespace collapsed.
type intent struct {
	description string
	keywords    []string
	// Words for fuzzy lookup, built on first use.
	descriptionWords, keywordWords []string
	wordsBuilt                     bool
}

func newIntent(opt *domain.Option) *intent {
	keywords := make([]string, len(opt.Enhancement.Keywords))
	for i, k := range opt.Enhancement.Keywords {
		keywords[i] = normalize(k)
	}
	return &intent{description: normalize(opt.Description), keywords: keywords}
}

// contains reports whether s occurs in the description or a keyword.
func (in *intent) contains(s string) bool {
	return strings.Contains(in.description, s) || slices.ContainsFunc(in.keywords, func(k string) bool {
		return strings.Contains(k, s)
	})
}

// keywordHasWhole reports whether s is a curated keyword or occurs in one
// as whole words, bounded by non-word characters or the keyword's ends.
func (in *intent) keywordHasWhole(s string) bool {
	return s != "" && slices.ContainsFunc(in.keywords, func(k string) bool {
		return containsWhole(k, s)
	})
}

// containsSynonymOf reports whether a shared synonym of the whole word w
// occurs in the description or a keyword.
func (in *intent) containsSynonymOf(w string) bool {
	return in.anySynonym(w, in.contains)
}

// keywordHasSynonymOf reports whether a shared synonym of the whole word
// w is a curated keyword or a whole word within one.
func (in *intent) keywordHasSynonymOf(w string) bool {
	return in.anySynonym(w, in.keywordHasWhole)
}

func (in *intent) anySynonym(w string, found func(string) bool) bool {
	for _, syn := range synonyms(w) {
		if syn != w && found(syn) {
			return true
		}
	}
	return false
}

// hasWordNear reports whether a description or keyword word is within
// one edit of w.
func (in *intent) hasWordNear(w string) bool {
	in.buildWords()
	return anyWithinOneEdit(w, in.descriptionWords) || anyWithinOneEdit(w, in.keywordWords)
}

// keywordHasWordNear reports whether a curated keyword word is within one
// edit of w.
func (in *intent) keywordHasWordNear(w string) bool {
	in.buildWords()
	return anyWithinOneEdit(w, in.keywordWords)
}

func (in *intent) buildWords() {
	if in.wordsBuilt {
		return
	}
	in.descriptionWords = strings.FieldsFunc(in.description, notWordRune)
	for _, k := range in.keywords {
		in.keywordWords = append(in.keywordWords, strings.FieldsFunc(k, notWordRune)...)
	}
	in.wordsBuilt = true
}

func anyWithinOneEdit(w string, words []string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return withinOneEdit(w, word) })
}

// containsWhole reports whether s occurs in text with a non-word
// character or an end of text on each side.
func containsWhole(text, s string) bool {
	for from := 0; ; {
		at := strings.Index(text[from:], s)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(s)
		if wordBoundaryBefore(text, start) && wordBoundaryAfter(text, end) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		from = start + size
	}
}

func wordBoundaryBefore(text string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return i == 0 || notWordRune(r)
}

func wordBoundaryAfter(text string, i int) bool {
	r, _ := utf8.DecodeRuneInString(text[i:])
	return i == len(text) || notWordRune(r)
}

func notWordRune(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// fold returns s case-folded for intent matching.
func fold(s string) string { return strings.ToLower(s) }

// normalize case-folds s and collapses its whitespace runs to single
// spaces, so a phrase matches text wrapped across manual lines.
func normalize(s string) string { return fold(strings.Join(strings.Fields(s), " ")) }
