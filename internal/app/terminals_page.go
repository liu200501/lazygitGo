package app

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Terminals page manages the shells of every repository: it draws the panel
// of the chosen repository's tab, so both show the same shells. For a repository
// that is not open, whose shells run on in the background, a tab outside the
// strip holds them until the repository opens. The terminals of a workspace
// (terminal_spaces.go) belong to no repository.

// How often the terminals are read, as herdr does. Processes, which take longest,
// are read every shellsReadEvery where a shell has no agent; where all have one,
// only when one of them shows something new, or after processesReadEvery.
const (
	shellsReadEvery    = 500 * time.Millisecond
	processesReadEvery = 5 * time.Second
	// agentsReadEvery is for what agents show, and calmReadEvery while one may
	// have come to rest.
	agentsReadEvery = 300 * time.Millisecond
	calmReadEvery   = 100 * time.Millisecond
)

// terminalsState belongs to the shell; the page's app points at it.
type terminalsState struct {
	shell *shell
	// selected is the key of the chosen entry, which may be away for a moment
	// while its repository opens or closes.
	selected string
	// target is the tab whose panel the page draws, nil off the page.
	target *tab
	// holders are the tabs outside the strip, by repository.
	holders map[string]*tab
	// spaces are the workspaces, with those read from the file in spacesDir, and
	// closedSpaces those closed since, whose shells may take a moment to end.
	spaces       []*terminalSpace
	spacesDir    string
	closedSpaces map[string]bool
	// order has the keys of the entries as the user arranged them.
	order []string
	// coloring is the entry whose palette is open.
	coloring string
	// running are the background shells as last read.
	running []termhost.Info
	reading bool
	// found is what runs in the shells, status what the agents among it are
	// doing, and commands the other programs, by the shell's process.
	found    map[int]agents.Running
	status   map[int]*agentStatus
	commands map[int]commandRun
	// left is what agents that are over left in their terminals, and held the
	// agents that a scan looks for also where they were suspended, both by shell.
	left map[int]agentSignals
	held map[int]agents.Held
	// missed counts the scans that did not see an agent that goes on, by shell.
	missed map[int]int
	// says is what the agents' own hooks note that they are doing, by shell.
	says map[int]agents.State
	// away finds the agents on other systems.
	away awayPlaces
	// scanned is when the processes were last read, and stirred says an agent
	// has shown something new since.
	scanned time.Time
	stirred bool
	// read is when they were last read.
	read time.Time
	// told is when a program's own notification was last shown, by shell.
	told map[string]time.Time
	// scanning is when the read of the processes began that goes on, 0 for none: a
	// system may hang on it. stuck counts those that were given up and do.
	scanning atomic.Int64
	stuck    atomic.Int32
	seq      int
	timer    *time.Timer
	railW    float32
	// listShare is the part of the rail's height the first list has, in percent.
	listShare float32
	// folded are the groups of rows that are, and agentsByState groups the
	// agents by what they are doing rather than by workspace.
	folded        map[string]bool
	agentsByState bool
	// filled is the panel on show when it last had terminals, and filledCount
	// how many: with the last one closed, a new one takes their place.
	filled      *tab
	filledCount int
	// emptied is set when a repository left the list with its last terminal.
	emptied bool
	// sounded is when a sound last told of an agent.
	sounded time.Time
	// railCollapsed folds the lists to a strip of colors.
	railCollapsed bool
	// slideRail starts the slide of the shown page to folded or not.
	slideRail func(folded bool)
	// also are the programs the user counts as agents, for the next scan.
	also []string
	// pins are the agents pinned or let go of here, by their terminal
	// (terminals_pins.go).
	pins map[string]int
	// peek is the terminal shown over the page (terminals_subagents.go).
	peek terminalPeek
	// card shows the repository's Changes and Editor beside the shells.
	card terminalsCard
}

// terminalsEntry is a row of the page's list.
type terminalsEntry struct {
	key, name, path string
	// dir is the folder of a workspace.
	dir   string
	count int
	// open is set for a page of the strip, which tab then is, and free for the
	// terminals without a repository.
	open, free bool
	tab        *tab
}

