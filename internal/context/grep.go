package context

// grep grammar facts: operand roles and the options that supply the
// pattern so the first operand becomes a file.

const (
	grepPatternLabel = "Pattern to search for"
	grepFileLabel    = "File to search"
)

// grepPatternSpelling are the documented spellings that already supply
// the pattern, leaving the first operand a file.
var grepPatternSpelling = map[string]bool{
	"-e":       true,
	"--regexp": true,
	"-f":       true,
	"--file":   true,
}

// grepPatternSupplied reports whether an existing documented option
// already supplies the pattern.
func grepPatternSupplied(existing []Present) bool {
	for _, p := range existing {
		if p.Documented && grepPatternSpelling[p.Spelling] {
			return true
		}
	}
	return false
}
