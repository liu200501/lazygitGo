package safego

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestGoContainsPanic(t *testing.T) {
	done := make(chan struct{})
	Go(func() {
		defer close(done)
		panic("boom")
	})
	<-done
}

func TestGoRunsNormally(t *testing.T) {
	done := make(chan struct{})
	Go(func() { close(done) })
	<-done
}

func TestGroupReturnsPanicAsError(t *testing.T) {
	boom := errors.New("boom")
	var group Group
	var ran atomic.Int32
	for i := range 4 {
		group.Go(func() {
			ran.Add(1)
			if i == 2 {
				panic(boom)
			}
		})
	}
	err := group.Wait()
	var fault *PanicError
	if !errors.Is(err, boom) || !errors.As(err, &fault) || len(fault.Stack) == 0 {
		t.Fatalf("Wait() = %v", err)
	}
	if ran.Load() != 4 {
		t.Fatalf("%d goroutines ran, want 4", ran.Load())
	}
	var quiet Group
	quiet.Go(func() {})
	if err := quiet.Wait(); err != nil {
		t.Fatalf("Wait() without a panic = %v", err)
	}
}

func TestCatchKeepsAnOrdinaryError(t *testing.T) {
	failed := errors.New("failed")
	work := func(fault bool) (err error) {
		defer Catch(&err)
		if fault {
			panic("boom")
		}
		return failed
	}
	if err := work(false); err != failed {
		t.Fatalf("err = %v", err)
	}
	if err := work(true); err == nil || err == failed {
		t.Fatalf("a panic gave %v", err)
	}
}

func TestAfterFuncContainsPanic(t *testing.T) {
	done := make(chan struct{})
	AfterFunc(0, func() {
		defer close(done)
		panic("boom")
	})
	<-done
	// The process ends right after an escaped panic, not at it.
	time.Sleep(20 * time.Millisecond)
}
