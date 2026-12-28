package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

const (
	// maxWaitingLinks bounds what a page that sends links in a loop can queue.
	// Links beyond it are dropped.
	maxWaitingLinks = 8
	// maxLinkChoices is how many clones a question offers.
	maxLinkChoices = 8
	// linkMatchFolders and linkMatchTime bound the search for a clone.
	linkMatchFolders = 400
	linkMatchTime    = 15 * time.Second
)

// externalOpenLinks receives links from the system before and after the window
// exists, as externalOpenFiles does folders.
var externalOpenLinks = &externalLinkQueue{}

type externalLinkQueue struct {
	mu      sync.Mutex
	shell   *shell
	pending []string
}

func (q *externalLinkQueue) enqueue(raw string) {
	// Enough of an endless one is kept to refuse it for its length.
	raw = raw[:min(len(raw), maxDeepLink+1)]
	q.mu.Lock()
	s := q.shell
	if s == nil {
		if len(q.pending) < maxWaitingLinks {
			q.pending = append(q.pending, raw)
		}
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()
	s.update(func() { s.openDeepLinks([]string{raw}) })
}

func (q *externalLinkQueue) attach(s *shell) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shell = s
	queued := q.pending
	q.pending = nil
	return queued
}

func (q *externalLinkQueue) detach(s *shell) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shell == s {
		q.shell = nil
	}
}

// deepLinkState is the window's links: those not looked at yet, and what to do
// for the one that was. A link waits while a dialog is open on the page in
// front, so that it neither covers nor answers a question the user is reading.
type deepLinkState struct {
	waiting   []deepLink
	resolving bool
	answer    func()
}

// openDeepLinks takes links from outside the app and brings the window forward.
func (s *shell) openDeepLinks(raws []string) {
	if len(raws) == 0 {
		return
	}
	for _, raw := range raws {
		link, problem := readDeepLink(raw)
		if problem != "" {
			if a := s.activeApp(); a != nil {
				a.notify("error", "This link cannot be opened", tr(problem))
			}
			continue
		}
		if len(s.deepLinks.waiting) < maxWaitingLinks {
			s.deepLinks.waiting = append(s.deepLinks.waiting, link)
		}
	}
	if s.window != nil {
		unhideApplication()
		s.window.Show()
		s.window.Focus()
	}
	s.followDeepLinks()
	if a := s.activeApp(); a != nil && a.paletteBlocked() && len(s.deepLinks.waiting) > 0 {
		a.notify("info", "The link opens when this dialog is closed", "")
	}
	s.invalidate()
}

// followDeepLinks goes on with the links, one at a time. The window calls it
// after each change of state, which is how closing a dialog lets one through.
func (s *shell) followDeepLinks() {
	links := &s.deepLinks
	for links.answer != nil || !links.resolving && len(links.waiting) > 0 {
		a := s.activeApp()
		if a == nil || a.paletteBlocked() {
			return
		}
		if answer := links.answer; answer != nil {
			links.answer = nil
			answer()
			s.invalidate()
			continue
		}
		link := links.waiting[0]
		links.waiting = links.waiting[1:]
		if link.clone {
			s.offerLinkClone(link, false)
			continue
		}
		links.resolving = true
		s.resolveDeepLink(a, link)
	}
}

// linkCandidate is a clone the link may mean.
type linkCandidate struct {
	path  string
	exact bool
}

// resolveDeepLink looks for what the link names away from the UI thread: the
// folders may be on a slow disk.
func (s *shell) resolveDeepLink(a *app, link deepLink) {
	open, matched := s.openLinkFolders(link)
	recent := a.inboxLocalFolders()
	for _, repo := range a.recentRepositories {
		if repo.EditorOnly {
			recent = append(recent, repo.Path)
		}
	}
	overrides := cloneRemoteWebURLs(a.settings.RemoteWebURLs)
	dir := a.dataDir()
	go func() {
		// Whatever happens, the links after this one get their turn.
		answer := func() {}
		defer func() {
			s.update(func() {
				s.deepLinks.resolving, s.deepLinks.answer = false, answer
				s.followDeepLinks()
			})
		}()
		defer recoverBackgroundLog()
		// The stored lists too: at a cold start they are not on Home yet.
		folders := slices.Concat(open, recent, storedLinkFolders(dir))
		if link.path != "" {
			answer = s.answerPathLink(link.path, folders)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), linkMatchTime)
		defer cancel()
		found := findLinkedClones(ctx, link.repo, matched, folders, overrides)
		answer = func() { s.answerRepoLink(link, found) }
	}()
}

