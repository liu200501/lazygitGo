package app

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// newTerminal is a seam so tests can drive the pane without a real shell.
var newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
	if options.Conn == nil {
		options.Command, options.Env = terminalProcessCommand(options.Command, options.Env)
	}
	return terminal.New(options)
}

// terminalHasRunningProcess is separate from shell construction so close
// behavior can be tested without sending signals to a test runner's children.
var terminalHasRunningProcess = func(pane *terminal.Terminal) bool {
	return pane != nil && pane.HasForegroundProcess()
}

type remoteTerminalConnection interface {
	io.ReadWriteCloser
	Resize(columns, rows int) error
}

var connectRemoteTerminal = func(ctx context.Context, client remoteWorkspaceClient, root string) (remoteTerminalConnection, error) {
	return openRemoteTerminal(ctx, client, root)
}

// terminalPanelPercent is the dock's initial share of the workspace on either
// axis. The same restored share applies when the dock moves to another edge.
const terminalPanelPercent = 100.0 / 3.0

const (
	terminalDockBottom = "bottom"
	terminalDockLeft   = "left"
	terminalDockRight  = "right"
	terminalDockTop    = "top"
)

var terminalDockChoices = []string{terminalDockBottom, terminalDockLeft, terminalDockRight, terminalDockTop}

func normalizeTerminalDock(dock string) string {
	switch dock {
	case terminalDockBottom, terminalDockLeft, terminalDockRight, terminalDockTop:
		return dock
	default:
		return terminalDockBottom
	}
}

// terminalSessionLimit only guards against a runaway script or a stuck key:
// a shell costs one pty and one process, so it is high enough for ordinary use.
const terminalSessionLimit = 32

// agentTerminalLimit is how many agent test or run commands may hold a
// terminal at once, so a queued batch never fills the dock or starts every
// test process together.
const agentTerminalLimit = 6

// terminalSessionState is one independent shell. Its attempt rejects startup
// and exit callbacks after Close, including a Close while the shell starts.
// name is the user's label; shell and directory provide its default identity,
// while title remains the shell's latest OSC-reported title.
type terminalSessionState struct {
	id      uint64
	groupID uint64
	pane    *terminal.Terminal
	// fixedDark records that the pane was given the fixed dark scheme, so the
	// setting is applied once per change rather than every frame.
	fixedDark bool
	// themeKey names the terminal theme the pane last received, so a theme
	// change is applied once.
	themeKey  string
	loading   bool
	err       string
	name      string
	shell     string
	directory string
	title     string
	// Agent launches retain their explicit task/worktree target and command
	// for this live terminal. They never redirect a user's ordinary shell.
	agentTaskID string
	worktree    string
	command     []string
	environment []string
	// pendingInput is typed into the shell once it has started, for a command
	// line sent from the palette while the terminal was still opening.
	pendingInput string
	attempt      uint64
	generation   uint64
	startCancel  context.CancelFunc
	// Search belongs to this shell alone. Keeping the handle and latest status
	// here preserves an independent find bar across splits and drag reordering.
	searchOpen   bool
	searchText   string
	searchStatus terminal.SearchStatus
	searchHandle ui.Element
}

// terminalTabDrag carries session identity, not its current position: a drop
// may reorder the views without redirecting that shell's asynchronous events.
type terminalTabDrag struct{ id uint64 }

// terminalState owns the shared dock. Hiding, moving or maximizing it keeps
// every shell running; only an explicit close or a shell's own exit ends one.
type terminalState struct {
	sessions       []terminalSessionState
	nextID         uint64
	nextGroupID    uint64
	active         int
	panelOpen      bool
	panelMaximized bool
	// dock is this repository tab's live edge. Empty follows the persisted
	// default for new docks; moving one tab does not rearrange other tabs.
	dock string
	// percent is the dock's restored width or height share. shown is the first
	// pane's share in the current split and follows the direction's ordering.
	// Maximizing does not overwrite either one.
	percent float32
	shown   float32
	// Each top-level terminal tab owns an independent local split tree. layout
	// mirrors the active tab for the existing split code; layouts retains the
	// other tabs while they are not rendered.
	layout         *terminalLayoutNode
	layouts        map[uint64]*terminalLayoutNode
	activeSessions map[uint64]uint64
	// Top-level custom names belong to the group, not whichever split is
	// selected. A split's name never implicitly renames its parent tab.
	groupNames map[uint64]string
	// mounts tracks the view each shell was last given (mountTerminal).
	mounts map[*terminal.Terminal]*terminalViewMount
	// renameID and renameGroup identify the split or top-level tab in the
	// app-owned rename modal. Stable identities keep reordering and shell-title
	// callbacks out of the form.
	renameID    uint64
	renameGroup uint64
	renameName  string
}

func (a *app) activeTerminal() *terminalSessionState {
	if len(a.term.sessions) == 0 {
		return nil
	}
	if a.term.active < 0 || a.term.active >= len(a.term.sessions) {
		a.term.active = 0
	}
	return &a.term.sessions[a.term.active]
}

func (a *app) terminalSessionByID(id uint64) (int, *terminalSessionState) {
	for i := range a.term.sessions {
		if a.term.sessions[i].id == id && id != 0 {
			return i, &a.term.sessions[i]
		}
	}
	return -1, nil
}

func terminalSessionNumber(session *terminalSessionState) uint64 {
	if session.id != 0 {
		return session.id
	}
	return 1
}

func (a *app) terminalSessionCount() int { return len(a.term.sessions) }

func (a *app) activeTerminalGroup() uint64 {
	active := a.activeTerminal()
	if active == nil {
		return 0
	}
	if active.groupID == 0 {
		a.term.nextGroupID++
		active.groupID = a.term.nextGroupID
	}
	return active.groupID
}

