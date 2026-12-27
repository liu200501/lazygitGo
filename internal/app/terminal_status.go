package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What the agents in the terminals are doing: working, waiting for the user, or
// done. It is read again every few seconds, shown on the terminals, their tabs
// and repositories, and told in the system's notifications when the user is not
// looking at the terminal.

// agentMark is what is shown of an agent. A later one matters more where one
// mark stands for several agents.
type agentMark uint8

const (
	markNone agentMark = iota
	// markRunning is an agent of which nothing more is known.
	markRunning
	markIdle
	markWorking
	// markDone is one that finished, until its terminal is looked at.
	markDone
	markWaiting
)

func (m agentMark) label() string {
	switch m {
	case markRunning:
		return "Running"
	case markIdle:
		return "Idle"
	case markWorking:
		return "Working"
	case markDone:
		return "Done"
	case markWaiting:
		return "Needs you"
	}
	return ""
}

func (m agentMark) color() s.Color {
	switch m {
	case markWorking:
		return s.Palette.Accent
	case markIdle, markDone:
		return s.Palette.Success
	case markWaiting:
		return s.Palette.Warning
	}
	return s.Palette.TextMuted
}

// agentDot shows a mark, or nothing for none.
func agentDot(mark func() agentMark) {
	ui.Show(liveBool(func() bool { return mark() != markNone }), func() {
		ui.DynamicOn(live(mark), func(shown agentMark) {
			label := tr(shown.label())
			if shown == markWorking {
				ui.Spinner().Label(label).Tooltip(label).Style(s.FontSize(10), s.TextColor(shown.color()), s.NoShrink(true))
				return
			}
			dot := ui.Box().Label(label).Tooltip(label).Style(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))
			switch shown {
			case markDone:
				// News is larger than an agent that merely rests.
				dot.Style(s.Width(12), s.Height(12), s.Radius(6))
			case markRunning:
				// A ring: no more is known.
				dot.Style(s.BorderWidth(1.5), s.BorderColor(shown.color()))
				return
			}
			dot.Style(s.Background(shown.color()))
		})
	})
}

const (
	// agentCalmReads is how many times in a row an agent must be found idle to
	// count as done: between two steps it may seem so for a moment.
	agentCalmReads = 2
	// agentAskReads is how many times in a row a question must be found before
	// the user is called: its words may pass by in what the agent prints.
	agentAskReads = 2
	// agentBlindReads is how long the last state stands while none can be read,
	// as while the agent shows its transcript over its screen.
	agentBlindReads = 5
	// terminalNoticeGap keeps a program from flooding the user.
	terminalNoticeGap = 5 * time.Second
)

// agentStatus follows one agent.
type agentStatus struct {
	id string
	// pid is the agent's process: the same agent started again is another one.
	pid         int
	state       agents.State
	done        bool
	calm, blind int
	// settled says the agent was seen at work or at its prompt, and so is past
	// the questions it starts with. worked is set from its work to the news of
	// its end, asks counts the reads of one question, and watched says the
	// user saw the agent come to rest.
	settled, worked, watched bool
	asks                     int
	// since is when the mark became what it is, and age that as last shown.
	since time.Time
	age   string
}

// agentNews is what a read brought that the user may want to be told.
type agentNews uint8

const (
	newsNone agentNews = iota
	newsWaiting
	newsDone
)

// take adds a read. seen says the user is looking at the terminal.
func (st *agentStatus) take(state agents.State, seen bool) agentNews {
	news := newsNone
	if state != agents.Idle {
		st.calm, st.watched = 0, false
	}
	if state != agents.Unknown {
		st.blind = 0
	}
	switch state {
	case agents.Unknown:
		if st.blind++; st.blind >= agentBlindReads {
			st.state = agents.Unknown
		}
	case agents.Working:
		st.state, st.done, st.settled, st.worked, st.asks = state, false, true, true, 0
	case agents.Waiting:
		if seen {
			// The user has seen this question.
			st.asks = agentAskReads
		} else if st.asks < agentAskReads {
			if st.asks++; st.asks == agentAskReads && st.settled {
				news = newsWaiting
			}
		}
		st.state, st.done = state, false
	case agents.Idle:
		st.asks, st.settled = 0, true
		st.watched = st.watched || seen
		if st.state != agents.Working && st.state != agents.Waiting {
			st.state = state
			break
		}
		if st.calm++; st.calm >= agentCalmReads {
			st.state = state
			if st.worked && !st.watched {
				st.done, news = true, newsDone
			}
			st.worked = false
		}
	}
	if seen {
		st.done, news = false, newsNone
	}
	return news
}

