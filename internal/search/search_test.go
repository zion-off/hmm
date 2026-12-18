package search

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"hmm/internal/domain"
)

var (
	fuzzyOn  = Settings{Fuzzy: true}
	fuzzyOff = Settings{Fuzzy: false}
)

func option(desc string, spellings ...string) domain.Option {
	sp := make([]domain.Spelling, len(spellings))
	for i, s := range spellings {
		sp[i] = domain.Spelling{Text: s, Arity: domain.ArityNone}
	}
	return domain.Option{
		ID:          domain.OptionID{Spelling: spellings[0]},
		Spellings:   sp,
		Description: desc,
	}
}

// grepDoc is a GNU-style grep document with no curated metadata. Each
// call returns a fresh copy.
func grepDoc() domain.Document {
	return domain.Document{
		Command: "grep",
		Source:  domain.SourceManual,
		Label:   "grep(1)",
		Options: []domain.Option{
			option("Interpret PATTERNS as extended regular expressions.", "-E", "--extended-regexp"),
			option("Obsolete synonym for -i; case is ignored.", "-y"),
			option("Ignore case distinctions in patterns and input data, so that characters that differ only in case match each other.", "-i", "--ignore-case"),
			option("Do not ignore case distinctions in patterns and input data. This is the default.", "--no-ignore-case"),
			option("Invert the sense of matching, to select non-matching lines.", "-v", "--invert-match"),
			option("Suppress normal output; instead print a count of matching lines for each input file.", "-c", "--count"),
			option("Prefix each line of output with the 1-based line number within its input file.", "-n", "--line-number"),
			option("Read all files under each directory, recursively, following symbolic links only if they are on the command line.", "-r", "--recursive"),
			option("Read all files under each directory, recursively. Follow all symbolic links, unlike -r.", "-R", "--dereference-recursive"),
		},
	}
}

// curatedGrepDoc adds curated metadata to grepDoc as the catalog would.
func curatedGrepDoc() domain.Document {
	doc := grepDoc()
	for i := range doc.Options {
		switch doc.Options[i].ID.Spelling {
		case "-v":
			doc.Options[i].Enhancement = domain.Enhancement{
				Keywords: []string{"without", "omit", "not matching"},
				Common:   true,
			}
		case "-n":
			doc.Options[i].Enhancement = domain.Enhancement{Common: true}
		}
	}
	return doc
}

func findDoc() domain.Document {
	return domain.Document{
		Command: "find",
		Options: []domain.Option{
			option("Base of file name matches shell pattern.", "-name"),
			option("File's data was last modified n*24 hours ago.", "-mtime"),
			option("File was modified more recently than file.", "-newer"),
			option("File is of type c.", "-type"),
		},
	}
}

// summary renders results as "spelling:tier", with a "+phrase" suffix
// for phrase matches, using the spelling each result keeps visible.
func summary(doc domain.Document, results []Result) []string {
	out := make([]string, len(results))
	for i, r := range results {
		s := fmt.Sprintf("%s:%d", doc.Options[r.Option].Spellings[r.Spelling].Text, r.Tier)
		if r.Phrase {
			s += "+phrase"
		}
		out[i] = s
	}
	return out
}

func assertRank(t *testing.T, doc domain.Document, query string, settings Settings, want ...string) {
	t.Helper()
	got := summary(doc, Rank(query, doc, settings))
	if !slices.Equal(got, want) {
		t.Errorf("Rank(%q) = %q, want %q", query, got, want)
	}
}

func TestExcludeFindsInvertWithoutCuration(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "exclude", fuzzyOn, "-v:3")
	assertRank(t, doc, "exclude", fuzzyOff, "-v:3")
	if got := doc.Options[Rank("exclude", doc, fuzzyOn)[0].Option].Description; got != "Invert the sense of matching, to select non-matching lines." {
		t.Errorf("exclude found %q", got)
	}
}

