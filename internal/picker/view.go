package picker

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"hmm/internal/compose"
	"hmm/internal/domain"
	"hmm/internal/theme"
	"hmm/internal/viewer"
)

const (
	// maxListRows caps the option rows so the inline view leaves recent
	// output visible.
	maxListRows = 10
	// detailRows is the space kept below the list for notes about the
	// highlighted option, such as its example or a warning.
	detailRows = 2
	// cutMark ends text cut to fit.
	cutMark = theme.CutMark
	// maxContentWidth is the widest the picker draws. On a wider terminal
	// rows, the current-row bar and the help line stop here, so long
	// descriptions don't stretch across the screen.
	maxContentWidth = 100
)

// Row prefixes: the pointer column, then the selection mark. Each glyph
// differs in shape, so rows read the same without color.
const (
	cursorOn  = theme.Pointer
	cursorOff = " "
	markWidth = 2 // the selection mark and a space
)

// View implements tea.Model. The view is plain text rendered inline; a
// closed session renders nothing, so the prompt returns clean.
func (m model) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	v := tea.NewView(m.content())
	v.Cursor = m.cursor()
	return v
}

// cursor is where the terminal's cursor shows: in the search line, in the
// value input while it is focused, or in the viewer's search line. Other
// screens hide it.
func (m model) cursor() *tea.Cursor {
	w := m.contentWidth()
	row := m.inputRow()
	switch m.screen {
	case screenList:
		_, col := inputText(m.query, m.searchRoom(w), m.placeholder())
		return theme.TextCursor(textWidth(theme.PromptMark+" ")+col, row)
	case screenEntry:
		if m.field.focus != 0 {
			return nil
		}
		_, col := inputText(m.field.custom, m.valueRoom(w), valuePlaceholder)
		return theme.TextCursor(valueIndent()+col, row+1)
	case screenViewer:
		x, y := m.viewer.Cursor()
		return theme.TextCursor(x, y+len(m.viewerNote(max(m.width, 1))))
	}
	return nil
}

// inputRow is the row of the search line, or of the value title, in the
// picker frame.
func (m model) inputRow() int {
	if h := len(m.frame().header); h > 0 {
		return h + 1
	}
	return 0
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

// contentWidth is the width the picker draws in: the terminal width, up
// to maxContentWidth.
func (m model) contentWidth() int {
	return max(min(m.width, maxContentWidth), 1)
}

// budget is the number of rows the inline view may use, leaving the row
// above for the prompt or recent output.
func (m model) budget() int {
	if m.line != nil && m.line.Rows > 0 {
		// The shell line sits above the rows the reservation made
		// below it, so the frame may use all of them and never
		// outgrows them; on a short terminal the line and its
		// preview would scroll off otherwise.
		return max(min(m.height, m.line.Rows), 1)
	}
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
	spacing bool     // a blank row above the details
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
	want := m.listRowsWanted()
	for f.list < want && fits(1) {
		f.list++
	}
	for f.details < detailRows && fits(1) {
		f.details++
	}
	f.spacing = fits(1)
	for _, block := range m.headerBlocks(m.contentWidth()) {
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
		h++
	}
	return h
}

// listRowsWanted is the list height the document needs: enough rows for
// every option and, where they are listed, every subcommand, or for
// the longest list of suggested values during value entry, up to maxListRows.
func (m model) listRowsWanted() int {
	want := len(m.doc.Options) + len(m.doc.Arguments)
	if m.subcommandsOpen() {
		want += len(m.doc.Subcommands)
	}
	for _, opt := range m.doc.Options {
		for _, sp := range opt.Spellings {
			want = max(want, len(opt.Suggestions(sp.Text))+1)
		}
	}
	return min(max(want, m.argumentRows, 1), maxListRows)
}

// A document with just one argument still needs room to expand it.
func (m model) argumentRowsWanted() int {
	if len(m.doc.Arguments) == 0 || len(m.doc.Arguments)+len(m.doc.Options) >= maxListRows {
		return 0
	}
	w := m.contentWidth()
	col, _ := m.spellingColumn(w)
	width := max(m.detailWidth(w, col), 1)
	want := 0
	for i := range m.doc.Arguments {
		want = max(want, len(m.expandedDetail(row{kind: rowArgument, argument: i}, stateReadOnly, width)))
	}
	return want
}

func (m model) pickerLines() []string {
	w := m.contentWidth()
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
	return append(lines, indentedHelp(m.keys(), w))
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
	return [][]string{m.titleLines(w), m.exampleListLines(w)}
}

func (m model) titleLines(w int) []string {
	segs := []segment{styled(m.command, theme.Bold())}
	if m.doc.Purpose != "" {
		segs = append(segs, styled("  "+viewer.DisplayText(m.doc.Purpose), theme.Faint()))
	}
	return []string{render(segs, w)}
}

// placeholder is what the empty search line shows: the first line of
// the command's usage when the source has one, so the usage costs no
// extra row.
func (m model) placeholder() string {
	for _, line := range strings.Split(m.doc.Synopsis, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			return viewer.DisplayText(line)
		}
	}
	return "search options"
}

