package picker

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/compose"
	"hmm/internal/domain"
	"hmm/internal/viewer"
)

const (
	// maxListRows caps the option rows so the inline view leaves recent
	// output visible.
	maxListRows = 10
	// detailRows is the space kept below the list for notes about the
	// highlighted option, such as its example or a warning.
	detailRows   = 2
	hintGap      = "   "
	resultLabel  = "Result:  "
	searchPrompt = "Search: "
	shortPrompt  = "/"
)

// Row markers. Plain text, so they work without color or special fonts.
const (
	markHighlight = "> "
	markPlain     = "  "
	boxSelected   = "[x]"
	boxAvailable  = "[ ]"
	boxLocked     = "[=]"
	boxReadOnly   = "[-]"
)

// View implements tea.Model. The view is plain text rendered inline; a
// closed session renders nothing, so the prompt returns clean.
func (m model) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	return tea.NewView(m.content())
}

func (m model) content() string {
	switch m.screen {
	case screenViewer:
		return m.viewerContent()
	case screenNoSource, screenProbing:
		return strings.Join(m.noSourceLines(), "\n")
	default:
		return strings.Join(m.pickerLines(), "\n")
	}
}

// budget is the number of rows the inline view may use, leaving the row
// above for the prompt or recent output.
func (m model) budget() int {
	return max(m.height-1, 1)
}

// frame is the shape of the picker: how many rows each block gets. It
// depends only on the terminal size and the document, never on the
// query, the highlight or the selection, so moving around the list, or
// between the list, value entry and the viewer, never shifts the view.
type frame struct {
	header  []string // command, usage and examples, fixed for the document
	list    int      // option or value rows
	details int      // rows for notes about the highlighted option
	spacing bool     // blank rows around the details
}

// frame fills the budget in priority order: the input, one list row,
// the result and the keys always; then more list rows, the detail rows,
// spacing, and the header lines while they fit.
func (m model) frame() frame {
	budget := m.budget()
	f := frame{list: 1}
	used := 4
	fits := func(n int) bool {
		if used+n > budget {
			return false
		}
		used += n
		return true
	}
	for f.list < m.listRowsWanted() && fits(1) {
		f.list++
	}
	for f.details < detailRows && fits(1) {
		f.details++
	}
	f.spacing = fits(2)
	for _, block := range m.headerBlocks(max(m.width, 1)) {
		if len(block) == 0 {
			continue
		}
		extra := len(block)
		if len(f.header) == 0 {
			extra++ // the blank row below the header
		}
		if !fits(extra) {
			break
		}
		f.header = append(f.header, block...)
	}
	return f
}

// height is the number of rows the frame occupies.
func (f frame) height() int {
	h := 1 + f.list + f.details + 1 + 1
	if len(f.header) > 0 {
		h += len(f.header) + 1
	}
	if f.spacing {
		h += 2
	}
	return h
}

// listRowsWanted is the list height the document needs: enough rows for
// every option, or for the longest preset list during value entry, up to
// maxListRows.
func (m model) listRowsWanted() int {
	want := len(m.doc.Options)
	for _, opt := range m.doc.Options {
		want = max(want, len(opt.Enhancement.Presets)+1)
	}
	return min(max(want, 1), maxListRows)
}

func (m model) pickerLines() []string {
	w := max(m.width, 1)
	f := m.frame()
	var lines []string
	if len(f.header) > 0 {
		lines = append(lines, f.header...)
		lines = append(lines, "")
	}
	lines = append(lines, m.inputLine(w))
	lines = append(lines, fill(m.bodyLines(w, f.list), f.list)...)
	if f.spacing {
		lines = append(lines, "")
	}
	lines = append(lines, fill(m.detailLines(w, f.details), f.details)...)
	lines = append(lines, m.resultLine(w))
	if f.spacing {
		lines = append(lines, "")
	}
	return append(lines, fitHints(m.hints(), w))
}

// fill returns exactly n lines: lines cut to n, or padded with blanks.
func fill(lines []string, n int) []string {
	out := make([]string, n)
	copy(out, lines)
	return out
}

// listCapacity is the number of list or field rows in the frame.
func (m model) listCapacity() int {
	return m.frame().list
}

func (m model) viewerHeight() int {
	return max(m.frame().height()-len(m.viewerNote(max(m.width, 1))), 3)
}

// --- header ---

// headerBlocks are the header lines in priority order: the command and
// its purpose, the usage line, then the examples.
func (m model) headerBlocks(w int) [][]string {
	return [][]string{m.titleLines(w), m.usageLines(w), m.exampleListLines(w)}
}