// folder is what is shown of where the entry is.
func (e terminalsEntry) folder() string {
	if e.free {
		return terminalDisplayDirectory(e.dir)
	}
	return e.path
}

func (t *tab) isTerminals() bool { return t != nil && t.app != nil && t.app.terminals != nil }

// ownPage says the tab is a page of the app's own: not a repository, nor Home.
func (t *tab) ownPage() bool { return t.isOverview() || t.isWorkbench() || t.isTerminals() }

// terminalsKey names a tab's shells: by its repository, which a holder shares.
func (t *tab) terminalsKey() string {
	if t.app.term.free {
		return t.app.snapshot.Root
	}
	if t.app.state == stateReady || t.app.term.holder {
		return t.path()
	}
	return "page:" + strconvCount(int(t.id))
}

// showTerminals shows the one Terminals page, on the repository it was asked
// for from if that has terminals, or else on the entry last shown or a workspace, where a shell is then ready to use.
func (s *shell) showTerminals() {
	st := &s.terminals
	defer s.startSpaceTerminal()
	if from := s.activeTab(); from != nil && !from.isTerminals() && st.shell != nil {
		if from.app.terminalSessionCount() > 0 {
			st.selected = from.terminalsKey()
		} else {
			// It has nothing to show here. What shows instead is chosen for good,
			// or the page would move on as more shells are found.
			st.selected = st.shownKey()
		}
	}
	for i, t := range s.tabs {
		if t.isTerminals() {
			s.activate(i)
			return
		}
	}
	t := s.newTab("")
	t.app.terminals = st
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
}

// entries lists what has terminals, in the user's order (terminals_order.go).
func (st *terminalsState) entries() []terminalsEntry {
	return st.arranged(st.foundEntries())
}

// foundEntries lists the first workspace, the open repositories that have terminals, the
// workspaces the user made, then the repositories with background shells only.
func (st *terminalsState) foundEntries() []terminalsEntry {
	var list, closed []terminalsEntry
	seen := map[string]bool{}
	spaces := st.allSpaces()
	for _, space := range spaces {
		seen[space.Root] = true
	}
	list = append(list, st.spaceEntry(spaces[0]))
	for _, t := range st.shell.tabs {
		if t == nil || t.app == nil || t.isTerminals() || t.app.state != stateReady && t.app.terminalSessionCount() == 0 {
			continue
		}
		if t.app.terminalSessionCount() == 0 {
			// Nor by shells that were just ended and are still in the last reading.
			seen[t.terminalsKey()] = true
			continue
		}
		entry := terminalsEntry{key: t.terminalsKey(), name: t.title(), count: t.app.terminalSessionCount(), open: true, tab: t}
		if t.app.state == stateReady {
			entry.path = t.path()
		}
		if !seen[entry.key] {
			seen[entry.key] = true
			list = append(list, entry)
		}
	}
	for _, space := range spaces[1:] {
		list = append(list, st.spaceEntry(space))
	}
	add := func(root string, holder *tab, count int) {
		if !seen[root] && !st.closedSpaces[root] {
			seen[root] = true
			closed = append(closed, terminalsEntry{key: root, name: st.shell.repositoryTitle(root), path: root, count: count, tab: holder})
		}
	}
	for root, holder := range st.holders {
		if count := holder.app.terminalSessionCount(); count > 0 {
			add(root, holder, count)
		} else {
			seen[root] = true
		}
	}
	counts := map[string]int{}
	for _, info := range st.running {
		counts[info.Root]++
	}
	for root, count := range counts {
		add(root, nil, count)
	}
	slices.SortFunc(closed, func(a, b terminalsEntry) int {
		if by := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); by != 0 {
			return by
		}
		return strings.Compare(a.key, b.key)
	})
	return append(list, closed...)
}

// repositoryTitle is the name a closed repository goes by.
func (s *shell) repositoryTitle(root string) string {
	if a := s.activeApp(); a != nil {
		if name := a.recentNameFor(root); name != "" {
			return name
		}
	}
	return repoName(root)
}

func (st *terminalsState) count() int {
	total := 0
	for _, entry := range st.entries() {
		total += entry.count
	}
	return total
}

