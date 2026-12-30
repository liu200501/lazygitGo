package termhost

import (
	"sync"
	"sync/atomic"
	"time"
)

// A program that ended may have written what nobody read yet, and what it
// started may write on. restQuiet is how long nothing has to come for the
// terminal to be closed; restLong ends the wait for a terminal that never gets
// quiet, and restStuck that for one whose output nobody takes.
const (
	restQuiet = 100 * time.Millisecond
	restLong  = 3 * time.Second
	restStuck = 20 * time.Second
)

// drain follows the reading of a terminal's output.
type drain struct {
	// since is when the read at hand began, 0 between two.
	since atomic.Int64
	// over is closed once a read found the end.
	over chan struct{}
	once sync.Once
}

func newDrain() *drain { return &drain{over: make(chan struct{})} }

func (d *drain) read(read func([]byte) (int, error), b []byte) (int, error) {
	d.since.Store(time.Now().UnixNano())
	n, err := read(b)
	d.since.Store(0)
	if err != nil {
		d.once.Do(func() { close(d.over) })
	}
	return n, err
}

// rest waits, after the program has ended, until its output was read.
func (d *drain) rest() {
	began := time.Now()
	wait := restQuiet
	for {
		select {
		case <-d.over:
			return
		case <-time.After(wait):
		}
		since, passed := d.since.Load(), time.Since(began)
		if since != 0 && (time.Since(time.Unix(0, since)) >= restQuiet || passed >= restLong) || passed >= restStuck {
			return
		}
		wait = 10 * time.Millisecond
	}
}