// storeTerminalLayout keeps the active tab's split tree while another tab is
// selected. No terminal view is removed or rebuilt by this bookkeeping.
func (a *app) storeTerminalLayout() {
	group := a.activeTerminalGroup()
	if group == 0 || a.term.layout == nil {
		return
	}
	if a.term.layouts == nil {
		a.term.layouts = make(map[uint64]*terminalLayoutNode)
	}
	a.term.layouts[group] = a.term.layout
	if a.term.activeSessions == nil {
		a.term.activeSessions = make(map[uint64]uint64)
	}
	if active := a.activeTerminal(); active != nil {
		a.term.activeSessions[group] = active.id
	}
}

func (a *app) terminalGroups() []uint64 {
	groups := make([]uint64, 0, len(a.term.sessions))
	for _, session := range a.term.sessions {
		if len(groups) == 0 || groups[len(groups)-1] != session.groupID {
			groups = append(groups, session.groupID)
		}
	}
	return groups
}

func (a *app) terminalGroupSize(group uint64) int {
	count := 0
	for _, session := range a.term.sessions {
		if session.groupID == group {
			count++
		}
	}
	return count
}

func (a *app) selectTerminalGroup(group uint64) {
	if group == 0 || group == a.activeTerminalGroup() {
		return
	}
	a.storeTerminalLayout()
	activeID := a.term.activeSessions[group]
	selected := -1
	var session terminalSessionState
	for index, candidate := range a.term.sessions {
		if candidate.groupID != group {
			continue
		}
		if selected < 0 || candidate.id == activeID {
			selected = index
			session = candidate
		}
		if candidate.id == activeID {
			break
		}
	}
	if selected < 0 {
		return
	}
	a.term.active = selected
	a.term.layout = a.term.layouts[group]
	if a.term.layout == nil {
		a.term.layout = &terminalLayoutNode{sessionID: session.id}
		a.storeTerminalLayout()
	}
}

func (a *app) setTerminalLayout(group uint64, layout *terminalLayoutNode) {
	if group == 0 {
		return
	}
	if a.term.layouts == nil {
		a.term.layouts = make(map[uint64]*terminalLayoutNode)
	}
	if layout == nil {
		delete(a.term.layouts, group)
		delete(a.term.activeSessions, group)
	} else {
		a.term.layouts[group] = layout
	}
	if group == a.activeTerminalGroup() {
		a.term.layout = layout
	}
}

// ensureTerminalSession starts the first shell on demand. Existing sessions,
// tabs, splits and scrollback are reused by either terminal presentation.
func (a *app) ensureTerminalSession() {
	if a.activeTerminal() == nil {
		a.term.nextGroupID++
		a.term.sessions = append(a.term.sessions, terminalSessionState{groupID: a.term.nextGroupID})
		a.term.active = 0
	}
	active := a.activeTerminal()
	group := a.activeTerminalGroup()
	a.term.layout = a.term.layouts[group]
	if active.pane == nil {
		a.startTerminal()
	}
	if a.term.layout == nil {
		a.term.layout = &terminalLayoutNode{sessionID: active.id}
		a.storeTerminalLayout()
	}
}

// terminalDock returns this tab's live position, or the persisted default for
// a dock whose position has not been changed in the tab yet.
func (a *app) terminalDock() string {
	if a.term.dock != "" {
		return normalizeTerminalDock(a.term.dock)
	}
	return normalizeTerminalDock(a.settings.TerminalDock)
}

// setTerminalDock moves only the composition around the existing terminal
// views. Sessions, split trees, searches and shell processes are not touched.
func (a *app) setTerminalDock(dock string) {
	a.term.dock = normalizeTerminalDock(dock)
	if a.term.percent <= 0 || a.term.percent >= 100 {
		a.term.percent = terminalPanelPercent
	}
}

// toggleTerminal opens or hides the dock without changing the active workspace
// page. Every shell and its scrollback stays alive while hidden.
func (a *app) toggleTerminal() { a.toggleTerminalPanel() }

// openTerminalWhenReady applies a request to an already ready page or keeps
// it only while that page is loading. New opens clear the pending request.
func (a *app) openTerminalWhenReady() {
	switch a.state {
	case stateReady:
		a.openTerminal()
	case stateLoading:
		a.openTerminalOnReady = true
	}
}

// terminalPageShown says the Terminal page has the shells. The dock stands
// aside for it, keeping whether it was open for when the page is left.
func (a *app) terminalPageShown() bool {
	return a.workspaceTab == sectionTerminal && a.state == stateReady && !a.editorOnlyWorkspace()
}

// showTerminalDock opens the dock, unless the Terminal page is showing the
// shells already.
func (a *app) showTerminalDock() {
	if !a.terminalPageShown() {
		a.term.panelOpen = true
	}
}

// openTerminal restores the dock and starts its first shell on demand.
func (a *app) openTerminal() {
	a.showTerminalDock()
	if a.term.percent <= 0 || a.term.percent >= 100 {
		a.term.percent = terminalPanelPercent
	}
	a.ensureTerminalSession()
}

func (a *app) toggleTerminalPanel() {
	// There is nothing to open or hide on the Terminal page.
	if a.terminalPageShown() {
		return
	}
	if a.term.panelOpen {
		a.leaveTerminal()
		return
	}
	a.openTerminal()
}

// terminalVisible says the shells are on screen, in the dock or on their page.
func (a *app) terminalVisible() bool { return a.term.panelOpen || a.terminalPageShown() }

// terminalFocused reports whether the keyboard focus sits inside the terminal
// dock. While it does, the shell owns the keys: the window's own shortcuts
// must stay out of the way except the global terminal toggle and the
// terminal's search.
func (a *app) terminalFocused() bool {
	return a.terminalVisible() && a.terminalDockHandle.Valid() && a.terminalDockHandle.FocusWithin()
}

// terminalTakesKey runs a window shortcut pressed while a shell has the focus.
// The terminal gets keys before the window's shortcuts, so the ones that still
// hold there (the dock's toggle, its search, the tabs) are taken here and the
// shell never sees them.
func (a *app) terminalTakesKey(mods ui.Modifiers, key ui.Key) bool {
	pressed := boundKey{mods, key}
	if a.keyWindow == nil || !slices.Contains(boundWindowKeys(a.keyWindow), pressed) {
		return false
	}
	runWindowKey(a.keyWindow, pressed)
	return true
}

