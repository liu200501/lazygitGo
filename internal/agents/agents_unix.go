//go:build !windows

package agents

const (
	cutsNames = true
	// maxArguments is enough to pass an interpreter's flags and see its script.
	maxArguments = 32
)

// startedAfter holds here: the children of a process that ends are given to
// another, so a number used again has none of them.
func startedAfter(int, int) bool { return true }
