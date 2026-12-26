package app

import (
	"context"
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
// strip holds them until the repository opens. The free terminals belong to no
// repository, and are always there to use.

// freeTerminalsRoot stands for the repository of the free terminals. It is not a
// path, so that a repository in the home folder stays apart from them.
const freeTerminalsRoot = "terminals:free"

// terminalsReadEvery is how often the shells, and what runs in them, are read.
const terminalsReadEvery = 2 * time.Second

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
	// free is the tab outside the strip of the shells without a repository. It
	// lives as long as the window: they may run in this process.
	free *tab
	// running are the background shells as last read.
	running []termhost.Info
	reading bool
	// found is what runs in the shells, status what the agents among it are
	// doing, and commands the other programs, by the shell's process.
	found    map[int]agents.Running
	status   map[int]*agentStatus
	commands map[int]commandRun
	// told is when a program's own notification was last shown, by shell.
	told map[string]time.Time
	// scanning is set while the processes are read, on which a system may hang.
	scanning atomic.Bool
	seq      int
	timer    *time.Timer
	railW    float32
}

// terminalsEntry is a row of the page's list.
type terminalsEntry struct {
	key, name, path string
	count           int
	// open is set for a page of the strip, which tab then is, and free for the
	// terminals without a repository.
	open, free bool
	tab        *tab
}

func (t *tab) isTerminals() bool { return t != nil && t.app != nil && t.app.terminals != nil }

// ownPage says the tab is a page of the app's own: not a repository, nor Home.
func (t *tab) ownPage() bool { return t.isOverview() || t.isWorkbench() || t.isTerminals() }

// terminalsKey names a tab's shells: by its repository, which a holder shares.
func (t *tab) terminalsKey() string {
	if t.app.term.free {
		return freeTerminalsRoot
	}
	if t.app.state == stateReady || t.app.term.holder {
		return t.path()
	}
	return "page:" + strconvCount(int(t.id))
}

