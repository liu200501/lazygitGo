package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// newTerminal is a seam so tests can drive the pane without a real shell.
var newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
	if options.Conn == nil && len(options.Command) == 0 {
		// The user's shell, asked to say which folder it is in.
		options.Command, options.Env = termhost.ReportingShell(options.Env)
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

// terminalImageLimit is the most bytes the pictures of one terminal take.
const terminalImageLimit = 128 << 20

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
	themeKey string
	// font is the one last given to fontPane, and scheme the colors in light and
	// in dark windows last given to schemePane, so that each is given once.
	font       string
	fontPane   *terminal.Terminal
	scheme     [2]terminal.Theme
	schemePane *terminal.Terminal
	loading    bool
	err        string
	name       string
	shell      string
	// remote is a shell on an SSH host or in a container.
	remote    bool
	directory string
	title     string
	// titles counts how often the title was set.
	titles uint64
	// startDir is where the shell was started, for starting it again.
	startDir string
	// chosenShell says it runs the shell of Settings, and systemShell that the
	// next start leaves that aside, as it did not work. sentInput is what was
	// typed into it by the app.
	chosenShell, systemShell bool
	sentInput                string
	// typed says a key reached the shell, so an exit was the user's own doing.
	typed bool
	// opened is when a new shell came up, and zero for one taken up again.
	opened time.Time
	// ended is why the shell stopped on its own. Its pane stays, with what it
	// printed, until the user closes it or a new shell takes its place.
	ended string
	// pendingInput is typed into the shell once it has started, for a command
	// line sent from the palette while the terminal was still opening.
	pendingInput string
	// keptRef names the shell in the process that keeps it (KeepTerminals), and
	// kept is the connection to it. Both are empty for a shell of this process.
	keptRef termhost.Ref
	kept    *termhost.Conn
	// shellPID is a shell of this process, once it is known (trackTerminalShell).
	shellPID int
	// keptPID is that of a shell which is kept, as last read (noteShellPIDs).
	keptPID int
	// away is a shell on an SSH host or in a container, without a number for any
	// other.
	away awayShell
	// agent is the coding agent last seen in the shell, and resume the line that
	// takes its conversation up again in a new one (terminal_restore.go).
	agent       agentNote
	agentMissed time.Time // since when it is gone
	resume      string
	savedDir    string // as last saved
	key         string // see keptTerminal
	// remoteID names the shell on another host that outlasts the connection
	// (terminal_remote_keep.go), and remoteDir its folder there if not the
	// repository's. retries counts the tries to connect to it again, and
	// quietly has the next one ask the user nothing.
	remoteID, remoteDir string
	retries             int
	quietly             bool
	// cutOff says the connection to a kept shell was lost, and lostAt when it
	// last was (terminal_reconnect.go).
	cutOff      bool
	lostAt      time.Time
	copying     *copyMode
	attempt     uint64
	generation  uint64
	startCancel context.CancelFunc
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
	// prefix is how far a command after the prefix key is.
	prefix prefixState
	// tabs is where the strip of tabs is scrolled to.
	tabs *ui.ScrollState
	// nextDir is the folder the next shell starts in, when it is not the
	// repository's; it is used once.
	nextDir string
	// shellTold is the choice of shell last said not to work.
	shellTold      string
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
	// menuAreas is how many terminals the pointer is on (terminalMenuArea).
	// menuDrawn says the window draws its menus for them.
	menuAreas int
	menuDrawn bool
	// zoomed is the pane that was given its whole tab (zoomedTerminal).
	zoomed uint64
	// mounts tracks the view each shell was last given (mountTerminal).
	mounts map[*terminal.Terminal]*terminalViewMount
	// pageTools are the buttons of the Terminals page in the bar of the shells.
	pageTools func()
	// peeked is the shell shown over the page, 0 for none.
	peeked uint64
	// renameID and renameGroup identify the split or top-level tab in the
	// app-owned rename modal. Stable identities keep reordering and shell-title
	// callbacks out of the form.
	renameID    uint64
	renameGroup uint64
	// renamingSpace is set while the form is about the whole workspace.
	renamingSpace bool
	renameName    string
	// leaving is set while the page closes, which ends no kept shell.
	leaving bool
	// keptSaved says the repository has a file of its kept shells.
	keptSaved bool
	// exited is set while a shell that ended by itself is closed.
	exited bool
	// quitAtOnce is set when the last shell ended by itself as soon as it was
	// opened. Another would do the same, so none takes its place.
	quitAtOnce bool
	// free is set for the terminals that belong to no repository.
	// freeDir is the folder they start in, empty for the home folder.
	free    bool
	freeDir string
	// onPage is set while the Terminals page draws these shells.
	onPage bool
	// holder is set for a repository that is not open: its shells are the
	// background's, and letting go of them never ends one.
	holder bool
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
	return a.term.onPage || a.workspaceTab == sectionTerminal && a.state == stateReady && !a.editorOnlyWorkspace()
}

// showTerminalDock opens the dock, unless the Terminal page is showing the
// shells already.
func (a *app) showTerminalDock() {
	if !a.terminalPageShown() {
		a.term.panelOpen = true
	}
}

// openTerminalIn opens the dock of the page it is on with a shell started in
// dir: the first shell if there is none, else one more tab.
func (a *app) openTerminalIn(dir string) {
	fresh := a.activeTerminal() == nil
	a.term.nextDir = dir
	if a.openTerminal() && !fresh {
		a.newTerminalTab()
	}
	a.term.nextDir = ""
}

