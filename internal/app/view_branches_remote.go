package app

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches page lists the local branches and the remote-tracking branches
// in two groups, each with a heading that folds it, one above the other with a
// divider to drag between them. The remote ones come from the refs Git already
// holds, so they show without a fetch. A repository can have thousands of
// them: the lists are worked out once per snapshot, search, filter and fold,
// and each draws only the rows in view.

// remoteBranchEntry is one remote-tracking branch with the remote it is on.
type remoteBranchEntry struct {
	remote repository.Remote
	branch repository.RemoteBranch
}

// ref is the name Git shows it by, as origin/main.
func (e remoteBranchEntry) ref() string { return e.remote.Name + "/" + e.branch.Name }

// branchGroups keeps the rows of both lists until the snapshot, the search or
// the filter changes them.
type branchGroups struct {
	valid       bool
	seq         uint64
	search      string
	version     int
	locals      []int // indices into the snapshot's branches; negative for a folder
	folders     []branchFolder
	shown       int // local branches listed, folded ones included
	remotes     []remoteBranchEntry
	remoteTotal int
}

// branchLists are the branches both lists show now.
func (a *app) branchLists() *branchGroups {
	cache := &a.branchGroupsCache
	if cache.valid && cache.seq == a.snapshotSeq && cache.search == a.branchSearch && cache.version == a.branchRowsVersion {
		return cache
	}
	cache.valid, cache.seq, cache.search, cache.version = true, a.snapshotSeq, a.branchSearch, a.branchRowsVersion
	filter := a.branchListFilterApplied
	cache.locals = cache.locals[:0]
	for _, source := range a.visibleBranches() {
		if !filter.active() || filter.matchesLocal(a.snapshot.Branches[source], a.branchTips) &&
			(filter.Status != branchStatusSquashed || a.squashMergedInto(a.snapshot.Branches[source].Name) != "") {
			cache.locals = append(cache.locals, source)
		}
	}
	query := strings.ToLower(strings.TrimSpace(a.branchSearch))
	cache.remotes = cache.remotes[:0]
	cache.remoteTotal = 0
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if branch.Name == "HEAD" {
				continue
			}
			cache.remoteTotal++
			entry := remoteBranchEntry{remote: remote, branch: branch}
			if (query == "" || strings.Contains(strings.ToLower(entry.ref()), query)) &&
				(!filter.active() || filter.matchesRemote(entry, a.branchTips)) {
				cache.remotes = append(cache.remotes, entry)
			}
		}
	}
	a.sortBranchGroups(cache)
	a.arrangeLocalBranches(cache)
	return cache
}

// branchAt is the local branch on row of the local list.
func (a *app) branchAt(row int) (repository.Branch, bool) {
	locals := a.branchLists().locals
	if row < 0 || row >= len(locals) || locals[row] < 0 || locals[row] >= len(a.snapshot.Branches) {
		return repository.Branch{}, false
	}
	return a.snapshot.Branches[locals[row]], true
}

// branchRemoteAt is the remote branch on row of the remote list.
func (a *app) branchRemoteAt(row int) (remoteBranchEntry, bool) {
	remotes := a.branchLists().remotes
	if row < 0 || row >= len(remotes) {
		return remoteBranchEntry{}, false
	}
	return remotes[row], true
}

// chosenTrackingBranch is the remote branch chosen, if one is. Folded away or
// filtered out, it is still the one the page is about.
func (a *app) chosenTrackingBranch() (remoteBranchEntry, bool) {
	if a.selectedRemoteRef == "" {
		return remoteBranchEntry{}, false
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if entry := (remoteBranchEntry{remote: remote, branch: branch}); entry.ref() == a.selectedRemoteRef {
				return entry, true
			}
		}
	}
	return remoteBranchEntry{}, false
}

// selectBranchRow chooses the local branch on row, and drops a remote choice.
func (a *app) selectBranchRow(row int) {
	// A folder takes the highlight and leaves the page on the branch it shows.
	if _, folder := a.branchFolderAt(row); folder {
		a.selectedBranchRow, a.branchRemoteSel = row, -1
		return
	}
	a.selectedBranchRow, a.selectedBranch, a.selectedRemoteRef, a.branchRemoteSel = -1, -1, "", -1
	locals := a.branchLists().locals
	if row >= 0 && row < len(locals) {
		a.selectedBranchRow, a.selectedBranch = row, locals[row]
	}
}