func TestExactSpellingOutranksCaseVariant(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "-R", fuzzyOn, "-R:1", "-r:2")
	assertRank(t, doc, "-r", fuzzyOn, "-r:1", "-R:2")
}

func TestWithoutFindsCuratedInvertByKeyword(t *testing.T) {
	assertRank(t, curatedGrepDoc(), "without", fuzzyOn, "-v:2")
	// Without curation the shared synonym group still reaches -v.
	assertRank(t, grepDoc(), "without", fuzzyOn, "-v:3")
}

func TestMultiwordQueryIsOrdinaryText(t *testing.T) {
	doc := grepDoc()
	want := []string{"-i:2+phrase", "--no-ignore-case:2+phrase", "-y:2"}
	for _, q := range []string{"ignore case", "  ignore \t  case\n", "IGNORE Case"} {
		assertRank(t, doc, q, fuzzyOn, want...)
	}
}

func TestRepeatedSearchKeepsOrder(t *testing.T) {
	doc := curatedGrepDoc()
	first := Rank("e", doc, fuzzyOn)
	if len(first) < 2 {
		t.Fatalf("Rank(e) returned %d results; want several", len(first))
	}
	for _, q := range []string{"-v", "without", "ignore case", "", "drectory"} {
		Rank(q, doc, fuzzyOn)
	}
	if again := Rank("e", doc, fuzzyOn); !reflect.DeepEqual(first, again) {
		t.Errorf("repeated Rank(e) = %v, want %v", again, first)
	}
}

func TestBlankQueryListsCommonFirst(t *testing.T) {
	doc := curatedGrepDoc()
	want := []string{"-v:0", "-n:0", "-E:0", "-y:0", "-i:0", "--no-ignore-case:0", "-c:0", "-r:0", "-R:0"}
	for _, q := range []string{"", "   ", "\t\n"} {
		assertRank(t, doc, q, fuzzyOn, want...)
	}
	assertRank(t, grepDoc(), "", fuzzyOn, "-E:0", "-y:0", "-i:0", "--no-ignore-case:0", "-v:0", "-c:0", "-n:0", "-r:0", "-R:0")
}

func TestEachOptionAppearsOnce(t *testing.T) {
	doc := grepDoc()
	// Both spellings of most options start with "-".
	assertRank(t, doc, "-", fuzzyOn, "-E:2", "-y:2", "-i:2", "--no-ignore-case:2", "-v:2", "-c:2", "-n:2", "-r:2", "-R:2")
	// The visible spelling is the alias that matched.
	assertRank(t, doc, "--", fuzzyOn, "--extended-regexp:2", "--ignore-case:2", "--no-ignore-case:2", "--invert-match:2", "--count:2", "--line-number:2", "--recursive:2", "--dereference-recursive:2")
	// Description, keyword and synonym hits on one option yield one row.
	assertRank(t, curatedGrepDoc(), "invert", fuzzyOn, "-v:2")
	// Two terms matching two aliases of one option yield one row.
	assertRank(t, doc, "-i --ignore-case", fuzzyOn, "-i:1")
}

func TestFlagSpellingCaseRules(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "--ignore-case", fuzzyOn, "--ignore-case:1")
	assertRank(t, doc, "--ign", fuzzyOn, "--ignore-case:2")
	// Prefixes are case-sensitive.
	assertRank(t, doc, "--IGN", fuzzyOn)
	// A spelling differing only in case matches exactly.
	assertRank(t, doc, "--IGNORE-CASE", fuzzyOn, "--ignore-case:2")
	assertRank(t, doc, "-I", fuzzyOn, "-i:2")
	// A longer word is neither a prefix nor a case variant.
	assertRank(t, doc, "--ignore-cases", fuzzyOn)
}

