package search

import (
	"testing"

	"hmm/internal/domain"
)

func popDoc() domain.Document {
	return domain.Document{
		Command: "pop",
		Subcommands: []domain.Subcommand{
			{Name: "send", Description: "Send a notification"},
			{Name: "ask", Description: "Ask a question and print the answer"},
			{Name: "logs", Description: "Print recent messages"},
		},
	}
}

func subNames(doc domain.Document, results []SubcommandResult) []string {
	out := make([]string, len(results))
	for i, r := range results {
		out[i] = doc.Subcommands[r.Subcommand].Name
	}
	return out
}

// TestRankSubcommandsBlankListsInOrder: a blank query lists every
// subcommand in the order the documentation lists them.
func TestRankSubcommandsBlankListsInOrder(t *testing.T) {
	doc := popDoc()
	got := subNames(doc, RankSubcommands("", doc, Settings{}))
	want := []string{"send", "ask", "logs"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("subcommands = %v, want %v", got, want)
		}
	}
}

// TestRankSubcommandsFindsByDescription: a query matches a
// subcommand's description, not just its name.
func TestRankSubcommandsFindsByDescription(t *testing.T) {
	doc := popDoc()
	got := subNames(doc, RankSubcommands("notification", doc, Settings{}))
	if len(got) != 1 || got[0] != "send" {
		t.Fatalf("notification found %v, want [send]", got)
	}
	if tier := RankSubcommands("notification", doc, Settings{})[0].Tier; tier != TierDirect {
		t.Fatalf("tier = %v, want a direct description match", tier)
	}
}

// TestRankSubcommandsExactNameRanksFirst: an exact name match outranks
// a description match.
func TestRankSubcommandsExactNameRanksFirst(t *testing.T) {
	doc := popDoc()
	results := RankSubcommands("logs", doc, Settings{})
	got := subNames(doc, results)
	if len(got) != 1 || got[0] != "logs" {
		t.Fatalf("logs found %v, want [logs]", got)
	}
	if results[0].Tier != TierExact {
		t.Fatalf("tier = %v, want an exact name match", results[0].Tier)
	}
}

// TestRankSubcommandsNoMatchIsEmpty.
func TestRankSubcommandsNoMatchIsEmpty(t *testing.T) {
	if got := RankSubcommands("kubernetes", popDoc(), Settings{}); len(got) != 0 {
		t.Fatalf("kubernetes matched %v", subNames(popDoc(), got))
	}
}
