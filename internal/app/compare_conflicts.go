package app

import (
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// mergeCheckSession is optional: a session that cannot merge in memory has no
// Conflicts view to offer.
type mergeCheckSession interface {
	CheckMerge(ctx context.Context, base, compare string) (repository.MergeCheck, error)
	MergeCheckFile(ctx context.Context, tree, path string) (string, error)
}

// compareConflictsState is the Conflicts view's result: whether merging the
// second ref into the first would conflict, found without changing anything.
type compareConflictsState struct {
	check repository.MergeCheck
	err   string
	// hunks is how many conflicting hunks the chosen file has, 0 when it has
	// no markers to count.
	hunks int
	// view is what the two panes compare: ours with theirs, or the common
	// ancestor with either side, which shows what each side changed.
	view conflictView
}

type conflictView int

const (
	conflictViewSides conflictView = iota
	conflictViewBaseOurs
	conflictViewBaseTheirs
)

// compareConflictReasons are the lines Git said of a conflicted path, for a
// file the panes have no text of.
func (a *app) compareConflictReasons(path string) []string {
	if a.compare.mode != compareModeConflicts {
		return nil
	}
	for _, conflict := range a.compare.conflicts.check.Conflicts {
		if conflict.Path == path {
			return conflict.Messages
		}
	}
	return nil
}

// compareConflictNote says what is in conflict in the chosen file, so the two
// sides below are read as a conflict and not as an ordinary change.
func (a *app) compareConflictNote(path string) {
	if a.compare.mode != compareModeConflicts {
		return
	}
	ui.DynamicOn(live(func() string {
		if hunks := a.compare.conflicts.hunks; hunks > 0 {
			return trf("%[1]d conflicting hunks", hunks)
		}
		return tr("Conflict")
	}), func(text string) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			selected := bindFunc(func() int { return int(a.compare.conflicts.view) }, func(index int) {
				a.compare.conflicts.view = conflictView(index)
				a.clearCompareDiff()
			})
			recordedInput(ui.Segmented(selected, tr("Ours vs theirs"), tr("Base → ours"), tr("Base → theirs")).Element).
				Label(tr("Conflict view")).Style(s.NoShrink(true))
			badgePill(conflictIcon, text, "", s.Palette.Warning)
		})
	})
}

// compareMergeMode says the refs mean "merge To into From": the modes that
// look at what a merge would bring or do.
func (a *app) compareMergeMode() bool {
	return a.compare.mode == compareModeBranch || a.compare.mode == compareModeConflicts
}

// startConflictCheck reads, for beginCompare, whether merging `to` into `from`
// would conflict. Nothing in the repository changes.
func (a *app) startConflictCheck(from, to string) {
	a.compare.conflicts = compareConflictsState{}
	session := a.session
	generation := a.generation
	token := a.compare.token
	root, jj := a.snapshot.Root, a.jjMode()
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		readFrom, readTo, _, err := pinComparison(ctx, session, root, jj, from, to)
		var check repository.MergeCheck
		if checker, ok := session.(mergeCheckSession); ok && err == nil {
			// Refs are merged by name, as Git's messages repeat them; only the
			// working tree has none.
			mergeFrom, mergeTo := from, to
			if from == compareWorkingTree {
				mergeFrom = readFrom
			}
			if to == compareWorkingTree {
				mergeTo = readTo
			}
			check, err = checker.CheckMerge(ctx, mergeFrom, mergeTo)
			for _, conflict := range check.Conflicts {
				for index, message := range conflict.Messages {
					if from == compareWorkingTree {
						message = strings.ReplaceAll(message, readFrom, tr("Working tree"))
					}
					if to == compareWorkingTree {
						message = strings.ReplaceAll(message, readTo, tr("Working tree"))
					}
					conflict.Messages[index] = message
				}
			}
		} else if err == nil {
			err = repository.ErrMergeCheckUnsupported
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.filesLoading = false
			switch {
			case errors.Is(err, repository.ErrMergeCheckUnsupported):
				a.compare.conflicts.err = tr("This Git cannot check a merge without doing it; Git 2.38 or newer is needed.")
			case err != nil:
				a.compare.conflicts.err = safeError(err)
				errors.As(err, &a.compare.ambiguous)
			default:
				a.compare.conflicts.check = check
				// The conflicted files are listed and read like any comparison's
				// files, as the two refs' own versions side by side.
				files := make([]repository.CommitFile, len(check.Conflicts))
				for index, conflict := range check.Conflicts {
					files[index] = repository.CommitFile{Path: conflict.Path, Status: "M"}
				}
				a.compare.files = files
				a.compare.pinnedFrom, a.compare.pinnedTo = readFrom, readTo
				a.restoreComparePlace()
				a.rememberCompareRefs(from, to)
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// selectConflict chooses a conflicted file and reads its merged text.
// compareConflictsView is the Conflicts tab's result: a read-only report of
// what merging the second ref into the first would do.
func (a *app) compareConflictsView() {
	type shown struct {
		loading, unread bool
		err, from, to   string
		conflicts       int
	}
	center := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() shown {
		return shown{a.compare.filesLoading, a.compare.appliedFrom == "", a.compare.conflicts.err,
			shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo), len(a.compare.conflicts.check.Conflicts)}
	}), func(now shown) {
		switch {
		case now.loading:
			ui.Row().Style(center, s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Checking for conflicts"))
				ui.Text(tr("Checking for conflicts…")).Style(muted)
			})
		case now.unread:
			a.emptyRegion("empty-compare", tr("Choose two refs, then Compare."), ui.Column().Style(center, s.Gap(6))).Children(func() {
				ui.Text(tr("Choose two refs, then Compare.")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Conflicts checks whether merging the second ref into the first would conflict.")).Style(muted)
			})
		case now.err != "":
			ui.Column().Style(center, s.Gap(10)).Children(func() {
				ui.Text(tr("The merge could not be checked.")).Style(s.FontWeight(s.Bold))
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				a.compareCandidates()
				navButton(tr("Try again")).OnClick(handler(a.beginCompare))
			})
		default:
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Overflow(s.Clip)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					badgePill(lockIcon, tr("Read-only"),
						tr("This check merges in memory. Nothing in your working tree, index or branches changes."), s.Palette.Accent)
					if now.conflicts == 0 {
						badgePill(commandSuccessIcon, trf("No conflicts: %[2]s merges into %[1]s cleanly", now.from, now.to), "", s.Palette.Success)
					} else {
						badgePill(conflictIcon, trf("%[3]d files would conflict merging %[2]s into %[1]s", now.from, now.to, now.conflicts), "", s.Palette.Warning)
					}
				})
				if now.conflicts == 0 {
					ui.Column().Style(center).Children(func() {
						ui.Text(tr("Nothing needs resolving before this merge.")).Style(muted)
					})
					return
				}
				a.compareFilesView()
			})
		}
	})
}

// conflictKind is the part of Git's message that names the kind of conflict:
// "content", "modify/delete", "add/add".
func conflictKind(message string) string {
	if open := strings.Index(message, "("); open >= 0 {
		if end := strings.Index(message[open:], ")"); end > 0 {
			return message[open+1 : open+end]
		}
	}
	return message
}
