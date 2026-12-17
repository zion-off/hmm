package domain

// SelectionItem records one accepted option: which option it is, which
// spelling was chosen for it, and the confirmed literal value when the
// spelling needs one.
type SelectionItem struct {
	Option   OptionID
	Spelling string
	Value    string
}

// Selection is the ordered outcome of a picker session. Command names the
// target. A subcommand selection stands alone, without items or a path.
// Path is the starting path collected for a standalone find
// session; it is empty for every other command. Items appear in selection
// order.
type Selection struct {
	Command    string
	Subcommand string
	Path       string
	Items      []SelectionItem
}

// Arg is one composed argument, kept structured until the final
// rendering step. It is either a literal word — a path, a preset, or the
// separate-joined value of an option — or an option spelling with its
// value attached by Join. Build args with LiteralArg or OptionArg.
type Arg struct {
	Word     string // literal word; empty when the arg is an option with an attached value
	Spelling string // option spelling; empty for plain words
	Value    string // the option's literal value; empty when it takes none
	Join     Join   // how Value attaches to Spelling; meaningful only when both are set
}

// LiteralArg returns an arg carrying one literal word.
func LiteralArg(word string) Arg {
	return Arg{Word: word}
}

// OptionArg returns an arg for an option spelling, with its value and
// join style when the spelling takes a value.
func OptionArg(spelling string, join Join, value string) Arg {
	return Arg{Spelling: spelling, Join: join, Value: value}
}

// Insertion is the composer's structured result: the composed arguments in
// order, before any shell quoting. Quoting and spacing happen once, at
// the output boundary.
type Insertion struct {
	Args []Arg
}
