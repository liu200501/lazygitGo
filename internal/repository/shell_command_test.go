package repository

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

// A command line with quotes reaches the shell as the user wrote it.
func TestShellCommandKeepsQuotes(t *testing.T) {
	t.Parallel()
	line := `git -c "alias.say=!printf %s" say 'two words'`
	want := "two words"
	if runtime.GOOS == "windows" {
		line = `git -c a.b="two words" config a.b`
	}
	output, err := ShellCommand(context.Background(), line).CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != want {
		t.Fatalf("%s = %q, %v", line, output, err)
	}
}
