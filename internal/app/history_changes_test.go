package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type historyChangesTestSession struct {
	fakeSession
	calls  chan repository.HistoryChangeQuery
	search func(context.Context, func(repository.HistoryChangePage)) (repository.HistoryChangePage, error)
}

func (s historyChangesTestSession) SearchHistoryChanges(ctx context.Context, query repository.HistoryChangeQuery, _ repository.HistoryChangeCursor, publish func(repository.HistoryChangePage)) (repository.HistoryChangePage, error) {
	s.calls <- query
	return s.search(ctx, publish)
}

func TestParseHistoryChangesPalettePreservesSpaces(t *testing.T) {
	tests := []struct {
		name string
		text string
		want repository.HistoryChangeQuery
	}{
		{
			name: "single word",
			text: "changed:parseDate",
			want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "parseDate"},
		},
		{
			name: "space after colon",
			text: "changed: test",
			want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "test"},
		},
		{
			name: "unquoted words and filters",
			text: `changed: timeout = 30 branch:main path:"a folder"`,
			want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "timeout = 30", Ref: "main", Path: "a folder"},
		},
		{
			name: "quoted words and filters",
			text: `changed:"timeout = 30" branch:main path:"a folder"`,
			want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "timeout = 30", Ref: "main", Path: "a folder"},
		},
		{name: "runs of spaces", text: "changed: a  =   1", want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "a  =   1"}},
		{name: "quotes in the code", text: `changed: name = "x y" path:a`, want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: `name = "x y"`, Path: "a"}},
		{name: "quoted blanks at the ends", text: `changed:"  indented " branch:main`, want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "  indented ", Ref: "main"}},
		{name: "quote not closed yet", text: `changed:"half typed`, want: repository.HistoryChangeQuery{IgnoreSpace: true, Text: "half typed"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseHistoryChangesPalette(test.text)
			if !ok || got != test.want {
				t.Fatalf("parseHistoryChangesPalette(%q) = %+v, %v; want %+v, true", test.text, got, ok, test.want)
			}
		})
	}
}

func TestHistoryChangesPalettePrefillsTheSearch(t *testing.T) {
	h := menuTestApp(t)
	calls := make(chan repository.HistoryChangeQuery, 1)
	h.app.session = historyChangesTestSession{
		fakeSession: h.app.session.(fakeSession), calls: calls,
		search: func(context.Context, func(repository.HistoryChangePage)) (repository.HistoryChangePage, error) {
			return repository.HistoryChangePage{}, nil
		},
	}
	s := newShell(nil)
	s.tabs = []*tab{{app: h.app}}
	s.active = 0
	s.palette.open = true
	s.palette.query = "#"
	guide, ok := catalogCandidate(s.commandPaletteCandidates(), "commits/guide/changed")
	if !ok || guide.Label != historyChangesLabel || guide.Detail != `Find added or removed lines with # changed:"<code>"` {
		t.Fatalf("missing code change syntax from the commit search guide: %+v", guide)
	}
	if result := s.invokeCommand(guide.ID); !result.Accepted() || s.palette.query != "# changed:" || !s.palette.open {
		t.Fatalf("guide did not fill the code query prefix: %+v", result)
	}
	s.palette.query = `# changed:"timeout = 30" branch:main path:"a folder"`
	if s.paletteCommitText() != "" {
		t.Fatal("code search also started a commit message search")
	}
	candidates := s.commandPaletteCandidates()
	if len(candidates) != 1 {
		t.Fatalf("palette candidates: %+v", candidates)
	}
	if result := s.invokeCommand(candidates[0].ID); !result.Accepted() {
		t.Fatalf("palette invocation: %+v", result)
	}
	search := h.app.historyChanges
	if !search.open || !search.started || search.draft.Text != "timeout = 30" || search.draft.Ref != "main" || search.draft.Path != "a folder" {
		t.Fatalf("unexpected search state: open=%v started=%v query=%+v", search.open, search.started, search.draft)
	}
	if query := <-calls; query != search.draft {
		t.Fatalf("palette submitted %+v; want %+v", query, search.draft)
	}
	h.waitFor(t, "palette code search", func() bool { return !h.app.historyChanges.loading })
}

