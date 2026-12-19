package discovery

import (
	"regexp"
	"slices"
	"strings"

	"hmm/internal/domain"
)

// ParserVersion identifies the parser's output. It is part of every cache
// identity; bump it whenever parsing results can change.
const ParserVersion = 12

// parsed is everything the parser extracts from sanitized text.
type parsed struct {
	purpose     string
	synopsis    string
	options     []domain.Option
	arguments   []domain.Argument
	subcommands []domain.Subcommand
}

// textLine is one line of sanitized text with its byte location.
type textLine struct {
	start  int    // offset of the first byte of the line
	end    int    // offset just past the last byte, excluding '\n'
	indent int    // leading spaces
	body   string // the line without its indentation
}

func (l textLine) blank() bool { return l.body == "" }

func splitLines(text string) []textLine {
	var out []textLine
	for start := 0; start <= len(text); {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		raw := text[start:end]
		body := strings.TrimLeft(raw, " ")
		out = append(out, textLine{start: start, end: end, indent: len(raw) - len(body), body: body})
		start = end + 1
	}
	return out
}

// sectionKind is the closed set of section roles the parser distinguishes.
type sectionKind uint8

const (
	sectionOther     sectionKind = iota
	sectionName                  // man NAME: the purpose
	sectionSynopsis              // man SYNOPSIS: never declarations
	sectionUsage                 // help "Usage:" line and "or:" lines
	sectionExamples              // example commands, never declarations
	sectionReference             // standards, history, bugs: mentions, not declarations
	sectionCommands              // subcommand list; nested options are scoped
	sectionArguments             // positional argument definitions
)

// optionsForHeading matches headings that name the subcommand their
// options belong to, such as "Options for build:".
var optionsForHeading = regexp.MustCompile("^(?i:options\\s+for\\s+(?:the\\s+)?)[`'\"]?([a-z0-9][a-z0-9_.+-]*)[`'\"]?(?i:\\s+(?:sub)?command)?:?$")

// isReferenceSection reports manual sections that mention options
// without declaring them; flag-like lines there are not declarations.
func isReferenceSection(title string) bool {
	switch title {
	case "standards", "standards conformance", "conforming to", "history",
		"bugs", "reporting bugs", "see also", "exit status", "return value",
		"environment", "files", "author", "authors", "copyright",
		"compatibility", "caveats":
		return true
	}
	return false
}

// pageTitle matches a manual page title such as GREP(1) or git-log(1).
var pageTitle = regexp.MustCompile(`^[A-Za-z0-9_.+-]+\([0-9][A-Za-z0-9]*\)$`)

// isPageFurniture reports a rendered manual's running header or footer:
// a line ending with the page title, either alone or after a wide gap.
func isPageFurniture(ln textLine) bool {
	fields := strings.Fields(ln.body)
	if len(fields) == 0 || !pageTitle.MatchString(fields[len(fields)-1]) {
		return false
	}
	return len(fields) == 1 || strings.Contains(ln.body, "   ")
}

const commandWordPattern = `[a-z][a-z0-9_-]*`

var subcommandEntry = regexp.MustCompile(`^` + commandWordPattern + `$`)

// pageRef matches a page reference in a commands section, such as
// git-add(1): a hyphenated name followed by manual section 1. Other
// sections, like git(1)'s interface pages, are not subcommands.
var pageRef = regexp.MustCompile(`^([a-z][a-z0-9_-]*-[a-z0-9_-]+)\(1[A-Za-z0-9]*\)$`)

// gnuShortArgs is the GNU convention sentence stating that a long
// option's argument applies to its short alias as well.
const gnuShortArgs = "mandatory for short options too"

