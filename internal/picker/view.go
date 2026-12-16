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
	// maxViewerRows caps the embedded viewer for the same reason.
	maxViewerRows = 20
	hintGap       = "   "
	resultLabel   = "Result:  "
	searchPrompt  = "Search: "
	shortPrompt   = "/"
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

// part is one block of the picker view. Priority 0 is always shown;
// optional parts are added from priority 1 upward while they fit.
type part struct {
	lines    []string
	priority int
}

func (m model) pickerLines() []string {
	w := max(m.width, 1)
	input := []string{m.inputLine(w)}
	result := m.resultLines(w)
	keys := []string{fitHints(m.hints(), w)}
	body := m.bodyLines(w, m.listCapacity())

	parts := []part{
		{m.headerLines(w), 6},
		{m.usageLines(w), 6},
		{m.exampleListLines(w), 8},
		{m.readOnlyLines(w), 2},
		{[]string{""}, 9},
		{input, 0},
		{body, 0},
		{[]string{""}, 9},
		{m.statusLines(w), 2},
		{m.warningLines(w), 3},
		{m.exampleLines(w), 5},
		{result, 0},
		{m.pendingLines(w), 2},
		{m.noticeLines(w), 1},
		{[]string{""}, 9},
		{keys, 0},
	}
	return layout(parts, m.budget())
}

// layout includes every priority-0 part, then optional parts in priority
// order while they fit the budget, and returns the included lines in
// display order.
func layout(parts []part, budget int) []string {
	include := make([]bool, len(parts))
	used := 0
	for i, p := range parts {
		if p.priority == 0 {
			include[i] = true
			used += len(p.lines)
		}
	}
	for prio := 1; prio <= 9; prio++ {
		for i, p := range parts {
			if p.priority != prio || len(p.lines) == 0 {
				continue
			}
			if used+len(p.lines) <= budget {
				include[i] = true
				used += len(p.lines)
			}
		}
	}
	var lines []string
	for i, p := range parts {
		if include[i] {
			lines = append(lines, p.lines...)
		}
	}
	return lines
}

// listCapacity is the number of list or field rows that fit beside the
// lines that are always shown.
func (m model) listCapacity() int {
	w := max(m.width, 1)
	always := 1 + len(m.resultLines(w)) + 1 // input, result, keys
	return min(max(m.budget()-always, 1), maxListRows)
}

func (m model) viewerHeight() int {
	return max(min(m.budget(), maxViewerRows)-len(m.viewerNote(max(m.width, 1))), 3)
}

// --- header ---

func (m model) headerLines(w int) []string {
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

func (m model) readOnlyLines(w int) []string {
	if m.editable() {
		return nil
	}
	return wrap(viewer.DisplayText(m.readOnlyNotice()), w, "  ")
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

	prefixWidth := textWidth(markPlain + boxAvailable + " ")
	col := 0
	for _, r := range visible {
		col = max(col, textWidth(m.fullSpellings(r)))
	}
	// On a narrow terminal show only the spellings that matter before
	// any description, so the flag itself is never pushed off screen.
	short := prefixWidth+col+2+12 > w
	if short {
		col = 0
		for _, r := range visible {
			col = max(col, textWidth(m.shortSpellings(r)))
		}
	}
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
		line := mark + m.box(r) + " " + pad(spellings, col)
		if detail := m.rowDetail(r); detail != "" {
			line += "  " + detail
		}
		lines = append(lines, viewer.TruncateRight(strings.TrimRight(line, " "), w))
	}
	return lines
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

func (m model) warningLines(w int) []string {
	opt, ok := m.focusOption()
	if !ok {
		return nil
	}
	var lines []string
	for _, warning := range opt.Enhancement.Warnings {
		lines = append(lines, labeled("Warning: ", warning, w, wrap)...)
	}
	return lines
}

func (m model) exampleLines(w int) []string {
	opt, ok := m.focusOption()
	if !ok || opt.Enhancement.Example == "" {
		return nil
	}
	return labeled("Example: ", opt.Enhancement.Example, w, hardWrap)
}

func (m model) resultLines(w int) []string {
	p := m.preview()
	if p.blocked != "" {
		return labeled(resultLabel, "not available: "+p.blocked, w, wrap)
	}
	return labeled(resultLabel, p.text, w, hardWrap)
}

func (m model) pendingLines(w int) []string {
	p := m.preview()
	if p.pending == "" {
		return nil
	}
	return labeled("Incomplete: ", p.pending, w, wrap)
}

func (m model) noticeLines(w int) []string {
	if m.notice == "" {
		return nil
	}
	return labeled("Note: ", m.notice, w, wrap)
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

func (m model) viewerContent() string {
	lines := m.viewerNote(max(m.width, 1))
	return strings.Join(append(lines, m.viewer.View()), "\n")
}
