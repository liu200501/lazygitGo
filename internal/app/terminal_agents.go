package app

import (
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
var findTerminalAgents = agents.Find

// agentEntry is a shell, where it is, and what runs in it.
type agentEntry struct {
	key, terminals string // terminals is the key of the repository's entry
	run            agents.Running
	where, path    string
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
			pid := session.shellPID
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
	st.selected = entry.terminals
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

// scanAgents looks for agents. It is false when it could not tell in time,
// and what was found before stands.
func (st *terminalsState) scanAgents(shells []int, folders map[int]string) (map[int]agents.Running, bool) {
	if len(shells) == 0 {
		return nil, true
	}
	if !st.scanning.CompareAndSwap(false, true) {
		return nil, false
	}
	result := make(chan map[int]agents.Running, 1)
	go func() {
		defer st.scanning.Store(false)
		defer safego.Recover()
		found := findTerminalAgents(shells)
		describeAgents(found, folders)
		result <- found
	}()
	select {
	case found := <-result:
		return found, true
	case <-time.After(agentsScanWait):
		return nil, false
	}
}

// setAgents takes in a scan, and says whether it changed what is shown.
func (st *terminalsState) setAgents(found map[int]agents.Running) bool {
	if maps.Equal(st.found, found) {
		return false
	}
	st.found = found
	return true
}

// ---- View ---------------------------------------------------------------

func (a *app) terminalsAgents(st *terminalsState) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.MaxHeight(s.Percent(45))).Children(func() {
		ui.Divider()
		ui.Text(tr("Agents")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(6, 8, 2, 8))
		ui.Show(liveBool(func() bool { return len(st.agentEntries()) > 0 }), func() {
			ui.ScrollView().Label(tr("Agents")).Style(s.MinHeight(0), s.Shrink(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.For(live(func() []string {
						entries := st.agentEntries()
						keys := make([]string, len(entries))
						for i, entry := range entries {
							keys[i] = entry.key
						}
						return keys
					}), func(key string) string { return key }, func(key string) { a.terminalsAgentRow(st, key) })
				})
			})
		}, func() {
			ui.Text(tr("Coding agents that run in these terminals show up here.")).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(0, 8, 6, 8))
		})
	})
}

func (a *app) terminalsAgentRow(st *terminalsState, key string) {
	entry := func() agentEntry { found, _ := st.agentEntry(key); return found }
	mark := func() agentMark { return st.status[entry().pid].mark() }
	row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 8), cornerRadius(6),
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
		OnClick(handler(func() { st.showAgent(key) }))
	row.Children(func() {
		ui.Icon(sparkIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(live(func() string { return entry().run.Name })).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				ui.Text(live(func() string { return tr(mark().label()) })).Style(smallText(1), s.SingleLine(true), s.NoShrink(true),
					s.Dynamic(func() s.Attr { trackUI(); return s.TextColor(mark().color()) }))
				agentDot(mark)
			})
			ui.Text(live(func() string { return entry().where })).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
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
