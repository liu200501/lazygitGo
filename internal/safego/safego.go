// Package safego contains the last-resort boundary for background work.
// A panic that escapes a goroutine would otherwise terminate the process,
// so every goroutine the app starts should either recover on its own or run
// through Go.
package safego

import (
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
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
	stack := debug.Stack()
	if fault, ok := recovered.(*PanicError); ok {
		stack = fault.Stack
	}
	log.Printf("lazygitGo: recovered background panic: %v\n%s", recovered, stack)
	if keep := sink.Load(); keep != nil {
		(*keep)(recovered, stack)
	}
}

var sink atomic.Pointer[func(value any, stack []byte)]

// SetSink also gives every reported panic to fn, which must not panic. A
// packaged app's standard error, where the log goes, is read by nobody.
func SetSink(fn func(value any, stack []byte)) { sink.Store(&fn) }

// PanicError is a recovered panic as an error, with the stack where it began.
type PanicError struct {
	Value any
	Stack []byte
}

func (e *PanicError) Error() string { return fmt.Sprintf("unexpected fault: %v", e.Value) }

// Unwrap returns the value when it is an error itself.
func (e *PanicError) Unwrap() error {
	err, _ := e.Value.(error)
	return err
}

// Fault is a recovered value as a *PanicError. Call it from the deferred
// function that recovered, while the stack is still that of the panic.
func Fault(recovered any) *PanicError {
	if fault, ok := recovered.(*PanicError); ok {
		return fault
	}
	return &PanicError{Value: recovered, Stack: debug.Stack()}
}

// Catch reports a panic and leaves it in err, so that whoever waits for the
// work hears that it failed. It must be deferred directly:
// defer safego.Catch(&err).
func Catch(err *error) {
	if recovered := recover(); recovered != nil {
		fault := Fault(recovered)
		Report(fault)
		*err = fault
	}
}

// AfterFunc is time.AfterFunc with a panic of fn contained.
func AfterFunc(d time.Duration, fn func()) *time.Timer {
	return time.AfterFunc(d, func() {
		defer Recover()
		fn()
	})
}

// Group is a sync.WaitGroup whose Wait returns the first panic of its
// goroutines as an error: a recover around Wait does not see those.
type Group struct {
	wg  sync.WaitGroup
	mu  sync.Mutex
	err error
}

// Go runs fn in a new goroutine of the group.
func (g *Group) Go(fn func()) {
	g.wg.Go(func() {
		var err error
		defer func() {
			if err != nil {
				g.mu.Lock()
				if g.err == nil {
					g.err = err
				}
				g.mu.Unlock()
			}
		}()
		defer Catch(&err)
		fn()
	})
}

// Wait waits for every goroutine of the group.
func (g *Group) Wait() error {
	g.wg.Wait()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.err
}