// parser holds the state of one parse over sanitized text.
type parser struct {
	text   string
	lines  []textLine
	gnu    bool // the text states the GNU short-argument convention
	tagCol int  // usual description column of tagged entries; -1 if none

	section      sectionKind
	headingScope string // scope from an "Options for X" heading
	usageForm    bool   // a usage line was read; one bare Usage: heading takes its form from the line below
	descCol      int    // description column the commands section's entries share; -1 until seen

	// Commands-section state.
	entryIndent int // indent of subcommand entries; -1 until seen
	entrySeen   bool
	path        []string // the command path the first usage form spells
	pathSet     bool
	subScope    string
	subIndent   int

	purpose     string
	nameLines   []string
	synopsis    []string
	subcommands []domain.Subcommand

	options  []domain.Option
	byText   map[spellingKey]spellingRef
	accepted []bool // lines recognized as option entries or command rows
}

type spellingKey struct{ scope, text string }

type spellingRef struct{ option, spelling int }

// parse extracts purpose, synopsis and option declarations from
// sanitized text. It performs no I/O. Text with no recognizable
// declarations yields no options, never an error.
func parse(text string) parsed {
	p := &parser{
		text:        text,
		lines:       splitLines(text),
		gnu:         strings.Contains(strings.ToLower(strings.Join(strings.Fields(text), " ")), gnuShortArgs),
		entryIndent: -1,
		byText:      map[spellingKey]spellingRef{},
	}
	p.accepted = make([]bool, len(p.lines))
	p.tagCol = p.descriptionColumn()
	p.run()
	if len(p.subcommands) == 0 && len(p.synopsis) == 1 {
		p.subcommands = usageCommands(p.synopsis[0], text)
	}
	synopsis := strings.Join(p.synopsis, "\n")
	return parsed{
		purpose:     p.purposeText(),
		synopsis:    synopsis,
		arguments:   documentedArguments(synopsis, p.lines, p.options),
		options:     p.options,
		subcommands: p.subcommands,
	}
}

func (p *parser) run() {
	for i := 0; i < len(p.lines); {
		ln := p.lines[i]
		// A lone page title is page furniture everywhere except a
		// commands section, where it is how git(1) lists a command.
		if ln.blank() || isPageFurniture(ln) && p.section != sectionCommands {
			i++
			continue
		}
		if p.declarationsAllowed(ln) {
			d, ok := parseDeclLine(ln.body)
			if ok && (d.needsBody || p.prosePrecedes(i, d) || p.proseFollows(i, d)) {
				// the one-line form did not hold up: plain argument
				// words may have eaten the description, or prose
				// follows. A tag with its description on the lines
				// below may still be a declaration.
				if d2, ok2 := p.taggedDecl(i); ok2 {
					d, ok = d2, true
				}
			}
			if !ok {
				d, ok = p.taggedDecl(i)
			}
			if ok && !p.prosePrecedes(i, d) && !p.proseFollows(i, d) {
				i = p.entry(i, d)
				continue
			}
		}
		p.context(i, ln)
		i++
	}
}

func (p *parser) declarationsAllowed(ln textLine) bool {
	switch p.section {
	case sectionName, sectionSynopsis, sectionExamples, sectionReference:
		return false
	}
	return true
}

// prosePrecedes rejects a flag-like line that directly continues a list
// or paragraph at the same indentation, such as "-n  for less than n"
// after "+n  for greater than n". Option lists start after a heading,
// an introduction ending with a colon, a blank line or a shallower line.
func (p *parser) prosePrecedes(i int, d declLine) bool {
	k := i - 1
	for k >= 0 && p.lines[k].blank() {
		k--
	}
	if k < 0 {
		return false
	}
	prev := p.lines[k]
	if prev.indent != p.lines[i].indent || p.accepted[k] || strings.HasSuffix(prev.body, ":") {
		// An introduction such as "Options:" may sit right above a list.
		return false
	}
	if k == i-1 {
		return true
	}
	// Across blank lines, only a row of another term list continues:
	// "+n     for greater than n," then "-n     for less than n,".
	// A group of aliases starts its own entry even after a non-flag tag.
	if len(d.items) != 1 || !isListRow(prev.body) {
		return false
	}
	// An indented continuation of an inline description is still prose.
	// Only a bare tag can start a separate description here.
	if d.desc == "" {
		if body := p.entryDescription(i, p.lines[i]); body != "" {
			_, isDecl := parseDeclLine(body)
			return isDecl
		}
	}
	return true
}

