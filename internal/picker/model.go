package picker

import (
	stdctx "context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/compose"
	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/search"
	"hmm/internal/viewer"
)

// screen is the picker's current mode. One event loop switches between
// them; there are no nested terminal sessions.
type screen uint8

const (
	screenList screen = iota
	screenEntry
	screenViewer
	screenNoSource
	screenProbing
)

// origin records which key started a choice that needs a value first.
type origin uint8

const (
	// originToggle returns to the list once the value is confirmed.
	originToggle origin = iota
	// originAccept accepts the session once the value is confirmed.
	originAccept
)

// pending is a choice waiting for its starting path or value before it
// joins the selection.
type pending struct {
	option   int // index into the document's options
	spelling string
	origin   origin
}

// row is one entry of the option list.
type row struct {
	kind     rowKind
	option   int  // index into the document's options
	spelling int  // index of the spelling to keep visible
	sub      int  // index into the document's subcommands
	argument int  // index into the document's positional arguments
	exact    bool // the query typed this spelling exactly
	filtered bool // listed only because it is selected
	// highlights are where the query matched the description.
	highlights []search.Span
}

// The zero value is an option row.
type rowKind uint8

const (
	rowOption rowKind = iota
	rowSubcommand
	rowArgument
)

// subcommandRow builds the row for one listed subcommand.
func subcommandRow(r search.NamedResult) row {
	return row{kind: rowSubcommand, sub: r.Index, highlights: r.Highlights}
}

// isSubcommand reports whether the row lists a subcommand.
func (r row) isSubcommand() bool { return r.kind == rowSubcommand }

// rowState is how a row stands with respect to the selection.
type rowState uint8

const (
	stateAvailable rowState = iota
	stateSelected
	stateLocked
	stateReadOnly
)

// Default size used until the first window size message arrives.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// model is the picker's Bubble Tea model. Its methods take and return
// values, so every update yields a new state and old states stay intact.
type model struct {
	grammar     hmmctx.Grammar    // the command's grammar, for insertion facts
	probes      probeScope        // the Run call that owns approved probes
	probeCancel stdctx.CancelFunc // ends an in-flight probe when the session does
	mode        Mode
	command     string
	manual      string
	doc         domain.Document
	resolved    *hmmctx.Resolved // widget mode only
	renderer    RenderFunc       // the shared preview and acceptance path
	settings    search.Settings
	probe       *ProbeOffer
	reResolve   func(domain.Document) *hmmctx.Resolved
	probeUsed   bool
	probeRun    bool   // an approved probe is in flight on the list screen
	note        string // source-level note, such as a failed probe
	needsPath   bool   // the command takes one starting path before predicates
	locked      map[domain.OptionID]bool

	screen        screen
	width, height int
	argumentRows  int // space for expansion, fixed until the document or width changes

	query      textInput
	results    []search.Result
	subresults []search.NamedResult
	arguments  []search.NamedResult
	rows       []row
	highlight  int // index into rows; -1 when nothing is highlighted
	top        int // first visible row
	selection  []domain.SelectionItem
	path       string // starting path, kept for the session once confirmed
	notice     string // explanation shown in place, such as a blocked choice
	// expanded shows the current row's whole description, wrapped below
	// it in the list. It follows the highlight until turned off.
	expanded bool

	pend  pending
	field field

	viewer viewer.Model
	// viewerFrom is the screen the viewer returns to: the list, or the
	// value prompt when the visit started from it.
	viewerFrom screen

	line  *LinePreview // widget mode only; nil when there is no live line
	drawn string       // the line suffix the shell shows now

	done              bool
	outcome           Outcome
	acceptedSelection domain.Selection
	accepted          string
}

