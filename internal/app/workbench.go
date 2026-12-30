package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Workbench finds a working directory without opening a tab for every
// repository: it lists the worktrees and local branches of the repositories the
// user keeps there, searches them by name or ticket number, and opens the right
// directory in a tab. It reads Git itself, keeps counts and never a file list,
// holds nothing while its tab is hidden, and never opens a repository session.

const (
	// workbenchMaxQueued bounds background admission. Excess requests stay
	// in the UI's pending list until a worker frees up.
	workbenchMaxQueued = 512
	// workbenchTTL is how long a read stays fresh, in seconds.
	workbenchTTL int64 = 300
	// workbenchSaveDelay waits for reads to settle before the cache is written.
	workbenchSaveDelay = 2 * time.Second
	// workbenchRepoTimeout bounds one repository's listing, a status its own limit.
	workbenchRepoTimeout   = 45 * time.Second
	workbenchStatusTimeout = 25 * time.Second
	// workbenchAutoRefresh is how often what has gone stale is read again while
	// the page is open, quietly.
	workbenchAutoRefresh = 5 * time.Minute
	// workbenchRebuildDelay gathers the results of a burst into one rebuild.
	workbenchRebuildDelay = 250 * time.Millisecond
)

// What a row of the tree is. A repository holds its linked worktrees, then its
// branches.
const (
	wbRepo uint8 = iota + 1
	wbWorktree
	wbBranch
)

// workbenchKey identifies a row of the tree. It holds strings that already
// exist in the index, so building the rows of a search copies no text.
type workbenchKey struct {
	repo, name string
	kind       uint8
}

// workbenchItem is one row of the tree. count is what a repository or a group
// heading says it holds.
type workbenchItem struct {
	key   workbenchKey
	count int
}

// depth is how far the row is indented.
func (k workbenchKey) depth() int {
	switch k.kind {
	case wbRepo:
		return 0
	}
	return 1
}

func (k workbenchKey) isGroup() bool {
	return k.kind == wbRepo
}

// expandID names a heading in the remembered open and closed state.
func (k workbenchKey) expandID() string { return k.repo + "\x00" + string(rune('0'+k.kind)) }

// workbenchMemory is what a closed Workbench is reopened with.
type workbenchMemory struct {
	view      uint8 // zero for the tree, wbWorktree or wbBranch for flat results
	query     string
	repoScope string
	// flt narrows the tree beyond the search words; see the filter dialog.
	flt      wbFilters
	selected workbenchKey
	// listPercent is the share of the width the list keeps beside the details.
	listPercent float32
	// listCollapsed shuts the list to a rail; infoCollapsed shuts the details'
	// card, leaving the history.
	listCollapsed, infoCollapsed, detailsCollapsed bool
	// beforeMax is how the list and the details stood when the diff was given the
	// whole window, for the button that gives them back.
	beforeMax struct{ list, details bool }
	// infoShut shuts the details beside the table when no diff is open, so the
	// table has the whole width.
	infoShut bool
	// diffPercent is the share of the width the details keep beside the diff.
	diffPercent float32
	// expanded holds the headings the user opened or closed by hand.
	expanded map[string]bool
	// sortBy is the table column the rows are ordered by, empty for the
	// search's own order; sortDesc reverses it.
	sortBy   string
	sortDesc bool
}

type workbenchState struct {
	// groups owns both the saved scopes and the paused timeline.
	groups            *overviewState
	groupPaths        map[string]overviewRepo
	timelineSplit     float32
	timelineCollapsed bool
	resumeLog         workbenchKey
	// historyRow and historyHash are the row whose history is shown and the commit
	// chosen in it, kept when a refresh drops the history and reads it again, so
	// the same commit is chosen again and not the first.
	historyRow, historyHash string
	manageGroups            bool

	// autoPercent is the list share the page set to line the details up with
	// the header's buttons; a share that differs was dragged by the user.
	autoPercent float32
	// visible says the page is in front: only then does it read or rebuild.
	visible bool
	// tick fires the silent refresh. A burst of results shares a rebuild
	// timer. Only repository metadata requires rebuilding the search keys.
	tick         *time.Timer
	rebuildTimer *time.Timer
	rebuildKeys  bool
	lastRebuild  time.Time
	// pathIdx and wtIdx find a repository by its path and by one of its
	// worktrees' paths without a scan of every repository; nil means rebuild.
	pathIdx map[string]int32
	wtIdx   map[string]int32
	// layoutDefaulted says the commit detail has been given its first layout.
	layoutDefaulted bool
	// recentPick is the dialog that lists the recent repositories about to be
	// added; nil while it is shut.
	recentPick *workbenchRecentPick
	// sync is the running or last fetch or pull of several repositories.
	sync *workbenchSync
	// detailsAnim eases the width of the details while they shut or open beside
	// the table; detailsOpenPx is the width they open to.
	detailsAnim    *ui.Animated
	detailsSliding *ui.Signal[bool]
	detailsRoom    ui.Reader[ui.Size]
	// listSize is the list card's own size, which the table's columns are chosen
	// for: its share of the window is only an estimate, off by the margins, the
	// rails of collapsed panes and the panes that open beside it.
	listSize      ui.Reader[ui.Size]
	measuredAt    wbMeasure
	splitAnim     *ui.Animated
	split         wbSplitMove
	detailsOpenPx float32
	// multi shows checkboxes on the repositories; picked holds the checked ones
	// by repository id.
	multi  bool
	picked map[string]bool
	scan   *workbenchScan
	mem    workbenchMemory
	store  *workbench.Store
	config workbench.Config
	git    workbench.Git
	// slowFiles and slowLog delay the "Reading…" notices of the details pane.
	slowFiles, slowLog        wbSlow
	sched                     *workbench.Scheduler
	reads                     map[string]*wbRead
	waiting                   []*wbRead
	front                     map[string]workbench.Priority
	firstVisible, lastVisible int

	// fast runs what a click waits for, apart from the background scans, which
	// can hold every worker of sched for as long as a slow repository takes.
	fast *workbench.Scheduler

	// repos is owned by the UI thread. Background reads send their answer back
	// through a.update, so nothing here is shared with another goroutine.
	repos   []workbench.Repo
	index   *workbench.Index
	results workbench.Results
	// positions let a row look its live data up by identity, since the index
	// is rebuilt when a read finishes and a row is made only once.
	byWorktree map[workbenchKey][2]int32
	byBranch   map[workbenchKey][2]int32
	byRepo     map[string]int32
	qualifiers map[string]string

	items         []workbenchItem
	itemsOK       bool
	foldQuery     string
	foldedMatches map[workbenchKey]bool
	list          listState

	// What a branch looks like next to the default branch is read only for the
	// branches that are on screen (see wantBranchData), never for all of them.
	wantBranches func()
	baseQueued   map[string]bool
	baseFailed   map[string]bool
	baseReload   map[string]bool
	diffs        map[workbenchKey]wbDiff
	diffQueued   map[workbenchKey]bool
	// details are the history and changed files of the rows looked at lately.
	details map[workbenchKey]*wbDetail
	logs    map[workbenchKey]*wbLog
	// The reads for the chosen row, which one context cancels when another row
	// is chosen or the tab is hidden.
	detailKey              workbenchKey
	detailCtx              context.Context
	detailCancel           context.CancelFunc
	detailFiles, detailLog bool
	logList                listState
	// linked counts the search results that are linked worktrees, not a
	// repository's own folder.
	linked int
	// topHeight is the height of the details above the history; autoTop is the
	// height that fits their content, which topHeight follows until dragged.
	topHeight, autoTop float32
	// filterOpen shows the filter dialog; filterDraft holds its choices.
	filterOpen bool
	// cv is the commit whose diff is open beside the history, nil when none.
	cv *wbCommitView
	// listBeforeDiff is the list's width to give back when the diff closes.
	listBeforeDiff float32
	// nickFor is the repository the nickname dialog is about; nickText is what
	// is typed and nickErr what is wrong with it.
	nickFor, nickText, nickErr string
	nickOpen                   bool
	filterDraft                wbFilterDraft
	// filesOpen is the changed-files list the user opened or closed, by whether
	// it is a branch's; unset follows the default.
	filesOpen map[bool]bool
	logSel    int
	// logFilter is the text the history is narrowed by ("@name" for an author),
	// logFilterDraft what is typed, logFilterOpen whether the field shows; trace
	// is the branch lit in the history; logEpoch counts the changes that make
	// every history read again, so a read begun before one is dropped.
	logFilter, logFilterDraft string
	logFilterOpen             bool
	trace                     graphTraceState
	logEpoch                  int
	// historyMax is the history shown alone; beforeHistoryMax is how the list and
	// the details stood before.
	historyMax       bool
	beforeHistoryMax struct{ list, info bool }
	sel              int
	loaded           time.Time
	// saveTimer waits for reads to settle before the cache is written.
	saveTimer *time.Timer
	// saveWG joins detached cache writes when the page closes for good.
	saveWG sync.WaitGroup
	adding bool
}