// openLinkFolders are the folders of the open tabs on this computer, the one in
// front first, and those of any tab whose remotes are known to match. Only
// these can be on an SSH host or in a container: asking a closed one for its
// remotes would connect to it.
func (s *shell) openLinkFolders(link deepLink) (folders []string, matched []linkCandidate) {
	tabs := slices.Clone(s.tabs)
	if front := s.activeTab(); front != nil {
		tabs = append([]*tab{front}, tabs...)
	}
	want, named := remoteIdentity(link.repo)
	for _, t := range tabs {
		path := t.path()
		if !t.repository() || path == "" {
			continue
		}
		if !strings.Contains(path, "://") {
			folders = append(folders, path)
		}
		if !named || t.app.state != stateReady || t.app.editorOnlyWorkspace() {
			continue
		}
		var addresses []string
		for _, remote := range t.app.snapshot.Remotes {
			addresses = append(append(addresses, remote.URLs...), t.app.remoteWebAddress(remote))
		}
		if same, exact := anyRemoteMatches(want, addresses); same {
			matched = append(matched, linkCandidate{path, exact})
		}
	}
	return folders, matched
}

func anyRemoteMatches(want remoteID, addresses []string) (same, exact bool) {
	for _, address := range addresses {
		if id, ok := remoteIdentity(address); ok {
			one, whole := id.matches(want)
			same, exact = same || one, exact || whole
		}
	}
	return same, exact
}

func cloneRemoteWebURLs(overrides map[string]map[string]string) map[string][]string {
	copied := make(map[string][]string, len(overrides))
	for folder, remotes := range overrides {
		for _, address := range remotes {
			copied[folder] = append(copied[folder], address)
		}
	}
	return copied
}

// storedLinkFolders are the local folders on Home and in Workbench as they were
// saved.
func storedLinkFolders(dir string) []string {
	if dir == "" {
		return nil
	}
	var folders []string
	for _, repo := range loadRecentRepositories(dir) {
		folders = append(folders, repo.Path)
	}
	for _, repo := range workbench.NewStore(dir).LoadConfig().Repos {
		folders = append(folders, repo.Path)
	}
	return slices.DeleteFunc(folders, func(path string) bool { return path == "" || strings.Contains(path, "://") })
}

// findLinkedClones finds the clones of a repository among folders by their
// remotes, one folder for each: the worktrees of a clone are one of it, and the
// first in the list stands for it.
func findLinkedClones(ctx context.Context, repo string, matched []linkCandidate, folders []string, overrides map[string][]string) []string {
	want, ok := remoteIdentity(repo)
	if !ok {
		return nil
	}
	known := map[string]bool{}
	for _, candidate := range matched {
		known[filepath.Clean(candidate.path)] = true
	}
	var unread []string
	for _, folder := range folders {
		folder = filepath.Clean(folder)
		if !known[folder] && len(unread) < linkMatchFolders {
			known[folder] = true
			unread = append(unread, folder)
		}
	}
	read := make([]linkCandidate, len(unread))
	var work sync.WaitGroup
	next := make(chan int)
	for range min(8, len(unread)) {
		work.Go(func() {
			for i := range next {
				func() {
					defer recoverBackgroundLog()
					folder := unread[i]
					addresses := folderRemotes(ctx, folder)
					if len(addresses) == 0 {
						return
					}
					if same, exact := anyRemoteMatches(want, append(addresses, overrides[folder]...)); same {
						read[i] = linkCandidate{folder, exact}
					}
				}()
			}
		})
	}
	for i := range unread {
		next <- i
	}
	close(next)
	work.Wait()

	candidates := slices.DeleteFunc(append(slices.Clone(matched), read...), func(c linkCandidate) bool { return c.path == "" })
	if slices.ContainsFunc(candidates, func(c linkCandidate) bool { return c.exact }) {
		candidates = slices.DeleteFunc(candidates, func(c linkCandidate) bool { return !c.exact })
	}
	var found []string
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if key := cloneKey(ctx, candidate.path); !seen[key] {
			seen[key] = true
			found = append(found, candidate.path)
		}
	}
	return found
}

