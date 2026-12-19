package app

import (
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
)

// isFullScreen reports the window's state, false while a test has no window.
func (s *shell) isFullScreen() bool {
	return s.window != nil && s.window.IsFullScreen()
}

// shutdown stops the auto-refresh timer and shuts every page down, releasing
// what each held, as the window closes.
func (s *shell) shutdown() {
	if s.stopUpdateWatch != nil {
		s.stopUpdateWatch()
		s.stopUpdateWatch = nil
	}
	if s.refreshStop != nil {
		close(s.refreshStop)
		s.refreshStop = nil
	}
	if s.resourceStop != nil {
		close(s.resourceStop)
		s.resourceStop = nil
	}
	for _, t := range s.tabs {
		if t.app != nil {
			s.shutdownApp(t.app)
		}
	}
	s.tabs = nil
}

// tabColorHex is the background the tab keeps: the repository's remembered one,
// or the Overview's own.
func (t *tab) tabColorHex() (string, bool) {
	if t == nil || t.app == nil {
		return "", false
	}
	if t.isOverview() {
		if def := t.app.overview.cur(); def != nil && def.TabColor != "" {
			return def.TabColor, true
		}
		return "", false
	}
	return t.app.recentTabColorHex(t.path())
}

func (t *tab) tabColor() (st.Color, bool) {
	hex, ok := t.tabColorHex()
	if !ok {
		return st.Color{}, false
	}
	return parseCustomAccent(hex)
}

func (t *tab) setTabColor(hex string) {
	if _, ok := parseCustomAccent(hex); !ok || t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		t.app.overview.saveTabColor(t.app, hex)
		return
	}
	t.app.rememberTabColor(t.path(), hex)
}

func (t *tab) clearTabColor() {
	if t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		t.app.overview.saveTabColor(t.app, "")
		return
	}
	t.app.forgetTabColor(t.path())
}

// saveTabColor stores the tab background on the Overview on show.
func (o *overviewState) saveTabColor(a *app, hex string) {
	current := o.cur()
	if current == nil {
		return
	}
	def := *current
	def.TabColor = hex
	if saved, err := saveOverviewDef(a.dataDir(), def, false); err == nil {
		o.config = saved
	}
}

// tabDrag is what a dragged tab pill carries.
type tabDrag struct{ tab *tab }

// moveTab puts src where dst is. Pinned tabs stay in front of the others, so a
// tab only moves among tabs of its own kind, and the page on show stays on show.
func (s *shell) moveTab(src, dst *tab) {
	from, to := s.indexOf(src), s.indexOf(dst)
	if src == nil || dst == nil || from < 0 || to < 0 || from == to || src.pinned != dst.pinned {
		return
	}
	s.pullSettings()
	var shown *tab
	if s.active >= 0 && s.active < len(s.tabs) {
		shown = s.tabs[s.active]
	}
	s.tabs = append(s.tabs[:from], s.tabs[from+1:]...)
	s.tabs = append(s.tabs[:to], append([]*tab{src}, s.tabs[to:]...)...)
	if shown != nil {
		s.active = s.indexOf(shown)
	}
	s.invalidate()
}

// startResourceMonitor measures what the app and the git processes below it use,
// publishes the average of each resourcePublishEvery for the status bar, and
// watches for a stuck window or an overloaded machine.
func (s *shell) startResourceMonitor() {
	if s.window == nil || s.postMain == nil || s.resourceStop != nil {
		return
	}
	stop := make(chan struct{})
	s.resourceStop = stop
	post := s.postMain
	publish := func(snapshot *resourceSnapshot) {
		post(func() {
			select {
			case <-stop:
			default:
				resourceUsage.Set(snapshot)
			}
		})
	}
	guard := &resourceGuard{
		ping:    func(pong func()) { mygo.RunOnMain(safeEvent0(pong)) },
		prompt:  nativePrompt,
		restart: restartProcess,
	}
	go func() {
		defer recoverBackgroundLog()
		ticker := time.NewTicker(resourceSampleEvery)
		defer ticker.Stop()
		var averager resourceAverager
		total := systemMemoryBytes()
		published := time.Now()
		lastFree := time.Now()
		for {
			if resourceReadoutHidden.Load() {
				// The readout is hidden: stop measuring altogether. Nothing
				// below runs and the ticker is off, so the goroutine sleeps
				// until the readout returns or the window closes. Only the
				// cheap check for idle heap to hand back keeps its own slow
				// timer, as it does not depend on the readout.
				ticker.Stop()
				averager = resourceAverager{}
				publish(nil)
				idle := time.NewTimer(freeIdleHeapEvery)
				resumed := false
				for !resumed {
					select {
					case <-stop:
						idle.Stop()
						return
					case <-resourceReadoutWake:
						resumed = true
					case <-idle.C:
						freeIdleHeap()
						idle.Reset(freeIdleHeapEvery)
					}
				}
				idle.Stop()
				if resourceReadoutHidden.Load() {
					continue
				}
				guard.reset()
				published = time.Now()
				ticker.Reset(resourceSampleEvery)
			}
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				if resourceReadoutHidden.Load() {
					continue
				}
				var fresh *resourceSnapshot
				if cpu, rss, ok := readProcessTree(); ok {
					averager.add(resourceReading{at: now, cpuSeconds: cpu, rss: rss})
					if now.Sub(published) >= resourcePublishEvery {
						published = now
						snapshot := averager.average(runtime.NumCPU(), total)
						publish(&snapshot)
						fresh = &snapshot
						// Go keeps memory it no longer needs for a long time; give
						// it back when a lot is idle, so a spike does not linger.
						if now.Sub(lastFree) >= freeIdleHeapEvery {
							lastFree = now
							freeIdleHeap()
						}
					}
				}
				guard.step(now, fresh)
			}
		}
	}()
}

// freeIdleHeapEvery is how often the app checks for heap it can hand back.
const freeIdleHeapEvery = 10 * time.Second

// idleHeapToFree is how much idle heap is worth handing back to the system.
const idleHeapToFree = 48 << 20

// freeIdleHeap returns the heap the collector has freed but still holds to the
// operating system, when there is a lot of it.
func freeIdleHeap() {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	fitMemoryLimit(int64(memory.HeapAlloc))
	if memory.HeapIdle-memory.HeapReleased >= idleHeapToFree {
		debug.FreeOSMemory()
	}
}