// isListRow reports a "term  text" row: a first word followed by a gap of
// two or more spaces.
func isListRow(body string) bool {
	term, _, _ := strings.Cut(body, " ")
	return strings.HasPrefix(body[len(term):], "  ")
}

// descriptionColumn finds the column where descriptions usually start
// below a declaration that stands alone on its line. Manual pages indent
// every tagged paragraph's description to the same column.
func (p *parser) descriptionColumn() int {
	counts := map[int]int{}
	best, bestCount := -1, 0
	for i := 0; i+1 < len(p.lines); i++ {
		ln, next := p.lines[i], p.lines[i+1]
		if next.blank() || next.indent <= ln.indent {
			continue
		}
		d, ok := parseDeclLine(ln.body)
		if !ok || d.desc != "" {
			continue
		}
		if _, nextDecl := parseDeclLine(next.body); nextDecl {
			continue
		}
		counts[next.indent]++
		if c := counts[next.indent]; c > bestCount || c == bestCount && next.indent < best {
			best, bestCount = next.indent, c
		}
	}
	return best
}

// taggedDecl recognizes a short tag followed by one space and its
// description, as manual pages lay out a tag narrower than the
// description indentation: "--help Output a usage message". The text must
// start exactly at the description column, taken from the next line when
// it continues the description or from the document's usual column.
func (p *parser) taggedDecl(i int) (declLine, bool) {
	ln := p.lines[i]
	tok, rest, found := strings.Cut(ln.body, " ")
	if !found || rest == "" || rest[0] == ' ' {
		return declLine{}, false
	}
	item, ok := parseSpellingToken(tok)
	if !ok {
		return declLine{}, false
	}
	col := ln.indent + len(tok) + 1
	aligned := col == p.tagCol
	if i+1 < len(p.lines) {
		if next := p.lines[i+1]; !next.blank() && next.indent > ln.indent {
			aligned = next.indent == col
		}
	}
	if !aligned {
		return declLine{}, false
	}
	return declLine{items: []declItem{item}, desc: rest, descCol: len(tok) + 1}, true
}

// proseFollows rejects a declaration without a same-line description
// when the very next line continues at the same indentation as ordinary
// text: that is a paragraph that happens to start with a flag. A line
// that needs a description body must be followed by a deeper line.
func (p *parser) proseFollows(i int, d declLine) bool {
	if d.desc != "" {
		return false
	}
	if i+1 >= len(p.lines) {
		return d.needsBody
	}
	next := p.lines[i+1]
	if d.needsBody {
		return next.blank() || next.indent <= p.lines[i].indent
	}
	if next.blank() || next.indent != p.lines[i].indent {
		return false
	}
	_, isDecl := parseDeclLine(next.body)
	return !isDecl
}

// context updates section and scope state from a non-declaration line.
// i is the line's index, for the one-line lookahead entry descriptions
// need.
func (p *parser) context(i int, ln textLine) {
	if m := optionsForHeading.FindStringSubmatch(strings.TrimSpace(ln.body)); m != nil {
		p.headingScope = m[1]
		p.subScope = ""
		if ln.indent == 0 {
			p.section = sectionOther
		}
		return
	}
	if ln.indent == 0 {
		p.heading(ln.body)
		return
	}
	switch p.section {
	case sectionName:
		p.nameLines = append(p.nameLines, ln.body)
	case sectionSynopsis:
		p.synopsisLine(ln)
	case sectionUsage:
		if rest, ok := cutPrefixFold(ln.body, "or:"); ok {
			p.synopsis = append(p.synopsis, strings.TrimSpace(rest))
			p.usageForm = true
			break
		}
		if !p.usageForm || p.startsWithPath(ln.body) {
			// An indented usage block can list multiple forms without "or:".
			p.synopsis = append(p.synopsis, collapseSpaces(ln.body))
			p.usageForm = true
		}
	case sectionCommands:
		p.commandsLine(i, ln)
	}
}

