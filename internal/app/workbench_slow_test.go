package app

import (
	"testing"
	"time"
)

func TestWorkbenchReadingNoticeWaitsForASlowRead(t *testing.T) {
	a := newApp(fakeOpener{})
	changed := make(chan struct{}, 4)
	a.updateChanged = func(fn func() bool) {
		if fn() {
			changed <- struct{}{}
		}
	}
	w := &workbenchState{}
	a.workbench = w
	key := workbenchKey{repo: "r"}
	slow := func(key workbenchKey, reading bool) bool {
		return a.wbSlowReading(w, &w.slowLog, key, reading)
	}
	if slow(key, true) {
		t.Fatal("the notice showed before the read was slow")
	}
	// The read ends quickly: no notice, and the pending timer is dropped.
	if slow(key, false) {
		t.Fatal("the notice showed after the read ended")
	}
	select {
	case <-changed:
		t.Fatal("a finished read still raised its notice")
	case <-time.After(wbSlowAfter + 100*time.Millisecond):
	}
	// A read that stays unfinished shows it once the delay has passed.
	slow(key, true)
	select {
	case <-changed:
	case <-time.After(wbSlowAfter + time.Second):
		t.Fatal("a slow read never showed its notice")
	}
	if !slow(key, true) {
		t.Fatal("the notice is not shown for a slow read")
	}
	if slow(workbenchKey{repo: "other"}, true) {
		t.Fatal("another row inherited the notice")
	}
}
