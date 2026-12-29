package app

import (
	"cmp"
	"context"
	"maps"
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
			dot := ui.Box().Label(label).Tooltip(label).Style(s.Width(8), s.Height(8), cornerRadius(4), s.NoShrink(true))
			switch shown {
			case markDone:
				// News is larger than an agent that merely rests.
				dot.Style(s.Width(12), s.Height(12), cornerRadius(6))
			case markRunning:
				// A ring: no more is known.
				dot.Style(s.BorderWidth(1.5), s.BorderColor(shown.color()))
				return
			}
			dot.Style(s.Background(shown.color()))
		})
	})
}

// agentBadge is agentDot where there is room to say in words that an agent needs
// the user.
func agentBadge(mark func() agentMark) {
	ui.DynamicOn(live(func() bool { return mark() == markWaiting }), func(waiting bool) {
		if !waiting {
			agentDot(mark)
			return
		}
		ui.Text(tr(markWaiting.label())).Style(smallText(1), s.SingleLine(true), s.NoShrink(true), s.Padding(1, 6), cornerRadius(5),
			s.TextColor(s.Palette.Warning), s.Background(s.Palette.Warning.Alpha(0.18)))
	})
}

const (
	// agentStartup is how long an agent has to draw itself before it is read, and
	// agentCalm how long one at work must seem at rest where nothing on its
	// screen says so: between two steps it may for a moment. Both are herdr's.
	agentStartup = 3 * time.Second
	agentCalm    = 700 * time.Millisecond
	// terminalNoticeGap keeps a program from flooding the user.
	terminalNoticeGap = 5 * time.Second
)

// agentStatus follows one agent, by herdr's rules
// (https://github.com/herdrdev/herdr, Apache License 2.0), rewritten in Go: what its screen says counts
// at once, a question calls the user, and so does the end of work or of a
// question, unless the terminal is in front of them. A question calls also then,
// for they may be looking elsewhere on the screen.
type agentStatus struct {
	kind agents.Kind
	// pid is the agent's process: the same agent started again is another one.
	pid   int
	birth int64
	state agents.State
	done  bool
	// away says it runs on another system.
	away    bool
	started time.Time
	// calm is when one at work first seemed at rest.
	calm time.Time
	// since is when the mark became what it is, and age that as last shown.
	since time.Time
	age   string
	// shown is what it showed at the last read, and before the title and progress
	// that the agent before this one left behind, which say nothing of this one.
	shown  agents.Shown
	titles uint64
	before agentSignals
}

// agentSignals are what a terminal keeps of what a program told it. titles is how
// often its title had been set by then.
type agentSignals struct {
	title, progress string
	titles          uint64
}

// agentNews is what a read brought that the user may want to be told.
type agentNews uint8

const (
	newsNone agentNews = iota
	newsWaiting
	newsDone
	// newsDoneSeen is newsDone in front of the user: at most a sound tells of it.
	newsDoneSeen
)

// take adds a read. seen says the user is looking at the terminal.
func (st *agentStatus) take(read agents.Reading, seen bool, now time.Time) agentNews {
	if seen {
		st.done = false
	}
	if now.Sub(st.started) < agentStartup && !read.Reported || read.Skip {
		st.calm = time.Time{}
		return newsNone
	}
	if st.state == agents.Working && read.State == agents.Idle && !read.Visible {
		if st.calm.IsZero() {
			st.calm = now
		}
		if now.Sub(st.calm) < agentCalm {
			return newsNone
		}
	}
	st.calm = time.Time{}
	before := st.state
	if st.state = read.State; st.state == before {
		return newsNone
	}
	st.done = false
	switch {
	case st.state == agents.Waiting:
		return newsWaiting
	case st.state != agents.Idle || before == agents.Unknown:
	case seen:
		return newsDoneSeen
	default:
		st.done = true
		return newsDone
	}
	return newsNone
}

