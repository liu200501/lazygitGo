package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The commands that arrange the terminals: `workspace`, `tab` and those of
// `pane` that split, move or close. Tabs and splits are the window's, so these go
// to the open window, over the socket of `notification show`. They change what is
// on show only when asked to with --focus.

// windowCommandWait is how long a new shell may take to start.
const windowCommandWait = 20 * time.Second

var windowCommands = []cliCommand{
	{name: "workspace list", help: "the workspaces and repositories with terminals"},
	{name: "workspace create", values: []string{"cwd", "label"}, flags: []string{"focus", "no-focus"}, help: "make a workspace with one terminal"},
	{name: "workspace get", operands: []string{"workspace_id"}, help: "one of them"},
	{name: "workspace focus", operands: []string{"workspace_id"}, help: "show it"},
	{name: "workspace rename", operands: []string{"workspace_id", "label"}, help: "name it"},
	{name: "workspace close", operands: []string{"workspace_id"}, help: "end its terminals and remove it, without asking"},
	{name: "tab list", values: []string{"workspace"}, help: "the terminal tabs"},
	{name: "tab create", values: []string{"workspace", "cwd", "label"}, flags: []string{"focus", "no-focus"}, help: "open a tab, in the caller's workspace unless told otherwise"},
	{name: "tab get", operands: []string{"tab_id"}, help: "one of them"},
	{name: "tab focus", operands: []string{"tab_id"}, help: "show it"},
	{name: "tab rename", operands: []string{"tab_id", "label"}, help: "name it"},
	{name: "tab close", operands: []string{"tab_id"}, help: "end its terminals, without asking"},
	{name: "pane split", operands: []string{"pane_id"}, optional: true, values: []string{"direction", "ratio", "cwd"}, flags: []string{"current", "focus", "no-focus"}, help: "open a terminal to its right or, with --direction down, below it"},
	{name: "pane layout", operands: []string{"pane_id"}, optional: true, flags: []string{"current"}, help: "the places of the terminals in its tab, in percent"},
	{name: "pane focus", operands: []string{"pane_id"}, optional: true, values: []string{"direction"}, flags: []string{"current"}, help: "show it, or the one beside it"},
	{name: "pane resize", operands: []string{"pane_id"}, optional: true, values: []string{"direction", "amount"}, flags: []string{"current"}, help: "move its divider, by 5 percent or the amount given"},
	{name: "pane swap", operands: []string{"pane_id"}, optional: true, values: []string{"direction", "target-pane"}, flags: []string{"current"}, help: "change places with the one beside it, or another of its tab"},
	{name: "pane move", operands: []string{"pane_id"}, values: []string{"tab", "split", "target-pane"}, flags: []string{"new-tab"}, help: "move it to another tab of its workspace, or to one of its own"},
	{name: "pane zoom", operands: []string{"pane_id"}, optional: true, flags: []string{"current", "toggle", "on", "off"}, help: "give it its whole tab"},
	{name: "pane rename", operands: []string{"pane_id", "label"}, help: "name it; an empty name takes it away"},
	{name: "pane close", operands: []string{"pane_id"}, help: "end it, without asking"},
	{name: "agent focus", operands: []string{"target"}, help: "show its terminal"},
}

func isWindowCommand(name string) bool {
	return slices.ContainsFunc(windowCommands, func(command cliCommand) bool { return command.name == name })
}

// windowCommand is a command on its way to the window.
type windowCommand struct {
	Name     string              `json:"name"`
	Operands []string            `json:"operands,omitempty"`
	Values   map[string][]string `json:"values,omitempty"`
	Flags    map[string]bool     `json:"flags,omitempty"`
	// Pane is the terminal it is about, or was given in, and Root the
	// repository or workspace of that.
	Pane string `json:"pane,omitempty"`
	Root string `json:"root,omitempty"`
}