func (a *app) hideTerminalView() { a.leaveTerminal() }

func (a *app) leaveTerminal() {
	a.term.panelOpen = false
	a.term.panelMaximized = false
}

// toggleTerminalMaximized gives the panel the whole content area, then returns
// it to the exact percentage height it had before maximization.
func (a *app) toggleTerminalMaximized() {
	if a.term.panelOpen {
		a.term.panelMaximized = !a.term.panelMaximized
	}
}

func (a *app) startTerminal() {
	a.startTerminalAt(a.term.active)
}

// startTerminalAt launches a user's shell in the repository being browsed.
// Both the repository generation and the session attempt travel with it: a
// result is closed instead of installed after its repository or slot closes.
func (a *app) startTerminalAt(index int) {
	if index < 0 || index >= len(a.term.sessions) {
		return
	}
	session := &a.term.sessions[index]
	if session.loading || session.pane != nil {
		return
	}
	if session.id == 0 {
		a.term.nextID++
		session.id = a.term.nextID
	}
	sessionID := session.id
	session.attempt++
	attempt := session.attempt
	session.loading = true
	session.err = ""
	dir := a.snapshot.Root
	if session.agentTaskID != "" {
		dir = session.worktree
	}
	remote := a.location.IsRemote()
	var remoteClient remoteWorkspaceClient
	var remoteErr error
	if remote {
		remoteClient, remoteErr = a.remoteWorkspaceClient()
		session.shell = "SSH"
	} else {
		session.shell = terminalDefaultShellName()
	}
	session.directory = terminalDisplayDirectory(dir)
	generation := a.generation
	session.generation = generation
	ctx, cancel := context.WithCancel(context.Background())
	session.startCancel = cancel
	command := append([]string(nil), session.command...)
	environment := append([]string(nil), session.environment...)
	// A local ConPTY connection stands in for the terminal plugin's own
	// process, whose exit code the terminal would report; it supplies the
	// program's real code in its place.
	var localExitCode func() int
	options := terminal.Options{
		Command: command,
		Dir:     dir,
		Env:     environment,
		OnKey:   a.terminalTakesKey,
		OnZoom: func(z terminal.Zoom) bool {
			if !a.settings.TerminalFontZoom {
				return false
			}
			a.zoomTerminal(z.Steps, z.Reset)
			return true
		},
		OnPaste: func(d transfer.Data) bool {
			if remote {
				return false
			}
			_, current := a.terminalSessionByID(sessionID)
			if generation != a.generation || current == nil || attempt != current.attempt {
				return false
			}
			return a.terminalPasteImage(current, d)
		},
		OnSearch: func(status terminal.SearchStatus) {
			a.updateChanged(func() bool {
				_, current := a.terminalSessionByID(sessionID)
				if generation != a.generation || current == nil || attempt != current.attempt || current.searchStatus == status {
					return false
				}
				current.searchStatus = status
				return a.terminalVisible()
			})
		},
		OpenLink: func(link string) bool {
			_, current := a.terminalSessionByID(sessionID)
			if generation != a.generation || current == nil || attempt != current.attempt {
				return false
			}
			if remote {
				relative, line, ok := remoteTerminalFileLink(dir, link)
				if !ok {
					return false
				}
				a.openCodeFile(relative, line)
				a.changed()
				return true
			}
			path, line, ok := terminalFileLink(dir, link)
			if !ok {
				return false
			}
			a.launchEditor(path, line)
			a.changed()
			return true
		},
		OnTitle: func(title string) {
			title = strings.TrimSpace(title)
			a.updateChanged(func() bool {
				_, current := a.terminalSessionByID(sessionID)
				if generation != a.generation || current == nil || attempt != current.attempt || current.title == title {
					return false
				}
				current.title = title
				return a.terminalVisible()
			})
		},
		OnExit: func(code int) {
			if localExitCode != nil {
				code = localExitCode()
			}
			a.updateChanged(func() bool {
				currentIndex, current := a.terminalSessionByID(sessionID)
				if generation != a.generation || current == nil || attempt != current.attempt {
					return false
				}
				visible := a.terminalVisible()
				// A natural exit is recorded once, with its real exit code, by the
				// same close path a manual close uses.
				a.closeTerminalReporting(currentIndex, func(operationID string, generation uint64) {
					a.agentTerminalExitedAtGeneration(operationID, generation, code)
				})
				return visible || a.workspaceTab == sectionAgents
			})
		},
	}
	a.applyTerminalOptions(&options)
	open := newTerminal
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var connection remoteTerminalConnection
		err := remoteErr
		if remote && err == nil {
			connection, err = connectRemoteTerminal(ctx, remoteClient, dir)
			if connection != nil {
				options.Conn = connection
				options.ResizeByConn = true
				options.Dir = ""
			}
		}
		if !remote && err == nil {
			// A local terminal talks to its own ConPTY connection instead of
			// the terminal plugin's system one, so the shipped OpenConsole
			// answers color queries and Shift+Enter arrives as a newline.
			local, connErr := startLocalTerminalConn(command, dir, environment)
			if connErr != nil {
				err = connErr
			} else if local != nil {
				options.Conn = local
				options.Command = nil
				options.Dir = ""
				options.Env = nil
				if reporter, ok := local.(interface{ ExitStatus() int }); ok {
					localExitCode = reporter.ExitStatus
				}
			}
		}
		if err == nil {
			err = ctx.Err()
		}
		var pane *terminal.Terminal
		if err == nil {
			pane, err = open(options)
		}
		if err != nil && pane == nil && options.Conn != nil {
			_ = options.Conn.Close()
		}
		a.updateChanged(func() bool {
			currentIndex, current := a.terminalSessionByID(sessionID)
			if generation != a.generation || current == nil || attempt != current.attempt || current.pane != nil {
				if pane != nil {
					_ = pane.Close()
				}
				return false
			}
			current.startCancel = nil
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				if current.agentTaskID != "" {
					// Agent operations cannot remain Running just because asynchronous
					// terminal construction failed. Remove the failed session, then
					// record a failure with no invented process exit code.
					visible := a.terminalVisible()
					failure := trf("Terminal startup failed: %s", safeError(err))
					a.closeTerminalReporting(currentIndex, func(operationID string, generation uint64) {
						a.agentTerminalFailedAtGeneration(operationID, generation, failure)
					})
					return visible || a.workspaceTab == sectionAgents
				}
				return a.terminalVisible()
			}
			current.pane = pane
			// Before the first frame draws it, not after in another.
			current.fixedDark = false
			current.themeKey = ""
			a.applyTerminalScheme(current)
			if !remote && len(current.command) == 0 {
				a.trackTerminalShell(sessionID, attempt, generation, pane)
			}
			if current.pendingInput != "" {
				pane.Send([]byte(current.pendingInput))
				current.pendingInput = ""
			}
			return a.terminalVisible()
		})
	}()
}