// showTerminals shows the one Terminals page, on the repository it was asked
// for from, or on the free terminals, where a shell is then ready to use.
func (s *shell) showTerminals() {
	st := &s.terminals
	defer s.startFreeTerminal(false)
	if from := s.activeTab(); from != nil && !from.isTerminals() && (from.app.state == stateReady || from.app.terminalSessionCount() > 0) {
		st.selected = from.terminalsKey()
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

// freeTerminals is the tab of the free terminals, connected to those that ran on.
func (s *shell) freeTerminals() *tab {
	st := &s.terminals
	if st.free == nil {
		st.free = s.newTab("")
		s.pushSettings(st.free.app)
		st.free.app.snapshot.Root = freeTerminalsRoot
		st.free.app.term.free = true
		st.free.app.restoreKeptTerminals()
	}
	return st.free
}

// startFreeTerminal opens a shell among the free terminals: one more, or only
// the first of them where they are what the page shows.
func (s *shell) startFreeTerminal(more bool) {
	st := &s.terminals
	if more {
		st.selected = freeTerminalsRoot
	} else if !s.activeTab().isTerminals() || st.shownKey() != freeTerminalsRoot {
		return
	}
	s.syncTerminals()
	if st.target == nil || st.target != st.free {
		return
	}
	switch a := st.free.app; {
	case a.terminalSessionCount() == 0:
		a.ensureTerminalSession()
	case more:
		a.newTerminalTab()
	}
	redraw()
}

// entries lists the free terminals, the open repositories, then those with
// background shells only.
func (st *terminalsState) entries() []terminalsEntry {
	var list, closed []terminalsEntry
	seen := map[string]bool{freeTerminalsRoot: true}
	free := terminalsEntry{key: freeTerminalsRoot, name: tr("General"), free: true, tab: st.free}
	if st.free != nil {
		free.count = st.free.app.terminalSessionCount()
	} else {
		for _, info := range st.running {
			if info.Root == freeTerminalsRoot {
				free.count++
			}
		}
	}
	list = append(list, free)
	for _, t := range st.shell.tabs {
		if t == nil || t.app == nil || t.isTerminals() || t.app.state != stateReady && t.app.terminalSessionCount() == 0 {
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
	add := func(root string, holder *tab, count int) {
		if !seen[root] {
			seen[root] = true
			closed = append(closed, terminalsEntry{key: root, name: st.shell.repositoryTitle(root), path: root, count: count, tab: holder})
		}
	}
	for root, holder := range st.holders {
		add(root, holder, holder.app.terminalSessionCount())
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

// syncTerminals points the page at the chosen repository's panel, and gives the
// panel back to the repository's own page when Terminals is left. It runs after
// each change, so it does nothing unless the target moved.
func (s *shell) syncTerminals() {
	st := &s.terminals
	if st.shell == nil {
		return
	}
	if st.timer == nil && !st.reading {
		s.scheduleTerminalsRead()
	}
	var target *tab
	if s.activeTab().isTerminals() {
		key := st.shownKey()
		for _, entry := range st.entries() {
			if entry.key == key {
				if target = entry.tab; target == nil && entry.free {
					target = s.freeTerminals()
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

// terminalsSettingsDiffer compares the settings a panel follows while another
// page's app has the settings dialog.
func terminalsSettingsDiffer(a, b appSettings) bool {
	return a.Theme != b.Theme || a.TerminalFollowTheme != b.TerminalFollowTheme || a.KeepTerminals != b.KeepTerminals ||
		a.Language != b.Language || a.EditorCommand != b.EditorCommand || a.RestoreTerminals != b.RestoreTerminals ||
		a.TerminalCopyOnSelect != b.TerminalCopyOnSelect || a.TerminalRightClickPaste != b.TerminalRightClickPaste || a.DisableShortcuts != b.DisableShortcuts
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
}

// readTerminals asks which shells run in the background, for the page and for
// Home's count, and again after a while for as long as the page is on screen.
func (s *shell) readTerminals() {
	st, a := &s.terminals, s.activeApp()
	if a == nil || st.shell == nil || st.reading {
		return
	}
	store := a.terminalStore()
	st.reading = true
	seq := st.seq
	shells, folders := st.ownShells(), st.terminalFolders()
	go func() {
		defer a.recoverBackground()
		var running []termhost.Info
		var found map[int]agents.Running
		scanned := false
		done := func() {
			s.postMain(func() {
				st.reading = false
				if seq == st.seq {
					changed := !slices.EqualFunc(st.running, running, sameTerminal)
					st.running = running
					if changed {
						s.invalidate()
					}
				}
				if scanned {
					// What is shown of an agent may change with its screen alone.
					changed := st.setAgents(found)
					if st.followTerminals(time.Now()) || changed {
						s.invalidate()
					}
					st.noteAgents()
				}
				s.scheduleTerminalsRead()
			})
		}
		defer func() { done() }()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		running, found, scanned = st.readShells(ctx, store, shells, folders)
	}()
}

func sameTerminal(a, b termhost.Info) bool {
	return a.Ref == b.Ref && a.Root == b.Root && a.PID == b.PID && a.Title == b.Title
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
	st.timer = safeAfterFunc(terminalsReadEvery, func() {
		s.postMain(func() {
			st.timer = nil
			if s.watchesTerminals() {
				s.readTerminals()
			}
		})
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
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
		themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
		paneSplit(&st.railW, func() { a.terminalsRail(st) }, func() { a.terminalsPanel(st) })
		a.workbenchStatusBar()
	})
}

func (a *app) terminalsRail(st *terminalsState) {
	// The repositories and the agents have a card each, and half of the height,
	// however long their lists are.
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Role(ui.RoleGroup).Label(tr("Terminals by repository")).Children(func() {
		a.terminalsRepositories(st)
		a.terminalsAgents(st)
	})
}

// terminalsListCard is the card of one of the page's two lists.
func terminalsListCard() ui.Element {
	return islandCard(ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.Padding(10, 10), s.Gap(6)))
}

func (a *app) terminalsRepositories(st *terminalsState) {
	terminalsListCard().Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap), s.Padding(0, 0, 0, 8)).Children(func() {
			ui.Text(tr("Repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.SingleLine(true))
			flatIconButton("Go to a terminal or agent", "Go to a terminal or agent", searchIcon, 14, 4, nil, st.shell.openTerminalPicker)
			flatIconButton("New general terminal", "Open a terminal that belongs to no repository", plusIcon, 14, 4, nil, func() { st.shell.startFreeTerminal(true) })
		})
		ui.ScrollView().Label(tr("Repositories")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.For(live(func() []string {
					entries := st.entries()
					keys := make([]string, len(entries))
					for i, entry := range entries {
						keys[i] = entry.key
					}
					return keys
				}), func(key string) string { return key }, func(key string) { a.terminalsRow(st, key) })
			})
		})
	})
}

func (st *terminalsState) entry(key string) terminalsEntry {
	for _, entry := range st.entries() {
		if entry.key == key {
			return entry
		}
	}
	return terminalsEntry{key: key}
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
	row.Label(live(func() string { return tr("Show terminals of") + " " + st.entry(key).name })).
		Tooltip(live(func() string { return st.entry(key).path })).
		OnClick(handler(func() {
			st.selected = key
			st.shell.syncTerminals()
		}))
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		entry := st.entry(key)
		if entry.path == "" {
			return
		}
		label := "Open repository"
		if entry.open {
			label = "Go to repository"
		}
		m.Item(tr(label)).OnClick(handler(func() { a.openTerminalsRepository(st, key) }))
	}))
	row.Children(func() {
		ui.Icon(terminalIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(live(func() string { return st.entry(key).name })).Style(s.SingleLine(true))
			ui.Show(liveBool(func() bool { return !st.entry(key).open }), func() {
				note := "not open"
				if key == freeTerminalsRoot {
					note = "without a repository"
				}
				ui.Text(tr(note)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
		})
		agentDot(func() agentMark {
			return st.markOf(func(entry agentEntry) bool { return entry.terminals == key })
		})
		ui.Show(liveBool(func() bool { return st.entry(key).count > 0 }), func() {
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
// buttons open and the notifications it sends.
func (a *app) terminalsPanelOf(st *terminalsState, target *tab) {
	window, shown, key := ui.Current(), target.app, target.terminalsKey()
	shown.attachUI()
	shown.keyWindow = window
	if shown.openExternalURL == nil {
		shown.openExternalURL = a.openExternalURL
	}
	ui.Watch(func() int { return uiRevision().Get() }, safeEvent2(func(_, _ int) { shown.flushToasts(window) }))
	// Apart from the lists by the gap the docked terminal keeps from its page.
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Dynamic(func() s.Attr {
		trackUI()
		return s.Padding(0, 0, 0, islandRegionGap())
	})).Children(func() {
		islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 8, 4, 12), s.MinHeight(38), s.NoShrink(true))).Children(func() {
			ui.Text(live(func() string { return st.entry(key).name })).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
			ui.Text(live(func() string { return st.entry(key).path })).Style(smallText(1), s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			ui.Show(liveBool(func() bool { return st.entry(key).path != "" }), func() {
				ui.DynamicOn(live(func() bool { return st.entry(key).open }), func(open bool) {
					label := "Open repository"
					if open {
						label = "Go to repository"
					}
					navButton(tr(label)).OnClick(handler(func() { a.openTerminalsRepository(st, key) }))
				})
			})
		})
		shown.terminalPageView()
	})
	shown.terminalRenameModal()
	shown.confirmModal()
}
