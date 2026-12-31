package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// Local shells may run in a process of their own (termhost), which a closed
// tab, a quit, an update or a crash of this one does not end. What belongs to
// the window, its tabs, splits and names, is in a file for each repository.

// keptAskWait bounds how long opening a repository waits for the process that
// keeps its shells, which answers at once unless something is wrong.
const keptAskWait = time.Second

// keptEnding is the shells being ended, which a quit waits for.
var keptEnding sync.WaitGroup

// ownEndWait bounds how long a quit waits for the shells of this process's own.
// One closed as it starts misses that its console goes, and is ended by force
// two seconds later, which this process has to be there for.
const ownEndWait = 4 * time.Second

// awaitClosedTerminals waits for the shells that were closed to end.
func awaitClosedTerminals() {
	keptEnding.Wait()
	terminal.WaitClosed(ownEndWait)
}

// errKeptUnreachable is a kept shell that may still run but does not answer.
var errKeptUnreachable = errors.New("the background terminal does not answer")

func (a *app) terminalStore() termhost.Store {
	dir := a.dataDir()
	if dir == "" {
		return termhost.Store{}
	}
	return termhost.Store{Dir: filepath.Join(dir, "terminals")}
}

// terminalBackgroundEnabled is false in the local fork: terminals end with
// their repository tab and the app, matching the pre-merge behavior.
const terminalBackgroundEnabled = false

// keepsTerminals says whether a new local shell goes to the background process.
func (a *app) keepsTerminals() bool {
	return terminalBackgroundEnabled && termhost.Supported && (a.settings.KeepTerminals || a.term.holder) && a.terminalStore().Dir != ""
}

// prepareKeeper readies the background process, so that the first terminal does
// not wait for it. A failure is told when a terminal is opened.
func (a *app) prepareKeeper() {
	if !a.keepsTerminals() {
		return
	}
	store, history := a.terminalStore(), a.settings.TerminalHistory
	go func() {
		defer a.recoverBackground()
		if err := store.KeepHistory(history); err != nil {
			log.Printf("the terminals' text: %v", err)
		}
		_ = store.Prepare(context.Background())
		if running, silent := store.Read(context.Background()); len(silent) == 0 {
			agents.ForgetReports(store.Reports(), func(pane string) bool {
				return slices.ContainsFunc(running, func(info termhost.Info) bool { return info.ID == pane })
			})
		}
	}()
}

// terminalEndsWithTab says whether closing the repository's tab ends the shell.
func (a *app) terminalEndsWithTab(session *terminalSessionState) bool {
	if !terminalBackgroundEnabled {
		return true
	}
	return session.keptRef.ID == "" && session.remoteID == "" || !a.settings.KeepTerminals && !a.term.holder
}

// openKeptTerminal connects to the shell a terminal had, or opens one. A shell
// that is gone is replaced; one that cannot be reached is an error, and is not
// passed over in silence for a new one.
func openKeptTerminal(ctx context.Context, store termhost.Store, before termhost.Ref, keep bool, root, dir string, command, shell []string) (*termhost.Conn, error) {
	if before.ID != "" {
		conn, err := store.Attach(ctx, before)
		if err == nil {
			return conn, nil
		}
		if !errors.Is(err, termhost.ErrGone) {
			return nil, fmt.Errorf("%w: %w", errKeptUnreachable, err)
		}
		if !keep {
			// A new one is this process's own.
			return nil, nil
		}
	}
	if len(command) == 0 && len(shell) > 0 {
		return store.OpenShell(ctx, root, dir, shell)
	}
	return store.Open(ctx, root, dir, command)
}

// endKeptTerminal ends a shell the user closed, off the main thread.
func (a *app) endKeptTerminal(store termhost.Store, ref termhost.Ref) {
	keptEnding.Go(func() {
		defer a.recoverBackground()
		if err := store.Kill(context.Background(), ref); err != nil {
			log.Printf("end a background terminal: %v", err)
		}
	})
}

