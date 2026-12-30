package app

import (
	"context"
	"slices"
	"weak"

	"github.com/FleetingEcho/flit"
	"github.com/egoist/mygo/ui/editor"
)

// Retain only identity and version after the worker releases its immutable
// snapshots. Closing a tab must not keep the buffer alive through search.
type searchBufferVersion struct {
	buffer  weak.Pointer[editor.Buffer]
	version uint64
}

func (v searchBufferVersion) current(d *codeDocument) bool {
	return codeDocumentModified(d) && v.buffer.Value() == d.state.Buffer && v.version == d.state.Buffer.Version()
}

type searchBuffers map[string]editor.Snapshot

func (a *app) captureSearchBuffers(o flit.Options) searchBuffers {
	s := &a.code
	s.searchVersions = nil
	if s.scope >= scopeAdded {
		return nil
	}
	var snapshots searchBuffers
	for _, name := range s.allTabs() {
		d := s.documents[name]
		if !codeDocumentModified(d) || !o.PathIncluded(codePathLabel(name)) {
			continue
		}
		if isScratchCodePath(name) {
			if !isUntitledCodePath(name) && !isExternalCodePath(name) {
				continue
			}
			if s.scope != scopeWorkspace && s.scope != scopeOpen && s.scope != scopeTags || o.File != "" || o.Folder != "" {
				continue
			}
		}
		if snapshots == nil {
			snapshots = make(searchBuffers)
			s.searchVersions = make(map[string]searchBufferVersion)
		}
		buf := d.state.Buffer
		snap := buf.Snapshot()
		snapshots[name] = snap
		s.searchVersions[name] = searchBufferVersion{weak.Make(buf), snap.Version()}
		if o.Rank != nil {
			o.Rank.Boost[name] = min(15, o.Rank.Boost[name]+8)
		}
	}
	return snapshots
}

// Narrow path-based scopes before excluding shadowed files from the disk
// reader. An empty edited buffer still shadows the old file.
func (b searchBuffers) selectScope(paths []string, scope editorScope) {
	if len(b) == 0 || scope == scopeWorkspace || scope == scopeOpen || scope == scopeTags {
		return
	}
	allowed := make(map[string]bool, len(b))
	for _, p := range paths {
		if _, ok := b[p]; ok {
			allowed[p] = true
		}
	}
	for p := range b {
		if !allowed[p] {
			delete(b, p)
		}
	}
}

func (b searchBuffers) diskPaths(paths []string) []string {
	if len(b) == 0 {
		return paths
	}
	return slices.DeleteFunc(paths, func(p string) bool { _, ok := b[p]; return ok })
}

func (b searchBuffers) search(ctx context.Context, o flit.Options) ([]flit.Match, error) {
	if len(b) == 0 {
		return nil, nil
	}
	expr, err := o.RegularExpression()
	if err != nil {
		return nil, err
	}
	var out []flit.Match
	for name, snap := range b {
		for i, n := 0, snap.LineCount(); i < n; i++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			line := snap.Line(i)
			if i == n-1 && line == "" {
				break
			}
			flit.VisitMatches(ctx, line, o, expr, flit.AllResults, func(column, _ int, _ []int) {
				out = append(out, flit.Match{Path: name, Line: i + 1, Column: column + 1, Text: flit.Snippet(line, column)})
			})
		}
	}
	return out, nil
}

func (a *app) searchBufferResultsCurrent() bool {
	last := ""
	for _, m := range a.code.searchResults {
		if m.Path == last {
			continue
		}
		last = m.Path
		v, wasDirty := a.code.searchVersions[m.Path]
		d := a.code.documents[m.Path]
		if wasDirty && !v.current(d) || !wasDirty && (codeDocumentModified(d) || isScratchCodePath(m.Path)) {
			a.code.searchReplaceError = tr("Open files changed. Search again before replacing.")
			return false
		}
	}
	return true
}

func (a *app) onlyBufferMatches() bool {
	for _, m := range a.code.searchResults {
		if _, ok := a.code.searchVersions[m.Path]; !ok {
			return false
		}
	}
	return true
}
