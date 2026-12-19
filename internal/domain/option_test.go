package domain

import "testing"

func TestFindSpelling(t *testing.T) {
	opt := Option{
		ID:        OptionID{Spelling: "-i"},
		Spellings: []Spelling{{Text: "-i"}, {Text: "--ignore-case"}},
	}
	if s, ok := opt.FindSpelling("-i"); !ok || s.Text != "-i" {
		t.Fatalf("FindSpelling(-i) = %q, %v", s.Text, ok)
	}
	if s, ok := opt.FindSpelling("--ignore-case"); !ok || s.Text != "--ignore-case" {
		t.Fatalf("FindSpelling(--ignore-case) = %q, %v", s.Text, ok)
	}
	if _, ok := opt.FindSpelling("-x"); ok {
		t.Fatal("FindSpelling(-x) matched an undeclared spelling")
	}
}

func TestSpellingConsistent(t *testing.T) {
	valued := map[Join]bool{JoinNone: false, JoinSeparate: true, JoinAttached: true, JoinEquals: true}
	bare := map[Join]bool{JoinNone: true, JoinSeparate: false, JoinAttached: false, JoinEquals: false}
	for arity, joins := range map[Arity]map[Join]bool{
		ArityUnknown:  bare,
		ArityNone:     bare,
		ArityRequired: valued,
		ArityOptional: valued,
	} {
		for join, want := range joins {
			if got := (Spelling{Text: "-x", Arity: arity, Join: join}).Consistent(); got != want {
				t.Errorf("arity %d join %d: Consistent() = %v, want %v", arity, join, got, want)
			}
		}
	}
}

func TestSuggestions(t *testing.T) {
	choices := []string{"drop", "keep", "ask"}
	opt := Option{
		ID:        OptionID{Spelling: "--empty"},
		Spellings: []Spelling{{Text: "--empty", Arity: ArityRequired, Join: JoinEquals, Choices: choices}, {Text: "-q"}},
	}
	got := opt.Suggestions("--empty")
	want := []Preset{{Value: "drop"}, {Value: "keep"}, {Value: "ask"}}
	if len(got) != len(want) {
		t.Fatalf("Suggestions(--empty) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Suggestions(--empty)[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	if got := opt.Suggestions("-q"); len(got) != 0 {
		t.Fatalf("Suggestions(-q) = %v, want none", got)
	}
	if got := opt.Suggestions("--missing"); len(got) != 0 {
		t.Fatalf("Suggestions(--missing) = %v, want none", got)
	}

	opt.Enhancement.Presets = []Preset{{Value: "drop", Label: "discard them"}}
	if got := opt.Suggestions("--empty"); len(got) != 1 || got[0].Label != "discard them" {
		t.Fatalf("curated presets must replace documented choices, got %v", got)
	}
}
