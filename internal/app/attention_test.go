package app

import (
	"strings"
	"sync"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestModalActionColorsFollowTheTheme(t *testing.T) {
	for _, appearance := range []struct {
		name string
		dark bool
	}{{name: "light"}, {name: "dark", dark: true}} {
		t.Run(appearance.name, func(t *testing.T) {
			a := newApp(fakeOpener{})
			theme := themeForSettings(appSettings{Theme: "System", Accent: "#5381d0"}, appearance.dark)
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme)
				a.confirmModal()
				a.hostingToolPathsModal()
			}, 800, 500)
			t.Cleanup(tt.Close)
			assertFill := func(label string, want s.Color) {
				t.Helper()
				redraw()
				tt.Frame()
				got := buttonInk(t, tt, label, 0.08, 0.5)
				want = want.SRGB()
				if colorChannelDelta(got.R, want.R) > 2 || colorChannelDelta(got.G, want.G) > 2 || colorChannelDelta(got.B, want.B) > 2 {
					t.Errorf("%s fill = %v, want %v", label, got, want)
				}
			}
			accepted := false
			a.askConfirm(confirmRequest{title: "Pull", message: "main", confirmLabel: "Continue", run: func() { accepted = true }})
			assertFill("Continue", theme.Accent)
			assertFill("Cancel", theme.Background)
			cancel, _ := tt.Find("Cancel")
			tt.MoveTo(ui.Point{X: cancel.X + cancel.W/2, Y: cancel.Y + cancel.H/2})
			assertFill("Cancel", theme.SurfaceHover)
			if err := tt.Click("Cancel"); err != nil {
				t.Fatal(err)
			}
			if a.confirm != nil || accepted {
				t.Fatal("Cancel did not dismiss the confirmation")
			}
			tt.MoveTo(ui.Point{X: 0, Y: 0})
			a.askConfirm(confirmRequest{title: "Discard Changes", message: "file.txt", confirmLabel: "Discard", destructive: true})
			assertFill("Discard", theme.Danger)
			a.cancelConfirm()
			a.hostingToolPaths.open = true
			assertFill("Save and reload", theme.Accent)
			assertFill("Cancel", theme.Background)
		})
	}
}

func TestPushShowsConfirmationBeforeDiscoveryWithoutStartingWork(t *testing.T) {
	h, calls := historyHarness(t)
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	h.app.session = &blockingStackDiscoverySession{
		fakeSession: fakeSession{snapshot: h.app.snapshot, calls: calls}, release: release,
	}

	h.app.confirmPush()

	if h.app.confirm == nil {
		t.Fatalf("push confirmation is delayed behind stack discovery; working=%v", h.app.actionBusy)
	}
	if h.app.actionBusy {
		t.Fatal("stack discovery marks push as working before the confirmed action")
	}
	if !h.app.confirm.disabled {
		t.Fatal("push can be accepted before its stack preview is ready")
	}
	if calls.has("push") {
		t.Fatal("push ran before confirmation")
	}
	releaseOnce.Do(func() { close(release) })
	h.waitFor(t, "the stack preview to become ready", func() bool {
		return h.app.confirm != nil && !h.app.confirm.disabled
	})
	h.app.acceptConfirm()
	h.waitFor(t, "the accepted stacked push", func() bool {
		return calls.has("push-stack:base") && !h.app.actionBusy
	})
}

func TestCancelingPushDuringDiscoveryDoesNotReopenConfirmation(t *testing.T) {
	h, _ := historyHarness(t)
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	h.app.session = &blockingStackDiscoverySession{fakeSession: fakeSession{snapshot: h.app.snapshot}, release: release}

	h.app.confirmPush()
	if h.app.confirm == nil {
		t.Fatal("push did not show its immediate confirmation")
	}
	h.app.cancelConfirm()
	releaseOnce.Do(func() { close(release) })
	h.updates.waitForUpdate(t)
	if h.app.confirm != nil {
		t.Fatal("a canceled push reopened its confirmation after stack discovery")
	}
}

func TestOperationTextButtonsLiveInChangesCard(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Operation = "merge"
	h.app.snapshot.OperationState = &repository.OperationState{
		Type: repository.OperationTypeMerge,
		Actions: []repository.OperationAction{
			repository.OperationActionContinue,
			repository.OperationActionAbort,
		},
	}
	h.app.workspaceTab = sectionChanges
	h.refresh()
	header := requireRect(t, h.tester, "Repository header")
	card := requireRect(t, h.tester, "Operation context")
	// A merge is finished from the commit box, so the card offers only Abort.
	if h.tester.HasText("Continue") {
		t.Error("a merge must not offer Continue; the commit box finishes it")
	}
	for _, label := range []string{"Abort"} {
		button := requireRect(t, h.tester, label)
		requireRectInside(t, label, button, card)
		if button.Y < header.Y+header.H {
			t.Errorf("operation action %q remained in the repository header: button=%+v header=%+v", label, button, header)
		}
	}
}

