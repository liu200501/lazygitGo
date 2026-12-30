package app

import (
	"fmt"
	"sync/atomic"
	"time"
)

// The two ways the status bar's readout is refreshed, as stored in
// appSettings.ResourceRefresh. Following activity is the default.
const (
	resourceFollowsActivity = ""
	resourceRefreshLive     = "live"
)

const (
	// resourceSettleAfter is how long after the last frame the readout is read
	// once more, so it rests on the figures of an idle app.
	resourceSettleAfter = 2 * time.Second
	// resourceOwnFrames is how long after the readout's own update the frames
	// are taken to be its doing rather than the user's or the app's.
	resourceOwnFrames = 200 * time.Millisecond
)

// resourceLive is set while the readout refreshes on its own, every second.
var resourceLive atomic.Bool

// resourceLatest is the monitor's newest average, for the window to take when
// it draws a frame anyway.
var resourceLatest atomic.Pointer[resourceSnapshot]

// resourceFollow is what the window keeps, on the UI thread, to refresh the
// readout along with the frames it draws.
type resourceFollow struct {
	quietUntil, shownAt, activeAt time.Time
	settling                      bool
}

// frame notes a frame at now. It reports whether to show the newest figures,
// and whether to start the timer that shows them once more when it is quiet.
func (f *resourceFollow) frame(now time.Time) (show, settle bool) {
	if now.Before(f.quietUntil) {
		return false, false
	}
	f.activeAt = now
	settle = !f.settling
	f.settling = true
	return now.Sub(f.shownAt) >= resourcePublishEvery, settle
}

// settle is the timer's turn at now. A frame since it started puts it off by
// wait; otherwise the figures are shown.
func (f *resourceFollow) settle(now time.Time) (wait time.Duration) {
	if wait = f.activeAt.Add(resourceSettleAfter).Sub(now); wait > 0 {
		return wait
	}
	f.settling = false
	// The message that runs this draws a frame even if no figure changed.
	f.quietUntil = now.Add(resourceOwnFrames)
	return 0
}

// resourceShownAs is what of a snapshot the readout can tell apart: an update
// that would not change it is not worth a frame.
func resourceShownAs(s resourceSnapshot) string {
	return fmt.Sprintf("%t %.0f %s", s.HaveCPU, s.CPUPercent, formatBytes(int64(s.RSSBytes)))
}

// followResourceFrame runs after each frame of the window.
func (s *shell) followResourceFrame() {
	if s.resourceStop == nil || resourceReadoutOff() || resourceLive.Load() {
		return
	}
	now := time.Now()
	show, settle := s.resourceFollow.frame(now)
	if show {
		s.showLatestResources(now)
	}
	if settle {
		s.settleResources(resourceSettleAfter)
	}
}

// settleResources shows the newest figures once no frame has been drawn for a
// while.
func (s *shell) settleResources(wait time.Duration) {
	stop, post := s.resourceStop, s.postMain
	safeAfterFunc(wait, func() {
		select {
		case <-stop:
			return
		default:
		}
		post(func() {
			now := time.Now()
			if wait := s.resourceFollow.settle(now); wait > 0 {
				// Nothing is shown, and this message's own frame must not
				// count as activity.
				s.resourceFollow.quietUntil = now.Add(resourceOwnFrames)
				s.settleResources(wait)
				return
			}
			if !resourceReadoutOff() {
				s.showLatestResources(now)
			}
		})
	})
}

func (s *shell) showLatestResources(now time.Time) {
	latest := resourceLatest.Load()
	if latest == nil {
		return
	}
	s.resourceFollow.shownAt = now
	if shown := resourceUsage.Peek(); shown != nil && resourceShownAs(*shown) == resourceShownAs(*latest) {
		return
	}
	s.resourceFollow.quietUntil = now.Add(resourceOwnFrames)
	resourceUsage.Set(latest)
}