func (a *app) terminalAtLimit() bool {
	if a.terminalSessionCount() < terminalSessionLimit {
		return false
	}
	a.notify("error", "Terminal limit reached",
		trf("lazygitGo keeps up to %d terminal tabs and split panes open at once. Close a terminal before opening another.", terminalSessionLimit))
	return true
}

// newTerminalTab opens a shell in its own top-level tab rather than splitting
// the current card. Each tab retains its own local split layout when revisited.
func (a *app) newTerminalTab() {
	if !a.terminalVisible() || a.terminalAtLimit() {
		return
	}
	a.storeTerminalLayout()
	a.term.nextID++
	a.term.nextGroupID++
	index := len(a.term.sessions)
	a.term.sessions = append(a.term.sessions, terminalSessionState{
		id: a.term.nextID, groupID: a.term.nextGroupID,
	})
	a.term.active = index
	a.startTerminalAt(index)
	a.term.layout = &terminalLayoutNode{sessionID: a.term.nextID}
	a.storeTerminalLayout()
}

func (a *app) splitTerminalRight() { a.splitTerminal(false) }
func (a *app) splitTerminalBelow() { a.splitTerminal(true) }

// splitTerminal opens another independent shell in the requested direction.
// The buttons stay available at the limit so selecting one explains the limit.
func (a *app) splitTerminal(below bool) {
	active := a.activeTerminal()
	if !a.terminalVisible() || active == nil || active.pane == nil {
		return
	}
	if a.terminalAtLimit() {
		return
	}
	activeIndex := a.term.active
	activeID := active.id
	activeGroup := active.groupID
	insert := activeIndex + 1
	a.term.nextID++
	newID := a.term.nextID
	a.term.sessions = append(a.term.sessions, terminalSessionState{})
	copy(a.term.sessions[insert+1:], a.term.sessions[insert:])
	a.term.sessions[insert] = terminalSessionState{id: newID, groupID: activeGroup}
	if a.term.layout == nil {
		a.term.layout = &terminalLayoutNode{sessionID: activeID}
	}
	if !a.term.layout.split(activeID, newID, below) {
		a.term.sessions = append(a.term.sessions[:insert], a.term.sessions[insert+1:]...)
		a.term.active = activeIndex
		return
	}
	a.term.active = insert
	a.storeTerminalLayout()
	a.startTerminalAt(insert)
}

// closeTerminal exits only the active shell. Hiding is deliberately separate:
// the last Close hides the empty panel, but Hide never terminates a process.
func (a *app) closeTerminal() { a.closeTerminalAt(a.term.active) }

// closeTerminalAt is a manual or structural close. An agent operation still
// attached to the shell is finished as failed, since no exit code was seen.
func (a *app) closeTerminalAt(index int) {
	a.closeTerminalReporting(index, func(operationID string, generation uint64) {
		a.agentTerminalFailedAtGeneration(operationID, generation, tr("Terminal closed before the process reported an exit code."))
	})
}

// closeTerminalReporting is the single path that ends a shell. The session
// gives up its agent operation before anything is torn down, so exactly one
// outcome is reported for it: the caller's report, run after the shell is
// gone. Queued work is pumped last, once the released capacity exists.
func (a *app) closeTerminalReporting(index int, report func(operationID string, generation uint64)) {
	if index < 0 || index >= len(a.term.sessions) {
		return
	}
	session := &a.term.sessions[index]
	operationID, generation := session.agentTaskID, session.generation
	session.agentTaskID = ""
	defer func() {
		if operationID != "" && report != nil {
			report(operationID, generation)
		}
		a.pumpAgentTestBatch()
	}()
	a.removeTerminalSession(index)
}

func (a *app) removeTerminalSession(index int) {
	a.storeTerminalLayout()
	a.endTerminalSearch(&a.term.sessions[index])
	if cancel := a.term.sessions[index].startCancel; cancel != nil {
		cancel()
		a.term.sessions[index].startCancel = nil
	}
	session := a.term.sessions[index]
	activeID := uint64(0)
	if active := a.activeTerminal(); active != nil {
		activeID = active.id
	}
	if session.pane != nil {
		delete(a.term.mounts, session.pane)
		_ = session.pane.Close()
	}
	if a.term.renameID == session.id {
		a.closeTerminalRename()
	}
	layout := a.term.layouts[session.groupID]
	if session.groupID == a.activeTerminalGroup() {
		layout = a.term.layout
	}
	layout = removeTerminalLayout(layout, session.id)
	a.term.sessions = append(a.term.sessions[:index], a.term.sessions[index+1:]...)
	if a.terminalGroupSize(session.groupID) == 0 {
		delete(a.term.groupNames, session.groupID)
		if a.term.renameGroup == session.groupID {
			a.closeTerminalRename()
		}
	}
	if len(a.term.sessions) == 0 {
		a.clearTerminalGroups()
		// With no tab left, the next one is the first again.
		a.term.nextGroupID = 0
		a.term.panelOpen = false
		a.leaveTerminal()
		return
	}
	a.setTerminalLayout(session.groupID, layout)
	if session.id == activeID {
		// Keep another split in this tab active even when the next global
		// session belongs to a different top-level tab.
		a.term.active = min(index, len(a.term.sessions)-1)
		if a.term.sessions[a.term.active].groupID != session.groupID && index > 0 &&
			a.term.sessions[index-1].groupID == session.groupID {
			a.term.active = index - 1
		}
	} else if activeIndex, _ := a.terminalSessionByID(activeID); activeIndex >= 0 {
		a.term.active = activeIndex
	}
	a.term.layout = a.term.layouts[a.activeTerminalGroup()]
}

