package app

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// focusRestoreTarget stores logical UI identity only. MyGo's Modal restores
// the exact prior control when it still exists; the keyboard pane is the
// fallback when that control disappeared during command execution.
type focusRestoreTarget struct {
	app  *app
	pane string
}

// paletteShellRun follows one command started with the ! mode. It outlives
// the palette: closing the window never cancels the command, and reopening it
// shows the command's progress or result until it is dismissed.
type paletteShellRun struct {
	app       *app
	entryID   uint64
	line      string
	cancelled bool
}

func (r paletteShellRun) active() bool { return r.app != nil && r.entryID != 0 }

// entry finds the run's command-log record; false once the log dropped it.
func (r paletteShellRun) entry() (repository.CommandEntry, bool) {
	if !r.active() {
		return repository.CommandEntry{}, false
	}
	return r.app.commandLog.Entry(r.entryID)
}

type commandPaletteState struct {
	history paletteHistoryState
	open    bool
	// terminal is the palette of the terminals (terminal_palette.go).
	terminal     bool
	query        string
	selected     int
	scroll       *ui.ScrollState
	search       ui.Element
	restore      focusRestoreTarget
	recent       []commandID
	pinned       []commandID
	shellRun     paletteShellRun
	shellHistory []string
	uses         map[commandID]int
	// target is the commit whose actions the palette lists; commitSearch is the
	// Git search behind the # mode and a pasted hash.
	target       *paletteCommitTarget
	commitSearch paletteCommitSearch
	historyPos   int
	// filesChangedOnly limits the / list to changed files.
	filesChangedOnly bool
	// hintsOpen unfolds the list of mode characters; it starts folded.
	hintsOpen bool
	// recentOpen unfolds the list of what was run or searched before; it starts
	// folded.
	recentOpen bool
	// folded holds the empty list's sections the user folded away.
	folded          map[string]bool
	historyDraft    string
	actionIndex     int
	notice          string
	revealSelection bool
	// topID is the first candidate of the last frame. When results arrive late
	// or re-rank and the first one changes, the list returns to the top.
	topID commandID
}

func (s *shell) commandContext() commandContext {
	return commandContext{Shell: s, App: s.activeApp()}
}

// openCommandPalette opens only over ordinary application content. Existing
// safety forms and confirmations always keep the top-most interaction scope.
func (s *shell) openCommandPalette() {
	if s.activeTab().isTerminals() {
		s.openTerminalPalette()
		return
	}
	s.openCommandPaletteWithQuery("")
}

// paletteOnlyTerminals says the page in front has no repository to search.
func (s *shell) paletteOnlyTerminals() bool {
	t := s.activeTab()
	return t != nil && !t.repository()
}

func (s *shell) openCommandPaletteWithQuery(query string) {
	if s == nil || s.palette.open || s.activity.open {
		return
	}
	// The Home picker has no workspace to search, so the palette stays closed,
	// but for the terminals, which are those of every repository.
	if s.paletteOnlyTerminals() && !s.palette.terminal && !strings.HasPrefix(query, "$") {
		return
	}
	a := s.activeApp()
	if a != nil && a.paletteBlocked() {
		// Say why nothing opened, rather than ignoring the click or the key.
		a.notifyTranslated("info", tr("Command Palette is unavailable"),
			trf("Close %s first, then open the Command Palette again.", a.paletteBlockReason()))
		return
	}
	s.palette.open = true
	if entry, ok := s.palette.shellRun.entry(); !ok || !entry.Running {
		// Output left over from an earlier command is not shown again.
		s.palette.shellRun = paletteShellRun{}
	}
	s.loadPaletteState()
	s.loadPaletteHistory(a)
	if !s.palette.history.loadFailed {
		s.syncPaletteHistoryRecents()
	}
	s.palette.history.open = false
	s.palette.history.lastQuery = ""
	s.palette.target = nil
	s.palette.historyPos = -1
	s.palette.actionIndex = 0
	s.palette.query = query
	if query == "/" {
		s.palette.filesChangedOnly = false
	}
	s.palette.selected = 0
	s.palette.notice = ""
	s.palette.revealSelection = true
	scrollToTop(s.palette.scroll)
	s.palette.restore = focusRestoreTarget{}
	if a != nil {
		pane := a.keyboardLastPane
		if a.keyWindow != nil {
			pane = a.focusedKeyboardPane()
		}
		s.palette.restore = focusRestoreTarget{app: a, pane: pane}
	}
	s.invalidate()
}

func (s *shell) closeCommandPalette(restore bool) {
	if s == nil || !s.palette.open {
		return
	}
	if s.palette.target == nil && !s.palette.history.open && !s.palette.terminal {
		s.rememberPaletteQuery(s.activeApp(), s.palette.query)
	}
	s.palette.open = false
	s.palette.history.open = false
	s.palette.target = nil
	if search := &s.palette.commitSearch; search.cancel != nil {
		search.cancel()
		*search = paletteCommitSearch{token: search.token}
	}
	if run := s.palette.shellRun; run.app != nil {
		run.app.paletteOutputVisible.Store(false)
		// A finished command's output is cleared with the window; one still
		// running stays until it ends (it is in the command log either way).
		if entry, ok := run.entry(); !ok || !entry.Running {
			s.palette.shellRun = paletteShellRun{}
		}
	}
	s.palette.query = ""
	s.palette.selected = 0
	s.palette.notice = ""
	if restore && s.palette.restore.app != nil && !s.palette.restore.app.modalOpen() {
		a := s.palette.restore.app
		if s.activeApp() == a && s.palette.restore.pane != "" {
			// finishKeyboardFrame falls back to the section's primary pane if
			// this identity was removed while the palette was open.
			a.keyboardFocus = s.palette.restore.pane
		}
	}
	if a := s.paletteTerminals(); restore && a != nil && s.activeTab().isTerminals() && !a.modalOpen() && !s.activeApp().modalOpen() {
		// The page's shells are those of another app, with the keyboard its own.
		if active := a.activeTerminal(); active != nil {
			a.keyboardFocus = fmt.Sprintf("terminal-%d", active.id)
		}
	}
	s.palette.terminal = false
	s.palette.restore = focusRestoreTarget{}
	s.invalidate()
}

func (s *shell) rememberCommand(id commandID) {
	s.loadPaletteHistory(s.activeApp())
	if s.palette.history.Paused || s.palette.history.loadFailed {
		return
	}
	recent := make([]commandID, 0, 20)
	recent = append(recent, id)
	for _, existing := range s.palette.recent {
		if existing != id && len(recent) < 20 {
			recent = append(recent, existing)
		}
	}
	s.palette.recent = recent
	if s.palette.uses == nil {
		s.palette.uses = make(map[commandID]int)
	}
	s.palette.uses[id]++
	s.trimCommandUses()
	s.savePaletteState()
}

func commandIDsToStrings(ids []commandID) []string {
	out := make([]string, len(ids))
	for index, id := range ids {
		out[index] = string(id)
	}
	return out
}

// loadPaletteState reads the persisted pins, recents and shell history from
// the active workspace's settings.
func (s *shell) loadPaletteState() {
	a := s.activeApp()
	if a == nil {
		return
	}
	toIDs := func(values []string) []commandID {
		ids := make([]commandID, len(values))
		for index, value := range values {
			ids[index] = commandID(value)
		}
		return ids
	}
	s.palette.pinned = toIDs(a.settings.PinnedCommands)
	s.palette.recent = toIDs(a.settings.RecentCommands)
	s.palette.shellHistory = append([]string(nil), a.settings.ShellHistory...)
	s.palette.uses = make(map[commandID]int, len(a.settings.CommandUses))
	for id, count := range a.settings.CommandUses {
		s.palette.uses[commandID(id)] = count
	}
}

