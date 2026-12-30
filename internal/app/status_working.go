package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// workingVerbs turns the success message an action will show into what it is
// doing while it runs: "Deleted branch x" into "Deleting branch x". Each pair
// is looked up through the translations, so it reads in the window's language.
var workingVerbs = []struct{ done, doing string }{
	{"Fetched from the remotes", "Fetching from the remotes"},
	{"Fetched from the remotes and pruned stale branches", "Fetching from the remotes"},
	{"Fetched all tags", "Fetching all tags"},
	{"Pushed all tags", "Pushing all tags"},
	{"Pushed tag %s to %s", "Pushing tag %s to %s"},
	{"Added worktree at %s", "Adding worktree at %s"},
	{"Removed worktree %s", "Removing worktree %s"},
	{"Committed %s", "Committing %s"},
	{"Amended %s", "Amending %s"},
	{"Reverted %d commits", "Reverting %d commits"},
	{"Continued the operation", "Continuing the operation"},
	{"Stashed %d files", "Stashing %d files"},
	{"Discarded changes to %d files", "Discarding changes to %d files"},
	{"Updated submodules", "Updating submodules"},
	{"Updated branches", "Updating branches"},
	{"Deleted branch %s", "Deleting branch %s"},
	{"Force deleted branch %s", "Force deleting branch %s"},
	{"Deleted remote branch %s", "Deleting remote branch %s"},
	{"Deleted tag %s", "Deleting tag %s"},
	{"Checked out new branch %s", "Creating and checking out branch %s"},
	{"Checked out %s", "Checking out %s"},
	{"Force checked out %s", "Force checking out %s"},
	{"Created branch %s", "Creating branch %s"},
	{"Backed up %s to %s", "Backing up %s to %s"},
	{"Merged %s into %s", "Merging %s into %s"},
	{"Squashed %s into %s; commit the staged changes to finish", "Merging %s into %s"},
	{"Rebased %s onto %s", "Rebasing %s onto %s"},
	{"Renamed %s to %s", "Renaming %s to %s"},
	{"Pulled %s", "Pulling %s"},
	{"Pulled the latest changes", "Pulling the latest changes"},
	{"Pushed the branch", "Pushing the branch"},
	{"Pushed the branch with its tags", "Pushing the branch with its tags"},
	{"Force-pushed the branch with a lease", "Force-pushing the branch with a lease"},
	{"Fetched %s", "Fetching %s"},
	{"Fetched remote %s", "Fetching remote %s"},
	{"Fast-forwarded %s", "Fast-forwarding %s"},
	{"Stashed changes", "Stashing changes"},
	{"Discarded all changes", "Discarding all changes"},
	{"Discarded changes to %s", "Discarding changes to %s"},
	{"Applied %s", "Applying %s"},
	{"Discarded unstaged changes", "Discarding unstaged changes"},
	{"Discarded hunk in %s", "Discarding changes to %s"},
	{"Discarded selected lines in %s", "Discarding changes to %s"},
	{"Stashed staged changes", "Stashing staged changes"},
	{"Stashed unstaged changes", "Stashing unstaged changes"},
	{"Stashed, keeping staged changes", "Stashing changes"},
	{"Stashed selected file", "Stashing changes"},
	{"Stashed selected lines", "Stashing changes"},
	{"Stashed %d files, keeping them staged", "Stashing %d files"},
	{"Saved a copy of %d files in a stash", "Stashing %d files"},
	{"Unstaged the selected files", "Unstaging files"},
	{"Undid %s", "Undoing %s"},
}

var (
	formatVerb    = regexp.MustCompile(`%[sd]`)
	workingVerbRe = map[string]*regexp.Regexp{}
)

// workingDescription says what the running action is doing, or "" when its
// message is not one of the known ones.
func workingDescription(message string) string {
	_, doing := workingVerb(message)
	return doing
}

// workingVerb is workingDescription with the English form of the message.
func workingVerb(message string) (done, doing string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", ""
	}
	for _, verb := range workingVerbs {
		pattern := tr(verb.done)
		re, ok := workingVerbRe[pattern]
		if !ok {
			quoted := regexp.QuoteMeta(pattern)
			quoted = strings.ReplaceAll(quoted, "%s", "(.+?)")
			quoted = strings.ReplaceAll(quoted, "%d", `(\d+)`)
			re = regexp.MustCompile("^" + quoted + "$")
			workingVerbRe[pattern] = re
		}
		match := re.FindStringSubmatch(message)
		if match == nil {
			continue
		}
		args := make([]any, 0, len(match)-1)
		kinds := formatVerb.FindAllString(pattern, -1)
		for i, value := range match[1:] {
			// A number goes back in as a number, for the verb it came from.
			if number, err := strconv.Atoi(value); err == nil && i < len(kinds) && kinds[i] == "%d" {
				args = append(args, number)
				continue
			}
			args = append(args, value)
		}
		return verb.done, trf(verb.doing, args...)
	}
	return "", ""
}

// workingTip says what the status bar's "Working…" stands for: what the action
// is doing, how long it has run, the commands running for it right now, and why
// it may be slow.
func (a *app) workingTip() richTip {
	now := time.Now()
	tip := richTip{Title: tr("Working in the background"), Font: a.settings.BufferFont}
	if doing := workingDescription(a.actionTitle); doing != "" {
		tip.Title = doing + "…"
	} else if a.actionTitle != "" {
		tip.Title = trf("Task: %s", a.actionTitle)
	}
	var lines []string
	if !a.actionStarted.IsZero() {
		lines = append(lines, trf("Running for %s.", elapsedText(now.Sub(a.actionStarted))))
	}
	if step := a.workingStep(); step != "" {
		lines = append(lines, step+"…")
	}
	var commands []string
	entries := a.commandLog.Entries()
	for i := len(entries) - 1; i >= 0 && len(commands) < 4; i-- {
		entry := entries[i]
		if !entry.Running {
			continue
		}
		commands = append(commands, fmt.Sprintf("%s  (%s)", shorten(entry.Command, 110), elapsedText(now.Sub(entry.At))))
	}
	switch {
	case len(commands) > 0:
		lines = append(lines, tr("Commands running now:"))
		// Oldest first, as they were started.
		for i := len(commands) - 1; i >= 0; i-- {
			tip.Mono = append(tip.Mono, commands[i])
		}
	case repository.SafetyJournalEnabled():
		lines = append(lines, tr("No Git command is running right now: the app is saving a recovery point or reading the result."))
	default:
		lines = append(lines, tr("No Git command is running right now: the app is preparing the next step or reading the result."))
	}
	if repository.SafetyJournalEnabled() {
		tip.Notice = tr("The safety journal is on. It saves a recovery point before most actions, which can make them slow in a large repository. You can turn it off in Settings.")
	}
	lines = append(lines, tr("Open the command log (Ctrl+L) for their output."))
	tip.Body = strings.Join(lines, "\n")
	return tip
}

// elapsedText is a duration in whole seconds, or minutes and seconds.
func elapsedText(d time.Duration) string {
	seconds := max(int(d.Round(time.Second)/time.Second), 0)
	if seconds >= 60 {
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%ds", seconds)
}