func TestBareFlagName(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{
		option("See --compact for fewer lines.", "--verbose"),
		option("Omit blank lines.", "--compact"),
	}}
	assertRank(t, doc, "compact", fuzzyOff, "--compact:2", "--verbose:2")
	assertRank(t, doc, "comp", fuzzyOn, "--compact:2", "--verbose:2")
	assertRank(t, doc, "--compact", fuzzyOn, "--compact:1")
	assertRank(t, doc, "-compact", fuzzyOn)

	doc.Options[1] = option("Compact output.", "-c", "--compact")
	assertRank(t, doc, "compact", fuzzyOff, "-c:2", "--verbose:2")
	assertRank(t, doc, "comp", fuzzyOn, "-c:2", "--verbose:2")
	assertRank(t, doc, "--compact", fuzzyOn, "--compact:1")
}

func TestDashTermsMatchOnlySpellings(t *testing.T) {
	doc := grepDoc()
	// -R's description mentions "-r" but a flag term never matches text.
	assertRank(t, doc, "-r", fuzzyOn, "-r:1", "-R:2")
	assertRank(t, doc, "-i;", fuzzyOn)
}

func TestIntentIsCaseInsensitiveSubstring(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "INVERT", fuzzyOn, "-v:2")
	assertRank(t, doc, "symbol", fuzzyOn, "-r:2", "-R:2")
	assertRank(t, curatedGrepDoc(), "Not Match", fuzzyOn, "-v:2+phrase")
}

func TestSynonymTier(t *testing.T) {
	assertRank(t, grepDoc(), "recurse", fuzzyOff, "-r:3", "-R:3")
	assertRank(t, grepDoc(), "recursive", fuzzyOff, "-r:2", "-R:2")
	assertRank(t, findDoc(), "modification", fuzzyOff, "-mtime:3", "-newer:3")
	assertRank(t, findDoc(), "Modified", fuzzyOff, "-mtime:2", "-newer:2")
	// Only whole terms expand: "exclu" belongs to no group.
	assertRank(t, grepDoc(), "exclu", fuzzyOff)
}

func TestFuzzyTierAndOptOut(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "drectory", fuzzyOn, "-r:4", "-R:4")
	assertRank(t, doc, "drectory", fuzzyOff)
	// Curated keyword words are fuzzy candidates too.
	assertRank(t, curatedGrepDoc(), "omot", fuzzyOn, "-v:4")
	assertRank(t, curatedGrepDoc(), "omot", fuzzyOff)
	// Turning fuzzy off keeps the other tiers.
	assertRank(t, doc, "-R", fuzzyOff, "-R:1", "-r:2")
	assertRank(t, doc, "exclude", fuzzyOff, "-v:3")
}

func TestFuzzyWordLengthBoundary(t *testing.T) {
	doc := grepDoc()
	// Four characters, one substitution from "line".
	assertRank(t, doc, "lime", fuzzyOn, "-n:4", "-r:4")
	// Three characters, one insertion from "line", is not considered.
	assertRank(t, doc, "lne", fuzzyOn)
	// Two edits are never enough.
	assertRank(t, doc, "lnie", fuzzyOn)
}

func TestFuzzyNeverMatchesSpellings(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{option("Omit blank lines.", "--compact")}}
	assertRank(t, doc, "compac", fuzzyOn, "--compact:2")
	assertRank(t, doc, "compakt", fuzzyOn)
	assertRank(t, doc, "--compactt", fuzzyOn)
	assertRank(t, doc, "--compac", fuzzyOn, "--compact:2")
}

func TestAllTermsRequiredAndWeakestSetsTier(t *testing.T) {
	doc := grepDoc()
	assertRank(t, doc, "ignore banana", fuzzyOn)
	// "exclude" matches -v by synonym, "lines" directly.
	assertRank(t, doc, "exclude lines", fuzzyOn, "-v:3")
	// "recursively" is direct, "drectory" fuzzy.
	assertRank(t, doc, "recursively drectory", fuzzyOn, "-r:4", "-R:4")
	assertRank(t, doc, "recursively drectory", fuzzyOff)
	// A tier-1 term combined with a direct term ranks as direct.
	assertRank(t, doc, "-v sense", fuzzyOn, "-v:2")
}

