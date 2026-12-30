package app

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// lineCountSession records each batch of line counts asked for, and holds it
// until the test releases it or the read is canceled.
type lineCountSession struct {
	repository.Session
	mu       sync.Mutex
	batches  [][]string
	canceled int
	release  chan struct{}
}

func (s *lineCountSession) CommitLineStats(ctx context.Context, commits []repository.Commit) ([]repository.Commit, error) {
	var hashes []string
	for _, commit := range commits {
		hashes = append(hashes, commit.Hash)
	}
	s.mu.Lock()
	s.batches = append(s.batches, hashes)
	s.mu.Unlock()
	select {
	case <-s.release:
		return commits, nil
	case <-ctx.Done():
		s.mu.Lock()
		s.canceled++
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (s *lineCountSession) seen() ([][]string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]string(nil), s.batches...), s.canceled
}

// Rows scrolled past before the list settles are never counted, and a read
// whose rows have all gone is stopped for the ones now on screen.
func TestCommitLineCountsFollowTheRowsOnScreen(t *testing.T) {
	before := commitCountSettle
	commitCountSettle = 30 * time.Millisecond
	t.Cleanup(func() { commitCountSettle = before })

	a := newApp(fakeOpener{})
	updated := newUpdates()
	a.update = updated.update
	session := &lineCountSession{release: make(chan struct{})}
	a.session = session

	page := ui.NewSignal(0)
	tester := ui.NewTester(func() {
		ui.DynamicOn(page.Get, func(number int) {
			ui.Column().Children(func() {
				for row := range 3 {
					hash := fmt.Sprintf("p%d-%d", number, row)
					a.commitDiffStatBlocks(repository.Commit{Hash: hash, ShortHash: hash, StatsPending: true}, nil)
				}
			})
		})
	}, 200, 200)
	t.Cleanup(tester.Close)
	show := func(number int) {
		page.Set(number)
		tester.Frame()
	}
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				batches, canceled := session.seen()
				t.Fatalf("timed out waiting for %s: batches %v, canceled %d", what, batches, canceled)
			}
			updated.flushPending()
			tester.Frame()
			time.Sleep(time.Millisecond)
		}
	}

	show(0)
	show(1)
	show(2)
	waitFor("the first read", func() bool { batches, _ := session.seen(); return len(batches) == 1 })
	if batches, _ := session.seen(); fmt.Sprint(batches[0]) != "[p2-0 p2-1 p2-2]" {
		t.Fatalf("read %v, want only the rows on screen", batches[0])
	}

	show(3)
	waitFor("the stale read to stop and the next to start", func() bool {
		batches, canceled := session.seen()
		return canceled == 1 && len(batches) == 2
	})
	if batches, _ := session.seen(); fmt.Sprint(batches[1]) != "[p3-0 p3-1 p3-2]" {
		t.Fatalf("read %v, want the rows now on screen", batches[1])
	}
	close(session.release)
	waitFor("the counts", func() bool { return len(a.commitCounts) == 3 && !a.commitCountsBusy })
	if len(a.commitCountQueue) != 0 {
		t.Fatalf("rows left queued: %v", a.commitCountQueue)
	}
}

// The counts kept do not grow with all that was ever scrolled past, and those
// of rows on screen stay.
func TestCommitLineCountCacheIsBounded(t *testing.T) {
	a := newApp(fakeOpener{})
	a.commitCounts = map[string]commitLineCount{}
	a.commitCountRows = map[string]int{"0": 1}
	for i := range commitCountsLimit + 100 {
		a.keepCommitLineCount(fmt.Sprint(i), commitLineCount{added: i})
	}
	if len(a.commitCounts) != commitCountsLimit {
		t.Fatalf("kept %d counts, want %d", len(a.commitCounts), commitCountsLimit)
	}
	if _, ok := a.commitCounts["0"]; !ok {
		t.Fatal("dropped the count of a row on screen")
	}
	if _, ok := a.commitCounts["1"]; ok {
		t.Fatal("kept the oldest count without a row")
	}
}

// With the squares left out in Settings no row asks Git for its lines, and
// turning them on again counts the rows on screen.
func TestHiddenCommitLinesAreNotCounted(t *testing.T) {
	before := commitCountSettle
	commitCountSettle = 10 * time.Millisecond
	t.Cleanup(func() { commitCountSettle = before })

	a := newApp(fakeOpener{})
	updated := newUpdates()
	a.update = updated.update
	session := &lineCountSession{release: make(chan struct{})}
	a.session = session
	a.settings.HideCommitLines = true
	tester := ui.NewTester(func() {
		a.commitDiffStatBlocks(repository.Commit{Hash: "a1", ShortHash: "a1", StatsPending: true}, nil)
	}, 200, 200)
	t.Cleanup(tester.Close)
	pass := func() {
		updated.flushPending()
		redraw()
		tester.Frame()
		time.Sleep(time.Millisecond)
	}
	for end := time.Now().Add(100 * time.Millisecond); time.Now().Before(end); {
		pass()
	}
	label := trf("Reading the diff statistics of %s", "a1")
	if _, shown := tester.Find(label); shown || len(a.commitCountQueue) != 0 {
		t.Fatalf("hidden, but shown %v, queued %v", shown, a.commitCountQueue)
	}
	if batches, _ := session.seen(); len(batches) != 0 {
		t.Fatalf("hidden, but read %v", batches)
	}

	a.settings.HideCommitLines = false
	counting := func() bool { batches, _ := session.seen(); return len(batches) == 1 }
	for end := time.Now().Add(10 * time.Second); !counting(); pass() {
		if time.Now().After(end) {
			t.Fatal("not counted once shown")
		}
	}
	// Turned off while Git counts: that read stops too.
	a.settings.HideCommitLines = true
	stopped := func() bool { _, canceled := session.seen(); return canceled == 1 }
	for end := time.Now().Add(10 * time.Second); !stopped(); pass() {
		if time.Now().After(end) {
			t.Fatal("the read went on for squares that are gone")
		}
	}
}