// heading handles a line at column zero: a section title in a manual, a
// group title in help output, or prose that ends the previous block.
func (p *parser) heading(body string) {
	p.headingScope = ""
	p.subScope = ""
	p.entryIndent = -1
	p.entrySeen = false
	p.descCol = -1
	if rest, ok := cutPrefixFold(body, "usage:"); ok {
		p.section = sectionUsage
		p.usageForm = false
		if s := strings.TrimSpace(rest); s != "" {
			p.synopsis = append(p.synopsis, s)
			p.usageForm = true
		}
		return
	}
	if p.section == sectionUsage && p.purpose == "" && strings.HasSuffix(body, ".") {
		// The sentence after a help usage line states the purpose.
		p.purpose = body
		p.section = sectionOther
		return
	}
	title := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(body), ":"))
	title = strings.TrimSuffix(title, ".")
	switch {
	case title == "name":
		p.section = sectionName
	case title == "synopsis" || title == "usage":
		p.section = sectionSynopsis
	case title == "examples" || title == "example":
		p.section = sectionExamples
	case argumentHeading(title):
		p.section = sectionArguments
	case isReferenceSection(title):
		p.section = sectionReference
	case strings.Contains(title, "option"):
		// An options heading wins over a mention of commands in it,
		// as in "COMMAND LINE OPTIONS" or "OPTIONS FOR ALL COMMANDS".
		p.section = sectionOther
	case strings.Contains(title, "command"):
		p.section = sectionCommands
	case p.section == sectionCommands && !strings.HasSuffix(body, ":") && body != strings.ToUpper(body):
		// A column-zero line inside a commands section that names no
		// other section is a group heading, the way git --help groups
		// its commands under prose lines: the section continues. A
		// heading that ends in a colon, like cobra's "Flags:", names
		// a section instead.
	default:
		p.section = sectionOther
	}
}

func (ln textLine) continuesSynopsis(indent int) bool {
	return indent >= 0 && !ln.blank() && ln.indent > indent
}

// synopsisLine joins wrapped synopsis forms: a line at the first form's
// indentation starts a new form; deeper lines continue it.
func (p *parser) synopsisLine(ln textLine) {
	if len(p.synopsis) == 0 || !ln.continuesSynopsis(p.entryIndent) {
		if p.entryIndent < 0 {
			p.entryIndent = ln.indent
		}
		p.synopsis = append(p.synopsis, collapseSpaces(ln.body))
		return
	}
	last := len(p.synopsis) - 1
	p.synopsis[last] += " " + collapseSpaces(ln.body)
}

// commandsLine records the subcommands a commands section lists and
// tracks which one the following nested options belong to. An entry is
// a name with its description after a wide gap, a name with a usage in
// brackets before the description, a plugin name ending in *, or a page
// reference such as git-add(1) with its description on the next line.
// A word at the entry indentation that is none of these ends the
// previous subcommand's scope.
func (p *parser) commandsLine(i int, ln textLine) {
	if p.entryIndent < 0 {
		p.entryIndent = ln.indent
	}
	sub, section := p.commandSection(i, ln)
	if ln.indent > p.entryIndent && !section {
		// A sub-heading above the first entry, as man indents its own,
		// set the indentation too shallow.
		if p.entrySeen {
			return
		}
		if _, _, ok := p.pathEntry(i, ln); !ok {
			return
		}
		p.entryIndent = ln.indent
	}
	if !section {
		name, desc, ok := p.commandEntry(i, ln)
		if ok {
			sub = domain.Subcommand{Name: name, Description: desc}
		}
	}
	if sub.Name == "" {
		// A name-shaped word without a description still scopes the
		// options nested under it, the way bash lays out its
		// builtins: not a listed command, but a command's own
		// options.
		if word, _, _ := strings.Cut(ln.body, " "); subcommandEntry.MatchString(word) && !p.startsWithPath(ln.body) {
			p.subScope, p.subIndent = word, ln.indent
			return
		}
		p.subScope = ""
		return
	}
	p.entrySeen = true
	p.accepted[i] = true
	p.subScope, p.subIndent = sub.Name, ln.indent
	p.recordSubcommand(sub)
}