func (m model) titleLines(w int) []string {
	line := m.command
	if m.doc.Purpose != "" {
		line += " - " + m.doc.Purpose
	} else if m.doc.Synopsis != "" {
		return nil
	}
	return []string{viewer.TruncateRight(viewer.DisplayText(line), w)}
}

func (m model) usageLines(w int) []string {
	if m.doc.Synopsis == "" {
		return nil
	}
	return []string{viewer.TruncateRight(viewer.DisplayText("Usage: "+m.doc.Synopsis), w)}
}

func (m model) exampleListLines(w int) []string {
	if len(m.doc.Examples) == 0 {
		return nil
	}
	lines := []string{"Examples:"}
	for _, ex := range m.doc.Examples {
		lines = append(lines, viewer.TruncateRight(viewer.DisplayText("  "+ex), w))
	}
	return lines
}

// --- input and rows ---

func (m model) inputLine(w int) string {
	if m.screen == screenEntry {
		return m.entryTitle(w)
	}
	prompt := searchPrompt
	if textWidth(prompt)+1 > w {
		prompt = shortPrompt
	}
	query := viewer.DisplayText(m.query)
	line := prompt + viewer.TruncateLeft(query, w-textWidth(prompt))
	if len(m.rows) > 0 && m.highlight >= 0 {
		status := fmt.Sprintf("  (%d/%d)", m.highlight+1, len(m.rows))
		if textWidth(line+status) <= w {
			line += status
		}
	}
	return line
}

func (m model) entryTitle(w int) string {
	if m.field.kind == entryPath {
		return viewer.TruncateRight("Starting path for "+m.command+" (kept for this session)", w)
	}
	opt := m.doc.Options[m.pend.option]
	title := "Value for " + m.pend.spelling
	if opt.Description != "" {
		title += ": " + viewer.DisplayText(opt.Description)
	}
	return viewer.TruncateRight(title, w)
}

func (m model) bodyLines(w, capacity int) []string {
	if m.screen == screenEntry {
		return m.fieldLines(w, capacity)
	}
	if len(m.rows) == 0 {
		if m.query == "" {
			return []string{viewer.TruncateRight(markPlain+"No options to show. Ctrl+D opens the source.", w)}
		}
		return []string{viewer.TruncateRight(markPlain+"No matches. Ctrl+D opens the source.", w)}
	}
	end := min(m.top+capacity, len(m.rows))
	visible := m.rows[m.top:end]

	col, short := m.spellingColumn(w)
	lines := make([]string, 0, len(visible))
	for i, r := range visible {
		mark := markPlain
		if m.top+i == m.highlight {
			mark = markHighlight
		}
		spellings := m.fullSpellings(r)
		if short {
			spellings = m.shortSpellings(r)
		}
		line := mark + m.box(r) + " " + pad(viewer.TruncateRight(spellings, col), col)
		if detail := m.rowDetail(r); detail != "" {
			line += "  " + detail
		}
		lines = append(lines, viewer.TruncateRight(strings.TrimRight(line, " "), w))
	}
	return lines
}

// spellingColumn is the width of the spelling column and whether rows
// show only their short spellings. Both come from every option in the
// document, not the visible rows, so the description column stays put
// while scrolling and filtering. On a narrow terminal rows keep only the
// spellings that matter, so the flag itself is never pushed off screen.
func (m model) spellingColumn(w int) (int, bool) {
	const minDetail = 12
	prefix := textWidth(markPlain + boxAvailable + " ")
	full, short := 0, 0
	for i, opt := range m.doc.Options {
		texts := make([]string, len(opt.Spellings))
		for j, s := range opt.Spellings {
			texts[j] = s.Text
			short = max(short, textWidth(m.shortSpellings(row{option: i, spelling: j})))
		}
		full = max(full, textWidth(viewer.DisplayText(strings.Join(texts, ", "))))
	}
	if prefix+full+2+minDetail <= w {
		return full, false
	}
	return max(min(short, w-prefix), 1), true
}

func (m model) box(r row) string {
	switch m.state(r) {
	case stateSelected:
		return boxSelected
	case stateLocked:
		return boxLocked
	case stateReadOnly:
		return boxReadOnly
	default:
		return boxAvailable
	}
}

// fullSpellings lists every declared spelling in declaration order.
func (m model) fullSpellings(r row) string {
	opt := m.doc.Options[r.option]
	texts := make([]string, len(opt.Spellings))
	for i, s := range opt.Spellings {
		texts[i] = s.Text
	}
	return viewer.DisplayText(strings.Join(texts, ", "))
}

