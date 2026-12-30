package app

import (
	"context"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// latestChange is the last staging, discard or stash of this session. Ctrl+Z means
// that one: when the journal holds no record of it, Undo must say so instead of
// quietly offering an older, unrelated action.
type latestChange struct {
	title      string
	at         int64
	head       string
	generation uint64
	// stashed marks a change that is not lost but waits in the stash.
	stashed bool
}

// noteLatestChange remembers a change that has just been made.
func (a *app) noteLatestChange(title string) {
	at := a.actionStarted
	if at.IsZero() {
		at = time.Now()
	}
	a.latestChange = latestChange{title: title, at: at.Unix(), head: a.snapshot.HeadHash, generation: a.generation}
}

// unrecordedChange is the latest change when no record of it exists, so that
// Undo cannot reverse it. A commit or checkout since then is the newer action.
func (a *app) unrecordedChange() (latestChange, bool) {
	change := a.latestChange
	if change.title == "" || change.generation != a.generation || change.head != a.snapshot.HeadHash {
		return latestChange{}, false
	}
	if slices.ContainsFunc(a.snapshot.Operations, func(record repository.OperationRecord) bool { return record.CreatedAt >= change.at }) {
		return latestChange{}, false
	}
	return change, true
}

// beginUndoableActionMessage is beginRepositoryActionMessage for a change that
// Ctrl+Z reverses: its notice carries the Undo button.
func (a *app) beginUndoableActionMessage(message, keepPath string, action func(context.Context, repository.Session) error, onSuccess func()) {
	a.actionUndoable = true
	a.beginRepositoryActionMessage(message, keepPath, action, onSuccess)
	a.actionUndoable = false
}

// beginStashActionMessage is beginRepositoryActionMessage for a change that
// moves work into the stash, which the Stash page and not Undo brings back.
func (a *app) beginStashActionMessage(message, keepPath string, action func(context.Context, repository.Session) error, onSuccess func()) {
	a.beginRepositoryActionMessage(message, keepPath, action, func() {
		a.noteLatestChange(message)
		a.latestChange.stashed = true
		if onSuccess != nil {
			onSuccess()
		}
	})
}

// explain says why Undo does not reach the change.
func (c latestChange) explain() string {
	if c.stashed {
		return tr("Your latest change is in the stash. Restore it from the Stash page.")
	}
	return trf("Your latest change was not recorded and cannot be undone: %s", c.title)
}
