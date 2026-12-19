package domain

// Arity states what an option spelling requires of a value. Unknown is
// distinct from none: an unresolved requirement never silently becomes
// "takes no argument".
type Arity uint8

const (
	ArityUnknown Arity = iota
	ArityNone
	ArityRequired
	ArityOptional
)

// Join states how a value attaches to its spelling. None is the zero
// value: a spelling that takes no value, or whose requirement is
// unknown, has no join style at all.
type Join uint8

const (
	JoinNone     Join = iota // no value, or unknown requirements
	JoinSeparate             // -e PATTERN
	JoinAttached             // -I<DIR>
	JoinEquals               // --output=FILE
)

// Spelling is one declared form of an option, such as -i, together with
// what that form requires of a value.
type Spelling struct {
	Text     string
	Arity    Arity
	Join     Join
	ReadOnly ReadOnlyReason // why the spelling can be inspected but not selected
	// Choices are the values the manual lists for the argument, as in
	// --empty={drop,keep,ask}. They are suggestions in declaration order;
	// empty when the declaration names none.
	Choices []string
}

// ReadOnlyReason is why the source makes a spelling inspectable but not
// selectable. A spelling whose value requirement is unknown is blocked by
// its Arity instead.
type ReadOnlyReason uint8

const (
	NotReadOnly ReadOnlyReason = iota
	// ReadOnlyConflict marks a spelling declared more than once with
	// different value requirements.
	ReadOnlyConflict
	// ReadOnlyPlaceholder marks a spelling such as -NUM that stands for
	// a family of options rather than one literal flag.
	ReadOnlyPlaceholder
	// ReadOnlyMultiWord marks a spelling documented with more than one
	// value word, which can't be entered as a single value.
	ReadOnlyMultiWord
)

// IsReadOnly reports whether the source makes s inspectable only.
func (s Spelling) IsReadOnly() bool {
	return s.ReadOnly != NotReadOnly
}

// SameForm reports whether s and other declare the same spelling with the
// same value requirement. Documented choices are not part of the form.
func (s Spelling) SameForm(other Spelling) bool {
	return s.Text == other.Text && s.Arity == other.Arity && s.Join == other.Join && s.ReadOnly == other.ReadOnly
}

// Consistent reports whether the join style fits the arity. A spelling
// that takes no value, or whose requirement is unknown, has no join
// style; one that takes a required or optional value has exactly one.
func (s Spelling) Consistent() bool {
	switch s.Arity {
	case ArityNone, ArityUnknown:
		return s.Join == JoinNone
	case ArityRequired, ArityOptional:
		return s.Join == JoinSeparate || s.Join == JoinAttached || s.Join == JoinEquals
	}
	return false
}

// OptionID is the stable identity of an option within one document
// snapshot: its scope and the first spelling declared for it. Identities
// are not stable across manual versions and must never be persisted as
// row indexes.
type OptionID struct {
	Scope    string // subcommand scope; empty for the command root
	Spelling string // first declared spelling; equals Spellings[0].Text
}

// Preset is a labeled value offered during value entry.
type Preset struct {
	Value string
	Label string
}

// Enhancement is curated metadata layered onto a documented option after
// acquisition. Source evidence lives in the surrounding Option; this
// metadata never overrides it.
type Enhancement struct {
	Keywords  []string
	Common    bool
	Example   string
	Warnings  []string
	Conflicts []string // spellings; conflicts apply in both directions
	Presets   []Preset
}

// Option is one documented option of a command, with every declared
// spelling in declaration order.
type Option struct {
	ID          OptionID
	Spellings   []Spelling
	Description string
	Excerpt     Span // where the option is described in the document text
	Enhancement Enhancement
}

// Suggestions are the values offered while a value is entered for the
// spelling. Curated presets replace the documented choices, because they
// carry labels and the curator chose them for this option.
func (o Option) Suggestions(spelling string) []Preset {
	if len(o.Enhancement.Presets) > 0 {
		return o.Enhancement.Presets
	}
	sp, _ := o.FindSpelling(spelling)
	out := make([]Preset, 0, len(sp.Choices))
	for _, c := range sp.Choices {
		out = append(out, Preset{Value: c})
	}
	return out
}

// FindSpelling returns the declared spelling whose text matches exactly.
func (o Option) FindSpelling(text string) (Spelling, bool) {
	for _, s := range o.Spellings {
		if s.Text == text {
			return s, true
		}
	}
	return Spelling{}, false
}
