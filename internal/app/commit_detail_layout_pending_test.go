package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Choosing another commit keeps the file list and diff on the screen while
// the next ones load instead of replacing them with blank loading panes.
func TestCommitDetailsKeepTheirContentWhileLoading(t *testing.T) {
	session := newABACommitDetailSession()
	defer session.finishCleanup()
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionHistory
	a.settings.CommitInfoCollapsed = true
	// The messages are already read: only the files and the diff are waited for.
	a.commitDetailMessage.cacheGeneration = a.generation
	a.commitDetailMessage.cachedMessages = map[string]repository.CommitMessage{"first": {}, "second": {}}
	updates, repainted := queuePerformancePublications(a)
	a.commitFilesHash = "first"
	a.commitFiles = []repository.CommitFile{{Path: "old.go"}}
	a.selectedCommitFile, a.selectedCommitFileRow = 0, 0
	a.commitDiffHash, a.commitDiffPath = "first", "old.go"
	a.commitDiffOptions = a.diffOptions
	a.commitDiffState = &editor.DiffState{Old: editor.NewBuffer("before\n"), New: editor.NewBuffer("after\n")}
	previous := a.commitDiffState
	first := repository.Commit{Hash: "first", Subject: "First commit"}
	second := repository.Commit{Hash: "second", Subject: "Next commit"}
	commit := first
	tt := ui.NewTester(func() {
		a.commitDetailBody(chosenCommit(&commit), "Select a commit", nil, a.historyCommitDetailViewState())
	}, 800, 600)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	bounds, ok := findDiffPane(tt)
	if !ok {
		t.Fatal("the initial diff is missing")
	}
	assertStableDiff := func() {
		t.Helper()
		if got, ok := findDiffPane(tt); !ok || got != bounds || a.commitDiffState != previous {
			t.Fatalf("loading replaced or moved the current diff: bounds=%+v, want %+v", got, bounds)
		}
	}

	commit = second
	redraw()
	tt.Frame()
	nextABARead(t, session, "files", 1)
	if !tt.HasText("old.go") || tt.HasText(tr("Loading commit details…")) {
		t.Fatal("the next commit replaced its existing files with a loading pane")
	}
	if _, ok := tt.Find(tr("Loading commit details")); ok {
		t.Fatal("a load that has only just begun already shows its spinner")
	}
	// Once the read has been slow for a moment, the spinner says so.
	later := time.Now().Add(spinnerDelay + time.Second)
	spinnerClock = func() time.Time { return later }
	t.Cleanup(func() { spinnerClock = time.Now })
	redraw()
	tt.Frame()
	if _, ok := tt.Find(tr("Loading commit details")); !ok {
		t.Fatal("the retained commit files do not show their load in progress")
	}
	assertStableDiff()

	session.fileResults(1) <- []repository.CommitFile{{Path: "next.go"}}
	awaitPerformancePublication(t, updates, repainted)
	redraw()
	tt.Frame()
	nextABARead(t, session, "diff", 1)
	if tt.HasText(tr("Loading diff…")) {
		t.Fatal("the retained diff flashes a loading notice")
	}
	assertStableDiff()

	// Move away and back before the first read finishes. Its canceled result
	// cannot stand in for a new read of the same commit and file.
	commit = first
	redraw()
	tt.Frame()
	nextABARead(t, session, "files", 2)
	commit = second
	redraw()
	tt.Frame()
	nextABARead(t, session, "files", 3)
	session.fileResults(3) <- []repository.CommitFile{{Path: "next.go"}}
	awaitPerformancePublication(t, updates, repainted)
	redraw()
	tt.Frame()
	nextABARead(t, session, "diff", 2)
	session.diffResults(1) <- repository.Diff{NewText: "canceled changes\n", Kind: "Commit"}
	if awaitPerformancePublication(t, updates, repainted) {
		t.Fatal("the canceled diff triggered a repaint")
	}
	assertStableDiff()

	session.diffResults(2) <- repository.Diff{NewText: "next changes\n", Kind: "Commit"}
	awaitPerformancePublication(t, updates, repainted)
	redraw()
	tt.Frame()
	if a.commitDiffState == nil || a.commitDiffState.New.String() != "next changes\n" || tt.HasText(tr("Loading diff…")) {
		t.Fatal("the finished diff did not replace the retained content")
	}
	if got, ok := findDiffPane(tt); !ok || got != bounds {
		t.Fatalf("loading completion moved the diff: bounds=%+v, want %+v", got, bounds)
	}
}

