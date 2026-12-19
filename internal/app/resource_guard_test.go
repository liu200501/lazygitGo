package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTheLimitsLeaveHalfTheMachineFree(t *testing.T) {
	for _, test := range []struct {
		cpus      int
		total     uint64
		wantProcs int
		wantMem   int64
	}{
		{cpus: 16, total: 32 << 30, wantProcs: 8, wantMem: 16 << 30},
		{cpus: 8, total: 16 << 30, wantProcs: 4, wantMem: 8 << 30},
		{cpus: 2, total: 4 << 30, wantProcs: 2, wantMem: 2 << 30},
		{cpus: 1, total: 0, wantProcs: 1, wantMem: 0},
	} {
		procs, mem := resourceLimitFor(test.cpus, test.total)
		if procs != test.wantProcs || mem != test.wantMem {
			t.Errorf("%d cores, %d bytes: got %d threads and %d bytes, want %d and %d",
				test.cpus, test.total, procs, mem, test.wantProcs, test.wantMem)
		}
	}
}

func TestResourceLimitsReduceHeapHeadroom(t *testing.T) {
	if os.Getenv("LAZYGITGO_TEST_RESOURCE_LIMITS") == "1" {
		applyResourceLimits()
		fmt.Printf("heap target = %d\n", debug.SetGCPercent(100))
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestResourceLimitsReduceHeapHeadroom$")
	command.Env = append(os.Environ(), "LAZYGITGO_TEST_RESOURCE_LIMITS=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("resource-policy subprocess failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "heap target = 50") {
		t.Fatalf("startup did not reduce the heap target:\n%s", output)
	}
}

// The readout is the last second's: older readings fall out of it.
func TestTheReadoutIsTheLastSecond(t *testing.T) {
	var averager resourceAverager
	start := time.Unix(1000, 0)
	// Two cores' worth of CPU on an 8-core machine: 25%. Memory 100..500 MB.
	for i := 0; i <= 5; i++ {
		averager.add(resourceReading{
			at:         start.Add(time.Duration(i) * time.Second),
			cpuSeconds: float64(i) * 2,
			rss:        uint64(100+i*80) << 20,
		})
	}
	got := averager.average(8, 16<<30)
	if got.CPUPercent < 24.9 || got.CPUPercent > 25.1 || !got.HaveCPU {
		t.Fatalf("cpu = %.2f%% (have %v), want 25%%", got.CPUPercent, got.HaveCPU)
	}
	if got.RSSBytes != uint64(460)<<20 {
		t.Fatalf("memory = %d MB, want the 460 MB mean of the last second", got.RSSBytes>>20)
	}
	// A busier second shows at once: the older readings are not averaged in.
	averager.add(resourceReading{at: start.Add(6 * time.Second), cpuSeconds: 10 + 8, rss: 1 << 30})
	if got := averager.average(8, 16<<30); got.CPUPercent < 99 || got.CPUPercent > 101 {
		t.Fatalf("a second of 8 busy cores reads %.1f%% of 8 cores, want 100%%", got.CPUPercent)
	}
	if len(averager.readings) > 3 {
		t.Fatalf("%d readings kept, a second holds two", len(averager.readings))
	}
}

func TestReadingTheProcessTreeIsLive(t *testing.T) {
	cpu, rss, ok := readProcessTree()
	if !ok || rss == 0 || cpu < 0 {
		t.Fatalf("cpu=%v rss=%d ok=%v", cpu, rss, ok)
	}
	if total := systemMemoryBytes(); total == 0 || rss > total {
		t.Fatalf("total memory %d, own memory %d", total, rss)
	}
	_ = os.Getpid()
}

type guardProbe struct {
	prompts  atomic.Int32
	restarts atomic.Int32
	reasons  []guardReason
	answer   atomic.Bool
	hung     bool // never answers the ping, as a stuck window
	guard    *resourceGuard
	done     chan struct{}
}

func newGuardProbe(hung bool) *guardProbe {
	p := &guardProbe{hung: hung, done: make(chan struct{}, 8)}
	p.guard = &resourceGuard{
		ping: func(pong func()) {
			if !p.hung {
				pong()
			}
		},
		prompt: func(reason guardReason) bool {
			p.reasons = append(p.reasons, reason)
			p.prompts.Add(1)
			defer func() { p.done <- struct{}{} }()
			return p.answer.Load()
		},
		restart: func() { p.restarts.Add(1) },
	}
	return p
}

func (p *guardProbe) wait(t *testing.T) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		t.Fatal("the guard never asked")
	}
	time.Sleep(20 * time.Millisecond)
}

