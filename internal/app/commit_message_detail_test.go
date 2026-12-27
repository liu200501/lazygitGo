package app

import (
	"context"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func commitMessageDetailHarness(t *testing.T, tab int, session repository.Session) (*harness, *repository.Commit) {
	t.Helper()
	a := newApp(fakeOpener{})
	a.workspaceTab = tab
	a.session = session
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	selected := repository.Commit{
		Hash: "aaaaaaaa", ShortHash: "aaaaaaa", Subject: "Release the desktop client",
		AuthorName: "Ada", AuthorEmail: "ada@example.com",
	}
	h.tester = ui.NewTester(func() {
		a.attachUI()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			if tab == sectionBranches {
				a.commitDetailBody(chosenCommit(&selected), "Select a commit", nil, a.branchCommitDetailViewState())
				return
			}
			a.commitDetailBody(chosenCommit(&selected), "Select a commit", nil, a.historyCommitDetailViewState())
		})
	}, 640, 700)
	t.Cleanup(h.tester.Close)
	return h, &selected
}

func awaitCommitMessageSignal(t *testing.T, signals <-chan string, want string) {
	t.Helper()
	select {
	case got := <-signals:
		if got != want {
			t.Fatalf("commit message signal = %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for commit message signal %q", want)
	}
}

func TestCommitDetailsLoadAndRetainEveryBodyLine(t *testing.T) {
	for _, test := range []struct {
		name string
		tab  int
	}{
		{name: "history", tab: sectionHistory},
		{name: "graph", tab: sectionGraph},
		{name: "branches", tab: sectionBranches},
		{name: "reflog", tab: sectionReflog},
	} {
		t.Run(test.name, func(t *testing.T) {
			var reads atomic.Int32
			body := "## Release notes\n\n- Add the **native** client.\n- Preserve every body line."
			session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
				reads.Add(1)
				return repository.CommitMessage{Summary: commit.Subject, Description: body}, nil
			}}
			h, _ := commitMessageDetailHarness(t, test.tab, session)
			h.tester.Frame()
			h.waitFor(t, "the complete commit body", func() bool {
				return h.reads("Preserve every body line.")
			})
			if !h.reads("Release notes") || !h.reads("Add the native client.") ||
				h.reads("## Release notes") || h.reads("**native**") {
				t.Fatalf("commit body is not rendered as Markdown: %q", h.texts())
			}
			h.tester.Frame()
			h.tester.Frame()
			if got := reads.Load(); got != 1 {
				t.Fatalf("CommitMessage reads = %d, want one lazy read for an unchanged commit", got)
			}
		})
	}
}

func TestCommitMessageRenderedAndRawModesAllowSelectionAndCopy(t *testing.T) {
	body := "Add the **native** client.\n\nSee the release notes."
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject, Description: body}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	h.tester.Frame()
	h.waitFor(t, "the rendered commit body", func() bool {
		return h.reads("Add the native client.")
	})
	if h.reads("Add the **native** client.") {
		t.Fatalf("default commit body exposes raw Markdown: %q", h.texts())
	}
	copyCommitMessageLine(t, h, "Add the native client.", "native")

	if err := h.tester.Click("Show raw commit message"); err != nil {
		t.Fatalf("switch to raw Markdown: %v", err)
	}
	h.tester.Frame()
	if !h.tester.HasText(body) {
		t.Fatalf("raw mode does not expose the original Markdown source: %q", h.texts())
	}
	h.tester.SetClipboard("")
	copyCommitMessageLine(t, h, "Commit message", "**native**")

	if err := h.tester.Click("Show rendered commit message"); err != nil {
		t.Fatalf("switch back to rendered Markdown: %v", err)
	}
	h.tester.Frame()
	if !h.reads("Add the native client.") || h.reads("Add the **native** client.") {
		t.Fatalf("rendered mode did not return: %q", h.texts())
	}
}

func copyCommitMessageLine(t *testing.T, h *harness, label, want string) {
	t.Helper()
	paragraph, ok := h.tester.Find(label)
	if written, shown := h.written(label); shown {
		// The first line of the block editor's.
		paragraph, ok = written.Bounds, true
		paragraph.H = min(paragraph.H, 20)
	}
	if !ok || paragraph.W < 8 || paragraph.H <= 0 {
		t.Fatalf("cannot select commit message %q: %+v", label, paragraph)
	}
	y := paragraph.Y + paragraph.H/2
	if label == "Commit message" {
		// Raw mode is one multiline text element rather than separate
		// paragraph labels. Start on its first source line.
		y = paragraph.Y + 7
	}
	h.tester.Press(ui.Point{X: paragraph.X + 2, Y: y}, 0)
	h.tester.MoveTo(ui.Point{X: paragraph.X + paragraph.W - 2, Y: y})
	h.tester.Frame()
	h.tester.Release(ui.Point{X: paragraph.X + paragraph.W - 2, Y: y})
	h.tester.Frame()
	h.tester.Key(ui.Cmd, ui.KeyC)
	h.tester.Frame()
	if copied := h.tester.Clipboard(); !strings.Contains(copied, want) {
		t.Fatalf("selecting and copying %q produced %q, want it to contain %q", label, copied, want)
	}
}

