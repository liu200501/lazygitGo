package app

import (
	"bytes"
	"image"
	"image/draw"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommitActionButtonsUseDistinctIcons(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{Hash: strings.Repeat("a", 40), Parents: []string{strings.Repeat("b", 40)}}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Padding(8)).Children(func() { a.commitActionIcons(commit) })
	}, 500, 48)
	t.Cleanup(tt.Close)
	tt.SetDark(true)
	tt.Frame()
	for _, pair := range [][2]string{
		{"Soft reset to this commit", "Mixed reset to this commit"},
		{"Compare commit with HEAD", "Compare parent with commit"},
	} {
		first, firstOK := tt.Find(pair[0])
		second, secondOK := tt.Find(pair[1])
		if !firstOK || !secondOK {
			t.Fatalf("action buttons %q are missing", pair)
		}
		crop := func(r ui.Rect) *image.RGBA {
			bounds := image.Rect(0, 0, int(r.W), int(r.H))
			icon := image.NewRGBA(bounds)
			draw.Draw(icon, bounds, tt.Image(), image.Point{X: int(r.X), Y: int(r.Y)}, draw.Src)
			return icon
		}
		firstIcon, secondIcon := crop(first), crop(second)
		if firstIcon.Bounds().Size() != secondIcon.Bounds().Size() {
			t.Fatalf("action buttons %q have different sizes: %+v %+v", pair, first, second)
		}
		if bytes.Equal(firstIcon.Pix, secondIcon.Pix) {
			t.Errorf("action buttons %q render the same icon", pair)
		}
	}
}

func TestInternalRecoveryMetadataDoesNotLoadItsArchiveAsCommitFiles(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{
		Hash:      "metadata",
		ShortHash: "metadata",
		Subject:   "lazygitGo workspace metadata",
	}
	tester := ui.NewTester(func() {
		a.commitDetailBody(chosenCommit(&commit), "Select a commit", nil, a.historyCommitDetailViewState())
	}, 800, 600)
	t.Cleanup(tester.Close)
	tester.Frame()
	if !tester.HasText(tr("Internal recovery structure")) {
		t.Fatal("workspace metadata does not explain why its archive tree is not diffed")
	}
	if a.commitFilesHash != "" || a.commitFilesLoading {
		t.Fatal("workspace metadata tried to load its archive tree as ordinary commit files")
	}
}

func TestEmptyInternalRecoveryHelperExplainsThatLoadingFinished(t *testing.T) {
	commit := repository.Commit{
		Subject: "lazygitGo conflicted index snapshot",
		Parents: []string{"0123456789abcdef"},
	}
	tester := ui.NewTester(func() {
		emptyCommitNotice(commit)
	}, 600, 240)
	t.Cleanup(tester.Close)
	tester.Frame()
	if !tester.HasText(tr("Internal recovery structure")) ||
		!tester.HasText(tr("This helper commit has no changes against its first parent. Nothing failed to load.")) {
		t.Fatal("an empty internal helper still looks like a failed or unfinished load")
	}
}

func TestEmptyRecoveryPointExplainsWhereItsSavedContentLives(t *testing.T) {
	commit := repository.Commit{
		Subject:       "After force checkout main",
		Parents:       []string{"0123456789abcdef", "fedcba9876543210"},
		RecoveryPoint: true,
	}
	tester := ui.NewTester(func() {
		emptyCommitNotice(commit)
	}, 700, 260)
	t.Cleanup(tester.Close)
	tester.Frame()
	if !tester.HasText(tr("Recovery snapshot")) ||
		!tester.HasText(tr("This recovery snapshot has no changes against its first parent. Its saved index, untracked files, and recovery metadata are retained in the other parents. Nothing failed to load.")) {
		t.Fatal("an empty recovery point still uses the ordinary merge explanation")
	}
}

// An empty commit keeps the two panes, so moving to it and on does not jump.
func TestEmptyCommitKeepsBothPanes(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{
		Hash:          "recovery-snapshot",
		ShortHash:     "recovery",
		Subject:       "After force checkout main",
		Parents:       []string{"0123456789abcdef", "fedcba9876543210"},
		RecoveryPoint: true,
	}
	a.commitFilesHash = commit.Hash
	a.commitFiles = []repository.CommitFile{}
	tester := ui.NewTester(func() {
		a.commitDetailBody(chosenCommit(&commit), "Select a commit", nil, a.historyCommitDetailViewState())
	}, 860, 620)
	t.Cleanup(tester.Close)
	tester.Frame()
	if !tester.HasText(tr("Commit files")) {
		t.Fatal("an empty commit dropped the file-list pane")
	}
	if !tester.HasText(tr("Recovery snapshot")) {
		t.Fatal("the empty commit lost its recovery explanation")
	}
}

// While the commit after an empty one is read, the message stays where it is,
// and gives way to a loading indicator only if the read proves slow.
func TestEmptyCommitNoticeHoldsWhileTheNextIsRead(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{Hash: "empty", ShortHash: "empty", Subject: "nothing"}
	a.commitFilesHash = commit.Hash
	a.commitFiles = []repository.CommitFile{}
	tester := ui.NewTester(func() {
		a.commitDetailBody(chosenCommit(&commit), "Select a commit", nil, a.historyCommitDetailViewState())
	}, 860, 620)
	t.Cleanup(tester.Close)
	tester.Frame()

	commit = repository.Commit{Hash: "next", ShortHash: "next", Subject: "something"}
	a.commitFilesHash, a.commitFilesLoading = commit.Hash, true
	redraw()
	tester.Frame()
	if !tester.HasText(tr("This commit changes no files")) || tester.HasText(tr("Loading diff…")) {
		t.Fatalf("the message did not hold while reading: %q", tester.Texts())
	}
	tester.Advance(spinnerDelay)
	tester.Frame()
	if !tester.HasText(tr("Loading diff…")) {
		t.Fatalf("a slow read shows no loading: %q", tester.Texts())
	}
}