// A window that answers is never asked about.
func TestAnAnsweringWindowIsLeftAlone(t *testing.T) {
	p := newGuardProbe(false)
	now := time.Unix(0, 0)
	for i := 0; i < 120; i++ {
		p.guard.step(now.Add(time.Duration(i)*time.Second), nil)
	}
	if p.prompts.Load() != 0 {
		t.Fatalf("a responsive window was asked about %d times", p.prompts.Load())
	}
}

// A window stuck for freezeAfter is asked about once; "Keep waiting" stays
// quiet for a while, then asks again.
func TestAStuckWindowIsAskedAboutAndKeepWaitingStaysQuiet(t *testing.T) {
	p := newGuardProbe(true)
	start := time.Unix(0, 0)
	step := func(seconds int) { p.guard.step(start.Add(time.Duration(seconds)*time.Second), nil) }
	for s := 0; s < int(freezeAfter/time.Second); s++ {
		step(s)
	}
	if p.prompts.Load() != 0 {
		t.Fatal("asked before the window had been stuck long enough")
	}
	step(int(freezeAfter/time.Second) + 3)
	p.wait(t)
	if p.prompts.Load() != 1 || p.reasons[0] != guardFrozen {
		t.Fatalf("prompts=%d reasons=%v, want one frozen prompt", p.prompts.Load(), p.reasons)
	}
	if p.restarts.Load() != 0 {
		t.Fatal("it restarted although the user chose to keep waiting")
	}
	// Quiet through the first period...
	base := int(freezeAfter/time.Second) + 3
	for s := base + 1; s < base+int(firstQuietPeriod/time.Second); s++ {
		step(s)
	}
	if p.prompts.Load() != 1 {
		t.Fatalf("asked again during the quiet period: %d prompts", p.prompts.Load())
	}
	// ...then asks again, and restarts when told to.
	p.answer.Store(true)
	for s := base + int(firstQuietPeriod/time.Second); s < base+int(firstQuietPeriod/time.Second)+int(freezeAfter/time.Second)+4; s++ {
		step(s)
	}
	p.wait(t)
	if p.prompts.Load() != 2 || p.restarts.Load() != 1 {
		t.Fatalf("prompts=%d restarts=%d, want a second prompt and one restart", p.prompts.Load(), p.restarts.Load())
	}
}

func TestMemoryAndProcessorOverloadAsk(t *testing.T) {
	p := newGuardProbe(false)
	now := time.Unix(0, 0)
	high := &resourceSnapshot{RSSBytes: 8 << 30, TotalBytes: 10 << 30}
	p.guard.step(now, high)
	p.wait(t)
	if len(p.reasons) != 1 || p.reasons[0] != guardMemory {
		t.Fatalf("reasons = %v, want memory", p.reasons)
	}

	q := newGuardProbe(false)
	busy := &resourceSnapshot{CPUPercent: 95, HaveCPU: true, RSSBytes: 1 << 30, TotalBytes: 16 << 30}
	for i := 0; i < overloadWindows-1; i++ {
		q.guard.step(now.Add(time.Duration(i)*5*time.Second), busy)
	}
	if q.prompts.Load() != 0 {
		t.Fatal("a short burst of processor use was enough to ask")
	}
	q.guard.step(now.Add(time.Duration(overloadWindows)*5*time.Second), busy)
	q.wait(t)
	if len(q.reasons) != 1 || q.reasons[0] != guardCPU {
		t.Fatalf("reasons = %v, want processor", q.reasons)
	}

	calm := newGuardProbe(false)
	for i := 0; i < 10; i++ {
		calm.guard.step(now.Add(time.Duration(i)*5*time.Second), &resourceSnapshot{CPUPercent: 40, HaveCPU: true, RSSBytes: 2 << 30, TotalBytes: 16 << 30})
	}
	if calm.prompts.Load() != 0 {
		t.Fatal("a calm machine was asked about")
	}
}