func newWorkbenchState(mem workbenchMemory) *workbenchState {
	if mem.expanded == nil {
		mem.expanded = map[string]bool{}
	}
	if mem.diffPercent <= 0 {
		mem.diffPercent = 42
	}
	if mem.listPercent <= 0 {
		mem.listPercent = 68
	}
	o := newOverviewState()
	o.all = true
	return &workbenchState{groups: o, timelineSplit: 52, mem: mem, sel: -1, baseQueued: map[string]bool{}, baseFailed: map[string]bool{},
		baseReload: map[string]bool{}, diffQueued: map[workbenchKey]bool{}}
}

// ---- Tab ----------------------------------------------------------------

// showWorkbench shows the one Workbench page: the tab that already holds it, or
// a new one. It reads no repository itself, so the repository cap does not apply.
func (s *shell) showWorkbench() {
	for i, t := range s.tabs {
		if t.isWorkbench() {
			s.activate(i)
			return
		}
	}
	t := s.newTab("")
	t.app.workbench = newWorkbenchState(s.workbenchMemory)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
}

// workbenchShown runs when the tab comes to the front: it paints the cache at
// once and reads what has gone stale in the background.
func (a *app) workbenchShown() {
	w := a.workbench
	if w == nil {
		return
	}
	if w.store == nil {
		w.store = workbench.NewStore(a.dataDir())
		w.config = w.store.LoadConfig()
		w.groups.config = loadOverviewConfig(a.dataDir())
		a.importWorkbenchGroups(w)
		w.groups.all = w.groups.config.byID(w.groups.config.Active) == nil
		w.indexGroupPaths()
		w.groups.syncRange()
		w.repos = workbench.Merge(w.config, w.store.LoadCache().Repos)
		w.pathIdx, w.wtIdx = nil, nil
		w.rebuild()
	}
	if a.overview != nil {
		a.resumeTimeline()
		return
	}
	w.ensureScheduler()
	w.visible = true
	a.armWorkbenchTick(w)
	// Every git command the tab runs is written in the command log, which the
	// bottom bar opens.
	if a.commandLog == nil {
		a.attachRepositoryCommandLog(repository.NewCommandLog())
	}
	log := a.commandLog
	w.git.OnCommand = func(command string) func(string, bool) { return log.Begin(command) }
	w.wantBranches = a.wantBranchData
	// The first repository is opened each time the page is entered, so what it
	// holds is in view at once.
	if !w.filtering() {
		for _, item := range w.nodes() {
			if item.key.kind == wbRepo {
				w.mem.expanded[item.key.expandID()] = true
				w.itemsOK = false
				break
			}
		}
	}
	a.refreshWorkbench(false)
	a.wantBranchData()
}

// workbenchHidden runs when another tab comes to the front. A hidden Workbench
// does no work and keeps only what it needs to paint again: running reads are
// cancelled, queued ones dropped, and the row lists are rebuilt on return.
func (a *app) workbenchHidden() {
	if a.overview != nil && a.workbench != nil {
		a.pauseTimeline()
		return
	}
	w := a.workbench
	if w == nil || w.sched == nil {
		return
	}
	w.closeScan()
	w.visible = false
	if w.tick != nil {
		w.tick.Stop()
	}
	if w.cv != nil {
		a.closeWorkbenchDiff(w)
	}
	w.reads, w.waiting, w.front = nil, nil, nil
	if w.rebuildTimer != nil {
		w.rebuild()
	}
	w.sched.Reset()
	w.fast.Reset()
	w.clearRefreshing()
	w.itemsOK, w.items = false, nil
	w.baseQueued, w.diffQueued, w.diffs = map[string]bool{}, map[workbenchKey]bool{}, nil
	w.details, w.logs = nil, nil
	if w.detailCancel != nil {
		w.detailCancel()
	}
	w.detailKey, w.resumeLog, w.detailCtx = workbenchKey{}, workbenchKey{}, nil
	a.saveWorkbenchNow()
}

// stopWorkbench ends the page for good, remembering what to reopen with.
func (a *app) stopWorkbench() {
	w := a.workbench
	if w == nil {
		return
	}
	w.closeScan()
	w.stopSync()
	if w.cv != nil {
		a.closeWorkbenchCommit(w)
	}
	a.stopOverview()
	w.visible = false
	if w.tick != nil {
		w.tick.Stop()
	}
	if w.sched != nil {
		w.cancelRebuild()
		w.reads, w.waiting, w.front = nil, nil, nil
		w.sched.Close()
		w.sched.Wait()
	}
	if w.fast != nil {
		w.fast.Close()
		w.fast.Wait()
	}
	a.saveWorkbench(true)
	if w.saveTimer != nil {
		w.saveTimer.Stop()
	}
	if a.workbenchRemember != nil {
		a.workbenchRemember(w.mem)
	}
}

func (w *workbenchState) ensureScheduler() {
	if w.sched == nil {
		// Keep the existing three readers on smaller machines. Leave CPU
		// capacity for the UI and the separate queue serving the selected row.
		workers := min(6, max(3, runtime.GOMAXPROCS(0)/2))
		w.sched = workbench.NewScheduler(workers, workbenchMaxQueued)
	}
	if w.fast == nil {
		w.fast = workbench.NewScheduler(2, 64)
	}
}

func (w *workbenchState) clearRefreshing() {
	for i := range w.repos {
		w.repos[i].Meta.Refreshing = false
		for j := range w.repos[i].Worktrees {
			w.repos[i].Worktrees[j].Status.Refreshing = false
		}
	}
}

// ---- Index and search ------------------------------------------------------

// rebuild makes a new index after the repositories changed, then repeats the
// search so the tree follows.
func (w *workbenchState) rebuild() {
	w.cancelRebuild()
	w.lastRebuild = time.Now()
	repos := w.scopedRepos()
	w.index = workbench.Reindex(w.index, repos, workbenchTTL)
	_, wtCount, brCount := w.index.Counts()
	w.qualifiers = workbenchQualifiers(repos)
	w.byWorktree = make(map[workbenchKey][2]int32, wtCount)
	w.byBranch = make(map[workbenchKey][2]int32, brCount)
	w.byRepo = make(map[string]int32, len(repos))
	for ri := range repos {
		repo := &repos[ri]
		w.byRepo[repo.ID] = int32(ri)
		for wi := range repo.Worktrees {
			w.byWorktree[workbenchKey{repo.ID, repo.Worktrees[wi].Path, wbWorktree}] = [2]int32{int32(ri), int32(wi)}
		}
		for bi := range repo.Branches {
			w.byBranch[workbenchKey{repo.ID, repo.Branches[bi].Name, wbBranch}] = [2]int32{int32(ri), int32(bi)}
		}
	}
	w.search()
}

