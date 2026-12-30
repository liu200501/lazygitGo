package app

import (
	"cmp"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Terminals page lists the coding agents that run in the terminals, by the
// programs below each shell (package agents).

// findTerminalAgents is a seam for tests.
var findTerminalAgents = agents.FindAlso

// agentPrograms are the programs the user counts as agents.
func agentPrograms(settings appSettings) []string {
	return strings.FieldsFunc(settings.AgentPrograms, func(r rune) bool { return r == ',' || r == ' ' })
}

// agentEntry is a shell, where it is, and what runs in it.
type agentEntry struct {
	key, terminals string // terminals is the key of the repository's entry
	run            agents.Running
	where, path    string
	title          string // what the program calls what it does
	pid            int
	session        uint64       // 0 where no tab holds the shell yet
	ref            termhost.Ref // of a kept shell
	tab            *tab
	pane           *terminal.Terminal
	// open says the repository has a tab in the strip.
	open bool
}

// ownShells are the shells that run in this process, by their number.
func (st *terminalsState) ownShells() []int {
	var pids []int
	for _, entry := range st.entries() {
		if entry.tab == nil {
			continue
		}
		for _, session := range entry.tab.app.term.sessions {
			if session.shellPID != 0 && session.kept == nil {
				pids = append(pids, session.shellPID)
			}
		}
	}
	return pids
}

// agentEntries lists the agents in the order of the repositories and terminals.
func (st *terminalsState) agentEntries() []agentEntry {
	if len(st.found) == 0 {
		return nil
	}
	return slices.DeleteFunc(st.shellEntries(), func(entry agentEntry) bool { return entry.run.ID == "" })
}

// shellEntries lists every shell that has not ended.
func (st *terminalsState) shellEntries() []agentEntry {
	pids := make(map[termhost.Ref]int, len(st.running))
	for _, info := range st.running {
		pids[info.Ref] = info.PID
	}
	var list []agentEntry
	add := func(entry terminalsEntry, found agentEntry, title string) {
		found.terminals, found.tab, found.where, found.path, found.open = entry.key, entry.tab, entry.name, entry.path, entry.open
		if found.pid != 0 {
			found.run = st.found[found.pid]
		}
		if title = calmTitle(title); title != "" && title != entry.name {
			found.where += " · " + title
			found.title = title
		}
		list = append(list, found)
	}
	for _, entry := range st.entries() {
		if entry.tab == nil {
			for _, info := range st.running {
				if info.Root == entry.key {
					add(entry, agentEntry{key: "kept:" + info.Host + "/" + info.ID, pid: info.PID, ref: info.Ref}, info.Title)
				}
			}
			continue
		}
		for i := range entry.tab.app.term.sessions {
			session := &entry.tab.app.term.sessions[i]
			if session.ended != "" || session.id == 0 {
				continue
			}
			pid := cmp.Or(session.shellPID, session.away.shell)
			if session.keptRef.ID != "" {
				pid = pids[session.keptRef]
			}
			title := session.name
			if title == "" {
				title = terminalReportedTitle(session)
			}
			add(entry, agentEntry{key: fmt.Sprintf("%d:%d", entry.tab.id, session.id), pid: pid, session: session.id, ref: session.keptRef, pane: session.pane}, title)
		}
	}
	return list
}

func (st *terminalsState) shellEntry(key string) (agentEntry, bool) {
	for _, entry := range st.shellEntries() {
		// A kept shell goes by its reference until a tab holds it.
		if entry.key == key || entry.ref.ID != "" && "kept:"+entry.ref.Host+"/"+entry.ref.ID == key {
			return entry, true
		}
	}
	return agentEntry{}, false
}

func (st *terminalsState) agentEntry(key string) (agentEntry, bool) {
	for _, entry := range st.agentEntries() {
		if entry.key == key {
			return entry, true
		}
	}
	return agentEntry{}, false
}

// showAgent brings an agent's terminal to the front of the page, with the
// keyboard in it.
func (st *terminalsState) showAgent(key string) {
	entry, ok := st.shellEntry(key)
	if !ok {
		return
	}
	st.endPeek()
	st.selected = entry.terminals
	st.card.showTerminals()
	st.shell.syncTerminals()
	if st.target == nil {
		return
	}
	target := st.target.app
	for i := range target.term.sessions {
		session := &target.term.sessions[i]
		if entry.session != 0 && session.id == entry.session || entry.session == 0 && session.keptRef == entry.ref {
			target.showTerminalSession(session.id)
			return
		}
	}
}

// showTerminalSession selects a shell, whichever tab and split it is in.
func (a *app) showTerminalSession(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return
	}
	a.selectTerminalGroup(session.groupID)
	if a.terminalGroupZoomed(session.groupID) && a.term.zoomed != id {
		a.term.zoomed = 0
	}
	a.term.active, _ = a.terminalSessionByID(id)
	a.storeTerminalLayout()
	// One that is not on screen yet takes the focus as it comes up.
	if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", id)]; handle != nil && handle.Valid() {
		handle.Focus()
	}
	// The palette it may be chosen in gives the keyboard back as it closes, to a
	// shell that is not on screen any more.
	a.keyboardFocus = fmt.Sprintf("terminal-%d", id)
}