func (m model) exampleListLines(w int) []string {
	if len(m.doc.Examples) == 0 {
		return nil
	}
	var lines []string
	for _, ex := range m.doc.Examples {
		lines = append(lines, render([]segment{styled("e.g. ", theme.Faint()), plain(viewer.DisplayText(ex))}, w))
	}
	return lines
}

// --- input and rows ---

// inputLine is the prompt and query, with the position in the list at
// the right edge.
func (m model) inputLine(w int) string {
	if m.screen == screenEntry {
		return m.entryTitle(w)
	}
	prompt := styled(theme.PromptMark+" ", theme.Prompt())
	count := m.count(w)
	text, _ := inputText(m.query, m.searchRoom(w), m.placeholder())
	segs := append([]segment{prompt}, text...)
	if count != "" {
		segs = append(segs, plain(strings.Repeat(" ", max(w-segmentsWidth(segs)-textWidth(count), 2))), styled(count, theme.Info()))
	}
	return render(segs, w)
}

// count is the position in the list for the right edge of the search
// line, or "" when there is no room for it.
func (m model) count(w int) string {
	if len(m.rows) == 0 || m.highlight < 0 {
		return ""
	}
	count := fmt.Sprintf("%d/%d", m.highlight+1, len(m.rows))
	if w-textWidth(theme.PromptMark+" ")-textWidth(count)-2 < 8 {
		return ""
	}
	return count
}

// searchRoom is the width the query gets on the search line.
func (m model) searchRoom(w int) int {
	room := w - textWidth(theme.PromptMark+" ")
	if count := m.count(w); count != "" {
		room -= textWidth(count) + 2
	}
	return room
}

// inputText draws typed text in room cells and reports where the cursor
// sits, in cells from the start. When the text is too wide it drops text
// left of the cursor first, then right of it, so the cursor stays in
// view. Empty text shows placeholder, with the cursor at its start.
func inputText(in textInput, room int, placeholder string) ([]segment, int) {
	room = max(room, 0)
	if in.text == "" {
		return []segment{styled(viewer.TruncateRight(placeholder, room), theme.Placeholder())}, 0
	}
	before := viewer.DisplayText(in.text[:in.cursor])
	if textWidth(before) > room {
		before = viewer.TruncateLeft(before, room)
	}
	after := cutWidth(viewer.DisplayText(in.text[in.cursor:]), room-textWidth(before))
	return []segment{plain(before + after)}, textWidth(before)
}

func (m model) entryTitle(w int) string {
	var segs []segment
	if m.field.kind == entryPath {
		segs = append(segs, styled("Starting path for "+m.command, theme.Bold()), styled("  kept for this session", theme.Faint()))
		return render(segs, w)
	}
	segs = append(segs, styled("Value for "+viewer.DisplayText(m.pend.spelling), theme.Bold()))
	if desc := m.doc.Options[m.pend.option].Description; desc != "" {
		segs = append(segs, styled("  "+viewer.DisplayText(desc), theme.Faint()))
	}
	return render(segs, w)
}

