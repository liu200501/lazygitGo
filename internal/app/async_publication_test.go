package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func acknowledgeAsyncPublications(a *app) <-chan bool {
	acknowledged := make(chan bool, 8)
	a.updateChanged = func(fn func() bool) { acknowledged <- fn() }
	return acknowledged
}

type controlledHistoryPublicationSession struct {
	fakeSession
	started chan int
	release chan []repository.Commit
}

func (s *controlledHistoryPublicationSession) RecentCommits(_ context.Context, _, skip int) ([]repository.Commit, error) {
	s.started <- skip
	return <-s.release, nil
}

func TestHistoryPageRepaintsOnlyWhenVisible(t *testing.T) {
	for _, test := range []struct {
		name    string
		tab     int
		repaint bool
	}{
		{name: "history", tab: sectionHistory, repaint: true},
		{name: "graph", tab: sectionGraph, repaint: true},
		{name: "hidden", tab: sectionChanges, repaint: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := &controlledHistoryPublicationSession{
				started: make(chan int, 1),
				release: make(chan []repository.Commit, 1),
			}
			a := newApp(fakeOpener{})
			a.session = session
			a.workspaceTab = test.tab
			a.commitsMore = true
			a.snapshot.Commits = []repository.Commit{{Hash: "current"}}
			acknowledged := acknowledgeAsyncPublications(a)

			a.requestMoreCommits()
			if skip := <-session.started; skip != 1 {
				t.Fatalf("history page skip = %d, want 1", skip)
			}
			session.release <- []repository.Commit{{Hash: "older"}}
			if repaint := <-acknowledged; repaint != test.repaint {
				t.Fatalf("history page repaint = %v, want %v", repaint, test.repaint)
			}
			if a.commitsLoading || len(a.snapshot.Commits) != 2 || a.snapshot.Commits[1].Hash != "older" {
				t.Fatalf("history page did not publish its state: loading=%v commits=%#v", a.commitsLoading, a.snapshot.Commits)
			}
		})
	}
}

func TestStaleHistoryPageDoesNotRepaint(t *testing.T) {
	session := &controlledHistoryPublicationSession{
		started: make(chan int, 1),
		release: make(chan []repository.Commit, 1),
	}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionHistory
	a.commitsMore = true
	a.snapshot.Commits = []repository.Commit{{Hash: "current"}}
	acknowledged := acknowledgeAsyncPublications(a)

	a.requestMoreCommits()
	<-session.started
	a.commitsToken++
	a.commitsLoading = false
	session.release <- []repository.Commit{{Hash: "stale"}}
	if <-acknowledged {
		t.Fatal("a stale history page requested a repaint")
	}
	if len(a.snapshot.Commits) != 1 || a.snapshot.Commits[0].Hash != "current" {
		t.Fatalf("a stale history page replaced commits: %#v", a.snapshot.Commits)
	}
}

type controlledCommitDetailPublicationSession struct {
	fakeSession
	started chan string
	release chan []repository.CommitFile
}

type controlledTagDetailPublicationSession struct {
	fakeSession
	started chan string
	release map[string]chan repository.TagDetails
}

func (s *controlledTagDetailPublicationSession) TagDetails(_ context.Context, name string) (repository.TagDetails, error) {
	s.started <- name
	return <-s.release[name], nil
}

func (s *controlledTagDetailPublicationSession) MergeTag(context.Context, string, string, string) error {
	return nil
}