// rightClickChooses makes the row a right-click lands on the chosen one before
// its menu opens, so the highlight and the menu never name different branches.
// The list alone leaves its choice where it was on a right-click.
func (a *app) rightClickChooses(choose func()) func(ui.InputEvent) {
	return safeEvent(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
			choose()
		}
	})
}

// chooseLocalBranchRow chooses the local branch on row, as a click on it does.
func (a *app) chooseLocalBranchRow(row int) {
	if a.selectedBranchRow == row && a.selectedRemoteRef == "" {
		return
	}
	a.selectBranchRow(row)
	a.resetBranchCommits()
	a.showRenameForm = false
}

// chooseRemoteBranchRow chooses the remote branch on row, as a click on it does.
func (a *app) chooseRemoteBranchRow(row int) {
	if a.branchRemoteSel == row && a.selectedRemoteRef != "" {
		return
	}
	a.selectBranchRemoteRow(row)
	a.resetBranchCommits()
	a.showRenameForm = false
}

// selectBranchRemoteRow chooses the remote branch on row, and drops a local one.
func (a *app) selectBranchRemoteRow(row int) {
	entry, ok := a.branchRemoteAt(row)
	if !ok {
		return
	}
	a.selectedBranchRow, a.selectedBranch, a.branchRemoteSel = -1, -1, row
	a.selectedRemoteRef = entry.ref()
}

// syncBranchRow keeps the chosen branch chosen through a refresh, a search or
// a filter, finding its row again. A branch the lists no longer show keeps the
// page until another is chosen; one that is gone for good gives way to the
// first branch.
func (a *app) syncBranchRow() {
	lists := a.branchLists()
	if a.selectedRemoteRef != "" {
		for row, entry := range lists.remotes {
			if entry.ref() == a.selectedRemoteRef {
				a.selectedBranchRow, a.selectedBranch, a.branchRemoteSel = -1, -1, row
				return
			}
		}
		if _, ok := a.chosenTrackingBranch(); ok {
			a.selectedBranchRow, a.branchRemoteSel = -1, -1
			return
		}
		a.selectedRemoteRef = ""
	} else if a.selectedBranch >= 0 {
		for row, source := range lists.locals {
			if source == a.selectedBranch {
				a.selectedBranchRow, a.branchRemoteSel = row, -1
				return
			}
		}
		if a.selectedBranch < len(a.snapshot.Branches) && (a.branchListFilterApplied.active() || a.branchesGrouped()) {
			a.selectedBranchRow, a.branchRemoteSel = -1, -1
			return
		}
	}
	switch {
	case slices.ContainsFunc(lists.locals, func(source int) bool { return source >= 0 }):
		a.selectBranchRow(slices.IndexFunc(lists.locals, func(source int) bool { return source >= 0 }))
	case len(lists.remotes) > 0:
		a.selectBranchRemoteRow(0)
	default:
		a.selectBranchRow(-1)
	}
}

// toggleBranchGroup folds or unfolds the local (0) or remote (1) group.
func (a *app) toggleBranchGroup(group int) {
	a.branchGroupCollapsed[group] = !a.branchGroupCollapsed[group]
}

// navigateBranchSearch moves between the search's matches, local ones then
// remote ones.
func (a *app) navigateBranchSearch(direction int) {
	if strings.TrimSpace(a.branchSearch) == "" {
		return
	}
	lists := a.branchLists()
	total := len(lists.locals) + len(lists.remotes)
	position := -1
	switch {
	case a.selectedBranchRow >= 0:
		position = a.selectedBranchRow
	case a.branchRemoteSel >= 0:
		position = len(lists.locals) + a.branchRemoteSel
	}
	next, ok := wrappedSearchRow(position, total, direction)
	if !ok {
		return
	}
	if next < len(lists.locals) {
		a.selectBranchRow(next)
		a.branchList.ScrollIntoView(next)
	} else {
		a.selectBranchRemoteRow(next - len(lists.locals))
		a.branchRemoteList.ScrollIntoView(next - len(lists.locals))
	}
	a.resetBranchCommits()
	a.showRenameForm = false
}