// shownKey is the entry on show: the chosen one, or while that is away the
// first that has a shell.
func (st *terminalsState) shownKey() string {
	entries := st.entries()
	first := ""
	for _, entry := range entries {
		if entry.key == st.selected {
			return entry.key
		}
		if first == "" && entry.count > 0 {
			first = entry.key
		}
	}
	if first == "" && len(entries) > 0 {
		first = entries[0].key
	}
	return first
}

// syncTerminals keeps the page and its card on what they show.
func (s *shell) syncTerminals() {
	s.syncTerminalsTarget()
	s.refillTerminals()
	s.syncTerminalsCard()
}

// refillTerminals starts a new terminal when the last one of the workspace on
// show was closed, however that was done, and says so. A repository without
// terminals leaves the list, and leads to a workspace that has one.
func (s *shell) refillTerminals() {
	st := &s.terminals
	target := st.target
	if target == nil {
		st.filled = nil
		return
	}
	if count := target.app.terminalSessionCount(); count > 0 {
		st.filled, st.filledCount, st.emptied = target, count, false
		return
	}
	last, closed := st.filled, st.filledCount
	// The shells of a repository also go as its tab closes, or opens again:
	// that is no terminal the user closed.
	ended := last == target || st.emptied
	st.filled, st.emptied = nil, false
	if last == nil || !ended || last.app.terminalSessionCount() > 0 || last.app.term.quitAtOnce || !target.app.term.free {
		return
	}
	s.postMain(func() {
		if st.target == target && target.app.terminalSessionCount() == 0 && s.startSpaceTerminal() {
			target.app.tellTerminalsReplaced(closed)
		}
	})
}

// syncTerminalsTarget points the page at the chosen repository's panel, and gives the
// panel back to the repository's own page when Terminals is left. It runs after
// each change, so it does nothing unless the target moved.
func (s *shell) syncTerminalsTarget() {
	st := &s.terminals
	if st.shell == nil {
		return
	}
	if st.timer == nil && !st.reading {
		s.scheduleTerminalsRead()
	}
	if !s.activeTab().isTerminals() && st.peek.app != nil {
		st.endPeek()
	}
	var target *tab
	if s.activeTab().isTerminals() {
		key := st.shownKey()
		if key != st.selected && s.lastTerminalClosed(st.target) {
			// The repository is off the list with its last terminal, and the next
			// entry takes its place for good.
			st.selected, st.emptied = key, true
		}
		for _, entry := range st.entries() {
			if entry.key == key {
				if target = entry.tab; target == nil && entry.free {
					target = s.spaceTab(key)
				} else if target == nil {
					target = s.holdTerminals(key)
				}
				break
			}
		}
	}
	if target == st.target {
		if target != nil && terminalsSettingsDiffer(target.app.settings, s.settings) {
			s.pushSettings(target.app)
			redraw()
		}
		return
	}
	if st.target != nil {
		st.target.app.term.onPage = false
	}
	st.target = target
	if target != nil {
		st.card.switched(target)
		s.pushSettings(target.app)
		target.app.term.onPage = true
	}
	for root, holder := range st.holders {
		if holder != target && holder.app.terminalSessionCount() == 0 {
			s.dropTerminalsHolder(root)
		}
	}
	redraw()
}

// lastTerminalClosed says whether t is the chosen repository, still there but
// without terminals. One that is just closing or opening is not.
func (s *shell) lastTerminalClosed(t *tab) bool {
	return t != nil && !t.app.term.free && t.app.terminalSessionCount() == 0 && t.terminalsKey() == s.terminals.selected &&
		(t.app.term.holder || t.app.state == stateReady && s.indexOf(t) >= 0)
}

