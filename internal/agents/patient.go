package agents

import (
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// patient does what may never come back, such as reading the memory of a process
// that hangs or a file on a server that is gone. One thing is not begun twice, so
// what hangs costs one goroutine and holds up nothing else.
type patient[K comparable, V any] struct {
	mu   sync.Mutex
	open map[K]*attempt[V]
}

type attempt[V any] struct {
	done  chan struct{}
	value V
}

// do gives what work returns if it does within the wait. What comes later is the
// answer the next time that is asked, which does not wait again.
func (p *patient[K, V]) do(key K, wait time.Duration, work func() V) (value V, ok bool) {
	p.mu.Lock()
	try := p.open[key]
	if try != nil {
		wait = 0
	} else {
		if p.open == nil {
			p.open = map[K]*attempt[V]{}
		}
		if len(p.open) > 100 {
			// Answers that came late to what nobody asks any more.
			for key, old := range p.open {
				select {
				case <-old.done:
					delete(p.open, key)
				default:
				}
			}
		}
		try = &attempt[V]{done: make(chan struct{})}
		p.open[key] = try
		go func() {
			defer close(try.done)
			defer safego.Recover()
			try.value = work()
		}()
	}
	p.mu.Unlock()
	select {
	case <-try.done:
	default:
		if wait <= 0 {
			return value, false
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-try.done:
		case <-timer.C:
			return value, false
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.open[key] == try {
		delete(p.open, key)
	}
	return try.value, true
}

const (
	// processWait is how long one process has to tell of itself.
	processWait = 200 * time.Millisecond
	// filesWait is how long the files of an agent may take to read.
	filesWait = 700 * time.Millisecond
)