// branchGroupHeader draws a group's heading, a tinted band so where each group
// starts reads at a glance: a fold arrow, its name and how many branches match.
// Pressing it folds the group.
func (a *app) branchGroupHeader(group int, name string, count func() int, folded bool) {
	arrow := chevronDownIcon
	if folded {
		arrow = chevronRightIcon
	}
	// A fixed height keeps LOCAL and REMOTE alike: only REMOTE carries the
	// remote buttons, which would otherwise make it taller.
	header := ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(6), s.Align(s.Center), s.Padding(0, 8), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.12)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	header.Label(tr(name)).OnClick(handler(func() { a.toggleBranchGroup(group) })).Children(func() {
		ui.Icon(arrow).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(strings.ToUpper(tr(name))).Style(s.FontWeight(s.Bold), smallText(2))
		pillBadge(live(func() string { return strconv.Itoa(count()) }))
		ui.Spacer()
		if group == 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap)).Children(a.localManageButtons)
		} else {
			ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap)).Children(a.remoteManageButtons)
		}
	})
}

// localManageButtons creates a branch, or a bookmark in a jj repository, from
// the LOCAL heading.
func (a *app) localManageButtons() {
	ui.Show(live(a.jjMode), func() {
		rowIconButton("Create bookmark", "Create bookmark", stageIcon, func() {
			a.offerJJAction("Create bookmark", "@ "+shortJJHead(a.snapshot), repository.JJAction{Kind: repository.JJBookmarkCreate, Target: a.snapshot.HeadHash})
		})
	})
	ui.Show(live(a.canMutateGitWorkspace), func() {
		rowIconButton("New branch", "Create a branch from a local branch", stageIcon, func() { a.openBranchForm("") })
	})
	ui.Show(live(a.canMutateGitWorkspace), func() {
		// The same framed button as the "+" beside it.
		more := navButton("").Label(tr("Branch tools")).Tooltip(tr("Update, clean up and arrange branches"))
		more.Style(s.Padding(rowIconButtonPadding), iconFrame(), classicBevel(true))
		more.Children(func() {
			ui.Icon(settingsIcon).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(rowActionIconSize(t)) }))
		})
		more.PopoverMenuButton(safeEvent(a.branchToolsMenu))
		keepStopArrows(more)
	})
}

// remoteManageButtons are the remotes' own actions, on the REMOTE heading: add
// one, and fetch, edit, open or remove each.
func (a *app) remoteManageButtons() {
	ui.Show(live(a.canEditRemotes), func() {
		rowIconButton("Add remote", "Add a remote. A repository can have several.", stageIcon, a.openAddRemote)
	})
	rowIconButton("Manage remotes", "Fetch, edit or remove a remote", settingsIcon, a.openRemoteManager)
}

// noRemoteBranches says the repository has nothing to list under Remote: no
// remote yet, or remotes with no branch read from them. The group is still
// shown then, since its heading and its body are where a remote is added.
func (a *app) noRemoteBranches() bool {
	if !a.canEditRemotes() || a.repositoryDetailsLoading {
		return false
	}
	for _, remote := range a.snapshot.Remotes {
		if len(remote.Branches) > 0 {
			return false
		}
	}
	return true
}

// showEmptyRemoteGroup is whether that bare Remote group is drawn: a search
// lists matches only.
func (a *app) showEmptyRemoteGroup() bool {
	return strings.TrimSpace(a.branchSearch) == "" && a.noRemoteBranches()
}

// emptyRemoteGroup says what is missing and offers to add the first remote.
func (a *app) emptyRemoteGroup() {
	ui.DynamicOn(live(func() bool { return len(a.snapshot.Remotes) == 0 }), func(none bool) {
		message := tr("No remote branches yet. Push or fetch to see them.")
		if none {
			message = tr("Add a remote to push this repository and share it.")
		}
		// A region of its own, or the arrows cannot reach the button.
		a.emptyRegion("empty-remotes", message, ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 8))).Children(func() {
			ui.Text(message).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			if none {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center)).Children(func() {
					if !a.jjMode() {
						lineButton(tr("Create online…")).Tooltip(tr("Create a repository on GitHub, GitLab or Gitea and add it here")).
							OnClick(handler(a.openPublishRepository))
					}
					lineButton(tr("Add remote")).Label(tr("Add the first remote")).OnClick(handler(a.openAddRemote))
				})
			}
		})
	})
}

