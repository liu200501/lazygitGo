package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches page's tools: pinned branches, folders by name prefix, notes,
// merge-conflict marks, and updating every branch.

type branchToolsState struct {
	// closed folders, by prefix.
	closed map[string]bool

	notes        map[string]string
	notesSeq     uint64
	notesLoading bool
	notesRun     int
	noteOpen     bool
	noteName     string
	noteText     string

	conflicts        map[string]branchConflict
	conflictsSeq     uint64
	conflictsLoading bool
	// conflictsCancel stops the scan that is running.
	conflictsCancel context.CancelFunc
	// conflictsRun tells the scan that is current from one that was stopped.
	conflictsRun int

	squashed         map[string]branchSquash
	squashSeq        uint64
	squashGeneration uint64
	squashLoading    bool
	squashRun        int
}

// branchConflict is what merging a branch into base would hit. key names the
// two commits it was worked out from.
type branchConflict struct {
	key, base string
	files     int
}

// branchFolder is a heading over the branches sharing a name prefix.
type branchFolder struct {
	name   string
	count  int
	closed bool
}

// conflictCheckLimit bounds how many branches are merged in memory in one
// pass; the rest follow in later passes, so a repository with hundreds of
// branches never has them all in flight at once.
const conflictCheckLimit = 25

// branchesGrouped reports whether the local list shows folders now: a search
// or a filter lists its matches flat.
func (a *app) branchesGrouped() bool {
	return a.settings.GroupBranches && strings.TrimSpace(a.branchSearch) == "" && !a.branchListFilterApplied.active()
}

func (a *app) pinnedBranches() []string {
	return a.settings.PinnedBranches[a.remoteWebRepositoryKey()]
}

func (a *app) branchPinned(name string) bool { return slices.Contains(a.pinnedBranches(), name) }

func (a *app) togglePinnedBranch(name string) {
	a.setBranchesPinned([]string{name}, !a.branchPinned(name))
}

// setBranchesPinned pins or unpins the named branches of this repository.
func (a *app) setBranchesPinned(names []string, pin bool) {
	key := a.remoteWebRepositoryKey()
	if key == "" || len(names) == 0 {
		return
	}
	pinned := slices.Clone(a.pinnedBranches())
	for _, name := range names {
		at := slices.Index(pinned, name)
		if pin && at < 0 {
			pinned = append(pinned, name)
		} else if !pin && at >= 0 {
			pinned = slices.Delete(pinned, at, at+1)
		}
	}
	if a.settings.PinnedBranches == nil {
		a.settings.PinnedBranches = map[string][]string{}
	}
	if len(pinned) == 0 {
		delete(a.settings.PinnedBranches, key)
	} else {
		a.settings.PinnedBranches[key] = pinned
	}
	a.saveSettings()
	a.rearrangeBranches()
}

// rearrangeBranches rebuilds the local rows and keeps the chosen branch.
func (a *app) rearrangeBranches() {
	a.branchRowsVersion++
	if a.selectedRemoteRef == "" {
		a.syncBranchRow()
	}
}

func branchPrefix(name string) string {
	prefix, _, found := strings.Cut(name, "/")
	if !found {
		return ""
	}
	return prefix
}

// arrangeLocalBranches puts pinned branches first and, when grouping, the
// branches sharing a prefix under a folder where the first of them stood. A
// folder's row in cache.locals is -(its index + 1).
func (a *app) arrangeLocalBranches(cache *branchGroups) {
	cache.shown, cache.folders = len(cache.locals), cache.folders[:0]
	pinned := a.pinnedBranches()
	isPinned := func(source int) bool { return slices.Contains(pinned, a.snapshot.Branches[source].Name) }
	if len(pinned) > 0 {
		slices.SortStableFunc(cache.locals, func(x, y int) int {
			switch px, py := isPinned(x), isPinned(y); {
			case px == py:
				return 0
			case px:
				return -1
			}
			return 1
		})
	}
	if !a.branchesGrouped() {
		return
	}
	members := map[string][]int{}
	for _, source := range cache.locals {
		if prefix := branchPrefix(a.snapshot.Branches[source].Name); prefix != "" && !isPinned(source) {
			members[prefix] = append(members[prefix], source)
		}
	}
	rows := make([]int, 0, len(cache.locals)+len(members))
	placed := map[string]bool{}
	for _, source := range cache.locals {
		prefix := branchPrefix(a.snapshot.Branches[source].Name)
		// A folder of one only hides it.
		if isPinned(source) || len(members[prefix]) < 2 {
			rows = append(rows, source)
			continue
		}
		if placed[prefix] {
			continue
		}
		placed[prefix] = true
		closed := a.branchTools.closed[prefix]
		cache.folders = append(cache.folders, branchFolder{name: prefix, count: len(members[prefix]), closed: closed})
		rows = append(rows, -len(cache.folders))
		if !closed {
			rows = append(rows, members[prefix]...)
		}
	}
	cache.locals = append(cache.locals[:0], rows...)
}

