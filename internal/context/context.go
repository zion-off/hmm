// Package context interprets one shell line for hmm: it parses the
// supported command subset, applies the command grammar that fits, and
// returns the roles, associations and insertion eligibility that
// composition and Explain consume. It never launches processes, touches
// the filesystem beyond parsing, or prints.
package context

import "hmm/internal/domain"

// Grammar identifies which command grammar interpreted a line.
type Grammar uint8

const (
	GrammarGeneric Grammar = iota
	GrammarGrep
	GrammarFind
)

// RejectionKind classifies why a line is not an editable simple command.
type RejectionKind uint8

const (
	RejectNone RejectionKind = iota
	RejectEmpty
	RejectParse
	RejectMultiple
	RejectOperator
	RejectExpansion
	RejectAssignment
	RejectComment
	RejectWrapper
	RejectNotSimple
)

// Rejection explains why a line could not be interpreted as an editable
// simple command. Message is the limitation to display.
type Rejection struct {
	Kind    RejectionKind
	Message string
}

// OK reports whether the line was accepted.
func (r Rejection) OK() bool { return r.Kind == RejectNone }

func reject(kind RejectionKind, message string) Rejection {
	return Rejection{Kind: kind, Message: message}
}

// Present is a flag-shaped token already in the line, with its associated
// value when one is certain. Split forms carry the documented spelling
// and the value's own span; grouped clusters carry their members.
type Present struct {
	Spelling   string      // literal token text, or the documented spelling for split forms
	Span       domain.Span // the flag's original bytes
	ValueText  string
	ValueSpan  domain.Span
	HasValue   bool
	Group      []string // members of a grouped short-flag cluster
	Documented bool     // matched a documented spelling, alone or as a split form
	Certain    bool     // the interpretation is settled: nothing later can still become part of this flag
	Arity      domain.Arity
	Join       domain.Join // how a split value attaches; meaningful when HasValue or Arity requires one
}

// MemberSpan returns the original bytes of Group[i]: the member's letter
// inside the cluster. A cluster is split only when its members are an
// unquoted dash followed by one ASCII letter each, so each member
// occupies exactly one byte after the dash.
func (p Present) MemberSpan(i int) domain.Span {
	at := p.Span.Start + 1 + i
	return domain.Span{Start: at, End: at + 1}
}

// ValueOwner returns the spelling the flag's value belongs to: the last
// member of a split cluster, or the flag's own spelling.
func (p Present) ValueOwner() string {
	if len(p.Group) > 0 {
		return p.Group[len(p.Group)-1]
	}
	return p.Spelling
}

// RoleKind classifies one token's interpretation.
type RoleKind uint8

const (
	RoleCommand RoleKind = iota
	RoleFlag
	RoleFlagValue
	RoleOperand
	RoleSeparator
	// RolePipe is a pipe operator joining two commands.
	RolePipe
	RoleUnclassified
)

// Role is the interpretation of one token.
type Role struct {
	Token   int // index into Resolved.Line.Tokens
	Kind    RoleKind
	Label   string // display label when the interpretation knows one
	Present int    // index into Resolved.Existing for flags and their values; -1 otherwise
}

// Resolved is the read-only interpretation of one shell line.
type Resolved struct {
	Line     domain.Line // tokens filled
	Command  string      // literal command name; empty when none
	Grammar  Grammar
	Editable bool
	Reason   string // why editing is refused; empty when editable
	Boundary int    // byte offset where an insertion may land; valid when Editable
	Existing []Present
	Roles    []Role // one per token
	// Target is the token index of the command word the cursor picked.
	Target int
}

// BoundaryLine is the resolved line with its cursor moved to the
// insertion boundary, where a widget insertion lands. A boundary outside
// the line is clamped to its nearest end.
func (r Resolved) BoundaryLine() domain.Line {
	line := r.Line
	line.Cursor = min(max(r.Boundary, 0), len(line.Text))
	return line
}

// InsertionStart is the byte offset where a widget insertion lands: the
// boundary of an editable line, never right of the cursor. A line that
// cannot be edited has no insertion, so it reports the cursor.
func (r Resolved) InsertionStart() int {
	if !r.Editable {
		return r.Line.Cursor
	}
	return min(r.BoundaryLine().Cursor, r.Line.Cursor)
}

// ValueKind classifies the value a supported option requires under a
// grammar, so composition can validate it without branching on command
// names.
type ValueKind uint8

const (
	// ValueLiteral is any single literal argument.
	ValueLiteral ValueKind = iota
	// ValueSignedDays is a signed count of complete 24-hour periods.
	ValueSignedDays
)

// ValueKindFor returns how the grammar validates a spelling's value.
func (g Grammar) ValueKindFor(spelling string) ValueKind {
	if g == GrammarFind && spelling == "-mtime" {
		return ValueSignedDays
	}
	return ValueLiteral
}

// Insertable reports whether a documented spelling may be inserted under
// this grammar. The find grammar inserts only the predicates whose
// values it knows; every other documented spelling stays searchable.
func (g Grammar) Insertable(spelling string) bool {
	if g != GrammarFind {
		return true
	}
	return isFindSupported(spelling)
}

// TakesStartingPath reports whether a command's grammar collects one
// starting path before its options. The fact is keyed by command name:
// a bare name is never shell-parsed to learn it.
func TakesStartingPath(command string) bool {
	return GrammarFor(command) == GrammarFind
}

// GrammarFor returns the grammar that interprets a command. The lookup
// is keyed by command name: a bare name is never shell-parsed to learn
// which grammar applies.
func GrammarFor(command string) Grammar {
	return grammarFor(command)
}

// ExtractCommand returns the literal command name of a line that is a
// simple command with a literal, unquoted name. It applies the same
// subset rules as Resolve but reads none of the rest of the line.
func ExtractCommand(line domain.Line) (string, Rejection) {
	tree, r := parseLine(line.Text)
	if !r.OK() {
		return "", r
	}
	return commandOf(tree.segments[tree.segmentAt(line.Cursor)].words)
}

func commandOf(words []word) (string, Rejection) {
	first := words[0]
	if first.quoted {
		return "", reject(RejectNotSimple, "the command name must be an unquoted literal")
	}
	if !domain.ValidCommandName(first.text) {
		return "", reject(RejectNotSimple, "the command name must be a simple program name, not a path or shell fragment")
	}
	if isWrapper(first.text) {
		return "", reject(RejectWrapper, "wrapped commands such as "+first.text+" are not supported; edit the inner command instead")
	}
	return first.text, Rejection{}
}

// isWrapper reports whether a command name wraps another command and so
// cannot be the edit target itself.
func isWrapper(name string) bool {
	switch name {
	case "sudo", "env", "command":
		return true
	}
	return false
}