func (st *agentStatus) mark() agentMark {
	switch {
	case st == nil:
		return markRunning
	case st.state == agents.Waiting:
		return markWaiting
	case st.done:
		return markDone
	case st.state == agents.Working:
		return markWorking
	case st.state == agents.Idle:
		return markIdle
	}
	return markRunning
}

// programState is what programs report of themselves (OSC 7501), the most
// pressing first.
func programState(reports []terminal.ProgramStatus) agents.State {
	state := agents.Unknown
	for _, report := range reports {
		switch report.State {
		case terminal.ProgramBlocked:
			return agents.Waiting
		case terminal.ProgramWorking:
			state = agents.Working
		case terminal.ProgramIdle, terminal.ProgramDone, terminal.ProgramError:
			if state == agents.Unknown {
				state = agents.Idle
			}
		}
	}
	return state
}

// agentState reads what the agent in a shell is doing: from its notes,
// else from what it reports to the terminal, else from its screen. A question on
// the screen counts over a note that it is busy, as it is both.
func (st *terminalsState) agentState(entry agentEntry) agents.State {
	title, screen, noted := "", "", entry.run.State
	if pane := entry.pane; pane != nil {
		if noted == agents.Unknown {
			noted = programState(pane.ProgramStatuses())
		}
		title = pane.Title()
		if pane.Viewport().AtBottom {
			screen = termhost.ScreenText(pane)
		}
	} else {
		for _, info := range st.running {
			if info.Ref == entry.ref {
				title, screen = info.Title, info.Screen
			}
		}
	}
	read := agents.ReadScreen(entry.run.ID, title, screen)
	switch {
	case noted == agents.Unknown, noted == agents.Working && read == agents.Waiting:
		return read
	default:
		return noted
	}
}

// commandRun is a command in a shell, since it was first seen.
type commandRun struct {
	program string
	since   time.Time
	// ended says it is over, and seen that the user has looked since. Only one
	// of some length is kept that long.
	ended, seen bool
}

// commandShows is how long a command runs before the terminal's tab tells of it.
const commandShows = 3 * time.Second

// mark is what a terminal's tab and header show of a command.
func (run commandRun) mark(now time.Time) agentMark {
	switch {
	case run.ended && run.seen:
		return markIdle
	case run.ended:
		return markDone
	case now.Sub(run.since) >= commandShows:
		return markRunning
	}
	return markNone
}

// followTerminals takes in what a read found: the agents' states, and the
// commands that ended. It says whether what is shown changed.
func (st *terminalsState) followTerminals(now time.Time) bool {
	changed := false
	present := map[int]bool{}
	for _, entry := range st.shellEntries() {
		if entry.pid == 0 {
			continue
		}
		present[entry.pid] = true
		if entry.run.ID == "" {
			if st.status[entry.pid] != nil {
				delete(st.status, entry.pid)
				changed = true
			}
			before := st.commands[entry.pid].mark(st.read)
			st.followCommand(entry, now)
			changed = changed || st.commands[entry.pid].mark(now) != before
			continue
		}
		delete(st.commands, entry.pid)
		status := st.status[entry.pid]
		first := status == nil || status.id != entry.run.ID || status.pid != entry.run.PID
		if first {
			status = &agentStatus{id: entry.run.ID, pid: entry.run.PID}
			if st.status == nil {
				st.status = map[int]*agentStatus{}
			}
			st.status[entry.pid] = status
		}
		before := status.mark()
		news := status.take(st.agentState(entry), st.shell.looksAt(entry))
		if first || status.mark() != before {
			status.since = now
			changed = true
		}
		if age := agentAge(now.Sub(status.since)); age != status.age {
			status.age = age
			changed = true
		}
		if !first {
			st.shell.tellAgentNews(entry, news)
		}
	}
	for pid := range st.status {
		if !present[pid] {
			delete(st.status, pid)
			changed = true
		}
	}
	for pid := range st.commands {
		if !present[pid] {
			delete(st.commands, pid)
		}
	}
	st.read = now
	return changed
}

