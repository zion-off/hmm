package domain

import (
	"strings"
	"unicode"
)

// Document is the normalized snapshot for one command: sanitized text,
// provenance, and the options parsed from that text in source order.
// Excerpt spans refer to Text.
type Document struct {
	Command   string
	Source    SourceKind
	Label     string   // human-readable source label, such as "grep(1)"
	Text      string   // sanitized text
	Purpose   string   // optional one-line purpose
	Synopsis  string   // optional usage synopsis
	Examples  []string // display-only examples from enhancements
	Options   []Option
	Arguments []Argument
	// Subcommands includes suggestions inferred from usage when there
	// is no explicit command list.
	Subcommands []Subcommand
}

// Argument describes a positional placeholder, never a value to insert.
type Argument struct {
	Name        string
	Description string
	Excerpt     Span
}

// HasEntries reports whether there is anything to inspect outside the source viewer.
func (d Document) HasEntries() bool {
	return len(d.Options) > 0 || len(d.Arguments) > 0 || len(d.Subcommands) > 0
}

// ArgumentName recognizes a single positional slot in a usage form.
func ArgumentName(word string) string {
	name := strings.Trim(strings.TrimSuffix(strings.Trim(word, "[]"), "..."), "[]")
	inner := name
	if strings.HasPrefix(name, "<") && strings.HasSuffix(name, ">") {
		inner = name[1 : len(name)-1]
	} else if name != strings.ToUpper(name) {
		return ""
	}
	switch strings.ToLower(inner) {
	case "option", "options", "flags", "command", "subcommand", "cmd":
		return ""
	}
	if inner == "" || !ValidCommandName(inner) || !unicode.IsLetter(rune(inner[0])) {
		return ""
	}
	return name
}

// Subcommand is a candidate for the picker.
type Subcommand struct {
	Name        string
	Description string
	Inferred    bool // a usage hint, not evidence for an automatic probe
	Section     Span // inline manual section starting with its usage, if present
	Synopsis    string
}

// ListedSubcommand returns the command named name from the document's
// list of commands.
func (d Document) ListedSubcommand(name string) (Subcommand, bool) {
	for _, s := range d.Subcommands {
		if s.Name == name {
			return s, true
		}
	}
	return Subcommand{}, false
}

// NamesCommand reports whether the document names one command, with a
// subcommand chain, exactly: a usage line or the purpose begins with
// the full command and continues with the end of the line, a space or
// a bracket. It is the one rule that decides whether help names the
// command it documents.
func (d Document) NamesCommand(command string, words []string) bool {
	full := strings.Join(append([]string{command}, words...), " ")
	lines := strings.Split(d.Synopsis, "\n")
	if d.Purpose != "" {
		lines = append(lines, d.Purpose)
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, full) {
			continue
		}
		rest := line[len(full):]
		if rest == "" || rest[0] == ' ' || rest[0] == '[' {
			return true
		}
	}
	return false
}

// MayTakeSubcommand reports whether the document leaves room for a
// subcommand: it lists commands, shows no synopsis to judge by, or its
// synopsis has a slot for one, either a placeholder naming a command
// (COMMAND, <command-name>, cmd) or alternatives in braces such as
// {start,stop}. A document whose synopsis shows only options and
// operands, such as "up [options] [service...]", takes operands, and a
// plain word after it is one.
func (d Document) MayTakeSubcommand() bool {
	if len(d.Subcommands) > 0 || strings.TrimSpace(d.Synopsis) == "" {
		return true
	}
	if strings.Contains(d.Synopsis, "{") {
		return true
	}
	words := strings.FieldsFunc(strings.ToLower(d.Synopsis), func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	for _, w := range words {
		if strings.Contains(w, "command") || w == "cmd" || w == "action" || w == "verb" {
			return true
		}
	}
	return false
}
