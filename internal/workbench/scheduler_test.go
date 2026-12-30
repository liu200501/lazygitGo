package workbench

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerNeverExceedsWorkerLimit(t *testing.T) {
	s := NewScheduler(3, 0)
	var current, peak atomic.Int32
	for i := 0; i < 30; i++ {
		s.Submit(Job{Key: string(rune('a' + i)), Priority: PriorityBackground, Run: func(context.Context, uint64) {
			n := current.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			current.Add(-1)
		}})
	}
	s.Wait()
	if p := peak.Load(); p > 3 || p < 2 {
		t.Fatalf("peak concurrency %d, want 2..3", p)
	}
	if s.Active() != 0 || s.Pending() != 0 {
		t.Fatal("an idle scheduler must hold no goroutines and no jobs")
	}
}

func TestSchedulerRunsHigherPriorityFirst(t *testing.T) {
	s := NewScheduler(1, 0)
	gate := make(chan struct{})
	var mu sync.Mutex
	var order []string
	record := func(name string) func(context.Context, uint64) {
		return func(context.Context, uint64) {
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
		}
	}
	block(t, s, gate)
	s.Submit(Job{Key: "bg", Priority: PriorityBackground, Run: record("bg")})
	s.Submit(Job{Key: "visible", Priority: PriorityVisible, Run: record("visible")})
	s.Submit(Job{Key: "selected", Priority: PrioritySelected, Run: record("selected")})
	// A queued background job asked for again as selected moves up.
	s.Submit(Job{Key: "bg", Priority: PrioritySelected, Run: record("bg")})
	close(gate)
	s.Wait()
	want := []string{"selected", "bg", "visible"}
	if len(order) != 3 || order[0] != want[0] || order[1] != want[1] || order[2] != want[2] {
		t.Fatalf("order %v, want %v", order, want)
	}
}

func TestSchedulerCoalescesQueuedDuplicates(t *testing.T) {
	s := NewScheduler(1, 0)
	gate := make(chan struct{})
	block(t, s, gate)
	var runs atomic.Int32
	var last atomic.Int32
	for i := 1; i <= 10; i++ {
		s.Submit(Job{Key: "same", Run: func(context.Context, uint64) { runs.Add(1); last.Store(int32(i)) }})
	}
	close(gate)
	s.Wait()
	if runs.Load() != 1 || last.Load() != 10 {
		t.Fatalf("ran %d times, last request %d; want one run of the latest request", runs.Load(), last.Load())
	}
}

func TestSchedulerRunsAgainWhenAskedDuringARun(t *testing.T) {
	s := NewScheduler(2, 0)
	started := make(chan struct{})
	release := make(chan struct{})
	var runs atomic.Int32
	run := func(context.Context, uint64) {
		if runs.Add(1) == 1 {
			close(started)
			<-release
		}
	}
	s.Submit(Job{Key: "k", Run: run})
	<-started
	s.Submit(Job{Key: "k", Run: run})
	s.Submit(Job{Key: "k", Run: run})
	close(release)
	s.Wait()
	if runs.Load() != 2 {
		t.Fatalf("ran %d times, want 2 (the running one and one more)", runs.Load())
	}
}

func TestSchedulerCancelStopsWaitingAndRunningJobs(t *testing.T) {
	s := NewScheduler(1, 0)
	started := make(chan struct{})
	var cancelled atomic.Bool
	s.Submit(Job{Key: "running", Run: func(ctx context.Context, _ uint64) {
		close(started)
		<-ctx.Done()
		cancelled.Store(true)
	}})
	<-started
	var ran atomic.Bool
	s.Submit(Job{Key: "waiting", Run: func(context.Context, uint64) { ran.Store(true) }})
	s.Cancel("waiting")
	s.Cancel("running")
	s.Wait()
	if !cancelled.Load() || ran.Load() {
		t.Fatalf("cancelled=%v ran=%v", cancelled.Load(), ran.Load())
	}
}

func TestSchedulerResetInvalidatesLateResults(t *testing.T) {
	s := NewScheduler(1, 0)
	started := make(chan struct{})
	proceed := make(chan struct{})
	var applied atomic.Bool
	s.Submit(Job{Key: "slow", Run: func(ctx context.Context, gen uint64) {
		close(started)
		<-proceed // ignores its context, as a careless job might
		if s.Valid(gen) {
			applied.Store(true)
		}
	}})
	<-started
	newGen := s.Reset()
	close(proceed)
	s.Wait()
	if applied.Load() {
		t.Fatal("a result from before Reset was applied")
	}
	if !s.Valid(newGen) || s.Valid(newGen-1) {
		t.Fatal("generation bookkeeping is wrong")
	}
	var ran atomic.Bool
	s.Submit(Job{Key: "slow", Run: func(context.Context, uint64) { ran.Store(true) }})
	s.Wait()
	if !ran.Load() {
		t.Fatal("a key used before Reset must be usable again")
	}
}

func TestSchedulerTimeoutCancelsTheContext(t *testing.T) {
	s := NewScheduler(1, 0)
	var err atomic.Value
	s.Submit(Job{Key: "t", Timeout: 20 * time.Millisecond, Run: func(ctx context.Context, _ uint64) {
		<-ctx.Done()
		err.Store(ctx.Err())
	}})
	s.Wait()
	if got, _ := err.Load().(error); got != context.DeadlineExceeded {
		t.Fatalf("context error %v, want deadline exceeded", got)
	}
}

func TestSchedulerBoundsBackgroundQueueOnly(t *testing.T) {
	s := NewScheduler(1, 3)
	gate := make(chan struct{})
	block(t, s, gate)
	accepted := 0
	for i := 0; i < 10; i++ {
		if s.Submit(Job{Key: string(rune('a' + i)), Priority: PriorityBackground, Run: func(context.Context, uint64) {}}) {
			accepted++
		}
	}
	if accepted != 3 {
		t.Fatalf("accepted %d background jobs, want 3", accepted)
	}
	if !s.Submit(Job{Key: "user", Priority: PrioritySelected, Run: func(context.Context, uint64) {}}) {
		t.Fatal("a job the user asked for must never be refused")
	}
	close(gate)
	s.Wait()
}

func TestSchedulerCloseRefusesWork(t *testing.T) {
	s := NewScheduler(2, 0)
	s.Close()
	if s.Submit(Job{Key: "x", Run: func(context.Context, uint64) {}}) {
		t.Fatal("closed scheduler accepted a job")
	}
	s.Wait()
	if s.Valid(s.Gen()) {
		t.Fatal("nothing is valid after close")
	}
}

// block queues a job that holds the only worker until release is closed, and
// returns once it is really running.
func block(t *testing.T, s *Scheduler, release <-chan struct{}) {
	t.Helper()
	started := make(chan struct{})
	s.Submit(Job{Key: "block", Priority: PrioritySelected, Run: func(context.Context, uint64) {
		close(started)
		<-release
	}})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the blocking job never started")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSchedulerPromoteNeverRerunsActiveJob(t *testing.T) {
	s := NewScheduler(1, 0)
	gate, started := make(chan struct{}), make(chan struct{})
	var runs atomic.Int32
	s.Submit(Job{Key: "read", Priority: PriorityBackground, Run: func(context.Context, uint64) {
		if runs.Add(1) == 1 {
			close(started)
			<-gate
		}
	}})
	<-started
	s.Promote("read", PrioritySelected)
	close(gate)
	s.Wait()
	if runs.Load() != 1 {
		t.Fatal("promotion repeated an active job")
	}
}