// openTerminal restores the dock and starts its first shell on demand. It is
// false when there is no room for the tab the shell would belong to.
func (a *app) openTerminal() bool {
	if a.cardOnly && a.showOwnTab != nil {
		// Shells belong to a tab.
		if a.showOwnTab(); a.cardOnly {
			return false
		}
	}
	if c := a.onCard; c != nil && !c.leaving {
		a.ensureTerminalSession()
		c.turnTerminalsTo(a)
		return true
	}
	a.showTerminalDock()
	if a.term.percent <= 0 || a.term.percent >= 100 {
		a.term.percent = terminalPanelPercent
	}
	a.ensureTerminalSession()
	return true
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
	if session.loading || session.pane != nil && session.ended == "" {
		return
	}
	// A shell that ended keeps its output on screen until the new one is up.
	previous := session.pane
	if session.id == 0 {
		a.term.nextID++
		session.id = a.term.nextID
	}
	sessionID := session.id
	session.attempt++
	attempt := session.attempt
	session.loading = true
	session.err = ""
	root := a.snapshot.Root
	dir := root
	if a.term.free {
		if dir = startFolder(a.settings); dir == "" {
			dir = a.term.freeDir
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			dir, _ = os.UserHomeDir()
		}
	}
	if session.startDir != "" {
		dir = session.startDir
	}
	if a.term.nextDir != "" {
		dir, a.term.nextDir = a.term.nextDir, ""
	}
	session.startDir = dir
	session.typed = false
	location := a.location
	remote := location.IsRemote() && dir == a.snapshot.Root
	session.remote = remote
	var remoteClient remoteWorkspaceClient
	var remoteErr error
	// shell is the one of Settings, nil for the system's.
	shellLine := a.settings.TerminalShell
	var shell []string
	var shellErr error
	if remote {
		remoteClient, remoteErr = a.remoteWorkspaceClient()
		session.shell = "SSH"
	} else if distro, _, ok := repository.WSLLocation(dir); ok {
		session.shell = "WSL · " + distro
	} else {
		if !session.systemShell {
			shell, shellErr = chosenShell(shellLine)
		}
		session.shell = shellName(shell)
	}
	session.systemShell, session.chosenShell, session.sentInput = false, false, ""
	if remote {
		// A path on the remote side keeps its slashes, also on Windows.
		session.directory = dir
	} else {
		session.directory = terminalDisplayDirectory(dir)
	}
	generation := a.generation
	session.generation = generation
	if remote && session.remoteID == "" && a.keepsRemoteTerminals() {
		session.remoteID = awayMark()
	}
	remoteID, remoteDir, ask := session.remoteID, dir, !session.quietly
	if session.remoteDir != "" {
		remoteDir = session.remoteDir
	}
	session.quietly = false
	if session.cutOff && !remote {
		a.resumeCutOff(session)
		dir = session.startDir
	}
	keep, keptBefore := !remote && a.keepsTerminals(), session.keptRef
	holder := a.term.holder
	store := a.terminalStore()
	if session.resume == "" {
		// An agent shows its conversation itself.
		store = store.After(keptBefore.ID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	session.startCancel = cancel
	// A local ConPTY connection stands in for the terminal plugin's own
	// process, whose exit code the terminal would report; it supplies the
	// program's real code in its place.
	var localExitCode func() int
	open, optionKey := newTerminal, a.settings.TerminalOptionKey
	go func() {
		defer a.recoverBackground()
		defer cancel()
		if !remote {
			refreshPath()
		}
		var connection remoteTerminalConnection
		var kept *termhost.Conn
		var keepErr error
		options := terminal.Options{
			Dir: dir,
			// zsh reports its directory only when asked to; fish does by itself.
			ShellIntegration: !remote,
			OptionAsAlt:      optionIsAlt(optionKey),
			MinimumContrast:  terminalCellContrast,
			LinkAt:           a.terminalAddressAt,
			// The bar over an ended shell says so, in the app's language.
			NoExitMessage: true,
			// The box around the view paints the background (terminalGround).
			Transparent: true,
			// A full-screen program's own background reaches the card's edge.
			PaddingColor: terminal.PaddingExtend,
			// Of a shell of this process. A kept one is told by its own.
			Env:        termhost.OwnVariables(),
			ImageLimit: terminalImageLimit,
			OnKey: safeKeys(func(mods ui.Modifiers, key ui.Key) bool {
				if a.terminalModeKey(sessionID, mods, key) || a.terminalTakesKey(mods, key) {
					return true
				}
				if line := macLineKeys[boundKey{mods, key}]; line != "" && terminalOnMac {
					if _, current := a.terminalSessionByID(sessionID); current != nil && attempt == current.attempt && current.pane != nil {
						current.typed = true
						current.pane.Send([]byte(line))
						return true
					}
				}
				if _, current := a.terminalSessionByID(sessionID); current != nil && attempt == current.attempt {
					current.typed = true
				}
				return false
			}),
			OnZoom: func(z terminal.Zoom) bool {
				if !a.settings.TerminalFontZoom {
					return false
				}
				a.zoomTerminal(z.Steps, z.Reset)
				return true
			},
			OnPaste: safeEventBool(func(d transfer.Data) bool {
				_, current := a.terminalSessionByID(sessionID)
				if remote {
					return a.pasteIntoRemoteTerminal(current, d)
				}
				if current != nil && a.terminalPasteImage(current, d) {
					return true
				}
				return current != nil && a.pasteIntoTerminal(current.pane, dir, a.terminalKind(current).ID != "", d)
			}),
			OnDrop: safeEventBool(func(files []string) bool {
				_, current := a.terminalSessionByID(sessionID)
				if current == nil || current.pane == nil {
					return false
				}
				if remote {
					a.sendTerminalFiles(current, files)
				} else {
					pasteTerminalFiles(current.pane, dir, files, a.terminalKind(current).ID != "")
				}
				// What is typed next goes with them.
				a.showTerminalSession(sessionID)
				return true
			}),
			// The key goes to the terminals (terminalKeyCommands).
			Keybinds: []terminal.Keybind{{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyK, Action: terminal.ActionNone}},
			ContextMenu: safeEvent(func(m *ui.Menu) {
				if _, current := a.terminalSessionByID(sessionID); current != nil && attempt == current.attempt {
					m.Separator()
					a.terminalSessionMenu(m, sessionID)
				}
			}),
			OnNotify: func(title, body string) {
				defer recoverBackgroundLog()
				a.updateChanged(func() bool {
					_, current := a.terminalSessionByID(sessionID)
					if generation == a.generation && current != nil && attempt == current.attempt && a.terminalNotifies != nil {
						a.terminalNotifies(sessionID, title, body)
					}
					return false
				})
			},
			OnCopy: func(text string, _ terminal.CopySource) {
				defer recoverBackgroundLog()
				a.updateChanged(func() bool {
					a.notifyTerminalCopy(text)
					return true
				})
			},
			// Set for the terminal to keep what programs report (agentState).
			OnProgramStatus: func([]terminal.ProgramStatus) {},
			// The terminal reports these from a goroutine of its own.
			OnSearch: safeCallback(func(status terminal.SearchStatus) {
				a.updateChanged(func() bool {
					_, current := a.terminalSessionByID(sessionID)
					if generation != a.generation || current == nil || attempt != current.attempt || current.searchStatus == status {
						return false
					}
					current.searchStatus = status
					return a.terminalVisible()
				})
			}),
			OpenLink: safeEventBool(func(link string) bool {
				_, current := a.terminalSessionByID(sessionID)
				if generation != a.generation || current == nil || attempt != current.attempt {
					return false
				}
				if a.terminalAddress != nil && a.terminalAddress(link, true) {
					a.changed()
					return true
				}
				if remote {
					relative, line, ok := remoteTerminalFileLink(dir, terminalReportedDir(current), link)
					if !ok {
						return false
					}
					a.leaveTerminalsPage()
					a.openCodeFile(relative, line)
					a.changed()
					return true
				}
				within, reported := dir, terminalReportedDir(current)
				if reported != "" && (a.term.free || filepath.IsAbs(reported) && !pathWithin(dir, reported)) {
					// These have no repository to stay in, or left it for another folder.
					within = reported
				}
				path, line, ok := terminalFileLink(within, reported, link)
				if !ok {
					return false
				}
				a.launchEditor(path, line)
				a.changed()
				return true
			}),
			OnTitle: safeCallback(func(title string) {
				title = strings.TrimSpace(title)
				a.updateChanged(func() bool {
					_, current := a.terminalSessionByID(sessionID)
					if generation != a.generation || current == nil || attempt != current.attempt {
						return false
					}
					if current.titles++; current.title == title {
						return false
					}
					current.title = title
					return a.terminalVisible()
				})
			}),
			// The header shows the folder (terminalFolder).
			OnDirChange: safeCallback(func(string) {
				a.updateChanged(func() bool {
					_, current := a.terminalSessionByID(sessionID)
					return generation == a.generation && current != nil && attempt == current.attempt && a.terminalVisible()
				})
			}),
			OnExit: safeCallback(func(code int) {
				reported := true
				if status, ok := connection.(interface{ ExitStatus() (int, bool) }); ok {
					code, reported = status.ExitStatus()
				} else if localExitCode != nil {
					code = localExitCode()
				}
				a.updateChanged(func() bool {
					currentIndex, current := a.terminalSessionByID(sessionID)
					if generation != a.generation || current == nil || attempt != current.attempt {
						return false
					}
					visible := a.terminalVisible()
					if current.chosenShell && (!current.typed || current.sentInput != "") && time.Since(current.opened) < shellQuitsAtOnce {
						// The shell of Settings does not stay: the system's takes
						// its place.
						a.tellShellProblem(shellLine, errors.New(trf("It exited with code %d.", code)))
						current.ended = trf("The shell exited with code %d.", code)
						current.systemShell, current.pendingInput = true, current.sentInput
						a.startTerminalAt(currentIndex)
						return true
					}
					// Only an exit the user asked for takes the output with it. A
					// shell that failed before a key was pressed, or whose host went
					// away, leaves the reason to read.
					switch {
					case !reported && kept != nil:
						// The shell may still run: Restart looks for it first.
						if taken, _ := kept.Taken(); taken {
							current.ended = tr("This terminal is shown in another window.")
							return visible
						}
						current.ended = tr("The connection to the background terminal was lost.")
						current.cutOff = true
						a.retryKeptTerminal(current, kept)
						return visible
					case !reported:
						current.ended = tr("The connection to the SSH host was lost.")
						if current.remoteID != "" {
							a.retryRemoteTerminal(current)
						}
						return visible
					case code != 0 && !current.typed:
						current.ended = trf("The shell exited with code %d.", code)
						return visible
					}
					a.term.exited = true
					a.closeTerminalReporting(currentIndex)
					a.term.exited = false
					return visible
				})
			}),
		}
		a.applyTerminalOptions(&options)

		if distro, path, ok := repository.WSLLocation(dir); ok && !remote {
			options.Command = []string{"wsl.exe", "--distribution", distro, "--cd", path}
			options.Dir, options.Env = "", termhost.MarkShell(termhost.OwnVariables())
		}
		if keep || keptBefore.ID != "" {
			kept, keepErr = openKeptTerminal(ctx, store, keptBefore, keep, root, dir, options.Command, shell)
			if keepErr != nil && len(shell) > 0 && ctx.Err() == nil && !errors.Is(keepErr, errKeptUnreachable) {
				// The shell may be what failed.
				if plain, err := openKeptTerminal(ctx, store, termhost.Ref{}, keep, root, dir, nil, nil); err == nil {
					kept, shell, shellErr, keepErr = plain, nil, keepErr, nil
				}
			}
			if kept != nil {
				connection = kept
				options.Conn = kept
				options.ResizeByConn = true
				options.ShellIntegration = kept.Marks
				options.OnClear = safeEventBool(func(terminal.Clear) bool { kept.Clear(); return true })
			}
		}
		command := append([]string(nil), options.Command...)
		environment := append([]string(nil), options.Env...)
		if len(command) == 0 && len(shell) > 0 {
			command, environment = termhost.ShellCommand(shell, termhost.OwnVariables())
		}

		err := remoteErr
		if keepErr != nil && (holder || errors.Is(keepErr, errKeptUnreachable)) {
			// Not replaced by a new shell: the old one may still be at work.
			err = keepErr
		}
		if remote && err == nil {
			connection, err = a.connectTerminal(ctx, remoteClient, location, dir, remoteID, remoteDir, ask)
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
		var shellsBefore []int
		if err == nil {
			if options.Conn == nil {
				shellsBefore = terminalShellCandidates()
			}
			if len(shell) > 0 && options.Conn == nil {
				options.Command, options.Env = termhost.ShellCommand(shell, termhost.OwnVariables())
			}
			pane, err = open(options)
			if err != nil && len(shell) > 0 && options.Conn == nil {
				shell, shellErr = nil, err
				options.Command, options.Env = nil, termhost.OwnVariables()
				pane, err = open(options)
			}
		}
		if kept != nil && pane != nil {
			kept.Bind(pane.Resize, func() { pane.ClearScreen() })
		}
		// A shell just opened for a terminal that is gone by now has run nothing.
		dropKept := func() {
			if kept != nil && kept.Ref != keptBefore {
				a.endKeptTerminal(store, kept.Ref)
			}
		}
		if err != nil && pane == nil && options.Conn != nil {
			_ = options.Conn.Close()
		}
		a.updateChanged(func() bool {
			_, current := a.terminalSessionByID(sessionID)
			if generation != a.generation || current == nil || attempt != current.attempt || current.pane != previous {
				if pane != nil {
					_ = pane.Close()
				}
				dropKept()
				return false
			}
			current.startCancel = nil
			current.loading = false
			if err != nil {
				dropKept()
				if previous != nil {
					current.ended = safeError(err)
					if current.retries > 0 && mayReconnect(err) {
						a.retryRemoteTerminal(current)
					} else if current.cutOff && errors.Is(err, errKeptUnreachable) {
						a.retryKeptTerminal(current, nil)
					}
				} else {
					current.err = safeError(err)
				}
				return a.terminalVisible()
			}
			if previous != nil {
				a.endTerminalSearch(current)
				delete(a.term.mounts, previous)
				_ = previous.Close()
			}
			current.pane, current.ended, current.shellPID, current.keptPID, current.away = pane, "", 0, 0, awayShell{}
			if conn, ok := connection.(*remoteTerminalConn); ok {
				current.away = conn.awayShell()
				if current.retries, current.typed = 0, conn.found; !conn.kept {
					current.remoteID = ""
				}
			}
			current.kept, current.keptRef, current.cutOff = kept, termhost.Ref{}, false
			// One taken up again runs whatever it was started with.
			if kept == nil || kept.Ref != keptBefore {
				current.chosenShell = len(shell) > 0
				if shellErr != nil {
					current.shell = shellName(nil)
					a.tellShellProblem(shellLine, shellErr)
				}
			}
			current.opened = time.Now()
			if kept != nil && kept.Ref == keptBefore {
				current.opened = time.Time{}
			}
			if kept != nil {
				current.keptRef = kept.Ref
			} else if keepErr != nil {
				a.notifyTranslated("error", tr("This terminal will not stay in the background"), safeError(keepErr))
			}
			if current.resume != "" {
				// Not into the old shell, where the agent runs on.
				conn, _ := connection.(*remoteTerminalConn)
				if (kept == nil || kept.Ref != keptBefore) && (conn == nil || !conn.found) {
					if line := typedResume(current.resume, current.shell); line != "" {
						current.pendingInput = line + "\r"
					}
				}
				current.resume = ""
			}
			a.saveKeptTerminals()
			// Before the first frame draws it, not after in another.
			current.fixedDark = false
			current.themeKey = ""
			a.applyTerminalScheme(current)
			if !remote && kept == nil {
				a.trackTerminalShell(sessionID, attempt, generation, pane, shellsBefore)
			}
			if current.pendingInput != "" {
				current.typed, current.sentInput = true, current.pendingInput
				pane.Send([]byte(current.pendingInput))
				current.pendingInput = ""
			}
			return a.terminalVisible()
		})
	}()
}

// connectTerminal opens a shell on the host, over a new connection if the
// repository's own is gone. With an ID it is one that outlasts the connection, if
// the host can keep any.
func (a *app) connectTerminal(ctx context.Context, client remoteWorkspaceClient, location workspace.Location, dir, id, keptDir string, ask bool) (remoteTerminalConnection, error) {
	client, lease, err := a.freshRemoteClient(ctx, client, location, ask)
	if err != nil {
		return nil, err
	}
	var connection remoteTerminalConnection
	if id != "" {
		var kept *remoteTerminalConn
		if kept, err = openKeptRemote(ctx, client, id, keptDir); kept != nil {
			connection = kept
		}
	}
	if connection == nil && err == nil {
		connection, err = connectRemoteTerminal(ctx, client, dir)
	}
	if lease == nil {
		return connection, err
	}
	if remote, ok := connection.(*remoteTerminalConn); ok && err == nil {
		remote.lease = lease
	} else {
		_ = lease.Close()
	}
	return connection, err
}

// terminalReportedDir is the directory the shell last said it is in, or "".
func terminalReportedDir(session *terminalSessionState) string {
	if session.pane == nil {
		return ""
	}
	if dir := session.pane.Dir(); dir != "" || session.remote {
		return dir
	}
	// zsh and fish tell their folder, and bash does not.
	return processFolder(cmp.Or(session.shellPID, session.keptPID))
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
// It starts where the shell on show is now, as a split does.
func (a *app) newTerminalTab() {
	folder := ""
	if active := a.activeTerminal(); active != nil {
		folder = a.nextShellFolder(active)
	}
	a.newTerminalTabIn(folder)
}

// newTerminalTabIn is newTerminalTab in a folder, "" for where every new shell
// starts.
func (a *app) newTerminalTabIn(folder string) {
	if !a.terminalVisible() || a.terminalAtLimit() {
		return
	}
	a.storeTerminalLayout()
	a.term.nextID++
	a.term.nextGroupID++
	index := len(a.term.sessions)
	a.term.sessions = append(a.term.sessions, terminalSessionState{
		id: a.term.nextID, groupID: a.term.nextGroupID, startDir: folder,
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
	a.openSplit(active.id, below, a.nextShellFolder(active), 50, true)
}

// openSplit opens a shell beside or below another, which keeps percent of the
// place, and brings the new one to the front if asked. It gives the new one's ID.
func (a *app) openSplit(id uint64, below bool, folder string, percent float32, front bool) uint64 {
	index, session := a.terminalSessionByID(id)
	if session == nil {
		return 0
	}
	a.storeTerminalLayout()
	group := session.groupID
	layout := a.term.layouts[group]
	if layout == nil {
		layout = &terminalLayoutNode{sessionID: id}
	}
	newID := a.term.nextID + 1
	if !layout.split(id, newID, below) {
		return 0
	}
	if divider := layout.divider(newID, below); divider != nil {
		divider.percent = percent
	}
	a.term.nextID = newID
	insert := index + 1
	a.term.sessions = slices.Insert(a.term.sessions, insert, terminalSessionState{id: newID, groupID: group, startDir: folder})
	if a.term.active >= insert {
		a.term.active++
	}
	if front {
		a.term.active = insert
	}
	a.setTerminalLayout(group, layout)
	if front || a.activeTerminalGroup() == group {
		a.term.zoomed = 0
	}
	a.storeTerminalLayout()
	a.startTerminalAt(insert)
	return newID
}

// closeTerminal exits only the active shell. Hiding is deliberately separate:
// the last Close hides the empty panel, but Hide never terminates a process.
func (a *app) closeTerminal() { a.closeTerminalAt(a.term.active) }

// closeTerminalAt is a manual or structural close.
func (a *app) closeTerminalAt(index int) {
	a.closeTerminalReporting(index)
}

// closeTerminalReporting is the single path that ends a shell: the session is
// removed before anything else is torn down.
func (a *app) closeTerminalReporting(index int) {
	if index < 0 || index >= len(a.term.sessions) {
		return
	}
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
	if session.keptRef.ID != "" && !(a.term.leaving && (a.settings.KeepTerminals || a.term.holder)) {
		a.endKeptTerminal(a.terminalStore(), session.keptRef)
	}
	if session.remoteID != "" && !a.term.exited && !(a.term.leaving && a.settings.KeepTerminals) {
		a.endRemoteTerminal(session)
	}
	defer a.saveAfterClose()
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
		a.term.quitAtOnce = a.term.exited && !session.typed && time.Since(session.opened) < shellQuitsAtOnce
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
// session ID so a later layout change cannot redirect the destructive action. An
// SSH shell always asks, as nobody here can tell whether it is idle.
func (a *app) requestCloseTerminalAt(index int) { a.requestCloseTerminalThen(index, func() {}) }

// requestCloseTerminalThen is requestCloseTerminalAt, running then once the
// shell is closed, which the user may still call off.
func (a *app) requestCloseTerminalThen(index int, then func()) {
	if index < 0 || index >= len(a.term.sessions) {
		return
	}
	session := &a.term.sessions[index]
	var use terminalUse
	use.add(session)
	if !use.busy() {
		a.closeTerminalAt(index)
		then()
		return
	}
	message, detail := "A process is still running in this terminal.", "Closing it will stop that process. Any unsaved work may be lost."
	if session.remote {
		message = "A command may still be running in this SSH terminal."
		detail = "lazygitGo cannot see what runs on the remote host. Closing the terminal ends its session there."
	}
	sessionID := session.id
	a.askConfirm(confirmRequest{
		title:        "Close terminal",
		message:      message,
		detail:       detail,
		confirmLabel: "Close",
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
// so closing it starts over instead of hiding the terminal. closed is how many
// shells the tab had.
func (a *app) replaceLastTerminalTab(maximized bool, closed int) {
	if len(a.term.sessions) > 0 {
		return
	}
	if !a.terminalPageShown() {
		a.openTerminal()
		a.term.panelMaximized = maximized
		return
	}
	a.ensureTerminalSession()
	if a.term.onPage {
		a.tellTerminalsReplaced(closed)
	}
}

// tellTerminalsReplaced says that a new terminal stands where closed ones were.
func (a *app) tellTerminalsReplaced(closed int) {
	description := trf("All %d previous terminals were killed. A new one has been opened.", closed)
	if closed == 1 {
		description = tr("The previous terminal was killed. A new one has been opened.")
	}
	a.notifyTranslated("info", tr("Terminals killed"), description)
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
				a.requestCloseTerminalThen(index, func() { a.replaceLastTerminalTab(maximized, 1) })
				return
			}
		}
	}
	use := a.terminalUse(func(session *terminalSessionState) bool { return session.groupID == group })
	a.askConfirm(confirmRequest{
		title:        "Close terminal tab",
		message:      use.message(),
		detail:       use.detail("This closes the selected terminal tab and exits its shells. Unsaved work in those shells will be lost."),
		confirmLabel: "Close",
		destructive:  true,
		run: func() {
			a.closeTerminalGroup(group)
			a.replaceLastTerminalTab(maximized, count)
		},
	})
}

// askCloseTerminalGroup is requestCloseTerminalGroup for the button on the tab,
// which is easily hit by mistake: on the Terminals page it asks for an idle
// shell too.
func (a *app) askCloseTerminalGroup(group uint64) {
	use := a.terminalUse(func(session *terminalSessionState) bool { return session.groupID == group })
	if a.cardOf == nil || a.terminalGroupSize(group) != 1 || use.busy() {
		a.requestCloseTerminalGroup(group)
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Close terminal tab",
		message:      "Nothing is running in this terminal.",
		detail:       "Closing it ends its shell, and what it shows is gone.",
		confirmLabel: "Close",
		destructive:  true,
		// Something may have been split off or started meanwhile: that asks again.
		run: func() { a.requestCloseTerminalGroup(group) },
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
	use := a.terminalUse(nil)
	a.askConfirm(confirmRequest{
		title:        "Close all terminals",
		message:      use.message(),
		detail:       use.detail("This exits every terminal shell. Unsaved work in those shells will be lost."),
		confirmLabel: "Close",
		destructive:  true,
		run: func() {
			for len(a.term.sessions) > 0 {
				a.closeTerminalAt(0)
			}
		},
	})
}

// resetTerminal drops every shell and anything still starting one, so a
// repository opens without a session, title or error from the one before.
func (a *app) resetTerminal() {
	// Kept shells go on, and are found again when the repository opens.
	a.saveKeptTerminals()
	a.term.leaving = true
	defer func() { a.term.leaving = false }()
	for len(a.term.sessions) > 0 {
		a.closeTerminalAt(0)
	}
	a.leaveTerminal()
	a.term.panelOpen = false
	a.clearTerminalGroups()
	a.closeTerminalRename()
	a.term.keptSaved = false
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
			button = compactIconButton(navPrimaryButton("")).Style(confirmFace(false))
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
	button := quietButton(5).
		Label(tr("Terminal position")).Tooltip(tr("Choose terminal dock position"))
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for _, dock := range terminalDockChoices {
			m.Item(terminalDockName(dock)).Radio(a.terminalDock() == dock).OnClick(handler(func() {
				a.setTerminalDock(dock)
			}))
		}
	}))
	keepStopArrows(button)
	button.Children(func() {
		ui.DynamicOn(live(a.terminalDock), func(dock string) {
			ui.Icon(terminalDockIcon(dock)).Style(s.FontSize(15), s.TextColor(s.Palette.Text))
		})
	})
}

// terminalMoreButton keeps ending every shell a menu away, unlike Hide, which is
// next to it and ends none.
func (a *app) terminalMoreButton() {
	button := quietButton(5).Label(tr("More terminal actions")).Tooltip(tr("More terminal actions"))
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		label := "Close terminal"
		if a.terminalSessionCount() > 1 {
			label = "Close all terminals"
		}
		m.Item(tr(label)).OnClick(handler(a.requestCloseAllTerminals))
	}))
	keepStopArrows(button)
	button.Children(func() {
		ui.Icon(moreIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Text))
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
			a.tellTerminalsReplaced(killed)
		},
	})
}

