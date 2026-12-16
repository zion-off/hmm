package search

import (
	"reflect"
	"testing"

	"hmm/internal/domain"
)

func highlightsFor(t *testing.T, desc, query string) []Span {
	t.Helper()
	doc := domain.Document{Command: "x", Options: []domain.Option{option(desc, "-x")}}
	results := Rank(query, doc, fuzzyOn)
	if len(results) != 1 {
		t.Fatalf("Rank(%q) returned %d results, want 1", query, len(results))
	}
	return results[0].Highlights
}

func TestHighlightsMarkEveryTermIgnoringCase(t *testing.T) {
	got := highlightsFor(t, "Ignore case distinctions; CASE matters", "case")
	want := []Span{{7, 11}, {26, 30}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Highlights = %v, want %v", got, want)
	}
}

func TestHighlightsMergeOverlappingTermsAndPhrase(t *testing.T) {
	got := highlightsFor(t, "Ignore case distinctions", "ignore case")
	want := []Span{{0, 11}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Highlights = %v, want %v", got, want)
	}
}

func TestHighlightsCountRunesNotBytes(t *testing.T) {
	got := highlightsFor(t, "Größe der Datei prüfen", "datei")
	want := []Span{{10, 15}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Highlights = %v, want %v", got, want)
	}
}

func TestHighlightsSkipFlagTermsAndIndirectMatches(t *testing.T) {
	if got := highlightsFor(t, "Use -x to invert", "-x"); got != nil {
		t.Fatalf("flag query highlighted %v, want none", got)
	}
	if got := highlightsFor(t, "Invert the sense of matching", "exclude"); got != nil {
		t.Fatalf("synonym match highlighted %v, want none", got)
	}
}

func TestBlankQueryHasNoHighlights(t *testing.T) {
	for _, r := range Rank("", grepDoc(), fuzzyOn) {
		if r.Highlights != nil {
			t.Fatalf("blank query highlighted %v", r.Highlights)
		}
	}
}