func TestCommitDetailsSplitLeavesSpaceBetweenPanes(t *testing.T) {
	for _, layout := range []int{commitDetailsLeftRight, commitDetailsTopBottom} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.commitDetailsLayout = layout
			a.commitFilesWidth, a.commitFilesHeight = 100, 80
			tt := ui.NewTester(func() {
				a.commitDetailsSplit(
					func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Label("First commit details pane")
					},
					func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Label("Second commit details pane")
					},
				).Style(s.Width(s.Fill), s.Height(s.Fill))
			}, commitDetailsMinSideBySide+100, 200)
			t.Cleanup(tt.Close)
			redraw()
			tt.Frame()
			first, firstOK := tt.Find("First commit details pane")
			second, secondOK := tt.Find("Second commit details pane")
			if !firstOK || !secondOK {
				t.Fatalf("split panes are missing: first=%+v second=%+v", first, second)
			}
			gap := second.X - (first.X + first.W)
			if layout == commitDetailsTopBottom {
				gap = second.Y - (first.Y + first.H)
			}
			if gap < commitDetailsPaneGap-1 {
				t.Fatalf("space between commit details panes = %.1f, want at least %.1f: first=%+v second=%+v",
					gap, commitDetailsPaneGap-1, first, second)
			}
		})
	}
}

func TestCommitFilesPanelCollapsesAndRestores(t *testing.T) {
	for _, layout := range []int{commitDetailsLeftRight, commitDetailsTopBottom} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			h, _ := historyHarness(t)
			h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
			h.waitFor(t, "the commit diff", func() bool {
				return h.app.commitDiffState != nil && !h.app.commitDiffLoading
			})
			h.app.commitDetailsLayout = layout
			h.refresh()
			width, height := h.app.commitFilesWidth, h.app.commitFilesHeight
			diff, path, selected := h.app.commitDiffState, h.app.commitDiffPath, h.app.selectedCommitFile
			if layout == commitDetailsLeftRight {
				mode, modeOK := h.tester.Find("Show files as a flat list")
				collapse, collapseOK := h.tester.Find("Collapse changed files")
				grip := gripRect(t, h.tester, false)
				buttonGap := collapse.X - (mode.X + mode.W)
				if !modeOK || !collapseOK || buttonGap < 4 || buttonGap > 9 {
					t.Fatalf("commit file header icon gap = %.1f, want 4–9 DIP: mode=%+v collapse=%+v",
						buttonGap, mode, collapse)
				}
				if grip.X-(collapse.X+collapse.W) < 7 {
					t.Fatalf("collapse button has no trailing margin before the divider: collapse=%+v grip=%+v",
						collapse, grip)
				}
			}

			if err := h.tester.Click("Collapse changed files"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if !h.app.commitFilesCollapsed || h.tester.HasText("Commit files") ||
				!h.tester.HasText("Expand changed files") {
				t.Fatalf("collapsed commit files left the wrong controls: %q", h.texts())
			}
			if h.app.commitDiffState != diff || h.app.commitDiffPath != path || h.app.selectedCommitFile != selected {
				t.Fatal("collapsing commit files changed or unloaded the selected diff")
			}

			if err := h.tester.Click("Expand changed files"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if h.app.commitFilesCollapsed || !h.tester.HasText("Commit files") ||
				h.app.commitFilesWidth != width || h.app.commitFilesHeight != height {
				t.Fatalf("restoring commit files lost its pane state: collapsed=%v width=%v height=%v",
					h.app.commitFilesCollapsed, h.app.commitFilesWidth, h.app.commitFilesHeight)
			}
			if h.app.commitDiffState != diff || h.app.commitDiffPath != path || h.app.selectedCommitFile != selected {
				t.Fatal("restoring commit files changed or unloaded the selected diff")
			}
		})
	}
}