func (w *workbenchState) filter() workbench.Filter {
	return w.mem.flt.filter(w.mem.repoScope, time.Now().Unix())
}

// filtering says that the search or a filter narrows the tree: then only what
// matches is listed, and every heading above a match is open so it can be seen.
func (w *workbenchState) filtering() bool {
	return strings.TrimSpace(w.mem.query) != "" || w.mem.flt.active()
}

// search runs the query against the in-memory index. It touches no disk and no
// process, so it runs on every keystroke.
func (w *workbenchState) search() {
	if w.index == nil {
		return
	}
	if w.foldQuery != w.mem.query {
		w.foldQuery = w.mem.query
		clear(w.foldedMatches)
	}
	w.index.Search(w.mem.query, w.filter(), &w.results)
	// A filter keeps only repositories that hold a match; a search word also
	// keeps the repositories it names.
	if w.mem.flt.active() {
		w.results.Repos = w.results.Repos[:0]
	}
	if w.filtering() {
		seen := make(map[int32]bool, len(w.results.Repos))
		for _, pos := range w.results.Repos {
			seen[pos] = true
		}
		add := func(pos int32) {
			if !seen[pos] {
				w.results.Repos = append(w.results.Repos, pos)
				seen[pos] = true
			}
		}
		for _, i := range w.results.Worktrees {
			add(w.index.RepoOfWorktree(i))
		}
		for _, i := range w.results.Branches {
			add(w.index.RepoOfBranch(i))
		}
	}
	w.sortResults()
	// The Worktrees tab counts only the worktrees added to a repository.
	w.linked = 0
	for _, i := range w.results.Worktrees {
		if _, wt := w.index.Worktree(i); !wt.Main {
			w.linked++
		}
	}
	w.relist()
}

// relist builds the tree again from the last search, keeping the chosen row.
func (w *workbenchState) relist() {
	w.itemsOK = false
	w.restoreSelection()
	w.front = nil
	if w.wantBranches != nil {
		w.wantBranches()
	}
}

// expanded says whether a heading shows what is under it. A heading the user
// opened or closed keeps that; otherwise a repository starts closed (unless it
// is the only one), its worktrees open and its branches closed.
func (w *workbenchState) expanded(key workbenchKey) bool {
	if w.filtering() {
		return !w.foldedMatches[key]
	}
	if open, ok := w.mem.expanded[key.expandID()]; ok {
		return open
	}
	return key.kind == wbRepo && len(w.repos) == 1
}

// toggle opens or closes a heading.
func (w *workbenchState) toggle(key workbenchKey) {
	if !key.isGroup() {
		return
	}
	if w.filtering() {
		if w.foldedMatches == nil {
			w.foldedMatches = make(map[workbenchKey]bool)
		}
		w.foldedMatches[key] = !w.foldedMatches[key]
	} else {
		w.mem.expanded[key.expandID()] = !w.expanded(key)
	}
	w.relist()
}

// nodes are the rows of the tree, built when it is looked at and kept until the
// next search or toggle.
func (w *workbenchState) nodes() []workbenchItem {
	if w.index == nil {
		return nil
	}
	if w.itemsOK {
		return w.items
	}
	if w.mem.view != 0 {
		items := w.items[:0]
		if w.mem.view == wbWorktree {
			for _, i := range w.results.Worktrees {
				repo, wt := w.index.Worktree(i)
				if wt.Main {
					continue // a repository's own folder is the repository, not a worktree of it
				}
				items = append(items, workbenchItem{key: workbenchKey{repo.ID, wt.Path, wbWorktree}})
			}
		} else {
			for _, i := range w.results.Branches {
				repo, b := w.index.Branch(i)
				items = append(items, workbenchItem{key: workbenchKey{repo.ID, b.Name, wbBranch}})
			}
		}
		w.items, w.itemsOK = items, true
		return items
	}
	type hits struct{ worktrees, branches []int32 }
	byRepo := make(map[int32]*hits, len(w.results.Repos))
	var order []int32
	touch := func(pos int32) *hits {
		h := byRepo[pos]
		if h == nil {
			h = &hits{}
			byRepo[pos] = h
			order = append(order, pos)
		}
		return h
	}
	// Repositories come in the order their best match ranks: worktrees first,
	// since those are what the user is working in.
	for _, i := range w.results.Worktrees {
		h := touch(w.index.RepoOfWorktree(i))
		// The repository's own folder is the repository, not a worktree of it:
		// it stays on the repository's row and only linked ones are listed.
		if _, wt := w.index.Worktree(i); wt.Main {
			continue
		}
		h.worktrees = append(h.worktrees, i)
	}
	for _, i := range w.results.Branches {
		h := touch(w.index.RepoOfBranch(i))
		h.branches = append(h.branches, i)
	}
	if !w.filtering() {
		// Nothing narrows the tree: every repository is listed, in the order
		// they were added, even one that has nothing read yet.
		order = append(order[:0], w.results.Repos...)
	} else {
		// Keep direct path hits, including repositories that could not be read.
		for _, i := range w.results.Repos {
			touch(i)
		}
	}
	// Under a sort column the repositories follow it, whatever order they were
	// first touched in.
	w.sortRepoPositions(order)
	// Pinned repositories come first, each group in the order it already has.
	sort.SliceStable(order, func(i, j int) bool {
		return w.index.RepoAt(order[i]).Pinned && !w.index.RepoAt(order[j]).Pinned
	})
	// Repositories that cannot be read go last, each group in its own order.
	sort.SliceStable(order, func(i, j int) bool {
		return !workbenchBroken(w.index.RepoAt(order[i])) && workbenchBroken(w.index.RepoAt(order[j]))
	})
	items := w.items[:0]
	for _, pos := range order {
		repo := w.index.RepoAt(pos)
		h := byRepo[pos]
		if h == nil {
			h = &hits{}
		}
		repoKey := workbenchKey{repo.ID, "", wbRepo}
		items = append(items, workbenchItem{key: repoKey, count: len(h.worktrees) + len(h.branches)})
		if !w.expanded(repoKey) {
			continue
		}
		for _, i := range h.worktrees {
			_, wt := w.index.Worktree(i)
			items = append(items, workbenchItem{key: workbenchKey{repo.ID, wt.Path, wbWorktree}})
		}
		for _, i := range h.branches {
			_, b := w.index.Branch(i)
			items = append(items, workbenchItem{key: workbenchKey{repo.ID, b.Name, wbBranch}})
		}
	}
	w.items, w.itemsOK = items, true
	return items
}

// restoreSelection keeps the chosen row on the same thing while rows move: the
// choice is remembered by identity, and the index follows it.
func (w *workbenchState) restoreSelection() {
	items := w.nodes()
	w.sel = -1
	if len(items) == 0 {
		return
	}
	for i, item := range items {
		if item.key == w.mem.selected {
			w.sel = i
			return
		}
	}
	w.sel = 0
}

func (w *workbenchState) choose(row int) {
	items := w.nodes()
	if row >= 0 && row < len(items) {
		w.mem.selected = items[row].key
		w.front = nil
		if w.wantBranches != nil {
			w.wantBranches()
		}
	}
}

func (w *workbenchState) counts() (repos, worktrees, branches int) {
	if w.index == nil {
		return 0, 0, 0
	}
	return w.index.Counts()
}