func newModel(s Session, probes probeScope) model {
	m := model{
		probes:    probes,
		mode:      s.Mode,
		command:   s.Command,
		manual:    s.Manual,
		renderer:  s.Render,
		probe:     s.Probe,
		reResolve: s.ReResolve,
		settings:  search.Settings{Fuzzy: s.Fuzzy},
		width:     defaultWidth,
		height:    defaultHeight,
		highlight: -1,
		locked:    map[domain.OptionID]bool{},
	}
	switch s.Mode {
	case ModeWidget:
		m.resolved = s.Resolved
		if s.Resolved != nil {
			m.grammar = s.Resolved.Grammar
			if s.Line != nil {
				m.line = s.Line
				m.width, m.height = s.Line.Width, s.Line.Height
				m.drawn = m.originalSuffix()
			}
		}
	case ModeStandalone:
		m.grammar = hmmctx.GrammarFor(s.Command)
	}
	if s.Doc == nil {
		m.screen = screenNoSource
	} else {
		m = m.withDocument(pickerDocument(*s.Doc), nil)
	}
	if s.Probe != nil && s.Probe.Preapproved {
		// Approved in advance, so the first view already shows the probe
		// running; Init launches it.
		m = m.approveProbe()
	}
	return m
}

// Keep the complete text for the viewer without changing the lookup snapshot.
func pickerDocument(doc domain.Document) domain.Document {
	scoped := func(o domain.Option) bool { return o.ID.Scope != "" }
	if slices.ContainsFunc(doc.Options, scoped) {
		doc.Options = slices.DeleteFunc(slices.Clone(doc.Options), scoped)
	}
	return doc
}

func (m model) withDocument(doc domain.Document, probeErr error) model {
	// Only the list can take consent while a document is available.
	needsConsent := m.offersProbe() && !m.probe.Preapproved
	switch {
	case probeErr == nil && (doc.HasEntries() || needsConsent):
		// What the previous document had selected and was collecting
		// no longer exists here.
		m.doc = doc
		m.argumentRows = m.argumentRowsWanted()
		m.selection = nil
		m.pend = pending{}
		m.field = field{}
		m.locked = map[domain.OptionID]bool{}
		if m.resolved != nil {
			m.locked = hmmctx.PresentOptionIDs(doc, m.resolved.Existing)
		}
		m.needsPath = m.mode == ModeStandalone && hmmctx.TakesStartingPath(m.command)
		m.screen = screenList
		return m.research()
	case doc.Text != "":
		m.doc = doc
		m.argumentRows = 0
		m.rows = nil
		m.results = nil
		m.subresults = nil
		m.arguments = nil
		m.highlight = -1
		if probeErr != nil {
			m.note = "The help output is incomplete (" + probeErr.Error() + "); it is shown read-only."
		}
		m.screen = screenViewer
		m.viewerFrom = screenList
		m.viewer = viewer.New(doc, viewer.FromBeginning(), viewer.ModeViewerOnly).WithSize(m.width, m.viewerHeight())
		return m
	default:
		if probeErr != nil {
			m.note = "The help probe failed: " + probeErr.Error()
		}
		m.screen = screenNoSource
		return m
	}
}

// withProbed installs what an approved probe produced. A widget line was
// interpreted without documentation, which leaves it read-only, so the
// entry point re-interprets it with the help the probe read. Should that
// fail, the first interpretation stays: it is the read-only one. A
// result with nothing to list, or a failure, keeps the list the probe
// was offered beside instead of replacing it with the viewer.
func (m model) withProbed(r probeResult) model {
	m.probeRun = false
	m.notice = ""
	doc := pickerDocument(r.doc)
	hasList := m.doc.HasEntries()
	switch {
	case r.err != nil && hasList:
		m.notice = "The help probe failed: " + r.err.Error()
		return m
	case r.err == nil && hasList && !doc.HasEntries():
		m.notice = "The probed help showed no options; the ones you have stay."
		return m
	}
	if r.err == nil && m.reResolve != nil {
		if res := m.reResolve(r.doc); res != nil {
			m.resolved = res
			m.grammar = res.Grammar
		}
	}
	return m.withDocument(doc, r.err)
}

