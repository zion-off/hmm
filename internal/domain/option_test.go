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