func TestPhraseRanksFirstWithinTier(t *testing.T) {
	doc := grepDoc()
	// Without a phrase match, equal results keep source order.
	assertRank(t, doc, "case ignore", fuzzyOn, "-y:2", "-i:2", "--no-ignore-case:2")
	// -y precedes -i in source order but only matches the separate terms.
	assertRank(t, doc, "ignore case", fuzzyOn, "-i:2+phrase", "--no-ignore-case:2+phrase", "-y:2")
	// A phrase found in a description matches even when a term alone
	// would not.
	assertRank(t, doc, "unlike -r.", fuzzyOn, "-R:2+phrase")
}

// binaryFirstGrepDoc lists a binary-file option whose description
// mentions "without-match" before the curated -v.
func binaryFirstGrepDoc() domain.Document {
	binary := option("Process a binary file as if it did not contain matching data; this is equivalent to the --binary-files=without-match option.", "-I")
	invert := option("Invert the sense of matching, to select non-matching lines.", "-v", "--invert-match")
	invert.Enhancement.Keywords = []string{"without"}
	return domain.Document{Command: "grep", Options: []domain.Option{binary, invert}}
}

// cookieFirstCurlDoc lists a cookie option whose description mentions
// redirects before -L with its catalog keywords.
func cookieFirstCurlDoc() domain.Document {
	cookie := option("Pass the data to the HTTP server in the Cookie header. The cookies are read-only here and are not stored again after redirects.", "-b", "--cookie")
	location := option("If the server reports that the requested page has moved to a different location, redo the request on the new place.", "-L", "--location")
	location.Enhancement.Keywords = []string{"follow redirects", "redirect", "location", "follow"}
	return domain.Document{Command: "curl", Options: []domain.Option{cookie, location}}
}

func TestKeywordBackedMatchRanksBeforeDescriptionHit(t *testing.T) {
	cases := []struct {
		doc   domain.Document
		query string
		want  string
	}{
		{binaryFirstGrepDoc(), "without", "-v"},
		{cookieFirstCurlDoc(), "redirects", "-L"},
	}
	for _, c := range cases {
		results := Rank(c.query, c.doc, fuzzyOn)
		if len(results) == 0 {
			t.Fatalf("Rank(%q) found nothing", c.query)
		}
		first := results[0]
		if got := c.doc.Options[first.Option].Spellings[first.Spelling].Text; got != c.want || !first.Backed {
			t.Errorf("Rank(%q) first = %s (backed %v), want the keyword-backed %s", c.query, got, first.Backed, c.want)
		}
	}
	assertRank(t, binaryFirstGrepDoc(), "without", fuzzyOff, "-v:2", "-I:2")
	assertRank(t, cookieFirstCurlDoc(), "redirects", fuzzyOff, "-L:2", "-b:2")
	// Backing applies within the synonym and fuzzy tiers too.
	assertRank(t, binaryFirstGrepDoc(), "exclude", fuzzyOff, "-v:3", "-I:3")
	assertRank(t, binaryFirstGrepDoc(), "withot", fuzzyOn, "-v:4", "-I:4")
}

func TestBackingNeverOverridesTierOrSpelling(t *testing.T) {
	// A keyword-backed synonym still ranks after a direct description hit.
	doc := binaryFirstGrepDoc()
	doc.Options[1].Enhancement.Keywords = []string{"exclude"}
	assertRank(t, doc, "without", fuzzyOff, "-I:2", "-v:3")
	// Flag spellings keep exact priority and source order.
	assertRank(t, cookieFirstCurlDoc(), "-L", fuzzyOn, "-L:1")
	assertRank(t, cookieFirstCurlDoc(), "--", fuzzyOn, "--cookie:2", "--location:2")
	// Without curation, equal description hits keep source order.
	assertRank(t, grepDoc(), "symbol", fuzzyOn, "-r:2", "-R:2")
}

