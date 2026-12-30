package hooks

import "slices"

// GitFit says how far a hook reaches once lazygitGo's hooks stand behind real
// Git hooks. Git calls a hook only for what Git itself does, so some stages
// have nothing to hang on.
type GitFit string

const (
	// GitFull: every stage of the hook is checked in Git too.
	GitFull GitFit = "full"
	// GitPart: some stages are checked in Git, the others only in the app.
	GitPart GitFit = "part"
	// GitNone: nothing of the hook can run in Git; it works in the app only.
	GitNone GitFit = "none"
)

// gitStages are the stages a Git hook stands behind: a push by pre-push and a
// commit by commit-msg. Deleting a branch is not a thing Git runs a hook for.
var gitStages = []Event{EventPrePush, EventPreCommit}

// GitCoverage is where one hook runs.
type GitCoverage struct {
	Fit GitFit
	// InGit and AppOnly are the stages of the hook, split by where they run.
	InGit, AppOnly []Event
}

// GitCoverageOf says which stages of h run in Git.
func GitCoverageOf(h Hook) GitCoverage {
	var c GitCoverage
	for _, e := range h.Stages() {
		if slices.Contains(gitStages, e) {
			c.InGit = append(c.InGit, e)
		} else {
			c.AppOnly = append(c.AppOnly, e)
		}
	}
	switch {
	case len(c.InGit) == 0:
		c.Fit = GitNone
	case len(c.AppOnly) == 0:
		c.Fit = GitFull
	default:
		c.Fit = GitPart
	}
	return c
}

// GitSummary counts the enabled hooks by how far they reach in Git.
type GitSummary struct {
	Full, Part, None int
}

// GitSummaryOf counts the hooks that are on; a hook that is off runs nowhere.
func GitSummaryOf(list []Hook) GitSummary {
	var n GitSummary
	for _, h := range list {
		if !h.Enabled {
			continue
		}
		switch GitCoverageOf(h).Fit {
		case GitFull:
			n.Full++
		case GitPart:
			n.Part++
		default:
			n.None++
		}
	}
	return n
}

// GitFileOf is the Git hook that stands behind stage e, "" when Git has none.
func GitFileOf(e Event) string {
	switch e {
	case EventPrePush:
		return "pre-push"
	case EventPreCommit:
		return "commit-msg"
	}
	return ""
}

// GitFilesOf are the Git hook files a hook would need, one for each of its
// stages that Git can run, without repeats.
func GitFilesOf(h Hook) []string {
	var files []string
	for _, e := range h.Stages() {
		if f := GitFileOf(e); f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	return files
}