func (m model) bodyLines(w, capacity int) []string {
	if m.screen == screenEntry {
		return m.fieldLines(w, capacity)
	}
	if len(m.rows) == 0 {
		text := "No matches. Ctrl+D opens the source."
		if m.query.text == "" {
			text = "No options to show. Ctrl+D opens the source."
		}
		return []string{render([]segment{plain(cursorOff + "  "), styled(text, theme.Faint())}, w)}
	}
	col, short := m.spellingColumn(w)
	lines := make([]string, 0, capacity)
	for i := m.top; i < len(m.rows) && len(lines) < capacity; i++ {
		if i == m.highlight && m.expanded {
			lines = append(lines, m.expandedRowLines(m.rows[i], col, short, w, capacity-len(lines))...)
			continue
		}
		lines = append(lines, m.rowLine(m.rows[i], i == m.highlight, col, short, w))
	}
	return lines
}

// rowLine renders one option: the cursor, the selection mark, the
// spellings padded to col, then the row's details.
func (m model) rowLine(r row, focused bool, col int, short bool, w int) string {
	state := m.state(r)
	segs := append(m.rowHead(r, state, focused, col, short), m.rowDetail(r, state, focused)...)
	if focused {
		return renderCurrent(segs, w)
	}
	return strings.TrimRight(render(segs, w), " ")
}

// rowHead is the start of a row: the pointer, the selection mark, and the
// spellings padded to col with the gap before the details.
func (m model) rowHead(r row, state rowState, focused bool, col int, short bool) []segment {
	cursor := plain(cursorOff)
	if focused {
		cursor = styled(cursorOn, theme.PointerStyle())
	}
	spellings := m.fullSpellings(r)
	if short {
		spellings = m.shortSpellings(r)
	}
	spellings = viewer.TruncateRight(spellings, col)
	spellingStyle := theme.Plain()
	if state == stateReadOnly || state == stateLocked {
		spellingStyle = theme.Faint()
	}
	return []segment{
		cursor,
		m.mark(state),
		styled(spellings, spellingStyle),
		plain(strings.Repeat(" ", col-textWidth(spellings)+2)),
	}
}

// spellingColumn is the width of the spelling column and whether rows
// show only their short spellings. Both come from every option in the
// document, not the visible rows, so the description column stays put
// while scrolling and filtering. On a narrow terminal rows keep only the
// spellings that matter, so the flag itself is never pushed off screen.
func (m model) spellingColumn(w int) (int, bool) {
	const minDetail = 12
	prefix := textWidth(cursorOff) + markWidth
	full, short := 0, 0
	for i, opt := range m.doc.Options {
		texts := make([]string, len(opt.Spellings))
		for j, s := range opt.Spellings {
			texts[j] = s.Text
			short = max(short, textWidth(m.shortSpellings(row{option: i, spelling: j})))
		}
		full = max(full, textWidth(viewer.DisplayText(strings.Join(texts, ", "))))
	}
	for _, sub := range m.doc.Subcommands {
		short = max(short, textWidth(viewer.DisplayText(sub.Name)))
	}
	for _, arg := range m.doc.Arguments {
		short = max(short, textWidth(viewer.DisplayText(arg.Name)))
	}
	full = max(full, short)
	if prefix+full+2+minDetail <= w {
		return full, false
	}
	return max(min(short, w-prefix), 1), true
}

// mark is the selection column: a bar for a selected option, a faint
// bar for one already in the line, blank otherwise.
func (m model) mark(state rowState) segment {
	switch state {
	case stateSelected:
		return styled(theme.Marker+" ", theme.MarkerStyle())
	case stateLocked:
		return styled(theme.Marker+" ", theme.Faint())
	default:
		return plain("  ")
	}
}

