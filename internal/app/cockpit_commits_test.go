package app

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCockpitCommitHistoryUsesSnapshotAndPreservesActivityCard(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	previousNow := timeNow
	timeNow = func() int64 { return now.Unix() }
	t.Cleanup(func() { timeNow = previousNow })

	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Branch = "main"
	h.app.snapshot.Commits = []repository.Commit{
		{Hash: "merge-full", ShortHash: "m3rge00", Subject: "Merged feature/network-update", UnixTimestamp: now.Add(-12 * time.Minute).Unix(), Parents: []string{"parent-1", "parent-2"}},
		{Hash: "fix-full", ShortHash: "a83f21c", Subject: "Fix session timeout handling", UnixTimestamp: now.Add(-8 * time.Minute).Unix(), Parents: []string{"parent"}},
		{Hash: "branch-full", ShortHash: "br4nch0", Subject: "Created feature/api-v2", UnixTimestamp: now.Add(-35 * time.Minute).Unix(), Marks: &repository.CommitMarks{Refs: []repository.CommitRef{{Kind: repository.CommitRefBranch, Name: "feature/api-v2"}}}},
		{Hash: "release-full", ShortHash: "r3l34s3", Subject: "Released v8.0.24", UnixTimestamp: now.Add(-2 * time.Hour).Unix(), Marks: &repository.CommitMarks{Tags: []string{"v8.0.24"}}},
		{Hash: "older-full", ShortHash: "old1234", Subject: "Fifth commit, scrolled into view", UnixTimestamp: now.Add(-3 * time.Hour).Unix()},
	}
	// Keep the fake repository's searchable history in sync with the snapshot
	// that the widget reads, including the hash fallback used by navigation.
	session := h.app.session.(fakeSession)
	session.snapshot = h.app.snapshot
	h.app.session = session
	h.app.setWorkspaceTab(sectionOverview)
	h.app.changed()
	h.tester.Resize(1280, 2400)
	h.tester.Frame()
	h.tester.Frame()

	texts := h.texts()
	for _, expected := range []string{
		"Commit history", "Recent activity", "Open Command log",
		"Merged feature/network-update", "main · 12min ago · m3rge00",
		"Fix session timeout handling", "8min ago · a83f21c",
		"Created feature/api-v2", "feature/api-v2 · 35min ago · br4nch0",
		"Released v8.0.24", "v8.0.24 · 2h ago · r3l34s3",
		"Fifth commit, scrolled into view",
	} {
		if !slices.Contains(texts, expected) {
			t.Errorf("Overview is missing %q: %q", expected, texts)
		}
	}
	for _, unwanted := range []string{"Code changes"} {
		if slices.Contains(texts, unwanted) {
			t.Errorf("Overview unexpectedly shows %q", unwanted)
		}
	}

	if err := h.tester.Click("View all commit history"); err != nil {
		t.Fatal(err)
	}
	if h.app.workspaceTab != sectionHistory {
		t.Fatalf("View all opened workspace tab %d, want History", h.app.workspaceTab)
	}

	h.app.setWorkspaceTab(sectionOverview)
	h.app.changed()
	h.tester.Frame()
	h.tester.Frame()
	if err := h.tester.Click("Fix session timeout handling"); err != nil {
		row, _ := h.tester.Find("Fix session timeout handling")
		card, _ := h.tester.Find("Commit history")
		t.Fatalf("%v (row %v, card %v)", err, row, card)
	}
	h.tester.Frame()
	h.waitFor(t, "the selected commit in History", func() bool {
		commit, ok := h.app.selectedVisibleCommit()
		return h.app.workspaceTab == sectionHistory && ok && commit.Hash == "fix-full"
	})
}

func TestCockpitCommitHistoryKeepsLongSubjectsInsideCard(t *testing.T) {
	for _, width := range []int{320, 480, 720} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			render := func(subject string) (*image.RGBA, ui.Rect, ui.Rect) {
				a := newApp(nil)
				a.snapshot.Branch = "main"
				a.snapshot.Commits = []repository.Commit{{
					Hash: "four", ShortHash: "e4c0ef0", Subject: subject,
					UnixTimestamp: time.Now().Add(-4 * 24 * time.Hour).Unix(),
					Marks:         &repository.CommitMarks{Tags: []string{"fm_7_6_fai_mgmtip_syntax_support_8467"}},
				}}
				tester := ui.NewTester(func() {
					ui.Row().Style(s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(float32(width))).Children(func() {
							a.cockpitCommitHistoryCard()
						})
					})
				}, float32(width+160), 140)
				t.Cleanup(tester.Close)
				tester.Frame()
				card, ok := tester.Find("Commit history")
				if !ok {
					t.Fatal("Commit history card is missing")
				}
				text, ok := tester.Find(subject)
				if !ok {
					t.Fatal("the commit subject is missing")
				}
				return tester.Image(), card, text
			}
			const subject = "Increment build number to 8467 for commit: 7a5ba6017da0b71ed50bcb1e069f991e3bda6337"
			longImage, card, text := render(subject)
			shortImage, _, _ := render("Increment build number")
			if right, limit := text.X+text.W, card.X+card.W; right > limit+0.5 {
				t.Fatalf("commit subject layout overflows the card: right=%.1f card right=%.1f", right, limit)
			}

			// Layout bounds alone do not catch text painted outside its element.
			// Compare against a short subject in the otherwise identical empty
			// region to the right of the card.
			scaleX := float32(longImage.Bounds().Dx()) / float32(width+160)
			scaleY := float32(longImage.Bounds().Dy()) / float32(140)
			left := int((card.X + card.W + 4) * scaleX)
			top := max(0, int(text.Y*scaleY)-1)
			bottom := min(longImage.Bounds().Dy(), int((text.Y+text.H)*scaleY)+1)
			for y := top; y < bottom; y++ {
				for x := left; x < longImage.Bounds().Dx(); x++ {
					if longImage.RGBAAt(x, y) != shortImage.RGBAAt(x, y) {
						t.Fatalf("commit subject paints outside the card at pixel (%d,%d)", x, y)
					}
				}
			}
		})
	}
}
