package app

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

// Reads live on the UI thread until their results are applied. When the
// scheduler is full only the request is retained, without a waiting goroutine.
type wbRead struct {
	key, path         string
	status, submitted bool
	priority          workbench.Priority
}

func (w *workbenchState) readPriority(path string) workbench.Priority {
	if priority, ok := w.front[path]; ok {
		return priority
	}
	return workbench.PriorityBackground
}

// Before the first layout, start with a small page. Once the table has
// geometry use its actual rows, including results reached by scrolling.
func (a *app) updateWorkbenchViewport(w *workbenchState) {
	first, last := w.list.Visible()
	if w.front != nil && first == w.firstVisible && last == w.lastVisible {
		return
	}
	w.firstVisible, w.lastVisible = first, last
	if w.front == nil {
		w.front = map[string]workbench.Priority{}
	} else {
		clear(w.front)
	}
	items := w.nodes()
	if last <= first {
		first, last = 0, 20
	}
	mark := func(k workbenchKey, p workbench.Priority) {
		r, ok := w.repoAt(k.repo)
		if !ok {
			return
		}
		w.front[r.Path] = p
		// Only promote work already requested. A closed linked checkout
		// still does not get a status read.
		if k.kind == wbWorktree {
			w.front[k.name] = p
		}
		for i := range r.Worktrees {
			wt := &r.Worktrees[i]
			if wt.Main {
				w.front[wt.Path] = p
				break
			}
		}
	}
	for i := max(0, first); i < min(last, len(items)); i++ {
		mark(items[i].key, workbench.PriorityVisible)
	}
	mark(w.currentKey(), workbench.PrioritySelected)
	if len(w.reads) == 0 {
		return
	}
	for path, p := range w.front {
		a.promoteWorkbenchRead(w, w.reads["repo:"+path], p)
		a.promoteWorkbenchRead(w, w.reads["wt:"+path], p)
	}
}

func (a *app) queueWorkbenchRepo(path string, priority workbench.Priority) {
	w := a.workbench
	if priority < workbench.PriorityBackground {
		if i := w.repoIndexByPath(path); i >= 0 {
			w.repos[i].Meta.Refreshing = true
		}
	}
	a.queueWorkbenchRead(w, "repo:"+path, path, false, priority)
}

func (a *app) queueWorkbenchStatus(path string, priority workbench.Priority) {
	w := a.workbench
	if priority < workbench.PriorityBackground {
		if _, wt := w.findWorktreeByPath(path); wt != nil {
			wt.Status.Refreshing = true
		}
	}
	a.queueWorkbenchRead(w, "wt:"+path, path, true, priority)
}

func (a *app) queueWorkbenchRead(w *workbenchState, key, path string, status bool, p workbench.Priority) {
	if w.reads == nil {
		w.reads = map[string]*wbRead{}
	}
	p = min(p, w.readPriority(path))
	if r := w.reads[key]; r != nil {
		a.promoteWorkbenchRead(w, r, p)
		return
	}
	r := &wbRead{key: key, path: path, status: status, priority: p}
	w.reads[key] = r
	if !a.submitWorkbenchRead(w, r) {
		w.waiting = append(w.waiting, r)
	}
}

func (a *app) promoteWorkbenchRead(w *workbenchState, r *wbRead, p workbench.Priority) {
	if r == nil || r.priority <= p {
		return
	}
	r.priority = p
	if r.submitted {
		w.sched.Promote(r.key, p)
	} else {
		a.submitWorkbenchRead(w, r)
	}
}

func (a *app) submitWorkbenchRead(w *workbenchState, r *wbRead) bool {
	git := w.git
	timeout := workbenchRepoTimeout
	if r.status {
		timeout = workbenchStatusTimeout
	}
	r.submitted = w.sched.Submit(workbench.Job{Key: r.key, Priority: r.priority, Timeout: timeout, Run: func(ctx context.Context, gen uint64) {
		defer a.recoverBackground()
		var data workbench.RepoData
		var status workbench.Status
		var err error
		if r.status {
			status, err = git.ReadStatus(ctx, r.path)
		} else {
			data, err = git.ReadRepo(ctx, r.path)
		}
		a.update(func() {
			if w.reads[r.key] != r || !a.workbenchCurrent(w, gen) {
				return
			}
			delete(w.reads, r.key)
			a.refillWorkbenchReads(w)
			if r.status {
				a.finishWorkbenchStatus(w, gen, r.path, status, err)
			} else {
				a.finishWorkbenchRepo(w, gen, r.path, data, err)
			}
		})
	}})
	return r.submitted
}

func (a *app) refillWorkbenchReads(w *workbenchState) {
	for len(w.waiting) > 0 {
		r := w.waiting[0]
		if w.reads[r.key] == r && !r.submitted && !a.submitWorkbenchRead(w, r) {
			return
		}
		w.waiting[0] = nil
		w.waiting = w.waiting[1:]
	}
	w.waiting = nil
}

func (w *workbenchState) cancelRead(key string) {
	if r := w.reads[key]; r != nil {
		delete(w.reads, key)
		if r.submitted {
			w.sched.Cancel(key)
		}
	}
}