// fullSpellings lists every declared spelling in declaration order; a
// subcommand row shows the subcommand's name.
func (m model) fullSpellings(r row) string {
	if r.kind == rowArgument {
		return viewer.DisplayText(m.doc.Arguments[r.argument].Name)
	}
	if r.isSubcommand() {
		return viewer.DisplayText(m.doc.Subcommands[r.sub].Name)
	}
	opt := m.doc.Options[r.option]
	texts := make([]string, len(opt.Spellings))
	for i, s := range opt.Spellings {
		texts[i] = s.Text
	}
	return viewer.DisplayText(strings.Join(texts, ", "))
}

// shortSpellings keeps the matched spelling and the spelling a selection
// would insert, when they differ; a subcommand row shows its name.
func (m model) shortSpellings(r row) string {
	if r.kind != rowOption {
		return m.fullSpellings(r)
	}
	matched := m.doc.Options[r.option].Spellings[r.spelling].Text
	chosen := m.chosenSpelling(r)
	if chosen == matched {
		return viewer.DisplayText(matched)
	}
	return viewer.DisplayText(matched + ", " + chosen)
}

// rowDetail is a tag saying why the row can't be added, the description
// with the query's matches marked, and any warnings. Descriptions are
// faint except on the focused row. The full reason for the focused row is
// spelled out below the list.
func (m model) rowDetail(r row, state rowState, focused bool) []segment {
	desc, warnings := m.rowDescription(r)
	segs := rowTag(r, state)
	base, match := theme.Faint(), theme.Match()
	if focused {
		base, match = theme.Plain(), theme.MatchCurrent()
	}
	segs = append(segs, matchSegments(desc, r.highlights, base, match)...)
	for _, warning := range warnings {
		segs = append(segs, styled("  warning: "+viewer.DisplayText(warning), theme.Bad()))
	}
	return segs
}

func (m model) rowDescription(r row) (string, []string) {
	switch r.kind {
	case rowSubcommand:
		return m.doc.Subcommands[r.sub].Description, nil
	case rowArgument:
		return m.doc.Arguments[r.argument].Description, nil
	}
	opt := m.doc.Options[r.option]
	return opt.Description, opt.Enhancement.Warnings
}

func rowTag(r row, state rowState) []segment {
	if r.kind == rowArgument {
		return []segment{styled("argument  ", theme.Faint())}
	}
	switch state {
	case stateLocked:
		return []segment{styled("in the line  ", theme.Faint())}
	case stateReadOnly:
		return []segment{styled("read-only  ", theme.Faint())}
	}
	return nil
}

// fieldLines are the value rows: an input for a typed value, drawn like
// the search line, then the labeled presets.
func (m model) fieldLines(w, capacity int) []string {
	rows := [][]segment{m.valueInput(w)}
	for _, p := range m.field.presets {
		// Presets line up with the typed value, after the prompt.
		preset := []segment{plain(strings.Repeat(" ", textWidth(theme.PromptMark+" "))), plain(viewer.DisplayText(p.Value))}
		if p.Label != "" {
			preset = append(preset, styled("  "+viewer.DisplayText(p.Label), theme.Faint()))
		}
		rows = append(rows, preset)
	}
	top := min(max(m.field.focus-capacity+1, 0), max(len(rows)-capacity, 0))
	end := min(top+capacity, len(rows))
	lines := make([]string, 0, end-top)
	for i := top; i < end; i++ {
		focused := i == m.field.focus
		cursor := plain(cursorOff)
		if focused {
			cursor = styled(cursorOn, theme.PointerStyle())
		}
		segs := append([]segment{cursor, plain("  ")}, rows[i]...)
		if focused {
			lines = append(lines, renderCurrent(segs, w))
			continue
		}
		lines = append(lines, render(segs, w))
	}
	return lines
}

// add0 appends one plain note line to the details, the way the probe
// offer reads on the list screen.
func add0(lines *[][]segment, w int, text string) {
	for _, line := range wrap(viewer.DisplayText(text), w-len(noteIndent), "") {
		*lines = append(*lines, []segment{plain(noteIndent), styled(line, theme.Faint())})
	}
}

