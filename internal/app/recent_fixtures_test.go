package app

import (
	"sync"
	"testing"
)

// recentUpdates is the one update queue an app gets from this helper. A second
// call must not replace a.update: the first call's background folder checks are
// still reading it.
var recentUpdates sync.Map

func loadRecentHistoryForTest(t *testing.T, a *app) {
	t.Helper()
	value, loaded := recentUpdates.LoadOrStore(a, newUpdates())
	updated := value.(*updates)
	if !loaded {
		a.update = updated.update
		t.Cleanup(func() { recentUpdates.Delete(a) })
	}
	a.loadHistory()
	if a.historyLoading {
		updated.waitForUpdate(t)
	}
}