func (st *terminalsState) followCommand(entry agentEntry, now time.Time) {
	run, running := st.commands[entry.pid]
	if entry.run.Program != "" {
		// One command may go through several programs, as a build does.
		if !running || run.ended {
			run = commandRun{}
			if st.commands == nil {
				st.commands = map[int]commandRun{}
			}
			run.since = now
		}
		run.program = entry.run.Program
		st.commands[entry.pid] = run
		return
	}
	if !running {
		return
	}
	seen := st.shell.looksAt(entry)
	if run.ended {
		run.seen = run.seen || seen
		st.commands[entry.pid] = run
		return
	}
	if now.Sub(run.since) < commandShows {
		delete(st.commands, entry.pid)
	} else {
		st.commands[entry.pid] = commandRun{program: run.program, since: run.since, ended: true, seen: seen}
	}
	if now.Sub(run.since) >= longOperation && !st.shell.currentSettings().NotifyTerminalCommandsOff && st.shell.activityNow() != windowForeground {
		st.shell.showTerminalNotice(entry.key, tr("Command finished"), run.program+" · "+entry.where)
	}
}

// markOf is the most pressing mark of the shells that match.
func (st *terminalsState) markOf(match func(agentEntry) bool) agentMark {
	mark := markNone
	if len(st.found) == 0 {
		return mark
	}
	for _, entry := range st.agentEntries() {
		if match(entry) {
			mark = max(mark, st.status[entry.pid].mark())
		}
	}
	return mark
}

// shellMark is markOf with the commands that are no agent's.
func (st *terminalsState) shellMark(match func(agentEntry) bool) agentMark {
	mark := st.markOf(match)
	if len(st.commands) == 0 {
		return mark
	}
	for _, entry := range st.shellEntries() {
		if run, ok := st.commands[entry.pid]; ok && match(entry) {
			mark = max(mark, run.mark(st.read))
		}
	}
	return mark
}

// tabMark is the mark a page's tab shows: only what asks for a look. Those of
// repositories that are not open are on the Terminals page's.
func (st *terminalsState) tabMark(t *tab) agentMark {
	mark := st.markOf(func(entry agentEntry) bool {
		if t.isTerminals() {
			return !entry.open
		}
		return entry.tab == t
	})
	if mark < markDone {
		return markNone
	}
	return mark
}

// activityNow is where the window is, as of now.
func (s *shell) activityNow() windowActivity {
	if s.window != nil {
		return nativeWindowActivity(s.window)
	}
	return s.windowActivity
}

// looksAt says the user has the shell in front of them.
func (s *shell) looksAt(entry agentEntry) bool {
	if entry.tab == nil || s.activityNow() != windowForeground {
		return false
	}
	a := entry.tab.app
	if s.activeTab() != entry.tab && !(s.activeTab().isTerminals() && s.terminals.target == entry.tab) {
		return false
	}
	if s.activeTab().isTerminals() && s.terminals.card.hidesTerminals() {
		return false
	}
	_, session := a.terminalSessionByID(entry.session)
	return session != nil && a.terminalVisible() && session.groupID == a.activeTerminalGroup()
}

func (s *shell) tellAgentNews(entry agentEntry, news agentNews) {
	settings := s.currentSettings()
	s.soundAgentNews(news)
	switch {
	case news == newsWaiting && !settings.NotifyAgentWaitingOff:
		s.showTerminalNotice(entry.key, trf("%s needs you", entry.run.Name), entry.where)
	case news == newsDone && !settings.NotifyAgentDoneOff:
		s.showTerminalNotice(entry.key, trf("%s is done", entry.run.Name), entry.where)
	}
}

func (s *shell) showTerminalNotice(key, title, body string) {
	if s.notices == nil || s.currentSettings().DesktopNotificationsOff {
		return
	}
	id := noticeTerminal + ":" + key
	s.notices.show(desktopNotice{id: id, group: id, title: title, body: body})
}