// worktreeAt, branchAt and repoAt find live data by identity. A row that has
// since left the index reports false.
func (w *workbenchState) worktreeAt(key workbenchKey) (*workbench.Repo, *workbench.Worktree, bool) {
	pos, ok := w.byWorktree[key]
	if !ok || w.index == nil {
		return nil, nil, false
	}
	repo := w.index.Repo(pos[0])
	return repo, &repo.Worktrees[pos[1]], true
}

func (w *workbenchState) branchAt(key workbenchKey) (*workbench.Repo, *workbench.Branch, bool) {
	pos, ok := w.byBranch[key]
	if !ok || w.index == nil {
		return nil, nil, false
	}
	repo := w.index.Repo(pos[0])
	return repo, &repo.Branches[pos[1]], true
}

func (w *workbenchState) repoAt(id string) (*workbench.Repo, bool) {
	pos, ok := w.byRepo[id]
	if !ok || w.index == nil {
		return nil, false
	}
	return w.index.Repo(pos), true
}

func (w *workbenchState) repoIndexByPath(path string) int {
	w.indexPaths()
	if i, ok := w.pathIdx[path]; ok && int(i) < len(w.repos) && w.repos[i].Path == path {
		return int(i)
	}
	// Not indexed: the list changed without the index hearing of it.
	for i := range w.repos {
		if w.repos[i].Path == path {
			w.pathIdx, w.wtIdx = nil, nil
			return i
		}
	}
	return -1
}

// ---- Reading Git ---------------------------------------------------------

// refreshWorkbench reads what is missing or stale. force reads everything.
func (a *app) refreshWorkbench(force bool) {
	a.refreshWorkbenchWith(force, workbench.PriorityVisible, 0)
}

// armWorkbenchTick schedules the next silent refresh.
func (a *app) armWorkbenchTick(w *workbenchState) {
	if w.tick != nil {
		w.tick.Stop()
	}
	w.tick = safeAfterFunc(workbenchAutoRefresh, func() {
		a.update(func() {
			if a.workbench != w || !w.visible {
				return
			}
			// Quiet: background priority, no spinners, only what is nearly stale
			// is read, and the user's own reads go first.
			a.refreshWorkbenchWith(false, workbench.PriorityBackground, 45)
			a.armWorkbenchTick(w)
		})
	})
}

// refreshWorkbenchWith is refreshWorkbench at a priority; slack counts a read
// as stale that many seconds early.
func (a *app) refreshWorkbenchWith(force bool, repoPriority workbench.Priority, slack int64) {
	w := a.workbench
	if w == nil || w.sched == nil {
		return
	}
	a.updateWorkbenchViewport(w)
	now := time.Now().Unix() + slack
	if force {
		// An explicit refresh must include changes made since an in-flight
		// read began. A scroll only promotes existing reads.
		for key := range w.reads {
			w.cancelRead(key)
		}
		w.waiting = nil
		w.clearRefreshing()
		clear(w.baseFailed)
		w.diffs, w.details, w.logs = nil, nil, nil
		w.detailKey = workbenchKey{}
		for i := range w.repos {
			w.baseReload[w.repos[i].Path] = true
		}
	}
	for i := range w.repos {
		repo := &w.repos[i]
		if !w.inGroup(repo.Path) {
			continue
		}
		if force || repo.Meta.State(now, workbenchTTL) != workbench.StateFresh {
			priority := workbench.PriorityBackground
			if repoPriority != workbench.PriorityBackground {
				priority = w.readPriority(repo.Path)
			}
			a.queueWorkbenchRepo(repo.Path, priority)
			continue
		}
		for j := range repo.Worktrees {
			wt := &repo.Worktrees[j]
			if wt.Missing || wt.Bare || !w.statusWanted(repo, wt) {
				continue
			}
			if wt.Status.State(now, workbenchTTL) != workbench.StateFresh {
				a.queueWorkbenchStatus(wt.Path, workbench.PriorityBackground)
			}
		}
	}
	w.loaded = time.Now()
}

func (w *workbenchState) findWorktreeByPath(path string) (*workbench.Repo, *workbench.Worktree) {
	w.indexPaths()
	if i, ok := w.wtIdx[path]; ok && int(i) < len(w.repos) {
		for j := range w.repos[i].Worktrees {
			if w.repos[i].Worktrees[j].Path == path {
				return &w.repos[i], &w.repos[i].Worktrees[j]
			}
		}
	}
	for i := range w.repos {
		for j := range w.repos[i].Worktrees {
			if w.repos[i].Worktrees[j].Path == path {
				w.pathIdx, w.wtIdx = nil, nil
				return &w.repos[i], &w.repos[i].Worktrees[j]
			}
		}
	}
	return nil, nil
}

// indexPaths makes the path lookups if they are not there. They are dropped
// whenever repositories come or go and rebuilt on the next lookup, and a
// repository whose worktrees were read again updates its own entries.
func (w *workbenchState) indexPaths() {
	if w.pathIdx != nil {
		return
	}
	w.pathIdx = make(map[string]int32, len(w.repos))
	w.wtIdx = make(map[string]int32, len(w.repos))
	for i := range w.repos {
		w.pathIdx[w.repos[i].Path] = int32(i)
		for j := range w.repos[i].Worktrees {
			w.wtIdx[w.repos[i].Worktrees[j].Path] = int32(i)
		}
	}
}

func (w *workbenchState) cancelRebuild() {
	if w.rebuildTimer != nil {
		w.rebuildTimer.Stop()
		w.rebuildTimer = nil
	}
	w.rebuildKeys = false
}

// Coalesce bursts. Status updates only need the current keys to be searched
// again, while a changed repository listing takes precedence over that work.
func (a *app) scheduleWorkbenchRebuild(w *workbenchState, keys bool) {
	w.rebuildKeys = w.rebuildKeys || keys
	if w.rebuildTimer != nil {
		return
	}
	apply := func() {
		w.rebuildTimer = nil
		if w.rebuildKeys {
			w.rebuild()
		} else {
			w.lastRebuild = time.Now()
			w.search()
		}
	}
	if len(w.repos) < 100 || time.Since(w.lastRebuild) > workbenchRebuildDelay {
		apply()
		return
	}
	gen := w.sched.Gen()
	w.rebuildTimer = safeAfterFunc(workbenchRebuildDelay, func() {
		a.update(func() {
			if a.workbenchCurrent(w, gen) && w.rebuildTimer != nil {
				apply()
			}
		})
	})
}

func (a *app) workbenchCurrent(w *workbenchState, gen uint64) bool {
	return a.workbench == w && w.sched != nil && w.sched.Valid(gen)
}