// keptTerminals is what a repository's file holds.
type keptTerminals struct {
	Root       string                 `json:"root"`
	Sessions   []keptTerminal         `json:"sessions"`
	Layouts    map[uint64]*keptLayout `json:"layouts,omitempty"`
	GroupNames map[uint64]string      `json:"groupNames,omitempty"`
	Active     uint64                 `json:"active,omitempty"`
	Shown      map[uint64]uint64      `json:"shown,omitempty"`
	Open       bool                   `json:"open,omitempty"`
	Dock       string                 `json:"dock,omitempty"`
	Percent    float32                `json:"percent,omitempty"`
}

type keptTerminal struct {
	termhost.Ref
	Session uint64 `json:"session"`
	Group   uint64 `json:"group"`
	Name    string `json:"name,omitempty"`
	Dir     string `json:"dir,omitempty"`
	// Key stays with the terminal when a new shell takes the place of its old.
	Key string `json:"key,omitempty"`
	// Remote names a shell on another host (terminal_remote_keep.go).
	Remote string `json:"remote,omitempty"`
	agentNote
}

type keptLayout struct {
	Session uint64      `json:"session,omitempty"`
	Below   bool        `json:"below,omitempty"`
	Percent float32     `json:"percent,omitempty"`
	First   *keptLayout `json:"first,omitempty"`
	Second  *keptLayout `json:"second,omitempty"`
}

func keepLayout(n *terminalLayoutNode) *keptLayout {
	if n == nil {
		return nil
	}
	return &keptLayout{Session: n.sessionID, Below: n.below, Percent: n.percent, First: keepLayout(n.first), Second: keepLayout(n.second)}
}

// restore is the layout with the shells that are left, each of them once.
func (n *keptLayout) restore(left map[uint64]bool) *terminalLayoutNode {
	if n == nil {
		return nil
	}
	if n.Session != 0 {
		if !left[n.Session] {
			return nil
		}
		delete(left, n.Session)
		return &terminalLayoutNode{sessionID: n.Session}
	}
	first, second := n.First.restore(left), n.Second.restore(left)
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}
	percent := n.Percent
	if percent <= 0 || percent >= 100 {
		percent = 50
	}
	return &terminalLayoutNode{below: n.Below, percent: percent, first: first, second: second}
}

func keptTerminalsFile(store termhost.Store, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(store.Dir, hex.EncodeToString(sum[:8])+".json")
}

// saveKeptTerminals notes how the kept shells are laid out. It does so at each
// change, as a crash leaves no other time.
func (a *app) saveKeptTerminals() {
	if !terminalBackgroundEnabled {
		return
	}
	store, root := a.keptPlace()
	if a.term.leaving || a.cardOnly || store.Dir == "" || root == "" || systemEnding() {
		return
	}
	a.storeTerminalLayout()
	keep := keptTerminals{Root: root, Layouts: map[uint64]*keptLayout{}, GroupNames: a.term.groupNames, Shown: a.term.activeSessions,
		Open: a.term.panelOpen, Dock: a.term.dock, Percent: a.term.percent}
	for i := range a.term.sessions {
		session := &a.term.sessions[i]
		if session.keptRef.ID == "" && session.remoteID == "" && (!a.restoresTerminals() || session.remote != a.location.IsRemote() || session.id == 0) {
			continue
		}
		session.savedDir = savedFolder(session)
		if session.key == "" {
			session.key = rand.Text()
		}
		keep.Sessions = append(keep.Sessions, keptTerminal{Ref: session.keptRef, Session: session.id, Group: session.groupID, Name: session.name,
			Dir: session.savedDir, Key: session.key, Remote: session.remoteID, agentNote: session.agent})
		if layout := a.term.layouts[session.groupID]; layout != nil {
			keep.Layouts[session.groupID] = keepLayout(layout)
		}
		if i == a.term.active {
			keep.Active = session.id
		}
	}
	file := keptTerminalsFile(store, root)
	// Before this change, and after it when that was the first.
	if !a.location.IsRemote() {
		backUpTerminals(store, time.Now())
		defer func() { backUpTerminals(store, time.Now()) }()
	}
	if len(keep.Sessions) == 0 {
		if a.term.keptSaved {
			_ = os.Remove(file)
			a.term.keptSaved = false
		}
		return
	}
	a.term.keptSaved = true
	data, err := json.Marshal(keep)
	if err == nil {
		err = replaceKeptFile(file, data)
	}
	if err != nil {
		log.Printf("save the background terminals: %v", err)
	}
}

