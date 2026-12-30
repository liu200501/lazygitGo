package repository

import "sync/atomic"

// SafetyLevel is how much the Safety Journal saves before an action.
type SafetyLevel int32

const (
	// SafetyEssential records just what the steps where work is easiest to
	// lose change: stage, unstage, partial staging, ignore rules and discarding
	// lines or whole files, whose content it copies. So are the files that applying
	// one stashed file, restoring one from a commit, writing a conflict again and
	// a force checkout write over. Hard reset, Custom Patch history edits,
	// importing a patch and the Continue, Skip and Abort transitions keep a
	// recovery point. It is the default.
	SafetyEssential SafetyLevel = iota
	// SafetyOff saves nothing. A Custom Patch history edit keeps its record
	// only until it finishes, as it needs it to continue or abort.
	SafetyOff
	// SafetyFull also takes a recovery point before commit, amend, stash,
	// history rewrites, rebase, soft and mixed reset, checkout, merge, revert,
	// branch changes and similar actions. A recovery
	// point looks through the whole workspace several times, which takes some
	// ten seconds in a checkout of a hundred thousand files.
	SafetyFull
)

// safetyLevel is the user's choice. It is process-wide because it is a
// preference of the window, and every repository tab and SSH workspace reads
// the same one.
var safetyLevel atomic.Int32

// SetSafetyLevel chooses what the Safety Journal saves from now on. What it
// saved before stays usable.
func SetSafetyLevel(level SafetyLevel) { safetyLevel.Store(int32(level)) }

// CurrentSafetyLevel is the choice in force.
func CurrentSafetyLevel() SafetyLevel { return SafetyLevel(safetyLevel.Load()) }

// SetSafetyJournalEnabled chooses the full level, or the essential one.
func SetSafetyJournalEnabled(enabled bool) {
	if enabled {
		SetSafetyLevel(SafetyFull)
		return
	}
	SetSafetyLevel(SafetyEssential)
}

// SafetyJournalEnabled reports whether actions take a recovery point first.
func SafetyJournalEnabled() bool { return CurrentSafetyLevel() == SafetyFull }

// safetyRecords reports whether anything is recorded at all.
func safetyRecords() bool { return CurrentSafetyLevel() != SafetyOff }
