package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"slices"
	"time"
)

// overviewShowcaseSession is a session with a year of history for screenshots
// of the Overview: contributors and branches.
func overviewShowcaseSession() insightsSession {
	now := time.Now().Unix()
	day := int64(24 * 3600)
	people := []repository.Contributor{
		{Name: "Alice Example", Email: "alice@example.com"},
		{Name: "Bob Builder", Email: "bob@example.com"},
		{Name: "Chen Wei", Email: "chen@example.com"},
		{Name: "Dana Okoye", Email: "dana@example.com"},
	}
	total := 0
	for index := range people {
		for i := 0; i < 160-index*30; i++ {
			people[index].CommitTimes = append(people[index].CommitTimes, now-int64((i*5+index*3)%360)*day)
		}
		slices.Sort(people[index].CommitTimes)
		people[index].Commits = len(people[index].CommitTimes)
		total += people[index].Commits
	}
	return insightsSession{
		summarySession: summarySession{fakeSession: fakeSession{}, summary: repository.ContributorSummary{
			Contributors: people, TotalCommits: total, FirstCommit: now - 360*day, LastCommit: now,
		}},
		health: repository.BranchHealth{Default: "main", Branches: []repository.BranchHealthEntry{
			{Name: "main", Current: true, LastCommit: now},
			{Name: "feature/login", Merged: true, LastCommit: now - 6*day, Behind: 12},
			{Name: "fix/typo", Merged: true, LastCommit: now - 20*day, Behind: 48},
			{Name: "experiment/graph", LastCommit: now - 210*day, Behind: 130},
			{Name: "old/release-1.2", LastCommit: now - 500*day, Behind: 900},
			{Name: "origin/wip", Remote: true, LastCommit: now - 120*day, Behind: 77},
		}},
	}
}