// agentsScanWait bounds a scan, so that one that hangs holds up neither the
// list of terminals nor, as no other starts beside it, more than itself.
const agentsScanWait = 2 * time.Second

const (
	// agentsScanGivenUp is how long one may hang before another starts beside it,
	// and maxStuckScans how many may at a time.
	agentsScanGivenUp = 15 * time.Second
	maxStuckScans     = 4
	// agentMisses is how many scans in a row may not see an agent whose process
	// goes on, before it is taken to be over: a system does not always say what a
	// process is, as while it is busy.
	agentMisses = 3
)

// scanAgents looks for agents. It is false when it could not tell in time,
// and what was found before stands.
func (st *terminalsState) scanAgents(shells []int, away []awayShell, folders map[int]string) (map[int]agents.Running, bool) {
	if len(shells) == 0 && len(away) == 0 {
		return nil, true
	}
	begun, before := time.Now().UnixNano(), st.scanning.Load()
	if before != 0 {
		// One that hangs is given up, but not without end.
		if time.Duration(begun-before) < agentsScanGivenUp || st.stuck.Load() >= maxStuckScans {
			return nil, false
		}
	}
	if !st.scanning.CompareAndSwap(before, begun) {
		return nil, false
	}
	if before != 0 {
		st.stuck.Add(1)
	}
	result := make(chan map[int]agents.Running, 1)
	also, held := st.also, st.held
	go func() {
		defer func() {
			if !st.scanning.CompareAndSwap(begun, 0) {
				st.stuck.Add(-1) // another took its place
			}
		}()
		defer safego.Recover()
		var found map[int]agents.Running
		if len(shells) > 0 {
			if found = findTerminalAgents(shells, also, held); found != nil {
				describeAgents(found, folders)
			}
		} else {
			found = map[int]agents.Running{}
		}
		if found != nil {
			st.addAway(found, shells, away, also, held)
		}
		result <- found
	}()
	select {
	case found := <-result:
		return found, found != nil
	case <-time.After(agentsScanWait):
		return nil, false
	}
}

// setAgents takes in a scan, and says whether it changed what is shown.
func (st *terminalsState) setAgents(found map[int]agents.Running) bool {
	st.nameReporting(found)
	found = st.keepMissed(found)
	if maps.Equal(st.found, found) {
		return false
	}
	st.found = found
	return true
}

// keepMissed leaves an agent in its shell that this scan did not see though its
// process goes on.
func (st *terminalsState) keepMissed(found map[int]agents.Running) map[int]agents.Running {
	missed := map[int]int{}
	for shell, before := range st.found {
		if before.ID == "" || found[shell].ID != "" || strings.HasPrefix(before.ID, reportingAgent) || !agentRuns(before) {
			continue
		}
		if times := st.missed[shell] + 1; times < agentMisses {
			if found == nil {
				found = map[int]agents.Running{}
			}
			missed[shell], found[shell] = times, before
		}
	}
	st.missed = missed
	return found
}

// agentRuns is a seam for tests.
var agentRuns = agents.Runs

// infoOf is what was last read of a kept shell.
func (st *terminalsState) infoOf(ref termhost.Ref) (termhost.Info, bool) {
	if ref.ID != "" {
		for _, info := range st.running {
			if info.Ref == ref {
				return info, true
			}
		}
	}
	return termhost.Info{}, false
}

// programReports are what the programs in a shell say of their work (OSC 7501).
func (st *terminalsState) programReports(entry agentEntry) []terminal.ProgramStatus {
	if entry.pane != nil {
		return entry.pane.ProgramStatuses()
	}
	info, _ := st.infoOf(entry.ref)
	return hostPrograms(info)
}

func hostPrograms(info termhost.Info) []terminal.ProgramStatus {
	var reports []terminal.ProgramStatus
	for _, report := range info.Programs {
		reports = append(reports, terminal.ProgramStatus{ID: report.ID, State: terminal.ProgramState(report.State), Kind: report.Kind, App: report.App, Title: report.Title, Message: report.Message})
	}
	return reports
}

// nameReporting takes a program for an agent when it reports its state to the
// terminal (OSC 7501), whether its name is known or not. A report of being done
// stays after the program that made it, so one that was not seen at work must
// have the program's name.
func (st *terminalsState) nameReporting(found map[int]agents.Running) {
	for _, entry := range st.shellEntries() {
		run := found[entry.pid]
		if run.ID != "" || run.Program == "" {
			continue
		}
		if before := st.found[entry.pid]; before.PID == run.PID && before.ID == reportingAgent+run.Program {
			run.Kind = before.Kind
			found[entry.pid] = run
			continue
		}
		for _, report := range st.programReports(entry) {
			atWork := report.State == terminal.ProgramWorking || report.State == terminal.ProgramBlocked
			if !atWork && !strings.EqualFold(report.App, run.Program) {
				continue
			}
			name := report.App
			if name == "" {
				name = run.Program
			}
			run.Kind = agents.Kind{ID: reportingAgent + run.Program, Name: name}
			found[entry.pid] = run
			break
		}
	}
}