// programNotifies is a program in a terminal that asks for a notification. An
// agent's are left out: it is told of by its state.
func (s *shell) programNotifies(a *app, sessionID uint64, title, body string) {
	st := &s.terminals
	if s.currentSettings().NotifyTerminalProgramsOff || strings.TrimSpace(title+body) == "" {
		return
	}
	for _, entry := range st.shellEntries() {
		if entry.tab == nil || entry.tab.app != a || entry.session != sessionID {
			continue
		}
		now := time.Now()
		if entry.run.ID != "" || s.looksAt(entry) || now.Sub(st.told[entry.key]) < terminalNoticeGap {
			return
		}
		if st.told == nil || len(st.told) > 100 {
			st.told = map[string]time.Time{}
		}
		st.told[entry.key] = now
		if strings.TrimSpace(title) == "" {
			title, body = body, entry.where
		} else if strings.TrimSpace(body) == "" {
			body = entry.where
		}
		s.showTerminalNotice(entry.key, title, body)
		return
	}
}

// goToTerminal leads to a shell from anywhere: to its repository's own tab, or
// to the Terminals page when it is on screen or the repository is not open.
func (s *shell) goToTerminal(key string) {
	st := &s.terminals
	entry, ok := st.shellEntry(key)
	if !ok {
		return
	}
	if entry.open && !s.activeTab().isTerminals() {
		s.activateTab(entry.tab)
		if a := entry.tab.app; !a.modalOpen() {
			a.openTerminal()
			a.showTerminalSession(entry.session)
		}
		s.invalidate()
		return
	}
	s.showTerminals()
	st.showAgent(key)
	s.invalidate()
}

// terminalPlace tells apart the shells of one repository: the shell, its tab
// where there are more, and the folder it is in.
func (s *shell) terminalPlace(entry agentEntry) string {
	if entry.tab == nil {
		for _, info := range s.terminals.running {
			if info.Ref == entry.ref {
				return terminalDisplayDirectory(info.Dir)
			}
		}
		return ""
	}
	a := entry.tab.app
	_, session := a.terminalSessionByID(entry.session)
	if session == nil {
		return ""
	}
	parts := []string{terminalSessionLabel(session)}
	if groups := a.terminalGroups(); len(groups) > 1 {
		parts = append(parts, trf("Tab %d", slices.Index(groups, session.groupID)+1))
	}
	if a.terminalGroupSize(session.groupID) > 1 {
		nth := 0
		for i := range a.term.sessions {
			if a.term.sessions[i].groupID == session.groupID {
				nth++
			}
			if a.term.sessions[i].id == session.id {
				break
			}
		}
		parts = append(parts, trf("Split %d", nth))
	}
	folder := terminalReportedDir(session)
	if folder == "" {
		folder = session.startDir
	}
	if folder != "" {
		parts = append(parts, terminalDisplayDirectory(folder))
	}
	return strings.Join(parts, " · ")
}

// terminalSpecs are the palette's $ mode: every shell, those with an agent that
// asks for the user first.
func (s *shell) terminalSpecs() []commandSpec {
	st := &s.terminals
	var specs []commandSpec
	for _, entry := range st.shellEntries() {
		label, detail, glyph, score := entry.where, "", terminalIcon, 100
		if entry.run.ID != "" {
			mark := st.status[entry.pid].mark()
			label, glyph = entry.run.Name+" · "+entry.where, sparkIcon
			detail, score = tr(mark.label()), 200+10*int(mark)
		} else if entry.run.Program != "" {
			detail, score = entry.run.Program, 150
		}
		if where := s.terminalPlace(entry); where != "" {
			detail = strings.TrimPrefix(detail+" · "+where, " · ")
		}
		if s.looksAt(entry) && entry.tab.app.activeTerminal().id == entry.session {
			// Where the user is already is the last place to go to.
			score = 10
		}
		key := entry.key
		specs = append(specs, commandSpec{
			ID: commandID(terminalGoPrefix + key), Label: label, Detail: detail, Keywords: []string{"terminal", "agent", entry.path},
			Group: commandGroupNavigation, Prefix: '$', Glyph: glyph,
			Resolve: func(commandContext) commandState {
				return commandState{Visible: true, Enabled: true, ContextScore: score}
			},
			Run: func(ctx commandContext) { ctx.Shell.request(func() { ctx.Shell.goToTerminal(key) }) },
		})
	}
	if len(specs) == 0 {
		specs = append(specs, commandSpec{ID: terminalGoPrefix + "none", Label: "No terminals are open.", Group: commandGroupNavigation, Prefix: '$', Glyph: terminalIcon,
			NoFilter: true, Resolve: func(commandContext) commandState { return commandState{Visible: true} }})
	}
	return specs
}

