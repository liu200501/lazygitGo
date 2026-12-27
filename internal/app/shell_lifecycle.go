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
	s.stopSleepWatch()
	s.windowShortcut.stop()
	if s.layoutTimer != nil {
		s.layoutTimer.Stop()
	}
	s.pullLayout(s.activeApp())
	s.saveLayout()
	if s.stopUpdateWatch != nil {
		s.stopUpdateWatch()
		s.stopUpdateWatch = nil
	}
	s.notices.close()
	if s.stopNoticeCommands != nil {
		s.stopNoticeCommands()
		s.stopNoticeCommands = nil
	}
	s.work.close()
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
	for _, t := range s.terminals.spaceTabs() {
		s.shutdownApp(t.app)
	}
	s.terminals.spaces = nil
}

func (t *tab) groupColors() *overviewState {
	if t.isWorkbench() {
		return t.app.workbench.groups
	}
	return t.app.overview
}

// tabColorHex is the background the tab keeps: the repository's remembered one,
// or the Overview's own.
func (t *tab) tabColorHex() (string, bool) {
	if t == nil || t.app == nil {
		return "", false
	}
	if o := t.groupColors(); o != nil {
		if def := o.cur(); def != nil && def.TabColor != "" {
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
	if o := t.groupColors(); o != nil {
		o.saveTabColor(t.app, hex)
		return
	}
	t.app.rememberTabColor(t.path(), hex)
}

func (t *tab) clearTabColor() {
	if t == nil || t.app == nil {
		return
	}
	if o := t.groupColors(); o != nil {
		o.saveTabColor(t.app, "")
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
// keeps the average of each resourcePublishEvery for the status bar, and
// watches for a stuck window or an overloaded machine.
func (s *shell) startResourceMonitor() {
	if s.window == nil || s.postMain == nil || s.resourceStop != nil {
		return
	}
	stop := make(chan struct{})
	s.resourceStop = stop
	post := s.postMain
	s.startMemoryLog(stop, post)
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
		var releaser heapReleaser
		// sent is what the live readout was last told, empty when nothing.
		sent, hidden := "", false
		for {
			select {
			case <-stop:
				return
			case now := <-ticker.C:
				if resourceReadoutOff() != hidden {
					hidden = !hidden
					sent = ""
					if hidden {
						publish(nil)
					}
				}
				var fresh *resourceSnapshot
				if cpu, rss, ok := readProcessTree(); ok {
					averager.add(resourceReading{at: now, cpuSeconds: cpu, rss: rss})
					if now.Sub(published) >= resourcePublishEvery {
						published = now
						snapshot := averager.average(runtime.NumCPU(), total)
						resourceLatest.Store(&snapshot)
						// A message to the window draws a frame, so only the
						// live readout sends one; otherwise the window takes
						// the figures when it draws anyway.
						if !hidden && resourceLive.Load() {
							if as := resourceShownAs(snapshot); as != sent {
								sent = as
								publish(&snapshot)
							}
						} else {
							sent = ""
						}
						fresh = &snapshot
						// Go keeps memory it no longer needs for a long time; give
						// it back once the app is quiet, so a spike does not linger.
						if now.Sub(lastFree) >= freeIdleHeapEvery {
							lastFree = now
							releaser.free(snapshot.HaveCPU && snapshot.CPUPercent < quietCPUPercent)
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

const (
	// idleHeapToFree is how much idle heap is handed back even while the app
	// is busy.
	idleHeapToFree = 48 << 20
	// churnToFree is how much the app must have allocated since the last
	// release for a quiet moment to be worth another: it covers both freed
	// spans and garbage not collected yet, which nothing else collects while
	// the app sits still.
	churnToFree = 16 << 20
	// quietCPUPercent is the share of the machine under which the app is quiet.
	quietCPUPercent = 1.0
)

// heapReleaser decides when to hand freed heap back to the system.
type heapReleaser struct {
	// allocated is the runtime's running total at the last release.
	allocated uint64
}

// due reports whether to release now, given the idle heap held, the total
// ever allocated and whether the app is quiet.
func (r *heapReleaser) due(idle, allocated uint64, quiet bool) bool {
	if idle < idleHeapToFree && (!quiet || allocated-r.allocated < churnToFree) {
		return false
	}
	r.allocated = allocated
	return true
}

// free returns the heap the collector has freed to the operating system, when
// it is time to.
func (r *heapReleaser) free(quiet bool) {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	fitMemoryLimit(int64(memory.HeapAlloc))
	if r.due(memory.HeapIdle-memory.HeapReleased, memory.TotalAlloc, quiet) {
		debug.FreeOSMemory()
	}
}
