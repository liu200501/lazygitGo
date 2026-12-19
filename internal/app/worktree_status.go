package app

import (
	"context"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Linked worktree status belongs to the view that requested it. Keeping the
// result separate lets quiet refresh compare repository snapshots without
// mistaking an on-demand read for a change to the repository.
type worktreeStatusRead struct {
	source   []repository.Worktree
	path     string // empty for the Worktrees list, or the selected agent task's path
	statuses map[worktreeStatusKey]repository.Worktree
	rows     []repository.Worktree
	cancel   context.CancelFunc
	err      string
}

type worktreeStatusKey struct{ path, head, branch string }

func statusKey(w repository.Worktree) worktreeStatusKey {
	return worktreeStatusKey{w.Path, w.Head, w.Branch}
}

// Keep current metadata (lock, name, etc.) and overlay only what the status
// reader supplies. The branch matters for divergence even at the same HEAD.
func (read *worktreeStatusRead) applyStatuses(rows []repository.Worktree) []repository.Worktree {
	if len(read.statuses) == 0 {
		return rows
	}
	result := slices.Clone(rows)
	for i := range result {
		w := &result[i]
		if status, ok := read.statuses[statusKey(*w)]; ok && w.StatusDeferred && !w.Missing {
			w.StatusDeferred = status.StatusDeferred
			w.Staged, w.Modified, w.Untracked = status.Staged, status.Modified, status.Untracked
			w.Ahead, w.Behind = status.Ahead, status.Behind
			w.LastCommitAt, w.LastSubject = status.LastCommitAt, status.LastSubject
		}
	}
	return result
}

func (a *app) clearWorktreeStatuses() {
	if read := a.worktreeStatuses; read != nil && read.cancel != nil {
		read.cancel()
	}
	a.worktreeStatuses = nil
}

func (a *app) displayedWorktrees() []repository.Worktree {
	rows := a.snapshot.Worktrees
	if read := a.worktreeStatuses; read != nil && len(rows) != 0 {
		if &read.source[0] == &rows[0] {
			return read.rows
		}
		// Selection restoration uses the filter before the next frame.
		return read.applyStatuses(rows)
	}
	return rows
}

func (a *app) requestWorktreeStatuses(path string, refresh bool) {
	rows := a.snapshot.Worktrees
	if len(rows) == 0 {
		a.clearWorktreeStatuses()
		return
	}
	previous := a.worktreeStatuses
	sameView := previous != nil && previous.path == path
	if sameView && &previous.source[0] == &rows[0] && (!refresh || previous.cancel != nil) {
		return
	}
	read := &worktreeStatusRead{source: rows, path: path, statuses: make(map[worktreeStatusKey]repository.Worktree)}
	var cached map[worktreeStatusKey]repository.Worktree
	pending := sameView && previous.cancel != nil
	if sameView {
		cached, read.err = previous.statuses, previous.err
	}
	var requested []repository.Worktree
	sameTargets := sameView
	for _, w := range rows {
		if !w.StatusDeferred || w.Missing || (path != "" && w.Path != path) {
			continue
		}
		key := statusKey(w)
		status, known := cached[key]
		if !known {
			sameTargets = false
			status = w
		}
		read.statuses[key] = status
		if refresh || !known || pending {
			requested = append(requested, w)
		}
	}
	read.rows = read.applyStatuses(rows)
	if pending && sameTargets && len(cached) == len(read.statuses) {
		previous.source, previous.rows = rows, read.rows
		return
	}
	a.clearWorktreeStatuses()
	a.worktreeStatuses = read
	reader, ok := a.session.(repository.WorktreeStatusSession)
	if !ok || len(requested) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	read.cancel = cancel
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		filled, err := reader.LoadWorktreeStatuses(ctx, requested)
		a.updateChanged(func() bool {
			defer cancel()
			if ctx.Err() != nil || generation != a.generation || read != a.worktreeStatuses {
				return false
			}
			if err != nil || len(filled) != len(requested) {
				filled = requested
			}
			for _, status := range filled {
				read.statuses[statusKey(status)] = status
			}
			result := read.applyStatuses(read.source)
			message := ""
			if err != nil {
				message = safeError(err)
			}
			// A pending row with the same fields now shows "Status unavailable".
			changed := !slices.Equal(result, read.rows) || message != read.err ||
				slices.ContainsFunc(filled, func(w repository.Worktree) bool { return w.StatusDeferred })
			read.cancel, read.rows, read.err = nil, result, message
			if changed && a.workspaceTab == sectionWorktrees {
				a.syncWorktreeRow()
			}
			return changed
		})
	}()
}

func (a *app) refreshVisibleWorktreeStatuses() {
	switch a.workspaceTab {
	case sectionWorktrees:
		a.requestWorktreeStatuses("", true)
	case sectionAgents:
		if task, ok := a.selectedAgentTask(); ok && task.WorktreePath != "" && !a.agents.review.open {
			a.requestWorktreeStatuses(task.WorktreePath, true)
		}
	}
}

// A status read started before a Git action or ref change can return the old
// divergence. Keep its displayed rows while a read of the new state runs.
func (a *app) refreshWorktreeStatusesAfterMutation() {
	if read := a.worktreeStatuses; read != nil && read.cancel != nil {
		read.cancel()
		read.cancel = nil
	}
	a.refreshVisibleWorktreeStatuses()
}

func (a *app) deferredWorktreeStatusLabel() string {
	read := a.worktreeStatuses
	if read != nil && read.cancel != nil {
		return tr("Loading…")
	}
	return tr("Status unavailable")
}
