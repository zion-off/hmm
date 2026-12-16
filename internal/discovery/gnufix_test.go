package discovery

import (
	"strings"
	"testing"

	"hmm/internal/domain"
)

// TestParseGNUCoreutilsForms covers the GNU coreutils declaration forms
// that man-db renders with justification and wrapped sentences: the
// bracketed sign in --lines=[-]NUM, the mandatory-arguments convention
// wrapped across lines, and a tag sharing its line with a lowercase
// description.
func TestParseGNUCoreutilsForms(t *testing.T) {
	_, p := parseFixture(t, "gnu-coreutils.txt")

	c := findOption(t, p.options, "", "-n")
	checkSpellings(t, c,
		want{"-n", req, sep, selectable},
		want{"--lines", req, eq, selectable},
	)
	b := findOption(t, p.options, "", "-c")
	checkSpellings(t, b,
		want{"-c", req, sep, selectable},
		want{"--bytes", req, eq, selectable},
	)
	if got := c.Description; !contains(got, "first NUM lines") {
		t.Errorf("--lines description = %q", got)
	}
	for _, spelling := range []string{"--help", "--version", "-z"} {
		if findOption(t, p.options, "", spelling).ID.Spelling == "" {
			t.Errorf("%s missing from the parsed document", spelling)
		}
	}
	// The wrapped convention sentence makes the short aliases take the
	// long form's argument, so -q and -v are usable, not read-only.
	for _, spelling := range []string{"-q", "-v"} {
		sp, ok := findOption(t, p.options, "", spelling).FindSpelling(spelling)
		if !ok {
			t.Fatalf("%s missing", spelling)
		}
		if sp.Arity != domain.ArityNone {
			t.Errorf("%s arity = %v, want none under the GNU convention", spelling, sp.Arity)
		}
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}