// Init implements tea.Model.
func (m model) Init() tea.Cmd {
	if !m.probeApproved() {
		return nil
	}
	return func() tea.Msg { return startProbeMsg{} }
}

// Update implements tea.Model. The viewer receives every message while it
// is open; otherwise messages become typed actions before any logic runs.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	return next.withLine(cmd)
}

func (m model) update(msg tea.Msg) (model, tea.Cmd) {
	a := translate(msg)
	if a.kind == actStartProbe {
		// Whatever screen is showing by now, the preapproved probe
		// starts, unless the session has already ended.
		if m.done || !m.probeApproved() || m.probeCancel != nil {
			return m, nil
		}
		cancel, cmd := m.probes.start(m.probe.Run)
		m.probeCancel = cancel
		return m, cmd
	}
	if m.screen == screenViewer {
		if a := translate(msg); a.kind == actProbed {
			// A probe that finishes while the docs viewer is open is
			// installed rather than dropped: the viewer never acts on it.
			return m.withProbed(a.probe), nil
		}
		return m.updateViewer(msg)
	}
	before := m.screen
	beforeRun := m.probeRun
	m = m.apply(a)
	switch {
	case m.done:
		return m, tea.Quit
	case before != screenProbing && m.screen == screenProbing:
		// finish cancels the probe on every key-driven outcomes; Run
		// cancels and awaits it however else the session ends.
		cancel, cmd := m.probes.start(m.probe.Run)
		m.probeCancel = cancel
		return m, cmd
	case !beforeRun && m.probeRun:
		// An approved probe started from the list screen, which stays
		// visible while it runs.
		cancel, cmd := m.probes.start(m.probe.Run)
		m.probeCancel = cancel
		return m, cmd
	}
	return m, nil
}

func (m model) updateViewer(msg tea.Msg) (model, tea.Cmd) {
	if a := translate(msg); a.kind == actResize {
		m = m.resize(a.width, a.height)
	}
	v, _ := m.viewer.Update(msg)
	m.viewer = v.WithSize(m.width, m.viewerHeight())
	switch v.Outcome() {
	case viewer.OutcomeReturn:
		m.screen = m.viewerFrom
		return m.scroll(), nil
	case viewer.OutcomeCancel:
		return m.finish(OutcomeCancelled), tea.Quit
	}
	return m, nil
}

func (m model) apply(a action) model {
	switch a.kind {
	case actResize:
		return m.resize(a.width, a.height)
	case actCancel:
		return m.finish(OutcomeCancelled)
	case actProbed:
		return m.withProbed(a.probe)
	}
	switch m.screen {
	case screenList:
		return m.applyList(a)
	case screenEntry:
		return m.applyEntry(a)
	case screenNoSource:
		return m.applyNoSource(a)
	case screenProbing:
		if a.kind == actProbed {
			return m.withProbed(a.probe)
		}
	}
	return m
}

func (m model) resize(width, height int) model {
	m.width = max(width, 1)
	m.height = max(height, 1)
	m.argumentRows = m.argumentRowsWanted()
	if m.screen == screenViewer {
		m.viewer = m.viewer.WithSize(m.width, m.viewerHeight())
	}
	return m.scroll()
}

func (m model) finish(outcome Outcome) model {
	if m.probeCancel != nil {
		m.probeCancel()
	}
	m.probeRun = false
	m.done = true
	m.outcome = outcome
	return m
}

func (m model) result() Result {
	if m.outcome != OutcomeAccepted {
		return Result{Outcome: m.outcome}
	}
	return Result{
		Outcome:   OutcomeAccepted,
		Selection: m.acceptedSelection,
		Document:  m.doc,
		Resolved:  m.resolved,
		Text:      m.accepted,
	}
}

// --- option list ---