// savePaletteState stores the pins, recents and shell history beside the
// other preferences so they survive a restart.
func (s *shell) savePaletteState() {
	a := s.activeApp()
	if a == nil {
		return
	}
	a.settings.PinnedCommands = normalizeCommandList(commandIDsToStrings(s.palette.pinned), 50)
	a.settings.RecentCommands = normalizeCommandList(commandIDsToStrings(s.palette.recent), 20)
	a.settings.ShellHistory = normalizeCommandList(s.palette.shellHistory, 50)
	a.settings.CommandUses = nil
	if len(s.palette.uses) > 0 {
		a.settings.CommandUses = make(map[string]int, len(s.palette.uses))
		for id, count := range s.palette.uses {
			a.settings.CommandUses[string(id)] = count
		}
	}
	copyPreferences := func(settings *appSettings) {
		settings.PinnedCommands = a.settings.PinnedCommands
		settings.RecentCommands = a.settings.RecentCommands
		settings.ShellHistory = a.settings.ShellHistory
		settings.CommandUses = a.settings.CommandUses
	}
	copyPreferences(&s.settings)
	for _, tab := range s.tabs {
		if tab != nil && tab.app != nil {
			copyPreferences(&tab.app.settings)
		}
	}
	if a.dataDir() != "" {
		a.saveSettings()
	}
}

// rememberShellLine records a ! command line, newest first.
func (s *shell) rememberShellLine(line string) {
	s.rememberShellLineAs(line, "commands/run-line")
}

func (s *shell) rememberShellLineAs(line string, id commandID) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	s.recordPaletteHistory(s.activeApp(), paletteHistoryEntry{Kind: paletteHistoryShell, Text: line, Command: id})
	if s.palette.history.Paused || s.palette.history.loadFailed {
		return
	}
	s.palette.shellHistory = normalizeCommandList(append([]string{line}, s.palette.shellHistory...), 50)
	s.palette.historyPos = -1
	s.savePaletteState()
}

// recallShellLine moves through the ! history: older with delta 1, newer with
// -1. Moving past the newest entry restores what was being typed.
func (s *shell) recallShellLine(delta int) {
	history := s.palette.shellHistory
	if len(history) == 0 {
		return
	}
	if s.palette.historyPos < 0 {
		if delta < 0 {
			return
		}
		_, s.palette.historyDraft = commandQueryMode(s.palette.query)
	}
	next := s.palette.historyPos + delta
	switch {
	case next < 0:
		s.palette.historyPos = -1
		s.palette.query = "!" + s.palette.historyDraft
	case next >= len(history):
		return
	default:
		s.palette.historyPos = next
		s.palette.query = "!" + history[next]
	}
	s.palette.selected = 0
}

// invokeCommand is shared by palette and Command Catalog-backed cards. It
// re-resolves the current tab and command state; no row callback is retained.
func (s *shell) invokeCommand(id commandID) commandInvokeResult {
	return s.invokeCommandAction(id, 0)
}

func (s *shell) invokeCommandAction(id commandID, action int) commandInvokeResult {
	if s == nil {
		return commandInvokeResult{Status: commandInvokeUnknown, Reason: "The window is unavailable"}
	}
	ctx := s.commandContext()
	paletteOpen, query, target := s.palette.open, s.palette.query, s.palette.target
	result := s.catalogFor(ctx).InvokeAction(ctx, id, action)
	if !result.Accepted() {
		if s.palette.open {
			s.palette.notice = tr(result.Reason)
		}
		return result
	}
	if paletteOpen && !strings.HasPrefix(string(id), terminalGoPrefix) && !strings.HasPrefix(string(id), terminalCommandPrefix) {
		if target == nil {
			s.rememberPaletteQuery(ctx.App, query)
		}
		mode, _ := commandQueryMode(query)
		if mode != '!' && result.Label != "" && !strings.HasPrefix(string(id), "commits/guide/") &&
			id != "history/search-typed-code-changes" {
			entry := paletteHistoryEntry{Kind: paletteHistoryCommand, Text: paletteHistoryLabel(id, result.Label, action), Command: id, Query: query, Action: action}
			if target != nil {
				entry.Commit = &target.commit
			} else if picked := s.palette.target; strings.HasPrefix(string(id), "history/commit/") && picked != nil {
				entry.Commit = &picked.commit
			}
			s.recordPaletteHistory(ctx.App, entry)
		}
		s.rememberCommand(id)
	}
	if s.palette.open && !result.KeepOpen {
		s.closeCommandPalette(true)
	}
	return result
}

func (s *shell) commandPaletteCandidates() []commandCandidate {
	ctx := s.commandContext()
	hints := commandSearchHints{Recent: s.palette.recent, Pinned: s.palette.pinned, Uses: s.palette.uses}
	if s.palette.target != nil {
		hints.Mode = 'a'
	} else if s.palette.terminal {
		hints.Mode = terminalPaletteMode
	}
	return s.catalogFor(ctx).SearchWith(ctx, s.palette.query, hints)
}

// togglePinnedCommand pins or unpins a command for the rest of the session;
// pinned commands lead the empty-query list.
func (s *shell) togglePinnedCommand(id commandID) {
	for index, existing := range s.palette.pinned {
		if existing == id {
			s.palette.pinned = append(s.palette.pinned[:index:index], s.palette.pinned[index+1:]...)
			s.savePaletteState()
			return
		}
	}
	s.palette.pinned = append(s.palette.pinned, id)
	s.savePaletteState()
}

// commandPaletteSection names the empty-query section a candidate belongs to.
func commandPaletteSection(candidate commandCandidate) string {
	if candidate.Section != "" {
		return candidate.Section
	}
	switch candidate.emptyRank {
	case -1:
		return "Pinned"
	case 0:
		return "Suggested"
	case 1:
		return "Recent"
	case 2:
		return "Navigation"
	}
	return ""
}

// commandLabelSpans bolds the matched characters of a label. Offsets that do
// not fall on rune boundaries are ignored rather than splitting a character.
func commandLabelSpans(label string, ranges []textRange, color, matched st.Color) []ui.Span {
	spans := make([]ui.Span, 0, 2*len(ranges)+1)
	position := 0
	for _, r := range ranges {
		if r.Start < position || r.End > len(label) || r.Start >= r.End ||
			!utf8.RuneStart(label[r.Start]) || (r.End < len(label) && !utf8.RuneStart(label[r.End])) {
			continue
		}
		if r.Start > position {
			spans = append(spans, ui.Span{Text: label[position:r.Start], Style: st.Of(st.TextColor(color), st.FontWeight(600))})
		}
		spans = append(spans, ui.Span{Text: label[r.Start:r.End], Style: st.Of(st.TextColor(matched), st.FontWeight(800))})
		position = r.End
	}
	if position < len(label) {
		spans = append(spans, ui.Span{Text: label[position:], Style: st.Of(st.TextColor(color), st.FontWeight(600))})
	}
	return spans
}

