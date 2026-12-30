package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// The pull request page keeps what the provider answered for a short while, so
// going back to a state tab, a search or a request asks nothing again. The
// Refresh button always reads from the provider.
const (
	changeRequestCacheTTL  = 2 * time.Minute
	changeRequestCacheSize = 40
)

type changeRequestListing struct {
	items             []forge.ChangeRequest
	skipped           []int
	page              int
	next              string
	more              bool
	readOnly          string
	provider          forge.Provider
	newURL, issuesURL string
	// selected is the key of the request that was open when the list was left.
	selected string
	at       time.Time
}

type changeRequestDetailEntry struct {
	detail  forge.Detail
	updated time.Time
	at      time.Time
}

type changeRequestCountsEntry struct {
	counts map[forge.StateFilter]int
	at     time.Time
}

type changeRequestCache struct {
	lists   map[string]changeRequestListing
	details map[string]changeRequestDetailEntry
	counts  map[string]changeRequestCountsEntry
}

// changeRequestCacheScope names the repository and the hosting configuration
// the answers belong to.
func (a *app) changeRequestCacheScope() string {
	key := a.remoteWebRepositoryKey()
	return key + "\x00" + a.settings.HostingBindings[hostingBindingKey(key)].ProfileID + "\x00" + string(a.chosenHostingRoute()) + "\x00"
}

func (a *app) changeRequestListKey(query forge.Query) string {
	query.Page = 0
	return a.changeRequestCacheScope() + fmt.Sprintf("%q", fmt.Sprint(query))
}

// changeRequestCountKey names a search whatever its state tab and order are,
// as neither changes how many requests match in each state.
func (a *app) changeRequestCountKey(query forge.Query) string {
	query.State, query.OrderBy, query.Sort = "", "", ""
	return a.changeRequestListKey(query)
}

func cacheFresh(at time.Time) bool { return !at.IsZero() && time.Since(at) < changeRequestCacheTTL }

// putBounded stores a value, emptying the map of stale entries (or of all of
// them) once it grows past its bound.
func putBounded[T any](entries *map[string]T, key string, value T, at func(T) time.Time) {
	if *entries == nil {
		*entries = map[string]T{}
	}
	if _, known := (*entries)[key]; !known && len(*entries) >= changeRequestCacheSize {
		for old, entry := range *entries {
			if !cacheFresh(at(entry)) {
				delete(*entries, old)
			}
		}
		if len(*entries) >= changeRequestCacheSize {
			clear(*entries)
		}
	}
	(*entries)[key] = value
}

// storeChangeRequestListing remembers the list on screen under the search that
// fetched it. at is when its first page was read, so reading further pages does
// not keep an old first page alive.
func (a *app) storeChangeRequestListing(at time.Time) {
	cr := &a.changeRequests
	putBounded(&cr.cache.lists, cr.shownKey, changeRequestListing{
		items: slices.Clone(cr.items), skipped: cr.skipped, page: cr.page, next: cr.next, more: cr.more, readOnly: cr.readOnly,
		provider: cr.provider, newURL: cr.newURL, issuesURL: cr.issuesURL, at: at,
	}, func(l changeRequestListing) time.Time { return l.at })
}

func (a *app) rememberChangeRequestSelection() {
	cr := &a.changeRequests
	entry, ok := cr.cache.lists[cr.shownKey]
	if !ok {
		return
	}
	if item, chosen := a.selectedChangeRequest(); chosen {
		entry.selected = changeRequestKey(item)
		cr.cache.lists[cr.shownKey] = entry
	}
}

// forgetChangeRequests drops everything cached for the current repository.
func (a *app) forgetChangeRequests() {
	scope := a.changeRequestCacheScope()
	cache := &a.changeRequests.cache
	for key := range cache.lists {
		if strings.HasPrefix(key, scope) {
			delete(cache.lists, key)
		}
	}
	for key := range cache.details {
		if strings.HasPrefix(key, scope) {
			delete(cache.details, key)
		}
	}
	for key := range cache.counts {
		if strings.HasPrefix(key, scope) {
			delete(cache.counts, key)
		}
	}
	a.changeRequests.counts, a.changeRequests.countsKey = nil, ""
}

