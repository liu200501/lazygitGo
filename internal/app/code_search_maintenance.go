package app

import "github.com/FleetingEcho/flit"

// invalidateSearchIndexBeforeCacheClear cancels builders in every tab before
// filesystem removal, rather than only invalidating their state afterwards.
func (a *app) invalidateSearchIndexBeforeCacheClear() {
	flit.BeginMaintenance()
	if a.onCachesCleared != nil {
		a.onCachesCleared()
	}
}
