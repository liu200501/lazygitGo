package app

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Branches that were squash merged: the default branch has their changes under
// other commits, so Git calls them unmerged and they pile up.

// branchSquash is the answer for one branch. key names the two commits it was
// worked out from; base is empty when the branch is not squash merged.
type branchSquash struct{ key, base string }

const (
	// squashScanLimit bounds the branches looked at for one snapshot.
	squashScanLimit = 500
	squashScanBatch = 20
	squashScanTime  = 2 * time.Minute
)

// squashMergedInto names the branch that has this one's changes, or "".
func (a *app) squashMergedInto(name string) string { return a.branchTools.squashed[name].base }

// loadSquashMerged looks for squash-merged branches in the background, and
// remembers each answer for as long as neither tip moves.
func (a *app) loadSquashMerged() {
	state := &a.branchTools
	current := state.squashGeneration == a.generation
	if a.session == nil || current && (state.squashLoading || state.squashSeq == a.snapshotSeq) ||
		!a.canMutateGitWorkspace() {
		return
	}
	checker, canCheck := a.session.(repository.SquashMergedSession)
	health, canList := a.session.(branchHealthSession)
	tips, canRead := a.session.(repository.BranchTipsSession)
	if !canCheck || !canList || !canRead {
		return
	}
	known := state.squashed
	if !current {
		known = nil
	}
	state.squashLoading, state.squashGeneration, state.squashSeq = true, a.generation, a.snapshotSeq
	state.squashRun++
	generation, run := a.generation, state.squashRun
	parent := a.branchPageContext()
	go func() {
		publish := func(found map[string]branchSquash, done bool) {
			found = maps.Clone(found)
			a.updateChanged(func() bool {
				if generation != a.generation || run != a.branchTools.squashRun {
					return false
				}
				a.branchTools.squashed = found
				if done {
					a.branchTools.squashLoading = false
					// The branches may have changed while they were looked at.
					if a.workspaceTab == sectionBranches {
						a.loadSquashMerged()
					}
				}
				a.branchRowsVersion++
				return true
			})
		}
		found := map[string]branchSquash{}
		// Last, so that a scan that fails still ends.
		defer func() { publish(found, true) }()
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, squashScanTime)
		defer cancel()
		branches, err := health.BranchHealth(ctx)
		if err != nil || branches.Default == "" {
			return
		}
		at, err := tips.BranchTips(ctx)
		if err != nil {
			return
		}
		checked := 0
		for _, entry := range branches.Branches {
			if entry.Remote || entry.Merged || entry.Name == branches.Default {
				continue
			}
			key := at[branches.Default].Hash + ":" + at[entry.Name].Hash
			if old, ok := known[entry.Name]; ok && old.key == key {
				found[entry.Name] = old
				continue
			}
			if checked == squashScanLimit || ctx.Err() != nil {
				continue
			}
			checked++
			base, merged, err := checker.BranchSquashMerged(ctx, branches.Default, entry.Name)
			if err != nil {
				// It stays an ordinary branch, and is asked again next time.
				continue
			}
			if !merged {
				base = ""
			}
			found[entry.Name] = branchSquash{key, base}
			if checked%squashScanBatch == 0 {
				publish(found, false)
			}
		}
	}()
}

// squashMergedBranches are the branches that can go because their changes are
// in the default branch. One checked out in a worktree cannot.
func (a *app) squashMergedBranches() []string {
	var names []string
	for _, branch := range a.snapshot.Branches {
		if _, checkedOut := a.branchWorktree(branch.Name); !branch.Head && !checkedOut && a.squashMergedInto(branch.Name) != "" {
			names = append(names, branch.Name)
		}
	}
	return names
}

func (a *app) confirmDeleteSquashMerged() {
	names := a.squashMergedBranches()
	if len(names) == 0 || a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:   "Delete Squash-Merged Branches",
		message: trf("Delete %d squash-merged branches?", len(names)),
		detail: branchNameList(names) + "\n\n" + trf("Their changes are already in %s. Deletions can be undone from the Safety Journal.",
			a.squashMergedInto(names[0])),
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteMergedBranches(names, tr("Deleted the squash-merged branches")) },
	})
}

// deleteMergedBranches deletes those of the branches that are merged, squashed
// or not, and says which it kept.
func (a *app) deleteMergedBranches(names []string, done string) {
	a.guardDeleteBranches(names, func(names []string) {
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
			var failed []string
			for _, name := range names {
				if err := deleteMergedBranch(ctx, session, name); err != nil {
					failed = append(failed, name)
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("could not delete: %s (not fully merged or checked out elsewhere)", strings.Join(failed, ", "))
			}
			return nil
		}, nil)
	})
}

// deleteMergedBranch deletes a branch Git finds merged, or whose changes the
// default branch has by a squash merge. That is checked again here: the list
// may be older than the branch.
func deleteMergedBranch(ctx context.Context, session repository.Session, name string) error {
	branches := requireBranchRemoteSession(session)
	err := branches.DeleteBranch(ctx, name, false)
	if isUnmergedBranchError(err) && branchSquashMerged(ctx, session, name) {
		return branches.DeleteBranch(ctx, name, true)
	}
	return err
}

func branchSquashMerged(ctx context.Context, session any, name string) bool {
	checker, ok := session.(repository.SquashMergedSession)
	if !ok {
		return false
	}
	_, merged, err := checker.BranchSquashMerged(ctx, "", name)
	return err == nil && merged
}

// squashMergedBadge marks a branch in the list.
func squashMergedBadge(base string, row ui.ListRow) {
	ui.Row().Tooltip(trf("%s already has this branch's changes. It can be deleted.", base)).
		Style(s.NoShrink(true), s.Align(s.Center), s.FontSize(11), s.Padding(0, 6), s.BorderWidth(1), cornerRadius(999),
			themed(func(t *ui.Theme) s.Attr {
				if row.Selected() {
					return s.Of(s.TextColor(t.AccentText), s.BorderColor(t.AccentText.Alpha(0.6)))
				}
				violet := s.Hex("#8b5cf6")
				if t.Dark {
					violet = s.Hex("#a78bfa")
				}
				return s.Of(s.TextColor(violet), s.BorderColor(violet.Alpha(0.5)))
			})).
		Children(func() { ui.Text(tr("Squash merged")).Style(s.SingleLine(true)) })
}