func (a *app) finishWorkbenchRepo(w *workbenchState, gen uint64, path string, data workbench.RepoData, err error) {
	if !a.workbenchCurrent(w, gen) {
		return
	}
	i := w.repoIndexByPath(path)
	if i < 0 {
		return
	}
	old := w.repos[i]
	if err != nil {
		old.Meta.Refreshing = false
		if !errors.Is(err, context.Canceled) {
			old.Meta.Failed(workbenchErrorText(err), errors.Is(err, context.DeadlineExceeded))
		}
		w.repos[i] = old
		a.scheduleWorkbenchRebuild(w, true)
		a.afterWorkbenchChange(w)
		return
	}
	statuses := make(map[string]workbench.Status, len(old.Worktrees))
	for _, wt := range old.Worktrees {
		statuses[wt.Path] = wt.Status
	}
	for j := range data.Worktrees {
		if status, ok := statuses[data.Worktrees[j].Path]; ok {
			data.Worktrees[j].Status = status
		}
	}
	// The numbers against the default branch stay on screen until read again.
	known := make(map[string]workbench.Branch, len(old.Branches))
	for _, b := range old.Branches {
		known[b.Name] = b
	}
	for j := range data.Branches {
		if b, ok := known[data.Branches[j].Name]; ok {
			data.Branches[j].BaseAhead, data.Branches[j].BaseBehind, data.Branches[j].BaseAt = b.BaseAhead, b.BaseBehind, b.BaseAt
		}
	}
	w.baseReload[old.Path] = true
	fresh := workbench.Repo{ID: data.ID, Path: old.Path, Name: old.Name, Nick: old.Nick, Pinned: old.Pinned, Bare: data.Bare, Base: old.Base,
		Worktrees: data.Worktrees, Branches: data.Branches}
	fresh.Meta.Succeeded(time.Now().Unix())
	fresh.Link()
	w.indexPaths()
	for _, wt := range old.Worktrees {
		delete(w.wtIdx, wt.Path)
	}
	w.repos[i] = fresh
	for _, wt := range fresh.Worktrees {
		w.wtIdx[wt.Path] = int32(i)
	}
	// Publish the first selected row immediately. Other discoveries share
	// a batched rebuild. Replace the temporary path ID with the Git ID.
	if w.mem.selected.repo == old.ID {
		w.mem.selected.repo = fresh.ID
	}
	if old.Meta.At == 0 && w.readPriority(path) == workbench.PrioritySelected {
		w.rebuild()
	} else {
		a.scheduleWorkbenchRebuild(w, true)
	}
	a.updateWorkbenchViewport(w)
	for j := range fresh.Worktrees {
		wt := &w.repos[i].Worktrees[j]
		if wt.Missing || wt.Bare || !w.statusWanted(&w.repos[i], wt) {
			continue
		}
		a.queueWorkbenchStatus(wt.Path, workbench.PriorityBackground)
	}
	a.afterWorkbenchChange(w)
}

func (a *app) finishWorkbenchStatus(w *workbenchState, gen uint64, path string, status workbench.Status, err error) {
	if !a.workbenchCurrent(w, gen) {
		return
	}
	_, wt := w.findWorktreeByPath(path)
	if wt == nil {
		return
	}
	if err == nil {
		wt.Status = status
	} else {
		wt.Status.Refreshing = false
		if !errors.Is(err, context.Canceled) {
			wt.Status.Failed(workbenchErrorText(err), errors.Is(err, context.DeadlineExceeded))
		}
	}
	if w.readsAllStatus() || w.mem.query != "" {
		a.scheduleWorkbenchRebuild(w, false)
	}
	a.afterWorkbenchChange(w)
}

func workbenchErrorText(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return tr("Folder no longer exists")
	case errors.Is(err, workbench.ErrNotRepository), errors.Is(err, repository.ErrNotRepository):
		return tr("Not a Git repository")
	case errors.Is(err, context.DeadlineExceeded):
		return tr("Timed out")
	case errors.Is(err, workbench.ErrOutputTooLarge):
		return tr("Too much output to read")
	}
	return safeError(err)
}

// afterWorkbenchChange schedules a cache write once reads settle.
func (a *app) afterWorkbenchChange(w *workbenchState) {
	if w.saveTimer != nil {
		w.saveTimer.Stop()
	}
	w.saveTimer = safeAfterFunc(workbenchSaveDelay, func() {
		a.update(func() {
			if a.workbench == w {
				a.saveWorkbenchNow()
			}
		})
	})
}

// saveWorkbenchNow writes the cache from a copy, off the UI thread.
func (a *app) saveWorkbenchNow() { a.saveWorkbench(false) }

// saveWorkbench writes the cache from a copy; wait holds the caller until the
// file is written, for the page closing.
func (a *app) saveWorkbench(wait bool) {
	w := a.workbench
	if w == nil || w.store == nil {
		return
	}
	if w.saveTimer != nil {
		w.saveTimer.Stop()
		w.saveTimer = nil
	}
	cache := workbench.Cache{SavedAt: time.Now().Unix(), Repos: workbench.CloneRepos(w.repos)}
	store := w.store
	if wait {
		w.saveWG.Wait()
		_ = store.SaveCache(cache)
		return
	}
	w.saveWG.Add(1)
	go func() {
		defer w.saveWG.Done()
		defer a.recoverBackground()
		_ = store.SaveCache(cache)
	}()
}

// ---- Choosing repositories ------------------------------------------------

func (a *app) saveWorkbenchConfig(w *workbenchState) {
	if err := w.store.SaveConfig(w.config); err != nil {
		a.notifyError(err)
	}
}

// addWorkbenchPaths keeps repositories in Workbench and reads them.
func (a *app) addWorkbenchPaths(w *workbenchState, paths []string) int {
	added := w.config.AddPaths(paths)
	if len(added) == 0 {
		return 0
	}
	for _, r := range added {
		w.repos = append(w.repos, workbench.Repo{ID: r.Path, Path: r.Path})
	}
	w.pathIdx, w.wtIdx = nil, nil
	a.saveWorkbenchConfig(w)
	w.rebuild()
	w.ensureScheduler()
	a.updateWorkbenchViewport(w)
	for _, r := range added {
		a.queueWorkbenchRepo(r.Path, w.readPriority(r.Path))
	}
	return len(added)
}

// importWorkbenchRecents adds the local repositories from the recent history.
func (a *app) importWorkbenchRecents() {
	w := a.workbench
	if w == nil || w.store == nil {
		return
	}
	local, _ := a.followableRecents()
	pick := &workbenchRecentPick{}
	for _, repo := range local {
		clean := workbench.CleanPath(repo.Path)
		if clean == "" || w.repoIndexByPath(clean) >= 0 || w.hasRepoID(clean) {
			pick.existing++
			continue
		}
		pick.choices = append(pick.choices, &scanChoice{id: clean, path: clean, selected: true})
	}
	if len(pick.choices) == 0 {
		a.notify("info", tr("Nothing to add"), tr("Every recent repository is already in Workbench."))
		return
	}
	// What is about to come in is shown first, and added once it is confirmed.
	w.recentPick = pick
}

// addWorkbenchFolder asks for a folder and keeps it once Git says it is a
// repository.
func (a *app) addWorkbenchFolder() {
	w := a.workbench
	if w == nil || w.store == nil || w.adding {
		return
	}
	w.adding = true
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Add a repository folder"),
		ButtonLabel: tr("Add"),
		Directory:   true,
	}
	git := w.git
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		path, root := "", ""
		if err == nil && len(paths) > 0 {
			path = workbench.CleanPath(paths[0])
			ctx, cancel := context.WithTimeout(context.Background(), workbenchRepoTimeout)
			data, readErr := git.ReadRepo(ctx, path)
			cancel()
			err = readErr
			if readErr == nil && len(data.Worktrees) > 0 {
				root = path
			}
		}
		a.update(func() {
			if a.workbench != w {
				return
			}
			w.adding = false
			switch {
			case path == "" && err == nil:
				// The chooser was cancelled.
			case err != nil:
				a.notify("error", tr("Cannot add this folder"), workbenchErrorText(err))
			case root != "":
				a.addWorkbenchPaths(w, []string{root})
			}
		})
	}()
}

