//go:build !linux

package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

func TestLanguageServerMemoryCountsWhatTheServersStarted(t *testing.T) {
	uses := map[int]processUse{
		10: {memory: 1, created: 100},
		11: {memory: 2, created: 110},    // below 10
		12: {memory: 4, created: 120},    // below 11, and a server itself
		13: {memory: 8, created: 50},     // older than its parent's number
		14: {memory: 16, created: 60},    // below 13
		20: {memory: 32, created: 10},    // the app
		21: {memory: 64, created: 20},    // something else of the app
		31: {memory: 128, created: 2000}, // below 30, which cannot be read
	}
	processes := []agents.Process{
		{PID: 10, Parent: 20}, {PID: 11, Parent: 10}, {PID: 12, Parent: 11}, {PID: 13, Parent: 10}, {PID: 14, Parent: 13},
		{PID: 20, Parent: 1}, {PID: 21, Parent: 20}, {PID: 30, Parent: 20}, {PID: 31, Parent: 30},
	}
	read := func(pid int) (processUse, bool) { use, ok := uses[pid]; return use, ok }
	if got := memoryBelow(map[int]bool{10: true, 12: true, 30: true}, processes, read); got != 1+2+4+128 {
		t.Fatalf("counted %d", got)
	}
}