func commandIconSVG(icon commandKind) *ui.SVG {
	switch icon {
	case commandIconNavigation:
		return openRepoIcon
	case commandIconFetch:
		return fetchIcon
	case commandIconPull:
		return pullIcon
	case commandIconPush:
		return pushIcon
	case commandIconRefresh:
		return refreshIcon
	case commandIconTerminal:
		return terminalIcon
	case commandIconLog:
		return logIcon
	case commandIconSettings:
		return settingsIcon
	case commandIconHelp:
		return keyboardIcon
	case commandIconCommit:
		return commitIcon
	case commandIconContinue:
		return continueIcon
	case commandIconActivity:
		return historyIcon
	case commandIconCustom:
		return commandIcon
	default:
		return commandIcon
	}
}

func (s *shell) commandPaletteView() {
	modalOverlay(func() bool { return s.palette.open }, s.commandPaletteDialog)
}

// paletteDialog is what the open palette's view keeps: the candidates of the
// state as last changed, and the row the pointer is on.
type paletteDialog struct {
	shell      *shell
	hovered    *ui.Signal[commandID]
	revision   int
	read       bool
	candidates []commandCandidate
	// folded are the headings left standing for the sections folded away.
	folded []paletteFold
}

// fold takes the rows of the sections the user folded out of the empty list,
// and remembers where each stood so that its heading stays to unfold it.
func (d *paletteDialog) fold() {
	s := d.shell
	if len(s.palette.folded) == 0 || s.paletteListMode() != 0 || strings.TrimSpace(s.palette.query) != "" || s.palette.target != nil {
		return
	}
	kept := d.candidates[:0:0]
	previous := ""
	for _, c := range d.candidates {
		section := commandPaletteSection(c)
		if section == "" || !s.palette.folded[section] {
			kept = append(kept, c)
			previous = ""
			continue
		}
		if section != previous {
			d.folded = append(d.folded, paletteFold{at: len(kept), section: section})
			previous = section
		}
	}
	d.candidates = kept
}

type paletteFold struct {
	at      int
	section string
}

// results lists the candidates once for each change of state.
func (d *paletteDialog) results() []commandCandidate {
	revision := uiRevision().Get()
	if !d.read || d.revision != revision {
		d.read, d.revision = true, revision
		d.candidates = nil
		d.folded = nil
		if !d.shell.palette.history.open && d.shell.palette.open {
			d.candidates = d.shell.commandPaletteCandidates()
			d.fold()
		}
	}
	return d.candidates
}

// follow is the palette's upkeep after a change of state: the commit search
// behind the query, and a chosen row that is still one of the results.
func (d *paletteDialog) follow() {
	s := d.shell
	if !s.palette.open {
		return
	}
	if run := s.palette.shellRun; run.app != nil {
		run.app.paletteOutputVisible.Store(s.paletteShowsShellOutput())
	}
	if s.palette.history.open {
		return
	}
	key, loading := s.palette.commitSearch.key, s.palette.commitSearch.loading
	s.ensureCommitSearch(s.activeApp())
	if key != s.palette.commitSearch.key || loading != s.palette.commitSearch.loading {
		redraw()
		return
	}
	candidates := d.results()
	selected := min(max(s.palette.selected, 0), max(len(candidates)-1, 0))
	changed := selected != s.palette.selected
	s.palette.selected = selected
	top := commandID("")
	if len(candidates) > 0 {
		top = candidates[0].ID
	}
	if top != s.palette.topID {
		s.palette.topID = top
		if selected == 0 {
			// File and commit results come in after typing and can re-rank: the
			// best match stays in view without the list being scrolled by hand.
			scrollToTop(s.palette.scroll)
		}
	}
	if changed {
		redraw()
	}
}

// mode is the mode character of the query, 'a' while a commit's actions are
// listed.
func (s *shell) paletteListMode() byte {
	if s.palette.target != nil {
		return 'a'
	}
	if s.palette.terminal {
		return terminalPaletteMode
	}
	mode, _ := commandQueryMode(s.palette.query)
	return mode
}

// paletteBack steps back out of a commit's actions, or of the history's
// states, before it closes the palette.
func (s *shell) paletteBack() {
	if s.palette.history.open {
		switch {
		case s.palette.history.multi:
			s.palette.history.multi = false
			s.palette.history.selected = nil
		default:
			s.togglePaletteHistory(false)
		}
		return
	}
	if s.palette.target != nil {
		s.closeCommitActions()
		return
	}
	s.closeCommandPalette(true)
}

func (d *paletteDialog) jump(delta int) {
	s, candidates := d.shell, d.results()
	if len(candidates) == 0 {
		return
	}
	s.palette.selected = min(max(s.palette.selected+delta, 0), len(candidates)-1)
	s.palette.actionIndex = 0
	s.palette.revealSelection = true
	s.palette.notice = ""
}

func (d *paletteDialog) move(delta int) {
	s, candidates := d.shell, d.results()
	if s.paletteListMode() == '!' && len(s.palette.shellHistory) > 0 {
		// Up and Down move between the rows. They walk the shell history
		// only while one of its lines is shown, or from the first row of
		// an empty line.
		_, typed := commandQueryMode(s.palette.query)
		if s.palette.historyPos >= 0 || (strings.TrimSpace(typed) == "" && delta < 0 && s.palette.selected == 0) {
			s.recallShellLine(-delta)
			return
		}
	}
	if len(candidates) == 0 {
		return
	}
	s.palette.actionIndex = 0
	s.palette.selected = (s.palette.selected + delta + len(candidates)) % len(candidates)
	s.palette.revealSelection = true
	s.palette.notice = ""
}

// chosen is the candidate the keys act on.
func (d *paletteDialog) chosen() (commandCandidate, bool) {
	candidates, selected := d.results(), d.shell.palette.selected
	if selected < 0 || selected >= len(candidates) {
		return commandCandidate{}, false
	}
	return candidates[selected], true
}

func (d *paletteDialog) invokeSelected() {
	candidate, ok := d.chosen()
	if !ok || d.shell.paletteShowsShellOutput() {
		return
	}
	d.shell.invokeCommandAction(candidate.ID, d.shell.palette.actionIndex)
}

func (d *paletteDialog) cycleAction() {
	candidate, ok := d.chosen()
	if !ok {
		return
	}
	if count := len(candidate.ActionLabels); count > 0 {
		d.shell.palette.actionIndex = (d.shell.palette.actionIndex + 1) % (count + 1)
	}
}

func (d *paletteDialog) pinSelected() {
	if candidate, ok := d.chosen(); ok && !d.shell.palette.terminal {
		d.shell.togglePinnedCommand(candidate.ID)
	}
}

// keys are the keys of the result list, on the field and anywhere else in the
// dialog.
func (d *paletteDialog) keys(bind func(mods ui.Modifiers, key ui.Key, run func())) {
	bind(0, ui.KeyUp, func() { d.move(-1) })
	bind(0, ui.KeyDown, func() { d.move(1) })
	bind(0, ui.KeyPageUp, func() { d.jump(-8) })
	bind(0, ui.KeyPageDown, func() { d.jump(8) })
	bind(0, ui.KeyTab, d.cycleAction)
	bind(ui.Ctrl, ui.KeyB, d.pinSelected)
	bind(0, ui.KeyEscape, d.shell.paletteBack)
}

// paletteRadius is the theme's corner, plus delta.
func paletteRadius(delta float32) st.Attr {
	return themed(func(t *ui.Theme) st.Attr { return st.Radius(chromeRadius(t.Radius + delta)) })
}