// terminalsSettingsDiffer compares the settings a panel follows while another
// page's app has the settings dialog.
func terminalsSettingsDiffer(a, b appSettings) bool {
	return a.Theme != b.Theme || a.TerminalFollowTheme != b.TerminalFollowTheme || a.KeepTerminals != b.KeepTerminals ||
		a.Language != b.Language || a.EditorCommand != b.EditorCommand || a.RestoreTerminals != b.RestoreTerminals || a.TerminalHistory != b.TerminalHistory || a.TerminalPrefix != b.TerminalPrefix || a.TerminalTransparency != b.TerminalTransparency ||
		a.TerminalFont != b.TerminalFont || a.TerminalFontSize != b.TerminalFontSize || a.TerminalFontWeight != b.TerminalFontWeight || a.TerminalLineHeight != b.TerminalLineHeight ||
		a.TerminalCopyOnSelect != b.TerminalCopyOnSelect || a.TerminalRightClickPaste != b.TerminalRightClickPaste || a.DisableShortcuts != b.DisableShortcuts || a.CopyToastsOff != b.CopyToastsOff ||
		a.TerminalStartFolder != b.TerminalStartFolder || a.TerminalFadeSplits != b.TerminalFadeSplits || a.TerminalOptionKey != b.TerminalOptionKey
}

// holdTerminals connects a tab outside the strip to a closed repository's
// shells. It is nil when they are gone.
func (s *shell) holdTerminals(root string) *tab {
	st := &s.terminals
	holder := s.newTab(root)
	holder.app.snapshot.Root = root
	holder.app.term.holder = true
	holder.app.restoreKeptTerminals()
	if holder.app.terminalSessionCount() == 0 {
		s.shutdownApp(holder.app)
		st.forget(root)
		return nil
	}
	if st.holders == nil {
		st.holders = map[string]*tab{}
	}
	st.holders[root] = holder
	return holder
}

// dropTerminalsHolder lets go of a closed repository's shells, which run on.
func (s *shell) dropTerminalsHolder(root string) {
	st := &s.terminals
	holder := st.holders[root]
	if holder == nil {
		return
	}
	delete(st.holders, root)
	if st.target == holder {
		holder.app.term.onPage = false
		st.target = nil
	}
	if holder.app.terminalSessionCount() == 0 {
		st.forget(root)
	}
	s.shutdownApp(holder.app)
}

// forget drops what was read about a repository, and any read still under way,
// which may have seen shells that have ended since.
func (st *terminalsState) forget(root string) {
	st.running = slices.DeleteFunc(slices.Clone(st.running), func(info termhost.Info) bool { return info.Root == root })
	st.seq++
}

// closeTerminalsPage lets go of every holder as the page closes. The shells run on.
func (s *shell) closeTerminalsPage() {
	st := &s.terminals
	if st.target != nil {
		st.target.app.term.onPage = false
		st.target = nil
	}
	for root := range st.holders {
		s.dropTerminalsHolder(root)
	}
	st.card.release(true)
	st.card.pinned = nil
	st.card.prune(0)
}

// terminalPages are the tabs that hold shells: those in the strip, and those the
// Terminals page keeps.
func (s *shell) terminalPages() []*tab {
	return slices.AppendSeq(slices.Clone(s.tabs), maps.Values(s.terminals.holders))
}

// terminalsLeft says a page still has terminals of the repository.
func (s *shell) terminalsLeft(root string) bool {
	return slices.ContainsFunc(s.terminalPages(), func(t *tab) bool {
		return t.app != nil && t.terminalsKey() == root && t.app.terminalSessionCount() > 0
	})
}

// otherTerminals counts the shells on every page that are not among kept, such as
// those over SSH, and gives what closes them.
func (s *shell) otherTerminals(kept []termhost.Info) (int, func()) {
	type shown struct {
		app *app
		id  uint64
	}
	var others []shown
	for _, t := range s.terminalPages() {
		if t.app == nil {
			continue
		}
		for _, session := range t.app.term.sessions {
			if !slices.ContainsFunc(kept, func(info termhost.Info) bool { return info.Ref == session.keptRef }) {
				others = append(others, shown{t.app, session.id})
			}
		}
	}
	return len(others), func() {
		for _, other := range others {
			if at, session := other.app.terminalSessionByID(other.id); session != nil {
				other.app.closeTerminalAt(at)
			}
		}
	}
}

