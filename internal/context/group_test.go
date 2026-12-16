package context

import (
	"slices"
	"testing"

	"hmm/internal/domain"
)

func curlDoc(extra ...domain.Option) *domain.Document {
	none := func(s string) domain.Option {
		return domain.Option{ID: domain.OptionID{Spelling: s}, Spellings: []domain.Spelling{{Text: s, Arity: domain.ArityNone}}}
	}
	doc := &domain.Document{
		Command:  "curl",
		Synopsis: "curl [options / URLs]",
		Options: []domain.Option{
			none("-f"), none("-s"), none("-S"), none("-L"),
			{ID: domain.OptionID{Spelling: "-o"}, Spellings: []domain.Spelling{
				{Text: "-o", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
				{Text: "--output", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-C"}, Spellings: []domain.Spelling{
				{Text: "-C", Arity: domain.ArityOptional, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-u"}, Spellings: []domain.Spelling{
				{Text: "-u", Arity: domain.ArityUnknown},
			}},
		},
	}
	doc.Options = append(doc.Options, extra...)
	return doc
}

func TestGroupedShortOptionsSplitForAnyCommand(t *testing.T) {
	line := `curl -fsSL https://x.dev|`
	res := mustResolve(t, at(line), curlDoc())
	if len(res.Existing) != 1 || !slices.Equal(res.Existing[0].Group, []string{"-f", "-s", "-S", "-L"}) {
		t.Fatalf("existing = %+v, want -fsSL split into four members", res.Existing)
	}
	if !res.Existing[0].Certain || res.Existing[0].HasValue {
		t.Fatalf("a group of no-value members is settled and has no value: %+v", res.Existing[0])
	}
	if res.Roles[2].Kind != RoleOperand {
		t.Fatalf("the URL after the group = %+v, want an operand", res.Roles[2])
	}
}

func TestGroupedShortOptionTakingAValue(t *testing.T) {
	cases := []struct {
		name      string
		line      string
		group     []string
		value     string
		valueText string // the bytes the value span covers
		valueRole int    // token index of a separate value; 0 when the value is attached
	}{
		{"the next word after a last member", `curl -fsSLo out.html https://x.dev`, []string{"-f", "-s", "-S", "-L", "-o"}, "out.html", "out.html", 2},
		{"the rest of the word after the member", `curl -fsSLoout.html https://x.dev`, []string{"-f", "-s", "-S", "-L", "-o"}, "out.html", "out.html", 0},
		{"one member with the value attached", `curl -oout.html https://x.dev`, []string{"-o"}, "out.html", "out.html", 0},
		{"a value that ends the group even if it spells members", `curl -osS https://x.dev`, []string{"-o"}, "sS", "sS", 0},
		{"a quoted attached value", `curl -o'my file' https://x.dev`, []string{"-o"}, "my file", "'my file'", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := mustResolve(t, at(c.line+"|"), curlDoc())
			p := res.Existing[0]
			if !slices.Equal(p.Group, c.group) || !p.HasValue || p.ValueText != c.value || !p.Certain {
				t.Fatalf("present = %+v, want members %v with value %q", p, c.group, c.value)
			}
			if got := c.line[p.ValueSpan.Start:p.ValueSpan.End]; got != c.valueText {
				t.Fatalf("value span covers %q, want %q", got, c.valueText)
			}
			if c.valueRole > 0 && res.Roles[c.valueRole].Kind != RoleFlagValue {
				t.Fatalf("token %d = %+v, want the group's value", c.valueRole, res.Roles[c.valueRole])
			}
			if got := ValueLabel(p); got != "Value for -o" {
				t.Fatalf("value label = %q, want it to name -o", got)
			}
			last := res.Roles[len(res.Roles)-1]
			if last.Kind != RoleOperand {
				t.Fatalf("the URL = %+v, want an operand", last)
			}
		})
	}
}

func TestGroupedShortOptionsWithAPendingValueBlockInsertion(t *testing.T) {
	res := mustResolve(t, at(`curl -fo |`), curlDoc())
	if res.Editable {
		t.Fatal("the cursor where -o's value belongs must be refused")
	}
	res = mustResolve(t, at(`curl -fC |`), curlDoc())
	if res.Editable || res.Existing[0].Certain {
		t.Fatalf("a last member whose optional value may be the next word must stay uncertain: %+v", res.Existing[0])
	}
}

func TestGroupedShortOptionsStayWhole(t *testing.T) {
	word := func(s string) domain.Option {
		return domain.Option{ID: domain.OptionID{Spelling: s}, Spellings: []domain.Spelling{{Text: s, Arity: domain.ArityNone}}}
	}
	cases := []struct {
		name string
		line string
		doc  *domain.Document
	}{
		{"an undocumented member", `curl -fsx|`, curlDoc()},
		{"a member of unknown arity", `curl -fu|`, curlDoc()},
		{"a quoted member", `curl -'fs'|`, curlDoc()},
		{"a manual with single-dash word options", `curl -fs|`, curlDoc(word("-name"))},
		{"no documentation", `curl -fs|`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := mustResolve(t, at(c.line), c.doc)
			if len(res.Existing) != 1 || len(res.Existing[0].Group) != 0 || res.Existing[0].Certain {
				t.Fatalf("present = %+v, want the word whole and uncertain", res.Existing)
			}
		})
	}
}

func TestPlaceholdersAndNumbersAreNotSingleDashWords(t *testing.T) {
	num := domain.Option{ID: domain.OptionID{Spelling: "-NUM"}, Spellings: []domain.Spelling{{Text: "-NUM", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyPlaceholder}}}
	pid := domain.Option{ID: domain.OptionID{Spelling: "-123"}, Spellings: []domain.Spelling{{Text: "-123", Arity: domain.ArityNone}}}
	res := mustResolve(t, at(`curl -fs|`), curlDoc(num, pid))
	if len(res.Existing[0].Group) != 2 {
		t.Fatalf("present = %+v, want -fs split", res.Existing[0])
	}
}