// shortSpellings keeps the matched spelling and the spelling a selection
// would insert, when they differ.
func (m model) shortSpellings(r row) string {
	matched := m.doc.Options[r.option].Spellings[r.spelling].Text
	chosen := m.chosenSpelling(r)
	if chosen == matched {
		return viewer.DisplayText(matched)
	}
	return viewer.DisplayText(matched + ", " + chosen)
}

// rowDetail is a tag saying why the row cannot be added, the
// description, and any warnings, as text. The full reason for the
// highlighted row is spelled out below the list.
func (m model) rowDetail(r row) string {
	opt := m.doc.Options[r.option]
	parts := []string{}
	switch m.state(r) {
	case stateLocked:
		parts = append(parts, "(in the line)")
	case stateReadOnly:
		parts = append(parts, "(read-only)")
	}
	if opt.Description != "" {
		parts = append(parts, opt.Description)
	}
	for _, warning := range opt.Enhancement.Warnings {
		parts = append(parts, "Warning: "+warning)
	}
	return viewer.DisplayText(strings.Join(parts, " "))
}

func (m model) fieldLines(w, capacity int) []string {
	rows := make([]string, 0, len(m.field.presets)+1)
	custom := "Custom: "
	if m.field.custom == "" {
		custom += "(empty; type a value)"
	} else {
		custom += viewer.DisplayText(m.field.custom)
	}
	rows = append(rows, custom)
	for _, p := range m.field.presets {
		line := "Preset: " + viewer.DisplayText(p.Value)
		if p.Label != "" {
			line += "  " + viewer.DisplayText(p.Label)
		}
		rows = append(rows, line)
	}
	top := min(max(m.field.focus-capacity+1, 0), max(len(rows)-capacity, 0))
	end := min(top+capacity, len(rows))
	lines := make([]string, 0, end-top)
	for i := top; i < end; i++ {
		mark := markPlain
		if i == m.field.focus {
			mark = markHighlight
		}
		line := mark + rows[i]
		if i == 0 && i == m.field.focus {
			// The active input keeps its most recent characters visible.
			lines = append(lines, mark+viewer.TruncateLeft(rows[i], w-textWidth(mark)))
			continue
		}
		lines = append(lines, viewer.TruncateRight(line, w))
	}
	return lines
}

// --- details ---

// focusOption is the option the details describe: the pending one during
// entry, otherwise the highlighted one.
func (m model) focusOption() (domain.Option, bool) {
	if m.screen == screenEntry {
		return m.doc.Options[m.pend.option], true
	}
	r, ok := m.highlightedRow()
	if !ok {
		return domain.Option{}, false
	}
	return m.doc.Options[r.option], true
}

// detailLines are notes about the session and the focused option, most
// important first: why the line is read-only, a notice, why the option
// can't be added, a field still waiting for input, warnings and the
// example. They are cut to n rows; a cut is marked with "...".
func (m model) detailLines(w, n int) []string {
	var lines []string
	if !m.editable() {
		lines = append(lines, wrap(viewer.DisplayText(m.readOnlyNotice()), w, "  ")...)
	}
	if m.notice != "" {
		lines = append(lines, labeled("Note: ", m.notice, w, wrap)...)
	}
	lines = append(lines, m.statusLines(w)...)
	if p := m.preview(); p.pending != "" {
		lines = append(lines, labeled("Incomplete: ", p.pending, w, wrap)...)
	}
	if opt, ok := m.focusOption(); ok {
		for _, warning := range opt.Enhancement.Warnings {
			lines = append(lines, labeled("Warning: ", warning, w, wrap)...)
		}
		if opt.Enhancement.Example != "" {
			lines = append(lines, labeled("Example: ", opt.Enhancement.Example, w, hardWrap)...)
		}
	}
	if len(lines) <= n {
		return lines
	}
	lines = lines[:n]
	if n > 0 {
		last := strings.TrimRight(lines[n-1], " ")
		if textWidth(last)+textWidth(cutMark) > w {
			last = cutWidth(last, max(w-textWidth(cutMark), 0))
		}
		lines[n-1] = last + cutMark
	}
	return lines
}

const cutMark = "..."