// valuePlaceholder is what the empty value input shows.
const valuePlaceholder = "type a value"

// valueIndent is where the value input's text starts: after the pointer
// column, the gap and the prompt.
func valueIndent() int {
	return textWidth(cursorOff) + 2 + textWidth(theme.PromptMark+" ")
}

// valueRoom is the width the typed value gets.
func (m model) valueRoom(w int) int {
	return w - valueIndent()
}

// valueInput is the typed value drawn like the search line: the prompt,
// then the text.
func (m model) valueInput(w int) []segment {
	text, _ := inputText(m.field.custom, m.valueRoom(w), valuePlaceholder)
	return append([]segment{styled(theme.PromptMark+" ", theme.Prompt())}, text...)
}

// --- details ---

// focusOption is the option the details describe: the pending one during
// entry, otherwise the highlighted one. A subcommand row has none.
func (m model) focusOption() (domain.Option, bool) {
	if m.screen == screenEntry {
		return m.doc.Options[m.pend.option], true
	}
	r, ok := m.highlightedRow()
	if !ok || r.kind != rowOption {
		return domain.Option{}, false
	}
	return m.doc.Options[r.option], true
}

// detailLines are notes about the session and the focused option, most
// important first: why the line is read-only, a notice, why the option
// can't be added, a field still waiting for input, warnings and the
// example. They are cut to n rows; a cut is marked with "...".
func (m model) detailLines(w, n int) []string {
	var lines [][]segment
	if m.screen == screenList {
		switch {
		case m.probeRun:
			add0(&lines, w, "Running "+m.probe.commandLine()+" ...")
		case m.offersProbe() && m.query.text == "":
			for _, text := range m.probeQuestion() {
				add0(&lines, w, text)
			}
		}
	}
	add := func(text string, style lipgloss.Style) {
		for _, line := range wrap(viewer.DisplayText(text), w-len(noteIndent), "") {
			lines = append(lines, []segment{plain(noteIndent), styled(line, style)})
		}
	}
	if !m.editable() && m.notice != m.readOnlyNotice() {
		// A refusal that repeats the standing note turns it red in place
		// instead of printing a second copy.
		add(m.readOnlyNotice(), theme.Faint())
	}
	if m.notice != "" {
		add(m.notice, theme.Bad())
	}
	if status := m.status(); status != "" && m.notice == "" {
		// A notice, such as the refusal Tab just gave, replaces the
		// standing explanation rather than repeating it.
		add(status, theme.Faint())
	}
	if p := m.preview(); p.pending != "" {
		add(p.pending, theme.Faint())
	}
	if opt, ok := m.focusOption(); ok {
		if m.warningsHidden() {
			for _, warning := range opt.Enhancement.Warnings {
				add("warning: "+warning, theme.Bad())
			}
		}
		if opt.Enhancement.Example != "" {
			for i, line := range hardWrap(viewer.DisplayText(opt.Enhancement.Example), w-7, "") {
				lead := "       "
				if i == 0 {
					lead = "  e.g. "
				}
				lines = append(lines, []segment{styled(lead, theme.Faint()), styled(line, theme.Faint())})
			}
		}
	}
	out := make([]string, 0, min(len(lines), n))
	for i, segs := range lines {
		if i == n {
			break
		}
		if i == n-1 && len(lines) > n {
			segs = append(segs, styled(cutMark, theme.Faint()))
		}
		out = append(out, render(segs, w))
	}
	return out
}

// warningsHidden reports whether the focused option's warnings are out of
// sight: during value entry, which hides the list, or when the current
// row is collapsed and cuts its details short. A row that shows its
// warnings in full needs no second copy below.
func (m model) warningsHidden() bool {
	if m.screen != screenList {
		return true
	}
	r, ok := m.highlightedRow()
	if !ok || m.expanded {
		return false
	}
	w := m.contentWidth()
	col, _ := m.spellingColumn(w)
	return m.truncated(r, m.state(r), m.detailWidth(w, col))
}