// replaceKeptFile writes a file whole or not at all.
func replaceKeptFile(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	next, err := os.CreateTemp(filepath.Dir(file), "layout-")
	if err != nil {
		return err
	}
	defer os.Remove(next.Name())
	if _, err = next.Write(data); err == nil {
		// A computer that loses its power would leave an empty file.
		err = next.Sync()
	}
	if closed := next.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(next.Name(), file)
}

// restoreKeptTerminals connects the repository just opened to the shells kept
// for it. Where the file is missing or old, the shells still come back, each in
// a tab: none is left running unseen.
func (a *app) restoreKeptTerminals() {
	if !terminalBackgroundEnabled {
		return
	}
	store, root := a.keptPlace()
	remote := a.location.IsRemote()
	if a.cardOnly || store.Dir == "" || root == "" || len(a.term.sessions) > 0 {
		return
	}
	if !remote {
		// As it was left, before anything here changes it.
		backUpTerminals(store, time.Now())
	}
	ctx, cancel := context.WithTimeout(context.Background(), keptAskWait)
	defer cancel()
	running := map[termhost.Ref]termhost.Info{}
	var order []termhost.Info
	var all []termhost.Info
	if termhost.Supported && !remote {
		all = store.List(ctx)
	}
	for _, info := range all {
		if info.Root == root {
			running[info.Ref] = info
			order = append(order, info)
		}
	}
	var keep keptTerminals
	if data, err := os.ReadFile(keptTerminalsFile(store, root)); err == nil {
		if json.Unmarshal(data, &keep) != nil {
			setAsideUnreadable(store, data)
			keep = keptTerminals{}
		} else if keep.Root != root {
			keep = keptTerminals{}
		}
	}
	keptAway := func(session keptTerminal) bool { return remote && session.Remote != "" && a.keepsRemoteTerminals() }
	if len(order) == 0 && (len(keep.Sessions) == 0 || !a.restoresTerminals() && !slices.ContainsFunc(keep.Sessions, keptAway)) {
		return
	}
	add := func(info termhost.Info, id, group uint64, name string) {
		delete(running, info.Ref)
		a.term.sessions = append(a.term.sessions, terminalSessionState{id: id, groupID: group, name: name, startDir: info.Dir, keptRef: info.Ref})
		a.term.nextID, a.term.nextGroupID = max(a.term.nextID, id), max(a.term.nextGroupID, group)
	}
	a.term.keptSaved = keep.Root != ""
	left := map[uint64]bool{}
	// No two terminals take the same conversation up, nor one that still runs.
	taken := map[string]bool{}
	for _, session := range keep.Sessions {
		if _, ok := running[session.Ref]; ok && session.talk() != "" {
			taken[session.talk()] = true
		}
	}
	for _, session := range keep.Sessions {
		info, ok := running[session.Ref]
		if session.Session == 0 || session.Group == 0 || left[session.Session] || !ok && (!a.restoresTerminals() && !keptAway(session) || len(a.term.sessions) >= terminalSessionLimit) {
			continue
		}
		left[session.Session] = true
		if !ok {
			if talk := session.talk(); talk != "" {
				if taken[talk] {
					session.Conversation, session.Command = "", ""
				}
				taken[talk] = true
			}
			if remote {
				a.term.sessions = append(a.term.sessions, a.savedRemoteTerminal(session))
			} else {
				a.term.sessions = append(a.term.sessions, a.replacement(session))
			}
			a.term.nextID, a.term.nextGroupID = max(a.term.nextID, session.Session), max(a.term.nextGroupID, session.Group)
			continue
		}
		add(info, session.Session, session.Group, session.Name)
		last := &a.term.sessions[len(a.term.sessions)-1]
		last.agent, last.key = session.agentNote, session.Key
	}
	for _, info := range order {
		if _, ok := running[info.Ref]; ok {
			add(info, a.term.nextID+1, a.term.nextGroupID+1, "")
		}
	}
	a.term.layouts = map[uint64]*terminalLayoutNode{}
	a.term.activeSessions = map[uint64]uint64{}
	a.term.groupNames = map[uint64]string{}
	for i := range a.term.sessions {
		session := &a.term.sessions[i]
		group := session.groupID
		if _, done := a.term.activeSessions[group]; !done {
			a.term.activeSessions[group] = session.id
			a.term.layouts[group] = a.groupLayout(group, keep.Layouts[group])
			if name := keep.GroupNames[group]; name != "" {
				a.term.groupNames[group] = name
			}
		}
		if keep.Shown[group] == session.id {
			a.term.activeSessions[group] = session.id
		}
		if session.id == keep.Active {
			a.term.active = i
		}
	}
	a.term.layout = a.term.layouts[a.activeTerminalGroup()]
	if keep.Dock != "" {
		a.term.dock = normalizeTerminalDock(keep.Dock)
	}
	if keep.Percent > 0 && keep.Percent < 100 {
		a.term.percent = keep.Percent
	} else {
		a.term.percent = terminalPanelPercent
	}
	for i := range a.term.sessions {
		a.startTerminalAt(i)
	}
	if a.term.free {
		// These have no dock.
	} else if a.term.holder {
		// For the repository's own page, when it opens.
		a.term.panelOpen = keep.Open
	} else if keep.Open {
		a.showTerminalDock()
	}
}