// Apply a multi-selection with one config write, cache cleanup and rebuild.
func (a *app) removeWorkbenchRepos(w *workbenchState, remove map[string]bool) {
	removed := w.config.RemovePaths(remove)
	if len(removed) == 0 {
		return
	}
	a.saveWorkbenchConfig(w)
	a.scheduleRepositoryCacheCleanupKeeping(true, removed...)
	w.repos = slices.DeleteFunc(w.repos, func(repo workbench.Repo) bool {
		if !remove[repo.Path] {
			return false
		}
		if w.sched != nil {
			w.cancelRead("repo:" + repo.Path)
			for _, wt := range repo.Worktrees {
				w.cancelRead("wt:" + wt.Path)
			}
		}
		return true
	})
	a.refillWorkbenchReads(w)
	w.pathIdx, w.wtIdx = nil, nil
	if w.mem.repoScope != "" && !w.hasRepoID(w.mem.repoScope) {
		w.mem.repoScope = ""
	}
	w.rebuild()
	a.afterWorkbenchChange(w)
}

func (w *workbenchState) hasRepoID(id string) bool {
	for i := range w.repos {
		if w.repos[i].ID == id {
			return true
		}
	}
	return false
}

// ---- Opening ---------------------------------------------------------------

// openWorkbenchWorktree opens a worktree in a tab, or brings its tab forward.
func (a *app) openWorkbenchWorktree(wt *workbench.Worktree) {
	switch {
	case wt == nil:
		return
	case wt.Missing:
		a.notify("error", tr("Folder is missing"), trf("%s is no longer on the disk.", wt.Path))
	case wt.Bare:
		a.notify("info", tr("Bare repository"), tr("A bare repository has no working directory to open."))
	case a.openTab != nil:
		a.openTab(wt.Path, openGitOnly)
	}
}

// activateWorkbenchRow is what Enter does on a row: open a heading or close it,
// open a worktree's folder in a tab, or take a branch to the worktree that has it.
func (a *app) activateWorkbenchRow(w *workbenchState, key workbenchKey) {
	switch key.kind {
	case wbRepo:
		w.toggle(key)
	case wbWorktree:
		if _, wt, ok := w.worktreeAt(key); ok {
			a.openWorkbenchWorktree(wt)
		}
	case wbBranch:
		repo, branch, ok := w.branchAt(key)
		if !ok {
			return
		}
		if branch.WT >= 0 && int(branch.WT) < len(repo.Worktrees) {
			a.openWorkbenchWorktree(&repo.Worktrees[branch.WT])
			return
		}
		a.notify("info", tr("Branch is not checked out"),
			trf("No worktree has %s checked out in %s.", branch.Name, repo.DisplayName()))
	}
}

// workbenchStatusLabel is what a worktree's status column says. A status that
// is old, failed or not read is never shown as a confirmed clean one.
func workbenchStatusLabel(status workbench.Status, now int64) string {
	text := ""
	switch status.State(now, workbenchTTL) {
	case workbench.StateUnknown:
		text = "—"
	case workbench.StateFresh:
		text = workbenchChangeText(status)
	case workbench.StateStale:
		text = workbenchChangeText(status) + " ◷"
	case workbench.StateFailed:
		text = "⚠ " + status.Err
		if status.At != 0 {
			text = workbenchChangeText(status) + " ⚠"
		}
	case workbench.StateTimedOut:
		text = "⚠ " + tr("Timed out")
	}
	if status.Refreshing {
		text += " ↻"
	}
	return strings.TrimSpace(text)
}

func workbenchChangeText(status workbench.Status) string {
	if status.Dirty() == 0 {
		return tr("Clean")
	}
	return "● " + strconv.Itoa(int(status.Dirty()))
}

// workbenchQualifiers adds the shortest distinguishing parent suffix only
// for repeated display names. Count suffixes a level at a time so even a
// collection of identically named clones avoids pairwise comparisons.
func workbenchQualifiers(repos []workbench.Repo) map[string]string {
	labels := map[string]string{}
	first := make(map[string]int, len(repos))
	duplicates := map[string][]int{}
	for i := range repos {
		name := repos[i].DisplayName()
		if j, ok := first[name]; ok {
			if duplicates[name] == nil {
				duplicates[name] = []int{j}
			}
			duplicates[name] = append(duplicates[name], i)
		} else {
			first[name] = i
		}
	}
	type candidate struct{ id, path, parent, suffix string }
	for _, group := range duplicates {
		pending := make([]candidate, 0, len(group))
		for _, i := range group {
			r := &repos[i]
			pending = append(pending, candidate{id: r.ID, path: r.Path, parent: filepath.Dir(r.Path)})
		}
		counts := make(map[string]int, len(group))
		for len(pending) > 0 {
			clear(counts)
			next := pending[:0]
			for _, c := range pending {
				parent := filepath.Dir(c.parent)
				if parent == c.parent {
					labels[c.id] = c.path
					continue
				}
				c.suffix = filepath.Join(filepath.Base(c.parent), c.suffix)
				c.parent = parent
				counts[c.suffix]++
				next = append(next, c)
			}
			pending = next[:0]
			for _, c := range next {
				if counts[c.suffix] == 1 {
					labels[c.id] = c.suffix
				} else {
					pending = append(pending, c)
				}
			}
		}
	}
	return labels
}

// workbenchShortPath shortens a folder for a list: the home folder is "~" and
// only the last folders are kept. The whole path stays in the tooltip.
func workbenchShortPath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != string(filepath.Separator) {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			path = "~" + string(filepath.Separator) + rest
		} else if path == home {
			return "~"
		}
	}
	parts := strings.Split(path, string(filepath.Separator))
	const keep = 3
	if len(parts) > keep+1 {
		return "…" + string(filepath.Separator) + strings.Join(parts[len(parts)-keep:], string(filepath.Separator))
	}
	return path
}

// workbenchBroken says the repository could not be read: its folder is gone or
// it is no longer a repository. Those rows sort below the working ones.
func workbenchBroken(r *workbench.Repo) bool {
	return r.Meta.Err != "" && len(r.Worktrees) == 0
}

func (w *workbenchState) currentKey() workbenchKey {
	if rows := w.nodes(); w.sel >= 0 && w.sel < len(rows) {
		return rows[w.sel].key
	}
	return workbenchKey{}
}

// ---- Branch numbers ---------------------------------------------------------

// wbDiff is how much the selected branch changes against the default branch.
type wbDiff struct {
	size workbench.DiffSize
	at   int64
	bad  bool
}

// workbenchDiffLimit bounds how many branches keep a diff size.
const workbenchDiffLimit = 64

// wantBranchData reads what the branch rows on screen need: for each repository
// whose branches are listed, how far they are from the default branch (one Git
// call per repository), and for the chosen branch, how many files it changes.
// Nothing is read for a branch nobody looks at.
func (a *app) wantBranchData() {
	w := a.workbench
	if w == nil || !w.visible || w.sched == nil || w.index == nil {
		return
	}
	a.updateWorkbenchViewport(w)
	now := time.Now().Unix()
	a.wantWorktreeStatus(w, now)
	// The row on screen is the chosen one, even when nobody has clicked it yet:
	// the first row is shown selected as the page opens.
	if key := w.currentKey(); key.kind != 0 {
		w.mem.selected = key
	}
	seen := map[string]bool{}
	for _, item := range w.nodes() {
		if item.key.kind != wbBranch || seen[item.key.repo] {
			continue
		}
		seen[item.key.repo] = true
		repo, ok := w.repoAt(item.key.repo)
		if !ok || w.baseFailed[repo.Path] || w.baseQueued[repo.Path] || len(repo.Branches) == 0 {
			continue
		}
		stale := w.baseReload[repo.Path] || repo.Base == ""
		for i := range repo.Branches {
			if now-repo.Branches[i].BaseAt > workbenchTTL {
				stale = true
				break
			}
		}
		if stale {
			a.queueWorkbenchBase(w, repo.Path)
		}
	}
	a.wantDetail(w, now)
	key := w.mem.selected
	if key.kind != wbBranch {
		return
	}
	repo, branch, ok := w.branchAt(key)
	if !ok || repo.Base == "" || branch.Name == repo.Base || w.diffQueued[key] {
		return
	}
	if d, ok := w.diffs[key]; ok && now-d.at <= workbenchTTL {
		return
	}
	a.queueWorkbenchDiff(w, key, repo.Path, repo.Base, branch.Name)
}