// terminalsEnded takes shells that were ended all at once off every page. With
// none of its own left the Terminals page closes, and leads Home if it was in
// front. One opened since the user was asked keeps the page.
func (s *shell) terminalsEnded(ended []termhost.Info) {
	st := &s.terminals
	gone := map[termhost.Ref]bool{}
	for _, info := range ended {
		gone[info.Ref] = true
	}
	for _, t := range s.terminalPages() {
		if t.app == nil {
			continue
		}
		for i := len(t.app.term.sessions) - 1; i >= 0; i-- {
			if i < len(t.app.term.sessions) && gone[t.app.term.sessions[i].keptRef] {
				t.app.closeTerminalAt(i)
			}
		}
	}
	// A read under way may have seen them still.
	st.running = slices.DeleteFunc(slices.Clone(st.running), func(info termhost.Info) bool { return gone[info.Ref] })
	st.seq++
	for _, holder := range st.holders {
		if holder.app.terminalSessionCount() > 0 {
			s.invalidate()
			return
		}
	}
	i := slices.IndexFunc(s.tabs, (*tab).isTerminals)
	if i < 0 {
		s.invalidate()
		return
	}
	page, front := s.tabs[i], s.activeTab().isTerminals()
	s.closeTabConfirmed(page)
	if front {
		s.showHome()
	}
	s.invalidate()
}

// readTerminals asks which shells run in the background, for the page and for
// Home's count, and again after a while for as long as the page is on screen.
func (s *shell) readTerminals() { s.readTerminalsNow(true) }

// readTerminalsNow reads what the terminals show, and the processes too with scan.
func (s *shell) readTerminalsNow(scan bool) {
	st, a := &s.terminals, s.activeApp()
	if a == nil || st.shell == nil || st.reading {
		return
	}
	if !scan && !slices.ContainsFunc(st.agentEntries(), func(entry agentEntry) bool {
		return entry.pane == nil || entry.ref.ID != "" && agents.TellsState(entry.run.ID)
	}) {
		// All of it is in this process.
		if st.followTerminals(time.Now()) {
			s.invalidate()
		}
		s.scheduleTerminalsRead()
		return
	}
	store := a.terminalStore()
	st.reading = true
	if scan {
		st.scanned, st.stirred = time.Now(), false
	}
	seq := st.seq
	away := st.awayShells()
	shells, folders, before, known := st.ownShells(), st.terminalFolders(), st.running, st.found
	st.also = agentPrograms(*s.currentSettings())
	st.held = make(map[int]agents.Held, len(st.status))
	for shell, status := range st.status {
		st.held[shell] = agents.Held{PID: status.pid, Birth: status.birth}
	}
	go func() {
		defer a.recoverBackground()
		var running []termhost.Info
		var found map[int]agents.Running
		scanned := false
		var says map[int]agents.State
		var lost lostTerminals
		done := func() {
			s.postMain(func() {
				st.reading = false
				if seq == st.seq {
					changed := !slices.EqualFunc(st.running, running, sameTerminal)
					st.running, st.says = running, says
					st.noteShellPIDs()
					s.tellLostTerminals(lost)
					if changed {
						s.invalidate()
					}
				}
				// What is shown of an agent may change with its screen alone.
				changed := scanned && st.setAgents(found)
				if (scanned || !scan) && st.followTerminals(time.Now()) || changed {
					s.invalidate()
				}
				if scanned {
					st.noteAgents()
				}
				s.scheduleTerminalsRead()
			})
		}
		defer func() { done() }()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if !scan {
			running = st.listShells(ctx, store, before)
			lost = lostSince(store, before, running)
			st.readScreens(ctx, store, running, known, folders)
			says = agentsSay(store, running, known)
			return
		}
		running, found, scanned = st.readShells(ctx, store, before, shells, away, folders)
		if scanned {
			known = found
		}
		says = agentsSay(store, running, known)
		lost = lostSince(store, before, running)
	}()
}

func sameTerminal(a, b termhost.Info) bool {
	return a.Ref == b.Ref && a.Root == b.Root && a.PID == b.PID && a.Title == b.Title &&
		a.Name == b.Name && a.NamePID == b.NamePID && a.Parent == b.Parent && a.PinnedPID == b.PinnedPID
}

