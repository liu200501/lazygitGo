package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Git swaps the two sides of a conflict during a rebase: it stands on the
// branch being rebased onto and replays the user's own commits, so "HEAD" and
// "current" are the other branch and "incoming" is the user's work. Read as in
// a merge, the words make people keep the wrong side. During a rebase every
// place that names a side therefore says whose it is.

// rebaseConflictWords gives the words of a merge conflict as a rebase means
// them.
var rebaseConflictWords = map[string]string{
	"HEAD":                       "Target branch",
	"Current":                    "Target branch",
	"Incoming":                   "Your commit",
	"Keep HEAD":                  "Keep target branch",
	"Take Incoming":              "Take your commit",
	"Use current":                "Keep target branch",
	"Use incoming":               "Take your commit",
	"Keep HEAD in all hunks":     "Keep target branch in all hunks",
	"Take Incoming in all hunks": "Take your commit in all hunks",

	"Keep the current side's hunk":                                   "Keep this hunk as the branch you rebase onto has it",
	"Keep the incoming side's hunk":                                  "Keep this hunk as your own commit has it",
	"Resolve with the current side":                                  "Resolve with the branch you rebase onto",
	"Resolve with the incoming side":                                 "Resolve with your own commit",
	"Current: your branch":                                           "Target branch: what you rebase onto",
	"Incoming: other branch":                                         "Your commit: being replayed",
	"Added by us":                                                    "Added by target branch",
	"Added by them":                                                  "Added by your commit",
	"Deleted by us":                                                  "Deleted by target branch",
	"Deleted by them":                                                "Deleted by your commit",
	"Read the current branch from index stage 2":                     "Read the branch you rebase onto from index stage 2",
	"Read the incoming branch from index stage 3":                    "Read your own commit from index stage 3",
	"Read-only current-branch content from Git stage 2.":             "Read-only content of the branch you rebase onto, from Git stage 2.",
	"Read-only incoming content from Git stage 3.":                   "Read-only content of your own commit, from Git stage 3.",
	"Read what your branch changed relative to the common ancestor.": "Read what the branch you rebase onto changed relative to the common ancestor.",
	"Read what the incoming branch changed relative to the common ancestor.": "Read what your own commit changed relative to the common ancestor.",

	"Git left conflict markers in this file. Choose a side, or edit them away and mark it resolved.": "You are rebasing: HEAD in this file is the branch you rebase onto, and the other side is your own commit. Choose a side, or edit the markers away and mark it resolved.",

	"This file was deleted in this branch and changed in the incoming branch. Git kept the incoming version.":  "The branch you rebase onto deleted this file, and your commit changed it. Git kept your commit's version.",
	"This file was changed in this branch and deleted in the incoming branch. Git kept this branch's version.": "The branch you rebase onto changed this file, and your commit deleted it. Git kept the target branch's version.",
	"This file was added in this branch; the incoming branch has no version of it.":                            "The branch you rebase onto added this file; your commit has no version of it.",
	"This file was added in the incoming branch; this branch has no version of it.":                            "Your commit added this file; the branch you rebase onto has no version of it.",

	"The current side deleted this file. The incoming version Git kept is below.":           "The branch you rebase onto deleted this file. Your commit's version, which Git kept, is below.",
	"The incoming side deleted this file. The current version Git kept is below.":           "Your commit deleted this file. The target branch's version, which Git kept, is below.",
	"The incoming side has no version of this file. The current version Git kept is below.": "Your commit has no version of this file. The target branch's version, which Git kept, is below.",
	"The current side has no version of this file. The incoming version Git kept is below.": "The branch you rebase onto has no version of this file. Your commit's version, which Git kept, is below.",
}

// conflictRebasing says the conflict on screen comes from a rebase.
func (a *app) conflictRebasing() bool {
	state := a.snapshot.OperationState
	return state != nil && state.Type == repository.OperationTypeRebase
}

// conflictWord is text about a side of a conflict in the words that fit the
// operation, still to be translated.
func (a *app) conflictWord(text string) string {
	if word, ok := rebaseConflictWords[text]; ok && a.conflictRebasing() {
		return word
	}
	return text
}

// conflictSideAction names a button by its side during a rebase. Its label
// stays, since the toolbar's groups and the commands go by it.
func (a *app) conflictSideAction(action actionControl) actionControl {
	if a.conflictRebasing() {
		shown := action.visibleLabel
		if shown == "" {
			shown = action.label
		}
		if word := a.conflictWord(shown); word != shown {
			action.visibleLabel = word
		}
		action.description = a.conflictWord(action.description)
	}
	return action
}

// conflictMarkersCleared says the open file has no conflict markers left, so
// only marking it resolved remains.
func (a *app) conflictMarkersCleared(path string) bool {
	state := a.conflictState
	return state != nil && state.path == path && len(state.regions) == 0
}