func TestCommitMessageDividerKeepsTwoHundredDIPForDiff(t *testing.T) {
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject, Description: "A short body."}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	h.tester.Frame()
	h.waitFor(t, "the commit diff", func() bool { return h.app.commitDiffState != nil })
	h.tester.Frame()
	before, found := h.tester.Find("Commit message")
	if !found {
		t.Fatal("the commit body is missing")
	}
	dragVerticalPaneGrip(t, h.tester, ui.Rect{X: before.X, W: before.W}, before.Y+before.H, 10000)
	diff, found := findDiffPane(h.tester)
	if !found || diff.H < 199 {
		t.Fatalf("dragging gave the diff %.1f DIP, want at least 200: %+v", diff.H, diff)
	}
}

func TestCommitMessageMiddleDividerResizesAndScrollsBody(t *testing.T) {
	var lines []string
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("Detailed release note line %02d with enough words to wrap in its pane.", i+1))
	}
	body := strings.Join(lines, "\n\n")
	for _, tab := range []int{sectionHistory, sectionBranches} {
		t.Run(fmt.Sprintf("section_%d", tab), func(t *testing.T) {
			session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
				return repository.CommitMessage{Summary: commit.Subject, Description: body}, nil
			}}
			h, _ := commitMessageDetailHarness(t, tab, session)
			messageState := &h.app.commitDetailMessage
			if tab == sectionBranches {
				messageState = &h.app.branchCommitDetailMessage
			}
			h.tester.Frame()
			// The files are read apart from the message.
			h.waitFor(t, "the long commit body and the files", func() bool {
				_, files := h.tester.Find("Commit files")
				return files && h.reads(lines[len(lines)-1])
			})
			h.tester.Frame()
			before, ok := h.tester.Find("Commit message")
			if !ok || before.H <= 0 {
				t.Fatalf("missing visible commit body: %+v", before)
			}
			if _, exists := h.tester.Find("Maximize panel"); !exists {
				t.Error("the commit-title maximize control is missing")
			}
			for _, label := range []string{"Expand commit message", "Collapse commit message"} {
				if button, exists := h.tester.Find(label); exists {
					t.Errorf("details maximize control %q is still present at %+v", label, button)
				}
			}
			if _, ok := h.tester.Find("Commit files"); !ok {
				t.Fatal("the commit message displaced the changed-files pane")
			}

			pane := ui.Rect{X: before.X, W: before.W}
			dragVerticalPaneGrip(t, h.tester, pane, before.Y+before.H, 80)
			grown, grownOK := h.tester.Find("Commit message")
			if !grownOK || grown.H <= before.H {
				t.Fatalf("dragging the middle divider did not enlarge the body: before=%+v after=%+v", before, grown)
			}
			if _, ok := h.tester.Find("Commit files"); !ok {
				t.Fatal("enlarging the commit body displaced the changed-files pane")
			}

			// Even with the divider dragged to its lower limit, a very long
			// body scrolls inside Details until its final paragraph is visible.
			dragVerticalPaneGrip(t, h.tester, pane, grown.Y+grown.H, 10000)
			fullyGrown, grownOK := h.tester.Find("Commit message")
			if !grownOK || messageState.scroll.MaxY() <= 0 {
				t.Fatalf("the oversized body has no internal scrolling: body=%+v maxY=%v", fullyGrown, messageState.scroll.MaxY())
			}
			h.tester.Scroll(ui.Point{X: fullyGrown.X + fullyGrown.W/2, Y: fullyGrown.Y + fullyGrown.H/2}, 0, 100000)
			h.tester.Frame()
			h.tester.Frame()
			if messageState.scroll.Y() <= 0 {
				t.Fatalf("scrolling inside Details did not move the body: Y=%v maxY=%v", messageState.scroll.Y(), messageState.scroll.MaxY())
			}
			written, ok := h.written(lines[len(lines)-1])
			if end := written.Bounds.Y + written.Bounds.H; !ok || end > fullyGrown.Y+fullyGrown.H+1 {
				t.Fatalf("the final body paragraph is still hidden after internal scrolling: it ends at %v, the pane is %+v", end, fullyGrown)
			}

			dragVerticalPaneGrip(t, h.tester, pane, fullyGrown.Y+fullyGrown.H, -40)
			shrunk, shrunkOK := h.tester.Find("Commit message")
			if !shrunkOK || shrunk.H >= fullyGrown.H {
				t.Fatalf("dragging the middle divider back did not shrink the body: grown=%+v shrunk=%+v", fullyGrown, shrunk)
			}
		})
	}
}

