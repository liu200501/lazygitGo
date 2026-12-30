package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// A workspace is a set of terminals that belongs to no repository. The first
// is always there; the others are made and closed by the user. They are kept in
// a file, as their shells may be.

// freeTerminalsRoot stands for the repository of the first workspace's
// terminals, and with more behind it for those of the others. It is not a path, so that a
// repository in the same folder stays apart.
const freeTerminalsRoot = "terminals:free"

// terminalSpace is a workspace. Its tab, outside the strip, is made when its
// terminals are first wanted and then lives as long as the window: the shells
// may run in this process.
type terminalSpace struct {
	Root string `json:"root"`
	Name string `json:"name,omitempty"`
	Dir  string `json:"dir,omitempty"`
	// Color is "#rrggbb", as a tab's.
	Color string `json:"color,omitempty"`
	tab   *tab
}

func isFreeRoot(root string) bool {
	return root == freeTerminalsRoot || strings.HasPrefix(root, freeTerminalsRoot+":")
}

func (space *terminalSpace) first() bool { return space.Root == freeTerminalsRoot }

func (space *terminalSpace) title() string {
	switch {
	case space.Name != "":
		return space.Name
	case space.Dir != "" && !space.first():
		return repoName(space.Dir)
	}
	return tr("Workspace")
}

func terminalSpacesFile(store termhost.Store) string {
	return filepath.Join(store.Dir, "workspaces.json")
}

// allSpaces are the workspaces, the one that is always there first. They are
// read once from each data folder.
func (st *terminalsState) allSpaces() []*terminalSpace {
	if len(st.spaces) == 0 {
		st.spaces = []*terminalSpace{{Root: freeTerminalsRoot}}
	}
	if a := st.shell.activeApp(); a != nil && a.terminalStore().Dir != st.spacesDir && a.terminalStore().Dir != "" {
		st.spacesDir = a.terminalStore().Dir
		st.readOrder(a.terminalStore())
		var saved []*terminalSpace
		if data, err := os.ReadFile(terminalSpacesFile(a.terminalStore())); err == nil {
			if err := json.Unmarshal(data, &saved); err != nil {
				log.Printf("read the terminal workspaces: %v", err)
			}
		}
		for _, space := range saved {
			if space == nil || !isFreeRoot(space.Root) {
				continue
			}
			if known := st.space(space.Root); known != nil {
				known.Name, known.Color = space.Name, space.Color
			} else {
				st.spaces = append(st.spaces, space)
			}
		}
	}
	// Shells whose workspace the file does not have are not left unseen.
	for _, info := range st.running {
		if isFreeRoot(info.Root) && !st.closedSpaces[info.Root] && st.space(info.Root) == nil {
			st.spaces = append(st.spaces, &terminalSpace{Root: info.Root, Dir: info.Dir})
		}
	}
	return st.spaces
}

func (st *terminalsState) space(root string) *terminalSpace {
	for _, space := range st.spaces {
		if space.Root == root {
			return space
		}
	}
	return nil
}

func (st *terminalsState) saveSpaces() {
	a := st.shell.activeApp()
	if a == nil || a.terminalStore().Dir == "" {
		return
	}
	data, err := json.Marshal(st.allSpaces())
	if err == nil {
		err = replaceKeptFile(terminalSpacesFile(a.terminalStore()), data)
	}
	if err != nil {
		log.Printf("save the terminal workspaces: %v", err)
	}
}

// spaceEntry is the workspace's row.
func (st *terminalsState) spaceEntry(space *terminalSpace) terminalsEntry {
	entry := terminalsEntry{key: space.Root, name: space.title(), dir: space.Dir, free: true, tab: space.tab}
	if space.tab != nil {
		entry.count = space.tab.app.terminalSessionCount()
		return entry
	}
	for _, info := range st.running {
		if info.Root == space.Root {
			entry.count++
		}
	}
	return entry
}

// spaceTabs are the tabs of the workspaces in use, which end with the window
// though they are not in the strip.
func (st *terminalsState) spaceTabs() []*tab {
	var tabs []*tab
	for _, space := range st.spaces {
		if space.tab != nil {
			tabs = append(tabs, space.tab)
		}
	}
	return tabs
}

// spaceTab is the workspace's tab, connected to the shells that ran on.
func (s *shell) spaceTab(root string) *tab {
	space := s.terminals.space(root)
	if space == nil {
		return nil
	}
	if space.tab == nil {
		space.tab = s.newTab("")
		a := space.tab.app
		s.pushSettings(a)
		a.snapshot.Root, a.term.free, a.term.freeDir = space.Root, true, space.Dir
		a.renameSpace = func(name string) {
			if space.first() && name == tr("Workspace") {
				// Its own name, which follows the language.
				name = ""
			}
			space.Name = name
			s.terminals.saveSpaces()
		}
		a.restoreKeptTerminals()
	}
	return space.tab
}