func TestTagDetailsLoadOnlyTheSelectedTagAndRejectStaleResults(t *testing.T) {
	session := &controlledTagDetailPublicationSession{
		started: make(chan string, 2),
		release: map[string]chan repository.TagDetails{
			"v1": make(chan repository.TagDetails, 1),
			"v2": make(chan repository.TagDetails, 1),
		},
	}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionTags
	a.snapshot.HeadHash = "head"
	acknowledged := acknowledgeAsyncPublications(a)

	first := repository.Tag{Name: "v1"}
	second := repository.Tag{Name: "v2"}
	a.requestTagDetails(first)
	if got := <-session.started; got != first.Name {
		t.Fatalf("first tag read = %q, want %q", got, first.Name)
	}
	// Asking for the same selected tag again must not start duplicate work.
	a.requestTagDetails(first)
	select {
	case duplicate := <-session.started:
		t.Fatalf("duplicate tag read started for %q", duplicate)
	default:
	}

	a.requestTagDetails(second)
	if got := <-session.started; got != second.Name {
		t.Fatalf("second tag read = %q, want %q", got, second.Name)
	}
	session.release[first.Name] <- repository.TagDetails{Name: first.Name, Commit: repository.Commit{Hash: "first"}}
	if <-acknowledged {
		t.Fatal("stale tag details requested a repaint")
	}
	session.release[second.Name] <- repository.TagDetails{Name: second.Name, Commit: repository.Commit{Hash: "second"}}
	if !<-acknowledged {
		t.Fatal("selected tag details did not request a repaint")
	}
	if got := a.tagDetails.detail; got.Name != second.Name || got.Commit.Hash != "second" {
		t.Fatalf("selected tag details = %#v, want v2/second", got)
	}
}

func (s *controlledCommitDetailPublicationSession) CommitFiles(_ context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	s.started <- commit.Hash
	return <-s.release, nil
}

func TestCommitDetailPublicationsRepaintOnlyWhenVisible(t *testing.T) {
	for _, test := range []struct {
		name    string
		tab     int
		repaint bool
	}{
		{name: "history", tab: sectionHistory, repaint: true},
		{name: "graph", tab: sectionGraph, repaint: true},
		{name: "reflog", tab: sectionReflog, repaint: true},
		{name: "hidden", tab: sectionChanges, repaint: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := &controlledCommitDetailPublicationSession{
				started: make(chan string, 1),
				release: make(chan []repository.CommitFile, 1),
			}
			a := newApp(fakeOpener{})
			a.session = session
			a.workspaceTab = sectionHistory
			acknowledged := acknowledgeAsyncPublications(a)
			a.requestCommitDetails(repository.Commit{Hash: "commit"})
			<-session.started
			// The result still belongs in the page's model, but switching away
			// before it arrives must not repaint the section now on screen.
			a.workspaceTab = test.tab
			session.release <- []repository.CommitFile{{Path: "current.go"}}
			if repaint := <-acknowledged; repaint != test.repaint {
				t.Fatalf("commit detail repaint = %v, want %v", repaint, test.repaint)
			}
			if a.commitFilesLoading || len(a.commitFiles) != 1 || a.commitFiles[0].Path != "current.go" {
				t.Fatalf("commit details were not published: loading=%v files=%#v", a.commitFilesLoading, a.commitFiles)
			}
		})
	}
}

func TestStaleCommitDetailsDoNotRepaintTheCommitList(t *testing.T) {
	session := &controlledCommitDetailPublicationSession{
		started: make(chan string, 1),
		release: make(chan []repository.CommitFile, 1),
	}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionHistory
	published := make(chan bool, 1)
	a.update = func(fn func()) {
		fn()
		published <- true
	}
	a.updateChanged = func(fn func() bool) { published <- fn() }

	a.requestCommitDetails(repository.Commit{Hash: "old"})
	<-session.started
	// Choosing another commit makes the in-flight result irrelevant before it
	// arrives. Publishing it must not schedule a frame for the unchanged list.
	a.commitFilesHash = "new"
	session.release <- []repository.CommitFile{{Path: "stale.txt"}}
	if repaint := <-published; repaint {
		t.Fatal("stale commit files repainted the commit list")
	}
}

type controlledCommitDiffPublicationSession struct {
	fakeSession
	started chan string
	release chan repository.Diff
}