const argumentHint = "Positional argument: type a value on the command line. Ctrl+D shows the source."

// status explains the focused row when it can't be added.
func (m model) status() string {
	if m.screen != screenList {
		return ""
	}
	r, ok := m.highlightedRow()
	if !ok {
		return ""
	}
	if r.isSubcommand() {
		return ""
	}
	if r.kind == rowArgument {
		return argumentHint
	}
	spelling := m.chosenSpelling(r)
	switch m.state(r) {
	case stateLocked:
		return spelling + " is already in the line and stays as typed"
	case stateReadOnly:
		opt := m.doc.Options[r.option]
		sp, _ := opt.FindSpelling(spelling)
		reason := compose.Refusal(opt, sp)
		if reason == "" {
			reason = "not insertable for this command"
		}
		return spelling + " can't be added: " + reason + ". Ctrl+D shows the source."
	}
	return ""
}

// noteIndent is the indent shared by the notes, the result line and the
// key help below the list.
const noteIndent = "  "

// resultLine is the one-line result, dim: what Enter accepts. A long
// result keeps its end, where new options appear; a blocked result keeps
// the start of its reason. While the shell line previews the result
// itself, the row stays blank unless the result is blocked, so the
// frame keeps its height.
func (m model) resultLine(w int) string {
	p := m.preview()
	if p.blocked != "" {
		if m.frame().details > 0 && (!m.editable() || m.notice != "" || m.status() != "") {
			// The notes above already give the reason; the row stays
			// blank so the frame keeps its height. A terminal too short
			// for notes keeps the reason here.
			return ""
		}
		return render([]segment{plain(noteIndent), styled("can't accept: "+viewer.DisplayText(p.blocked), theme.Faint())}, w)
	}
	if m.line != nil {
		return ""
	}
	const label = "on accept: "
	room := w - len(noteIndent) - textWidth(label)
	return render([]segment{plain(noteIndent), styled(label+viewer.TruncateLeft(viewer.DisplayText(p.text), max(room, 0)), theme.Faint())}, w)
}

// probeQuestion asks to run the offered probe, promising only as much
// memory of the answer as the prober keeps.
func (m model) probeQuestion() []string {
	if m.probe.Remembered {
		return []string{
			"Run " + m.probe.commandLine() + " to read its help? [y/N]",
			"The approval is remembered until the executable changes.",
		}
	}
	return []string{"Run " + m.probe.commandLine() + " once to read its help? [y/N]"}
}

// --- keys ---

// probeRunAction names what y does: run the probe, and say the
// approval is remembered only while it will be.
func (m model) probeRunAction() string {
	if m.probe != nil && m.probe.Remembered {
		return "run + remember"
	}
	return "run once"
}

func (m model) keys() []theme.Key {
	cancel := theme.Key{Key: "esc", Action: "cancel"}
	switch m.screen {
	case screenEntry:
		docs := theme.Key{Key: "ctrl+d", Action: "docs"}
		if len(m.field.presets) > 0 {
			return []theme.Key{{Key: "↑/↓", Action: "presets"}, {Key: "enter", Action: "confirm"}, docs, cancel}
		}
		return []theme.Key{{Key: "enter", Action: "confirm"}, docs, cancel}
	case screenNoSource:
		if m.offersProbe() {
			return []theme.Key{{Key: "y", Action: m.probeRunAction()}, {Key: "n/enter", Action: "decline"}, cancel}
		}
		return []theme.Key{{Key: "enter", Action: "close"}, cancel}
	case screenProbing:
		return []theme.Key{cancel}
	}
	answers := []theme.Key(nil)
	if m.listOffersProbe() {
		answers = []theme.Key{{Key: "y", Action: m.probeRunAction()}, {Key: "n", Action: "dismiss"}}
	}
	r, focused := m.highlightedRow()
	keys := answers
	if !m.editable() || focused && r.kind == rowArgument {
		keys = append(keys, theme.Key{Key: "↑/↓", Action: "move"})
	} else {
		keys = append(keys, theme.Key{Key: "tab", Action: "select"})
	}
	if m.editable() && (!focused || r.kind != rowArgument || len(m.selection) > 0) {
		keys = append(keys, theme.Key{Key: "enter", Action: "accept"})
	}
	if more, ok := m.expandKey(); ok {
		keys = append(keys, more)
	}
	return append(keys, theme.Key{Key: "ctrl+d", Action: "docs"}, cancel)
}