// branchFolderAt is the folder on row of the local list.
func (a *app) branchFolderAt(row int) (branchFolder, bool) {
	lists := a.branchLists()
	if row < 0 || row >= len(lists.locals) || lists.locals[row] >= 0 {
		return branchFolder{}, false
	}
	return lists.folders[-lists.locals[row]-1], true
}

func (a *app) setBranchFolderClosed(name string, closed bool) {
	if a.branchTools.closed == nil {
		a.branchTools.closed = map[string]bool{}
	}
	a.branchTools.closed[name] = closed
	a.rearrangeBranches()
}

func (a *app) branchFolderRow(folder branchFolder, row ui.ListRow) {
	element := ui.Row().Label(folder.name+"/").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8))
	element.Children(func() {
		arrow := chevronDownIcon
		if folder.closed {
			arrow = chevronRightIcon
		}
		ui.Icon(arrow).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(folder.name+"/").Style(s.Grow(1), s.SingleLine(true), s.FontWeight(s.Bold))
		ui.Text(strconv.Itoa(folder.count)).Style(s.TextColor(s.Palette.TextMuted))
	})
	element.OnClick(handler(func() {
		a.branchList.chooseRow(row.Index())
		a.branchList.Focus()
		a.setBranchFolderClosed(folder.name, !folder.closed)
	}))
}

// Comparing

// compareBranchWithCurrent opens Compare refs from the current branch to ref.
func (a *app) compareBranchWithCurrent(ref string) {
	current := a.snapshot.Branch
	if current == "" || slices.ContainsFunc(a.snapshot.Branches, func(b repository.Branch) bool { return b.Head && b.DetachedHead }) {
		current = "HEAD"
	}
	a.openCompare()
	a.resetComparison()
	a.compare.from, a.compare.to, a.compare.mode = current, ref, compareModeBranch
	a.beginCompare()
}

// Actions over many branches

func (a *app) branchToolsSession() (repository.BranchToolsSession, bool) {
	session, ok := a.session.(repository.BranchToolsSession)
	return session, ok
}

// branchRead runs a read off the UI and hands its result back, unless the
// repository has changed meanwhile.
func (a *app) branchRead(read func(context.Context, repository.Session) func()) {
	session, generation := a.session, a.generation
	if session == nil {
		return
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		apply := read(ctx, session)
		a.update(func() {
			if generation == a.generation {
				apply()
			}
		})
	}()
}

func (a *app) confirmUpdateAllBranches() {
	if a.actionBusy {
		return
	}
	if _, ok := a.branchToolsSession(); !ok {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Update All Branches",
		message:      tr("Fetch and fast-forward every local branch that is behind its upstream?"),
		detail:       tr("Branches that have diverged are left alone. Nothing is merged, rebased or reset, and uncommitted changes are not overwritten."),
		confirmLabel: "Update",
		run:          a.beginUpdateAllBranches,
	})
}

func (a *app) beginUpdateAllBranches() {
	var report repository.BranchUpdates
	a.beginRepositoryActionMessage(tr("Updated branches"), "",
		func(ctx context.Context, session repository.Session) error {
			tools, ok := session.(repository.BranchToolsSession)
			if !ok {
				return errors.New("this repository cannot update all branches")
			}
			var err error
			report, err = tools.UpdateAllBranches(ctx)
			if err == nil && len(report.Failed) > 0 {
				err = errors.New("could not update:\n" + strings.Join(report.Failed, "\n"))
			}
			return err
		}, func() {
			summary := trf("%d updated", len(report.Updated))
			if len(report.Updated) > 0 {
				summary += "\n" + branchNameList(report.Updated)
			}
			if len(report.Diverged) > 0 {
				summary += "\n" + trf("Diverged, left alone: %s", strings.Join(report.Diverged, ", "))
			}
			a.notify("info", "Update All Branches", summary)
		})
}

