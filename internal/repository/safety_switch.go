package repository

import "sync/atomic"

// safetyJournalOn is the user's explicit choice to take a recovery point
// first. Its zero value is off. It is process-wide because it is a preference
// of the window, and every repository tab and SSH workspace reads the same one.
var safetyJournalOn atomic.Bool

// SetSafetyJournalEnabled turns the recovery point and journal entry that
// precede most actions on or off. It is off by default.
//
// A recovery point reads the whole workspace several times, which takes minutes
// in a large checkout, so with the switch off it is only taken where Git itself
// keeps no copy of what would be lost. Commit, amend, stash, history rewrites,
// rebase onto a branch, soft and mixed reset, checkout, merge, revert, branch
// changes, discarding whole files, stash apply and drop, and similar actions
// just run: nothing is saved for the Safety Journal.
//
// Whatever the switch says, stage, unstage, partial staging, ignore rules and
// discarding selected lines record just what they change; hard reset, Custom
// Patch history edits, discarding an imported patch from the index, and the
// Continue, Skip and Abort transitions keep a recovery point.
func SetSafetyJournalEnabled(enabled bool) {
	safetyJournalOn.Store(enabled)
}

// SafetyJournalEnabled reports whether actions take a recovery point first.
func SafetyJournalEnabled() bool {
	return safetyJournalOn.Load()
}