// branchListsPane lays out the two groups: stacked with a divider to drag
// between them while both are open, and a folded one as just its heading.
func (a *app) branchListsPane() {
	// bare is in the key so that the hint of an empty Remote group gives way
	// to the branches a fetch brings.
	type layout struct{ hasLocal, hasRemote, localFolded, remoteFolded, bare bool }
	ui.DynamicOn(live(func() layout {
		lists := a.branchLists()
		searching := strings.TrimSpace(a.branchSearch) != ""
		bare := len(lists.remotes) == 0 && a.showEmptyRemoteGroup()
		// A filter that hides every local branch keeps the heading, and with
		// it the way to make a new one.
		hasLocal := len(lists.locals) > 0 || !searching && len(a.snapshot.Branches) > 0
		return layout{hasLocal, len(lists.remotes) > 0 || bare,
			a.branchGroupCollapsed[0] && !searching, a.branchGroupCollapsed[1] && !searching, bare}
	}), func(l layout) {
		local := func() { a.localBranchGroup(l.localFolded) }
		remote := func() { a.remoteBranchGroup(l.remoteFolded) }
		column := s.Of(s.Grow(1), s.MinHeight(0), s.Gap(8))
		switch {
		case l.hasLocal && l.hasRemote && !l.localFolded && !l.remoteFolded:
			paneSplitVertical(&a.branchLocalHeight, local, remote).Style(s.Grow(1), s.MinHeight(0))
		case l.hasLocal && l.hasRemote:
			ui.Column().Style(column).Children(func() {
				local()
				remote()
			})
		case l.hasLocal:
			ui.Column().Style(column).Children(local)
		default:
			ui.Column().Style(column).Children(remote)
		}
	})
}

// branchGroupStyle sizes a group: a folded one is as tall as its heading.
func branchGroupStyle(folded bool) s.Attr {
	if folded {
		return s.Of(s.Gap(6), s.NoShrink(true))
	}
	return s.Of(s.Gap(6), s.Grow(1), s.MinHeight(0))
}

// localBranchGroup is the local heading and list.
func (a *app) localBranchGroup(folded bool) {
	locals := func() []localBranchItem {
		lists := a.branchLists()
		out := make([]localBranchItem, 0, len(lists.locals))
		for _, index := range lists.locals {
			switch {
			case index < 0:
				// A folder's row, told apart by the trailing slash no branch has.
				folder := lists.folders[-index-1]
				out = append(out, localBranchItem{Branch: repository.Branch{Name: folder.name + "/"}, folder: folder})
			case index < len(a.snapshot.Branches):
				out = append(out, a.localBranchItem(a.snapshot.Branches[index]))
			}
		}
		return out
	}
	ui.Column().Style(branchGroupStyle(folded)).Children(func() {
		a.branchGroupHeader(0, "Local", func() int { return a.branchLists().shown }, folded)
		if folded {
			return
		}
		ui.DynamicOn(live(func() bool { return a.branchSelectionMode }), func(batch bool) {
			a.branchList.Chosen = func(row int) {
				a.selectBranchRow(row)
				a.resetBranchCommits()
				a.showRenameForm = false
			}
			list := a.keyboardList(&a.branchList, locals, func(item localBranchItem) localBranchItem { return item }, a.localBranchRow)
			list.Style(s.Grow(1), s.MinHeight(0))
			if batch {
				// Checked rows are tinted, so batch mode spaces them apart.
				list.Style(s.Gap(4))
			}
			// A search or a refresh that adds or removes a group builds this
			// list anew, which must not take the keyboard from a field in use.
			if !ui.Current().FocusTakesText() {
				list.AutoFocus()
			}
		})
	})
}

// localBranchItem is what one row of the local list draws. A row is redrawn
// only when its item changes, so the marks that arrive late are part of it.
type localBranchItem struct {
	repository.Branch
	folder           branchFolder
	pinned, foldered bool
	conflict         branchConflict
	// squashed names the branch that has this one's changes, "" for none.
	squashed string
}