func (s *shell) scheduleTerminalsRead() {
	st := &s.terminals
	if st.timer != nil {
		st.timer.Stop()
		st.timer = nil
	}
	// Off the page the reading goes on for the marks and the notifications, in a
	// real window only: a test asks for its own.
	if !s.activeTab().isTerminals() && s.window == nil || !s.watchesTerminals() {
		return
	}
	every := shellsReadEvery
	for _, status := range st.status {
		every = min(every, agentsReadEvery)
		if !status.calm.IsZero() {
			every = calmReadEvery
		}
	}
	st.timer = safeAfterFunc(every, func() {
		s.postMain(func() {
			st.timer = nil
			if s.watchesTerminals() {
				s.readTerminalsNow(st.scanDue(time.Now()))
			}
		})
	})
}

// scanDue says the processes should be read again.
func (st *terminalsState) scanDue(now time.Time) bool {
	since := now.Sub(st.scanned)
	if st.stirred || since >= processesReadEvery || len(st.missed) > 0 && since >= shellsReadEvery {
		return true
	}
	return since >= shellsReadEvery && slices.ContainsFunc(st.shellEntries(), func(entry agentEntry) bool {
		return entry.run.ID == "" || entry.run.Behind
	})
}

// terminalsTarget is the app whose panel this page draws, nil on other pages.
func (a *app) terminalsTarget() *app {
	if a.terminals == nil || a.terminals.target == nil {
		return nil
	}
	return a.terminals.target.app
}

// terminalKeysApp is the app whose shell has the keyboard, nil when none has.
func (a *app) terminalKeysApp() *app {
	if a.terminals != nil && a.terminals.peeking() {
		return nil // its tabs and splits are not on show
	}
	if target := a.terminalsTarget(); target != nil && target.terminalFocused() {
		return target
	}
	if a.terminalFocused() {
		return a
	}
	return nil
}

// leaveTerminalsPage goes to the repository's own tab, for what a click in one
// of its shells shows there.
func (a *app) leaveTerminalsPage() {
	if a.term.onPage && a.showOwnTab != nil {
		a.showOwnTab()
	}
}

// ---- View ---------------------------------------------------------------

func (a *app) terminalsView() {
	st := a.terminals
	if st == nil {
		return
	}
	if st.railW <= 0 {
		st.railW = 270
	}
	if st.listShare <= 0 || st.listShare >= 100 {
		st.listShare = 50
	}
	withBackdrop(ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
		themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })), a.drawWorkspaceBackdrop).Children(func() {
		a.terminalsSplit(st)
	})
	a.terminalsPeekModal(st)
}

func (a *app) terminalsRail(st *terminalsState) {
	// The workspaces and the agents have a card each, and half of the height
	// until the user drags it otherwise.
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Role(ui.RoleGroup).Label(tr("Terminals by repository")).Children(func() {
		paneSplitVerticalPercent(&st.listShare, func() { a.terminalsRepositories(st) }, func() { a.terminalsAgents(st) })
	})
}

// terminalsListCard is the card of one of the page's two lists.
func terminalsListCard() ui.Element {
	return terminalIslandCard(ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.Padding(10, 10), s.Gap(6)))
}

func (a *app) terminalsRepositories(st *terminalsState) {
	terminalsListCard().Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap), s.Padding(0, 0, 0, 8)).Children(func() {
			ui.Text(tr("Workspaces")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.SingleLine(true))
			flatIconButton("New workspace", "New workspace in the folder on show", plusIcon, 14, 4, nil, st.shell.newTerminalSpace)
			flatIconButton("Collapse the list", "Collapse the list", paneExpandedIcon, 15, 4, nil, func() { st.foldRail(true) })
		})
		ui.ScrollView().Label(tr("Workspaces")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			a.terminalsGroups(st, st.machineGroups, func(key string) { a.terminalsRow(st, key) })
		})
	})
}

func (st *terminalsState) entryKeys() []string {
	entries := st.entries()
	keys := make([]string, len(entries))
	for i, entry := range entries {
		keys[i] = entry.key
	}
	return keys
}

func (st *terminalsState) entry(key string) terminalsEntry {
	for _, entry := range st.entries() {
		if entry.key == key {
			return entry
		}
	}
	return terminalsEntry{key: key}
}