// readsAllStatus says the page needs every worktree's status: a filter on
// changes, or a sort by a column that comes from it. Otherwise only the
// repositories the user opened are read past their own folder.
func (w *workbenchState) readsAllStatus() bool {
	if w.mem.flt.changes != "" {
		return true
	}
	switch w.mem.sortBy {
	case "status", "changes", "updown":
		return true
	}
	return false
}

// repoOpen says the user has the repository open, as it starts open when it is
// the only one.
func (w *workbenchState) repoOpen(repo *workbench.Repo) bool {
	if open, ok := w.mem.expanded[workbenchKey{repo.ID, "", wbRepo}.expandID()]; ok {
		return open
	}
	return len(w.repos) == 1
}

// statusWanted says whether a worktree's status is read: the repository's own
// folder always (it is the row's own state), the others once the user opens
// the repository, or while the page needs all of them.
func (w *workbenchState) statusWanted(repo *workbench.Repo, wt *workbench.Worktree) bool {
	if wt.Main || w.readsAllStatus() {
		return true
	}
	return w.repoOpen(repo)
}

// wantWorktreeStatus reads the statuses the page now needs and has not got:
// what the user just opened or asked to filter by comes first. Nothing is read
// for a repository nobody opened.
func (a *app) wantWorktreeStatus(w *workbenchState, now int64) {
	all := w.readsAllStatus()
	for i := range w.repos {
		repo := &w.repos[i]
		if !w.inGroup(repo.Path) {
			continue
		}
		open := w.repoOpen(repo)
		if !all && !open && len(repo.Worktrees) < 2 {
			continue
		}
		for j := range repo.Worktrees {
			wt := &repo.Worktrees[j]
			// A failed read is retried on refresh, never in a loop on relist.
			if wt.Missing || wt.Bare || wt.Status.Refreshing || wt.Status.Err != "" || wt.Status.State(now, workbenchTTL) == workbench.StateFresh {
				continue
			}
			if wt.Main || all || open {
				prio := workbench.PriorityBackground
				if open {
					prio = workbench.PriorityVisible
				}
				a.queueWorkbenchStatus(wt.Path, prio)
			}
		}
	}
}

func (a *app) queueWorkbenchBase(w *workbenchState, path string) {
	w.baseQueued[path] = true
	git := w.git
	w.fast.Submit(workbench.Job{Key: "base:" + path, Priority: workbench.PriorityVisible, Timeout: workbenchRepoTimeout,
		Run: func(ctx context.Context, gen uint64) {
			defer a.recoverBackground()
			stats, err := git.ReadBaseStats(ctx, path)
			a.update(func() { a.finishWorkbenchBase(w, gen, path, stats, err) })
		}})
}

func (a *app) finishWorkbenchBase(w *workbenchState, gen uint64, path string, stats workbench.BaseStats, err error) {
	if a.workbench != w || w.fast == nil || !w.fast.Valid(gen) {
		return
	}
	delete(w.baseQueued, path)
	delete(w.baseReload, path)
	i := w.repoIndexByPath(path)
	if i < 0 {
		return
	}
	if err != nil {
		// A repository with no default branch, or a Git that cannot count them
		// in one call, is not asked again until the next refresh.
		if !errors.Is(err, context.Canceled) {
			w.baseFailed[path] = true
		}
		return
	}
	now := time.Now().Unix()
	repo := &w.repos[i]
	repo.Base = stats.Base
	if indexed, ok := w.repoAt(repo.ID); ok && indexed.Path == repo.Path {
		indexed.Base = repo.Base
	}
	for j := range repo.Branches {
		counts := stats.Counts[repo.Branches[j].Name]
		repo.Branches[j].BaseAhead, repo.Branches[j].BaseBehind, repo.Branches[j].BaseAt = counts[0], counts[1], now
	}
	a.afterWorkbenchChange(w)
	a.wantBranchData()
}

func (a *app) queueWorkbenchDiff(w *workbenchState, key workbenchKey, path, base, branch string) {
	w.diffQueued[key] = true
	git := w.git
	w.fast.Submit(workbench.Job{Key: "diff:" + path + "\x00" + branch, Priority: workbench.PrioritySelected, Timeout: workbenchStatusTimeout,
		Run: func(ctx context.Context, gen uint64) {
			defer a.recoverBackground()
			size, err := git.ReadDiffSize(ctx, path, base, branch)
			a.update(func() {
				if a.workbench != w || w.fast == nil || !w.fast.Valid(gen) {
					return
				}
				delete(w.diffQueued, key)
				if errors.Is(err, context.Canceled) {
					return
				}
				if w.diffs == nil || len(w.diffs) >= workbenchDiffLimit {
					w.diffs = make(map[workbenchKey]wbDiff)
				}
				w.diffs[key] = wbDiff{size: size, at: time.Now().Unix(), bad: err != nil}
			})
		}})
}

// ---- History and changed files of the chosen row -----------------------------

const (
	// workbenchLogPage is how many commits are read at a time; the next page is
	// read as the list is scrolled near its end.
	workbenchLogPage = 50
	// workbenchFilesLimit is how many changed files the details list; the rest
	// are only counted.
	workbenchFilesLimit = 100
	// workbenchDetailTTL is how long a read is reused: short, since a working
	// directory changes as the user works.
	workbenchDetailTTL int64 = 30
	// workbenchDetailKeep bounds how many rows keep what was read for them.
	workbenchDetailKeep = 8
)

// wbDetail is the changed files of one row. It is replaced as a whole when read
// again, never changed, so a view may keep a pointer to it.
type wbDetail struct {
	files workbench.Files
	// filesTitle says what the files are: uncommitted changes, or what the
	// branch changes against the default branch.
	filesTitle string
	at         int64
	failed     bool
}

// wbLog is the history of one row, grown a page at a time. It lives on the UI
// thread, where the list reads it.
type wbLog struct {
	// commits are what the list shows, in the repository tab's own commit type
	// so its rows, graph and line-count squares can be used as they are.
	commits []repository.Commit
	// layout is the graph beside them, made again when a page is added.
	layout *graphLayoutData
	// index finds a commit by hash, for the counts that arrive later.
	index map[string]int
	// done says the history has no more commits to read.
	done, loading, failed bool
	readAt                int64
	// web is the repository's address on its host, where authors' pictures are.
	web string
	// uncounted read the line counts of the pages that came while Settings left
	// the counts out.
	uncounted []func(context.Context)
}

// countWaiting reads the counts that were left out, now that they show.
func (l *wbLog) countWaiting(ctx context.Context) {
	if ctx == nil || ctx.Err() != nil {
		return
	}
	waiting := l.uncounted
	l.uncounted = nil
	for _, read := range waiting {
		read(ctx)
	}
}

// wbCommit is a commit of the log as the repository tab knows it. Its line
// counts are on their way until the second read lands.
func wbCommit(c workbench.Commit) repository.Commit {
	return repository.Commit{Hash: c.Hash, ShortHash: c.Short, Subject: c.Subject, AuthorName: c.Author,
		AuthorEmail: c.Email, UnixTimestamp: c.At, Parents: c.Parents, StatsPending: true}
}

// add appends a page and lays the graph out again over everything read.
func (l *wbLog) add(page []workbench.Commit) {
	if l.index == nil {
		l.index = make(map[string]int, len(page))
	}
	for _, c := range page {
		l.index[c.Hash] = len(l.commits)
		l.commits = append(l.commits, wbCommit(c))
	}
	l.layout = layoutGraph(l.commits, false)
}

