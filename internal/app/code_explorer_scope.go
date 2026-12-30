package app

import "slices"

// The explorer owns its own scope. The workspace list remains intact for
// content search, indexing and the command palette.
type explorerScopeState struct {
	scope    editorScope
	paths    []string
	previous []string
	loading  bool
}

type explorerComparison struct {
	version uint64
	head    string
	paths   []string
	ready   bool
}

func (a *app) setExplorerScope(scope editorScope) {
	a.code.explorer = explorerScopeState{scope: scope}
	a.invalidateExplorerFilter()
	a.syncExplorerScope()
	a.syncCodeTree()
}

func (a *app) invalidateExplorerFilter() {
	cache := &a.code.filterCache
	if cache.cancel != nil {
		cache.cancel.Store(true)
	}
	*cache = codeFilterCache{seq: cache.seq + 1}
	a.code.treeDirty = true
}

func (a *app) syncExplorerScope() {
	e := &a.code.explorer
	if e.scope == scopeMain || a.code.scope == scopeMain {
		a.syncMainScope()
	} else {
		a.code.mainScope = nil
	}
	switch e.scope {
	case scopeWorkspace:
		return
	case scopeMain:
		e.loading = a.code.mainScope == nil || !a.code.mainScope.ready
		if !e.loading && !slices.Equal(e.paths, a.code.mainScope.paths) {
			e.paths = a.code.mainScope.paths
			a.invalidateExplorerFilter()
		}
	default:
		// Compare in source order so ordinary UI updates need no sorting.
		files := a.snapshot.Files
		if e.scope == scopeOpen || e.scope == scopeBookmarked {
			files = a.scopedEditorFiles(e.scope)
		}
		n := 0
		changed := false
		for _, f := range files {
			if f.Deleted || !a.matchesEditorScope(f, e.scope) {
				continue
			}
			if n >= len(e.previous) || e.previous[n] != f.Path {
				changed = true
			}
			n++
		}
		if !changed && n == len(e.previous) {
			return
		}
		e.previous = make([]string, 0, n)
		for _, f := range files {
			if !f.Deleted && a.matchesEditorScope(f, e.scope) {
				e.previous = append(e.previous, f.Path)
			}
		}
		paths := slices.Clone(e.previous)
		slices.Sort(paths)
		e.paths = slices.Compact(paths)
		a.invalidateExplorerFilter()
	}
}

func (a *app) syncMainScope() {
	if !a.code.filesLoaded || a.code.filesLoading {
		return
	}
	if old := a.code.mainScope; old != nil && old.version == a.code.filesVersion && old.head == a.snapshot.HeadHash {
		return
	}
	req := &explorerComparison{version: a.code.filesVersion, head: a.snapshot.HeadHash}
	a.code.mainScope = req
	ctx := a.repositoryWork.Context()
	reader, _ := a.session.(editorCompareReader)
	go func() {
		defer a.recoverBackground()
		paths, err := editorMainPaths(ctx, reader)
		slices.Sort(paths)
		a.update(func() {
			if a.code.mainScope != req || ctx.Err() != nil {
				return
			}
			if err != nil {
				if a.code.scope == scopeMain {
					a.code.scope = scopeWorkspace
					a.beginCodeSearch()
				}
				if a.code.explorer.scope == scopeMain {
					a.setExplorerScope(scopeWorkspace)
				}
				a.notifyError(err)
				return
			}
			req.paths = slices.Compact(paths)
			req.ready = true
			a.syncExplorerScope()
		})
	}()
}