// A summary table may precede the detailed sections in a different order.
func (p *parser) recordSubcommand(sub domain.Subcommand) {
	for i := range p.subcommands {
		existing := &p.subcommands[i]
		if existing.Name != sub.Name {
			continue
		}
		if existing.Section.End == 0 {
			existing.Section, existing.Synopsis = sub.Section, sub.Synopsis
		}
		if existing.Description == "" {
			existing.Description = sub.Description
		}
		return
	}
	p.subcommands = append(p.subcommands, sub)
}

// commandEntry reads one commands-section entry: the subcommand's name
// and its description. An entry is a page reference, whose description
// sits on the line below, or a name with its description after a wide
// gap, past an optional usage in brackets; a plugin's name ends in *.
// A word without a description is prose, not a listed command.
func (p *parser) commandEntry(i int, ln textLine) (name, desc string, ok bool) {
	if ref, isRef := pageRefName(ln.body); isRef {
		return ref, p.entryDescription(i, ln), true
	}
	if name, desc, ok := p.pathEntry(i, ln); ok {
		return name, desc, true
	}
	if p.startsWithPath(ln.body) {
		return "", "", false
	}
	head, tail, at, gap := cutWideGap(ln.body)
	// Justified prose carries more wide gaps inside its description;
	// a listed entry's description never does, and it sits at the
	// column the section's entries share, which prose wanders through.
	if !gap || tail == "" || strings.Contains(tail, "  ") {
		return "", "", false
	}
	// An entry's description sits at the column the section's entries
	// share, give or take the one column a formatter slips when a
	// usage overflows it; justified prose and example tables wander
	// through the whole width instead.
	if col := ln.indent + at; p.descCol < 0 {
		p.descCol = col
	} else if col < p.descCol-1 || col > p.descCol+1 {
		return "", "", false
	}
	// The line above an entry, when one sits at its indentation, is
	// another entry row: a paragraph interleaves gapped lines with
	// ungapped ones.
	if prev := p.entryNeighbour(i, ln); prev != nil && !wideGapped(prev.body) {
		return "", "", false
	}
	word, _, _ := strings.Cut(head, " ")
	word = strings.TrimSuffix(word, "*") // a plugin's name ends in *
	if !subcommandEntry.MatchString(word) {
		return "", "", false
	}
	return word, tail, true
}

// commandPath returns the words the first usage form spells before its
// options and placeholders: the command and the subcommand chain the
// document belongs to, such as [acme remote] for "acme remote
// <command> [options]".
func (p *parser) commandPath() []string {
	if len(p.synopsis) == 0 || p.pathSet {
		return p.path
	}
	for _, w := range strings.Fields(p.synopsis[0]) {
		if !subcommandEntry.MatchString(w) || commandPlaceholder[w] {
			break
		}
		p.path = append(p.path, w)
	}
	p.pathSet = true
	return p.path
}

// startsWithPath reports whether a line begins with the document's own
// command path, as every entry that lists a command by its path does.
func (p *parser) startsWithPath(body string) bool {
	path := p.commandPath()
	words := strings.Fields(body)
	return len(path) > 0 && len(words) >= len(path) && slices.Equal(words[:len(path)], path)
}

var commandPlaceholder = map[string]bool{"command": true, "commands": true, "subcommand": true, "cmd": true}