// Notes

func (a *app) loadBranchNotes() {
	state := &a.branchTools
	if state.notesLoading || state.notesSeq == a.snapshotSeq || !a.canMutateGitWorkspace() {
		return
	}
	if _, ok := a.branchToolsSession(); !ok {
		return
	}
	state.notesLoading = true
	state.notesRun++
	seq, run, page := a.snapshotSeq, state.notesRun, a.branchPageContext()
	a.branchRead(func(_ context.Context, session repository.Session) func() {
		notes, err := session.(repository.BranchToolsSession).BranchNotes(page)
		return func() {
			if run != a.branchTools.notesRun {
				return
			}
			a.branchTools.notesLoading, a.branchTools.notesSeq = false, seq
			if err == nil {
				a.branchTools.notes = notes
			}
		}
	})
}

// branchNoteView is the note under a branch's header.
func (a *app) branchNoteView(name string) {
	ui.DynamicOn(live(func() string { return a.branchTools.notes[name] }), func(note string) {
		if note == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(note).Style(s.Grow(1), s.Shrink(1))
		})
	})
}

func (a *app) openBranchNote(name string) {
	a.branchTools.noteName, a.branchTools.noteText = name, a.branchTools.notes[name]
	a.branchTools.noteOpen = true
}

func (a *app) saveBranchNote() {
	name, note := a.branchTools.noteName, strings.TrimSpace(a.branchTools.noteText)
	a.branchTools.noteOpen = false
	a.beginRepositoryActionMessage(trf("Saved the note on %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			tools, ok := session.(repository.BranchToolsSession)
			if !ok {
				return errors.New("this repository cannot store branch notes")
			}
			return tools.SetBranchNote(ctx, name, note)
		}, func() {
			a.branchTools.notesSeq = 0
			a.loadBranchNotes()
		})
}

func (a *app) branchNoteModal() {
	closeForm := func() { a.branchTools.noteOpen = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.branchTools.noteOpen }, 500, "Branch note", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(branchIcon, tr("Branch note"), func() string { return a.branchTools.noteName },
			"Close branch note", closeForm)
		input := textInput(bind(&a.branchTools.noteText)).Placeholder(tr("What is this branch for?"))
		input.OnSubmit(handler(a.saveBranchNote))
		recordedField(input.Element).Label(tr("Branch note")).AutoFocus()
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			mutedNote(tr("Kept in this repository's Git configuration. An empty note removes it.")).Style(s.Grow(1), s.Shrink(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Save")).Label(tr("Save note")).Disabled(liveBool(func() bool { return a.actionBusy })).
				OnClick(handler(a.saveBranchNote))
		})
	})
}

// Merge-conflict marks

// loadBranchConflicts merges each branch into the default one in memory, and
// remembers the answer for as long as neither tip moves.
func (a *app) loadBranchConflicts() {
	state := &a.branchTools
	if !a.settings.BranchConflictMarks || state.conflictsLoading || state.conflictsSeq == a.snapshotSeq || !a.canMutateGitWorkspace() {
		return
	}
	session, generation := a.session, a.generation
	if session == nil {
		return
	}
	state.conflictsLoading = true
	state.conflictsRun++
	run := state.conflictsRun
	seq, known := a.snapshotSeq, state.conflicts
	ctx, cancel := context.WithCancel(a.branchPageContext())
	state.conflictsCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		// The scan began while the page was drawn: draw again, with its badge.
		a.update(func() {})
		found, more := checkBranchConflicts(repository.WithoutMergeCheckLog(ctx), session, known)
		cancelled := ctx.Err() != nil
		a.update(func() {
			if generation != a.generation || run != a.branchTools.conflictsRun {
				return
			}
			a.branchTools.conflictsLoading, a.branchTools.conflictsCancel = false, nil
			a.branchTools.conflicts = found
			// A pass that left branches unchecked is not the snapshot's last:
			// the next draw takes the following batch. A stopped scan is left
			// as it is until the branches change.
			if !more || cancelled {
				a.branchTools.conflictsSeq = seq
			} else {
				redraw()
			}
		})
	}()
}

