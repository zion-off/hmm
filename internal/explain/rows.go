package explain

import (
	"strings"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/viewer"
)

// rowKind is the closed set of things one explanation row can describe.
type rowKind uint8

const (
	rowCommand rowKind = iota
	rowSubcommand
	rowOption
	rowValue
	rowSeparator
	rowOperand
	rowUnknown
	rowUnclassified
)

// Labels for rows whose meaning does not come from the document or the
// grammar.
const (
	commandLabel      = "Command"
	optionLabel       = "Documented option"
	unknownLabel      = "Unknown option"
	separatorLabel    = "End of options"
	pipeLabel         = "Pipe to the next command"
	subcommandLabel   = "Subcommand"
	operandLabel      = "Operand"
	unclassifiedLabel = "Unclassified"
)

// row is one line of the explanation: the literal text it explains, what
// it means, where it sits in the original line, and where the document
// describes it.
type row struct {
	kind     rowKind
	text     string      // literal text, as the shell will pass it
	label    string      // meaning shown beside the text
	span     domain.Span // original bytes in the line
	token    int         // index of the token the row explains
	member   bool        // one member of a split grouped short-flag cluster
	source   viewer.Start
	document *domain.Document
}

// buildRows maps the resolved roles to explanation rows in line order.
// Each value row follows its option. A grouped short-flag cluster becomes
// one row per member exactly when the context package split it.
func buildRows(res linectx.Resolved, doc *domain.Document) []row {
	var rows []row
	for _, role := range res.Roles {
		if role.Token < 0 || role.Token >= len(res.Line.Tokens) {
			continue
		}
		tok := res.Line.Tokens[role.Token]
		base := row{text: tok.Text, span: tok.Span, token: role.Token, source: viewer.FromBeginning(), document: role.Doc}
		switch role.Kind {
		case linectx.RoleCommand:
			base.kind = rowCommand
			base.label = commandPurpose(role.Doc)
			rows = append(rows, base)
		case linectx.RoleSubcommand:
			base.kind = rowSubcommand
			base.label = subcommandLabel
			if role.Label != "" {
				base.label = role.Label
			}
			rows = append(rows, base)
		case linectx.RoleFlag:
			p, ok := presentOf(role)
			if !ok {
				base.kind, base.label = rowUnknown, unknownLabel
				rows = append(rows, base)
				continue
			}
			flags := flagRows(role, tok, role.Token, p)
			for i := range flags {
				flags[i].document = role.Doc
			}
			rows = append(rows, flags...)
		case linectx.RoleFlagValue:
			base.kind = rowValue
			base.label = role.Label
			if p, ok := presentOf(role); ok {
				if opt, found := optionFor(role.Doc, p.ValueOwner()); found {
					base.source = excerptStart(opt)
				}
			}
			rows = append(rows, base)
		case linectx.RoleSeparator:
			base.kind, base.label = rowSeparator, separatorLabel
			rows = append(rows, base)
		case linectx.RolePipe:
			base.kind, base.label = rowSeparator, pipeLabel
			rows = append(rows, base)
		case linectx.RoleOperand:
			base.kind, base.label = rowOperand, role.Label
			if arg := role.Argument; arg != nil {
				base.label = arg.Name + ": " + oneLine(arg.Description)
				if arg.Excerpt.End > arg.Excerpt.Start {
					base.source = viewer.AtExcerpt(arg.Excerpt)
				}
			}
			if base.label == "" {
				base.label = operandLabel
			}
			rows = append(rows, base)
		case linectx.RoleUnclassified:
			base.kind, base.label = rowUnclassified, unclassifiedLabel
			rows = append(rows, base)
		}
	}
	return rows
}

func presentOf(role linectx.Role) (linectx.Present, bool) {
	if role.Present < 0 || role.Present >= len(role.Flags) {
		return linectx.Present{}, false
	}
	return role.Flags[role.Present], true
}

