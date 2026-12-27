package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The files that say how the terminals are laid out always follow what is on
// screen, also when that was a mistake. So copies of all of them are kept from
// time to time, as herdr does, and Settings brings one back beside what is open.

const (
	terminalBackupEvery = 15 * time.Minute
	terminalBackupLimit = 48
	// unreadableLimit is how many files that could not be read are kept.
	unreadableLimit = 3
)

// terminalBackup is a copy of every layout, and of the workspaces.
type terminalBackup struct {
	Time      time.Time        `json:"time"`
	Spaces    []*terminalSpace `json:"spaces,omitempty"`
	Terminals []keptTerminals  `json:"terminals"`
}

func (b terminalBackup) count() int {
	total := 0
	for _, keep := range b.Terminals {
		total += len(keep.Sessions)
	}
	return total
}

func terminalBackupFolder(store termhost.Store) string { return filepath.Join(store.Dir, "backups") }

// terminalBackupChecked is when a copy was last thought of, by folder.
var terminalBackupChecked = map[string]time.Time{}

// numberedFiles are the files of a folder that are named by a time, oldest first.
func numberedFiles(folder string) []string {
	entries, _ := os.ReadDir(folder)
	var names []string
	for _, entry := range entries {
		if at, ok := strings.CutSuffix(entry.Name(), ".json"); ok {
			if _, err := strconv.ParseInt(at, 10, 64); err == nil {
				names = append(names, entry.Name())
			}
		}
	}
	slices.Sort(names)
	return names
}

func dropOldFiles(folder string, limit int) {
	names := numberedFiles(folder)
	for len(names) > limit {
		_ = os.Remove(filepath.Join(folder, names[0]))
		names = names[1:]
	}
}

// readTerminalLayouts reads every layout there is now.
func readTerminalLayouts(store termhost.Store, now time.Time) terminalBackup {
	all := terminalBackup{Time: now}
	if data, err := os.ReadFile(terminalSpacesFile(store)); err == nil {
		_ = json.Unmarshal(data, &all.Spaces)
	}
	entries, _ := os.ReadDir(store.Dir)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var keep keptTerminals
		data, err := os.ReadFile(filepath.Join(store.Dir, entry.Name()))
		if err == nil && json.Unmarshal(data, &keep) == nil && keep.Root != "" && len(keep.Sessions) > 0 &&
			filepath.Base(keptTerminalsFile(store, keep.Root)) == entry.Name() {
			all.Terminals = append(all.Terminals, keep)
		}
	}
	return all
}

// sameTerminals says that two copies have the same terminals in the same places.
func sameTerminals(a, b terminalBackup) bool {
	plain := func(backup terminalBackup) []byte {
		backup.Time = time.Time{}
		backup.Terminals = slices.Clone(backup.Terminals)
		for i := range backup.Terminals {
			keep := &backup.Terminals[i]
			keep.Active, keep.Shown, keep.Open, keep.Percent = 0, nil, false, 0
			keep.Sessions = slices.Clone(keep.Sessions)
			for j := range keep.Sessions {
				keep.Sessions[j].Ref = termhost.Ref{}
			}
		}
		text, _ := json.Marshal(backup)
		return text
	}
	return bytes.Equal(plain(a), plain(b))
}

// backUpTerminals keeps a copy of the layouts as they are, if the last one is
// some time old and they have changed since.
func backUpTerminals(store termhost.Store, now time.Time) {
	folder := terminalBackupFolder(store)
	if since := now.Sub(terminalBackupChecked[folder]); since >= 0 && since < terminalBackupEvery {
		return
	}
	names := numberedFiles(folder)
	if len(names) > 0 {
		last, _ := strconv.ParseInt(strings.TrimSuffix(names[len(names)-1], ".json"), 10, 64)
		if since := now.Sub(time.UnixMilli(last)); since >= 0 && since < terminalBackupEvery {
			return
		}
	}
	all := readTerminalLayouts(store, now)
	if all.count() == 0 {
		return
	}
	terminalBackupChecked[folder] = now
	if len(names) > 0 {
		if last, err := readTerminalBackup(filepath.Join(folder, names[len(names)-1])); err == nil && sameTerminals(last, all) {
			return
		}
	}
	data, err := json.Marshal(all)
	if err == nil {
		err = replaceKeptFile(filepath.Join(folder, fmt.Sprintf("%013d.json", now.UnixMilli())), data)
	}
	if err != nil {
		log.Printf("back up the terminals: %v", err)
		return
	}
	dropOldFiles(folder, terminalBackupLimit)
}

func readTerminalBackup(file string) (backup terminalBackup, err error) {
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &backup)
	}
	return backup, err
}

// terminalBackups are the copies there are, the last one first.
func terminalBackups(store termhost.Store) []terminalBackup {
	var all []terminalBackup
	names := numberedFiles(terminalBackupFolder(store))
	slices.Reverse(names)
	for _, name := range names {
		if backup, err := readTerminalBackup(filepath.Join(terminalBackupFolder(store), name)); err == nil && backup.count() > 0 {
			all = append(all, backup)
		}
	}
	return all
}