// pathEntry reads an entry written as the document's own command path
// followed by one command and its usage, with the description on the
// line below: "acme remote init [options]". A second plain word after
// the command makes it a deeper command, which another entry lists.
func (p *parser) pathEntry(i int, ln textLine) (name, desc string, ok bool) {
	path := p.commandPath()
	words := strings.Fields(ln.body)
	if !p.startsWithPath(ln.body) || len(words) <= len(path) || wideGapped(ln.body) {
		return "", "", false
	}
	name = words[len(path)]
	if !subcommandEntry.MatchString(name) {
		return "", "", false
	}
	if len(words) > len(path)+1 && subcommandEntry.MatchString(words[len(path)+1]) {
		return "", "", false
	}
	desc = p.entryDescription(i, ln)
	if desc == "" || strings.HasPrefix(desc, "-") {
		return "", "", false
	}
	return name, desc, true
}

// pageRefName reads a page reference such as git-add(1) or
// git-commit-graph(1): the manual of one subcommand, named after the
// root command. The subcommand is the reference without the root's
// prefix and the section.
func pageRefName(body string) (string, bool) {
	m := pageRef.FindStringSubmatch(body)
	if m == nil {
		return "", false
	}
	_, name, _ := strings.Cut(m[1], "-")
	if !subcommandEntry.MatchString(name) {
		return "", false
	}
	return name, true
}

// entryDescription reads the indented line below a manual entry.
func (p *parser) entryDescription(i int, ln textLine) string {
	if i+1 >= len(p.lines) {
		return ""
	}
	next := p.lines[i+1]
	if next.blank() || next.indent <= ln.indent || isPageFurniture(next) {
		return ""
	}
	body := strings.TrimSpace(next.body)
	if pageRef.MatchString(body) {
		return ""
	}
	return body
}

// entryNeighbour returns the closest non-blank line above line i at
// its indentation, or nil when none sits that close.
func (p *parser) entryNeighbour(i int, ln textLine) *textLine {
	for k := i - 1; k >= 0; k-- {
		if p.lines[k].blank() || isPageFurniture(p.lines[k]) {
			continue
		}
		if p.lines[k].indent == ln.indent {
			return &p.lines[k]
		}
		return nil
	}
	return nil
}

// wideGapped reports whether the line carries a wide gap.
func wideGapped(body string) bool {
	_, _, _, found := cutWideGap(body)
	return found
}

// cutWideGap splits s at the first run of two or more spaces, the
// column where a commands-section entry's description starts. at is
// where the description begins.
func cutWideGap(s string) (head, tail string, at int, found bool) {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == ' ' && s[i+1] == ' ' {
			return strings.TrimRight(s[:i], " "), strings.TrimLeft(s[i:], " "), i + (len(s[i:]) - len(strings.TrimLeft(s[i:], " "))), true
		}
	}
	return s, "", 0, false
}

// scopeAt returns the scope for a declaration at the given indentation.
func (p *parser) scopeAt(indent int) string {
	if p.section == sectionCommands {
		if p.subScope != "" && indent > p.subIndent {
			return p.subScope
		}
		return p.headingScope
	}
	return p.headingScope
}

