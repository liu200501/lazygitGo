package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// writeRecentCards saves the history a test wants the app to find.
func writeRecentCards(t *testing.T, dir string, cards []recentRepository) {
	t.Helper()
	if err := saveRecentRepositories(dir, cards); err != nil {
		t.Fatal(err)
	}
}

// waitForRecentFile polls the history file until it contains want, or fails.
func waitForRecentFile(t *testing.T, dir, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if data, err := os.ReadFile(filepath.Join(dir, recentRepositoriesFile)); err == nil &&
			strings.Contains(string(data), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("recent history never contained %q", want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitForRecentCards polls the history file until ok accepts its content and
// returns the cards it read last, giving the background save time to land
// before the test inspects or cleans up the file.
func waitForRecentCards(t *testing.T, dir string, ok func([]recentRepository) bool) []recentRepository {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(filepath.Join(dir, recentRepositoriesFile))
		if err == nil {
			var cards []recentRepository
			if json.Unmarshal(data, &cards) == nil && ok(cards) {
				return cards
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("recent history in %s did not settle as expected", dir)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLoadHistoryDemotesRepositoryCardWhoseGitIsGone(t *testing.T) {
	path := t.TempDir() // the folder exists, its .git does not
	historyDir := t.TempDir()
	writeRecentCards(t, historyDir, []recentRepository{
		{Path: path, LastOpened: 1, EditorOnly: true},
		{Path: path, LastOpened: 2, Branch: "master", Worktree: true, WorktreeName: "x", RepositoryPath: "/elsewhere",
			Pinned: true, Name: "Saved name", TabColor: "#a1b2c3", PerformanceHintOff: true},
	})
	a := newApp(fakeOpener{})
	a.pathUserData = historyDir
	loadRecentHistoryForTest(t, a)
	if len(a.recentRepositories) != 1 {
		t.Fatalf("duplicate cards survived the demotion: %+v", a.recentRepositories)
	}
	card := a.recentRepositories[0]
	if !card.EditorOnly {
		t.Fatal("repository card whose .git is gone was not demoted to a folder card")
	}
	if card.Branch != "" || card.WorktreeName != "" || card.RepositoryPath != "" || card.Worktree {
		t.Fatalf("demoted card kept Git metadata: %+v", card)
	}
	if !card.Pinned || card.Name != "Saved name" || card.TabColor != "#a1b2c3" || !card.PerformanceHintOff {
		t.Fatalf("demoted card lost the user's own metadata: %+v", card)
	}
	// The newer plain-folder opening wins the merge, but keeps what only the
	// repository card carried.
	if card.LastOpened != 2 {
		t.Fatalf("demoted card did not keep the repository card's LastOpened: %+v", card)
	}
	persisted := waitForRecentCards(t, historyDir, func(cards []recentRepository) bool {
		if len(cards) != 1 {
			return false
		}
		return cards[0].EditorOnly && cards[0].Pinned && cards[0].Name == "Saved name"
	})
	if persisted[0].Branch != "" || persisted[0].WorktreeName != "" || persisted[0].RepositoryPath != "" {
		t.Fatalf("persisted history kept Git metadata: %+v", persisted[0])
	}
}

func TestLoadHistoryKeepsNewerFolderCard(t *testing.T) {
	path := t.TempDir()
	historyDir := t.TempDir()
	writeRecentCards(t, historyDir, []recentRepository{
		{Path: path, LastOpened: 9, EditorOnly: true, Pinned: true},
		{Path: path, LastOpened: 2, Branch: "master"},
	})
	a := newApp(fakeOpener{})
	a.pathUserData = historyDir
	loadRecentHistoryForTest(t, a)
	if len(a.recentRepositories) != 1 {
		t.Fatalf("duplicate cards survived the demotion: %+v", a.recentRepositories)
	}
	card := a.recentRepositories[0]
	if !card.EditorOnly || card.LastOpened != 9 || !card.Pinned {
		t.Fatalf("newer folder card did not keep precedence: %+v", card)
	}
	persisted := waitForRecentCards(t, historyDir, func(cards []recentRepository) bool {
		return len(cards) == 1 && cards[0].EditorOnly && cards[0].LastOpened == 9
	})
	if !persisted[0].Pinned {
		t.Fatalf("persisted history lost the folder card's pin: %+v", persisted[0])
	}
}

func TestLoadHistoryKeepsRepositoryCardWhenGitIsPresentButUnreadable(t *testing.T) {
	path := t.TempDir()
	// .git exists but holds no readable HEAD: a damaged, not a deleted,
	// repository. The card must not be demoted on a guess.
	if err := os.MkdirAll(filepath.Join(path, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	historyDir := t.TempDir()
	writeRecentCards(t, historyDir, []recentRepository{
		{Path: path, LastOpened: 3, Branch: "master"},
	})
	a := newApp(fakeOpener{})
	a.pathUserData = historyDir
	loadRecentHistoryForTest(t, a)
	if len(a.recentRepositories) != 1 {
		t.Fatalf("history lost the card: %+v", a.recentRepositories)
	}
	card := a.recentRepositories[0]
	if card.EditorOnly {
		t.Fatal("a damaged repository was demoted as though it were gone")
	}
}

func TestLoadHistoryKeepsRepositoryCardWhenFolderIsGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-there")
	historyDir := t.TempDir()
	writeRecentCards(t, historyDir, []recentRepository{
		{Path: path, LastOpened: 4, Branch: "main"},
	})
	a := newApp(fakeOpener{})
	a.pathUserData = historyDir
	loadRecentHistoryForTest(t, a)
	if len(a.recentRepositories) != 1 {
		t.Fatalf("history lost the card: %+v", a.recentRepositories)
	}
	if card := a.recentRepositories[0]; card.EditorOnly || card.Branch != "main" {
		t.Fatalf("a missing folder was demoted as though it were not a repository: %+v", card)
	}
}

func TestMergeHistoryDropsInMemoryRepositoryCardOnlyForDemotedPaths(t *testing.T) {
	demoted := []string{"/w/gone"}
	current := []recentRepository{
		{Path: "/w/gone", LastOpened: 9, Branch: "master"},
		{Path: "/w/fresh", LastOpened: 8, Branch: "main"},
		{Path: "/w/folder", LastOpened: 7, EditorOnly: true},
	}
	got := mergeRecentHistory(current, nil, demoted)
	if len(got) != 2 {
		t.Fatalf("demotion did not drop the in-memory Git card: %+v", got)
	}
	for _, card := range got {
		if card.Path == "/w/gone" {
			t.Fatalf("demoted path kept its Git card: %+v", card)
		}
	}
	if got := mergeRecentHistory(current, nil, nil); len(got) != 3 {
		t.Fatalf("nil demotion dropped cards it should not have: %+v", got)
	}
}

func TestApplyQuietSnapshotWritesBranchToRecentsCard(t *testing.T) {
	root := t.TempDir()
	historyDir := t.TempDir()
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: root, Branch: "main"}}})
	updated := newUpdates()
	a.update = updated.update
	a.pathUserData = historyDir
	a.path = root
	a.beginOpenWithPolicy(openAllowPlainEditor)
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if a.state != stateReady || a.session == nil {
		t.Fatalf("open did not produce a Git session: state=%v", a.state)
	}
	if len(a.recentRepositories) != 1 || a.recentRepositories[0].Branch != "main" {
		t.Fatalf("open did not record the branch card: %+v", a.recentRepositories)
	}
	before := a.historyRevision
	next := a.snapshot
	next.Branch = "feature/topic"
	was, now := signSnapshot(a.snapshot), signSnapshot(next)
	a.applyQuietSnapshot(next, was, now)
	if got := a.recentRepositories[0].Branch; got != "feature/topic" {
		t.Fatalf("quiet refresh did not update the card branch: %q", got)
	}
	if a.historyRevision == before {
		t.Fatal("branch change did not mark the history revised")
	}
	waitForRecentFile(t, historyDir, "feature/topic")
}

func TestApplyQuietSnapshotIgnoresEditorOnlyCardsAndSameBranch(t *testing.T) {
	root := t.TempDir()
	historyDir := t.TempDir()
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: root, Branch: "main"}}})
	updated := newUpdates()
	a.update = updated.update
	a.pathUserData = historyDir
	a.path = root
	a.beginOpenWithPolicy(openAllowPlainEditor)
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if a.state != stateReady || a.session == nil {
		t.Fatalf("open did not produce a Git session: state=%v", a.state)
	}
	a.recentRepositories = []recentRepository{
		{Path: root, LastOpened: 1, EditorOnly: true, Branch: "main"},
	}
	before := a.historyRevision
	next := a.snapshot
	next.Branch = "feature/topic"
	was, now := signSnapshot(a.snapshot), signSnapshot(next)
	a.applyQuietSnapshot(next, was, now)
	if got := a.recentRepositories[0].Branch; got != "main" {
		t.Fatalf("Editor card branch was rewritten by a Git refresh: %q", got)
	}
	if a.historyRevision != before {
		t.Fatal("Editor card rewrite marked the history revised")
	}
}