func (m model) statusLines(w int) []string {
	if m.screen != screenList {
		return nil
	}
	r, ok := m.highlightedRow()
	if !ok {
		return nil
	}
	spelling := m.chosenSpelling(r)
	switch m.state(r) {
	case stateLocked:
		return wrap(viewer.DisplayText(spelling+" is already in the line and stays as typed"), w, "  ")
	case stateReadOnly:
		opt := m.doc.Options[r.option]
		sp, _ := opt.FindSpelling(spelling)
		reason := compose.Refusal(opt, sp)
		if reason == "" {
			reason = "not insertable for this command"
		}
		return wrap(viewer.DisplayText(spelling+" cannot be added: "+reason+". Ctrl+D shows the source."), w, "  ")
	}
	return nil
}

// resultLine is the one-line result. A long result keeps its end, where
// new options appear; a blocked result keeps the start of its reason.
func (m model) resultLine(w int) string {
	p := m.preview()
	if p.blocked != "" {
		return viewer.TruncateRight(viewer.DisplayText(resultLabel+"not available: "+p.blocked), w)
	}
	room := w - textWidth(resultLabel)
	if room < 8 {
		return viewer.TruncateLeft(viewer.DisplayText(p.text), w)
	}
	return resultLabel + viewer.TruncateLeft(viewer.DisplayText(p.text), room)
}

// labeled renders text after a label, breaking it with breaker into the
// columns right of the label. On a terminal too narrow for that, the text
// wraps under the label instead.
func labeled(label, text string, w int, breaker func(string, int, string) []string) []string {
	text = viewer.DisplayText(text)
	lw := textWidth(label)
	if w-lw < 12 {
		return breaker(label+text, w, "  ")
	}
	lines := breaker(text, w-lw, "")
	indent := strings.Repeat(" ", lw)
	for i := range lines {
		if i == 0 {
			lines[i] = label + lines[i]
		} else {
			lines[i] = indent + lines[i]
		}
	}
	return lines
}

// --- keys ---

func (m model) hints() []string {
	switch m.screen {
	case screenEntry:
		if len(m.field.presets) > 0 {
			return []string{"Up/Down presets", "Enter confirm", "Esc cancel"}
		}
		return []string{"Enter confirm", "Esc cancel"}
	case screenNoSource:
		if m.offersProbe() {
			return []string{"y run once", "n/Enter decline", "Esc cancel"}
		}
		return []string{"Enter close", "Esc cancel"}
	case screenProbing:
		return []string{"Esc cancel"}
	}
	if !m.editable() {
		return []string{"Up/Down move", "Ctrl+D docs", "Esc cancel"}
	}
	return []string{"Tab toggle", "Enter accept", "Ctrl+D docs", "Esc cancel"}
}

// fitHints joins the active keys, tightening the spacing and then
// dropping the hint just before the last until the line fits. Hints are
// listed most important first except the last, which always cancels and
// is kept.
func fitHints(hints []string, w int) string {
	for len(hints) > 0 {
		for _, gap := range []string{hintGap, " "} {
			if line := strings.Join(hints, gap); textWidth(line) <= w {
				return line
			}
		}
		if len(hints) == 1 {
			break
		}
		hints = append(slices.Clip(hints[:len(hints)-2]), hints[len(hints)-1])
	}
	return viewer.TruncateRight(hints[len(hints)-1], w)
}

// --- missing documentation and viewer ---

func (m model) noSourceLines() []string {
	w := max(m.width, 1)
	var lines []string
	add := func(text string) { lines = append(lines, wrap(viewer.DisplayText(text), w, "  ")...) }
	add(m.command + ": no documentation was found.")
	if m.note != "" {
		add(m.note)
	}
	add("Import a manual with: hmm --from-stdin " + m.command + " < " + m.command + ".txt")
	switch {
	case m.screen == screenProbing:
		add("Running " + m.probe.Path + " " + m.probe.Arg + " ...")
	case m.offersProbe():
		add("Run " + m.probe.Path + " " + m.probe.Arg + " once to read its help? [y/N]")
	case m.mode == ModeWidget:
		add("The widget never runs commands; try hmm " + m.command + " in a terminal.")
	}
	lines = append(lines, fitHints(m.hints(), w))
	return lines
}

func (m model) viewerNote(w int) []string {
	if m.note == "" || m.viewer.Mode() != viewer.ModeViewerOnly {
		return nil
	}
	return wrap(viewer.DisplayText(m.note), w, "  ")
}

// viewerContent fills the same rows as the picker frame, so opening and
// closing the viewer doesn't change the view's height.
func (m model) viewerContent() string {
	lines := m.viewerNote(max(m.width, 1))
	lines = append(lines, strings.Split(m.viewer.View(), "\n")...)
	return strings.Join(fill(lines, max(m.frame().height(), len(lines))), "\n")
}