// entry consumes one option entry starting with the declaration on line
// i: stacked alias lines, then its description, and records the option.
// It returns the index of the first line it did not consume.
func (p *parser) entry(i int, first declLine) int {
	ln := p.lines[i]
	declIndent := ln.indent
	scope := p.scopeAt(declIndent)
	items := append([]declItem(nil), first.items...)
	excerpt := domain.Span{Start: ln.start + ln.indent, End: ln.end}
	var desc description
	descCol := -1
	if first.desc != "" {
		descCol = declIndent + first.descCol
		desc.add(first.desc, false)
	}

	j := i + 1
	// Stacked declarations at the same indentation with no description
	// between them document aliases of one option.
	for descCol < 0 && j < len(p.lines) {
		k := j
		if p.lines[k].blank() && k+1 < len(p.lines) {
			k++ // one blank line may separate stacked forms
		}
		next := p.lines[k]
		if next.blank() || next.indent != declIndent {
			break
		}
		d, ok := parseDeclLine(next.body)
		if !ok {
			break
		}
		j = k
		items = append(items, d.items...)
		excerpt.End = next.end
		if d.desc != "" {
			descCol = declIndent + d.descCol
			desc.add(d.desc, false)
		}
		j++
	}

	consumed := j
	pendingBlank := false
	for ; j < len(p.lines); j++ {
		next := p.lines[j]
		if next.blank() {
			pendingBlank = true
			continue
		}
		if isPageFurniture(next) {
			break
		}
		_, isDecl := parseDeclLine(next.body)
		switch {
		case descCol < 0:
			// First line after a bare declaration: a deeper line that is
			// not itself a declaration starts the description.
			if next.indent <= declIndent || isDecl {
				return p.finish(scope, items, desc, excerpt, consumed)
			}
			descCol = next.indent
		case next.indent >= descCol:
			// Continuation at the description column, even when it
			// begins with a flag.
		case next.indent > declIndent && !isDecl && !pendingBlank:
			// A hanging wrap shallower than the description column.
		default:
			return p.finish(scope, items, desc, excerpt, consumed)
		}
		desc.add(next.body, pendingBlank)
		pendingBlank = false
		excerpt.End = next.end
		consumed = j + 1
	}
	return p.finish(scope, items, desc, excerpt, consumed)
}

func (p *parser) finish(scope string, items []declItem, desc description, excerpt domain.Span, next int) int {
	for k := excerptFirstLine(p.lines, excerpt.Start); k < next; k++ {
		p.accepted[k] = true
	}
	p.record(scope, p.resolveGroup(items), desc.String(), excerpt)
	return next
}

// excerptFirstLine returns the index of the line containing offset.
func excerptFirstLine(lines []textLine, offset int) int {
	for k, l := range lines {
		if offset <= l.end {
			return k
		}
	}
	return len(lines)
}

// resolveGroup decides each spelling's arity from the whole declaration
// group. When no spelling shows an argument, all take none. When some do,
// a bare spelling inherits a required argument written once after the
// last spelling, as in "-o, --output <file>", taking it as a separate
// word, which every option parser accepts. Under the documented GNU
// convention a bare short spelling also inherits the long spelling's
// argument, optional ones included. Otherwise its requirement is unknown.
func (p *parser) resolveGroup(items []declItem) []domain.Spelling {
	var longArg *declItem
	anyArg := false
	for k := range items {
		if items[k].arg == argNone {
			continue
		}
		anyArg = true
		if longArg == nil && strings.HasPrefix(items[k].text, "--") {
			longArg = &items[k]
		}
	}
	trailing := trailingRequiredArg(items)
	out := make([]domain.Spelling, 0, len(items))
	for _, it := range items {
		s := spellingFor(it)
		if it.arg == argNone && anyArg {
			s = domain.Spelling{Text: it.text, Arity: domain.ArityUnknown}
			switch {
			case p.gnu && longArg != nil && isShortSpelling(it.text):
				switch longArg.arg {
				case argEquals, argSeparate, argAttached:
					s = domain.Spelling{Text: it.text, Arity: domain.ArityRequired, Join: domain.JoinSeparate, Choices: longArg.choices}
				case argEqualsOptional, argSeparateOptional, argAttachedOptional:
					s = domain.Spelling{Text: it.text, Arity: domain.ArityOptional, Join: domain.JoinAttached}
				}
			case trailing:
				s = domain.Spelling{Text: it.text, Arity: domain.ArityRequired, Join: domain.JoinSeparate, Choices: items[len(items)-1].choices}
			}
		}
		if isPlaceholderSpelling(it.text) {
			s.ReadOnly = domain.ReadOnlyPlaceholder
		}
		out = append(out, s)
	}
	return out
}

// trailingRequiredArg reports a group whose only argument is a required
// one written after its last spelling.
func trailingRequiredArg(items []declItem) bool {
	last := len(items) - 1
	if last < 1 {
		return false
	}
	for _, it := range items[:last] {
		if it.arg != argNone {
			return false
		}
	}
	switch items[last].arg {
	case argSeparate, argEquals, argAttached:
		return true
	}
	return false
}