func (m model) applyList(a action) model {
	if a.kind == actIgnore {
		return m
	}
	// A pending probe offer on the list screen reads the first typed
	// answer while the query is empty; typing anything else dismisses
	// the offer and searches.
	if a.kind == actType && m.offersProbe() && m.query.text == "" {
		if consent(a.text) == answerYes {
			return m.approveProbe()
		}
		m.probeUsed = true
		if !m.doc.HasEntries() {
			return m.withDocument(m.doc, nil)
		}
	}
	m.notice = ""
	switch a.kind {
	case actType:
		m.query = m.query.insert(viewer.QueryText(a.text))
		return m.research()
	case actBackspace:
		if m.query.cursor == 0 {
			return m
		}
		m.query = m.query.backspace()
		return m.research()
	case actLeft:
		m.query = m.query.left()
		return m
	case actRight:
		m.query = m.query.right()
		return m
	case actUp:
		return m.move(-1)
	case actDown:
		return m.move(1)
	case actToggle:
		return m.toggle()
	case actEnter:
		return m.enter()
	case actDocs:
		return m.openViewer()
	case actExpand:
		m.expanded = true
		return m.scroll()
	case actCollapse:
		m.expanded = false
		return m.scroll()
	}
	return m
}

// research ranks the options for the current query and highlights the
// first result.
func (m model) research() model {
	m.results = search.Rank(m.query.text, m.doc, m.settings)
	m.arguments = search.RankArguments(m.query.text, m.doc, m.settings)
	m.subresults = nil
	if m.subcommandsOpen() {
		m.subresults = search.RankSubcommands(m.query.text, m.doc, m.settings)
	}
	m = m.rebuildRows()
	m.highlight = -1
	if len(m.results)+len(m.subresults)+len(m.arguments) > 0 {
		m.highlight = 0
		// Keep the usual first selectable choice on an empty search.
		if len(m.subresults) == 0 && len(m.results) > 0 && m.results[0].Tier == search.TierListed {
			m.highlight = len(m.arguments)
		}
	}
	m.top = 0
	return m.scroll()
}

// rebuildRows lists the ranked results, then any selected options the
// query filtered out, in selection order.
func (m model) rebuildRows() model {
	rows := make([]row, 0, len(m.results)+len(m.subresults)+len(m.arguments)+len(m.selection))
	for _, r := range m.subresults {
		rows = append(rows, subcommandRow(r))
	}
	args := m.arguments
	listed := make(map[domain.OptionID]bool, len(m.results))
	for _, r := range m.results {
		for len(args) > 0 && args[0].BeforeOption(r) {
			rows = append(rows, argumentRow(args[0]))
			args = args[1:]
		}
		rows = append(rows, row{option: r.Option, spelling: r.Spelling, exact: r.Tier == search.TierExact, highlights: r.Highlights})
		listed[m.doc.Options[r.Option].ID] = true
	}
	for _, arg := range args {
		rows = append(rows, argumentRow(arg))
	}
	for _, item := range m.selection {
		if listed[item.Option] {
			continue
		}

		i := m.optionIndex(item.Option)
		if i < 0 {
			continue
		}
		rows = append(rows, row{option: i, spelling: spellingIndex(m.doc.Options[i], item.Spelling), filtered: true})
	}
	m.rows = rows
	m.highlight = min(m.highlight, len(rows)-1)
	return m.scroll()
}

func argumentRow(r search.NamedResult) row {
	return row{kind: rowArgument, argument: r.Index, highlights: r.Highlights}
}

func (m model) optionIndex(id domain.OptionID) int {
	return slices.IndexFunc(m.doc.Options, func(o domain.Option) bool { return o.ID == id })
}

func spellingIndex(opt domain.Option, text string) int {
	return max(slices.IndexFunc(opt.Spellings, func(s domain.Spelling) bool { return s.Text == text }), 0)
}

func (m model) move(step int) model {
	if len(m.rows) == 0 {
		return m
	}
	if m.highlight < 0 {
		if step > 0 {
			m.highlight = 0
		}
		return m.scroll()
	}
	m.highlight = min(max(m.highlight+step, 0), len(m.rows)-1)
	return m.scroll()
}