// The status bar shows the numbers, and a right click hides them.
func TestStatusBarShowsResourceUsageAndRightClickHidesIt(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 12.4, HaveCPU: true, RSSBytes: 480_000_000, TotalBytes: 16 << 30})
	h.refresh()
	want := "CPU 12% · RAM 480.0 MB"
	if !h.tester.HasText(want) {
		t.Fatalf("the status bar does not show %q: %q", want, h.texts())
	}
	h.rightClick(t, want)
	h.requireMenuLabels(t, "Hide CPU and memory usage")
	if err := chooseMenuPath(h.tester, "Hide CPU and memory usage"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.tester.HasText(want) || strings.Contains(strings.Join(h.texts(), "|"), "CPU 12%") {
		t.Fatal("the numbers are still shown after hiding them")
	}
	if h.app.statusActionVisible("resource-usage") {
		t.Fatal("the choice to hide was not kept")
	}
}

func TestNothingIsShownBeforeTheFirstAverage(t *testing.T) {
	h := menuTestApp(t)
	resourceUsage.Set(nil)
	h.refresh()
	for _, text := range h.texts() {
		if strings.HasPrefix(text, "CPU ") || strings.HasPrefix(text, "RAM ") {
			t.Fatalf("a reading is shown before one was measured: %q", text)
		}
	}
}

func TestResourceSampleUpdatesOnlyTheReadout(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	h.press(t, sectionKeys[sectionGraph])
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000})
	h.tester.Advance(time.Second)
	before := uiRevision().Peek()

	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 310_000_000})
	h.tester.Frame()
	if !h.tester.HasText("CPU 3% · RAM 310.0 MB") {
		t.Fatal("the latest RAM sample did not reach the readout")
	}
	if got := uiRevision().Peek(); got != before {
		t.Fatalf("the resource sample advanced the app revision from %d to %d", before, got)
	}
	requireClean(t, h.tester)
}

// Clicking the readout opens the memory details: where the app's memory is.
func TestClickingTheMemoryReadoutShowsWhereTheMemoryIs(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000, TotalBytes: 16 << 30})
	h.refresh()
	if err := h.tester.Click("CPU 3% · RAM 300.0 MB"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the measurement", func() bool { return h.app.memoryDetails.data != nil && !h.app.memoryDetails.loading })
	h.refresh()
	for _, want := range []string{"Memory details", "Held by the app", "Go heap, live data", "Go heap, freed but not yet returned",
		"Thread stacks", "Everything else (graphics, runtime)", "Return idle memory"} {
		if !h.tester.HasText(want) {
			t.Errorf("the panel has no %q: %q", want, h.texts())
		}
	}
	details := h.app.memoryDetails.data
	if details.HeapLive == 0 || details.Held == 0 || details.Goroutines == 0 {
		t.Fatalf("the measurement is empty: %+v", details)
	}
	if h.tester.HasText("Biggest allocations in use, by the code that made them") {
		t.Fatal("the panel still lists allocation sites")
	}
}

// Pointing at the readout does not open the memory details; only a click does.
// The readout has no tooltip of its own.
func TestPointingAtTheMemoryReadoutDoesNotOpenTheDetails(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000, TotalBytes: 16 << 30})
	h.refresh()
	spot, found := h.tester.Find("CPU 3% · RAM 300.0 MB")
	if !found {
		t.Fatalf("no readout: %q", h.texts())
	}
	h.tester.MoveTo(ui.Point{X: spot.X + spot.W/2, Y: spot.Y + spot.H/2})
	h.refresh()
	if h.app.memoryDetails.open || h.app.memoryDetails.loading {
		t.Fatalf("pointing at the readout opened or started the memory details: %q", h.texts())
	}
	for _, text := range h.texts() {
		if strings.Contains(text, "Click for details") || strings.Contains(text, "git processes started by the app") {
			t.Fatalf("the readout still has its tooltip: %q", text)
		}
	}
}

