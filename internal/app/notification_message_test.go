package app

import "testing"

func TestDropRepeatedOutput(t *testing.T) {
	for message, want := range map[string]string{
		"create commit: lint failed: s.txt\n: lint failed: s.txt": "create commit: lint failed: s.txt",
		"reset: exit status 1\n: fatal: not a tree":               "reset: exit status 1\n: fatal: not a tree",
		"nothing to repeat": "nothing to repeat",
	} {
		if got := dropRepeatedOutput(message); got != want {
			t.Errorf("dropRepeatedOutput(%q) = %q, want %q", message, got, want)
		}
	}
}