// setAsideUnreadable copies a layout that cannot be read before it is written over.
func setAsideUnreadable(store termhost.Store, data []byte) {
	folder := filepath.Join(store.Dir, "unreadable")
	if err := replaceKeptFile(filepath.Join(folder, fmt.Sprintf("%013d.json", time.Now().UnixMilli())), data); err != nil {
		log.Printf("keep an unreadable terminals file: %v", err)
	}
	dropOldFiles(folder, unreadableLimit)
}

// missing are the terminals of keep that known does not have, numbered on from
// the given numbers so that they can go beside others.
func (keep keptTerminals) missing(known []keptTerminal, id, group uint64) keptTerminals {
	refs, keys, talks := map[termhost.Ref]bool{}, map[string]bool{}, map[string]bool{}
	for _, session := range known {
		if session.Ref.ID != "" {
			refs[session.Ref] = true
		}
		keys[session.Key] = session.Key != ""
		talks[session.Agent+" "+session.Conversation] = session.Conversation != ""
	}
	added := keptTerminals{Root: keep.Root, Layouts: map[uint64]*keptLayout{}, GroupNames: map[uint64]string{}, Shown: map[uint64]uint64{}}
	left := map[uint64]bool{}
	for _, session := range keep.Sessions {
		if session.Session == 0 || session.Group == 0 || refs[session.Ref] || keys[session.Key] {
			continue
		}
		left[session.Session] = true
		old := session.Group
		session.Session, session.Group = session.Session+id, session.Group+group
		if talks[session.Agent+" "+session.Conversation] {
			session.Conversation = ""
		}
		added.Sessions = append(added.Sessions, session)
		if name := keep.GroupNames[old]; name != "" {
			added.GroupNames[session.Group] = name
		}
	}
	for old, layout := range keep.Layouts {
		if tree := layout.restore(left); tree != nil {
			tree.renumber(id)
			added.Layouts[old+group] = keepLayout(tree)
		}
	}
	return added
}

func (n *terminalLayoutNode) renumber(by uint64) {
	if n == nil {
		return
	}
	if n.sessionID != 0 {
		n.sessionID += by
	}
	n.first.renumber(by)
	n.second.renumber(by)
}

// bringBackHere opens the terminals of a copy that this page does not have, and
// says how many those are.
func (a *app) bringBackHere(keep keptTerminals) int {
	var known []keptTerminal
	for i := range a.term.sessions {
		session := &a.term.sessions[i]
		known = append(known, keptTerminal{Ref: session.keptRef, Key: session.key, agentNote: session.agent})
	}
	added := keep.missing(known, a.term.nextID, a.term.nextGroupID)
	a.storeTerminalLayout()
	if a.term.layouts == nil {
		a.term.layouts = map[uint64]*terminalLayoutNode{}
	}
	if a.term.activeSessions == nil {
		a.term.activeSessions = map[uint64]uint64{}
	}
	if a.term.groupNames == nil {
		a.term.groupNames = map[uint64]string{}
	}
	first := len(a.term.sessions)
	for _, saved := range added.Sessions {
		if len(a.term.sessions) >= terminalSessionLimit {
			break
		}
		a.term.sessions = append(a.term.sessions, a.replacement(saved))
		a.term.nextID, a.term.nextGroupID = max(a.term.nextID, saved.Session), max(a.term.nextGroupID, saved.Group)
	}
	for i := first; i < len(a.term.sessions); i++ {
		group := a.term.sessions[i].groupID
		if _, done := a.term.activeSessions[group]; done {
			continue
		}
		a.term.activeSessions[group] = a.term.sessions[i].id
		a.term.layouts[group] = a.groupLayout(group, added.Layouts[group])
		if name := added.GroupNames[group]; name != "" {
			a.term.groupNames[group] = name
		}
	}
	a.term.layout = a.term.layouts[a.activeTerminalGroup()]
	for i := first; i < len(a.term.sessions); i++ {
		a.startTerminalAt(i)
	}
	return len(a.term.sessions) - first
}

// groupLayout lays the terminals of a tab out as saved. One that the layout does
// not have splits off the first.
func (a *app) groupLayout(group uint64, saved *keptLayout) *terminalLayoutNode {
	members := map[uint64]bool{}
	for _, session := range a.term.sessions {
		if session.groupID == group {
			members[session.id] = true
		}
	}
	layout := saved.restore(members)
	for _, session := range a.term.sessions {
		if !members[session.id] {
			continue
		}
		leaf := &terminalLayoutNode{sessionID: session.id}
		if layout == nil {
			layout = leaf
		} else {
			layout = &terminalLayoutNode{percent: 50, first: layout, second: leaf}
		}
	}
	return layout
}