// listOffersProbe reports whether the list screen shows the consent
// line for a pending probe offer.
func (m model) listOffersProbe() bool {
	return m.screen == screenList && m.offersProbe() && m.query.text == ""
}

// expandKey is the help entry for expanding or collapsing the current
// row: "shift+← less" while expanded, "shift+→ more" when its details
// are cut.
func (m model) expandKey() (theme.Key, bool) {
	if m.expanded {
		return theme.Key{Key: "shift+←", Action: "less"}, true
	}
	r, ok := m.highlightedRow()
	if !ok {
		return theme.Key{}, false
	}
	w := m.contentWidth()
	col, _ := m.spellingColumn(w)
	if !m.truncated(r, m.state(r), m.detailWidth(w, col)) {
		return theme.Key{}, false
	}
	return theme.Key{Key: "shift+→", Action: "more"}, true
}

// helpLine renders the active keys, dropping the key just before the
// last until the line fits. Keys are listed most important first except
// the last, which always cancels and is kept.
func helpLine(keys []theme.Key, w int) string {
	for len(keys) > 1 && theme.HelpWidth(keys) > w {
		keys = append(slices.Clip(keys[:len(keys)-2]), keys[len(keys)-1])
	}
	if theme.HelpWidth(keys) > w {
		return render([]segment{styled(keys[0].Key+" "+keys[0].Action, theme.Faint())}, w)
	}
	return theme.Help(keys)
}

// indentedHelp is the key help aligned with the notes above it.
func indentedHelp(keys []theme.Key, w int) string {
	return noteIndent + helpLine(keys, w-len(noteIndent))
}

// --- missing documentation and viewer ---

func (m model) noSourceLines() []string {
	w := m.contentWidth()
	var lines []string
	add := func(text string) { lines = append(lines, wrap(viewer.DisplayText(text), w, "  ")...) }
	add(m.command + ": no documentation was found.")
	if m.note != "" {
		add(m.note)
	}
	name := m.manual
	if name == "" {
		name = m.command
	}
	// Supplied text lasts one standalone run, so importing never helps
	// the widget.
	importManual := ""
	if m.mode == ModeStandalone {
		importManual = "Import a manual with: hmm --from-stdin " + name + " < " + name + ".txt"
	}
	switch {
	case m.screen == screenProbing:
		add("Running " + m.probe.commandLine() + " ...")
	case m.offersProbe():
		for _, text := range m.probeQuestion() {
			add(text)
		}
		if importManual != "" {
			importManual = "or " + importManual
		}
	}
	if importManual != "" {
		add(importManual)
	}
	lines = append(lines, indentedHelp(m.keys(), w))
	return lines
}

func (m model) viewerNote(w int) []string {
	if m.note == "" || m.viewer.Mode() != viewer.ModeViewerOnly {
		return nil
	}
	var lines []string
	for _, line := range wrap(viewer.DisplayText(m.note), w, "  ") {
		lines = append(lines, theme.Faint().Render(line))
	}
	return lines
}

// viewerContent fills the same rows as the picker frame, so opening and
// closing the viewer doesn't change the view's height.
func (m model) viewerContent() string {
	lines := m.viewerNote(max(m.width, 1))
	lines = append(lines, strings.Split(m.viewer.View(), "\n")...)
	return strings.Join(fill(lines, max(m.frame().height(), len(lines))), "\n")
}