// cancelBranchConflicts stops the scan of the branches for merge conflicts.
func (a *app) cancelBranchConflicts() {
	state := &a.branchTools
	if state.conflictsCancel != nil {
		state.conflictsCancel()
	}
	// The scan is over for the user now, not when its last Git process has
	// ended: the badge goes, and what the scan finds after this is dropped.
	state.conflictsRun++
	state.conflictsLoading, state.conflictsCancel = false, nil
	state.conflictsSeq = a.snapshotSeq
	redraw()
}

// checkBranchConflicts reads known, which the UI only replaces and never
// writes to.
func checkBranchConflicts(ctx context.Context, session repository.Session, known map[string]branchConflict) (map[string]branchConflict, bool) {
	checker, canCheck := session.(mergeCheckSession)
	health, canList := session.(branchHealthSession)
	tipReader, canRead := session.(repository.BranchTipsSession)
	found := map[string]branchConflict{}
	if !canCheck || !canList || !canRead {
		return found, false
	}
	branches, err := health.BranchHealth(ctx)
	if err != nil || branches.Default == "" {
		return found, false
	}
	tips, err := tipReader.BranchTips(ctx)
	if err != nil {
		return found, false
	}
	checked, more := 0, false
	for _, entry := range branches.Branches {
		if entry.Remote || entry.Merged || entry.Name == branches.Default {
			continue
		}
		key := tips[branches.Default].Hash + ":" + tips[entry.Name].Hash
		if old, ok := known[entry.Name]; ok && old.key == key {
			found[entry.Name] = old
			continue
		}
		if checked >= conflictCheckLimit {
			more = true
			continue
		}
		if ctx.Err() != nil {
			continue
		}
		checked++
		result, err := checker.CheckMerge(ctx, branches.Default, entry.Name)
		if errors.Is(err, repository.ErrMergeCheckUnsupported) {
			break
		}
		if err == nil {
			found[entry.Name] = branchConflict{key: key, base: branches.Default, files: len(result.Conflicts)}
		}
	}
	return found, more
}

// The menu on the LOCAL heading.

func (a *app) branchToolsMenu(m *ui.Menu) {
	_, tools := a.branchToolsSession()
	m.Item(tr("Update all branches")).Disabled(a.actionBusy || !tools).OnClick(handler(a.confirmUpdateAllBranches))
	m.Item(tr("Delete squash-merged branches")).Disabled(a.actionBusy || len(a.squashMergedBranches()) == 0).
		Tooltip(tr("Delete the branches whose changes the default branch already has")).OnClick(handler(a.confirmDeleteSquashMerged))
	m.Separator()
	m.Item(tr("Group by prefix")).Checked(a.settings.GroupBranches).OnClick(handler(func() {
		a.settings.GroupBranches = !a.settings.GroupBranches
		a.saveSettings()
		a.rearrangeBranches()
	}))
	m.Item(tr("Mark merge conflicts")).Checked(a.settings.BranchConflictMarks).OnClick(handler(func() {
		a.settings.BranchConflictMarks = !a.settings.BranchConflictMarks
		a.branchTools.conflictsSeq = 0
		a.saveSettings()
		a.loadBranchConflicts()
	}))
}

// branchNamePrefixes are the prefixes offered for a new branch: the ones the
// repository already uses most, then the usual ones.
func (a *app) branchNamePrefixes() []string {
	uses := map[string]int{}
	for _, branch := range a.snapshot.Branches {
		if prefix := branchPrefix(branch.Name); prefix != "" {
			uses[prefix+"/"]++
		}
	}
	var out []string
	for prefix := range uses {
		out = append(out, prefix)
	}
	slices.SortFunc(out, func(x, y string) int {
		if uses[x] != uses[y] {
			return uses[y] - uses[x]
		}
		return strings.Compare(x, y)
	})
	for _, common := range []string{"feature/", "fix/", "chore/"} {
		if !slices.Contains(out, common) {
			out = append(out, common)
		}
	}
	return out[:min(4, len(out))]
}

// withBranchPrefix puts prefix on name, in place of one of the offered ones.
func withBranchPrefix(name, prefix string, offered []string) string {
	for _, old := range offered {
		if rest, found := strings.CutPrefix(name, old); found {
			return prefix + rest
		}
	}
	return prefix + name
}
