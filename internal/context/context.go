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

// PresentOptionIDs maps flags and grouped members to their documented
// identities, so every alias counts as the same option.
func PresentOptionIDs(doc domain.Document, present []Present) map[domain.OptionID]bool {
	ids := make(map[domain.OptionID]bool)
	for _, p := range present {
		for _, s := range append([]string{p.Spelling}, p.Group...) {
			for i := range doc.Options {
				if _, ok := doc.Options[i].FindSpelling(s); ok {
					ids[doc.Options[i].ID] = true
					break
				}
			}
		}
	}
	return ids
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
	// RoleSubcommand is a word confirmed as a subcommand of the
	// command before it.
	RoleSubcommand
	RoleUnclassified
)

// Role is the interpretation of one token. Flags and their values
// index the present flags of the command that owns them, so a role
// explains itself: which document classified it, and which command it
// belongs to when that is not the one being edited.
type Role struct {
	Token    int // index into Resolved.Line.Tokens
	Kind     RoleKind
	Label    string // display label when the interpretation knows one
	Present  int    // index into Flags for flags and their values; -1 otherwise
	Flags    []Present
	Doc      *domain.Document // the owning command's document, or nil
	Argument *domain.Argument // only when the usage identifies this operand
	Owner    string           // the owning command's display name when it is not the edit target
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
	// Doc is the document of the command the cursor targets, or nil
	// when none was found.
	Doc *domain.Document
	// Root is the root command of the target's chain: git for git log,
	// the wrapped command itself for a line behind sudo.
	Root string
	// Words are the target's subcommand words, empty for a plain
	// command: log for git log, compose and up for docker compose up.
	Words []string
	// Pending holds the plain words that could extend the target's
	// chain but are not documented as subcommands yet: the probe's
	// candidates. Empty when the target is the deepest confirmed level
	// with nothing pending after it.
	Pending []string
}

// ProbeWordsListed reports whether a probe of the target's chain would
// pass only words documentation lists as commands: nothing is pending,
// or the one pending word is in the target document's list of
// commands. Any other word may be an operand, such as a file name, that
// a program which stops reading options there would act on.
func (r Resolved) ProbeWordsListed() bool {
	switch {
	case len(r.Pending) == 0:
		return true
	case len(r.Pending) > 1 || r.Doc == nil:
		return false
	}
	sub, ok := r.Doc.ListedSubcommand(r.Pending[0])
	return ok && !sub.Inferred
}

// SubcommandPositionOpen reports whether a subcommand word could be
// typed next: the target's own words end after its options, with no
// operand, separator or unclassified word in the way.
func (r Resolved) SubcommandPositionOpen() bool {
	for i := r.Target + 1; i < len(r.Roles); i++ {
		switch r.Roles[i].Kind {
		case RoleOperand, RoleUnclassified, RoleSeparator, RoleSubcommand, RoleCommand:
			return false
		case RolePipe:
			return true
		}
	}
	return true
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