// A search that finds nothing in a page goes on to older history by itself,
// counting what every page checked, and stops where it finds something.
func TestHistoryChangesSearchContinuesWhileItFindsNothing(t *testing.T) {
	h := menuTestApp(t)
	calls := make(chan repository.HistoryChangeQuery, 8)
	var pages atomic.Int32
	h.app.session = historyChangesTestSession{
		fakeSession: h.app.session.(fakeSession), calls: calls,
		search: func(context.Context, func(repository.HistoryChangePage)) (repository.HistoryChangePage, error) {
			n := pages.Add(1)
			page := repository.HistoryChangePage{Scanned: 100, More: true}
			if n == 3 {
				page.Hits = []repository.HistoryChangeHit{{Commit: repository.Commit{Hash: "abc"}}}
			}
			return page, nil
		},
	}
	h.app.openHistoryChanges(&repository.HistoryChangeQuery{Text: "needle"})
	h.app.startHistoryChanges()
	h.waitFor(t, "the search to finish", func() bool {
		return pages.Load() == 3 && !h.app.historyChanges.loading
	})
	search := h.app.historyChanges
	if len(search.page.Hits) != 1 || search.carried != 200 || search.stopped != "" || search.err != "" {
		t.Fatalf("state after the search: hits %d, carried %d, stopped %q, err %q",
			len(search.page.Hits), search.carried, search.stopped, search.err)
	}
}

// Starting a search over a running one ends the running one.
func TestHistoryChangesNewSearchEndsTheRunningOne(t *testing.T) {
	h := menuTestApp(t)
	calls := make(chan repository.HistoryChangeQuery, 8)
	ended := make(chan struct{}, 1)
	var runs atomic.Int32
	h.app.session = historyChangesTestSession{
		fakeSession: h.app.session.(fakeSession), calls: calls,
		search: func(ctx context.Context, _ func(repository.HistoryChangePage)) (repository.HistoryChangePage, error) {
			if runs.Add(1) == 1 {
				<-ctx.Done()
				ended <- struct{}{}
				return repository.HistoryChangePage{}, ctx.Err()
			}
			return repository.HistoryChangePage{}, nil
		},
	}
	h.app.openHistoryChanges(&repository.HistoryChangeQuery{Text: "needle"})
	h.app.startHistoryChanges()
	for deadline := time.Now().Add(5 * time.Second); runs.Load() == 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if runs.Load() != 1 {
		t.Fatal("the first search did not start")
	}
	h.app.historyChanges.loading = false
	h.app.startHistoryChanges()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the first search was left running")
	}
}

// Going on into older history keeps the hits already found.
func TestHistoryChangesContinuingKeepsEarlierHits(t *testing.T) {
	h := menuTestApp(t)
	calls := make(chan repository.HistoryChangeQuery, 8)
	var pages atomic.Int32
	h.app.session = historyChangesTestSession{
		fakeSession: h.app.session.(fakeSession), calls: calls,
		search: func(context.Context, func(repository.HistoryChangePage)) (repository.HistoryChangePage, error) {
			n := pages.Add(1)
			return repository.HistoryChangePage{Scanned: 100, More: n < 3,
				Hits: []repository.HistoryChangeHit{{Commit: repository.Commit{Hash: fmt.Sprint("h", n)}}}}, nil
		},
	}
	h.app.openHistoryChanges(&repository.HistoryChangeQuery{Text: "needle"})
	h.app.startHistoryChanges()
	h.waitFor(t, "the first batch", func() bool { return pages.Load() == 1 && !h.app.historyChanges.loading })
	h.app.continueHistoryChanges()
	h.waitFor(t, "the second batch", func() bool { return pages.Load() == 2 && !h.app.historyChanges.loading })
	h.app.continueHistoryChanges()
	h.waitFor(t, "the third batch", func() bool { return pages.Load() == 3 && !h.app.historyChanges.loading })
	search := h.app.historyChanges
	if len(search.kept) != 2 || len(search.page.Hits) != 1 || search.carried != 200 {
		t.Fatalf("kept %d, on screen %d, carried %d", len(search.kept), len(search.page.Hits), search.carried)
	}
}