// bringBackTerminals opens what a copy has and is not there now, beside what is.
// Those of a repository that is not open come with it. It says how many there are.
func (s *shell) bringBackTerminals(backup terminalBackup) int {
	st := &s.terminals
	a := s.activeApp()
	if a == nil || a.terminalStore().Dir == "" {
		return 0
	}
	store, total := a.terminalStore(), 0
	st.allSpaces()
	for _, space := range backup.Spaces {
		if space != nil && isFreeRoot(space.Root) && st.space(space.Root) == nil &&
			slices.ContainsFunc(backup.Terminals, func(keep keptTerminals) bool { return keep.Root == space.Root }) {
			delete(st.closedSpaces, space.Root)
			st.spaces = append(st.spaces, &terminalSpace{Root: space.Root, Name: space.Name, Dir: space.Dir, Color: space.Color})
		}
	}
	for _, keep := range backup.Terminals {
		if isFreeRoot(keep.Root) && st.space(keep.Root) == nil {
			delete(st.closedSpaces, keep.Root)
			st.spaces = append(st.spaces, &terminalSpace{Root: keep.Root})
		}
		page := s.terminalsPageOf(keep.Root)
		if page != nil {
			total += page.app.bringBackHere(keep)
			continue
		}
		var now keptTerminals
		if data, err := os.ReadFile(keptTerminalsFile(store, keep.Root)); err == nil {
			_ = json.Unmarshal(data, &now)
		}
		var id, group uint64
		for _, session := range now.Sessions {
			id, group = max(id, session.Session), max(group, session.Group)
		}
		added := keep.missing(now.Sessions, id, group)
		if len(added.Sessions) == 0 {
			continue
		}
		added.Dock, added.Percent, added.Open = keep.Dock, keep.Percent, keep.Open
		if len(now.Sessions) > 0 {
			added.Sessions = append(now.Sessions, added.Sessions...)
			for group, layout := range now.Layouts {
				added.Layouts[group] = layout
			}
			for group, name := range now.GroupNames {
				added.GroupNames[group] = name
			}
			added.Active, added.Shown, added.Dock, added.Percent, added.Open = now.Active, now.Shown, now.Dock, now.Percent, now.Open
		}
		data, err := json.Marshal(added)
		if err == nil {
			err = replaceKeptFile(keptTerminalsFile(store, keep.Root), data)
		}
		if err != nil {
			log.Printf("bring back terminals: %v", err)
			continue
		}
		total += len(added.Sessions) - len(now.Sessions)
	}
	st.saveSpaces()
	s.syncTerminals()
	redraw()
	return total
}

// terminalsPageOf is the page that has the terminals of a root, nil when none does.
func (s *shell) terminalsPageOf(root string) *tab {
	if space := s.terminals.space(root); space != nil {
		return space.tab
	}
	for _, t := range s.terminalPages() {
		if t != nil && t.app != nil && !t.isTerminals() && t.terminalsKey() == root {
			return t
		}
	}
	return nil
}

// terminalBackupsModal lists the copies over Settings, which stays beneath it.
func (a *app) terminalBackupsModal() {
	a.settingsListModal("Earlier terminals", "", "Close earlier terminals", &a.settingsUI.terminalBackupsOpen, func(dismiss func()) {
		backups := terminalBackups(a.terminalStore())
		if len(backups) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(260), s.Gap(12), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(terminalIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("There is no copy yet. One is made as you use terminals, at most every 15 minutes.")).
					Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		}
		ui.Text(tr("Opens the terminals that are missing now beside those that are open. Nothing is closed.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		for _, backup := range backups {
			a.terminalBackupRow(backup, dismiss)
		}
	})
}

// settingsListModal is a dialog over the settings with rows, which are made as
// it opens.
func (a *app) settingsListModal(title, hint, closing string, open *bool, rows func(dismiss func())) {
	modalOverlay(func() bool { return a.settingsUI.open && *open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := func() { *open = false }
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("settings/list-close/"+title, "Escape", tr(closing)), dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MinHeight(340), s.MaxHeight(settingsMaxHeight),
				s.Padding(22), s.Gap(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(dismiss))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr(title)).Style(s.FontSize(21), s.FontWeight(s.Bold))
					if hint != "" {
						infoBadge(tr(title), tr(hint))
					}
					ui.Spacer()
					iconButton(closing, "Escape", closeIcon, nil, dismiss)
				})
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.NoShrink(true)).Children(func() {
						rows(dismiss)
					})
				})
			})
		})
	})
}

func (a *app) terminalBackupRow(backup terminalBackup, done func()) {
	var names []string
	for _, keep := range backup.Terminals {
		name := repoName(keep.Root)
		if isFreeRoot(keep.Root) {
			name = tr("Workspace")
			for _, space := range backup.Spaces {
				if space != nil && space.Root == keep.Root {
					name = space.title()
				}
			}
		}
		names = append(names, name)
	}
	when := backup.Time.Local().Format("2006-01-02 15:04")
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(6), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(when + " · " + trf("Terminals: %d", backup.count()))
			ui.Text(strings.Join(names, ", ")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxLines(1))
		})
		navButton(tr("Bring back")).Label(tr("Bring back") + ": " + when).OnClick(handler(func() {
			if a.bringBackTerminals == nil {
				return
			}
			count := a.bringBackTerminals(backup)
			if count == 0 {
				a.notifyTranslated("info", tr("All of these terminals are already here"), "")
				return
			}
			a.notifyTranslated("success", trf("Terminals brought back: %d", count), "")
			done()
		}))
	})
}