// requestCloseTerminalAt closes an idle shell immediately. A live foreground
// command or agent operation requires an explicit choice, captured by stable
// session ID so a later layout change cannot redirect the destructive action.
func (a *app) requestCloseTerminalAt(index int) { a.requestCloseTerminalThen(index, func() {}) }

// requestCloseTerminalThen is requestCloseTerminalAt, running then once the
// shell is closed, which the user may still call off.
func (a *app) requestCloseTerminalThen(index int, then func()) {
	if index < 0 || index >= len(a.term.sessions) {
		return
	}
	session := &a.term.sessions[index]
	if session.agentTaskID == "" && !terminalHasRunningProcess(session.pane) {
		a.closeTerminalAt(index)
		then()
		return
	}
	sessionID := session.id
	a.askConfirm(confirmRequest{
		title:        "Close terminal",
		message:      "A process is still running in this terminal.",
		detail:       "Closing it will stop that process. Any unsaved work may be lost.",
		confirmLabel: "Close terminal",
		destructive:  true,
		run: func() {
			if current, _ := a.terminalSessionByID(sessionID); current >= 0 {
				a.closeTerminalAt(current)
				then()
			}
		},
	})
}

// replaceLastTerminalTab starts a fresh shell where the only tab was closed,
// so closing it starts over instead of hiding the terminal.
func (a *app) replaceLastTerminalTab(maximized bool) {
	if len(a.term.sessions) > 0 {
		return
	}
	if !a.terminalPageShown() {
		a.openTerminal()
		a.term.panelMaximized = maximized
		return
	}
	a.ensureTerminalSession()
}

// requestCloseTerminalGroup closes one top-level tab and all of its splits.
// Multiple shells require confirmation; a single shell uses its own running
// process check. Other tabs never inflate the confirmation count.
func (a *app) requestCloseTerminalGroup(group uint64) {
	count := a.terminalGroupSize(group)
	if count == 0 {
		return
	}
	maximized := a.term.panelMaximized
	if count == 1 {
		for index := range a.term.sessions {
			if a.term.sessions[index].groupID == group {
				a.requestCloseTerminalThen(index, func() { a.replaceLastTerminalTab(maximized) })
				return
			}
		}
	}
	a.askConfirm(confirmRequest{
		title:        "Close terminal tab",
		message:      trf("%d terminals are still running.", count),
		detail:       "This closes the selected terminal tab and exits its shells. Unsaved work in those shells will be lost.",
		confirmLabel: "Close tab",
		destructive:  true,
		run: func() {
			a.closeTerminalGroup(group)
			a.replaceLastTerminalTab(maximized)
		},
	})
}

func (a *app) closeTerminalGroup(group uint64) {
	for index := len(a.term.sessions) - 1; index >= 0; index-- {
		if a.term.sessions[index].groupID == group {
			a.closeTerminalAt(index)
		}
	}
}

// requestCloseAllTerminals makes a multi-shell exit explicit. The individual
// close controls have their own confirmation; closing every shell has its own.
func (a *app) requestCloseAllTerminals() {
	count := a.terminalSessionCount()
	if count == 0 {
		a.leaveTerminal()
		return
	}
	if count == 1 {
		a.requestCloseTerminalAt(a.term.active)
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Close all terminals",
		message:      trf("%d terminals are still running.", count),
		detail:       "This exits every terminal shell. Unsaved work in those shells will be lost.",
		confirmLabel: "Close all",
		destructive:  true,
		run: func() {
			for len(a.term.sessions) > 0 {
				a.closeTerminalAt(0)
			}
		},
	})
}

// moveTerminalTab moves a view into its target position. Each session keeps
// its stable ID, terminal handle and callbacks; intermediate cards shift over.
func (a *app) moveTerminalTab(sourceID uint64, target int) {
	source, session := a.terminalSessionByID(sourceID)
	if source < 0 || session == nil || target < 0 || target >= len(a.term.sessions) || source == target ||
		a.term.sessions[target].groupID != session.groupID {
		return
	}
	moved := *session
	copy(a.term.sessions[source:], a.term.sessions[source+1:])
	copy(a.term.sessions[target+1:], a.term.sessions[target:])
	a.term.sessions[target] = moved
	a.orderTerminalLayoutLeaves()
	a.term.active = target
}

// resetTerminal drops every shell and anything still starting one, so a
// repository opens without a session, title or error from the one before.
func (a *app) resetTerminal() {
	for len(a.term.sessions) > 0 {
		a.closeTerminalAt(0)
	}
	a.leaveTerminal()
	a.term.panelOpen = false
	a.clearTerminalGroups()
	a.closeTerminalRename()
}

// clearTerminalGroups forgets every tab, split and queued move once no shell
// remains, so the next one starts from a clean dock.
func (a *app) clearTerminalGroups() {
	a.term.active = 0
	a.term.layout = nil
	a.term.layouts = nil
	a.term.activeSessions = nil
	a.term.groupNames = nil
}

// terminalButton toggles the terminal dock from the status bar.
func (a *app) terminalButton() {
	ui.DynamicOn(live(a.terminalVisible), func(open bool) {
		var button ui.Element
		if open {
			button = compactIconButton(navPrimaryButton(""))
		} else {
			button = compactIconButton(navButton(""))
		}
		button.Label(tr("Toggle terminal")).OnClick(handler(a.toggleTerminalPanel))
		button.Children(func() {
			ui.Icon(terminalIcon).Style(s.FontSize(14))
		})
		richTooltip(button, richTip{Title: tr("Terminal"), Shortcut: "Ctrl+`"})
	})
}

func terminalDockName(dock string) string {
	switch normalizeTerminalDock(dock) {
	case terminalDockLeft:
		return tr("Left")
	case terminalDockRight:
		return tr("Right")
	case terminalDockTop:
		return tr("Top")
	default:
		return tr("Bottom")
	}
}