// terminalDockGap sets the dock apart from the page beside it.
func (a *app) terminalDockGap() s.Attr {
	trackUI()
	gap := islandRegionGap()
	if a.term.panelMaximized {
		gap = 0
	}
	switch a.terminalDock() {
	case terminalDockLeft:
		return s.Padding(0, gap, 0, 0)
	case terminalDockRight:
		return s.Padding(0, 0, 0, gap)
	case terminalDockTop:
		return s.Padding(0, 0, gap, 0)
	}
	return s.Padding(gap, 0, 0, 0)
}

// terminalPaneView is the dock.
func (a *app) terminalPaneView() { a.terminalPane(false) }

// terminalPane keeps page-wide actions separate from each shell's island.
// Every card owns its title, drag handle, search, rename and immediate-close
// buttons. The page has no edge to move to, nothing to hide and no size to
// change, so it has only the one action on all shells.
func (a *app) terminalPane(page bool) {
	ui.Watch(func() string {
		trackUI()
		all := fmt.Sprintf("%t%t:%s,%v,%d,%v:", a.settings.TerminalCopyOnSelect, a.settings.TerminalRightClickPaste,
			a.settings.TerminalFont, a.settings.TerminalFontSize, a.settings.TerminalFontWeight, a.settings.TerminalLineHeight)
		if !a.settings.TerminalFollowTheme {
			return all
		}
		return all + "follow:" + themeSignature(a.settings)
	}, func(string, string) {
		for i := range a.term.sessions {
			a.applyTerminalScheme(&a.term.sessions[i])
		}
	})
	pane := ui.Column().Style(s.Grow(1), s.Gap(0), s.MinWidth(0), s.MinHeight(0)).Label(tr("Terminal pane")).
		Ref(&a.terminalDockHandle)
	if !page {
		pane.Style(s.Dynamic(a.terminalDockGap))
	}
	pane.Children(func() {
		toolbar := terminalIslandCard(ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(4, 8))).Label(tr("Terminal actions"))
		size := toolbar.Size()
		toolbar.Children(func() {
			a.terminalTabsView()
			if page {
				a.terminalsCardButton(size)
				if tools := a.term.pageTools; tools != nil {
					// In a narrow bar the tabs need the room.
					ui.Show(func() bool { width := size.Get().Width; return width <= 0 || width >= terminalsCardButtonW }, tools)
				}
				// Beside an open card only the button that folds them is left.
				ui.Show(live(func() bool { return a.cardOf == nil || !a.cardOf().open }), func() {
					flatIconButton("Kill all terminals", "Kill all terminals", trashIcon, 15, 5, nil, a.requestKillAllTerminals)
				}, a.terminalsFoldButton)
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
			a.terminalMoreButton()
			// Hide never closes a terminal: all processes and their scrollback
			// stay in app state for the next time the pane opens. It is in the
			// corner, where a panel is put away.
			flatIconButton("Hide terminal", "Keep terminal processes running", chevronDownIcon, 15, 5, nil, a.hideTerminalView)
		})
		a.terminalSessionsView()
	})
}