// startSpaces brings back the terminals of every workspace as the app starts,
// not only of the one on show: their programs run, and are followed, without a
// visit to each. It takes them one at a time, for the window to go on between. With
// OpenSpaceOnly each waits until it is on show.
func (s *shell) startSpaces() {
	a := s.activeApp()
	if a == nil || a.terminalStore().Dir == "" || s.currentSettings().OpenSpaceOnly {
		return
	}
	var roots []string
	for _, space := range s.terminals.allSpaces() {
		roots = append(roots, space.Root)
	}
	var next func()
	next = func() {
		if len(roots) == 0 {
			s.invalidate()
			return
		}
		root := roots[0]
		roots = roots[1:]
		// One closed meanwhile is gone, and one on show has its tab.
		s.spaceTab(root)
		s.postMain(next)
	}
	s.postMain(next)
}

// startSpaceTerminal opens the first shell of the workspace on show, and says
// whether it did.
func (s *shell) startSpaceTerminal() bool {
	st := &s.terminals
	if !s.activeTab().isTerminals() || !isFreeRoot(st.shownKey()) {
		return false
	}
	s.syncTerminals()
	if st.target != nil && st.target.app.term.free && st.target.app.terminalSessionCount() == 0 {
		st.target.app.ensureTerminalSession()
		redraw()
		return true
	}
	return false
}

// newTerminalSpace makes a workspace in the folder on show and opens a shell.
func (s *shell) newTerminalSpace() {
	st := &s.terminals
	dir := startFolder(*s.currentSettings())
	if dir == "" {
		dir = st.shownFolder()
	}
	st.selected = s.addTerminalSpace(dir, "").Root
	s.startSpaceTerminal()
}

// addTerminalSpace makes a workspace, named after its folder without a name.
func (s *shell) addTerminalSpace(dir, name string) *terminalSpace {
	st := &s.terminals
	base := tr("Workspace")
	if dir != "" {
		base = repoName(dir)
	}
	taken := map[string]bool{}
	for _, entry := range st.entries() {
		taken[entry.name] = true
	}
	if name == "" {
		name = base
	}
	for n := 2; taken[name]; n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	space := &terminalSpace{Root: fmt.Sprintf("%s:%x", freeTerminalsRoot, time.Now().UnixNano()), Name: name, Dir: dir, Color: st.freshColor()}
	st.spaces = append(st.allSpaces(), space)
	st.saveSpaces()
	return space
}

// shownFolder is the folder of the shell on show, or else of its entry, empty
// for the home folder and for one that is not on this computer.
func (st *terminalsState) shownFolder() string {
	entry := st.entry(st.shownKey())
	dir, page := entry.path, entry.tab
	if entry.free {
		dir = entry.dir
	} else if page == nil {
		// A closed repository's shells are on show through their holder.
		page = st.target
	}
	folder := ""
	if page != nil {
		if active := page.app.activeTerminal(); active != nil {
			folder = shellFolder(active)
		}
	}
	if folder != "" {
		dir = folder
	} else if page != nil && page.app.location.IsRemote() {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(dir) == filepath.Clean(home) {
		return ""
	}
	return dir
}

// requestCloseSpace closes a workspace and its shells, and asks first when a
// command runs in them.
func (s *shell) requestCloseSpace(root string) {
	st := &s.terminals
	space := st.space(root)
	if space == nil || space.first() {
		return
	}
	// The question is on the workspace's own panel.
	st.selected = root
	s.syncTerminals()
	if space.tab == nil {
		return
	}
	a := space.tab.app
	use := a.terminalUse(nil)
	if !use.busy() {
		s.request(func() { s.closeSpace(root) })
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Close workspace",
		message:      use.message(),
		detail:       "This exits every terminal shell. Unsaved work in those shells will be lost.",
		confirmLabel: "Close",
		destructive:  true,
		run:          func() { s.request(func() { s.closeSpace(root) }) },
	})
}

func (s *shell) closeSpace(root string) {
	st := &s.terminals
	space := st.space(root)
	if space == nil || space.first() {
		return
	}
	// The entry above takes its place.
	before := freeTerminalsRoot
	for _, entry := range st.entries() {
		if entry.key == root {
			break
		}
		before = entry.key
	}
	if a := space.tab; a != nil {
		if st.target == a {
			a.app.term.onPage = false
			st.target = nil
		}
		for len(a.app.term.sessions) > 0 {
			a.app.closeTerminalAt(0)
		}
		a.app.saveKeptTerminals()
		s.shutdownApp(a.app)
	}
	if st.closedSpaces == nil {
		st.closedSpaces = map[string]bool{}
	}
	st.closedSpaces[root] = true
	st.spaces = slices.DeleteFunc(st.spaces, func(other *terminalSpace) bool { return other == space })
	st.forget(root)
	st.saveSpaces()
	st.selected = before
	s.syncTerminals()
	s.startSpaceTerminal()
	redraw()
}
