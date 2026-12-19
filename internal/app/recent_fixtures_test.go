package app

import (
	"testing"
)

func loadRecentHistoryForTest(t *testing.T, a *app) {
	t.Helper()
	updated := newUpdates()
	a.update = updated.update
	a.loadHistory()
	if a.historyLoading {
		updated.waitForUpdate(t)
	}
}