// terminalTabsView is the strip of tabs, as wide as their names, with the button
// for another right after the last. Group names are independent; defaults use
// the selected shell.
func (a *app) terminalTabsView() {
	row := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(3)).Label(tr("Terminal tabs"))
	row.Children(func() {
		tabs := map[uint64]ui.Element{}
		strip := tabScrollerOn(&a.term.tabs, func(t *ui.Theme) s.Color { return t.Resolve(s.Palette.Background) }).
			Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.For(live(a.terminalGroups), func(group uint64) uint64 { return group }, func(group uint64) {
				if tab := a.terminalTabView(group); tab.Valid() {
					tabs[group] = tab
				}
			})
		})
		followChosenTab(strip, a.term.tabs, func() (uint64, int, ui.Element) {
			group := a.activeTerminalGroup()
			return group, slices.Index(a.terminalGroups(), group), tabs[group]
		})
		over := ui.NewSignal(false)
		flatIconButton("New terminal tab", "Open an independent terminal in a new tab", plusIcon, 15, 5, nil, a.newTerminalTab).
			Tooltip(a.keyedTooltip("Open an independent terminal in a new tab", "global/terminal-new")).
			Style(s.NoShrink(true), dropFace(over)).
			OnDragOver(safeEvent2(func(_ terminalTabDrag, in bool) { over.Set(in) })).
			OnDrop(safeEvent2(func(dragged terminalTabDrag, _ ui.Point) {
				over.Set(false)
				a.moveTerminalToNewTab(dragged.id)
				redraw()
			}))
		a.startAgentButton()
	})
}