// reportingAgent starts the ID of an agent known only by its own reports.
const reportingAgent = "reports:"

// ---- View ---------------------------------------------------------------

func (a *app) terminalsAgents(st *terminalsState) {
	terminalsListCard().Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap), s.Padding(0, 0, 0, 8)).Children(func() {
			ui.Text(tr("Agents")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.SingleLine(true))
			sort := quietButton(4).Label(tr("Sort agents")).Tooltip(tr("Sort agents"))
			sort.PopoverMenuButton(safeEvent(st.agentsMenu))
			keepStopArrows(sort)
			sort.Children(func() {
				ui.DynamicOn(live(func() bool { return st.agentsByState }), func(byState bool) {
					icon := layersIcon
					if byState {
						icon = historyIcon
					}
					ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
				})
			})
		})
		ui.Show(liveBool(func() bool { return len(st.agentEntries()) > 0 }), func() {
			ui.ScrollView().Label(tr("Agents")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				a.terminalsGroups(st, st.agentGroups, func(key string) { a.terminalsAgentRow(st, key) })
			})
		}, func() {
			ui.Text(tr("Coding agents that run in these terminals show up here.")).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(0, 8, 6, 8))
		})
	})
}

// agentsMenu chooses the order of the agents.
func (st *terminalsState) agentsMenu(m *ui.Menu) {
	toolbarMenuItem(m, "Priority", historyIcon, func() { st.agentsByState = true }).
		Tooltip(tr("Those that need you first, then by what they are doing")).Checked(st.agentsByState)
	toolbarMenuItem(m, "Grouped by workspace", layersIcon, func() { st.agentsByState = false }).
		Tooltip(tr("The agents of each workspace together")).Checked(!st.agentsByState)
}

func (a *app) terminalsAgentRow(st *terminalsState, key string) {
	entry := func() agentEntry { found, _ := st.agentEntry(key); return found }
	mark := func() agentMark { return st.status[entry().pid].mark() }
	row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), cornerRadius(6),
		s.Dynamic(func() s.Attr {
			return s.Padding(6, 8, 6, 8+float32(live(func() int { return st.agentDepth(key) })())*agentIndent)
		}),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if e := entry(); e.session != 0 && e.tab == st.target {
				if active := e.tab.app.activeTerminal(); active != nil && active.id == e.session {
					return s.Background(s.Palette.SurfaceHover)
				}
			}
			return s.Attr{}
		}))
	row.Label(live(func() string {
		e := entry()
		return tr("Go to agent") + " " + e.run.Name + " · " + e.where + " · " + tr(mark().label())
	})).
		Tooltip(live(func() string { return entry().where })).
		OnClick(handler(func() { st.openAgent(key) }))
	hovered := ui.NewSignal(false)
	row.OnHover(safeEvent(func(in bool) { hovered.Set(in) }))
	row.PopoverMenu(safeEvent(func(m *ui.Menu) { st.pinMenu(m, key) }))
	row.Children(func() {
		ui.DynamicOn(live(func() agents.Kind { return entry().run.Kind }), func(kind agents.Kind) { agentIcon(kind, 18) })
		ui.Text(live(func() string { e := entry(); return cmp.Or(st.subAgentName(e), agentTitle(e.title), e.run.Name) })).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0),
			s.Dynamic(func() s.Attr {
				trackUI()
				if m := mark(); m == markIdle || m == markRunning {
					return s.TextColor(s.Palette.TextMuted)
				}
				return s.Attr{}
			}))
		ui.Text(live(func() string {
			// The room of one that needs the user is for its name.
			if (st.agentsByState || st.pinnedKey(key)) && mark() != markWaiting {
				return st.entry(entry().terminals).name
			}
			return ""
		})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.MaxWidth(90))
		ui.Text(live(func() string {
			if status := st.status[entry().pid]; status != nil {
				return status.age
			}
			return ""
		})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
		ui.Show(func() bool { return hovered.Get() }, func() { st.pinButton(key) })
		a.subAgentsToggle(st, key)
		agentBadge(mark)
	})
}

// windowsShellCandidates are this process's children that may be a terminal's
// shell. Windows has no session leaders to go by, only the program.
func windowsShellCandidates(self int, processes []agents.Process) []int {
	var pids []int
	for _, p := range processes {
		if p.Parent != self {
			continue
		}
		switch strings.TrimSuffix(strings.ToLower(p.Name), ".exe") {
		case "pwsh", "powershell", "cmd", "wsl":
			pids = append(pids, p.PID)
		}
	}
	return pids
}

// tracksShellName says a shell's name is read from its process. On Windows the
// name it was started by is its own.
const tracksShellName = runtime.GOOS != "windows"