// While this tab builds its code search index the panel says what the build
// holds; once the build ends that section is gone, not left at zero.
func TestMemoryPanelShowsTheIndexBuildOnlyWhileItRuns(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000, TotalBytes: 16 << 30})
	progress := &codeSearchBuildProgress{}
	h.app.code.searchIndex.progress = progress
	progress.begin(10)
	progress.advance()
	progress.advance()
	progress.advance()
	h.refresh()
	if err := h.tester.Click("CPU 3% · RAM 300.0 MB"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the measurement", func() bool { return h.app.memoryDetails.data != nil && !h.app.memoryDetails.loading })
	h.refresh()
	for _, want := range []string{"Search index build (temporary)", "Held by the build", "Files processed", "3 / 10",
		"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears."} {
		if !h.tester.HasText(want) {
			t.Errorf("the panel has no %q while the index builds: %q", want, h.texts())
		}
	}

	progress.end()
	h.refresh()
	for _, gone := range []string{"Search index build (temporary)", "Held by the build", "Files processed"} {
		if h.tester.HasText(gone) {
			t.Errorf("the panel still shows %q after the build ended", gone)
		}
	}
}

func TestIndexBuildMemoryIsTheHeapGrowthSinceItBegan(t *testing.T) {
	var progress *codeSearchBuildProgress
	if progress.building() || progress.held(1<<30) != 0 {
		t.Fatal("no build means no memory held")
	}
	progress = &codeSearchBuildProgress{}
	if progress.building() {
		t.Fatal("a build that has not begun is not building")
	}
	progress.begin(5)
	if !progress.building() {
		t.Fatal("a begun build is building")
	}
	base := progress.baseline.Load()
	if got := progress.held(base + 5<<20); got != 5<<20 {
		t.Fatalf("held = %d, want 5 MiB over the baseline", got)
	}
	if progress.held(base/2) != 0 {
		t.Fatal("a heap below the baseline holds nothing for the build")
	}
	progress.end()
	if progress.building() {
		t.Fatal("an ended build is not building")
	}
}

// With the panel open the figures are measured again every second, so they
// follow what the app does instead of showing the moment it was opened.
func TestMemoryPanelMeasuresAgainEverySecondWhileOpen(t *testing.T) {
	h := menuTestApp(t)
	defer resourceUsage.Set(nil)
	defer setResourceReadoutVisible(true)
	setResourceReadoutVisible(true)
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000, TotalBytes: 16 << 30})
	h.refresh()
	if err := h.tester.Click("CPU 3% · RAM 300.0 MB"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the first measurement", func() bool { return h.app.memoryDetails.data != nil && !h.app.memoryDetails.loading })
	first := h.app.memoryDetails.data.At
	h.waitFor(t, "the next measurement a second later", func() bool {
		h.refresh()
		data := h.app.memoryDetails.data
		return data != nil && data.At.After(first)
	})
	// Measuring again under the figures on screen shows no spinner.
	if h.tester.HasText("Measuring…") {
		t.Fatal("a repeated measurement showed the loading spinner")
	}
}

// Hiding the readout closes the panel and ends the measuring that hangs from
// it; showing it again wakes the monitor once.
func TestHidingTheReadoutStopsTheMeasuring(t *testing.T) {
	defer setResourceReadoutVisible(true)
	setResourceReadoutVisible(true)
	for len(resourceReadoutWake) > 0 {
		<-resourceReadoutWake
	}
	setResourceReadoutVisible(true)
	if len(resourceReadoutWake) != 0 {
		t.Fatal("a readout that was never hidden must not wake the monitor")
	}
	setResourceReadoutVisible(false)
	if !resourceReadoutHidden.Load() {
		t.Fatal("hiding the readout did not stop the monitor")
	}
	setResourceReadoutVisible(true)
	if resourceReadoutHidden.Load() || len(resourceReadoutWake) != 1 {
		t.Fatalf("showing the readout must wake the sleeping monitor once, queued %d", len(resourceReadoutWake))
	}
	<-resourceReadoutWake

	h := menuTestApp(t)
	h.app.memoryDetails.open = true
	h.app.settings.HiddenStatusActions = setToolbarActionVisible(h.app.settings.HiddenStatusActions, statusToolbarActions, "resource-usage", false)
	h.app.followMemoryDetails()
	if h.app.memoryDetails.open || h.app.memoryDetails.followPending {
		t.Fatal("the panel kept measuring after the readout was hidden")
	}
}