// flagRows explains one flag-shaped token: the members of a cluster the
// context package split, a documented option with any value attached
// inside the same token, or an unknown flag kept whole. The option is
// described by the document of the command it belongs to, named when
// that is not the command being edited.
func flagRows(role linectx.Role, tok domain.Token, index int, p linectx.Present) []row {
	doc := role.Doc
	if len(p.Group) > 0 {
		return groupRows(doc, role, tok, index, p)
	}
	whole := row{kind: rowUnknown, text: tok.Text, label: unknownLabel, span: tok.Span, token: index, source: viewer.FromBeginning()}
	if !p.Documented {
		return []row{whole}
	}
	opt, found := optionFor(doc, p.Spelling)
	if !found {
		return []row{whole}
	}
	start := excerptStart(opt)
	out := []row{{kind: rowOption, text: p.Spelling, label: ownedDescription(role.Owner, optionDescription(opt)), span: p.Span, token: index, source: start}}
	return appendAttachedValue(out, tok, index, p, start)
}

// ownedDescription labels an option with the command it belongs to
// when that is not the one being edited.
func ownedDescription(owner, description string) string {
	if owner == "" {
		return description
	}
	return owner + ": " + description
}

// appendAttachedValue adds the row for a value written inside the
// flag's own token, when there is one.
func appendAttachedValue(rows []row, tok domain.Token, index int, p linectx.Present, source viewer.Start) []row {
	if !p.HasValue || !within(p.ValueSpan, tok.Span) {
		return rows
	}
	return append(rows, row{
		kind:   rowValue,
		text:   p.ValueText,
		label:  linectx.ValueLabel(p),
		span:   p.ValueSpan,
		token:  index,
		source: source,
	})
}

// groupRows explains a split cluster as one row per member, each with
// the member's own span and documentation, followed by the value the
// last member takes inside the same token.
func groupRows(doc *domain.Document, role linectx.Role, tok domain.Token, index int, p linectx.Present) []row {
	out := make([]row, 0, len(p.Group)+1)
	for i, member := range p.Group {
		r := row{
			kind:   rowOption,
			text:   member,
			label:  optionLabel,
			span:   p.MemberSpan(i),
			token:  index,
			member: true,
			source: viewer.FromBeginning(),
		}
		if opt, found := optionFor(doc, member); found {
			r.label, r.source = ownedDescription(role.Owner, optionDescription(opt)), excerptStart(opt)
		}
		out = append(out, r)
	}
	return appendAttachedValue(out, tok, index, p, out[len(out)-1].source)
}

// optionFor returns the documented option declaring the exact spelling.
func optionFor(doc *domain.Document, spelling string) (domain.Option, bool) {
	if doc == nil {
		return domain.Option{}, false
	}
	for _, opt := range doc.Options {
		if _, ok := opt.FindSpelling(spelling); ok {
			return opt, true
		}
	}
	return domain.Option{}, false
}

func excerptStart(opt domain.Option) viewer.Start {
	if opt.Excerpt.Start < opt.Excerpt.End {
		return viewer.AtExcerpt(opt.Excerpt)
	}
	return viewer.FromBeginning()
}

func commandPurpose(doc *domain.Document) string {
	if doc == nil {
		return commandLabel
	}
	if purpose := oneLine(doc.Purpose); purpose != "" {
		return purpose
	}
	return commandLabel
}

func optionDescription(opt domain.Option) string {
	if desc := oneLine(opt.Description); desc != "" {
		return desc
	}
	return optionLabel
}

// oneLine collapses runs of whitespace, including line breaks, so a
// description fits one row.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func within(inner, outer domain.Span) bool {
	return inner.Start >= outer.Start && inner.End <= outer.End && inner.Start < inner.End
}

// initialRow picks the row focused when the view opens. Standalone mode
// starts at the command name. The widget starts at the token under the
// cursor, or the preceding token at a gap or the end of the line. Within
// that token it starts at the row whose span holds the cursor, except
// that a grouped cluster starts at its first member.
func initialRow(rows []row, mode Mode, cursor int, tokens []domain.Token) int {
	if mode != ModeWidget {
		return 0
	}
	token := focusToken(tokens, cursor)
	first := -1
	for i, r := range rows {
		if r.token != token {
			continue
		}
		if first < 0 {
			first = i
		}
		if r.member {
			return first
		}
		if r.span.Start <= cursor && cursor < r.span.End {
			return i
		}
	}
	return max(first, 0)
}

// focusToken returns the index of the token under the cursor, or of the
// last token ending at or before it, or -1 when the cursor precedes every
// token.
func focusToken(tokens []domain.Token, cursor int) int {
	focus := -1
	for i, tok := range tokens {
		if tok.Span.Start <= cursor && cursor < tok.Span.End {
			return i
		}
		if tok.Span.End <= cursor {
			focus = i
		}
	}
	return focus
}