// terminalDockButton moves the existing dock rather than opening another
// terminal. Its icon always depicts the current workspace edge.
func (a *app) terminalDockButton() {
	button := navButtonBase().Style(s.Padding(5), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("Terminal position")).Tooltip(tr("Choose terminal dock position"))
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, dock := range terminalDockChoices {
			m.Item(terminalDockName(dock)).Radio(a.terminalDock() == dock).OnClick(handler(func() {
				a.setTerminalDock(dock)
			}))
		}
	})
	keepStopArrows(button)
	button.Children(func() {
		ui.DynamicOn(live(a.terminalDock), func(dock string) {
			ui.Icon(terminalDockIcon(dock)).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// terminalPageView is the Terminal page: the dock's own tabs and splits, given
// the whole page. Leaving it ends nothing.
func (a *app) terminalPageView() {
	ui.DynamicOn(live(func() bool { return a.terminalSessionCount() == 0 }), func(empty bool) {
		if !empty {
			a.terminalPane(true)
			return
		}
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Text(tr("No terminals are open.")).Style(s.TextColor(s.Palette.TextMuted))
			navPrimaryButton(tr("New terminal")).OnClick(handler(a.ensureTerminalSession))
		})
	})
}

// requestKillAllTerminals asks before ending every shell, one or many, and
// then starts a fresh one in their place.
func (a *app) requestKillAllTerminals() {
	count := a.terminalSessionCount()
	if count == 0 {
		return
	}
	message := trf("%d terminals will be killed.", count)
	if count == 1 {
		message = tr("The terminal will be killed.")
	}
	a.askConfirm(confirmRequest{
		title:        "Kill all terminals",
		message:      message,
		detail:       "Every shell is ended, with whatever is running in it. Unsaved work in those shells is lost.",
		confirmLabel: "Kill all",
		destructive:  true,
		run: func() {
			killed := a.terminalSessionCount()
			for len(a.term.sessions) > 0 {
				a.closeTerminalAt(0)
			}
			a.ensureTerminalSession()
			description := trf("All %d previous terminals were killed. A new one has been opened.", killed)
			if killed == 1 {
				description = tr("The previous terminal was killed. A new one has been opened.")
			}
			a.notifyTranslated("info", tr("Terminals killed"), description)
		},
	})
}

// terminalPaneView is the dock.
func (a *app) terminalPaneView() { a.terminalPane(false) }

// terminalPane keeps page-wide actions separate from each shell's island.
// Every card owns its title, drag handle, search, rename and immediate-close
// buttons. The page has no edge to move to, nothing to hide and no size to
// change, so it has only the one action on all shells.
func (a *app) terminalPane(page bool) {
	ui.Watch(func() bool { trackUI(); return a.settings.TerminalFollowTheme }, func(bool, bool) {
		for i := range a.term.sessions {
			a.applyTerminalScheme(&a.term.sessions[i])
		}
	})
	pane := ui.Column().Style(s.Grow(1), s.Gap(0), s.MinWidth(0), s.MinHeight(0)).Label(tr("Terminal pane")).
		Ref(&a.terminalDockHandle)
	pane.Children(func() {
		toolbar := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(4, 8))).Label(tr("Terminal actions"))
		toolbar.Children(func() {
			a.terminalTabsView()
			noShell := func() bool {
				active := a.activeTerminal()
				return active == nil || active.pane == nil
			}
			flatIconButton("New terminal tab", "Open an independent terminal in a new tab", plusIcon, 15, 5, nil, a.newTerminalTab)
			flatIconButton("Split terminal right", "Open another independent terminal to the right", splitIcon, 15, 5, noShell, a.splitTerminalRight)
			flatIconButton("Split terminal below", "Open another independent terminal below", splitBelowIcon, 15, 5, noShell, a.splitTerminalBelow)
			flatIconButton("Search terminal", "Search terminal scrollback", searchIcon, 15, 5, noShell, a.openTerminalSearch)
			toolbarSeparator()
			if page {
				flatIconButton("Kill all terminals", "Kill all terminals", trashIcon, 15, 5, nil, a.requestKillAllTerminals)
				return
			}
			a.terminalDockButton()
			ui.DynamicOn(live(func() bool { return a.term.panelMaximized }), func(maximized bool) {
				label, icon := "Maximize terminal", expandIcon
				if maximized {
					label, icon = "Restore terminal size", shrinkIcon
				}
				flatIconButton(label, label, icon, 15, 5, nil, a.toggleTerminalMaximized)
			})
			// Hide never closes a terminal: all processes and their scrollback
			// stay in app state for the next time the pane opens.
			flatIconButton("Hide terminal", "Keep terminal processes running", chevronDownIcon, 15, 5, nil, a.hideTerminalView)
			ui.DynamicOn(live(func() bool { return a.terminalSessionCount() > 1 }), func(several bool) {
				label := "Close terminal"
				if several {
					label = "Close all terminals"
				}
				flatIconButton(label, label, closeIcon, 15, 5, nil, a.requestCloseAllTerminals)
			})
		})
		a.terminalSessionsView()
	})
}

// terminalTabsView puts top-level selection, renaming and closing in the main
// toolbar. Group names are independent; defaults use the selected shell.
func (a *app) terminalTabsView() {
	row := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(3)).Label(tr("Terminal tabs"))
	row.Children(func() {
		ui.For(live(a.terminalGroups), func(group uint64) uint64 { return group }, a.terminalTabView)
	})
}