// terminalGoPrefix starts the IDs of terminalSpecs, which name shells of this
// run and so are not remembered as recent commands.
const terminalGoPrefix = "terminal/go/"

func (s *shell) openTerminalPicker() {
	s.readTerminals()
	if s.palette.open {
		s.palette.query = "$"
		s.paletteQueryEdited()
		s.invalidate()
		return
	}
	s.openCommandPaletteWithQuery("$")
}

// describeAgents adds the conversations that take reading files to find.
var describeAgents = agents.DescribeCodex

// terminalFolders are where the shells are, as far as they say.
func (st *terminalsState) terminalFolders() map[int]string {
	folders := map[int]string{}
	for _, entry := range st.shellEntries() {
		if entry.pid == 0 || entry.pane == nil {
			continue
		}
		_, session := entry.tab.app.terminalSessionByID(entry.session)
		if folders[entry.pid] = terminalReportedDir(session); folders[entry.pid] == "" {
			folders[entry.pid] = session.startDir
		}
	}
	return folders
}

// watchesTerminals says there is something to read, and someone to tell.
func (s *shell) watchesTerminals() bool {
	if s.activeTab().isTerminals() && s.windowActivity != windowHidden {
		return true
	}
	if s.windowActivity == windowHidden && s.currentSettings().DesktopNotificationsOff {
		return false
	}
	return len(s.terminals.running) > 0 || len(s.terminals.ownShells()) > 0 || s.anyTerminal()
}

func (s *shell) anyTerminal() bool {
	for _, t := range s.tabs {
		if t.app != nil && t.app.terminalSessionCount() > 0 {
			return true
		}
	}
	return false
}

// noteAgents keeps with each shell which agent runs in it and its folder, for bringing it back
// after a restart (terminal_restore.go). One that is gone is dropped at the
// second read without it: as the computer shuts down, agents end before the app.
func (st *terminalsState) noteAgents() {
	changed := map[*app]bool{}
	for _, entry := range st.shellEntries() {
		if entry.tab == nil || entry.pid == 0 {
			continue
		}
		a := entry.tab.app
		_, session := a.terminalSessionByID(entry.session)
		if a.restoresTerminals() && savedFolder(session) != session.savedDir {
			changed[a] = true
		}
		note := agentNote{Agent: entry.run.ID, Conversation: entry.run.Conversation, Folder: entry.run.Folder}
		if note.Agent == "" {
			if session.agent.Agent == "" {
				continue
			}
			if session.agentMissed++; session.agentMissed < 2 {
				continue
			}
		} else if note.Agent == session.agent.Agent && note.Conversation == "" {
			note.Conversation, note.Folder = session.agent.Conversation, session.agent.Folder
		}
		session.agentMissed = 0
		if session.agent != note {
			session.agent = note
			changed[a] = true
		}
	}
	for a := range changed {
		a.saveKeptTerminals()
	}
}

// readsTerminals is one read's part off the main thread.
func (st *terminalsState) readShells(ctx context.Context, store termhost.Store, own []int, folders map[int]string) (running []termhost.Info, found map[int]agents.Running, scanned bool) {
	if termhost.Supported && store.Dir != "" {
		running = store.List(ctx)
	}
	for _, info := range running {
		if info.PID != 0 {
			own = append(own, info.PID)
			if folders[info.PID] == "" {
				folders[info.PID] = filepath.Clean(info.Dir)
			}
		}
	}
	found, scanned = st.scanAgents(own, folders)
	return running, found, scanned
}

// terminalMark is the most pressing mark of this page's shells that match.
func (a *app) terminalMark(match func(*terminalSessionState) bool) agentMark {
	if a.agentMarkOf == nil {
		return markNone
	}
	return a.agentMarkOf(match)
}
