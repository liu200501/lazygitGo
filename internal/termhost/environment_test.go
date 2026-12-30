package termhost

import (
	"slices"
	"strings"
	"testing"
)

// A shell is told of the terminal it is in, and of no other.
func TestShellEnvironment(t *testing.T) {
	for _, name := range foreignVariables {
		t.Setenv(name, "other")
	}
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("MINE", "kept")
	given := []string{"MINE=kept", "TERM=dumb", "TERM_PROGRAM=WezTerm", "ANTHROPIC_API_KEY=key", ProgramVariable + "=old"}
	for _, name := range foreignVariables {
		given = append(given, name+"=other")
	}
	environment := paneEnvironment(shellEnvironment(given), "ab", "/work", "secret")
	count := map[string]int{}
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		count[name]++
		if value == "other" || value == "old" || value == "dumb" || value == "WezTerm" {
			t.Errorf("a shell is given %s", entry)
		}
	}
	for _, name := range []string{"MINE", "ANTHROPIC_API_KEY", "TERM", "COLORTERM", "TERM_PROGRAM", ProgramVariable, PaneVariable, WorkspaceVariable, resumeVariable} {
		if count[name] != 1 {
			t.Errorf("%s is there %d times", name, count[name])
		}
	}
	ForgetForeign()
	if own := OwnVariables(); !slices.Contains(own, "TERM_PROGRAM="+ProgramName) || !slices.Contains(own, "TERM=xterm-256color") {
		t.Errorf("own: %v", own)
	}
}