type windowAnswer struct {
	Result  any    `json:"result,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// window has the open window carry a command out.
func (c terminalCLI) window(name string, args cliArgs) (any, error) {
	if _, err := windowOptionsOf(args); err != nil {
		return nil, errCLIUsage{err}
	}
	if args.flags["focus"] && args.flags["no-focus"] || args.flags["on"] && args.flags["off"] {
		return nil, errCLIUsage{errors.New("the options exclude each other")}
	}
	ask := windowCommand{Name: name, Operands: args.operands, Values: args.values, Flags: args.flags}
	if folder, given := args.last("cwd"); given {
		path, err := filepath.Abs(expandHome(folder))
		if err == nil {
			var info os.FileInfo
			if info, err = os.Stat(path); err == nil && !info.IsDir() {
				err = errors.New("not a folder")
			}
		}
		if err != nil {
			return nil, cliFail("invalid_cwd", "%s: %s", folder, err.Error())
		}
		ask.Values["cwd"] = []string{path}
	}
	group, _, _ := strings.Cut(name, " ")
	caller := os.Getenv(termhost.PaneVariable)
	switch {
	case name == "agent focus":
		pane, err := c.agent(args.operands[0])
		if err != nil {
			return nil, err
		}
		ask.Name, ask.Pane, ask.Root = "pane focus", pane.info.ID, pane.info.Root
	case group == "pane":
		if ask.Pane = caller; len(args.operands) > 0 {
			ask.Pane = args.operands[0]
		}
		if ask.Pane == "" {
			return nil, cliFail("pane_not_found", "no pane is given, and this is not a background terminal of lazygitGo")
		}
		pane, err := c.pane(ask.Pane)
		if err != nil {
			return nil, err
		}
		ask.Root = pane.info.Root
	case caller != "":
		if pane, err := c.pane(caller); err == nil {
			ask.Pane, ask.Root = caller, pane.info.Root
		}
	}
	conn, err := net.DialTimeout("unix", noticeCommandSocket(c.data), noticeCommandWait)
	if err != nil {
		return nil, cliFail("no_foreground_client", "lazygitGo has no open window, which this command needs")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(windowCommandWait + noticeCommandWait))
	var answer windowAnswer
	if err = json.NewEncoder(conn).Encode(noticeCommand{Do: &ask}); err == nil {
		err = json.NewDecoder(conn).Decode(&answer)
	}
	switch {
	case err != nil:
		return nil, cliFail("server_unavailable", "the window did not answer: %s", err.Error())
	case answer.Code != "":
		return nil, cliFail(answer.Code, "%s", answer.Message)
	}
	return answer.Result, nil
}

// windowOptions are the options of these commands that have few values.
type windowOptions struct {
	way     splitDirection
	pointed bool
	// percent is what the first of two terminals gets, and amount what a
	// divider moves by.
	percent, amount float32
}

func windowOptionsOf(args cliArgs) (o windowOptions, err error) {
	o.percent, o.amount = 50, splitResizeStep
	if way, given := args.last("direction"); given {
		o.pointed = true
		at := slices.Index([]string{"left", "right", "up", "down"}, way)
		if at < 0 {
			return o, fmt.Errorf("invalid direction: %s (expected left, right, up or down)", way)
		}
		o.way = splitDirection(at)
	}
	for option, into := range map[string]*float32{"ratio": &o.percent, "amount": &o.amount} {
		if text, given := args.last(option); given {
			share, err := strconv.ParseFloat(text, 32)
			if err != nil || share <= 0 || share >= 1 {
				return o, fmt.Errorf("invalid value for --%s: %s (expected a share between 0 and 1)", option, text)
			}
			*into = float32(share * 100)
		}
	}
	if o.percent < 10 || o.percent > 90 {
		o.percent = min(max(o.percent, 10), 90)
	}
	_, err = args.choice("split", "right", "down")
	return o, err
}

// onMain runs fn where the window's state may be used, and waits for it.
func (s *shell) onMain(fn func()) bool {
	ran := make(chan struct{})
	s.postMain(func() { defer close(ran); fn() })
	select {
	case <-ran:
		return true
	case <-time.After(noticeCommandWait):
		return false
	}
}

// answerWindowCommand carries a command out and waits for the shell it starts.
func (s *shell) answerWindowCommand(ask windowCommand) windowAnswer {
	var result func() (any, error)
	var told any
	var err error
	if !s.onMain(func() {
		if result, err = s.runWindowCommand(ask); err == nil {
			told, err = result()
		}
		s.syncTerminals()
		s.invalidate()
	}) {
		return windowAnswer{Code: "busy", Message: "the window is busy"}
	}
	for end := time.Now().Add(windowCommandWait); err == nil && told == nil; {
		if time.Now().After(end) {
			err = cliFail("timeout", "the terminal did not start in time")
			break
		}
		time.Sleep(30 * time.Millisecond)
		if !s.onMain(func() { told, err = result() }) {
			return windowAnswer{Code: "busy", Message: "the window is busy"}
		}
	}
	if err != nil {
		failure := &cliFailure{"internal_error", err.Error()}
		_ = errors.As(err, &failure)
		return windowAnswer{Code: failure.code, Message: failure.message}
	}
	return windowAnswer{Result: told}
}

type cliWorkspaceInfo struct {
	Workspace string `json:"workspace_id"`
	Label     string `json:"label"`
	Folder    string `json:"cwd,omitempty"`
	Focused   bool   `json:"focused"`
	Panes     int    `json:"pane_count"`
	// Repository says that it is one, not a workspace the user made.
	Repository bool `json:"repository"`
}

type cliTabInfo struct {
	Tab       string   `json:"tab_id"`
	Workspace string   `json:"workspace_id"`
	Label     string   `json:"label"`
	Focused   bool     `json:"focused"`
	Panes     []string `json:"panes"`
}

type cliPlaceInfo struct {
	Pane      string `json:"pane_id"`
	Tab       string `json:"tab_id"`
	Workspace string `json:"workspace_id"`
	Label     string `json:"label,omitempty"`
	Folder    string `json:"cwd,omitempty"`
	Focused   bool   `json:"focused"`
}

const tabIDSeparator = "#t"

func tabID(root string, group uint64) string {
	return fmt.Sprintf("%s%s%d", root, tabIDSeparator, group)
}

func (s *shell) tellWorkspace(entry terminalsEntry) cliWorkspaceInfo {
	return cliWorkspaceInfo{Workspace: entry.key, Label: entry.name, Folder: entry.path + entry.dir, Focused: s.activeTab().isTerminals() && s.terminals.shownKey() == entry.key,
		Panes: entry.count, Repository: !entry.free}
}

// inFront says a page's terminals are what the user sees.
func (s *shell) inFront(page *tab) bool { return page == s.activeTab() || page.app.term.onPage }

func (s *shell) tellTab(page *tab, group uint64) cliTabInfo {
	a := page.app
	info := cliTabInfo{Tab: tabID(page.terminalsKey(), group), Workspace: page.terminalsKey(), Panes: []string{},
		Focused: s.inFront(page) && a.activeTerminalGroup() == group, Label: a.terminalGroupLabel(group, a.terminalGroupSession(group))}
	for i := range a.term.sessions {
		if session := &a.term.sessions[i]; session.groupID == group && session.keptRef.ID != "" {
			info.Panes = append(info.Panes, session.keptRef.ID)
		}
	}
	return info
}

func (s *shell) tellPlace(page *tab, session *terminalSessionState) cliPlaceInfo {
	active := page.app.activeTerminal()
	return cliPlaceInfo{Pane: session.keptRef.ID, Tab: tabID(page.terminalsKey(), session.groupID), Workspace: page.terminalsKey(), Label: session.name,
		Folder: shellFolder(session), Focused: s.inFront(page) && active != nil && active.id == session.id}
}

// loadTerminals is the page with the terminals of a root. It connects to those of
// one that is not open. It is nil when there are none.
func (s *shell) loadTerminals(root string) *tab {
	if page := s.terminalsPageOf(root); page != nil {
		return page
	}
	if isFreeRoot(root) {
		s.terminals.allSpaces()
		return s.spaceTab(root)
	}
	return s.holdTerminals(root)
}

func (s *shell) paneByID(id, root string) (*tab, *terminalSessionState) {
	find := func(page *tab) *terminalSessionState {
		for i := range page.app.term.sessions {
			if page.app.term.sessions[i].keptRef.ID == id && id != "" {
				return &page.app.term.sessions[i]
			}
		}
		return nil
	}
	for _, page := range append(s.terminalPages(), s.terminals.spaceTabs()...) {
		if page != nil && page.app != nil {
			if session := find(page); session != nil {
				return page, session
			}
		}
	}
	if root != "" {
		if page := s.loadTerminals(root); page != nil {
			return page, find(page)
		}
	}
	return nil, nil
}

func (s *shell) workspaceEntry(id string) (terminalsEntry, error) {
	for _, entry := range s.terminals.entries() {
		if entry.key == id && id != "" {
			return entry, nil
		}
	}
	return terminalsEntry{}, cliFail("workspace_not_found", "workspace %s not found", id)
}

func (s *shell) tabByID(id string) (*tab, uint64, error) {
	missing := cliFail("tab_not_found", "tab %s not found", id)
	at := strings.LastIndex(id, tabIDSeparator)
	if at < 0 {
		return nil, 0, missing
	}
	group, err := strconv.ParseUint(id[at+len(tabIDSeparator):], 10, 64)
	if err != nil {
		return nil, 0, missing
	}
	if _, err := s.workspaceEntry(id[:at]); err != nil {
		return nil, 0, missing
	}
	page := s.loadTerminals(id[:at])
	if page == nil || page.app.terminalGroupSize(group) == 0 {
		return nil, 0, missing
	}
	return page, group, nil
}

// focusTerminal shows a terminal, on the page where it is.
func (s *shell) focusTerminal(page *tab, id uint64) {
	s.goToTerminal(fmt.Sprintf("%d:%d", page.id, id))
}

func done(value any) func() (any, error) { return func() (any, error) { return value, nil } }

// opened waits for a shell that was just started, and shows it if asked.
func (s *shell) opened(page *tab, id uint64, focus bool, tell func(cliPlaceInfo) any) func() (any, error) {
	return func() (any, error) {
		_, session := page.app.terminalSessionByID(id)
		switch {
		case session == nil:
			return nil, cliFail("terminal_ended", "the terminal ended at once")
		case session.err != "" || session.ended != "":
			return nil, cliFail("terminal_not_started", "%s", session.err+session.ended)
		case session.pane == nil:
			return nil, nil
		case session.keptRef.ID == "":
			return nil, cliFail("terminal_not_kept", "the terminal does not run in the background")
		}
		if focus {
			s.focusTerminal(page, id)
		}
		return tell(s.tellPlace(page, session)), nil
	}
}

func (s *shell) canOpen(page *tab) error {
	switch {
	case page.app.terminalSessionCount() >= terminalSessionLimit:
		return cliFail("terminal_limit", "a workspace holds up to %d terminals", terminalSessionLimit)
	case !page.app.keepsTerminals():
		return cliFail("terminal_not_kept", "\"Keep terminals running in the background\" is off in the settings")
	}
	return nil
}

func (s *shell) runWindowCommand(ask windowCommand) (func() (any, error), error) {
	args := cliArgs{operands: ask.Operands, values: ask.Values, flags: ask.Flags}
	options, err := windowOptionsOf(args)
	if err != nil {
		return nil, cliFail("invalid_params", "%s", err.Error())
	}
	first := func() string {
		if len(ask.Operands) > 0 {
			return ask.Operands[0]
		}
		return ""
	}
	group, _, _ := strings.Cut(ask.Name, " ")
	switch group {
	case "workspace":
		return s.runWorkspaceCommand(ask, args, first())
	case "tab":
		return s.runTabCommand(ask, args, first())
	}
	page, session := s.paneByID(ask.Pane, ask.Root)
	if session == nil {
		return nil, cliFail("pane_not_found", "pane %s not found", ask.Pane)
	}
	return s.runPaneCommand(ask, args, options, page, session)
}

func (s *shell) runWorkspaceCommand(ask windowCommand, args cliArgs, id string) (func() (any, error), error) {
	switch ask.Name {
	case "workspace list":
		told := []cliWorkspaceInfo{}
		for _, entry := range s.terminals.entries() {
			told = append(told, s.tellWorkspace(entry))
		}
		return done(map[string]any{"type": "workspace_list", "workspaces": told}), nil
	case "workspace create":
		folder, _ := args.last("cwd")
		label, _ := args.last("label")
		space := s.addTerminalSpace(folder, normalizedTerminalName(label))
		page := s.spaceTab(space.Root)
		if err := s.canOpen(page); err != nil {
			s.closeSpace(space.Root)
			return nil, err
		}
		return s.opened(page, page.app.addTerminalTab(folder), args.flags["focus"], func(pane cliPlaceInfo) any {
			return map[string]any{"type": "workspace_created", "workspace": s.tellWorkspace(s.terminals.entry(space.Root)),
				"tab": s.tellTab(page, page.app.terminalGroups()[0]), "root_pane": pane}
		}), nil
	}
	entry, err := s.workspaceEntry(id)
	if err != nil {
		return nil, err
	}
	switch ask.Name {
	case "workspace focus":
		s.showTerminals()
		s.terminals.selected = entry.key
		s.syncTerminals()
		s.startSpaceTerminal()
	case "workspace rename", "workspace close":
		space := s.terminals.space(entry.key)
		if space == nil {
			return nil, cliFail("workspace_is_repository", "%s is a repository, which keeps its name and is closed by closing its tabs", id)
		}
		if ask.Name == "workspace close" {
			if space.first() {
				return nil, cliFail("workspace_is_first", "the first workspace stays")
			}
			s.spaceTab(space.Root)
			selected := s.terminals.selected
			s.closeSpace(space.Root)
			if selected != space.Root {
				s.terminals.selected = selected
			}
			return done(map[string]any{"type": "ok"}), nil
		}
		space.Name = normalizedTerminalName(ask.Operands[1])
		s.terminals.saveSpaces()
	}
	return done(map[string]any{"type": "workspace_info", "workspace": s.tellWorkspace(s.terminals.entry(entry.key))}), nil
}

func (s *shell) runTabCommand(ask windowCommand, args cliArgs, id string) (func() (any, error), error) {
	root, given := args.last("workspace")
	if !given {
		root = ask.Root
	}
	switch ask.Name {
	case "tab list":
		told := []cliTabInfo{}
		if given {
			if _, err := s.workspaceEntry(root); err != nil {
				return nil, err
			}
		}
		for _, entry := range s.terminals.entries() {
			if given && entry.key != root || entry.count == 0 {
				continue
			}
			if page := s.loadTerminals(entry.key); page != nil {
				for _, group := range page.app.terminalGroups() {
					told = append(told, s.tellTab(page, group))
				}
			}
		}
		return done(map[string]any{"type": "tab_list", "tabs": told}), nil
	case "tab create":
		if root == "" {
			root = s.terminals.shownKey()
		}
		if _, err := s.workspaceEntry(root); err != nil {
			return nil, err
		}
		page := s.loadTerminals(root)
		if page == nil {
			return nil, cliFail("workspace_not_found", "workspace %s has no terminals", root)
		}
		if err := s.canOpen(page); err != nil {
			return nil, err
		}
		folder, _ := args.last("cwd")
		opened := page.app.addTerminalTab(folder)
		_, session := page.app.terminalSessionByID(opened)
		group := session.groupID
		if label, _ := args.last("label"); normalizedTerminalName(label) != "" {
			page.app.nameTerminalGroup(group, normalizedTerminalName(label))
		}
		return s.opened(page, opened, args.flags["focus"], func(pane cliPlaceInfo) any {
			return map[string]any{"type": "tab_created", "tab": s.tellTab(page, group), "root_pane": pane}
		}), nil
	}
	page, group, err := s.tabByID(id)
	if err != nil {
		return nil, err
	}
	a := page.app
	switch ask.Name {
	case "tab focus":
		front := a.terminalGroupSession(group)
		if chosen := a.term.activeSessions[group]; chosen != 0 {
			if _, session := a.terminalSessionByID(chosen); session != nil {
				front = session
			}
		}
		s.focusTerminal(page, front.id)
	case "tab rename":
		a.nameTerminalGroup(group, normalizedTerminalName(ask.Operands[1]))
	case "tab close":
		for i := len(a.term.sessions) - 1; i >= 0; i-- {
			if i < len(a.term.sessions) && a.term.sessions[i].groupID == group {
				a.closeTerminalAt(i)
			}
		}
		return done(map[string]any{"type": "ok"}), nil
	}
	return done(map[string]any{"type": "tab_info", "tab": s.tellTab(page, group)}), nil
}

func (s *shell) runPaneCommand(ask windowCommand, args cliArgs, options windowOptions, page *tab, session *terminalSessionState) (func() (any, error), error) {
	a, id, group := page.app, session.id, session.groupID
	a.storeTerminalLayout()
	layout := a.term.layouts[group]
	beside := func() (uint64, error) {
		if other := layout.beside(id, options.way); other != 0 {
			return other, nil
		}
		return 0, cliFail("pane_not_found", "there is no pane in that direction")
	}
	target := func() (uint64, error) {
		name, given := args.last("target-pane")
		if !given {
			return 0, nil
		}
		for i := range a.term.sessions {
			if a.term.sessions[i].keptRef.ID == name {
				return a.term.sessions[i].id, nil
			}
		}
		return 0, cliFail("pane_not_found", "pane %s not found in the workspace", name)
	}
	switch ask.Name {
	case "pane split":
		if err := s.canOpen(page); err != nil {
			return nil, err
		}
		folder, given := args.last("cwd")
		if !given {
			folder = a.nextShellFolder(session)
		}
		if options.pointed && options.way != splitRight && options.way != splitDown {
			return nil, cliFail("invalid_params", "a pane is split right or down")
		}
		opened := a.openSplit(id, options.pointed && options.way == splitDown, folder, options.percent, false)
		if opened == 0 {
			return nil, cliFail("pane_not_found", "pane %s has no place to split", ask.Pane)
		}
		return s.opened(page, opened, args.flags["focus"], func(pane cliPlaceInfo) any {
			return map[string]any{"type": "pane_split", "pane": pane}
		}), nil
	case "pane layout":
		panes := []map[string]any{}
		for _, rect := range layout.rects(0, 0, 100, 100) {
			if _, other := a.terminalSessionByID(rect.leaf.sessionID); other != nil {
				info := s.tellPlace(page, other)
				panes = append(panes, map[string]any{"pane_id": info.Pane, "focused": info.Focused, "rect": map[string]float32{
					"x": rect.left, "y": rect.top, "width": rect.right - rect.left, "height": rect.bottom - rect.top}})
			}
		}
		return done(map[string]any{"type": "pane_layout", "layout": map[string]any{"workspace_id": page.terminalsKey(), "tab_id": tabID(page.terminalsKey(), group),
			"zoomed": a.zoomedTerminal() != 0 && a.activeTerminalGroup() == group, "panes": panes}}), nil
	case "pane focus":
		if options.pointed {
			other, err := beside()
			if err != nil {
				return nil, err
			}
			id = other
		}
		s.focusTerminal(page, id)
	case "pane resize":
		if !options.pointed {
			return nil, cliFail("invalid_params", "--direction is needed")
		}
		if !a.resizePane(id, options.way, options.amount) {
			return nil, cliFail("pane_not_split", "no divider of this pane moves that way")
		}
	case "pane swap":
		other, err := target()
		if err == nil && other == 0 {
			if !options.pointed {
				return nil, cliFail("invalid_params", "--direction or --target-pane is needed")
			}
			other, err = beside()
		}
		if err != nil {
			return nil, err
		}
		if !layout.holds(other) || other == id {
			return nil, cliFail("pane_not_found", "the panes are not in the same tab")
		}
		a.keepingFront(func() { a.moveTerminalPane(id, other, dropSwap) })
	case "pane move":
		where, given := args.last("tab")
		switch {
		case given == args.flags["new-tab"]:
			return nil, cliFail("invalid_params", "one of --tab and --new-tab is needed")
		case given:
			other, to, err := s.tabByID(where)
			if err != nil {
				return nil, err
			}
			if other != page {
				return nil, cliFail("tab_in_other_workspace", "a pane moves within its workspace only")
			}
			next, err := target()
			if err != nil {
				return nil, err
			}
			if next == 0 {
				next = a.terminalGroupSession(to).id
			}
			if _, beside := a.terminalSessionByID(next); beside.groupID != to || next == id {
				return nil, cliFail("pane_not_found", "the target pane is not another one of that tab")
			}
			drop := dropRight
			if way, _ := args.last("split"); way == "down" {
				drop = dropBelow
			}
			a.keepingFront(func() { a.moveTerminalPane(id, next, drop) })
		default:
			a.keepingFront(func() { a.moveTerminalToNewTab(id) })
		}
	case "pane zoom":
		zoomed := a.zoomedTerminal() == id
		if a.terminalGroupSize(group) < 2 {
			return nil, cliFail("pane_not_split", "the pane has its tab for itself")
		}
		if !(args.flags["on"] && zoomed || args.flags["off"] && !zoomed) {
			a.toggleTerminalZoom(id)
		}
	case "pane rename":
		session.name = normalizedTerminalName(ask.Operands[1])
		a.saveKeptTerminals()
	case "pane close":
		index, _ := a.terminalSessionByID(id)
		a.closeTerminalAt(index)
		return done(map[string]any{"type": "ok"}), nil
	}
	_, session = a.terminalSessionByID(id)
	return done(map[string]any{"type": "pane_info", "pane": s.tellPlace(page, session)}), nil
}

// keepingFront does something with the terminals that would bring one to the
// front, and leaves in front what was.
func (a *app) keepingFront(change func()) {
	front := uint64(0)
	if active := a.activeTerminal(); active != nil {
		front = active.id
	}
	change()
	index, session := a.terminalSessionByID(front)
	if session == nil || a.term.active == index {
		return
	}
	a.storeTerminalLayout()
	a.term.active = index
	a.term.layout = a.term.layouts[session.groupID]
	a.storeTerminalLayout()
	a.saveKeptTerminals()
	if a.terminalVisible() {
		a.focusPane(fmt.Sprintf("terminal-%d", front))
	}
}

func (a *app) nameTerminalGroup(group uint64, name string) {
	if a.term.groupNames == nil {
		a.term.groupNames = map[uint64]string{}
	}
	if a.term.groupNames[group] = name; name == "" {
		delete(a.term.groupNames, group)
	}
	a.saveKeptTerminals()
}

// addTerminalTab opens a shell in a tab behind the others, and leaves the one in
// front there.
func (a *app) addTerminalTab(folder string) uint64 {
	a.storeTerminalLayout()
	a.term.nextID++
	a.term.nextGroupID++
	id, group := a.term.nextID, a.term.nextGroupID
	a.term.sessions = append(a.term.sessions, terminalSessionState{id: id, groupID: group, startDir: folder})
	a.setTerminalLayout(group, &terminalLayoutNode{sessionID: id})
	if a.term.activeSessions == nil {
		a.term.activeSessions = map[uint64]uint64{}
	}
	a.term.activeSessions[group] = id
	a.term.layout = a.term.layouts[a.activeTerminalGroup()]
	a.startTerminalAt(len(a.term.sessions) - 1)
	return id
}