// dropFace shows that what is dragged over an element can be dropped there.
func dropFace(over *ui.Signal[bool]) s.Attr {
	return s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Background(s.Palette.Accent.Alpha(0.25))
		}
		return s.Attr{}
	})
}

const (
	terminalTabMaxWidth float32 = 240
	// terminalTabMinWidth leaves the start of a tab's name. More tabs scroll.
	terminalTabMinWidth float32 = 96
)

func (a *app) terminalTabView(group uint64) ui.Element {
	if a.terminalGroupSession(group) == nil {
		return ui.Element{}
	}
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	closeGroup := func() { a.requestCloseTerminalGroup(group) }
	over, hovered := ui.NewSignal(false), ui.NewSignal(false)
	// A tab goes to another's place, and a pane into the tab it is dropped on.
	tab := ui.Row().Style(s.MinWidth(terminalTabMinWidth), s.MaxWidth(terminalTabMaxWidth), s.Overflow(s.Clip), s.Align(s.Center), s.Padding(1, 2), radius,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if group == a.activeTerminalGroup() {
				return s.Background(s.Palette.SurfaceHover)
			}
			return s.Attr{}
		}), dropFace(over)).
		OnDragOver(safeEvent2(func(dragged terminalGroupDrag, in bool) { over.Set(in && dragged.group != group) })).
		OnDrop(safeEvent2(func(dragged terminalGroupDrag, _ ui.Point) {
			over.Set(false)
			a.moveTerminalGroup(dragged.group, group)
			redraw()
		})).
		OnDragOver(safeEvent2(func(dragged terminalTabDrag, in bool) {
			_, session := a.terminalSessionByID(dragged.id)
			over.Set(in && session != nil && session.groupID != group)
		})).
		OnDrop(safeEvent2(func(dragged terminalTabDrag, _ ui.Point) {
			over.Set(false)
			a.moveTerminalToTab(dragged.id, group)
			redraw()
		}))
	tab.OnHover(safeEvent(func(in bool) { hovered.Set(in) }))
	tab.Children(func() {
		// It fills a tab wider than a short name, so the close button is at the end.
		button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Padding(3, 4, 3, 6), radius).
			Label(fmt.Sprintf("%s %d", tr("Terminal tab"), group)).Tooltip(live(func() string {
			if session := a.terminalGroupSession(group); session != nil {
				return a.terminalPaneDetail(session)
			}
			return ""
		})).
			OnClick(handler(func() { a.selectTerminalGroup(group) }))
		button.PopoverMenu(safeEvent(func(m *ui.Menu) { a.terminalGroupMenu(m, group) }))
		button.Drag(terminalGroupDrag{group: group})
		runOnDoubleClick(button, func() { a.openTerminalGroupRename(group) })
		button.Children(func() {
			a.terminalKindIcon(func() *terminalSessionState { return a.terminalGroupSession(group) })
			ui.Text(live(func() string {
				if session := a.terminalGroupSession(group); session != nil {
					return a.terminalTabName(group, session)
				}
				return ""
			})).Style(s.SingleLine(true), s.MinWidth(0))
			ui.Text(live(func() string {
				// What a program calls itself tells the tabs apart; the folder
				// is in the pane's header.
				if session := a.terminalGroupSession(group); session != nil {
					return a.terminalTabDetail(group, session)
				}
				return ""
			})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
			agentDot(func() agentMark {
				return a.terminalMark(func(session *terminalSessionState) bool { return session.groupID == group })
			})
			ui.Show(liveBool(func() bool { return a.terminalGroupSize(group) > 1 }), func() {
				pillBadge(live(func() string { return fmt.Sprintf("%d", a.terminalGroupSize(group)) }))
			})
		})
		closer := tabIconButton(fmt.Sprintf("%s %d", tr("Close terminal tab"), group), "Close terminal tab", closeIcon, 12, nil, func() { a.askCloseTerminalGroup(group) }).
			Style(s.Dynamic(func() s.Attr {
				trackUI()
				if hovered.Get() || group == a.activeTerminalGroup() {
					return s.Attr{}
				}
				return s.Opacity(0)
			}))
		onMiddleClick(nil, closeGroup, tab, button, closer)
	})
	return tab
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