// ended is the news of an agent whose program is over: it was at work, or asked
// something, until then.
func (st *agentStatus) ended(seen bool) agentNews {
	switch {
	case st.state != agents.Working && st.state != agents.Waiting:
		return newsNone
	case seen:
		return newsDoneSeen
	}
	return newsDone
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

// agentShown is what a shell's terminal has of the agent in it.
func (st *terminalsState) agentShown(entry agentEntry) (agents.Shown, bool) {
	if pane := entry.pane; pane != nil {
		return agents.Shown{Title: pane.Title(), Progress: termhost.Progress(pane), Screen: pane.ScreenText()}, true
	}
	info, ok := st.infoOf(entry.ref)
	return agents.Shown{Title: info.Title, Progress: info.Progress, Screen: info.Screen}, ok
}

// titlesSet is how often a shell's title was set so far, also to what it was
// already. It is 0 where that is not counted.
func (st *terminalsState) titlesSet(entry agentEntry) uint64 {
	if info, ok := st.infoOf(entry.ref); ok {
		return info.Titles
	}
	if entry.tab != nil {
		if _, session := entry.tab.app.terminalSessionByID(entry.session); session != nil && session.keptRef.ID == "" {
			return session.titles
		}
	}
	return 0
}

// agentsSay is what the hooks of the agents in kept shells noted (agents.ReportedState).
func agentsSay(store termhost.Store, running []termhost.Info, found map[int]agents.Running) map[int]agents.State {
	if store.Dir == "" {
		return nil
	}
	says := map[int]agents.State{}
	for _, info := range running {
		if state := agents.ReportedState(store.Reports(), info.ID, found[info.PID]); state != agents.Unknown && info.PID != 0 {
			says[info.PID] = state
		}
	}
	return says
}

// agentReading is what the agent in a shell is doing: from what it reports to
// the terminal, else from what it shows. One that was suspended shows nothing:
// the terminal is another program's until it is back.
func (st *terminalsState) agentReading(entry agentEntry, status *agentStatus) agents.Reading {
	if entry.run.Behind {
		return agents.Reading{Skip: true}
	}
	shown, ok := st.agentShown(entry)
	ok = ok && (entry.pane != nil || !st.unread(entry.ref))
	if ok && shown != status.shown {
		st.stirred = st.stirred || status.shown != agents.Shown{}
		status.shown = shown
	}
	read := agents.Reading{Skip: true}
	if ok {
		status.titles = st.titlesSet(entry)
		read = agents.ReadScreen(entry.run.ID, status.own(shown))
	}
	return readingOf(read, st.programReports(entry), st.says[entry.pid])
}

// readingOf puts what an agent says of itself, to the terminal or by its hook,
// before what its screen looks like.
func readingOf(read agents.Reading, programs []terminal.ProgramStatus, says agents.State) agents.Reading {
	if state := programState(programs); state != agents.Unknown {
		// Codex goes on working while a question of its own is open: it
		// reports the work, and its title the question.
		if !read.Skip && read.Told && read.State == agents.Waiting {
			read.Reported = true
			return read
		}
		return agents.Reading{State: state, Visible: true, Reported: true}
	}
	if says != agents.Unknown {
		return agents.Reading{State: says, Visible: true, Reported: true}
	}
	return read
}

// unread says the last read could not get what a shell shows, which is no sign
// that its agent is at rest.
func (st *terminalsState) unread(ref termhost.Ref) bool {
	return slices.ContainsFunc(st.running, func(info termhost.Info) bool { return info.Ref == ref && info.Unread })
}

// own is what is shown without what the agent before this one left behind. A
// title that was set since is its own, also where it is the same.
func (st *agentStatus) own(shown agents.Shown) agents.Shown {
	if shown.Title == st.before.title && (st.titles == 0 || st.titles == st.before.titles) {
		shown.Title = ""
	} else {
		st.before.title = ""
	}
	if shown.Progress == st.before.progress {
		shown.Progress = ""
	} else {
		st.before.progress = ""
	}
	return shown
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
			if status := st.status[entry.pid]; status != nil {
				delete(st.status, entry.pid)
				changed = true
				if shown, ok := st.agentShown(entry); ok {
					if st.left == nil {
						st.left = map[int]agentSignals{}
					}
					st.left[entry.pid] = agentSignals{shown.Title, shown.Progress, st.titlesSet(entry)}
				}
				entry := entry
				entry.run.Kind = status.kind
				// Another system that does not answer is no news of the agent.
				if _, known := st.found[entry.pid]; known || !status.away {
					st.shell.tellAgentNews(entry, status.ended(st.shell.looksAt(entry)))
				}
			}
			before := st.commands[entry.pid].mark(st.read)
			st.followCommand(entry, now)
			changed = changed || st.commands[entry.pid].mark(now) != before
			continue
		}
		delete(st.commands, entry.pid)
		status := st.status[entry.pid]
		first := status == nil || status.kind != entry.run.Kind || status.pid != entry.run.PID || status.birth != entry.run.Birth
		if first {
			left := st.left[entry.pid]
			delete(st.left, entry.pid)
			if status != nil {
				left = agentSignals{status.shown.Title, status.shown.Progress, status.titles}
				before := entry
				before.run.Kind = status.kind
				st.shell.tellAgentNews(before, status.ended(st.shell.looksAt(entry)))
			}
			status = &agentStatus{kind: entry.run.Kind, pid: entry.run.PID, birth: entry.run.Birth, away: entry.run.Away, started: now, before: left}
			if st.status == nil {
				st.status = map[int]*agentStatus{}
			}
			st.status[entry.pid] = status
		}
		before := status.mark()
		news := status.take(st.agentReading(entry, status), st.shell.looksAt(entry), now)
		if first || status.mark() != before {
			status.since = now
			changed = true
		}
		if age := agentAge(now.Sub(status.since)); age != status.age {
			status.age = age
			changed = true
		}
		st.shell.tellAgentNews(entry, news)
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
	for pid := range st.left {
		if !present[pid] {
			delete(st.left, pid)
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
	if s.activeTab().isTerminals() && s.terminals.peeksAt(entry) {
		return true
	}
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
	if news == newsDone && s.terminals.parentOf(entry) != "" {
		return // it reports to the agent that started it, whose own end is the news
	}
	settings := s.currentSettings()
	s.soundAgentNews(news)
	switch {
	case s.looksAt(entry):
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
var describeAgents = agents.DescribeConversations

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

// agentForgotten is how long an agent is gone before it is not brought back.
const agentForgotten = 3 * time.Second

// noteAgents keeps with each shell which agent runs in it and its folder, for bringing it back
// after a restart (terminal_restore.go). One that is gone is dropped only after a
// while: as the computer shuts down, agents end before the app.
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
		if entry.run.Away {
			if note.Folder = ""; note.Conversation == "" {
				note = agentNote{}
			}
		} else if _, known := st.found[entry.pid]; !known && entry.pid < 0 {
			continue // its system does not answer
		}
		if info, ok := st.infoOf(entry.ref); ok && (note.Agent != "" || entry.run.Program != "") {
			for _, report := range info.Resumes {
				if entry.run.Has(report.PID) {
					// It need not be an agent that is known.
					note.Agent = cmp.Or(note.Agent, entry.run.Program)
					note.Command = strings.Join(report.Command, "\x00")
					note.Folder = cmp.Or(report.Folder, note.Folder)
				}
			}
		}
		if note.Agent == "" {
			if session.agent.Agent == "" {
				continue
			}
			if session.agentMissed.IsZero() {
				session.agentMissed = st.read
			}
			if st.read.Sub(session.agentMissed) < agentForgotten {
				continue
			}
		} else if note.Agent == session.agent.Agent && note.Conversation == "" && note.Command == "" {
			note.Conversation, note.Command, note.Folder = session.agent.Conversation, session.agent.Command, session.agent.Folder
		}
		session.agentMissed = time.Time{}
		if session.agent != note {
			session.agent = note
			changed[a] = true
		}
	}
	for a := range changed {
		a.saveKeptTerminals()
	}
}

// readShells is a read of the shells and the processes, off the main thread.
// before is what the last one found, and folders has the shells on show here.
func (st *terminalsState) readShells(ctx context.Context, store termhost.Store, before []termhost.Info, own []int, away []awayShell, folders map[int]string) (running []termhost.Info, found map[int]agents.Running, scanned bool) {
	running = st.listShells(ctx, store, before)
	all := maps.Clone(folders)
	for _, info := range running {
		if info.PID != 0 {
			own = append(own, info.PID)
			if all[info.PID] == "" {
				all[info.PID] = filepath.Clean(info.Dir)
			}
		}
	}
	found, scanned = st.scanAgents(own, away, all)
	if store.Dir != "" {
		for _, info := range running {
			// What the agent itself said goes before what was found out.
			if run, ok := found[info.PID]; ok && info.PID != 0 {
				if id := agents.Reported(store.Reports(), info.ID, run); id != "" {
					run.Conversation, run.Folder = id, all[info.PID]
					found[info.PID] = run
				}
			}
		}
	}
	st.readScreens(ctx, store, running, found, folders)
	return running, found, scanned
}

// listShells is every background shell.
func (st *terminalsState) listShells(ctx context.Context, store termhost.Store, before []termhost.Info) []termhost.Info {
	if !termhost.Supported || store.Dir == "" {
		return nil
	}
	running, silent := store.Read(ctx)
	for _, info := range before {
		// Its host is only busy: the shell is not gone.
		if slices.Contains(silent, info.Host) {
			running = append(running, info)
		}
	}
	return running
}

// readScreens adds what the agents among the shells show. Only an agent's screen
// is read (agentReading), and here of those that are not on show.
func (st *terminalsState) readScreens(ctx context.Context, store termhost.Store, running []termhost.Info, found map[int]agents.Running, folders map[int]string) {
	var asked []termhost.Ref
	for _, info := range running {
		if _, shown := folders[info.PID]; !shown && info.PID != 0 && found[info.PID].ID != "" {
			asked = append(asked, info.Ref)
		}
	}
	var screens map[termhost.Ref]string
	if len(asked) > 0 {
		screens = store.Screens(ctx, asked)
	}
	for i := range running {
		info := &running[i]
		if screen, ok := screens[info.Ref]; ok {
			info.Screen, info.Unread = screen, false
		} else if found[info.PID].ID != "" && info.Screen == "" {
			info.Unread = true
		}
	}
}

// terminalMark is the most pressing mark of this page's shells that match.
func (a *app) terminalMark(match func(*terminalSessionState) bool) agentMark {
	if a.agentMarkOf == nil {
		return markNone
	}
	return a.agentMarkOf(match)
}
