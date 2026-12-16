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
// target. Path is the starting path collected for a standalone find
// session; it is empty for every other command. Items appear in selection
// order.
type Selection struct {
	Command string
	Path    string
	Items   []SelectionItem
}

// Insertion is the composer's structured result: literal argument tokens
// in order, before any shell quoting. Quoting and spacing happen once, at
// the output boundary.
type Insertion struct {
	Tokens []string
}
