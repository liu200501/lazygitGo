package repository

import (
	"strings"
	"testing"
)

func TestRedactSecretsDropsTerminalCodes(t *testing.T) {
	t.Parallel()
	got := RedactSecrets("\x1b[?9001h\x1b[2J\x1b[m\x1b[Hlint failed\r\n\x1b]0;git.exe\a\x1b[?25h\x1b[31merror: no\x1b[m")
	if got != "lint failed\r\nerror: no" {
		t.Fatalf("RedactSecrets = %q", got)
	}
}

// A background read that logs before the action ends does not take its failure.
func TestFailRangeFindsTheCommandTheErrorCameFrom(t *testing.T) {
	t.Parallel()
	log := NewCommandLog()
	start := log.Marker()
	log.registerStreamingCommand("git push")
	_, _ = log.newWriter().Write([]byte("hook said no\n"))
	log.endStreamingCommand()
	log.registerStreamingCommand("git rev-parse HEAD")
	log.endStreamingCommand()
	failed := log.FailRange(start, log.Marker(), "push: hook said no")
	for _, entry := range log.Entries() {
		if entry.Failed != strings.HasPrefix(entry.Command, "git push") {
			t.Fatalf("entry %q failed=%v (marked %d)", entry.Command, entry.Failed, failed)
		}
	}
}
