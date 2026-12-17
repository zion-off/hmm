package context

// wrapperRule says how one wrapper command exposes the command it
// wraps. The rule set is data: a later release adds wrappers here
// rather than growing a switch.
type wrapperRule struct {
	// enabled says the search may walk into the wrapped command. A
	// disabled wrapper is a refusal with its own message.
	enabled bool
}

// wrappers is the closed set of commands that wrap another command and
// so can never be the edit target themselves.
var wrappers = map[string]wrapperRule{
	"sudo":    {enabled: true},
	"env":     {},
	"command": {},
}

// IsWrapper reports whether a command name wraps another command and so
// can never be the edit target or a probe target itself.
func IsWrapper(name string) bool {
	_, ok := wrappers[name]
	return ok
}
