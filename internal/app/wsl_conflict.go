package app

import (
	"context"
	"sync"
	"time"

	"github.com/FleetingEcho/flit"
)

// A repository inside WSL is local, but saving a conflict there runs wsl.exe
// for the recovery record's Git commands and for the file's permissions, which
// takes seconds. Those saves run on a worker, as SSH saves do.

// isWSLConflictRoot is a seam for tests on a plain local folder.
var isWSLConflictRoot = flit.IsWSL

// conflictShutdownWait bounds how long closing waits for a save in flight.
const conflictShutdownWait = 30 * time.Second

// conflictSavesInBackground reports whether saving the open conflict has to be
// kept off the UI thread.
func (a *app) conflictSavesInBackground() bool {
	return a.location.IsRemote() || isWSLConflictRoot(a.snapshot.Root)
}

// localConflictWrite is one background save of a local conflict. Text typed
// while it runs is queued here and written by the same worker, so it reaches
// the file even when the pane is left or the app closes first.
type localConflictWrite struct {
	state    *conflictState
	filename string
	write    func(string, []byte) error
	done     chan struct{}

	mu      sync.Mutex
	next    *localConflictText
	sealed  bool
	version uint64 // the newest version handed to the job

	// late is text that arrived after the worker stopped taking more. Only the
	// UI thread uses it.
	late *localConflictText
}

type localConflictText struct {
	content string
	version uint64
}

// take returns the queued text, or seals the job when there is none.
func (j *localConflictWrite) take() (localConflictText, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.next == nil {
		j.sealed = true
		return localConflictText{}, false
	}
	text := *j.next
	j.next = nil
	return text, true
}

func (j *localConflictWrite) queue(text localConflictText) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.version = text.version
	if j.sealed {
		j.late = &text
		return
	}
	j.next = &text
}

// queueConflictEdits hands text typed during a local save to its worker. A
// locked view belongs to a pick, whose text replaces the editor's.
func (a *app) queueConflictEdits() {
	state, view, job := a.conflictState, a.conflictView, a.conflictWrite
	if job == nil || job.state != state || view.ReadOnly || view.Buffer.Version() == job.version {
		return
	}
	state.adoptText(view.Buffer.String())
	a.invalidateConflictRead()
	job.queue(localConflictText{content: state.text(), version: view.Buffer.Version()})
}

// startConflictRecoveryWrite saves a pick, undo or reset in the background,
// after the recovery record for the file as it stands is archived.
func (a *app) startConflictRecoveryWrite(state *conflictState, content string, done func(error)) bool {
	if a.location.IsRemote() {
		return a.startRemoteConflictRecoveryWrite(state, content, done)
	}
	return a.startLocalConflictWrite(state, content, 0, a.localConflictRecovery(state.path), func(_ uint64, err error) {
		a.refreshFileRecoveries()
		done(err)
	})
}

// localConflictRecovery wraps a write of path in its durable recovery record.
// It pins the session, and is not cancelled with the repository's other work:
// a save the user made must still land when they switch away or close.
func (a *app) localConflictRecovery(path string) func(func() error) error {
	session, ctx := a.session, context.WithoutCancel(a.repositoryWork.Context())
	return func(write func() error) error {
		return runFileRecoveryMutation(ctx, session, path, write)
	}
}

// startLocalConflictWrite runs one save, inside an optional recovery envelope,
// on a worker. done runs on the UI thread while the pane still shows state, and
// is told the newest editor version that reached the file.
func (a *app) startLocalConflictWrite(state *conflictState, content string, version uint64,
	envelope func(func() error) error, done func(uint64, error)) bool {
	if state == nil || state.remoteSave.running {
		return false
	}
	job := &localConflictWrite{
		state: state, filename: a.workingFilePath(state.path), write: writeWorkingFile,
		done: make(chan struct{}), version: version,
	}
	previous := a.conflictWrite
	a.conflictWrite = job
	generation := a.generation
	save := &state.remoteSave
	save.sequence++
	sequence := save.sequence
	save.running = true
	save.version = version
	// Hunk buttons and Mark resolved wait for the file. A typed save may start
	// during another action, whose flag is then not this save's to clear.
	ownsBusy := !a.actionBusy
	a.actionBusy = true

	go func() {
		defer a.recoverBackground()
		defer close(job.done)
		if previous != nil {
			<-previous.done
		}
		write := func() error { return job.write(job.filename, []byte(content)) }
		var err error
		if envelope == nil {
			err = write()
		} else {
			err = envelope(write)
		}
		written := version
		// After a failure nothing more is written: the newer text stays in the
		// editor, and its save archives the recovery record first.
		for err == nil {
			text, ok := job.take()
			if !ok {
				break
			}
			if err = job.write(job.filename, []byte(text.content)); err == nil {
				written = text.version
			}
		}
		a.updateChanged(func() bool {
			if generation != a.generation || sequence != save.sequence {
				save.invalidate()
				return false
			}
			save.running = false
			if ownsBusy {
				a.actionBusy = false
			}
			if a.conflictState != state {
				return a.finishLeftConflictWrite(job, err)
			}
			done(written, err)
			return true
		})
	}()
	return true
}

// finishLeftConflictWrite completes a save whose pane was replaced.
func (a *app) finishLeftConflictWrite(job *localConflictWrite, err error) bool {
	if err != nil {
		a.notify("error", "Could not save the file", safeError(err))
		return true
	}
	if late := job.late; late != nil {
		job.late = nil
		a.startLocalConflictWrite(job.state, late.content, late.version, nil, func(uint64, error) {})
		return true
	}
	a.rereadConflict(job.state.path)
	return true
}

// rereadConflict reads the file again when it was reopened while a save of it
// was still on its way, so the new pane does not keep the older text.
func (a *app) rereadConflict(path string) {
	if a.conflictState == nil || a.conflictState.path != path {
		return
	}
	for _, file := range a.snapshot.Files {
		if file.Path == path && file.HasMergeConflicts {
			a.invalidateConflictRead()
			a.requestConflictFileMode(file, a.diffGeneration, true)
			return
		}
	}
}

// waitConflictWrite blocks until the local save in flight is on disk. It is
// for closing, when no later frame would deliver its completion.
func (a *app) waitConflictWrite() {
	job := a.conflictWrite
	if job == nil {
		return
	}
	select {
	case <-job.done:
	case <-time.After(conflictShutdownWait):
		a.commandLog.Note(tr("The command did not stop in time; shutdown reached its wait limit."))
		return
	}
	if late := job.late; late != nil {
		job.late = nil
		if err := job.write(job.filename, []byte(late.content)); err != nil {
			a.commandLog.Note(safeError(err))
		}
	}
}
