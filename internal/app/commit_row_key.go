package app

import (
	"strconv"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitRowKey names row of commits for the list, which tells its rows apart
// by key. A hash alone is not enough: during a rebase the list shows the picks
// still to do beside the commits themselves, so one hash can be on two rows,
// and two rows with one key make a click on the second act on the first. The
// first row keeps the bare hash; a repeat gets the number of its occurrence.
func (a *app) commitRowKey(commits []repository.Commit, row int) any {
	if len(commits) == 0 {
		return row
	}
	if a.commitKeysFor != unsafe.Pointer(&commits[0]) || len(a.commitKeys) != len(commits) {
		a.commitKeysFor = unsafe.Pointer(&commits[0])
		seen := make(map[string]int, len(commits))
		a.commitKeys = make([]string, len(commits))
		for i, commit := range commits {
			n := seen[commit.Hash]
			seen[commit.Hash] = n + 1
			a.commitKeys[i] = commit.Hash
			if n > 0 {
				a.commitKeys[i] += "#" + strconv.Itoa(n)
			}
		}
	}
	return a.commitKeys[row]
}
