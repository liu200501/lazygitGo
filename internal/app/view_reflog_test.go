package app

import (
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Reflog can contain several identical reset entries recorded in the same
// second. They must still be separate list rows: sharing a key also shares
// hover and pressed state, which lights every duplicate at once.
func TestDuplicateReflogEntriesHaveDistinctRowIdentity(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{
		Hash:          "c330bf9f",
		ShortHash:     "c330bf9f",
		Subject:       "reset: moving to HEAD",
		UnixTimestamp: 1_700_000_000,
	}
	a.snapshot.Reflog = []repository.Commit{entry, entry}

	first := a.reflogList.Key(0)
	second := a.reflogList.Key(1)
	if first == second {
		t.Fatalf("duplicate reflog rows share identity %v, so their hover state is shared", first)
	}
}

func TestReflogRowIdentitySurvivesEarlierInsert(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{Hash: "c330bf9f", ShortHash: "c330bf9f", Subject: "reset: moving to HEAD", UnixTimestamp: 1_700_000_000}
	a.snapshot.Reflog = []repository.Commit{entry, entry}
	first, second := a.reflogList.Key(0), a.reflogList.Key(1)

	a.snapshot.Reflog = append([]repository.Commit{{Hash: "feedface", Subject: "different operation", UnixTimestamp: 1_800_000_000}}, a.snapshot.Reflog...)
	if first != a.reflogList.Key(1) || second != a.reflogList.Key(2) {
		t.Fatalf("reflog identities moved when a different entry was prepended: first=%v/%v second=%v/%v",
			first, a.reflogList.Key(1), second, a.reflogList.Key(2))
	}
}

func reflogHarness(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.snapshot.Reflog = []repository.Commit{
		{Hash: "feedface", ShortHash: "feedfac", Subject: "reset: moving to HEAD", UnixTimestamp: time.Now().Add(-time.Hour).Unix()},
		{Hash: "cafebabe", ShortHash: "cafebab", Subject: "checkout: moving to main", UnixTimestamp: time.Now().Add(-2 * time.Hour).Unix()},
	}
	h.app.selectedReflog = 0
	h.app.workspaceTab = sectionReflog
	h.refresh()
	return h, calls
}

// The kinds of operation, and the states of worktrees, stay told apart on the
// chosen row.
func TestRowTintsKeepTheirColorOnTheChosenRow(t *testing.T) {
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		page := theme.Resolve(theme.Background)
		seen := map[s.Color]string{}
		for _, operation := range []string{"checkout", "commit", "pull", "reset"} {
			tone := reflogTone(operation)
			tint := tintOnRow(theme, tone, .14, true)
			if tint.A != 255 || tint != tintOnRow(theme, tone, .14, false).Over(page) {
				t.Errorf("%s looks different when chosen: %v", operation, tint)
			}
			if other, taken := seen[tint]; taken {
				t.Errorf("%s and %s look the same when chosen", operation, other)
			}
			seen[tint] = operation
		}
	}
	h, _ := reflogHarness(t)
	h.app.snapshot.Reflog = nil
	for i, subject := range []string{"commit: tidy", "checkout: moving from main to topic", "pull origin main: Fast-forward", "reset: moving to HEAD",
		"commit: feat(search): find UTF-16 and GBK text", "commit (amend): fix: call it by its name", "merge topic: Merge made by the 'ort' strategy.", "rebase (finish): refs/heads/topic onto main", "cherry-pick: perf: draw less", "revert: Revert \"tidy\"", "an operation with no prefix", ""} {
		hash := strings.Repeat(string(rune('a'+i)), 8)
		h.app.snapshot.Reflog = append(h.app.snapshot.Reflog, repository.Commit{Hash: hash, ShortHash: hash[:7], Subject: subject, UnixTimestamp: time.Now().Unix()})
	}
	h.app.snapshot.Worktrees = []repository.Worktree{{Path: "/work/project", Branch: "main", Current: true, Main: true}, {Path: "/work/gone", Branch: "old", Missing: true}, {Path: "/work/other", Branch: "topic"}}
	h.refresh()
	for _, theme := range []string{"Tokyo Night", "GitHub Light"} {
		rowShot(t, h, theme, "reflog")
	}
	h.app.setWorkspaceTab(sectionWorktrees)
	h.refresh()
	for _, theme := range []string{"Tokyo Night", "GitHub Light"} {
		rowShot(t, h, theme, "worktrees")
	}
}