// terminalSessionView builds one shell's card. The one in front of a split has
// an outline.
func (a *app) terminalSessionView(id uint64) {
	card := terminalIslandCard(ui.Column().Style(s.Grow(1), s.Gap(6), s.Padding(6, 10), s.MinWidth(0), s.MinHeight(0))).
		Label(live(func() string {
			if _, session := a.terminalSessionByID(id); session != nil {
				return terminalSessionLabel(session)
			}
			return ""
		}))
	card.Style(s.Dynamic(func() s.Attr {
		trackUI()
		if a.terminalFramed(id) {
			return s.BorderColor(s.Palette.Accent)
		}
		return s.Attr{}
	}))
	drop, size := a.takeTerminalDrops(card, id), card.Size()
	card.Children(func() {
		a.terminalSessionHeader(id, func() bool { return size.Get().Width >= paneRoomyWidth || size.Get().Width == 0 })
		a.terminalSearchView(id)
		a.terminalSessionContent(id)
		terminalDropView(drop)
	})
}

// terminalFramed says whether a shell's card has the outline of the one in
// front of a split.
func (a *app) terminalFramed(id uint64) bool {
	active := a.activeTerminal()
	return active != nil && active.id == id && a.terminalGroupSize(active.groupID) > 1
}

func (a *app) terminalSessionMenu(m *ui.Menu, id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return
	}
	item := func(label, key string, icon *ui.SVG, run func()) {
		entry := m.Item(tr(label)).Icon(headerMenuIcon(icon)).OnClick(handler(run))
		if key != "" && len(a.keysOf(key)) > 0 {
			entry.Trailing(a.keyText(key, ""))
		}
	}
	item("Rename terminal", "", editIcon, func() { a.openTerminalRename(id) })
	item("Split terminal right", "global/terminal-split-right", splitIcon, func() { a.splitTerminalPane(id, false) })
	item("Split terminal below", "global/terminal-split-below", splitBelowIcon, func() { a.splitTerminalPane(id, true) })
	if a.terminalGroupSize(session.groupID) > 1 {
		if a.zoomedTerminal() == id {
			item("Restore terminal size", "global/terminal-zoom", shrinkIcon, func() { a.toggleTerminalZoom(id) })
		} else {
			item("Maximize terminal", "global/terminal-zoom", expandIcon, func() { a.toggleTerminalZoom(id) })
		}
		item("Move to a new tab", "", plusIcon, func() { a.moveTerminalToNewTab(id) })
	}
	m.Separator()
	item("Close terminal", "global/terminal-close", closeIcon, func() { a.requestCloseTerminalByID(id) })
}

