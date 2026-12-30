package app

// dropCodeSearch clears the results of a search as the Editor leaves the
// screen: thousands of matches take megabytes, in every open repository. What
// was typed stays in the field, to be searched for again.
func (a *app) dropCodeSearch() {
	c := &a.code
	held := len(c.searchResults) > 0
	// A search about to start or still running is not wanted any more either.
	c.searchDebounceSeq++
	c.searchToken++
	if c.searchCancel != nil {
		c.searchCancel()
		c.searchCancel = nil
	}
	c.searchRunning, c.searchLoadingMore, c.searchHasMore = false, false, false
	c.searchAfterFiles, c.searchBuffersOnly = false, false
	c.searchError, c.searchNotice = "", ""
	c.searchSubmittedOptions.Query = ""
	c.searchCollapsed, c.searchVersions = nil, nil
	c.searchCollapsedSeq++
	c.searchList.forgetPlace()
	a.clearCodeSearchResults()
	if held {
		releaseMemory()
	}
}