func (a *app) localBranchItem(branch repository.Branch) localBranchItem {
	item := localBranchItem{Branch: branch, pinned: a.branchPinned(branch.Name)}
	if prefix := branchPrefix(branch.Name); prefix != "" && !item.pinned && a.branchesGrouped() {
		item.foldered = slices.ContainsFunc(a.branchLists().folders, func(f branchFolder) bool { return f.name == prefix })
	}
	item.squashed = a.squashMergedInto(branch.Name)
	if a.settings.BranchConflictMarks && item.squashed == "" {
		item.conflict = a.branchTools.conflicts[branch.Name]
	}
	return item
}

// markInk colours a mark at the end of a row. On the chosen row it takes
// chosen, or, for the warning, a shade of it that stands out on the highlight.
func markInk(row ui.ListRow, color, chosen s.Color) s.Attr {
	if row.Selected() {
		return s.TextColor(chosen)
	}
	return s.TextColor(color)
}

// chosenWarning is the warning color on the highlight: deep amber on a light
// highlight and pale amber on a dark one, told apart by the highlight's text.
var (
	deepAmber = s.Hex("#9a4d00")
	paleAmber = s.Hex("#ffd479")
)

func (a *app) localBranchRow(item localBranchItem, row ui.ListRow) {
	branch := item.Branch
	// The item says what the row is: a list row follows its item, not the
	// lists, which it must not read while drawing.
	if folder := item.folder; folder.name != "" {
		a.branchFolderRow(folder, row)
		return
	}
	services := currentServices()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8))
	tintChecked(row, func() bool { return a.branchSelectionMode && a.branchSelection[branch.Name] })
	element.Children(func() {
		a.branchSelectionCheckbox(func() bool { return a.branchSelection[branch.Name] }, func() {
			a.toggleBranchForBatch(branch.Name)
		})
		name := branchDisplay(branch)
		if item.foldered {
			ui.Box().Style(s.Width(12), s.NoShrink(true))
			name = strings.TrimPrefix(name, branchPrefix(branch.Name)+"/")
		}
		// Every branch has the branch mark; the checked-out one's is green, as
		// the dot in the title bar, and on the chosen row it takes the
		// highlight's text colour so it stays clear of the fill.
		mark := ui.Icon(branchIcon).Style(s.FontSize(13), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
			switch {
			case row.Selected():
				return s.TextColor(t.AccentText)
			case branch.Head:
				return s.TextColor(t.Resolve(s.Palette.Success))
			}
			return s.TextColor(t.TextMuted)
		}))
		if branch.Head {
			mark.Label(tr("Current branch"))
		}
		ui.Text(name).Style(s.Grow(1), s.SingleLine(true))
		if item.pinned {
			ui.Icon(pinMarkIcon).Label(tr("Pinned")).Style(s.FontSize(12), themed(func(t *ui.Theme) s.Attr {
				return markInk(row, s.Palette.TextMuted, t.AccentText)
			}))
		}
		if item.squashed != "" {
			squashMergedBadge(item.squashed, row)
		}
		if found := item.conflict; found.files > 0 {
			ui.Box().Label(tr("Merge conflicts")).Tooltip(trf("Merging into %s would conflict in %d files", found.base, found.files)).Children(func() {
				ui.Icon(conflictMarkIcon).Style(s.FontSize(13), themed(func(t *ui.Theme) s.Attr {
					// A dark highlight text means the highlight itself is light.
					if int(t.AccentText.R)+int(t.AccentText.G)+int(t.AccentText.B) < 384 {
						return markInk(row, s.Palette.Warning, deepAmber)
					}
					return markInk(row, s.Palette.Warning, paleAmber)
				}))
			})
		}
		if a.jjMode() {
			jjBookmarkBadges(branch.JJBookmark, false, row.Selected)
			return
		}
		ahead, behind, known := aheadBehind(branch)
		if !known {
			return
		}
		// Commits to push read green and commits to pull amber, so a branch
		// that is out of step stands out; on the chosen row the highlight's own
		// text color keeps them legible.
		ink := func(color s.Color) s.Attr {
			return themed(func(t *ui.Theme) s.Attr {
				if row.Selected() {
					return s.TextColor(secondaryRowColor(t, row))
				}
				return s.TextColor(color)
			})
		}
		size := ui.Untrack(ui.Current().Theme).FontSize - 1
		if n, show := count(ahead); show {
			aheadCountView(n, branch, ink(s.Palette.Success), size)
		}
		if n, show := count(behind); show {
			behindCountView(n, branch, ink(s.Palette.Warning), size)
		}
	})
	// In batch mode a click anywhere on the row checks it.
	element.OnClick(handler(func() {
		a.branchList.chooseRow(row.Index())
		a.branchList.Focus()
		if a.branchSelectionMode {
			a.toggleBranchForBatch(branch.Name)
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(func() { a.chooseLocalBranchRow(row.Index()) })))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.branchRowMenu(m, row.Index(), services)
		redraw()
	}))
}