// terminalSessionContent is the shell itself, or what stands in for it while
// it starts or after it failed to.
func (a *app) terminalSessionContent(id uint64) {
	ui.DynamicOn(func() terminalEnding {
		trackUI()
		if _, session := a.terminalSessionByID(id); session != nil && session.ended != "" {
			return terminalEnding{session.ended, session.loading, session.remote}
		}
		return terminalEnding{}
	}, func(shown terminalEnding) {
		if shown.reason != "" {
			a.terminalEndedBar(id, shown)
		}
	})
	type content struct {
		err     string
		loading bool
		pane    *terminal.Terminal
	}
	ui.DynamicOn(func() content {
		trackUI()
		if _, session := a.terminalSessionByID(id); session != nil {
			return content{session.err, session.loading && session.pane == nil, session.pane}
		}
		return content{}
	}, func(shown content) {
		switch {
		case shown.err != "":
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(shown.err).Style(s.TextColor(s.Palette.Danger))
				navButton(tr("Try again")).OnClick(handler(func() { a.restartTerminal(id) }))
			})
		case shown.loading:
			// It holds the keyboard for the shell: the terminal's keys work, and
			// Ctrl+W does not go to the window and close the repository's tab.
			wait := ui.Column().Style(s.Grow(1)).Focusable().TabStop(false)
			if index, session := a.terminalSessionByID(id); session != nil && index == a.term.active && !session.searchOpen && !a.dialogOpen(false, true) {
				wait.AutoFocus()
			}
			wait.Children(func() { loadingPane("Starting the shell", "Starting the shell…") })
		case shown.pane != nil:
			box := ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), a.terminalGround(),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }), s.Overflow(s.Clip)).ObserveInput(safeEvent(func(ev ui.InputEvent) {
				if ev.Kind != ui.InputPointerDown && ev.Kind != ui.InputKeyDown {
					return
				}
				if index, _ := a.terminalSessionByID(id); index >= 0 && index != a.term.active {
					a.term.active = index
					redraw()
				}
			}))
			box.Children(func() {
				a.mountTerminal(id, shown.pane)
				a.terminalVeil(id)
				a.copyModeBar(id)
				a.prefixBadge(id)
			})
		}
	})
}