func (s *shell) commandPaletteDialog() {
	d := &paletteDialog{shell: s, hovered: ui.NewSignal(commandID(""))}
	ui.Watch(func() int { return uiRevision().Get() }, func(_, _ int) { d.follow() })
	back := modalBackdrop()
	modalEnter(back)
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Command Palette")).
			Style(st.Width(720), st.MaxWidth(st.Percent(94)), st.Height(570), st.MaxHeight(st.Percent(88)),
				st.Padding(18), st.Gap(12), st.Background(st.Palette.Background),
				st.BorderWidth(1), st.BorderColor(st.Palette.Border), paletteRadius(4))
		panel.OnPressOutside(handler(func() {
			// A question asked from the palette is a dialog over it: a press in
			// that dialog is outside the palette's panel but is not meant to close it.
			if a := s.activeApp(); a != nil && a.confirm != nil {
				return
			}
			s.closeCommandPalette(true)
		}))
		panel.Children(func() {
			ui.DynamicOn(live(func() bool { return s.palette.history.open }), func(history bool) {
				if history {
					s.paletteHistoryHeader()
					s.paletteHistoryView()
					back.OverlayShortcut(0, ui.KeyEscape, handler(s.paletteBack))
					return
				}
				ui.DynamicOn(live(func() bool { return s.palette.terminal }), func(bool) { d.searchView(back) })
			})
		})
	})
}

func (d *paletteDialog) header() {
	s := d.shell
	ui.Row().Style(st.Align(st.Center), st.Gap(10)).Children(func() {
		ui.Icon(searchIcon).Style(st.FontSize(20), st.TextColor(st.Palette.Accent))
		ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
			ui.Text(live(func() string { return paletteTitle(s.palette.query, s.palette.target != nil) })).
				Style(st.FontSize(19), st.FontWeight(st.Bold))
			ui.Text(live(func() string {
				if target := s.palette.target; target != nil {
					return trf("Actions for %s — %s", target.commit.ShortHash, target.commit.Subject)
				}
				return tr("Search navigation and actions for the current workspace") + " · " + cmdShortcutChord() + "+Shift+P"
			})).Style(st.TextColor(st.Palette.TextMuted), smallText(1), st.SingleLine(true))
		})
		iconButton("Close Command Palette", "Escape", closeIcon, nil, func() { s.closeCommandPalette(true) })
	})
}

// queryEdited is what follows the user's typing.
func (s *shell) paletteQueryEdited() {
	if entry, ok := s.palette.shellRun.entry(); ok && !entry.Running {
		// Typing again brings the result list back.
		s.palette.shellRun = paletteShellRun{}
	}
	s.palette.historyPos = -1
	s.palette.actionIndex = 0
	s.palette.selected = 0
	scrollToTop(s.palette.scroll)
	s.palette.revealSelection = true
	s.palette.notice = ""
}

func (d *paletteDialog) searchView(back ui.Element) {
	s := d.shell
	terminals := ui.Untrack(func() bool { return s.palette.terminal })
	if !terminals {
		d.header()
	}
	query := bindFunc(func() string { return s.palette.query }, func(v string) {
		// A lone ! asks to run a command: the prompt for one opens, not a mode
		// of the palette.
		if s.palette.terminal {
			s.palette.query = v
			s.paletteQueryEdited()
			return
		}
		if s.paletteOnlyTerminals() && !strings.HasPrefix(v, "$") {
			v = "$" + v
		}
		if v == "!" && !strings.HasPrefix(s.palette.query, "!") {
			if app := s.activeApp(); app != nil && app.state == stateReady {
				s.closeCommandPalette(true)
				app.openCommandPrompt()
				return
			}
		}
		s.palette.query = v
		s.paletteQueryEdited()
	})
	input := textInput(query).Placeholder(live(func() string {
		if s.palette.terminal {
			return tr("Type a command…")
		}
		return searchPlaceholder(s.palette.target != nil)
	})).Search()
	input.OnSubmit(handler(d.invokeSelected))
	field := recordedField(input.Element)
	field.Label(tr("Search commands")).AutoFocus().Ref(&s.palette.search)
	// The command Enter runs is logged itself.
	field.DescribeShortcut(ui.ShortcutDescriptor{AlreadyRecorded: true}, 0, ui.KeyEnter)
	// Given after the keyboard stop's own keys, so these come first. The
	// field consumes Enter for submission and may use Escape for editing.
	d.keys(func(mods ui.Modifiers, key ui.Key, run func()) { field.OnShortcut(mods, key, handler(run)) })
	// The same keys while the focus is on a button of the dialog.
	d.keys(func(mods ui.Modifiers, key ui.Key, run func()) { back.OverlayShortcut(mods, key, handler(run)) })
	back.OverlayShortcut(0, ui.KeyEnter, handler(d.invokeSelected))
	if terminals {
		d.terminalView()
		return
	}

	ui.DynamicOn(live(s.paletteShowsShellOutput), func(output bool) {
		if output {
			s.paletteShellOutput()
			return
		}
		d.listView()
	})
	ui.Divider()
	d.footer()
}

type paletteHead struct {
	mode                      byte
	hints, query, changedOnly bool
}

// paletteItem is one row of the result list. shows is everything the row says,
// so that it is made anew when that changes.
type paletteItem struct {
	index   int
	id      commandID
	section string
	shows   string
}

// items are the rows of the result list.
func (d *paletteDialog) items() []paletteItem {
	s, candidates := d.shell, d.results()
	mode := s.paletteListMode()
	sectioned := (mode == 0 || mode == terminalPaletteMode) && strings.TrimSpace(s.palette.query) == ""
	pinnable, targeted := mode == 0 || mode == '>', s.palette.target != nil
	items := make([]paletteItem, 0, len(candidates)+len(d.folded))
	folds := d.folded
	stubs := func(upTo int) {
		for len(folds) > 0 && folds[0].at <= upTo {
			items = append(items, paletteItem{index: -1, id: commandID("\x00fold:" + folds[0].section), section: folds[0].section, shows: "folded"})
			folds = folds[1:]
		}
	}
	previous := ""
	for index, c := range candidates {
		stubs(index)
		item := paletteItem{index: index, id: c.ID}
		if section := commandPaletteSection(c); sectioned && section != "" && section != previous {
			previous, item.section = section, section
		}
		item.shows = fmt.Sprint(c.Label, "\x00", c.Detail, "\x00", c.Badges, c.CustomIndex, c.Group, "\x00",
			s.paletteChord(c), c.Icon, c.Enabled, "\x00", c.DisabledReason, "\x00", c.MatchRanges, c.Pinned,
			c.ActionLabels, pinnable, targeted)
		items = append(items, item)
	}
	stubs(len(candidates))
	return items
}

