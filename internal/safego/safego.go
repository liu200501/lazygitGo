// Package safego contains the last-resort boundary for background work.
// A panic that escapes a goroutine would otherwise terminate the process,
// so every goroutine the app starts should either recover on its own or run
// through Go.
package safego

import (
	"log"
	"runtime/debug"
)

// Go runs fn in a new goroutine, containing a panic that would otherwise
// take down the process. Callers that must clean up or publish an error use
// their own deferred recover instead.
func Go(fn func()) {
	go func() {
		defer Recover()
		fn()
	}()
}

// Recover is meant to be deferred directly: defer safego.Recover().
func Recover() {
	if recovered := recover(); recovered != nil {
		Report(recovered)
	}
}

// Report records a recovered panic and its stack. It is safe to call from a
// deferred function that has already recovered the value itself.
func Report(recovered any) {
	if recovered == nil {
		return
	}
	log.Printf("lazygitGo: recovered background panic: %v\n%s", recovered, debug.Stack())
}
