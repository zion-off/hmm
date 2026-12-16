package discovery

import (
	"fmt"
	"io"

	"hmm/internal/domain"
)

// suppliedLabel is the source label for documentation supplied with the
// invocation, such as text piped to --from-stdin.
const suppliedLabel = "supplied text"

// ReadSupplied reads documentation from r to end of input, bounded at
// 2 MiB, and normalizes it. It never consults the manual, the cache or the
// target executable. Empty input is a missing source, never replaced by
// another source. Input beyond the bound is labeled truncated and opened
// read-only.
func ReadSupplied(command string, r io.Reader) (Acquisition, error) {
	return readSupplied(command, r, sourceBound)
}

func readSupplied(command string, r io.Reader, maxBytes int) (Acquisition, error) {
	raw, err := io.ReadAll(io.LimitReader(r, int64(maxBytes)+1))
	if err != nil {
		return Acquisition{}, fmt.Errorf("%s: reading supplied documentation: %w", command, err)
	}
	completeness := Complete
	if len(raw) > maxBytes {
		raw = raw[:maxBytes]
		completeness = Truncated
	}
	doc, ok := normalize(command, domain.SourceSupplied, suppliedLabel, raw, completeness)
	if !ok {
		return Acquisition{}, &MissingSourceError{Command: command, Reason: ReasonEmptyInput}
	}
	return Acquisition{Document: doc, Completeness: completeness}, nil
}
