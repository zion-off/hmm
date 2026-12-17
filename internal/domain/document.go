package domain

import "strings"

// Document is the normalized snapshot for one command: sanitized text,
// provenance, and the options parsed from that text in source order.
// Excerpt spans refer to Text.
type Document struct {
	Command  string
	Source   SourceKind
	Label    string   // human-readable source label, such as "grep(1)"
	Text     string   // sanitized text
	Purpose  string   // optional one-line purpose
	Synopsis string   // optional usage synopsis
	Examples []string // display-only examples from enhancements
	Options  []Option
	// Subcommands are the commands this manual lists in its commands
	// section, in the order it lists them, each with its description.
	Subcommands []Subcommand
}

// Subcommand is one command a manual lists in its commands section.
type Subcommand struct {
	Name        string
	Description string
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