// readStats reads the line counts of one page and fills the squares in. The list
// is already on screen; a page whose counts cannot be read keeps neutral squares.
func (a *app) readWorkbenchStats(ctx context.Context, w *workbenchState, gen uint64, l *wbLog, git workbench.Git, dir, ref string, skip, n int, opts workbench.LogOptions) {
	if a.settings.HideCommitLines {
		l.uncounted = append(l.uncounted, func(ctx context.Context) {
			a.readWorkbenchStats(ctx, w, w.sched.Gen(), l, git, dir, ref, skip, n, opts)
		})
		return
	}
	go func() {
		defer a.recoverBackground()
		stats, err := git.ReadLogStatsWith(ctx, dir, ref, skip, n, opts)
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if !a.workbenchCurrent(w, gen) {
				return
			}
			for i := skip; i < min(skip+n, len(l.commits)); i++ {
				c := &l.commits[i]
				size, ok := stats[c.Hash]
				c.StatsPending = false
				switch {
				case err != nil || !ok || size.Files > repository.LargeCommitFileLimit:
					c.StatsSkipped = true
				default:
					c.LinesAdded, c.LinesDeleted = int(size.Added), int(size.Removed)
				}
			}
		})
	}()
}

// detailTarget says where to read what a row shows: the folder to run Git in,
// and for a branch its ref and the default branch to compare it with.
func (w *workbenchState) detailTarget(key workbenchKey) (dir, ref, base, branch string, ok bool) {
	repo, found := w.repoAt(key.repo)
	if !found || repo.Meta.Err != "" && len(repo.Worktrees) == 0 {
		return
	}
	dir = repo.Path
	switch key.kind {
	case wbWorktree:
		_, wt, found := w.worktreeAt(key)
		if !found || wt.Missing || wt.Bare {
			return
		}
		dir = wt.Path
	case wbBranch:
		_, b, found := w.branchAt(key)
		if !found {
			return
		}
		ref, branch, base = "refs/heads/"+b.Name, b.Name, repo.Base
	case wbRepo:
		for i := range repo.Worktrees {
			if repo.Worktrees[i].Main && !repo.Worktrees[i].Bare && !repo.Worktrees[i].Missing {
				dir = repo.Worktrees[i].Path
			}
		}
	default:
		return
	}
	return dir, ref, base, branch, true
}

// currentLog is the history of the chosen row, nil until the first page is read.
func (w *workbenchState) currentLog() *wbLog { return w.logs[w.mem.selected] }

// wantDetail reads the changed files and the first page of the history of the
// chosen repository, worktree or branch: those, and no other row. The reads run
// on goroutines of their own, not in the pool that scans every repository in
// the background, so a click is never queued behind a slow scan, and they are
// cancelled as soon as another row is chosen. Contents are never read.
func (a *app) wantDetail(w *workbenchState, now int64) {
	key := w.mem.selected
	if key != w.detailKey {
		if w.detailCancel != nil {
			w.detailCancel()
		}
		w.detailKey, w.detailCtx = key, nil
		w.detailFiles, w.detailLog = false, false
		w.resetHistoryView()
	}
	dir, ref, base, branch, ok := w.detailTarget(key)
	if !ok || key.kind == 0 {
		return
	}
	if w.detailCtx == nil {
		w.detailCtx, w.detailCancel = context.WithCancel(context.Background())
	}
	ctx, gen, git := w.detailCtx, w.sched.Gen(), w.git

	if d := w.details[key]; !w.detailFiles && (d == nil || now-d.at > workbenchDetailTTL) {
		w.detailFiles = true
		go func() {
			defer a.recoverBackground()
			d := &wbDetail{}
			var err error
			if branch != "" && base == "" {
				// The default branch is found here, not waited for from the
				// background reads, which may be busy with every other repository.
				base = git.DefaultBranch(ctx, dir)
			}
			if branch != "" && base == "" {
				d.at = time.Now().Unix()
				a.update(func() {
					if a.workbenchCurrent(w, gen) {
						if w.details == nil || len(w.details) >= workbenchDetailKeep {
							w.details = make(map[workbenchKey]*wbDetail)
						}
						w.details[key] = d // a repository with no default branch has nothing to compare
					}
				})
				return
			}
			if branch != "" {
				d.filesTitle = trf("Changed against %s", base)
				d.files, err = git.ReadBranchFiles(ctx, dir, base, branch, workbenchFilesLimit)
			} else {
				d.filesTitle = tr("Uncommitted changes")
				d.files, err = git.ReadChangedFiles(ctx, dir, workbenchFilesLimit)
			}
			if ctx.Err() != nil {
				return
			}
			d.failed, d.at = err != nil, time.Now().Unix()
			a.update(func() {
				if !a.workbenchCurrent(w, gen) {
					return
				}
				if w.details == nil || len(w.details) >= workbenchDetailKeep {
					w.details = make(map[workbenchKey]*wbDetail)
				}
				w.details[key] = d
			})
		}()
	}
	if l := w.logs[key]; !w.detailLog && (l == nil || now-l.readAt > workbenchDetailTTL) {
		w.detailLog = true
		opts, epoch := a.workbenchLogOptions(w), w.logEpoch
		go func() {
			defer a.recoverBackground()
			commits, err := git.ReadLogWith(ctx, dir, ref, 0, workbenchLogPage, opts)
			web := deriveRemoteWebURL(git.ReadRemoteURL(ctx, dir))
			if ctx.Err() != nil {
				return
			}
			a.update(func() {
				if !a.workbenchCurrent(w, gen) || epoch != w.logEpoch {
					return
				}
				if w.logs == nil || len(w.logs) >= workbenchDetailKeep {
					w.logs = make(map[workbenchKey]*wbLog)
				}
				l := &wbLog{done: err == nil && len(commits) < workbenchLogPage, failed: err != nil, readAt: time.Now().Unix(), web: web}
				l.add(commits)
				w.logs[key] = l
				if len(commits) > 0 {
					a.readWorkbenchStats(ctx, w, gen, l, git, dir, ref, 0, workbenchLogPage, opts)
				}
			})
		}()
	}
}

// loadMoreLog reads the next page of the chosen row's history, when the list
// is scrolled near its end.
func (a *app) loadMoreLog(w *workbenchState) {
	key := w.mem.selected
	l := w.logs[key]
	if l == nil || l.done || l.loading || l.failed || w.detailCtx == nil || key != w.detailKey {
		return
	}
	dir, ref, _, _, ok := w.detailTarget(key)
	if !ok {
		return
	}
	l.loading = true
	skip, ctx, gen, git, opts := len(l.commits), w.detailCtx, w.sched.Gen(), w.git, a.workbenchLogOptions(w)
	go func() {
		defer a.recoverBackground()
		more, err := git.ReadLogWith(ctx, dir, ref, skip, workbenchLogPage, opts)
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if !a.workbenchCurrent(w, gen) || w.logs[key] != l {
				return
			}
			l.loading = false
			if err != nil {
				l.failed = true
				return
			}
			start := len(l.commits)
			l.add(more)
			l.done = len(more) < workbenchLogPage
			if len(more) > 0 {
				a.readWorkbenchStats(ctx, w, gen, l, git, dir, ref, start, workbenchLogPage, opts)
			}
		})
	}()
}

// wbMeasure is the divider and window width a measured list width belongs to.
type wbMeasure struct{ percent, window float32 }

// wbSplitMove is a change of the panes' shares that eases in: where each divider
// starts and ends, and whether it is under way.
type wbSplitMove struct {
	active           bool
	listFrom, listTo float32
	diffFrom, diffTo float32
}
