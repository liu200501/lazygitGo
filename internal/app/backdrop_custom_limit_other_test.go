//go:build !windows

package app

import "testing"

func TestPeakOfStatus(t *testing.T) {
	if got := peakOfStatus("Name:\tapp\nVmPeak:\t 9000 kB\nVmHWM:\t  1234 kB\nVmRSS:\t 1000 kB\n"); got != 1234<<10 {
		t.Errorf("read %d", got)
	}
	if got := peakOfStatus("Name:\tapp\n"); got != 0 {
		t.Errorf("without it: %d", got)
	}
	if mostMemoryUsed() <= 0 {
		t.Error("nothing is known of this process")
	}
}