// terminalEnding is what the bar over a shell that stopped shows.
type terminalEnding struct {
	reason     string
	restarting bool
	remote     bool
}

// terminalEndedBar says why a shell stopped, over the output it left, and
// offers another in its place.
func (a *app) terminalEndedBar(id uint64, shown terminalEnding) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 8)).Children(func() {
		ui.Text(shown.reason).Style(s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
		label := tr("Restart")
		switch {
		case shown.restarting:
			label = tr("Starting the shell…")
		case shown.remote:
			label = tr("Reconnect")
		}
		navButton(label).Disabled(shown.restarting).OnClick(handler(func() { a.restartTerminal(id) }))
	})
}

// restartTerminal starts a shell in the place of one that ended or failed.
func (a *app) restartTerminal(id uint64) {
	if index, _ := a.terminalSessionByID(id); index >= 0 {
		a.term.active = index
		a.startTerminalAt(index)
	}
}

// sendToTerminal types input into the shell, or into the one that will take its
// place if it is not up yet or has ended.
func (a *app) sendToTerminal(session *terminalSessionState, input string) {
	if session.pane != nil && session.ended == "" {
		session.typed = true
		session.pane.Send([]byte(input))
		return
	}
	session.pendingInput = input
	if session.ended != "" {
		a.restartTerminal(session.id)
	}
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
		var view ui.Element
		a.terminalMenuArea(window, ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))).Children(func() {
			view = terminal.View(pane).Style(s.Grow(1))
		})
		// A find bar opening above the shell owns the initial focus; giving
		// the terminal AutoFocus in that same frame would steal it back.
		if index, session := a.terminalSessionByID(id); session != nil && (index == a.term.active || id == a.term.peeked) && !session.searchOpen {
			view.AutoFocus()
		}
		a.addPane(&paneEntry{id: fmt.Sprintf("terminal-%d", id), framed: func() bool { return a.terminalFramed(id) }}, view, true)
		ui.OnCleanup(safeEvent0(func() {
			if mount.serial != serial {
				window.Post(safeEvent0(func() { mount.remount() }))
			}
		}))
	})
}

// terminalMenuArea has the terminal's menu drawn as the app's other menus are,
// with the keys and icons of its items. Which kind a window shows is one choice
// for all of it, and the long menus of editors need the system's, so it is made
// while the pointer is on a terminal, and until the menu opened there closes.
func (a *app) terminalMenuArea(window *ui.Context, area ui.Element) ui.Element {
	inside := false
	show := func() {
		if a.term.menuAreas > 0 {
			a.term.menuDrawn = true
			window.SetMenuPresentation(ui.PopoverMenus)
		} else if a.term.menuDrawn && !ui.Untrack(window.PopoverMenuOpen) {
			a.term.menuDrawn = false
			window.SetMenuPresentation(ui.SystemMenus)
		}
	}
	enter := func(in bool) {
		if in == inside {
			return
		}
		if inside = in; in {
			a.term.menuAreas++
		} else {
			a.term.menuAreas--
		}
		show()
	}
	area.OnHover(safeEvent(enter))
	ui.Watch(window.PopoverMenuOpen, func(open, _ bool) {
		if !open {
			show()
		}
	})
	ui.OnCleanup(safeEvent0(func() { enter(false) }))
	return area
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
	a.sendToTerminal(session, line+"\r")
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
		// The line may be meant for the repository's own folder.
		a.newTerminalTabIn("")
	}
	session := a.activeTerminal()
	if session == nil {
		return
	}
	a.sendToTerminal(session, line)
}

// applyTerminalMouse gives the terminal what the settings say of the mouse.
func (a *app) applyTerminalMouse(session *terminalSessionState) {
	if session == nil || session.pane == nil {
		return
	}
	copies, click := terminal.CopyOnSelectNone, terminalRightClickAction(a.terminalRightClickOrDefault())
	if a.settings.TerminalCopyOnSelect {
		copies = terminal.CopyOnSelectClipboard
	}
	session.pane.SetCopyOnSelect(copies)
	session.pane.SetRightClick(click)
}

// terminalPageColor is the background of the terminals in a theme.
func (a *app) terminalPageColor(t *ui.Theme) s.Color {
	if !a.settings.TerminalFollowTheme {
		light, dark := a.terminalThemes()
		if t.Dark {
			return dark.Background
		}
		return light.Background
	}
	if profile, ok := themeProfiles[a.settings.Theme]; ok {
		return profile.terminalTheme().Background
	}
	if i := customThemeIndex(a.settings.CustomThemes, a.settings.Theme); i >= 0 {
		return customTerminalScheme(a.settings.CustomThemes[i].customThemeSetting).Background
	}
	return t.Background
}

// terminalGround is the background under a terminal: that of its scheme, let
// through as the setting says for the picture or effect of the card below. With
// neither of them there is nothing to see through it. The dark scheme on a light
// theme stays as it is: its light text needs the dark below.
func (a *app) terminalGround() s.Attr {
	return restyled(func(t *ui.Theme) s.Attr {
		color := a.terminalPageColor(t)
		if currentPicture.Load() == nil && !backdropShows(t.Dark) || !a.settings.TerminalFollowTheme && !t.Dark {
			return s.Background(color)
		}
		return s.Background(color.Alpha(1 - float32(min(max(a.settings.TerminalTransparency, 0), 1))))
	})
}