func (d *paletteDialog) listView() {
	s := d.shell
	head := func() paletteHead {
		mode := s.paletteListMode()
		query := strings.TrimSpace(s.palette.query) != ""
		return paletteHead{mode: mode, hints: !query && mode != 'a', query: query,
			changedOnly: mode == '/' && s.palette.filesChangedOnly}
	}
	ui.DynamicOn(live(head), func(h paletteHead) {
		// The bars stand close, not a dialog's gap apart.
		ui.Column().Style(st.Width(st.Fill), st.Gap(2)).Children(func() {
			ui.Row().Style(st.Width(st.Fill), st.Align(st.Center), st.Gap(8)).Children(func() {
				headerLabel := "Commands"
				if h.mode == 'a' {
					headerLabel = "Actions"
				}
				if h.hints {
					paletteModeToggle(&s.palette.hintsOpen, tr(headerLabel))
				} else {
					ui.Text(tr(headerLabel)).Style(st.FontWeight(st.Bold), st.Grow(1))
				}
				if h.mode == '/' {
					// On: only the changed files. Off: any file, opened in the Editor.
					tooltip := "Off: searching every file, which opens in the Editor. Turn on to list only the changed files."
					if h.changedOnly {
						tooltip = "On: listing only the changed files. Turn off to search every file in the Editor."
					}
					flatToggleIconButton("Changed files only", tooltip, switchIcon, 18, 3,
						func() bool { return s.palette.filesChangedOnly }, func() {
							s.palette.filesChangedOnly = !s.palette.filesChangedOnly
							s.palette.selected = 0
							s.palette.revealSelection = true
						})
				}
				if h.query {
					if label := commandModeLabel(h.mode); label != "" {
						ui.Text(tr(label)).Style(st.TextColor(st.Palette.TextMuted), smallText(1))
					}
					pillBadge(live(func() string { return fmt.Sprintf("%d", len(d.results())) }))
				}
			})
			if h.hints {
				ui.Show(liveBool(func() bool { return s.palette.hintsOpen }), paletteModeGrid)
				s.paletteRecentPreview()
			}
		})
	})
	ui.Divider()
	scroll := ui.ScrollView().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).TrackScroll(lazyScroll(&s.palette.scroll))
	scroll.Children(func() {
		ui.Show(live(func() bool { return len(d.results()) == 0 }), func() {
			ui.Column().Style(st.Grow(1), st.Width(st.Fill), st.Align(st.Center), st.Justify(st.Center), st.Gap(8), st.Padding(24)).Children(func() {
				ui.Icon(searchIcon).Style(st.FontSize(25), st.TextColor(st.Palette.TextMuted))
				ui.Text(tr("No commands match your search")).Style(st.FontWeight(st.Bold))
				ui.Text(tr("Try an English command name, a translated label, a keyword or a shortcut")).
					Style(st.TextColor(st.Palette.TextMuted), st.TextAlign(st.Center), st.MaxWidth(420))
			})
		}, func() {
			ui.Column().Role(ui.RoleListBox).Label(tr("Available commands")).
				Style(st.Width(st.Fill), st.Gap(4), st.NoShrink(true)).Children(func() {
				ui.For(live(d.items), func(item paletteItem) commandID { return item.id }, d.row)
			})
		})
	})
}

// row is one result, under its section's name when it starts one.
func (d *paletteDialog) row(item paletteItem) {
	s := d.shell
	candidates := ui.Untrack(d.results)
	if item.index >= len(candidates) || item.index >= 0 && candidates[item.index].ID != item.id {
		return
	}
	if item.section != "" {
		// The heading folds its section, and unfolds it again.
		section, name := item.section, item.section
		if name == "Pinned" && currentLanguage != defaultLanguage {
			name = "Pinned commands section"
		}
		folded := s.palette.folded[section]
		heading := navButtonBase().Label(tr(name)).Tooltip(tr("Show or hide this section")).Expanded(!folded)
		heading.Style(st.Direction(st.Horizontal), st.Align(st.Center), st.Justify(st.Start), st.Width(st.Fill), st.Gap(4), st.Padding(6, 10, 0, 10), paletteRadius(0),
			st.Hover(st.Background(st.Palette.SurfaceHover)))
		heading.OnClick(handler(func() {
			if s.palette.folded == nil {
				s.palette.folded = map[string]bool{}
			}
			s.palette.folded[section] = !s.palette.folded[section]
			s.palette.selected = 0
			redraw()
		}))
		heading.Children(func() {
			icon := chevronDownIcon
			if folded {
				icon = chevronRightIcon
			}
			ui.Icon(icon).Style(st.FontSize(12), st.TextColor(st.Palette.TextMuted))
			ui.Text(tr(name)).Style(st.FontWeight(st.Bold), smallText(2), st.TextColor(st.Palette.TextMuted))
		})
	}
	if item.index < 0 {
		return
	}
	candidate := candidates[item.index]
	mode := s.paletteListMode()
	s.commandPaletteRow(candidate, func() bool { return s.palette.selected == item.index }, d.hovered,
		mode == 0 || mode == '>', func() {
			s.palette.selected = item.index
			s.invokeCommand(candidate.ID)
		})
}

func (d *paletteDialog) footer() {
	s := d.shell
	ui.Row().Style(st.Align(st.Center), st.Gap(10)).Children(func() {
		ui.Text(live(func() string {
			if s.paletteListMode() == 'a' {
				return tr("↑↓ Navigate · Enter Run · Escape Back")
			}
			return tr("↑↓ Navigate · PgUp/PgDn Jump · Tab Actions · Enter Run · Ctrl+B Pin · Escape Close")
		})).Style(st.TextColor(st.Palette.TextMuted), smallText(1), st.Grow(1), st.MinWidth(0))
		type status struct {
			notice bool
			text   string
		}
		read := func() status {
			if s.palette.notice != "" {
				return status{true, s.palette.notice}
			}
			if search := s.palette.commitSearch; s.paletteCommitText() != "" {
				if search.loading {
					return status{text: tr("Searching Git…")}
				}
				if search.err != "" {
					return status{text: search.err}
				}
			}
			mode := s.paletteListMode()
			if mode == 0 || mode == '>' {
				return status{text: trf("%d commands", len(d.results()))}
			}
			return status{text: trf("%d results", len(d.results()))}
		}
		ui.DynamicOn(live(read), func(v status) {
			text := ui.Text(v.text).Style(smallText(1), st.SingleLine(true))
			if v.notice {
				text.Style(st.TextColor(st.Palette.Warning), st.MaxWidth(360)).Tooltip(v.text)
			} else {
				text.Style(st.TextColor(st.Palette.TextMuted))
			}
		})
	})
}

