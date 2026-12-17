// Package compose turns picker selections into structured arguments for
// one command: the standalone prefix, or the tokens to insert at a
// resolved boundary. It computes a proposal; it never mutates a buffer,
// renders shell text, or switches on command names.
package compose

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"hmm/internal/context"
	"hmm/internal/domain"
)

// ErrorKind classifies why a selection cannot be composed.
type ErrorKind uint8

const (
	ErrConflict ErrorKind = iota
	ErrReadOnly
	ErrValue
	ErrUnsupported
	ErrUneditable
)

// Error explains why a selection cannot be composed. The picker shows
// the message in place instead of dropping the choice silently.
type Error struct {
	Kind    ErrorKind
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(kind ErrorKind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Standalone computes the accepted standalone result for a selection:
// the collected starting path first, then the chosen options in
// selection order. The command name is rendered by the caller. The
// grammar decides which documented spellings may be inserted and how
// their values are validated.
func Standalone(grammar context.Grammar, doc domain.Document, sel domain.Selection) (domain.Insertion, error) {
	args, e := composeArgs(grammar, doc, sel, nil)
	if e != nil {
		return domain.Insertion{}, e
	}
	if sel.Path != "" {
		if strings.HasPrefix(sel.Path, "-") {
			return domain.Insertion{}, fail(ErrValue, "a starting path cannot begin with -")
		}
		if e := validValue(context.ValueLiteral, sel.Path); e != nil {
			return domain.Insertion{}, e
		}
		args = append([]domain.Arg{domain.LiteralArg(sel.Path)}, args...)
	}
	return domain.Insertion{Args: args}, nil
}

// Widget computes the tokens to insert at the resolved boundary.
// Options already present in the line, including aliases and grouped
// members, are omitted; conflicting additions are refused with an
// explanation.
func Widget(res context.Resolved, doc domain.Document, sel domain.Selection) (domain.Insertion, error) {
	if !res.Editable {
		return domain.Insertion{}, fail(ErrUneditable, "%s", res.Reason)
	}
	args, e := composeArgs(res.Grammar, doc, sel, PresentOptionIDs(doc, res.Existing))
	if e != nil {
		return domain.Insertion{}, e
	}
	return domain.Insertion{Args: args}, nil
}

// composeArgs builds one argument per selection, in order. presentIDs
// names the options already in the shell line; a nil map means none.
func composeArgs(grammar context.Grammar, doc domain.Document, sel domain.Selection, presentIDs map[domain.OptionID]bool) ([]domain.Arg, *Error) {
	if sel.Subcommand != "" {
		if sel.Path != "" || len(sel.Items) != 0 {
			return nil, fail(ErrConflict, "select a subcommand separately from options or a starting path")
		}
		if _, ok := doc.ListedSubcommand(sel.Subcommand); !ok {
			return nil, fail(ErrUnsupported, "the selected subcommand is not documented for this command")
		}
		return []domain.Arg{domain.LiteralArg(sel.Subcommand)}, nil
	}
	args := make([]domain.Arg, 0, len(sel.Items))
	chosen := make([]domain.OptionID, 0, len(sel.Items))
	seen := make(map[domain.OptionID]bool, len(sel.Items))
	for _, item := range sel.Items {
		opt, ok := optionByID(doc, item.Option)
		if !ok {
			return nil, fail(ErrUnsupported, "the selected option is not documented for this command")
		}
		if seen[opt.ID] {
			continue // repeatable options are single-use in this version
		}
		if presentIDs[opt.ID] {
			continue // an alias of a flag already in the line: omit it
		}
		if other := conflictsWith(doc, opt, chosen, presentIDs); other != "" {
			return nil, fail(ErrConflict, "%s conflicts with %s; resolve the conflict first", item.Spelling, other)
		}
		arg, e := argFor(grammar, opt, item)
		if e != nil {
			return nil, e
		}
		seen[opt.ID] = true
		chosen = append(chosen, opt.ID)
		args = append(args, arg)
	}
	return args, nil
}

func optionByID(doc domain.Document, id domain.OptionID) (domain.Option, bool) {
	for _, opt := range doc.Options {
		if opt.ID == id {
			return opt, true
		}
	}
	return domain.Option{}, false
}

// PresentOptionIDs maps the flags already in the line, including the
// members of grouped clusters, to their document options. Composition
// omits options it returns; the picker locks them in the list.
func PresentOptionIDs(doc domain.Document, present []context.Present) map[domain.OptionID]bool {
	ids := make(map[domain.OptionID]bool)
	for _, p := range present {
		spelling := []string{p.Spelling}
		spelling = append(spelling, p.Group...)
		for _, s := range spelling {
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

// conflictsWith returns the spelling of the first option that the given
// option conflicts with, among the already chosen ones and the options
// present in the line. Conflicts are declared in both directions by
// the catalog.
func conflictsWith(doc domain.Document, opt domain.Option, chosen []domain.OptionID, presentIDs map[domain.OptionID]bool) string {
	for _, cs := range opt.Enhancement.Conflicts {
		if other, ok := optionBySpelling(doc, cs); ok {
			for _, id := range chosen {
				if id == other.ID {
					return cs
				}
			}
			if presentIDs[other.ID] {
				return cs
			}
		}
	}
	return ""
}

func optionBySpelling(doc domain.Document, spelling string) (domain.Option, bool) {
	for i := range doc.Options {
		if _, ok := doc.Options[i].FindSpelling(spelling); ok {
			return doc.Options[i], true
		}
	}
	return domain.Option{}, false
}

// Refusal explains why a documented spelling of an option cannot be
// added to a selection, or returns "" when it can. The picker shows the
// same reason in its list that composition reports on acceptance: one
// rule, stated once. Options scoped to a subcommand are refused because
// composition places every option after the command name, where the
// subcommand they require would be missing.
func Refusal(opt domain.Option, sp domain.Spelling) string {
	if opt.ID.Scope != "" {
		return "belongs to the " + opt.ID.Scope + " subcommand, which cannot be composed yet"
	}
	switch sp.ReadOnly {
	case domain.ReadOnlyConflict:
		return "declared more than once with different values"
	case domain.ReadOnlyPlaceholder:
		return "stands for a family of options, not one flag"
	case domain.ReadOnlyMultiWord:
		return "takes more than one value word"
	}
	switch sp.Arity {
	case domain.ArityUnknown:
		return "the source does not say whether it takes a value"
	case domain.ArityOptional:
		return "optional values can be inspected but not added"
	}
	return ""
}

// argFor builds one argument for a selection item, honouring the
// grammar's insertion eligibility, the declared arity and join style of
// the chosen spelling, and the grammar's value validation.
func argFor(grammar context.Grammar, opt domain.Option, item domain.SelectionItem) (domain.Arg, *Error) {
	sp, ok := opt.FindSpelling(item.Spelling)
	if !ok {
		return domain.Arg{}, fail(ErrUnsupported, "%s is not a declared spelling of the selected option", item.Spelling)
	}
	if reason := Refusal(opt, sp); reason != "" {
		return domain.Arg{}, fail(ErrReadOnly, "%s %s; inspect it with Ctrl+D instead", sp.Text, reason)
	}
	if !grammar.Insertable(sp.Text) {
		return domain.Arg{}, fail(ErrReadOnly, "%s is searchable but not insertable for this command; inspect it with Ctrl+D instead", sp.Text)
	}
	switch sp.Arity {
	case domain.ArityNone:
		return domain.OptionArg(sp.Text, domain.JoinNone, ""), nil
	case domain.ArityRequired:
		if e := validValue(grammar.ValueKindFor(sp.Text), item.Value); e != nil {
			return domain.Arg{}, e
		}
		return domain.OptionArg(sp.Text, sp.Join, item.Value), nil
	default:
		return domain.Arg{}, fail(ErrUnsupported, "%s %s; inspect it with Ctrl+D instead", sp.Text, Refusal(opt, sp))
	}
}

// validValue enforces what a confirmed custom value may contain: not
// empty, valid UTF-8, no control characters (which also rules out line
// breaks), and, for signed day counts, an optionally signed integer.
func validValue(kind context.ValueKind, v string) *Error {
	if v == "" {
		return fail(ErrValue, "a value is required")
	}
	if !utf8.ValidString(v) {
		return fail(ErrValue, "values must be valid UTF-8 text")
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return fail(ErrValue, "values cannot contain control characters")
		}
	}
	if kind == context.ValueSignedDays && !signedDays.MatchString(v) {
		return fail(ErrValue, "a day count is an optionally signed whole number of days, such as -7, 7 or +7")
	}
	return nil
}

// signedDays matches an optionally signed integer: a count of complete
// 24-hour periods.
var signedDays = regexp.MustCompile(`^[+-]?[0-9]+$`)