func TestCommitDetailOmitsAnEmptyMessageBody(t *testing.T) {
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	h.tester.Frame()
	h.waitFor(t, "the empty message read", func() bool { return len(h.app.commitFiles) > 0 })
	h.tester.Frame()
	if h.tester.HasText("Commit message") || h.tester.HasText("Loading the full commit message") {
		t.Fatalf("an empty commit body left a message section behind: %q", h.texts())
	}
}

func TestCommitInformationCanBeFoldedAway(t *testing.T) {
	body := "Long description line that the fold hides."
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject, Description: body}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	a := h.app
	h.tester.Frame()
	h.waitFor(t, "the description", func() bool { return h.reads("Long description line") })
	if err := h.tester.Click("Hide commit information"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.tester.Frame()
	if !a.settings.CommitInfoCollapsed || h.reads("Long description line") {
		t.Fatalf("folding must hide the description: collapsed=%v texts=%q", a.settings.CommitInfoCollapsed, h.texts())
	}
	// Folded, the header still opens it.
	if err := h.tester.Click("Expand description"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if !a.descriptionModal.open || a.descriptionModal.description != body {
		t.Fatalf("the folded button did not open the description: %+v", a.descriptionModal)
	}
	a.closeCommitDescription()
	h.refresh()
	if err := h.tester.Click("Show commit information"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.waitFor(t, "the description back", func() bool { return h.reads("Long description line") })
}

func TestCommitDetailsDelayLoadingAndReuseReadMessages(t *testing.T) {
	const loading = "Loading the full commit message…"
	var reads atomic.Int32
	release := make(chan struct{})
	session := &commitMessageDetailSession{read: func(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		reads.Add(1)
		if commit.Hash == "bbbbbbbb" {
			select {
			case <-release:
			case <-ctx.Done():
				return repository.CommitMessage{}, ctx.Err()
			}
		}
		return repository.CommitMessage{Description: "Body for " + commit.Hash}, nil
	}}
	h, selected := commitMessageDetailHarness(t, sectionHistory, session)
	first := *selected
	h.refresh()
	h.waitFor(t, "first commit message", func() bool {
		return h.reads("Body for aaaaaaaa")
	})

	selected.Hash = "bbbbbbbb"
	h.refresh()
	if h.tester.HasText(loading) || h.reads("Body for aaaaaaaa") {
		t.Fatalf("new selection rendered a loading flash or the previous commit: %q", h.texts())
	}
	h.waitFor(t, "slow commit message loading indicator", func() bool {
		return h.tester.HasText(loading)
	})
	close(release)
	h.waitFor(t, "second commit message", func() bool {
		return h.reads("Body for bbbbbbbb")
	})

	*selected = first
	h.refresh()
	if !h.reads("Body for aaaaaaaa") || h.tester.HasText(loading) || reads.Load() != 2 {
		t.Fatalf("revisiting a commit did not render its cached message immediately: %q", h.texts())
	}
}

func TestCommitMessageSelectionCancelsAndRejectsStaleReads(t *testing.T) {
	started := make(chan string, 2)
	cancelled := make(chan string, 1)
	completed := make(chan string, 2)
	responses := map[string]chan repository.CommitMessage{
		"aaaaaaaa": make(chan repository.CommitMessage),
		"bbbbbbbb": make(chan repository.CommitMessage),
	}
	session := &commitMessageDetailSession{read: func(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		started <- commit.Hash
		response := responses[commit.Hash]
		select {
		case message := <-response:
			completed <- commit.Hash
			return message, nil
		case <-ctx.Done():
			cancelled <- commit.Hash
		}
		message := <-response
		completed <- commit.Hash
		return message, nil
	}}
	h, selected := commitMessageDetailHarness(t, sectionHistory, session)
	h.refresh()
	awaitCommitMessageSignal(t, started, "aaaaaaaa")

	*selected = repository.Commit{Hash: "bbbbbbbb", ShortHash: "bbbbbbb", Subject: "Newer selection"}
	h.refresh()
	awaitCommitMessageSignal(t, started, "bbbbbbbb")
	awaitCommitMessageSignal(t, cancelled, "aaaaaaaa")
	responses["bbbbbbbb"] <- repository.CommitMessage{Summary: selected.Subject, Description: "Body of the newer selection."}
	awaitCommitMessageSignal(t, completed, "bbbbbbbb")
	h.waitFor(t, "the selected commit's body", func() bool {
		return h.reads("Body of the newer selection.")
	})

	// This backend deliberately completes after cancellation. The request token
	// must still reject its stale result instead of replacing the visible body.
	responses["aaaaaaaa"] <- repository.CommitMessage{Summary: "Old selection", Description: "Stale body from the old selection."}
	awaitCommitMessageSignal(t, completed, "aaaaaaaa")
	h.updates.waitForUpdate(t)
	h.refresh()
	if h.reads("Stale body from the old selection.") || !h.reads("Body of the newer selection.") {
		t.Fatalf("a cancelled read replaced the selected commit's body: %q", h.texts())
	}
}
