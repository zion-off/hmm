package search

import (
	"cmp"
	"slices"
	"strings"
)

// highlights finds every occurrence of the query's intent words and its
// whole phrase in text, ignoring case, and merges overlapping ranges.
// Words typed with a leading dash match only flag spellings, so they are
// never highlighted in text.
func (q query) highlights(text string) []Span {
	runes := []rune(text)
	var spans []Span
	for _, needle := range q.textNeedles() {
		n := []rune(needle)
		for i := 0; i+len(n) <= len(runes); i++ {
			if strings.EqualFold(string(runes[i:i+len(n)]), needle) {
				spans = append(spans, Span{Start: i, End: i + len(n)})
			}
		}
	}
	return mergeSpans(spans)
}

func (q query) textNeedles() []string {
	needles := make([]string, 0, len(q.terms)+1)
	for _, t := range q.terms {
		if !t.flag {
			needles = append(needles, t.folded)
		}
	}
	if q.phrase != "" {
		needles = append(needles, q.phrase)
	}
	return needles
}

func mergeSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return nil
	}
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
	merged := []Span{spans[0]}
	for _, s := range spans[1:] {
		last := &merged[len(merged)-1]
		if s.Start <= last.End {
			last.End = max(last.End, s.End)
			continue
		}
		merged = append(merged, s)
	}
	return merged
}