func TestKeywordBackingNeedsWholeWords(t *testing.T) {
	// "redir" is only part of the keyword "redirect", so neither option
	// is backed and source order decides.
	assertRank(t, cookieFirstCurlDoc(), "redir", fuzzyOff, "-b:2", "-L:2")
	// A whole word within a keyword phrase backs the match.
	assertRank(t, cookieFirstCurlDoc(), "follow redirects", fuzzyOff, "-L:2+phrase")
}

func TestWeakestTermDecidesBacking(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{
		option("Skip lines without a match.", "-a"),
		option("Select non-matching lines.", "-b"),
	}}
	doc.Options[1].Enhancement.Keywords = []string{"without"}
	assertRank(t, doc, "without", fuzzyOff, "-b:2", "-a:2")
	// "lines" appears only in -b's description, so -b is not backed.
	assertRank(t, doc, "without lines", fuzzyOff, "-a:2", "-b:2")
}

func TestPhraseInKeywordIsBacked(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{
		option("Follow redirects in the response.", "-a"),
		option("Redo the request elsewhere.", "-b"),
	}}
	doc.Options[1].Enhancement.Keywords = []string{"follow redirects"}
	assertRank(t, doc, "follow redirects", fuzzyOff, "-b:2+phrase", "-a:2+phrase")
}

func TestContainsWhole(t *testing.T) {
	cases := []struct {
		text, s string
		want    bool
	}{
		{"follow redirects", "redirects", true},
		{"follow redirects", "follow redirects", true},
		{"redirect", "redir", false},
		{"non-matching", "matching", true},
		{"rematching matching", "matching", true},
		{"rematching", "matching", false},
		{"élan vital", "lan", false},
	}
	for _, c := range cases {
		if got := containsWhole(c.text, c.s); got != c.want {
			t.Errorf("containsWhole(%q, %q) = %v, want %v", c.text, c.s, got, c.want)
		}
	}
}

func TestPhraseMatchesAcrossWrappedText(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{
		option("Ignore\n        case   distinctions.", "-i"),
	}}
	assertRank(t, doc, "ignore case distinctions", fuzzyOn, "-i:2+phrase")
}

func TestNoMatchesIsEmpty(t *testing.T) {
	if got := Rank("zzzz", grepDoc(), fuzzyOn); len(got) != 0 {
		t.Errorf("Rank(zzzz) = %v, want none", got)
	}
	if got := Rank("anything", domain.Document{}, fuzzyOn); len(got) != 0 {
		t.Errorf("Rank on empty document = %v, want none", got)
	}
	if got := Rank("", domain.Document{}, fuzzyOn); len(got) != 0 {
		t.Errorf("blank Rank on empty document = %v, want none", got)
	}
}

func TestResultsReferenceTheDocument(t *testing.T) {
	doc := curatedGrepDoc()
	before := curatedGrepDoc()
	for _, q := range []string{"", "-R", "ignore case", "drectory", "without"} {
		for _, r := range Rank(q, doc, fuzzyOn) {
			if r.Option < 0 || r.Option >= len(doc.Options) {
				t.Fatalf("Rank(%q) option index %d out of range", q, r.Option)
			}
			if r.Spelling < 0 || r.Spelling >= len(doc.Options[r.Option].Spellings) {
				t.Fatalf("Rank(%q) spelling index %d out of range", q, r.Spelling)
			}
		}
	}
	if !reflect.DeepEqual(doc, before) {
		t.Error("Rank modified the document")
	}
}

func TestOptionsWithoutSpellingsAreSkipped(t *testing.T) {
	doc := domain.Document{Options: []domain.Option{
		{Description: "Ignore case distinctions."},
		option("Ignore case distinctions.", "-i"),
	}}
	assertRank(t, doc, "ignore", fuzzyOn, "-i:2")
	assertRank(t, doc, "", fuzzyOn, "-i:0")
}

func BenchmarkRank(b *testing.B) {
	base := grepDoc().Options
	doc := domain.Document{}
	for i := 0; i < 60; i++ {
		doc.Options = append(doc.Options, base...)
	}
	for b.Loop() {
		Rank("recursivly drectory", doc, fuzzyOn)
	}
}