// showChangeRequests lists the requests for the current tab and search, from
// the cache when it was read moments ago.
func (a *app) showChangeRequests() {
	if a.session == nil || a.hostingNotApplied() {
		a.refreshChangeRequests()
		return
	}
	query := a.changeRequestQuery()
	key := a.changeRequestListKey(query)
	cr := &a.changeRequests
	listing, ok := cr.cache.lists[key]
	if !ok || !cacheFresh(listing.at) {
		a.loadChangeRequests()
		return
	}
	cr.token++ // an answer still on its way belongs to another list
	cr.shownKey, cr.shownQuery = key, query
	cr.checkedAt, cr.checking = listing.at, false
	cr.items, cr.skipped = slices.Clone(listing.items), listing.skipped
	cr.page, cr.next, cr.more, cr.readOnly = listing.page, listing.next, listing.more, listing.readOnly
	cr.provider, cr.newURL, cr.issuesURL = listing.provider, listing.newURL, listing.issuesURL
	cr.loading, cr.loaded = false, true
	cr.loadingMore, cr.moreErr = false, ""
	cr.err, cr.errorTitle, cr.errRemedy = "", "", ""
	a.resetChangeRequestDetail()
	cr.selected = -1
	if len(cr.items) > 0 {
		row := max(0, slices.IndexFunc(cr.items, func(item forge.ChangeRequest) bool {
			return changeRequestKey(item) == listing.selected
		}))
		cr.selected = row
		cr.list.Choose(row)
		a.loadChangeRequestDetail(cr.items[row], false)
	}
	a.loadChangeRequestCounts(query)
}

// loadChangeRequestCounts fills the numbers beside the state tabs for the
// search of query. A provider without totals leaves only the tabs whose whole
// list has been read.
func (a *app) loadChangeRequestCounts(query forge.Query) {
	cr := &a.changeRequests
	key := a.changeRequestCountKey(query)
	if cr.countsKey != key {
		cr.countsKey, cr.counts = key, nil
	}
	if entry, ok := cr.cache.counts[key]; ok && cacheFresh(entry.at) {
		cr.counts = entry.counts
		a.countListedChangeRequests(query)
		return
	}
	a.countListedChangeRequests(query)
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	counter, ok := forge.NewCLIClient(runner).(forge.Counter)
	if !ok {
		return
	}
	// Marked now so that switching tabs does not ask twice.
	putCounts := func(counts map[forge.StateFilter]int) {
		putBounded(&a.changeRequests.cache.counts, key, changeRequestCountsEntry{counts: counts, at: time.Now()},
			func(e changeRequestCountsEntry) time.Time { return e.at })
	}
	putCounts(cr.counts)
	ctx := a.changeRequestWorkContext()
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		// The numbers are an extra: a failure leaves the tabs without them.
		counts, _ := counter.Count(ctx, query)
		if ctx.Err() != nil || len(counts) == 0 {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			cr := &a.changeRequests
			putCounts(counts)
			if cr.countsKey != key {
				return false
			}
			cr.counts = counts
			return true
		})
	}()
}

// countListedChangeRequests knows a tab's number once its whole list is here.
func (a *app) countListedChangeRequests(query forge.Query) {
	cr := &a.changeRequests
	if cr.more || query.State == "" {
		return
	}
	// Data Center narrows dates after paging, so a short page may not be the end.
	if cr.provider == forge.Bitbucket && (query.UpdatedAfter != "" || query.UpdatedBefore != "") {
		return
	}
	if _, known := cr.counts[query.State]; known {
		return
	}
	counts := map[forge.StateFilter]int{query.State: len(cr.items) + len(cr.skipped)}
	for state, count := range cr.counts {
		counts[state] = count
	}
	cr.counts = counts
}

// changeRequestTabLabel is a state tab's name, with its number when known.
func (a *app) changeRequestTabLabel(state forge.StateFilter, name string) string {
	if count, ok := a.changeRequests.counts[state]; ok {
		if count == forge.CountOver10000 {
			return name + " (10k+)"
		}
		return name + " (" + strconv.Itoa(count) + ")"
	}
	return name
}