// scroll keeps the highlight within the visible rows, counting the extra
// rows an expanded description takes below it.
func (m model) scroll() model {
	n := max(m.listCapacity()-m.expansionRows(), 1)
	if m.highlight >= 0 {
		if m.highlight < m.top {
			m.top = m.highlight
		}
		if m.highlight >= m.top+n {
			m.top = m.highlight - n + 1
		}
	}
	m.top = min(max(m.top, 0), max(len(m.rows)-n, 0))
	return m
}

func (m model) highlightedRow() (row, bool) {
	if m.highlight < 0 || m.highlight >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.highlight], true
}

func (m model) selectedIndex(id domain.OptionID) int {
	return slices.IndexFunc(m.selection, func(item domain.SelectionItem) bool { return item.Option == id })
}

// chosenSpelling is the spelling a row inserts: the exact spelling typed
// in the query, otherwise the first documented short alias, falling back
// to the first documented spelling.
func (m model) chosenSpelling(r row) string {
	if r.isSubcommand() {
		return m.doc.Subcommands[r.sub].Name
	}
	opt := m.doc.Options[r.option]
	if r.exact {
		return opt.Spellings[r.spelling].Text
	}
	for _, s := range opt.Spellings {
		if isShortAlias(s.Text) {
			return s.Text
		}
	}
	return opt.Spellings[0].Text
}

// isShortAlias reports a single dash followed by exactly one character.
func isShortAlias(s string) bool {
	rest, ok := strings.CutPrefix(s, "-")
	if !ok || rest == "" || strings.HasPrefix(rest, "-") {
		return false
	}
	return utf8.RuneCountInString(rest) == 1
}

func (m model) state(r row) rowState {
	if r.kind == rowArgument {
		return stateReadOnly
	}
	if r.isSubcommand() {
		return stateAvailable
	}
	opt := m.doc.Options[r.option]
	switch {
	case m.locked[opt.ID]:
		return stateLocked
	case m.selectedIndex(opt.ID) >= 0:
		return stateSelected
	}
	sp, _ := opt.FindSpelling(m.chosenSpelling(r))
	if compose.Refusal(opt, sp) != "" {
		return stateReadOnly
	}
	if !m.grammar.Insertable(sp.Text) {
		return stateReadOnly
	}
	return stateAvailable
}

func needsValue(sp domain.Spelling) bool {
	return sp.Arity == domain.ArityRequired
}

func (m model) editable() bool {
	return m.mode != ModeWidget || m.resolved.Editable
}

// subcommandsOpen reports whether the list shows the command's
// subcommands: always standalone, and in the widget when a subcommand
// word could be typed next and the line can take an edit at all.
func (m model) subcommandsOpen() bool {
	if m.mode != ModeWidget || m.resolved == nil {
		return true
	}
	return m.editable() && m.resolved.SubcommandPositionOpen()
}

func (m model) readOnlyNotice() string {
	return "Read-only: " + m.resolved.Reason
}

// toggle removes the highlighted option from the selection, discarding
// its value, or starts adding it at the end. A highlighted subcommand
// is chosen outright: selecting it inserts its name.
func (m model) toggle() model {
	r, ok := m.highlightedRow()
	if !ok || r.kind == rowArgument {
		return m
	}
	if r.isSubcommand() {
		return m.acceptSubcommand(r)
	}
	if i := m.selectedIndex(m.doc.Options[r.option].ID); i >= 0 {
		m.selection = slices.Delete(slices.Clone(m.selection), i, i+1)
		return m.rebuildRows()
	}
	return m.begin(r, originToggle)
}

// enter accepts the selection, or the highlighted option when nothing is
// selected. With neither, it does nothing. A highlighted subcommand is
// chosen outright.
func (m model) enter() model {
	if len(m.selection) > 0 {
		return m.accept()
	}
	r, ok := m.highlightedRow()
	if !ok || r.kind == rowArgument {
		return m
	}
	if r.isSubcommand() {
		return m.acceptSubcommand(r)
	}
	return m.begin(r, originAccept)
}

