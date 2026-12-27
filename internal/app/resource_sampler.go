package app

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
)

// The numbers on screen are the last second's, and are read again every second.
const (
	resourceSampleEvery  = time.Second
	resourcePublishEvery = time.Second
)

// resourceSnapshot is what the status bar shows: the app's use over the last
// second, git processes it started included.
type resourceSnapshot struct {
	// CPUPercent is the share of the whole machine, 100 meaning every core.
	CPUPercent float64
	HaveCPU    bool
	RSSBytes   uint64
	// TotalBytes is the machine's memory, 0 when unknown.
	TotalBytes uint64
}

// resourceUsage is published on the UI thread and followed by the status bar.
var resourceUsage = ui.NewSignal[*resourceSnapshot](nil)

// resourceReadoutHidden is set while the status bar's CPU and memory readout is
// hidden. The monitor still measures, for the overload guard, and shows nothing.
var resourceReadoutHidden atomic.Bool

// resourceCardShown is set while the card beside the terminals shows it.
var resourceCardShown atomic.Bool

// resourceReadoutOff says the readout is nowhere on screen.
func resourceReadoutOff() bool { return resourceReadoutHidden.Load() && !resourceCardShown.Load() }

// setResourceReadoutVisible records whether the readout is shown.
func setResourceReadoutVisible(visible bool) { resourceReadoutHidden.Store(!visible) }

// applyResourceReadout passes the readout's settings to the monitor.
func applyResourceReadout(settings appSettings) {
	setResourceReadoutVisible(toolbarActionVisible(settings.HiddenStatusActions, "resource-usage"))
	resourceLive.Store(settings.ResourceRefresh == resourceRefreshLive)
}

type resourceReading struct {
	at         time.Time
	cpuSeconds float64
	rss        uint64
}

// resourceAverager keeps the readings of the last resourcePublishEvery.
type resourceAverager struct {
	readings []resourceReading
}

func (r *resourceAverager) add(reading resourceReading) {
	r.readings = append(r.readings, reading)
	cut := 0
	for cut < len(r.readings)-1 && reading.at.Sub(r.readings[cut+1].at) >= resourcePublishEvery {
		cut++
	}
	r.readings = r.readings[cut:]
}

// average is the CPU used between the first and last reading, as a share of
// cpus cores, and the mean memory.
func (r *resourceAverager) average(cpus int, total uint64) resourceSnapshot {
	snapshot := resourceSnapshot{TotalBytes: total}
	if len(r.readings) == 0 {
		return snapshot
	}
	var sum uint64
	for _, reading := range r.readings {
		sum += reading.rss
	}
	snapshot.RSSBytes = sum / uint64(len(r.readings))
	first, last := r.readings[0], r.readings[len(r.readings)-1]
	if elapsed := last.at.Sub(first.at).Seconds(); elapsed > 0 && cpus > 0 && last.cpuSeconds >= first.cpuSeconds {
		snapshot.CPUPercent = (last.cpuSeconds - first.cpuSeconds) / elapsed / float64(cpus) * 100
		snapshot.HaveCPU = true
	}
	return snapshot
}