// folderRemotes are the addresses of a folder's remotes as Git uses them. A
// folder that is gone or holds no repository has none.
func folderRemotes(ctx context.Context, folder string) []string {
	output, err := executil.CommandContext(ctx, "git", "-C", folder, "remote", "-v").Output()
	if err != nil {
		return nil
	}
	var addresses []string
	for line := range strings.Lines(string(output)) {
		// origin<tab>address (fetch), and more in brackets for a partial clone.
		_, address, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if address, _, ok := strings.Cut(address, " ("); ok && !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	return addresses
}

// cloneKey is the same for every worktree of a clone.
func cloneKey(ctx context.Context, folder string) string {
	if strings.Contains(folder, "://") {
		return folder
	}
	output, err := executil.CommandContext(ctx, "git", "-C", folder, "rev-parse", "--git-common-dir").Output()
	common := strings.TrimSpace(string(output))
	if err != nil || common == "" {
		return cleanRepoPath(folder)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(folder, common)
	}
	return cleanRepoPath(common)
}

// answerPathLink opens a folder the app has opened before, and asks about any
// other. It looks at the disk, so it runs away from the UI thread; what it
// returns runs on it.
func (s *shell) answerPathLink(path string, known []string) func() {
	refuse := func(title, detail string) func() {
		return func() {
			if a := s.activeApp(); a != nil {
				a.notify("error", title, detail)
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return refuse("The folder of this link does not exist", path)
	}
	// Where links and junctions lead is what is asked about, and it may be a
	// share after all.
	path = cleanRepoPath(path)
	if _, ok := deepLinkPath(path, runtime.GOOS); !ok {
		return refuse("This link cannot be opened", tr(deepLinkBadPath))
	}
	open := func() { s.openTabWithPolicy(path, openAllowPlainEditor) }
	if slices.ContainsFunc(known, func(folder string) bool { return cleanRepoPath(folder) == path }) {
		return open
	}
	return func() {
		s.activeApp().askConfirm(confirmRequest{
			title:        "Open a folder from a link?",
			message:      "A link asks to open this folder, which lazygitGo has not opened before. Open it only if you trust where the link came from.",
			detail:       path,
			confirmLabel: "Open",
			run:          func() { s.request(open) },
		})
	}
}

func (s *shell) answerRepoLink(link deepLink, found []string) {
	switch len(found) {
	case 0:
		s.offerLinkClone(link, true)
	case 1:
		s.openLinkedRepository(found[0], link)
	default:
		found = found[:min(len(found), maxLinkChoices)]
		choice, choices := 0, make([]confirmChoice, len(found))
		for i, path := range found {
			choices[i] = confirmChoice{label: filepath.Base(path), detail: path}
		}
		s.activeApp().askConfirm(confirmRequest{
			title:        "Which clone should the link open?",
			message:      "This repository is on this computer more than once.",
			detail:       link.repo,
			confirmLabel: "Open",
			choiceLabel:  "Clones",
			choice:       &choice,
			choices:      choices,
			run:          func() { s.request(func() { s.openLinkedRepository(found[choice], link) }) },
		})
	}
}

// offerLinkClone fills in the clone form. Only the user starts the clone.
func (s *shell) offerLinkClone(link deepLink, missing bool) {
	s.showHome()
	t := s.activeTab()
	if !t.isHome() {
		return // The window is full, which showHome said.
	}
	a := t.app
	if a.paletteBlocked() {
		a.notify("warning", "Close the open dialog first", tr("Then open the link again."))
		return
	}
	a.openCloneForm()
	if !a.cloneOpen {
		return
	}
	a.cloneURL, a.cloneBranch = link.repo, link.branch
	a.updateCloneDestination()
	if missing {
		a.notify("info", "No clone of this repository was found", tr("Clone it here, then open the link again."))
	}
}

// openLinkedRepository shows a repository in its tab, opening one when there
// is none, and goes to what the link names.
func (s *shell) openLinkedRepository(path string, link deepLink) {
	existing := s.tabForPath(path, nil)
	if existing != nil && existing.app.editorOnlyWorkspace() {
		existing = s.tabForPath(path, existing.app)
	}
	if existing != nil && existing.app.editorOnlyWorkspace() {
		existing = nil
	}
	if existing != nil {
		s.activateTab(existing)
		if link.hasTarget() && existing.app.paletteBlocked() {
			existing.app.notify("warning", "Close the open dialog first", tr("Then open the link again."))
			return
		}
	} else {
		if s.repositoryCount() >= s.repositoryLimit() {
			s.notifyTabLimit(s.activeApp())
			return
		}
		existing = s.newTab(path)
		s.tabs = append(s.tabs, existing)
		s.activate(s.indexOf(existing))
		existing.app.beginOpenWithPolicy(openGitOnly)
	}
	if link.hasTarget() {
		a := existing.app
		a.linkTarget = &deepLinkTarget{link: link, generation: a.generation}
		a.followLinkTarget()
	}
}