// requestEndKeptTerminals asks before it ends every kept shell of every
// repository, open here or not.
func (a *app) requestEndKeptTerminals() { a.requestEndTerminals(false) }

// requestEndAllTerminals asks before it ends every shell there is: the kept ones
// and those that live only on a page.
func (a *app) requestEndAllTerminals() { a.requestEndTerminals(true) }

func (a *app) requestEndTerminals(every bool) {
	store := a.terminalStore()
	if store.Dir == "" && !every {
		return
	}
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var all []termhost.Info
		var silent []string
		if store.Dir != "" {
			all, silent = store.Read(ctx)
		}
		a.updateChanged(func() bool {
			title, message, others, endOthers := "End all background terminals", "Background terminals to end: %d", 0, func() {}
			if every && a.otherTerminals != nil {
				title, message = "End all terminals", "Terminals to end: %d"
				others, endOthers = a.otherTerminals(all)
			}
			total := len(all) + others
			if total == 0 && len(silent) > 0 {
				a.notifyTranslated("error", tr("The connection to the background terminal was lost."), "")
				return true
			}
			if total == 0 {
				a.notifyTranslated("info", tr("No terminal is running in the background"), "")
				return true
			}
			a.askConfirm(confirmRequest{
				title:        title,
				message:      trf(message, total),
				detail:       "Every shell is ended, with whatever is running in it. Unsaved work in those shells is lost.",
				confirmLabel: "End all",
				destructive:  true,
				run: func() {
					endOthers()
					for _, info := range all {
						a.endKeptTerminal(store, info.Ref)
					}
					if a.terminalsEnded != nil {
						a.terminalsEnded(all)
					}
					for _, info := range all {
						// Not to be restored either, unless a page has more.
						if a.terminalsLeft == nil || !a.terminalsLeft(info.Root) {
							_ = os.Remove(keptTerminalsFile(store, info.Root))
						}
					}
				},
			})
			return true
		})
	}()
}
