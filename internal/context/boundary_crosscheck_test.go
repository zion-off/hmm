package context

import (
	"testing"

	"hmm/internal/domain"
)

// TestRequiredValuesAreNeverInsertionBoundaries is the change-boundary
// check from the acceptance list: a token identified as a required
// value by the Explain view must never be treated as a free insertion
// boundary before that value. Explain and widget composition share this
// package's interpretation, so the invariant is asserted on Resolved
// itself, at every cursor position of every grammar case.
func TestRequiredValuesAreNeverInsertionBoundaries(t *testing.T) {
	docs := map[string]*domain.Document{"grep": grepDoc(), "find": findDoc()}
	cases := []struct {
		grammar string
		text    string
	}{
		{"grep", `grep -e pattern file`},
		{"grep", `grep -f patterns.txt -- -file`},
		{"grep", `grep --color=auto -e x file`},
		{"grep", `grep -in TODO README.md`},
		{"find", `find . -name '*.go' -type f`},
		{"find", `find . -mtime -7 -size +1M`},
		{"find", `find . -user bob -name x`},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			doc := docs[tc.grammar]
			for cursor := 0; cursor <= len(tc.text); cursor++ {
				res, r := Resolve(domain.Line{Text: tc.text, Cursor: cursor}, SingleDoc(doc))
				if !r.OK() {
					t.Fatalf("Resolve(%q) rejected: %s", tc.text, r.Message)
				}
				for _, p := range res.Existing {
					if !p.HasValue || p.Arity != domain.ArityRequired || p.Join != domain.JoinSeparate {
						continue
					}
					// Explain labels the value token with RoleFlagValue;
					// composition must not offer a boundary anywhere
					// between the flag and the end of its value.
					if res.Editable && res.Boundary > p.Span.End && res.Boundary < p.ValueSpan.End {
						t.Fatalf("cursor %d: boundary %d falls inside the %s value span [%d,%d)",
							cursor, res.Boundary, p.Spelling, p.Span.End, p.ValueSpan.End)
					}
					if res.Editable && res.Boundary >= p.Span.End && res.Boundary < p.ValueSpan.End {
						t.Fatalf("cursor %d: boundary %d sits before the value of %s",
							cursor, res.Boundary, p.Spelling)
					}
				}
				// Every value Explain would label is a separate token
				// whose role is RoleFlagValue, never a free operand.
				for _, role := range res.Roles {
					if role.Kind == RoleFlagValue && role.Present >= 0 {
						p := res.Existing[role.Present]
						if !p.HasValue {
							t.Fatalf("cursor %d: role %d is a value without a present value", cursor, role.Token)
						}
					}
				}
			}
		})
	}
}