func (a *app) terminalTabView(group uint64) {
	if a.terminalGroupSession(group) == nil {
		return
	}
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	closeGroup := func() { a.requestCloseTerminalGroup(group) }
	tab := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(2), s.Padding(1, 3), radius,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if group == a.activeTerminalGroup() {
				return s.Background(s.Palette.SurfaceHover)
			}
			return s.Attr{}
		}))
	tab.Children(func() {
		button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5), s.Padding(3, 5), radius).
			Label(fmt.Sprintf("%s %d", tr("Terminal tab"), group)).Tooltip(tr("Switch terminal tabs")).
			OnClick(handler(func() { a.selectTerminalGroup(group) }))
		button.PopoverMenu(func(m *ui.Menu) { a.terminalGroupMenu(m, group) })
		button.Children(func() {
			ui.Icon(terminalIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(live(func() string {
				if session := a.terminalGroupSession(group); session != nil {
					return a.terminalGroupLabel(group, session)
				}
				return ""
			})).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(live(func() string {
				if session := a.terminalGroupSession(group); session != nil {
					return terminalSessionDetail(session)
				}
				return ""
			})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			ui.Show(liveBool(func() bool { return a.terminalGroupSize(group) > 1 }), func() {
				ui.Badge(live(func() string { return fmt.Sprintf("%d", a.terminalGroupSize(group)) }))
			})
		})
		renameLabel := fmt.Sprintf("%s %d", tr("Rename tab"), group)
		rename := flatIconButton(renameLabel, renameLabel, editIcon, 12, 2, nil, func() { a.openTerminalGroupRename(group) })
		closeLabel := fmt.Sprintf("%s %d", tr("Close terminal tab"), group)
		closer := flatIconButton(closeLabel, closeLabel, closeIcon, 12, 2, nil, closeGroup)
		onMiddleClick(nil, closeGroup, tab, button, rename, closer)
	})
}

func (a *app) terminalGroupMenu(m *ui.Menu, group uint64) {
	session := a.terminalGroupSession(group)
	if session == nil {
		return
	}
	m.Item(tr("Rename tab")).OnClick(handler(func() {
		a.openTerminalGroupRename(group)
	}))
	m.Separator()
	m.Item(tr("Close terminal tab")).OnClick(handler(func() {
		a.requestCloseTerminalGroup(group)
	}))
}

// requestCloseTerminalByID is requestCloseTerminalAt for a view, which keeps a
// shell by its identity: a drag or a close moves the positions.
func (a *app) requestCloseTerminalByID(id uint64) {
	if index, _ := a.terminalSessionByID(id); index >= 0 {
		a.requestCloseTerminalAt(index)
	}
}

// terminalSessionView builds one shell's card. A drag over another shell's
// card shows where the dragged one would go in place of that shell.
func (a *app) terminalSessionView(id uint64) {
	targeted := ui.NewSignal(false)
	card := islandCard(ui.Column().Style(s.Grow(1), s.Gap(6), s.Padding(6, 10), s.MinWidth(0), s.MinHeight(0))).
		Label(live(func() string {
			if _, session := a.terminalSessionByID(id); session != nil {
				return terminalSessionLabel(session)
			}
			return ""
		}))
	card.OnDrop(safeEvent2(func(dragged terminalTabDrag, _ ui.Point) {
		targeted.Set(false)
		if index, _ := a.terminalSessionByID(id); index >= 0 {
			a.moveTerminalTab(dragged.id, index)
			redraw()
		}
	}))
	card.OnDragOver(safeEvent2(func(dragged terminalTabDrag, over bool) { targeted.Set(over && dragged.id != id) }))
	card.Style(s.Dynamic(func() s.Attr {
		if targeted.Get() {
			return s.BorderColor(s.Palette.Accent)
		}
		return s.Attr{}
	}))
	card.Children(func() {
		// The toolbar tab already names a lone shell (and the maximized dock names
		// all of them), so only a split keeps a header, to tell its panes apart.
		ui.Show(liveBool(func() bool {
			_, session := a.terminalSessionByID(id)
			return session != nil && (!a.term.panelMaximized || a.terminalPageShown()) && a.terminalGroupSize(session.groupID) > 1
		}), func() { a.terminalSessionHeader(id) })
		ui.Show(targeted.Get, func() {
			target := ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Margin(2),
				s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Label(tr("Move terminal here"))
			target.Children(func() {
				ui.Icon(terminalIcon).Style(s.FontSize(22), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Move terminal here")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			})
		}, func() {
			a.terminalSearchView(id)
			a.terminalSessionContent(id)
		})
	})
}

// terminalSessionHeader names one pane of a split: it is dragged to reorder
// the panes and carries that shell's own actions.
func (a *app) terminalSessionHeader(id uint64) {
	number := id
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	closeSession := func() { a.requestCloseTerminalByID(id) }
	text := func(of func(*terminalSessionState) string) func() string {
		return live(func() string {
			if _, session := a.terminalSessionByID(id); session != nil {
				return of(session)
			}
			return ""
		})
	}
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		tab := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(2), s.Padding(2, 4), radius,
			s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
				trackUI()
				if index, _ := a.terminalSessionByID(id); index == a.term.active {
					return s.Background(s.Palette.SurfaceHover)
				}
				return s.Attr{}
			})).Drag(terminalTabDrag{id: id})
		tab.Label(tr("Select terminal") + fmt.Sprintf(" %d", number)).Tooltip(tr("Drag to reorder terminals"))
		tab.Children(func() {
			button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(2), radius).
				Label(tr("Focus terminal") + fmt.Sprintf(" %d", number)).
				OnClick(handler(func() {
					index, _ := a.terminalSessionByID(id)
					if index < 0 {
						return
					}
					a.term.active = index
					// Put the keyboard back in this shell, not on the
					// button, so the app's shortcuts stay out of the way.
					if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", id)]; handle != nil {
						handle.Focus()
					}
				}))
			button.PopoverMenu(func(m *ui.Menu) { a.terminalSessionMenu(m, id) })
			// The button takes the pointer for its middle click, so a press on
			// it would not reach the header's drag: it is a source itself.
			button.Drag(terminalTabDrag{id: id})
			button.Children(func() {
				ui.Icon(terminalIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(text(terminalSessionLabel)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(text(terminalSessionDetail)).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1))
			})
			searchLabel := fmt.Sprintf("%s %d", tr("Search terminal"), number)
			search := flatIconButton(searchLabel, "Search terminal scrollback", searchIcon, 13, 4, func() bool {
				_, session := a.terminalSessionByID(id)
				return session == nil || session.pane == nil
			}, func() { a.openTerminalSearchByID(id) })
			renameLabel := fmt.Sprintf("%s %d", tr("Rename terminal"), number)
			rename := flatIconButton(renameLabel, renameLabel, editIcon, 13, 4, nil, func() { a.openTerminalRename(id) })
			closeLabel := fmt.Sprintf("%s %d", tr("Close terminal"), number)
			closer := flatIconButton(closeLabel, closeLabel, closeIcon, 13, 4, nil, closeSession)
			onMiddleClick(nil, closeSession, tab, button, search, rename, closer)
		})
	})
}