// remoteBranchGroup is the remote heading and list.
func (a *app) remoteBranchGroup(folded bool) {
	refs := func() []string {
		lists := a.branchLists()
		out := make([]string, len(lists.remotes))
		for i, entry := range lists.remotes {
			out[i] = entry.ref()
		}
		return out
	}
	entry := func(ref string) (remoteBranchEntry, bool) {
		for _, e := range a.branchLists().remotes {
			if e.ref() == ref {
				return e, true
			}
		}
		return remoteBranchEntry{}, false
	}
	bare := len(a.branchLists().remotes) == 0 && a.showEmptyRemoteGroup()
	ui.Column().Style(branchGroupStyle(folded)).Children(func() {
		a.branchGroupHeader(1, "Remote", func() int { return len(a.branchLists().remotes) }, folded)
		if folded {
			return
		}
		if bare {
			a.emptyRemoteGroup()
			return
		}
		a.branchRemoteList.Chosen = func(row int) {
			a.selectBranchRemoteRow(row)
			a.resetBranchCommits()
			a.showRenameForm = false
		}
		list := a.keyboardList(&a.branchRemoteList, refs, func(ref string) string { return ref },
			func(ref string, row ui.ListRow) {
				services := currentServices()
				element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8))
				tintChecked(row, func() bool { return a.branchSelectionMode && a.remoteBranchSelection[ref] })
				element.Children(func() {
					a.branchSelectionCheckbox(func() bool { return a.remoteBranchSelection[ref] }, func() {
						a.toggleRemoteBranchForBatch(ref)
					})
					ui.Icon(remotesIcon).Style(s.FontSize(13), themed(func(t *ui.Theme) s.Attr {
						return s.TextColor(secondaryRowColor(t, row))
					}))
					if a.jjMode() {
						if e, ok := entry(ref); ok {
							ui.Text(e.branch.Name+"@"+e.remote.Name).Style(s.Grow(1), s.SingleLine(true)).Tooltip(ref)
							// Tracking changes the state under a row that is kept.
							ui.DynamicOn(live(func() repository.JJBookmarkState {
								if now, ok := entry(ref); ok {
									return now.branch.JJBookmark
								}
								return e.branch.JJBookmark
							}), func(state repository.JJBookmarkState) {
								jjBookmarkBadges(state, true, row.Selected)
							})
							return
						}
					}
					ui.Text(ref).Style(s.Grow(1), s.SingleLine(true)).Tooltip(ref)
				})
				element.OnClick(handler(func() {
					a.branchRemoteList.chooseRow(row.Index())
					a.branchRemoteList.Focus()
					if a.branchSelectionMode {
						a.toggleRemoteBranchForBatch(ref)
					}
				}))
				element.ObserveInput(a.rightClickChooses(handler(func() { a.chooseRemoteBranchRow(row.Index()) })))
				row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
					if e, ok := entry(ref); ok {
						a.remoteBranchMenu(m, e, services)
					}
					redraw()
				}))
			})
		list.Style(s.Grow(1), s.MinHeight(0))
		// Checked rows are tinted, so batch mode spaces them apart.
		list.Style(restyled(func(*ui.Theme) s.Attr {
			if !a.branchSelectionMode {
				return s.Of()
			}
			return s.Of(s.Gap(4))
		}))
	})
}