// commandPaletteRow draws one result. hovered holds the command the pointer is
// on, which outlasts a row made anew under it.
func (s *shell) commandPaletteRow(candidate commandCandidate, selected func() bool, hovered *ui.Signal[commandID], pinnable bool, invoke func()) {
	if hovered == nil {
		hovered = ui.NewSignal(commandID(""))
	}
	selected = liveBool(selected)
	over := func() bool { return hovered.Get() == candidate.ID }
	label := candidate.Label
	if !candidate.Enabled && candidate.DisabledReason != "" {
		label += " — " + candidate.DisabledReason
	}
	row := navButtonBase().Role(ui.RoleOption).Label(label).Selected(selected)
	row.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.MinWidth(0), st.Align(st.Center), st.Gap(10),
		st.Padding(8, 10), st.Height(56), st.NoShrink(true), paletteRadius(0),
		st.Dynamic(func() st.Attr {
			if selected() {
				// A selected row otherwise takes the theme's solid accent.
				look := st.Of(st.Background(st.Palette.Accent.Alpha(0.12)), st.BorderWidth(1), st.BorderColor(st.Palette.Accent.Alpha(0.55)))
				return st.Of(look, st.Checked(look, st.TextColor(st.Palette.Text)))
			}
			return st.Hover(st.Background(st.Palette.SurfaceHover))
		}))
	row.OnHover(safeEvent(func(in bool) {
		if in {
			hovered.Set(candidate.ID)
		} else if hovered.Peek() == candidate.ID {
			hovered.Set("")
		}
	}))
	filePath := strings.HasPrefix(string(candidate.ID), "files/open/") ||
		strings.HasPrefix(string(candidate.ID), "files/select/") ||
		strings.HasPrefix(string(candidate.ID), "files/history/")
	if candidate.Group == commandGroupCustom && candidate.Detail != "" {
		// The whole command, which the row may have cut short.
		richTooltip(row, richTip{Title: candidate.Label, Mono: []string{candidate.Detail}})
	} else if filePath {
		row.Tooltip(candidate.Label)
	}
	ui.Watch(selected, func(chosen, _ bool) {
		if chosen {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	if candidate.Enabled {
		row.OnClick(handler(invoke))
	}
	row.Children(func() {
		glyph := candidate.Glyph
		if glyph == nil {
			glyph = commandIconSVG(candidate.Icon)
		}
		ui.Icon(glyph).Style(st.FontSize(16), st.NoShrink(true), st.Dynamic(func() st.Attr {
			if selected() {
				return st.TextColor(st.Palette.Accent)
			}
			return st.TextColor(st.Palette.TextMuted)
		}))
		ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
			labelColor := st.Palette.Text
			if !candidate.Enabled {
				labelColor = st.Palette.TextMuted
			}
			spans := commandLabelSpans(candidate.Label, candidate.MatchRanges, labelColor, st.Palette.Accent)
			switch {
			case filePath:
				short, ranges := shortFilePathRanges(candidate.Label, candidate.MatchRanges)
				paletteFilePathLabel(over, commandLabelSpans(short, ranges, labelColor, st.Palette.Accent))
			case len(candidate.MatchRanges) > 0 && len(spans) > 0:
				ui.Spans(spans).Style(st.SingleLine(true))
			default:
				ui.Text(candidate.Label).Style(st.FontWeight(st.Bold), st.SingleLine(true), st.TextColor(labelColor))
			}
			detail := candidate.Detail
			if !candidate.Enabled && candidate.DisabledReason != "" {
				detail = candidate.DisabledReason
			}
			if detail != "" || len(candidate.Badges) > 0 {
				ui.Row().Style(st.Width(st.Fill), st.MinWidth(0), st.Align(st.Center), st.Gap(8)).Children(func() {
					if detail != "" {
						// The detail takes the room left of the badges, which keep
						// their own width and sit at the end of the line.
						color := st.Palette.TextMuted
						if !candidate.Enabled {
							color = st.Palette.Warning
						}
						ui.Text(detail).Style(smallText(1), st.SingleLine(true), st.Width(0), st.Grow(1), st.MinWidth(0), st.TextColor(color))
					}
					for _, badge := range candidate.Badges {
						color := st.Palette.Accent
						if badge.Muted {
							color = st.Palette.TextMuted
						}
						ui.Text(badge.Text).Style(smallText(2), st.TextColor(color), st.SingleLine(true),
							st.Padding(1, 8), cornerRadius(999), st.Background(color.Alpha(0.16)), st.NoShrink(true))
					}
				})
			}
		})
		ui.Column().Style(st.Gap(2), st.NoShrink(true), st.Align(st.End)).Children(func() {
			// 0 is no hint; 1 offers the actions; n+2 names the n-th.
			hint := func() int {
				if !selected() || len(candidate.ActionLabels) == 0 {
					return 0
				}
				if index := s.palette.actionIndex; index > 0 && index <= len(candidate.ActionLabels) {
					return index + 1
				}
				return 1
			}
			ui.DynamicOn(hint, func(n int) {
				if n == 0 {
					return
				}
				text := tr("Tab: more actions")
				if n > 1 {
					text = tr("Enter: ") + candidate.ActionLabels[n-2]
				}
				ui.Text(text).Style(smallText(2), st.TextColor(st.Palette.Warning), st.SingleLine(true))
			})
			groupLabel := tr(candidate.Group.label())
			if s.palette.target != nil {
				groupLabel = ""
			}
			if candidate.Pinned {
				groupLabel = "★ " + groupLabel
			}
			// The pin and edit buttons share the line with the group name and show
			// only while the pointer is over the row; their room is kept so the
			// row never changes height.
			ui.Row().Style(st.Gap(2), st.Align(st.Center)).Children(func() {
				slot := func(button func()) {
					ui.DynamicOn(over, func(shown bool) {
						if shown {
							button()
							return
						}
						ui.Box().Style(st.Width(22), st.Height(22))
					})
				}
				if pinnable && s.palette.target == nil {
					slot(func() {
						name, tooltip := "Pin command", "Keep this command at the top of the list"
						if candidate.Pinned {
							name, tooltip = "Unpin command", "Remove this command from the pinned ones"
						}
						flatToggleIconButton(name, tooltip, pinIcon, 14, 4, func() bool { return candidate.Pinned },
							func() { s.togglePinnedCommand(candidate.ID) })
					})
				}
				if candidate.CustomIndex > 0 {
					slot(func() {
						index := candidate.CustomIndex - 1
						flatIconButton("Edit command", "Edit this command", editIcon, 14, 4,
							func() bool { return s.activeApp() == nil }, func() {
								a := s.activeApp()
								s.closeCommandPalette(false)
								a.openSettingsSection(settingsPageCommands)
								a.openCustomCommandForm(index)
							})
					})
				}
				ui.Text(groupLabel).Style(smallText(2), st.TextColor(st.Palette.TextMuted), st.SingleLine(true))
			})
			// Every row has the same height, so the action hint takes the
			// chord's line while it shows.
			if chord := s.paletteChord(candidate); chord != "" {
				ui.Text(chord).Style(smallText(2), st.TextColor(st.Palette.Accent), st.SingleLine(true)).
					Hidden(func() bool { return hint() > 0 })
			}
		})
	})
}

// paletteFilePathLabel is a file's path, which pans to its end while the
// pointer is on its row and it does not fit.
func paletteFilePathLabel(hovered func() bool, spans []ui.Span) {
	window := ui.Current()
	viewport := ui.Row().Style(st.Width(st.Fill), st.MinWidth(0), st.Overflow(st.Clip))
	viewport.Children(func() {
		label := ui.Spans(spans).Style(st.SingleLine(true), st.MinWidth(0))
		label.Style(st.Dynamic(func() st.Attr {
			if !hovered() || window.Preferences().ReduceMotion {
				return st.Attr{}
			}
			available := viewport.Bounds().W
			width := ui.ShapeRichText(spans, st.FontSize(window.Theme().FontSize), 0).Width
			distance := width - available
			if available <= 0 || distance <= 1 {
				return st.Attr{}
			}
			const pixelsPerSecond = 55
			return st.Of(st.Width(width+1), st.NoShrink(true), st.Translate(-distance, 0), ui.Animate(&ui.Transition{
				Animation: ui.Animation{
					Duration: time.Duration(float64(distance) / pixelsPerSecond * float64(time.Second)),
					Ease:     ui.Linear,
					Delay:    350 * time.Millisecond,
				},
				Pose: true,
			}))
		}))
	})
}

func commandModeLabel(mode byte) string {
	switch mode {
	case '>':
		return "Commands"
	case '@':
		return "Branches"
	case '#':
		return "Commits"
	case '/':
		return "Files"
	case '~':
		return "Recent repositories"
	case '^':
		return "File history"
	case '%':
		return "Pull requests"
	case 'a':
		return "Commit actions"
	case '!':
		return "Shell command"
	case '$':
		return "Terminals"
	case ',':
		return "Settings"
	}
	return ""
}