func (s *controlledCommitDiffPublicationSession) CommitFileDiff(_ context.Context, _ repository.Commit, file repository.CommitFile, _ repository.DiffOptions) (repository.Diff, error) {
	s.started <- file.Path
	return <-s.release, nil
}

func TestCommitDiffPublicationsRepaintOnlyWhenVisible(t *testing.T) {
	for _, test := range []struct {
		name    string
		tab     int
		repaint bool
	}{
		{name: "history", tab: sectionHistory, repaint: true},
		{name: "graph", tab: sectionGraph, repaint: true},
		{name: "reflog", tab: sectionReflog, repaint: true},
		{name: "hidden", tab: sectionChanges, repaint: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := &controlledCommitDiffPublicationSession{
				started: make(chan string, 1),
				release: make(chan repository.Diff, 1),
			}
			a := newApp(fakeOpener{})
			a.session = session
			a.workspaceTab = sectionHistory
			acknowledged := acknowledgeAsyncPublications(a)
			a.requestCommitFileDiff(repository.Commit{Hash: "commit"}, repository.CommitFile{Path: "current.go"})
			<-session.started
			a.workspaceTab = test.tab
			session.release <- repository.Diff{}
			if repaint := <-acknowledged; repaint != test.repaint {
				t.Fatalf("commit diff repaint = %v, want %v", repaint, test.repaint)
			}
			if a.commitDiffLoading || a.commitDiffState == nil {
				t.Fatalf("commit diff was not published: loading=%v state=%p", a.commitDiffLoading, a.commitDiffState)
			}
		})
	}
}

func TestCommitDetailRetryStillRunsAfterGenerationCleanup(t *testing.T) {
	session := &controlledCommitDetailPublicationSession{
		started: make(chan string, 1),
		release: make(chan []repository.CommitFile, 1),
	}
	a := newApp(fakeOpener{})
	a.session = session
	published := make(chan struct{}, 2)
	a.update = func(fn func()) {
		fn()
		published <- struct{}{}
	}
	commit := repository.Commit{Hash: "commit"}

	a.requestCommitDetails(commit)
	<-session.started
	a.generation++
	session.release <- []repository.CommitFile{{Path: "stale.txt"}}
	<-published
	if a.commitFilesHash != "" || a.commitFilesLoading || len(a.commitFiles) != 0 {
		t.Fatalf("stale commit details did not reset retry state: hash=%q loading=%v files=%#v",
			a.commitFilesHash, a.commitFilesLoading, a.commitFiles)
	}

	a.requestCommitDetails(commit)
	<-session.started
	session.release <- []repository.CommitFile{{Path: "current.txt"}}
	<-published
	if len(a.commitFiles) != 1 || a.commitFiles[0].Path != "current.txt" || a.commitFilesLoading {
		t.Fatalf("retried commit details were not installed: loading=%v files=%#v", a.commitFilesLoading, a.commitFiles)
	}
}

type controlledStashPublicationSession struct {
	fakeSession
	started chan int
	release chan []repository.CommitFile
}

func (s *controlledStashPublicationSession) StashFiles(_ context.Context, index int) ([]repository.CommitFile, error) {
	s.started <- index
	return <-s.release, nil
}

func TestStaleStashGenerationRepaintsRetryCleanup(t *testing.T) {
	session := &controlledStashPublicationSession{
		started: make(chan int, 1),
		release: make(chan []repository.CommitFile, 1),
	}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionStash
	acknowledged := acknowledgeAsyncPublications(a)
	stash := repository.Stash{Index: 0, Hash: "stash"}

	a.requestStashDetails(stash)
	<-session.started
	a.generation++
	session.release <- []repository.CommitFile{{Path: "stale.txt"}}
	if !<-acknowledged {
		t.Fatal("visible retry cleanup did not request a repaint")
	}
	if a.stashFilesHash != "" || a.stashFilesLoading || len(a.stashFiles) != 0 {
		t.Fatalf("stale stash read did not reset retry state: hash=%q loading=%v files=%#v",
			a.stashFilesHash, a.stashFilesLoading, a.stashFiles)
	}

	a.requestStashDetails(stash)
	<-session.started
	session.release <- []repository.CommitFile{{Path: "current.txt"}}
	if !<-acknowledged {
		t.Fatal("retried stash details did not request a repaint")
	}
	if len(a.stashFiles) != 1 || a.stashFiles[0].Path != "current.txt" || a.stashFilesLoading {
		t.Fatalf("retried stash details were not installed: loading=%v files=%#v", a.stashFilesLoading, a.stashFiles)
	}
}

