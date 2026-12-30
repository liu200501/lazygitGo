package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// sectionParts are the lists of the repository's details that a page shows.
// The history and the working tree have reads of their own.
var sectionParts = map[int]repository.SnapshotPart{
	sectionBranches:     repository.PartBranches,
	sectionPullRequests: repository.PartBranches, // the remotes name the host
	sectionStash:        repository.PartStashes,
	sectionTags:         repository.PartTags,
	sectionWorktrees:    repository.PartWorktrees,
	sectionSubmodules:   repository.PartSubmodules,
	sectionReflog:       repository.PartReflog,
	sectionJournal:      repository.PartJournal,
}

// sectionDetails is what is known of a repository whose details are on their
// way.
type sectionDetails struct {
	// generation is the opened repository the rest is about.
	generation uint64
	all        bool
	// streamed has every list handed over as it is read, without asking.
	streamed bool
	// asked holds the snapshot each part was asked for.
	asked map[repository.SnapshotPart]uint64
	read  map[repository.SnapshotPart]bool
}

func (a *app) knownDetails() *sectionDetails {
	if a.sectionDetails.generation != a.generation || a.sectionDetails.asked == nil {
		a.sectionDetails = sectionDetails{generation: a.generation,
			asked: map[repository.SnapshotPart]uint64{}, read: map[repository.SnapshotPart]bool{}}
	}
	return &a.sectionDetails
}

// readShownSection reads the list of the page on screen by itself while the
// repository's details are read, so that the page the user is on comes first.
func (a *app) readShownSection() {
	part := sectionParts[a.workspaceTab]
	known := a.knownDetails()
	if part == repository.PartNone || !a.repositoryDetailsLoading || known.all || known.streamed || known.read[part] ||
		known.asked[part] == a.snapshotSeq {
		return
	}
	session, ok := a.session.(repository.SnapshotPartSession)
	if !ok {
		return
	}
	generation, sequence, core := a.generation, a.snapshotSeq, a.snapshot
	known.asked[part] = sequence
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		read, err := session.SnapshotPart(ctx, core, part)
		if err != nil {
			return // the details read it again, and report what is wrong
		}
		a.updateChanged(func() bool {
			return a.showReadPart(part, read, generation, sequence)
		})
	}()
}

// showReadPart shows a page's list ahead of the rest of the details.
func (a *app) showReadPart(part repository.SnapshotPart, read repository.Snapshot, generation, sequence uint64) bool {
	// The details are at least as new, and so is an action's result.
	if generation != a.generation || sequence != a.snapshotSeq || !a.repositoryDetailsLoading || a.actionBusy {
		return false
	}
	selected := a.captureSelection("")
	a.snapshot = a.snapshot.WithPart(part, read)
	a.knownDetails().read[part] = true
	if part == repository.PartBranches {
		// The snapshot keeps its number, by which the rows are otherwise known
		// to be old: the choice restored below would look in the empty ones.
		a.branchRowsVersion++
	}
	if part == repository.PartReflog {
		a.resetReflogPaging(a.snapshot)
	}
	a.restoreSelection(selected)
	if part == repository.PartBranches {
		a.resumeBranch()
		a.loadWaitingRequests()
	}
	return true
}

// sectionReading says that a page's empty list is one not read yet.
func (a *app) sectionReading(section int) bool {
	known := a.knownDetails()
	return a.repositoryDetailsLoading && !known.all && !known.read[sectionParts[section]]
}

// emptyList is what a page shows in place of a list without rows: that it is
// being read, or else none.
func (a *app) emptyList(section int, none func()) {
	ui.Show(live(func() bool { return a.sectionReading(section) }), func() {
		loadingPane("Loading…", "Loading…")
	}, none)
}

// emptyMark is what an empty pane shows: the icon of what is missing, over the
// words. The pane centers them and keeps them apart.
func emptyMark(icon *ui.SVG, words string) {
	ui.Icon(icon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
	ui.Text(tr(words)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
}
