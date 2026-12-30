package app

import (
	"sync"
	"time"
)

// wbSlowAfter is how long a read must take before its "Reading…" notice shows.
// A read that lands sooner never flashes one.
const wbSlowAfter = 300 * time.Millisecond

// wbSlow tells whether a read of one row has been going on long enough to be
// announced. It is asked from live() while the row is chosen and unread.
type wbSlow struct {
	// mu guards the fields: the timer's update may run beside a frame that asks.
	mu    sync.Mutex
	key   workbenchKey
	since time.Time
	shown bool
	timer *time.Timer
}

// reading is called each time the notice is asked about. It returns false
// until the same row has been waiting for wbSlowAfter, and false again once
// the read is over or another row is chosen.
func (a *app) wbSlowReading(w *workbenchState, s *wbSlow, key workbenchKey, reading bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !reading {
		s.reset()
		return false
	}
	if s.timer == nil || s.key != key {
		s.reset()
		s.key = key
		s.timer = safeAfterFunc(wbSlowAfter, func() {
			a.updateChanged(func() bool {
				s.mu.Lock()
				defer s.mu.Unlock()
				if a.workbench != w || s.key != key || s.timer == nil {
					return false
				}
				s.shown = true
				return true
			})
		})
	}
	return s.shown
}

// reset forgets the read; the caller holds the lock.
func (s *wbSlow) reset() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.key, s.since, s.shown, s.timer = workbenchKey{}, time.Time{}, false, nil
}

// clear forgets the read, taking the lock itself.
func (s *wbSlow) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
}