// acceptSubcommand finishes the session with the subcommand's name,
// and refuses on a line that cannot take an edit, the way an option
// does.
func (m model) acceptSubcommand(r row) model {
	return m.acceptSelection(m.subcommandSelection(r))
}

func (m model) subcommandSelection(r row) domain.Selection {
	sel := m.selectionWith(m.selection, m.path)
	sel.Subcommand = m.doc.Subcommands[r.sub].Name
	return sel
}

// begin starts adding an option. Locked, read-only and conflicting
// choices are refused with an explanation. A starting path, then a value,
// is collected first when needed.
func (m model) begin(r row, o origin) model {
	opt := m.doc.Options[r.option]
	spelling := m.chosenSpelling(r)
	if m.locked[opt.ID] {
		m.notice = spelling + " is already in the line and stays as typed"
		return m
	}
	if !m.editable() {
		m.notice = m.readOnlyNotice()
		return m
	}
	sp, _ := opt.FindSpelling(spelling)
	item := domain.SelectionItem{Option: opt.ID, Spelling: spelling}
	if _, err := m.render(append(slices.Clip(m.selection), item), m.path); err != nil {
		var ce *compose.Error
		if !errors.As(err, &ce) || ce.Kind != compose.ErrValue || !needsValue(sp) {
			m.notice = err.Error()
			return m
		}
	}
	p := pending{option: r.option, spelling: spelling, origin: o}
	switch {
	case m.needsPath && m.path == "":
		return m.openEntry(p, entryPath)
	case needsValue(sp):
		return m.openEntry(p, entryValue)
	}
	return m.commit(p, "")
}

func (m model) openEntry(p pending, kind entryKind) model {
	m.pend = p
	m.field = field{kind: kind}
	if kind == entryValue {
		m.field.presets = m.doc.Options[p.option].Suggestions(p.spelling)
	}
	m.screen = screenEntry
	m.notice = ""
	return m
}

// commit appends a confirmed choice to the selection, then returns to the
// list or accepts, depending on the key that started it.
func (m model) commit(p pending, value string) model {
	item := domain.SelectionItem{Option: m.doc.Options[p.option].ID, Spelling: p.spelling, Value: value}
	m.selection = append(slices.Clip(m.selection), item)
	m.screen = screenList
	m.field = field{}
	m.notice = ""
	m = m.rebuildRows()
	if p.origin == originAccept {
		return m.accept()
	}
	return m
}

// accept finishes the session with the current selection, or explains in
// place why it cannot.
func (m model) accept() model {
	return m.acceptSelection(m.selectionWith(m.selection, m.path))
}

func (m model) acceptSelection(sel domain.Selection) model {
	if !m.editable() {
		m.notice = m.readOnlyNotice()
		return m
	}
	text, err := m.renderer(m.mode, m.doc, m.resolved, sel)
	if err != nil {
		m.notice = err.Error()
		return m
	}
	m.accepted = text
	m.acceptedSelection = sel
	return m.finish(OutcomeAccepted)
}

// openViewer starts a fresh viewer visit at the highlighted option's
// excerpt, or at the beginning. The picker's own state stays untouched.
func (m model) openViewer() model {
	var ex domain.Span
	if r, ok := m.highlightedRow(); ok {
		switch r.kind {
		case rowArgument:
			ex = m.doc.Arguments[r.argument].Excerpt
		case rowOption:
			ex = m.doc.Options[r.option].Excerpt
		}
	}
	return m.showDocs(ex)
}

// showDocs opens the viewer at ex, or at the beginning when ex is empty,
// and remembers the screen to return to.
func (m model) showDocs(ex domain.Span) model {
	start := viewer.FromBeginning()
	if ex.End > ex.Start {
		start = viewer.AtExcerpt(ex)
	}
	m.viewer = viewer.New(m.doc, start, viewer.ModeEmbedded).WithSize(m.width, m.viewerHeight())
	m.viewerFrom = m.screen
	m.screen = screenViewer
	return m
}