func (a *app) terminalSessionMenu(m *ui.Menu, id uint64) {
	if _, session := a.terminalSessionByID(id); session == nil {
		return
	}
	m.Item(tr("Rename terminal")).OnClick(handler(func() {
		a.openTerminalRename(id)
	}))
	m.Separator()
	m.Item(tr("Close terminal")).OnClick(handler(func() {
		a.requestCloseTerminalByID(id)
	}))
}

// terminalSessionContent is the shell itself, or what stands in for it while
// it starts or after it failed to.
func (a *app) terminalSessionContent(id uint64) {
	type content struct {
		err     string
		loading bool
		pane    *terminal.Terminal
	}
	ui.DynamicOn(func() content {
		trackUI()
		if _, session := a.terminalSessionByID(id); session != nil {
			return content{session.err, session.loading, session.pane}
		}
		return content{}
	}, func(shown content) {
		switch {
		case shown.err != "":
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(shown.err).Style(s.TextColor(s.Palette.Danger))
				navButton(tr("Try again")).OnClick(handler(func() {
					if index, _ := a.terminalSessionByID(id); index >= 0 {
						a.term.active = index
						a.startTerminalAt(index)
					}
				}))
			})
		case shown.loading:
			loadingPane("Starting the shell", "Starting the shell…")
		case shown.pane != nil:
			box := ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind != ui.InputPointerDown && ev.Kind != ui.InputKeyDown {
					return
				}
				if index, _ := a.terminalSessionByID(id); index >= 0 && index != a.term.active {
					a.term.active = index
					redraw()
				}
			})
			box.Children(func() { a.mountTerminal(id, shown.pane) })
		}
	})
}

// terminalViewMount is the latest view made of a shell's terminal.
type terminalViewMount struct {
	serial  int
	remount func()
}

// mountTerminal shows a shell's terminal. A terminal has one view at a time,
// and a part of the window made anew is made before the old one goes, whose
// cleanup then stops the new view repainting on output. When an older view
// goes after a newer one was made, the newer one is made again, alone.
func (a *app) mountTerminal(id uint64, pane *terminal.Terminal) {
	window := ui.Current()
	if a.term.mounts == nil {
		a.term.mounts = map[*terminal.Terminal]*terminalViewMount{}
	}
	mount := a.term.mounts[pane]
	if mount == nil {
		mount = &terminalViewMount{}
		a.term.mounts[pane] = mount
	}
	if _, session := a.terminalSessionByID(id); session != nil {
		a.applyTerminalScheme(session)
	}
	shown := ui.NewSignal(true)
	ui.Show(shown.Get, func() {
		mount.serial++
		serial := mount.serial
		mount.remount = func() {
			shown.Set(false)
			ui.Flush()
			shown.Set(true)
		}
		view := terminal.View(pane).Style(s.Grow(1))
		// A find bar opening above the shell owns the initial focus; giving
		// the terminal AutoFocus in that same frame would steal it back.
		if index, session := a.terminalSessionByID(id); session != nil && index == a.term.active && !session.searchOpen {
			view.AutoFocus()
		}
		a.keyboardPane(fmt.Sprintf("terminal-%d", id), view)
		ui.OnCleanup(safeEvent0(func() {
			if mount.serial != serial {
				window.Post(safeEvent0(func() { mount.remount() }))
			}
		}))
	})
}

// runLineInTerminal types a command line into the integrated terminal and runs
// it there. Unlike the command log, the terminal has a real console, so a
// command that asks for a password, a one-time code or a confirmation can be
// answered.
func (a *app) runLineInTerminal(line string) {
	line = strings.TrimSpace(customCommandPlaceholders(line, a.commandContextValues()))
	if line == "" {
		return
	}
	a.openTerminal()
	session := a.activeTerminal()
	if session == nil {
		return
	}
	input := line + "\r"
	if session.pane != nil {
		session.pane.Send([]byte(input))
		return
	}
	session.pendingInput = input
}

// typeLineInNewTerminal opens a terminal of its own and types line into it
// without running it, so the user reads it, presses Enter, and answers whatever
// it asks, such as a password.
func (a *app) typeLineInNewTerminal(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	hadShell := len(a.term.sessions) > 0
	a.openTerminal()
	if hadShell {
		a.newTerminalTab()
	}
	session := a.activeTerminal()
	if session == nil {
		return
	}
	if session.pane != nil {
		session.pane.Send([]byte(line))
		return
	}
	session.pendingInput = line
}

// terminalFixedDarkTheme is the scheme the terminal has unless it is set to
// follow the app's theme: a soft charcoal page and light gray text over the usual palette.
var terminalFixedDarkTheme = func() *terminal.Theme {
	th := terminal.DarkTheme()
	th.Background = s.Hex("#1e1e1e")
	th.Foreground = s.Hex("#cccccc")
	return th
}()

// applyTerminalScheme gives the session's terminal the configured light and
// dark themes (Kero's defaults: plain and meadow), or hands it back to the
// window's theme when it follows the app theme.
func (a *app) applyTerminalScheme(session *terminalSessionState) {
	if session == nil || session.pane == nil {
		return
	}
	key := a.terminalThemeKey()
	if session.themeKey == key {
		return
	}
	if a.settings.TerminalFollowTheme {
		session.pane.SetTheme(nil, nil)
	} else {
		light, dark := a.terminalThemes()
		session.pane.SetTheme(light, dark)
	}
	session.themeKey = key
	session.fixedDark = !a.settings.TerminalFollowTheme
}
