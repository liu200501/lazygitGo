//go:build !windows

package agents

import "bytes"

const (
	cutsNames = true
	// maxArguments is enough to pass an interpreter's flags and see its script.
	maxArguments = 32
)

// terminalMarker is not needed here, where no program leaves its shell's tree.
var terminalMarker func(int) string

func namedAgent(pid int) string { return variable(pid, NameVariable) }

// variableIn is a variable's value in an environment, each ending in NUL.
func variableIn(environment []byte, name string) string {
	for one := range bytes.SplitSeq(environment, []byte{0}) {
		if key, value, ok := bytes.Cut(one, []byte("=")); ok && string(key) == name {
			return string(value)
		}
	}
	return ""
}

// startedAfter holds here: the children of a process that ends are given to
// another, so a number used again has none of them.
func startedAfter(int, int) bool { return true }