// --- value and path entry ---

func (m model) applyEntry(a action) model {
	switch a.kind {
	case actType:
		m.field = m.field.typed(a.text)
		m.notice = ""
	case actBackspace:
		m.field = m.field.backspace()
		m.notice = ""
	case actLeft:
		m.field = m.field.left()
	case actRight:
		m.field = m.field.right()
	case actUp:
		m.field = m.field.cycle(-1)
	case actDown:
		m.field = m.field.cycle(1)
	case actDocs:
		return m.showDocs(m.doc.Options[m.pend.option].Excerpt)
	case actEnter:
		return m.confirm()
	}
	// Tab is inactive during entry.
	return m
}

func (m model) confirm() model {
	value := m.field.current()
	switch m.field.kind {
	case entryPath:
		if value == "" {
			m.notice = "Enter a starting path; hmm never invents one"
			return m
		}
		if _, err := m.render(m.selection, value); err != nil {
			m.notice = err.Error()
			return m
		}
		m.path = value
		sp, _ := m.doc.Options[m.pend.option].FindSpelling(m.pend.spelling)
		if needsValue(sp) {
			return m.openEntry(m.pend, entryValue)
		}
		return m.commit(m.pend, "")
	case entryValue:
		item := domain.SelectionItem{Option: m.doc.Options[m.pend.option].ID, Spelling: m.pend.spelling, Value: value}
		if _, err := m.render(append(slices.Clip(m.selection), item), m.path); err != nil {
			m.notice = err.Error()
			return m
		}
		return m.commit(m.pend, value)
	}
	return m
}

// --- missing documentation ---

// answer is a reply at the probe consent prompt.
type answer uint8

const (
	answerNone answer = iota
	answerYes
	answerNo
)

// consent reads typed text at the consent prompt: only a literal y or Y
// approves, n or N declines, and anything else is no answer.
func consent(text string) answer {
	switch text {
	case "y", "Y":
		return answerYes
	case "n", "N":
		return answerNo
	}
	return answerNone
}

func (m model) offersProbe() bool {
	return m.probe != nil && !m.probeUsed
}

// approveProbe marks the offered probe approved: the no-source screen
// gives way to the probing screen, and the list stays visible while the
// probe runs. Update launches it on the change.
func (m model) approveProbe() model {
	if !m.offersProbe() {
		return m
	}
	m.probeUsed = true
	switch m.screen {
	case screenNoSource:
		m.screen = screenProbing
	default:
		// The list, or the viewer a text-only document opens on, stays
		// visible while the probe runs.
		m.probeRun = true
		m.notice = "Running " + m.probe.commandLine() + " ..."
	}
	return m
}

// probeApproved reports a probe approved but not yet finished: the
// probing screen, or a run beside the list.
func (m model) probeApproved() bool {
	return m.probe != nil && (m.screen == screenProbing || m.probeRun)
}

func (m model) applyNoSource(a action) model {
	switch a.kind {
	case actEnter:
		return m.finish(OutcomeNoSource)
	case actType:
		if !m.offersProbe() {
			return m
		}
		switch consent(a.text) {
		case answerYes:
			return m.approveProbe()
		case answerNo:
			return m.finish(OutcomeNoSource)
		}
	}
	return m
}

// --- composition ---

// render composes items with the given starting path through the shared
// preview and acceptance path.
func (m model) render(items []domain.SelectionItem, path string) (string, error) {
	return m.renderer(m.mode, m.doc, m.resolved, m.selectionWith(items, path))
}

func (m model) selectionWith(items []domain.SelectionItem, path string) domain.Selection {
	return domain.Selection{Command: m.command, Path: path, Items: slices.Clone(items)}
}