func TestCommitDetailToolbarsFitNarrowPanes(t *testing.T) {
	for _, width := range []int{260, 320, 480} {
		for _, branchView := range []bool{false, true} {
			t.Run(fmt.Sprintf("width_%d_branch_%v", width, branchView), func(t *testing.T) {
				a := newApp(fakeOpener{})
				commit := repository.Commit{
					Hash: strings.Repeat("1234abcd", 5), ShortHash: "1234abc",
					Subject:    "chore: release 2.5.0 with a long description that should not push the actions aside",
					AuthorName: "FleetingEcho", AuthorEmail: "a-long-email-address@example.com",
					UnixTimestamp: time.Now().Add(-7 * 24 * time.Hour).Unix(),
				}
				a.branchCommits, a.selectedBranchCommit = []repository.Commit{commit}, 0
				tt := ui.NewTester(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
						if branchView {
							a.branchCommitDetailView(repository.Branch{Head: true})
						} else {
							a.commitDetailCard(chosenCommit(&commit), "Select a commit", func(commit repository.Commit) {
								a.commitActionBar(commit, true)
							})
						}
					})
				}, float32(width), 500)
				t.Cleanup(tt.Close)
				tt.SetDark(true)
				redraw()
				tt.Frame()
				labels := []string{"Toggle whitespace-only diff changes",
					"Toggle diff layout", "Toggle diff line wrapping", "Save diff"}
				var top, bottom float32
				for i, label := range labels {
					r, ok := tt.Find(tr(label))
					if !ok {
						t.Fatalf("missing %q", label)
					}
					if r.X < 0 || r.X+r.W > float32(width)+1 {
						t.Fatalf("%q overflows its pane: %+v", label, r)
					}
					if i == 0 {
						top = r.Y
					}
					bottom = max(bottom, r.Y+r.H)
				}
				if bottom-top > 60 {
					t.Fatalf("diff controls form a vertical stack %.1f points tall", bottom-top)
				}
				if !branchView {
					leftRight, leftRightOK := tt.Find(tr("Switch layout (Left/Right)"))
					topBottom, topBottomOK := tt.Find(tr("Switch layout (Top/Bottom)"))
					whitespace, whitespaceOK := tt.Find(tr("Toggle whitespace-only diff changes"))
					if !leftRightOK || !topBottomOK || !whitespaceOK ||
						leftRight.X >= whitespace.X || topBottom.X >= whitespace.X {
						t.Fatalf("commit layout control is not at the left of the diff toolbar: left/right=%+v top/bottom=%+v whitespace=%+v",
							leftRight, topBottom, whitespace)
					}
				}
				for _, label := range []string{"chore", strings.TrimPrefix(commit.Subject, "chore: "), commit.Hash, "Copy commit hash", "Compare commit with HEAD"} {
					r, ok := tt.Find(label)
					if !ok || r.X < 0 || r.X+r.W > float32(width)+1 {
						t.Fatalf("commit header %q is missing or overflows: %+v", label, r)
					}
				}
				hash, _ := tt.Find(commit.Hash)
				copyHash, _ := tt.Find("Copy commit hash")
				if copyHash.X < hash.X+hash.W || copyHash.X-hash.X-hash.W > 5 ||
					copyHash.Y >= hash.Y+hash.H || copyHash.Y+copyHash.H <= hash.Y {
					t.Fatalf("copy control is not immediately after the hash on its row: hash=%+v copy=%+v", hash, copyHash)
				}
				button, ok := tt.Find("Maximize panel")
				if !ok || button.X < 0 || button.X+button.W > float32(width)+1 {
					t.Fatalf("the restored commit-title maximize control is missing or overflows: %+v", button)
				}
				if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
					saveScreenshot(t, dir, fmt.Sprintf("commit-detail-%d-branch-%v", width, branchView), tt)
				}
			})
		}
	}
}
