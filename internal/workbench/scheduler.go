package workbench

import (
	"context"
	"sync"
	"time"
)

// Priority orders waiting jobs; a smaller value runs first.
type Priority uint8

const (
	// PrioritySelected is what the user asked for or has selected.
	PrioritySelected Priority = iota
	// PriorityVisible is a row on screen.
	PriorityVisible
	// PriorityBackground is everything else.
	PriorityBackground

	priorityLevels
)

// Job is one unit of work. Jobs with the same key are one job: asking again
// while it waits changes nothing but its priority, and asking while it runs
// makes it run once more afterwards, so the answer is never older than the
// request.
type Job struct {
	Key      string
	Priority Priority
	// Timeout bounds one run; zero means no limit beyond cancellation.
	Timeout time.Duration
	// Run does the work. gen is the generation the job was queued in: a result
	// that arrives after Reset must check Valid(gen) before it is applied.
	// Run must not panic; the scheduler does not hide a panic.
	Run func(ctx context.Context, gen uint64)
}

type job struct {
	Job
	gen    uint64
	queued bool
	level  Priority
	cancel context.CancelFunc
	rerun  bool
}

// Scheduler runs jobs on a few goroutines. The goroutines exist only while
// there is work: an idle scheduler holds none, which is what a hidden page
// wants. All methods are safe for concurrent use.
type Scheduler struct {
	mu        sync.Mutex
	idle      *sync.Cond
	workers   int
	maxQueued int
	running   int
	busy      int
	queuedN   int
	queues    [priorityLevels][]*job
	jobs      map[string]*job
	gen       uint64
	closed    bool
}

// NewScheduler makes a scheduler that runs at most workers jobs at once.
// maxQueued bounds how many background jobs may wait; further background jobs
// are refused rather than piled up. Zero means no bound.
func NewScheduler(workers, maxQueued int) *Scheduler {
	s := &Scheduler{workers: max(1, workers), maxQueued: maxQueued, jobs: map[string]*job{}}
	s.idle = sync.NewCond(&s.mu)
	return s
}

// Gen is the current generation.
func (s *Scheduler) Gen() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

// Valid reports whether work queued in generation gen still matters.
func (s *Scheduler) Valid(gen uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && gen == s.gen
}

// Submit queues a job. It reports false when the scheduler is closed or the
// background queue is full.
func (s *Scheduler) Submit(j Job) bool {
	if j.Run == nil {
		return false
	}
	if j.Priority >= priorityLevels {
		j.Priority = PriorityBackground
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if existing := s.jobs[j.Key]; existing != nil {
		existing.Run, existing.Timeout = j.Run, j.Timeout
		if j.Priority < existing.level {
			existing.level = j.Priority
			if existing.queued {
				s.queues[existing.level] = append(s.queues[existing.level], existing)
			}
		}
		if !existing.queued {
			existing.rerun = true
		}
		return true
	}
	if j.Priority == PriorityBackground && s.maxQueued > 0 && s.queuedN >= s.maxQueued {
		return false
	}
	entry := &job{Job: j, gen: s.gen, level: j.Priority}
	s.jobs[j.Key] = entry
	s.enqueueLocked(entry)
	s.startWorkersLocked()
	return true
}

func (s *Scheduler) enqueueLocked(j *job) {
	j.queued = true
	s.queuedN++
	s.queues[j.level] = append(s.queues[j.level], j)
}

func (s *Scheduler) startWorkersLocked() {
	for s.running < s.workers && s.running-s.busy < s.queuedN {
		s.running++
		go s.work()
	}
}

// popLocked takes the next waiting job. An entry left behind by a priority
// change or a cancel is skipped.
func (s *Scheduler) popLocked() *job {
	for level := range s.queues {
		queue := s.queues[level]
		for len(queue) > 0 {
			j := queue[0]
			queue[0] = nil
			queue = queue[1:]
			if j.queued && int(j.level) == level && s.jobs[j.Key] == j {
				s.queues[level] = queue
				j.queued = false
				s.queuedN--
				return j
			}
		}
		s.queues[level] = queue[:0]
	}
	return nil
}

func (s *Scheduler) work() {
	for {
		s.mu.Lock()
		j := s.popLocked()
		if j == nil {
			s.running--
			s.idle.Broadcast()
			s.mu.Unlock()
			return
		}
		var ctx context.Context
		var cancel context.CancelFunc
		if j.Timeout > 0 {
			ctx, cancel = context.WithTimeout(context.Background(), j.Timeout)
		} else {
			ctx, cancel = context.WithCancel(context.Background())
		}
		j.cancel = cancel
		s.busy++
		run, gen := j.Run, j.gen
		s.mu.Unlock()

		run(ctx, gen)
		cancel()

		s.mu.Lock()
		s.busy--
		j.cancel = nil
		if s.jobs[j.Key] == j {
			if j.rerun && !s.closed {
				j.rerun, j.gen = false, s.gen
				s.enqueueLocked(j)
				s.startWorkersLocked()
			} else {
				delete(s.jobs, j.Key)
			}
		}
		s.idle.Broadcast()
		s.mu.Unlock()
	}
}

// Promote raises the priority of a waiting read without requesting a
// second run if a worker has already started it.
func (s *Scheduler) Promote(key string, priority Priority) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[key]; j != nil && j.queued && priority < j.level {
		j.level = priority
		s.queues[priority] = append(s.queues[priority], j)
	}
}

// Cancel drops a waiting job and cancels a running one. A running job that
// ignores its context finishes anyway; guard its result with Valid.
func (s *Scheduler) Cancel(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[key]
	if j == nil {
		return
	}
	delete(s.jobs, key)
	if j.queued {
		j.queued = false
		s.queuedN--
	}
	if j.cancel != nil {
		j.cancel()
	}
	s.idle.Broadcast()
}

// Reset cancels everything and starts a new generation, so results still on
// their way back are recognised as old. It returns the new generation.
func (s *Scheduler) Reset() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropAllLocked()
	s.gen++
	return s.gen
}

// Close cancels everything and refuses further jobs.
func (s *Scheduler) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.dropAllLocked()
	s.gen++
}

func (s *Scheduler) dropAllLocked() {
	for _, j := range s.jobs {
		j.queued = false
		if j.cancel != nil {
			j.cancel()
		}
	}
	clear(s.jobs)
	for level := range s.queues {
		clear(s.queues[level])
		s.queues[level] = nil
	}
	s.queuedN = 0
	s.idle.Broadcast()
}

// Pending is how many jobs wait or run.
func (s *Scheduler) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

// Active is how many worker goroutines exist right now. It is zero when idle.
func (s *Scheduler) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Wait blocks until nothing waits or runs. It is meant for tests and shutdown.
func (s *Scheduler) Wait() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.jobs) > 0 || s.running > 0 {
		s.idle.Wait()
	}
}
