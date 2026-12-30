package app

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The card follows the folder its terminal is in. A repository or a plain
// folder that has no tab is read behind the card, outside the strip: it is not
// remembered as opened, takes no shells and fetches nothing until the user
// opens it as a tab.

// cardFoldersKept is how many folders stay read: the one the card shows, or
// showed last, for the least memory. Another takes its place as it is shown.
const cardFoldersKept = 1

// cardFolderCheck is how long the repository around a folder is taken as known.
const cardFolderCheck = 3 * time.Second

type cardPlace struct {
	dir, root string
	// plain says there is no repository around it.
	plain bool
	at    time.Time
}

// cardFile is a file to show once its folder is read.
type cardFile struct {
	app  *app
	path string
	line int
}

// terminalFolder is the folder the terminal on show is in, "" when it is not
// one of this computer.
func (c *terminalsCard) terminalFolder() string {
	target := c.shell.terminals.target
	if target == nil || target.app == nil || target.app.location.IsRemote() {
		return ""
	}
	a := target.app
	candidates := []string{}
	if session := a.activeTerminal(); session != nil {
		if session.remote {
			return ""
		}
		candidates = append(candidates, terminalReportedDir(session), session.agent.Folder, session.startDir)
	}
	if a.term.free {
		candidates = append(candidates, a.term.freeDir)
	} else {
		candidates = append(candidates, a.snapshot.Root)
	}
	for _, dir := range candidates {
		// A shell inside WSL names a folder of its own.
		if location, err := workspace.Parse(dir); dir != "" && filepath.IsAbs(dir) && (err != nil || !location.IsRemote()) {
			return filepath.Clean(dir)
		}
	}
	if home, err := os.UserHomeDir(); err == nil && a.term.free {
		return home
	}
	return ""
}

// rootOf is the repository around a folder, or the folder itself.
func (c *terminalsCard) rootOf(dir string) string {
	if c.place.dir != dir || time.Since(c.place.at) > cardFolderCheck {
		root := enclosingCheckout(dir)
		plain := root == ""
		if plain {
			root = dir
		}
		c.place = cardPlace{dir: dir, root: root, plain: plain, at: time.Now()}
	}
	return c.place.root
}

// filesOnly says the card would show a folder without a repository.
func (c *terminalsCard) filesOnly() bool {
	if t := c.repository(false); t != nil && t.app.state == stateReady {
		return t.app.editorOnlyWorkspace()
	}
	if dir := c.terminalFolder(); dir != "" {
		c.rootOf(dir)
		return c.place.plain
	}
	return false
}

func samePath(a, b string) bool {
	a, b = drawnRepoPath(a), drawnRepoPath(b)
	return a == b || filepath.Separator == '\\' && strings.EqualFold(a, b)
}

// folderTab is the tab for a folder: one of the strip, or one read behind the
// card, which is started when read is set and there is none.
func (c *terminalsCard) folderTab(dir string, read bool) *tab {
	root := c.rootOf(dir)
	for _, t := range c.shell.tabs {
		if t.repository() && !t.app.location.IsRemote() && samePath(t.path(), root) {
			return t
		}
	}
	if target := c.shell.terminals.target; target != nil && c.shell.indexOf(target) >= 0 &&
		target.app.editorOnlyWorkspace() && pathWithin(target.path(), dir) {
		// A plain folder that is open as a tab covers those inside it.
		return target
	}
	for i, t := range c.folders {
		if samePath(t.app.path, root) {
			if read && i < len(c.folders)-1 {
				c.folders = append(slices.Delete(c.folders, i, i+1), t)
			}
			return t
		}
	}
	if !read {
		return nil
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	t := c.shell.newTab(root)
	a := t.app
	a.cardOnly, a.claimOpen, a.fetchWhenShown = true, nil, true
	a.startSectionOnce = sectionChanges + 1
	c.folders = append(c.folders, t)
	a.beginOpenWithPolicy(openAllowPlainEditor)
	c.prune(cardFoldersKept)
	return t
}

// prune lets go of the folders not used for longest, down to keep. The one on
// show, a pinned one and those with something to lose stay.
func (c *terminalsCard) prune(keep int) {
	for i := 0; i < len(c.folders) && len(c.folders) > keep; {
		t := c.folders[i]
		if t.app == c.app || t == c.pinned || i == len(c.folders)-1 && keep > 0 || t.app.holdsWork() {
			i++
			continue
		}
		c.folders = slices.Delete(c.folders, i, i+1)
		c.shell.shutdownApp(t.app)
	}
}

// tabOf is the tab of an app the card can show.
func (c *terminalsCard) tabOf(a *app) *tab {
	if a == nil {
		return nil
	}
	if t := c.shell.tabOf(a); t != nil {
		return t
	}
	if i := slices.IndexFunc(c.folders, func(t *tab) bool { return t.app == a }); i >= 0 {
		return c.folders[i]
	}
	return nil
}

// adoptCardFolder puts a folder read behind the card into the strip, as if it
// had been opened there. It is false when the strip is full.
func (s *shell) adoptCardFolder(t *tab, full bool) bool {
	c := &s.terminals.card
	i := slices.Index(c.folders, t)
	if i < 0 {
		return s.indexOf(t) >= 0
	}
	if !full && s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return false
	}
	c.folders = slices.Delete(c.folders, i, i+1)
	a := t.app
	a.cardOnly = false
	a.claimOpen = s.claimHook(a)
	s.tabs = append(s.tabs, t)
	if a.state != stateReady {
		return true
	}
	if a.editorOnlyWorkspace() {
		a.rememberOpenedFolder(a.path)
		if a.code.lazy {
			a.requestCodeFiles()
		}
	} else {
		a.rememberOpened(a.path)
	}
	s.dropTerminalsHolder(a.snapshot.Root)
	a.restoreKeptTerminals()
	return true
}

