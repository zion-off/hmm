package domain

import "regexp"

// commandName is the shared rule for the command names hmm accepts: a
// simple program name, never a path or a shell fragment.
var commandName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

// ValidCommandName reports whether s is an acceptable command name. Every
// edge that turns external text into a command name applies this rule
// before using it.
func ValidCommandName(s string) bool {
	return commandName.MatchString(s)
}
