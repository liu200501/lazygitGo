package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fileMutationPhase uint8

const (
	fileMutationIdle fileMutationPhase = iota
	fileMutationChecking
	fileMutationUpdating
)

type fileMutationState struct {
	serial uint64
	phase  fileMutationPhase
}

func (a *app) beginFileMutation() uint64 {
	a.fileMutation.serial++
	a.fileMutation.phase = fileMutationChecking
	return a.fileMutation.serial
}

// acceptFileMutation is invoked by a recovery worker only after its read-only
// checks succeed and immediately before its first durable state change.
// App-owned state transitions still run exclusively on the UI thread. The
// serial and phase checks deliberately do not consult shared actionBusy:
// unrelated background loads may clear it while this accepted mutation runs.
func (a *app) acceptFileMutation(serial, generation uint64) {
	a.update(func() {
		if serial != a.fileMutation.serial || generation != a.generation ||
			a.fileMutation.phase != fileMutationChecking {
			return
		}
		a.fileMutation.phase = fileMutationUpdating
	})
}

// finishFileMutation releases the indicator for both successful and failed
// writes, including when core verification or snapshot publication fails.
// finishFileMutationAsync is the worker's panic/failure safety net. It uses
// the originating repository generation so closing a repository never lets an
// older callback clear a newer mutation's state.
func (a *app) finishFileMutationAsync(serial, generation uint64) {
	a.update(func() {
		if generation == a.generation {
			a.finishFileMutation(serial)
		}
	})
}

func (a *app) finishFileMutation(serial uint64) {
	if a.fileMutation.serial == serial {
		a.fileMutation.phase = fileMutationIdle
	}
}

func (a *app) fileMutationIndicator() {
	ui.DynamicOn(live(func() bool { return a.fileMutation.phase != fileMutationIdle }), func(busy bool) {
		if !busy {
			return
		}
		updating := func() bool { return a.fileMutation.phase == fileMutationUpdating }
		label := live(func() string {
			if updating() {
				return tr("Updating file list…")
			}
			return tr("Checking recovery…")
		})
		hint := live(func() string {
			if updating() {
				return tr("Saving changes and refreshing the file list")
			}
			return tr("Verifying saved recovery data before staging")
		})
		color := s.Dynamic(func() s.Attr {
			trackUI()
			if updating() {
				return s.TextColor(s.Palette.Warning)
			}
			return s.TextColor(s.Palette.TextMuted)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Tooltip(hint).Children(func() {
			ui.Spinner().Label(label).Style(color)
			ui.Text(label).Style(color, smallText(1), s.SingleLine(true), s.MaxWidth(128)).Tooltip(hint)
		})
	})
}