// remoteBranchMenu is what a remote branch's row and page offer.
func (a *app) remoteBranchMenu(m *ui.Menu, entry remoteBranchEntry, services uiServices) {
	if a.remoteBranchSelection[entry.ref()] && a.branchSelectionCount() > 1 {
		a.branchBatchMenu(m)
		return
	}
	branch := remoteLocalBranch(entry.remote, entry.branch)
	if !a.canMutateGitWorkspace() {
		m.Item(tr("Open in graph")).OnClick(handler(func() {
			a.openBranchInGraph("refs/remotes/" + entry.ref())
		}))
		if a.jjMode() {
			if entry.branch.JJBookmark.PendingDeletion {
				m.Item(tr("Delete on remote")).Disabled(a.actionBusy).OnClick(handler(func() {
					a.previewJJPushDeletion(entry.remote.Name, entry.branch.Name)
				}))
			}
			kind, label := repository.JJBookmarkTrack, "Track bookmark"
			if entry.branch.JJBookmark.Tracked {
				kind, label = repository.JJBookmarkUntrack, "Untrack bookmark"
			}
			m.Item(tr(label)).Disabled(a.actionBusy).OnClick(handler(func() {
				a.offerJJAction(label, entry.branch.Name+"@"+entry.remote.Name, repository.JJAction{Kind: kind, Name: entry.branch.Name, Remote: entry.remote.Name})
			}))
		}
		if a.canFetchAndTag() {
			m.Item(tr("Fetch remote")).Disabled(a.actionBusy).OnClick(handler(func() { a.beginFetchRemote(entry.remote) }))
		}
		m.Item(tr("Copy branch name")).OnClick(handler(func() { a.notifyCopied(services, "branch name", entry.ref()) }))
		return
	}
	item := func(m *ui.Menu, text string, disabled bool, run func()) *ui.MenuItem {
		return m.Item(text).Disabled(disabled).OnClick(handler(run))
	}
	busy := a.actionBusy
	item(m, tr("Checkout as local branch"), busy, func() { a.openRemoteBranchCheckout(entry.remote, entry.branch) })
	m.Submenu(tr("Other ways to check out"), func(sub *ui.Menu) {
		item(sub, tr("Fetch and check out"), busy, func() { a.confirmFetchAndCheckoutRemoteBranch(entry.remote, entry.branch) })
		item(sub, tr("Checkout detached"), busy, func() { a.confirmCheckoutRemoteBranch(entry.remote, entry.branch) })
		if local, start, ok := a.remoteWorktreeBranch(entry); ok {
			sub.Separator()
			a.branchWorktreeMenuItem(sub, local, start, nil)
		}
	})
	item(m, tr("Merge into current"), busy, func() { a.confirmMergeBranch(branch) })
	item(m, tr("Rebase onto this"), busy, func() { a.confirmRebaseOntoBranch(branch) })
	m.Separator()
	m.Submenu(tr("Sync"), func(sub *ui.Menu) {
		item(sub, tr("Fetch to local"), busy, func() { a.beginFetchRemoteBranchToLocal(entry.remote, entry.branch) })
		item(sub, tr("Fetch remote"), busy, func() { a.beginFetchRemote(entry.remote) })
		item(sub, tr("Set as upstream"), busy, func() { a.beginSetUpstream(entry.remote, entry.branch) })
		if len(entry.remote.URLs) > 0 {
			if _, ok := forkRemoteURL(entry.remote.URLs[0], "owner"); ok {
				sub.Separator()
				item(sub, tr("Add fork remote"), busy, func() {
					a.forkRemoteBase, a.forkRemoteOwner, a.showForkRemote = entry.remote.URLs[0], "", true
				})
			}
		}
	})
	m.Separator()
	item(m, tr("Open in graph"), false, func() { a.openBranchInGraph("refs/remotes/" + entry.ref()) })
	webURL := a.branchWebURL(entry.remote.Name, entry.branch.Name)
	item(m, tr("Open on remote"), webURL == "", func() { a.openWebPage(services, webURL) }).Tooltip(webURL)
	item(m, tr("Compare with current branch"), false, func() { a.compareBranchWithCurrent(entry.ref()) })
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		item(sub, tr("Copy branch name"), false, func() { a.notifyCopied(services, "branch name", entry.ref()) })
		item(sub, tr("Copy web URL"), webURL == "", func() { a.notifyCopied(services, "web URL", webURL) })
		a.copyDeepLinkItem(sub, services, a.branchDeepLink(entry.remote.Name, entry.branch.Name))
	})
	item(m, tr("Select for batch actions"), busy, func() { a.toggleRemoteBranchForBatch(entry.ref()) })
	m.Separator()
	if a.snapshot.Branch != "" {
		m.Submenu(tr("Reset"), func(sub *ui.Menu) { a.resetToRefItems(sub, "refs/remotes/"+entry.ref(), false) })
	}
	m.Submenu(tr("Delete"), func(sub *ui.Menu) {
		item(sub, tr("Remove from list"), busy, func() { a.confirmForgetRemoteBranch(entry.remote, entry.branch) })
		item(sub, tr("Delete remote branch"), busy, func() { a.confirmDeleteRemoteBranch(entry.remote, entry.branch) })
		if local, found := a.localCounterpart(entry); found {
			sub.Separator()
			item(sub, tr("Delete local branch"), busy, func() { a.confirmDeleteBranch(local) })
			item(sub, tr("Force delete local branch"), busy, func() { a.confirmForceDeleteBranch(local) })
			item(sub, tr("Delete local and remote branch"), busy, func() { a.confirmDeleteLocalAndRemote(local, entry, false) })
			item(sub, tr("Force delete local and remote branch"), busy, func() { a.confirmDeleteLocalAndRemote(local, entry, true) })
		}
	})
}