// isShortSpelling reports a single-dash, single-character spelling.
func isShortSpelling(text string) bool {
	return len(text) == 2 && text[0] == '-' && text[1] != '-'
}

// isPlaceholderSpelling reports spellings such as -NUM that stand for a
// family of options rather than one literal flag.
func isPlaceholderSpelling(text string) bool {
	name := strings.TrimLeft(text, "-")
	if len(text)-len(name) != 1 || len(name) < 2 {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 'A' || name[i] > 'Z' {
			return false
		}
	}
	return true
}

// record adds a declaration group as an option. A group whose first
// spelling was already declared in the scope adds no option; it only
// marks spellings it contradicts read-only. Conflicting declarations of
// the same spelling stay inspectable and are never selectable.
func (p *parser) record(scope string, spellings []domain.Spelling, desc string, excerpt domain.Span) {
	target, isNew := 0, false
	if ref, ok := p.byText[spellingKey{scope, spellings[0].Text}]; ok {
		target = ref.option
	} else {
		target, isNew = len(p.options), true
		p.options = append(p.options, domain.Option{
			ID:          domain.OptionID{Scope: scope, Spelling: spellings[0].Text},
			Description: desc,
			Excerpt:     excerpt,
		})
	}
	for _, s := range spellings {
		key := spellingKey{scope, s.Text}
		prev, seen := p.byText[key]
		if seen {
			// A repeated identical declaration adds nothing. A conflicting
			// one is marked read-only where it was first declared, and is
			// kept read-only on a new option so it stays inspectable.
			if !p.conflict(prev, s) || !isNew || prev.option == target {
				continue
			}
			s.ReadOnly = domain.ReadOnlyConflict
		} else if !isNew {
			// A repeat of an earlier declaration is evidence about the
			// spellings it repeats, not a source of new aliases.
			continue
		}
		opt := &p.options[target]
		p.byText[key] = spellingRef{target, len(opt.Spellings)}
		opt.Spellings = append(opt.Spellings, s)
	}
}

// conflict marks an earlier spelling read-only when a later declaration of
// the same text disagrees about its argument, and reports whether it did.
func (p *parser) conflict(prev spellingRef, s domain.Spelling) bool {
	old := &p.options[prev.option].Spellings[prev.spelling]
	if old.Arity == s.Arity && old.Join == s.Join {
		return false
	}
	old.ReadOnly = domain.ReadOnlyConflict
	return true
}

// purposeText returns the explicit purpose, or the text after the dash in
// a manual's NAME section.
func (p *parser) purposeText() string {
	if p.purpose != "" {
		return p.purpose
	}
	name := collapseSpaces(strings.Join(p.nameLines, " "))
	for _, sep := range []string{" - ", " \u2014 ", " \u2013 ", " -- "} {
		if _, after, ok := strings.Cut(name, sep); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// description joins wrapped lines with single spaces and separates
// paragraphs with a newline.
type description struct {
	paras [][]string
}

func (d *description) add(line string, newPara bool) {
	if newPara || len(d.paras) == 0 {
		d.paras = append(d.paras, nil)
	}
	last := len(d.paras) - 1
	d.paras[last] = append(d.paras[last], collapseSpaces(line))
}

func (d description) String() string {
	out := make([]string, 0, len(d.paras))
	for _, para := range d.paras {
		var b strings.Builder
		for k, l := range para {
			if k > 0 && !endsWithWrapHyphen(para[k-1]) {
				b.WriteByte(' ')
			}
			b.WriteString(l)
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "\n")
}

// endsWithWrapHyphen reports a line broken after a hyphen inside a word,
// which joins to the next line without a space. The hyphen is kept.
func endsWithWrapHyphen(line string) bool {
	n := len(line)
	if n < 2 || line[n-1] != '-' {
		return false
	}
	c := line[n-2]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return "", false
	}
	return s[len(prefix):], true
}
