package termhost

import (
	"net"
	"slices"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const (
	// windowFull is how much a window may leave unread before the shell waits
	// for it, for clientWait at most.
	windowFull = 1 << 20
	// holdWait is how long a window waits for what the shell shows. It then
	// goes on with what comes next.
	holdWait = 5 * time.Second
)

// viewer is a connection that shows a shell. What it is told goes through a
// queue, so that one that does not read holds up nobody who has the shell.
type viewer struct {
	conn net.Conn

	mu      sync.Mutex
	changed *sync.Cond
	queue   [][]byte
	bytes   int
	// holding says that the queue waits for what comes ahead of it.
	holding bool
	over    bool
	// leaving says it closes once it has read the queue.
	leaving bool
	// moved is when the window last read something.
	moved time.Time
}

func newViewer(conn net.Conn) *viewer {
	w := &viewer{conn: conn, moved: time.Now()}
	w.changed = sync.NewCond(&w.mu)
	safego.Go(w.run)
	return w
}

func (w *viewer) run() {
	defer w.close()
	for {
		w.mu.Lock()
		for (len(w.queue) == 0 && !w.leaving || w.holding) && !w.over {
			w.changed.Wait()
		}
		if w.over || len(w.queue) == 0 {
			w.mu.Unlock()
			return
		}
		next := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		_ = w.conn.SetWriteDeadline(time.Now().Add(clientWait))
		if _, err := w.conn.Write(next); err != nil {
			return
		}
		w.mu.Lock()
		w.bytes -= len(next)
		w.moved = time.Now()
		w.changed.Broadcast()
		w.mu.Unlock()
	}
}

func (w *viewer) close() {
	w.mu.Lock()
	w.over = true
	w.queue = nil
	w.changed.Broadcast()
	w.mu.Unlock()
	w.conn.Close()
}

// leave closes the window because another one shows the shell, and tells it so.
func (w *viewer) leave() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.over {
		return
	}
	w.queue = [][]byte{messageOf(msgTaken, nil)}
	w.holding, w.leaving = false, true
	w.changed.Broadcast()
}

func (w *viewer) closed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.over
}

func (w *viewer) tell(kind byte, body []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.push(messageOf(kind, body))
}

// output tells output, in pieces the window accepts.
func (w *viewer) output(p []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, message := range outputMessages(p) {
		w.push(message)
	}
}

func outputMessages(p []byte) (messages [][]byte) {
	for len(p) > 0 {
		n := min(len(p), outputChunk)
		messages = append(messages, messageOf(msgOutput, p[:n]))
		p = p[n:]
	}
	return messages
}

func (w *viewer) push(message []byte) {
	if w.over || w.leaving {
		return
	}
	w.queue = append(w.queue, message)
	w.bytes += len(message)
	w.changed.Broadcast()
}

// hold keeps back what the window is told from here on until release. What the
// shell showed until now comes ahead then.
func (w *viewer) hold() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.holding = true
	w.queue = slices.DeleteFunc(w.queue, func(message []byte) bool {
		return message[0] == msgOutput || message[0] == msgSize || message[0] == msgClear
	})
	w.bytes = 0
	for _, message := range w.queue {
		w.bytes += len(message)
	}
}

func (w *viewer) held() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.holding && !w.over
}

// release lets the queue go, with ahead before it. It is false when the window
// was not held.
func (w *viewer) release(ahead ...[]byte) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.holding || w.over {
		return false
	}
	w.holding = false
	for _, message := range ahead {
		w.bytes += len(message)
	}
	w.queue = append(ahead, w.queue...)
	w.moved = time.Now()
	w.changed.Broadcast()
	return true
}

// settle waits until the window has read most of what it was told, and gives up
// one that reads nothing for clientWait.
func (w *viewer) settle() {
	w.mu.Lock()
	since := time.Now()
	for !w.over && w.bytes > windowFull {
		if w.moved.After(since) {
			since = w.moved
		}
		left := clientWait - time.Since(since)
		if left <= 0 {
			w.mu.Unlock()
			w.close()
			return
		}
		timer := time.AfterFunc(left, w.changed.Broadcast)
		w.changed.Wait()
		timer.Stop()
	}
	w.mu.Unlock()
}