// remoteBranchPage is the right side of the page for a remote branch: what it
// is and what can be done with it, over its commits and the chosen commit.
func (a *app) remoteBranchPage(entry remoteBranchEntry) {
	branch := remoteLocalBranch(entry.remote, entry.branch)
	// The full ref, so a local branch or tag of the same name cannot be read
	// in its place.
	commits := repository.Branch{Name: "refs/remotes/" + entry.ref(), DisplayName: entry.ref()}
	busy := func() bool { return a.actionBusy }
	services := currentServices()
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(16, 16, 0, 16))).Children(func() {
		a.branchPagePanes(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
				ui.Text(entry.ref()).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(entry.ref()).
					OnPointer(safeEvent(onDoubleClick(func() { a.notifyCopied(services, "title", entry.ref()) })))
				pillBadge(tr("Remote"))
				if a.jjMode() {
					jjBookmarkBadges(entry.branch.JJBookmark, true, nil)
				}
				ui.Text(trf("On %s", entry.remote.Name)).Style(s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				if !a.canMutateGitWorkspace() {
					return
				}
				iconButton("Rebase onto this", "Rebase onto this", rebaseIcon, busy, func() { a.confirmRebaseOntoBranch(branch) })
				iconButton("Merge into current", "Merge into current", mergeIcon, busy, func() { a.confirmMergeBranch(branch) })
				primaryIconButton("Checkout", "Check this branch out as a local branch", branchIcon, busy, func() {
					a.openRemoteBranchCheckout(entry.remote, entry.branch)
				})
			})
		}, func() repository.Branch { return commits })
	})
}

// shownBranchName is the name the commits on the page are read by: the full
// ref of a remote branch, or the local branch's name.
func (a *app) shownBranchName() string {
	if entry, ok := a.chosenTrackingBranch(); ok {
		return "refs/remotes/" + entry.ref()
	}
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		return a.snapshot.Branches[a.selectedBranch].Name
	}
	return ""
}

// branchSearchField is the list's quick search. It shows no count: the group
// headings carry the numbers.
func (a *app) branchSearchField(onChange func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		// The magnifier sits inside the field, as the filter dialog's do.
		field := searchField(bindFunc(func() string { return a.branchSearch }, func(v string) {
			a.branchSearch = v
			onChange()
		})).Placeholder(tr("Filter by name, upstream, or commit"))
		a.sectionSearch[sectionBranches] = recordedField(field.Element).Label(tr("Search branches")).Style(s.Grow(1), s.Height(36))
	})
}

func jjBookmarkBadges(state repository.JJBookmarkState, remote bool, selected func() bool) {
	if state.WorkingCopy {
		rowBadge("@", selected).Tooltip(tr("Working copy"))
	}
	if state.ConflictTargets != "" {
		rowBadge(tr("Conflict"), selected).Tooltip(state.ConflictTargets)
	}
	if remote {
		switch {
		case state.PendingDeletion:
			rowBadge(tr("Pending deletion"), selected)
		case state.Tracked:
			rowBadge(tr("Tracked"), selected)
		default:
			rowBadge(tr("Untracked"), selected)
		}
	}
}
