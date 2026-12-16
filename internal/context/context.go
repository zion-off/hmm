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
	Arity      domain.Arity
}

// RoleKind classifies one token's interpretation.
type RoleKind uint8

const (
	RoleCommand RoleKind = iota
	RoleFlag
	RoleFlagValue
	RoleOperand
	RoleSeparator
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
	Grouping bool // the grammar supports grouped short flags
	Editable bool
	Reason   string // why editing is refused; empty when editable
	Boundary int    // byte offset where an insertion may land; valid when Editable
	Existing []Present
	Roles    []Role // one per token
}

// ExtractCommand returns the literal command name of a line that is a
// simple command with a literal, unquoted name. It applies the same
// subset rules as Resolve but reads none of the rest of the line.
func ExtractCommand(line domain.Line) (string, Rejection) {
	words, r := parseSimple(line.Text)
	if !r.OK() {
		return "", r
	}
	return commandOf(words)
}

func commandOf(words []word) (string, Rejection) {
	first := words[0]
	if first.quoted {
		return "", reject(RejectNotSimple, "the command name must be an unquoted literal")
	}
	if !domain.ValidCommandName(first.text) {
		return "", reject(RejectNotSimple, "the command name must be a simple program name, not a path or shell fragment")
	}
	if wrappers[first.text] {
		return "", reject(RejectWrapper, "wrapped commands such as "+first.text+" are not supported; edit the inner command instead")
	}
	return first.text, Rejection{}
}

// wrappers are the command names hmm refuses to treat as the target
// command because they wrap another command.
var wrappers = map[string]bool{
	"sudo":    true,
	"env":     true,
	"command": true,
}
