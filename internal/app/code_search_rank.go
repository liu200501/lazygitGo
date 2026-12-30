package app

import (
	"maps"
	"path"

	"github.com/FleetingEcho/flit"
)

func (a *app) searchRanking() *flit.Ranking {
	s := &a.code
	r := &flit.Ranking{Order: s.searchOrder, Active: s.active, Boost: make(map[string]int)}
	if r.Order == flit.ByModified && s.searchIndex.live == nil {
		r.Order = flit.ByPath
	}
	if r.Order != flit.ByRelevance {
		return r
	}
	if s.active != "" {
		r.Folder = path.Dir(s.active)
	}
	for i := range s.columnCount() {
		for _, p := range s.columnAt(i).tabs {
			r.Boost[p] = 5
		}
	}
	for _, loc := range s.back[max(0, len(s.back)-12):] {
		r.Boost[loc.path] = 8
	}
	for _, p := range s.searchSaved {
		r.Boost[p] = 8
	}
	for _, f := range a.snapshot.Files {
		r.Boost[f.Path] = min(15, r.Boost[f.Path]+6)
	}
	r.Boost[s.active] = 15
	return r
}

// Sorting a finished search only needs its immutable result slice. Keep the
// current list visible until the worker has built the new rows.
func (a *app) setSearchOrder(order flit.Order) {
	s := &a.code
	if order == s.searchOrder {
		return
	}
	s.searchOrder = order
	if s.searchRunning || s.searchHasMore {
		a.beginCodeSearch()
		return
	}
	if len(s.searchResults) < 2 {
		return
	}
	o := s.searchSubmittedOptions
	o.Live = s.searchIndex.live
	o.Rank = a.searchRanking()
	token, revision := s.searchToken, s.searchCollapsedSeq
	results, collapsed := s.searchResults, maps.Clone(s.searchCollapsed)
	go func() {
		defer a.recoverBackground()
		matches := flit.Rank(results, o)
		rows := buildCodeSearchRows(matches, collapsed)
		a.updateChanged(func() bool {
			if token != s.searchToken || order != s.searchOrder {
				return false
			}
			if revision != s.searchCollapsedSeq {
				rows = buildCodeSearchRows(matches, s.searchCollapsed)
			}
			s.searchResults, s.searchRows = matches, rows
			s.searchSelected = 0
			a.syncCodeSearchSelection("")
			s.searchList.ScrollIntoView(0)
			return a.workspaceTab == sectionCode
		})
	}()
}
