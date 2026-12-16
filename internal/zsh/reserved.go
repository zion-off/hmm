package zsh

// isReservedWord reports whether name is a Zsh reserved word that is also
// a valid command name. Zsh recognizes a reserved word only when it
// appears unquoted in command position, so quoting one there makes Zsh
// read it as a command name instead: 'time' --verbose runs time(1)
// rather than timing a command named --verbose. Declaration words such
// as export and typeset are also builtins, which a quoted name still
// runs ahead of any program. The set is Zsh 5.9's
// ${(k)reswords} without the entries that are not command names (!, [[,
// { and }).
func isReservedWord(name string) bool {
	switch name {
	case "case", "coproc", "declare", "do", "done", "elif", "else", "end",
		"esac", "export", "fi", "float", "for", "foreach", "function", "if",
		"integer", "local", "nocorrect", "readonly", "repeat", "select",
		"then", "time", "typeset", "until", "while":
		return true
	}
	return false
}