// holdsWork says that letting go of the repository would lose something: text not
// saved or not sent, a form that is open, or a change that is being made.
func (a *app) holdsWork() bool {
	return len(a.dirtyCodePaths()) > 0 || a.writesUnsent() || a.changesRepository() || a.crash == "" && a.ownDialogOpen(false, true)
}

// changesRepository says something is being done to the repository or its host,
// which closing would cut short.
func (a *app) changesRepository() bool {
	create := &a.newRequest
	return a.actionBusy || a.customCommandRunning || a.code.fileOperationBusy || a.fileMutation.phase != fileMutationIdle ||
		a.changeRequests.mutationBusy || a.issues.busy != "" || a.issues.submitting || create.forking || create.pushing || create.sending
}

// writesUnsent says a commit message, or words for a request or an issue, are
// written and not sent.
func (a *app) writesUnsent() bool {
	written := func(texts ...string) bool {
		return slices.ContainsFunc(texts, func(text string) bool { return strings.TrimSpace(text) != "" })
	}
	if message := a.commitSummary + "\n" + a.commitBody; written(message) && message != a.mergeSeededText {
		return true
	}
	cr := &a.changeRequests
	drafts := append(slices.Collect(maps.Values(cr.drafts)), cr.draftsOf(cr.draftFor))
	if slices.ContainsFunc(drafts, func(d requestDrafts) bool {
		return written(d.comment, d.reply, d.line, d.review.body) || len(d.review.notes) > 0 || d.editFor != ""
	}) || written(slices.Collect(maps.Values(cr.putAway))...) || cr.editor.open && cr.editor.changed() {
		return true
	}
	if a.newRequest.text.written() ||
		slices.ContainsFunc(slices.Collect(maps.Values(a.newRequest.aside)), newRequestText.written) {
		return true
	}
	st := &a.issues
	return written(st.comment, st.newTitle) || st.newBody != st.given || written(slices.Collect(maps.Values(st.drafts))...)
}

// releaseCardFolder makes way for a tab of the same folder. One with something
// to lose becomes that tab.
func (s *shell) releaseCardFolder(path string) {
	c := &s.terminals.card
	want := cleanRepoPath(path)
	if want == "" || len(c.folders) == 0 {
		return
	}
	top := enclosingCheckout(want)
	for _, t := range slices.Clone(c.folders) {
		if !samePath(t.app.path, want) && (top == "" || !samePath(t.app.path, top)) {
			continue
		}
		if t.app.holdsWork() {
			s.adoptCardFolder(t, true)
			continue
		}
		if c.app == t.app {
			c.release(false)
		}
		if c.pinned == t {
			c.pinned = nil
		}
		c.folders = slices.DeleteFunc(c.folders, func(other *tab) bool { return other == t })
		s.shutdownApp(t.app)
	}
}

// keepCardEdits brings folders with text that is not saved into the strip, for
// the questions asked before the window closes.
func (s *shell) keepCardEdits() {
	for _, t := range slices.Clone(s.terminals.card.folders) {
		if len(t.app.dirtyCodePaths()) > 0 {
			s.adoptCardFolder(t, true)
		}
	}
}

// openFile shows a file named in a terminal in the card, and is false when that
// is not its place: the terminals are not on their page, or show no such folder.
func (c *terminalsCard) openFile(source *app, path string, line int) bool {
	if !source.term.onPage || !c.shell.activeTab().isTerminals() {
		return false
	}
	covers := func(t *tab) bool { return t != nil && !t.app.location.IsRemote() && pathWithin(t.app.path, path) }
	if c.pinned != nil && !covers(c.pinned) {
		c.pinned = nil
	}
	c.open = true
	t := c.repository(true)
	if !covers(t) {
		if t = c.folderTab(filepath.Dir(path), true); !covers(t) {
			return false
		}
		c.pinned = t
	}
	c.file = cardFile{app: t.app, path: path, line: line}
	c.shell.syncTerminalsCard()
	c.shell.invalidate()
	return true
}

// openWaitingFile opens the file asked for once its folder is in the card.
func (c *terminalsCard) openWaitingFile() {
	file := c.file
	if file.app == nil || file.app != c.app || file.app.state != stateReady {
		return
	}
	c.file = cardFile{}
	c.takeFocus = true
	file.app.openBuiltInEditor(file.path, file.line)
}

// listsLazily says the folder is one to list only as it is opened: a home
// folder, a drive, or what is around them hold far too much to walk.
func listsLazily(root string) bool {
	home, err := os.UserHomeDir()
	return filepath.Dir(root) == filepath.Clean(root) || err == nil && pathWithin(root, home)
}

// listFolderTop is what a folder holds itself.
func listFolderTop(root string) (files, directories []string, err error) {
	entries, _, err := readDirUpTo(root, ignoredFolderEntryLimit)
	for _, entry := range entries {
		if !validCodeRelativePath(entry.Name()) {
			continue
		}
		if entry.IsDir() {
			if strings.EqualFold(entry.Name(), ".git") {
				continue
			}
			directories = append(directories, entry.Name())
		} else if entry.Type().IsRegular() {
			files = append(files, entry.Name())
		}
	}
	return files, directories, err
}
