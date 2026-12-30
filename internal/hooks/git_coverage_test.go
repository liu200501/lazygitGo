package hooks

import "testing"

func TestGitCoverageSplitsStagesByWhereGitCanRunThem(t *testing.T) {
	cases := []struct {
		events []Event
		fit    GitFit
	}{
		{nil, GitFull}, // no stage means a push
		{[]Event{EventPrePush, EventPreCommit}, GitFull},
		{[]Event{EventPreCommit}, GitFull},
		{[]Event{EventPrePush, EventPreDeleteBranch}, GitPart},
		{[]Event{EventPreDeleteBranch}, GitNone},
	}
	for _, c := range cases {
		got := GitCoverageOf(Hook{Events: c.events})
		if got.Fit != c.fit {
			t.Errorf("events %v: fit = %s, want %s (%+v)", c.events, got.Fit, c.fit, got)
		}
	}
	part := GitCoverageOf(Hook{Events: []Event{EventPrePush, EventPreDeleteBranch}})
	if len(part.InGit) != 1 || part.InGit[0] != EventPrePush || len(part.AppOnly) != 1 || part.AppOnly[0] != EventPreDeleteBranch {
		t.Errorf("split = %+v", part)
	}
}

func TestGitSummaryCountsOnlyHooksThatAreOn(t *testing.T) {
	list := []Hook{
		{Enabled: true},
		{Enabled: true, Events: []Event{EventPreDeleteBranch}},
		{Enabled: true, Events: []Event{EventPrePush, EventPreDeleteBranch}},
		{Enabled: false},
	}
	if got := GitSummaryOf(list); got != (GitSummary{Full: 1, Part: 1, None: 1}) {
		t.Fatalf("summary = %+v", got)
	}
}