// terminalsRowActions is what a click, a right click and the palette do with an
// entry, as a row or as a tile.
func (a *app) terminalsRowActions(st *terminalsState, key string, row ui.Element) {
	row.Label(live(func() string { return tr("Show terminals of") + " " + st.entry(key).name })).
		OnClick(handler(func() {
			st.selected = key
			st.shell.syncTerminals()
			st.shell.startSpaceTerminal()
		}))
	row.PopoverMenu(safeEvent(func(m *ui.Menu) { a.terminalsRowMenu(st, key, m) }))
	st.draggedToPlace(key, row)
	a.terminalsRowColors(st, key, row)
}

func (a *app) terminalsRow(st *terminalsState, key string) {
	row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 8), cornerRadius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if st.shownKey() == key {
				return s.Background(s.Palette.SurfaceHover)
			}
			return s.Attr{}
		}))
	a.terminalsRowActions(st, key, row)
	row.Tooltip(live(func() string {
		entry := st.entry(key)
		if folder := entry.folder(); folder != "" || !entry.free {
			return folder
		}
		return tr("without a repository")
	}))
	mark := func() agentMark {
		return st.markOf(func(entry agentEntry) bool { return entry.terminals == key })
	}
	row.Children(func() {
		a.terminalsColorTile(st, key, 20)
		ui.Text(live(func() string { return st.entry(key).name })).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		ui.Text(live(func() string {
			switch entry := st.entry(key); {
			case mark() == markWaiting:
				// The room is for the name.
			case entry.open:
				return entry.tab.app.currentBranchName()
			case !entry.free:
				return tr("not open")
			}
			return ""
		})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.MaxWidth(90))
		ui.Show(liveBool(func() bool { entry := st.entry(key); return entry.open && len(entry.tab.app.snapshot.Files) > 0 }), func() {
			ui.Box().Label(tr("Uncommitted changes")).Tooltip(tr("Uncommitted changes")).
				Style(s.Width(7), s.Height(7), cornerRadius(4), s.NoShrink(true), s.Background(s.Palette.Warning.Alpha(0.75)))
		})
		agentBadge(mark)
		ui.Show(liveBool(func() bool { return st.entry(key).count > 1 }), func() {
			pillBadge(live(func() string { return strconvCount(st.entry(key).count) }))
		})
	})
}

// openTerminalsRepository shows the repository's own tab, opening it if need be.
func (a *app) openTerminalsRepository(st *terminalsState, key string) {
	entry := st.entry(key)
	if entry.open {
		st.shell.request(func() { st.shell.activateTab(entry.tab) })
	} else if entry.path != "" && a.openTab != nil {
		a.openTab(entry.path, openGitOnly)
	}
}

func (a *app) terminalsPanel(st *terminalsState) {
	// By number: the tab itself holds a whole repository's state.
	ui.DynamicOn(live(func() uint64 {
		if st.target == nil {
			return 0
		}
		return st.target.id
	}), func(id uint64) {
		target := st.target
		if target == nil || id == 0 {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(terminalIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No terminals are open.")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		a.terminalsPanelOf(st, target)
	})
}

// terminalsPanelOf draws a repository's own panel, with the dialogs its
// buttons open and the notifications it sends. What it is, the list tells, whose
// menu also renames and closes it.
func (a *app) terminalsPanelOf(st *terminalsState, target *tab) {
	window, shown := ui.Current(), target.app
	shown.attachUI()
	shown.keyWindow = window
	if shown.openExternalURL == nil {
		shown.openExternalURL = a.openExternalURL
	}
	shown.term.pageTools = func() {
		flatIconButton("Terminal commands", tr("Terminal commands")+" ("+cmdShortcutChord()+"+Shift+P)", commandIcon, 15, 5, nil, st.shell.openTerminalPalette)
		a.themeMenuButton(quietButton(5))
		flatIconButton("Terminal settings", "Terminal settings", settingsIcon, 15, 5, nil, func() { a.openSettingsSection(settingsPageTerminal) })
	}
	ui.Watch(func() int { return uiRevision().Get() }, safeEvent2(func(_, _ int) { shown.flushToasts(window) }))
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		shown.terminalPageView()
	})
	// In the card, the repository has all of its dialogs.
	ui.Show(live(func() bool { return shown.onCard == nil }), func() {
		shown.terminalRenameModal()
		shown.confirmModal()
	})
}