type controlledChangePublicationSession struct {
	fakeSession
	diffStarted chan struct{}
	diffRelease chan struct{}
}

func (s *controlledChangePublicationSession) Diff(context.Context, repository.File, repository.DiffOptions) (repository.Diff, error) {
	close(s.diffStarted)
	<-s.diffRelease
	return repository.Diff{}, nil
}

type controlledClonePublicationOpener struct {
	fakeOpener
	reported chan func(repository.CloneProgress)
	release  chan error
}

func (o *controlledClonePublicationOpener) Clone(_ context.Context, _ repository.CloneOptions, report func(repository.CloneProgress)) error {
	o.reported <- report
	return <-o.release
}

func TestClonePublicationsSkipDuplicateAndStaleProgress(t *testing.T) {
	opener := &controlledClonePublicationOpener{
		reported: make(chan func(repository.CloneProgress), 1),
		release:  make(chan error, 1),
	}
	a := newApp(opener)
	acknowledged := acknowledgeAsyncPublications(a)
	options, _ := cloneOptionsFixture()
	a.openCloneForm()
	a.cloneURL = options.URL
	a.cloneDestination = options.Destination
	a.beginClone()
	report := <-opener.reported
	progress := repository.CloneProgress{Phase: "Receiving objects", Current: 3, Total: 12, Percent: 25, Fraction: 0.25, Known: true}

	report(progress)
	if !<-acknowledged {
		t.Fatal("new clone progress did not request a repaint")
	}
	report(progress)
	if <-acknowledged {
		t.Fatal("duplicate clone progress requested a repaint")
	}

	a.cancelCloneOperation()
	report(repository.CloneProgress{Phase: "Stale progress"})
	if <-acknowledged {
		t.Fatal("stale clone progress requested a repaint")
	}
	opener.release <- context.Canceled
	if <-acknowledged {
		t.Fatal("a cancelled clone completion requested a repaint")
	}
	if a.state != stateEmpty || a.cloneOpen || a.cloneProgress.Known {
		t.Fatalf("a cancelled clone changed visible state: state=%v open=%v progress=%#v",
			a.state, a.cloneOpen, a.cloneProgress)
	}
}

func TestEmptyCloneParentSelectionDoesNotRepaint(t *testing.T) {
	started := make(chan mygo.OpenDialogOptions, 1)
	release := make(chan []string, 1)
	restore := chooseCloneParent
	chooseCloneParent = func(options mygo.OpenDialogOptions) ([]string, error) {
		started <- options
		return <-release, nil
	}
	t.Cleanup(func() { chooseCloneParent = restore })

	a := newApp(fakeOpener{})
	acknowledged := acknowledgeAsyncPublications(a)
	a.openCloneForm()
	a.cloneURL = "git@example.com:owner/project.git"
	destination := a.cloneDestination
	a.browseCloneParent()
	<-started
	release <- nil
	if <-acknowledged {
		t.Fatal("an empty clone parent selection requested a repaint")
	}
	if !a.cloneOpen || a.cloneDestination != destination || a.cloneError != "" {
		t.Fatalf("an empty clone parent selection changed the form: open=%v destination=%q error=%q",
			a.cloneOpen, a.cloneDestination, a.cloneError)
	}
}