// paletteShellOutput shows the ! command's progress and output under the
// list. The command keeps running if the palette is closed; Cancel stops it.
// paletteShowsShellOutput is true while a ! command's output is on screen.
func (s *shell) paletteShowsShellOutput() bool {
	run := s.palette.shellRun
	if !run.active() {
		return false
	}
	_, ok := run.entry()
	return ok
}

func (s *shell) paletteShellOutput() {
	type shown struct {
		ok, running, failed, cancelled bool
		app                            *app
		line, command, output          string
	}
	read := func() shown {
		run := s.palette.shellRun
		if !run.active() {
			return shown{}
		}
		entry, ok := run.entry()
		if !ok {
			return shown{}
		}
		return shown{ok: true, running: entry.Running, failed: entry.Failed, cancelled: run.cancelled,
			app: run.app, line: run.line, command: entry.Command, output: entry.Output}
	}
	services := currentServices()
	ui.DynamicOn(live(read), func(v shown) {
		if !v.ok {
			return
		}
		ui.Divider()
		// The output takes the room the result list had: that list is out of the
		// way while a command's output is shown.
		ui.Column().Style(st.Width(st.Fill), st.Grow(1), st.Gap(6), st.MinHeight(0)).Children(func() {
			ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
				status := func(label string, color st.Color) {
					ui.Text(tr(label)).Style(st.FontWeight(st.Bold), st.TextColor(color))
				}
				switch {
				case v.running:
					ui.Spinner().Style(workingInk()).Label(tr("Working"))
					ui.Text(tr("Running")).Style(st.FontWeight(st.Bold), workingInk())
				case v.cancelled:
					status("Cancelled", st.Palette.Warning)
				case v.failed:
					status("Failed", st.Palette.Danger)
				default:
					status("Succeeded", st.Palette.Success)
				}
				ui.Text(v.command).Style(st.TextColor(st.Palette.TextMuted), smallText(1), st.SingleLine(true), st.Grow(1), st.MinWidth(0))
				if v.running {
					flatIconButton("Cancel command", "Stop the running command", closeIcon, 15, 5, nil, func() {
						s.palette.shellRun.cancelled = true
						v.app.cancelCustomCommand()
					})
					return
				}
				flatIconButton("Copy output", "Copy everything the command printed", copyIcon, 15, 5, nil, func() {
					services.WriteClipboard(v.output)
					v.app.notifyCopy(tr("Copied output"), shorten(v.command, 80))
				})
				if v.line != "" {
					flatIconButton("Run again", "Run this command line again", refreshIcon, 15, 5,
						func() bool { return v.app.customCommandRunning || v.app.actionBusy }, func() {
							if id := v.app.startCustomCommand(v.line, commandTitle(v.line)); id != 0 {
								s.palette.shellRun = paletteShellRun{app: v.app, entryID: id, line: v.line}
							}
						})
					flatIconButton("Run in terminal", "Run this command line in the integrated terminal, where it can ask for input", terminalIcon, 15, 5, nil, func() {
						s.palette.shellRun = paletteShellRun{}
						s.closeCommandPalette(false)
						v.app.runLineInTerminal(v.line)
					})
					flatIconButton("Save as command", "Keep this command line in your custom commands", plusIcon, 15, 5, nil, func() {
						s.palette.shellRun = paletteShellRun{}
						s.closeCommandPalette(false)
						v.app.saveShellLineAsCustomCommand(v.line)
					})
				}
				flatIconButton("Dismiss", "Clear this output", closeIcon, 15, 5, nil, func() {
					s.palette.shellRun = paletteShellRun{}
				})
			})
			ui.ScrollView().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).Children(func() {
				output := strings.TrimRight(v.output, "\n")
				switch {
				case output != "":
					ui.Text(output).Style(smallText(1), st.TextColor(st.Palette.Text))
					if len(v.output) >= repository.CommandOutputLimit {
						ui.Text(tr("Output is cut off after 16 KB.")).Style(smallText(2), st.TextColor(st.Palette.Warning))
					}
				case v.running:
					ui.Text(tr("Waiting for output… Output appears when the command finishes. You can close this window; the command keeps running until it ends or you cancel it.")).
						Style(st.TextColor(st.Palette.TextMuted), smallText(1))
				default:
					ui.Text(tr("The command printed nothing.")).Style(st.TextColor(st.Palette.TextMuted), smallText(1))
				}
			})
		})
	})
}

// trimCommandUses keeps the usage table small: past 200 commands the least
// used half is forgotten.
func (s *shell) trimCommandUses() {
	if len(s.palette.uses) <= 200 {
		return
	}
	counts := make([]int, 0, len(s.palette.uses))
	for _, count := range s.palette.uses {
		counts = append(counts, count)
	}
	slices.Sort(counts)
	cutoff := counts[len(counts)/2]
	for id, count := range s.palette.uses {
		if count <= cutoff {
			delete(s.palette.uses, id)
		}
	}
}

// saveShellLineAsCustomCommand opens the custom command form for a ! command line, so
// it appears in the palette and the Commands settings from then on.
func (a *app) saveShellLineAsCustomCommand(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	// The command form opens, filled in, to confirm the name and the command;
	// an already saved line opens for editing instead of being added twice.
	existing := slices.IndexFunc(a.settings.CustomCommands, func(c customCommandSetting) bool { return c.Command == line })
	a.openSettingsSection(settingsPageCommands)
	a.openCustomCommandForm(existing)
	if existing < 0 {
		a.settingsUI.customCommandFormName = commandTitle(line)
		a.settingsUI.customCommandFormCommand = line
	}
}

func searchPlaceholder(actions bool) string {
	if actions {
		return tr("Filter the actions")
	}
	return tr("Search commands — paste a commit hash, or type > @ # / ^ % ~ $ !")
}

// paletteTitle names what the window does in the current mode, so a query that
// starts with a mode character is not still headed "Command Palette".
func paletteTitle(query string, actions bool) string {
	if actions {
		return tr("Command Palette")
	}
	switch mode, _ := commandQueryMode(query); mode {
	case '>':
		return tr("Run Command")
	case '@':
		return tr("Search Branches")
	case '#':
		return tr("Search Commits")
	case '/':
		return tr("Search files")
	case '~':
		return tr("Switch Repository")
	case '^':
		return tr("Search file history")
	case '%':
		return tr("Search pull requests")
	case '!':
		return tr("Run Shell Command")
	case '$':
		return tr("Go to a terminal or agent")
	case ',':
		return tr("Search settings")
	}
	return tr("Command Palette")
}

// paletteFilterTable lays a mode's filter words out for its tooltip: the word
// stands out from what it filters.
func paletteFilterTable(rows [][2]string) {
	ui.Column().Style(st.Gap(3)).Children(func() {
		for _, row := range rows {
			ui.Row().Style(st.Gap(10), st.Align(st.Center)).Children(func() {
				ui.Text(row[0]).Style(st.FontWeight(st.Bold), st.TextColor(st.Palette.Accent), st.Width(138), st.SingleLine(true))
				ui.Text(tr(row[1])).Style(st.TextColor(st.Palette.TextMuted), st.SingleLine(true))
			})
		}
	})
}

