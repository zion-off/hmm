package compose

import (
	"strings"
	"testing"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/zsh"
)

// TestWidgetCompositionRespectsValueSpans is the change-boundary check
// from the acceptance list: the grep and find grammar cases run through
// widget composition at every cursor, and an insertion must never land
// inside a token, inside a value, or between an option and its value.
func TestWidgetCompositionRespectsValueSpans(t *testing.T) {
	docs := map[string]domain.Document{"grep": grepDoc(), "find": findDoc()}
	cases := []struct {
		grammar string
		text    string
		sel     domain.Selection
	}{
		{"grep", `grep -e pattern file`, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-i"}, Spelling: "-i"},
		}}},
		{"grep", `grep -f patterns.txt -- -file`, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-n"}, Spelling: "-n"},
		}}},
		{"grep", `grep --color=auto -e x file`, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-v"}, Spelling: "-v"},
		}}},
		{"grep", `grep -in TODO README.md`, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-e"}, Spelling: "-e", Value: "x"},
		}}},
		{"find", `find . -name '*.go' -type f`, domain.Selection{Command: "find", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-mtime"}, Spelling: "-mtime", Value: "-7"},
		}}},
		{"find", `find . -mtime -7 -size +1M`, domain.Selection{Command: "find", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-name"}, Spelling: "-name", Value: "x.go"},
		}}},
		{"find", `find . -user bob -name x`, domain.Selection{Command: "find", Items: []domain.SelectionItem{
			{Option: domain.OptionID{Spelling: "-type"}, Spelling: "-type", Value: "f"},
		}}},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			doc := docs[tc.grammar]
			for cursor := 0; cursor <= len(tc.text); cursor++ {
				line := domain.Line{Text: tc.text, Cursor: cursor}
				res, r := hmmctx.Resolve(line, hmmctx.SingleDoc(&doc))
				if !r.OK() {
					t.Fatalf("Resolve rejected: %s", r.Message)
				}
				if !res.Editable {
					continue
				}
				for _, p := range res.Existing {
					if p.HasValue {
						if res.Boundary > p.Span.End && res.Boundary < p.ValueSpan.End {
							t.Fatalf("cursor %d: boundary %d falls inside the %s value span [%d,%d)",
								cursor, res.Boundary, p.Spelling, p.Span.End, p.ValueSpan.End)
						}
						if res.Boundary >= p.Span.End && res.Boundary < p.ValueSpan.End {
							t.Fatalf("cursor %d: boundary %d sits before the value of %s",
								cursor, res.Boundary, p.Spelling)
						}
					}
				}
				ins, err := Widget(res, doc, tc.sel)
				if err != nil {
					t.Fatalf("cursor %d: composition failed: %v", cursor, err)
				}
				rendered := zsh.RenderInsertion(res.Line, ins)
				if strings.Contains(rendered, "\n") || strings.Contains(rendered, "\x00") {
					t.Fatalf("cursor %d: rendered insertion %q is not one clean line", cursor, rendered)
				}
			}
		})
	}
}