func TestAttentionOperationsRequireConfirmationAndCancel(t *testing.T) {
	cases := []struct {
		name string
		run  func(*app)
	}{
		{"push", func(a *app) { a.confirmPush() }},
		{"pull", func(a *app) { a.settings.PullWithoutAsking = false; a.confirmPull() }},
		{"branch pull", func(a *app) { a.beginPullBranch(a.snapshot.Branches[0]) }},
		{"fast forward", func(a *app) { a.beginFastForwardBranch(a.snapshot.Branches[0]) }},
		{"unset upstream", func(a *app) { a.beginUnsetUpstream(a.snapshot.Branches[0]) }},
		{"set upstream", func(a *app) { a.beginSetUpstream(a.snapshot.Remotes[0], a.snapshot.Remotes[0].Branches[0]) }},
		{"apply stash", func(a *app) { a.applyStash(repository.Stash{Index: 0, Name: "saved work"}) }},
		{"apply stash file", func(a *app) {
			a.applyStashFile(repository.Stash{Index: 0, Name: "saved work"}, repository.CommitFile{Path: "one.txt"})
		}},
		{"amend", func(a *app) { a.openCommitForm(true); a.commitSummary = "amended"; a.beginCommit() }},
		{"remote edit", func(a *app) {
			a.remoteOriginalName = "origin"
			a.remoteName = "backup"
			a.remoteURL = "https://example.com/new.git"
			a.beginUpdateRemote()
		}},
		{"tag push", func(a *app) { a.selectedTag = 0; a.tagRemote = "origin"; a.beginPushTag() }},
		{"whole file resolution", func(a *app) { a.resolveConflictFile(repository.File{Path: "one.txt"}, true) }},
		{"submodule update", func(a *app) {
			a.snapshot.Submodules = []repository.Submodule{{Name: "lib", Path: "lib"}}
			a.selectedSubmodule = 0
			a.updateSelectedSubmodule()
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, calls := historyHarness(t)
			if tc.name == "push" {
				// Await the selected commit's background data, not repository
				// mutations: only later calls count toward this guarantee.
				h.waitFor(t, "commit details", func() bool { return h.app.commitDiffState != nil })
			}
			before := len(repositoryChanges(calls.all()))
			tc.run(h.app)
			if tc.name == "push" {
				h.waitFor(t, "push confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
			}
			if h.app.confirm == nil {
				t.Fatal("operation did not ask for confirmation")
			}
			if h.app.confirm.detail == "" {
				t.Fatal("confirmation does not explain consequences")
			}
			h.refresh()
			h.refresh()
			if h.app.actionBusy || len(repositoryChanges(calls.all())) != before {
				t.Fatal("operation ran before confirmation")
			}
			h.tester.Key(0, ui.KeyEscape)
			h.refresh()
			h.refresh()
			if h.app.confirm != nil || h.app.actionBusy || len(repositoryChanges(calls.all())) != before {
				t.Fatal("cancel did not leave repository untouched")
			}
		})
	}
}

func TestConfirmationRejectsChangedRepositoryOrBranch(t *testing.T) {
	for _, change := range []string{"repository", "branch"} {
		t.Run(change, func(t *testing.T) {
			h, _ := historyHarness(t)
			ran := false
			h.app.askConfirm(confirmRequest{title: "Review", run: func() { ran = true }})
			if change == "repository" {
				h.app.generation++
			} else {
				h.app.snapshot.Branch = "other"
			}
			h.app.confirm.run()
			if ran {
				t.Fatal("stale confirmation ran against a different target")
			}
		})
	}
}

// A checkout and a stash are undone with Undo or one opposite action, and the
// control the user used was already the decision: they run without a dialog.
func TestReversibleOperationsRunWithoutAConfirmationDialog(t *testing.T) {
	cases := []struct {
		name string
		run  func(*app)
		call string
	}{
		{"checkout", func(a *app) { a.checkoutBranch("feature") }, "checkout:feature"},
		{"stash", func(a *app) { a.beginStashChanges() }, "stash"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, calls := historyHarness(t)
			before := len(calls.all())
			tc.run(h.app)
			if h.app.confirm != nil {
				t.Fatalf("%s asked for a confirmation first", tc.name)
			}
			h.waitFor(t, tc.name+" call", func() bool { return len(calls.all()) > before })
		})
	}
}

// repositoryChanges keeps the calls that can change the repository. The reads
// the page makes for what it shows (the commit's files and diff, the list)
// come as the background work gets its turn, which on a machine with few cores
// can be after a test took its count.
func repositoryChanges(calls []string) []string {
	reads := []string{"search-commits", "commit-files:", "commit-file-diff:", "diff:", "commit-file-patch:", "file-commits:",
		"recent-commits", "blame-", "compare-", "stash-files:", "stash-file-diff:", "resolve-commit:", "custom-preview", "working-tree-file-patch:"}
	var out []string
	for _, call := range calls {
		read := false
		for _, prefix := range reads {
			if strings.HasPrefix(call, prefix) {
				read = true
				break
			}
		}
		if !read {
			out = append(out, call)
		}
	}
	return out
}

func TestPullAndPushRunAtOnceWhenTheirWindowsAreOff(t *testing.T) {
	h, calls := historyHarness(t)
	h.app.session = recordingGitSession{fakeSession{snapshot: h.app.snapshot, calls: calls}}
	h.app.settings.PullWithoutAsking = true
	h.app.settings.PushWithoutAsking = true

	h.app.confirmPull()
	if h.app.confirm != nil || h.app.pushReview.open {
		t.Fatal("a pull with its window off still asked")
	}
	h.waitForCall(t, calls, "pull")

	h.app.confirmPush()
	if h.app.confirm != nil || h.app.pushReview.open {
		t.Fatal("a push with its window off still asked")
	}
	h.waitForCall(t, calls, "push")
}