// paletteRequestFilters is the filter words of the % mode.
func paletteRequestFilters() {
	ui.Text(tr("To search the host, pick “Search the host for …” and add filters as words:")).Style(st.FontWeight(st.Bold))
	paletteFilterTable([][2]string{
		{"@user  author:", "Author"}, {"assignee:", "Assignee"}, {"reviewer:", "Reviewer"},
		{"source:  target:", "Branches"}, {"label:", "Label"},
		{"after:  before:", "Dates, YYYY-MM-DD"}, {"draft:yes  draft:no", "Drafts"},
	})
	ui.Text(tr("Other words search titles and descriptions.")).Style(st.TextColor(st.Palette.TextMuted))
}

// paletteCommitFilters is the filter words of the # mode.
func paletteCommitFilters() {
	paletteFilterTable([][2]string{
		{"#author:", "Author"}, {"#branch:", "Branch"},
		{"#changed:", "Commits that added or removed this code"}, {"path:  branch:", "Narrow #changed:"},
	})
}

type paletteMode struct {
	prefix, label, description, example string
}

var paletteModes = []paletteMode{
	{">", "Commands", "Run a command by name, with nothing else mixed in.", ">fetch"},
	{"@", "Branches", "Find a local or remote branch. Enter checks it out.", "@main"},
	{"#", "Commits", "Search commits by message or hash, or add filters as words:", "#changed:parseDate"},
	{"/", "Files", "Find a file of the repository and open it in the Editor.", "/main.go"},
	{"^", "File history", "Find a file and open its history.", "^main.go"},
	{"~", "Recent repositories", "Switch to a repository you opened before.", "~lazygit"},
	{"$", "Terminals", "Go to a terminal of any repository, or to the agent in it.", "$claude"},
	{"!", "Shell command", "Run a shell command here. {{branch}}, {{commit}} and {{file}} stand for your selection.", "!git status"},
	{"%", "Pull requests", "Lists the requests already loaded on the Pull Request page.", "%@alice"},
	{",", "Settings", "Find a setting by its name and jump to it.", ",wrap"},
}

// paletteModeToggle folds the mode characters (paletteModeGrid) that sit under
// the empty search box. Each
// has its own info badge whose tooltip says what it finds and shows a query to
// try, so the one-line hint is not all a user has to go by.
// paletteBarHeight is the height of the Commands and Recent bars and of each
// recent entry under them.
const paletteBarHeight = 34

func paletteModeToggle(open *bool, title string) {
	toggle := navButtonBase().Label(tr("Search prefixes")).Tooltip(tr("Show or hide the characters that narrow the search")).
		Expanded(liveBool(func() bool { return *open }))
	toggle.Style(st.Direction(st.Horizontal), st.Align(st.Center), st.Grow(1), st.Width(st.Fill), st.Gap(4), st.Padding(0, 6), st.Height(paletteBarHeight), paletteRadius(0),
		st.Hover(st.Background(st.Palette.SurfaceHover)))
	toggle.OnClick(handler(func() { *open = !*open }))
	toggle.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if *open {
				return chevronDownIcon
			}
			return chevronRightIcon
		})).Style(st.FontSize(14), st.TextColor(st.Palette.TextMuted))
		ui.Text(title).Style(st.FontWeight(st.Bold), st.Grow(1))
	})
}

func paletteModeGrid() {
	half := (len(paletteModes) + 1) / 2
	ui.Column().Style(st.Gap(6), st.Width(st.Fill)).Children(func() {
		for start := 0; start < len(paletteModes); start += half {
			end := min(start+half, len(paletteModes))
			ui.Row().Style(st.Width(st.Fill), st.Gap(8)).Children(func() {
				for _, mode := range paletteModes[start:end] {
					paletteModeHint(mode)
				}
				// A short last row keeps the width of the others' columns.
				for range half - (end - start) {
					ui.Box().Style(st.Grow(1), st.Basis(0))
				}
			})
		}
	})
}

func paletteModeHint(mode paletteMode) {
	item := ui.Row().Style(st.Grow(1), st.Basis(0), st.Gap(5), st.Align(st.Center), st.Padding(2, 4), paletteRadius(0))
	item.Children(func() {
		// One width for every character, so the names start in line.
		ui.Text(mode.prefix).Style(st.Width(14), st.NoShrink(true), st.TextAlign(st.Center), st.FontWeight(st.Bold), st.TextColor(st.Palette.Accent))
		ui.Text(tr(mode.label)).Style(st.TextColor(st.Palette.TextMuted), smallText(1), st.SingleLine(true))
	})
	ui.TooltipBase(item, tr(mode.description), func(tip ui.Element) {
		tip.Style(st.Padding(9, 11), st.Radius(chromeRadius(6)), st.Background(st.Palette.Surface), st.BorderWidth(1), st.BorderColor(st.Palette.Border),
			st.MaxWidth(320), st.Shadow(st.BoxShadow{Y: 2, Blur: 8, Color: st.RGBA(0, 0, 0, 0.2)}), st.Margin(0, 0, 6, 0))
		tip.Children(func() {
			ui.Column().Style(st.Gap(6)).Children(func() {
				ui.Row().Style(st.Gap(7), st.Align(st.Center)).Children(func() {
					ui.Text(mode.prefix).Style(st.FontWeight(st.Bold), st.TextColor(st.Palette.Accent))
					ui.Text(tr(mode.label)).Style(st.FontWeight(st.Bold))
				})
				ui.Text(tr(mode.description)).Style(st.TextColor(st.Palette.TextMuted))
				switch mode.prefix {
				case "%":
					paletteRequestFilters()
				case "#":
					paletteCommitFilters()
				}
				ui.Row().Style(st.Gap(7), st.Align(st.Center)).Children(func() {
					ui.Text(tr("Try")).Style(st.TextColor(st.Palette.TextMuted))
					ui.Text(mode.example).Style(st.FontWeight(st.Bold), st.TextColor(st.Palette.Accent), st.Padding(1, 6), st.Radius(chromeRadius(4)),
						st.Background(st.Palette.Accent.Alpha(0.1)))
				})
			})
		})
	})
}

// paletteChord is the key shown beside a palette command: the one the user
// chose when the command has a customizable key, the catalog's otherwise.
func (s *shell) paletteChord(candidate commandCandidate) string {
	a := s.activeApp()
	if a == nil {
		return candidate.Chord
	}
	id := string(candidate.ID)
	switch candidate.ID {
	case commandOpenSettings:
		id = "global/settings"
	case commandOpenHelp:
		id = "global/shortcuts-all"
	case commandOpenRefresh:
		id = "global/refresh"
	case commandOpenFetch:
		id = "git/Changes/Fetch from the remotes"
	case commandOpenPull:
		id = "git/Everywhere/Pull from the upstream branch"
	case commandOpenPush:
		id = "git/Everywhere/Push to the remote"
	case commandCommitStaged:
		id = "git/Changes/Write a commit message"
	case commandOpenLog:
		id = "global/command-log"
	case "commands/run":
		id = "global/shell-prompt"
	case "changes/hunk-stage-stage-or-unstage":
		id = "diff/Stage or unstage the current diff hunk"
	case "changes/hunk-discard":
		id = "diff/Discard the current working-tree diff hunk after confirmation"
	case "changes/hunk-next":
		id = "diff/Go to the next diff hunk"
	case "changes/hunk-previous":
		id = "diff/Go to the previous diff hunk"
	}
	ref, ok := keyCommandRefByID(id)
	if !ok {
		return candidate.Chord
	}
	bound := a.keysOf(id)
	if len(bound) == 0 {
		return ""
	}
	if len(bound) == 1 && bound[0] == ref.def {
		return candidate.Chord
	}
	return boundKeyLabel(bound[0])
}
