package termhost

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// busyWait is how long Busy waits for the host.
const busyWait = 500 * time.Millisecond

// Conn is a window's connection to a shell, as terminal.Options.Conn takes it
// with ResizeByConn. Closing it leaves the shell running.
type Conn struct {
	Ref
	// Marks is for terminal.Options.ShellIntegration.
	Marks bool

	conn net.Conn
	in   *bufio.Reader
	rest []byte // of the output read last

	writing sync.Mutex
	bound   chan struct{}
	resize  func(cols, rows int)
	clear   func()
	closed  chan struct{}
	once    sync.Once

	busy chan bool
	// exit is the shell's exit code, once exited is set.
	exit   atomic.Int64
	exited atomic.Bool
	// tells is reply.Tells, and taken that it did.
	tells bool
	taken atomic.Bool
}

func newConn(conn net.Conn, in *bufio.Reader, ref Ref, answer reply) *Conn {
	return &Conn{Ref: ref, Marks: answer.Marks, tells: answer.Tells, conn: conn, in: in, bound: make(chan struct{}), closed: make(chan struct{}), busy: make(chan bool, 1)}
}

// Bind gives the connection the terminal that reads it: the size its screen is
// to take, and the clearing of it, come in order with the output. Reading waits
// for it. Call it once.
func (c *Conn) Bind(resize func(cols, rows int), clear func()) {
	c.resize, c.clear = resize, clear
	close(c.bound)
}

func (c *Conn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	select {
	case <-c.bound:
	case <-c.closed:
		return 0, io.EOF
	}
	for len(c.rest) == 0 {
		kind, body, err := readMessage(c.in)
		if err != nil {
			return 0, io.EOF
		}
		switch kind {
		case msgOutput:
			c.rest = body
		case msgSize:
			if to, ok := decodeSize(body); ok {
				c.resize(to.cols, to.rows)
			}
		case msgClear:
			c.clear()
		case msgBusy:
			select {
			case c.busy <- len(body) > 0 && body[0] != 0:
			default:
			}
		case msgExit:
			if len(body) == 4 {
				c.exit.Store(int64(int32(binary.BigEndian.Uint32(body))))
				c.exited.Store(true)
			}
			return 0, io.EOF
		case msgTaken:
			c.taken.Store(true)
			return 0, io.EOF
		}
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

func (c *Conn) send(kind byte, body []byte) error {
	c.writing.Lock()
	defer c.writing.Unlock()
	return writeMessage(c.conn, kind, body)
}

func (c *Conn) Write(p []byte) (int, error) {
	for sent := 0; sent < len(p); {
		n := min(len(p)-sent, outputChunk)
		if err := c.send(msgInput, p[sent:sent+n]); err != nil {
			return sent, err
		}
		sent += n
	}
	return len(p), nil
}

// Resize asks for a size, which the output then takes (Bind).
func (c *Conn) Resize(cols, rows int) error { return c.ResizePixels(cols, rows, 0, 0) }

// ResizePixels is Resize with the size of a cell.
func (c *Conn) ResizePixels(cols, rows, cellWidth, cellHeight int) error {
	return c.send(msgSize, size{cols, rows, cellWidth, cellHeight}.encode())
}

// Clear asks for the screen to be cleared.
func (c *Conn) Clear() { _ = c.send(msgClear, nil) }

// Busy reports whether the shell runs something. A host that does not answer in
// time counts as busy, so that nothing is ended unasked.
func (c *Conn) Busy() bool {
	select {
	case <-c.closed:
		return false
	default:
	}
	if c.exited.Load() {
		return false
	}
	select {
	case <-c.busy: // an answer that came too late for the last question
	default:
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(busyWait))
	err := c.send(msgBusy, nil)
	_ = c.conn.SetWriteDeadline(time.Time{})
	if err != nil {
		return false
	}
	select {
	case busy := <-c.busy:
		return busy
	case <-c.closed:
		return false
	case <-time.After(busyWait):
		return true
	}
}

// ExitStatus is the shell's exit code; false when the connection was lost, and
// the shell may still run.
func (c *Conn) ExitStatus() (int, bool) { return int(c.exit.Load()), c.exited.Load() }

// Taken says whether the connection ended because another window shows the
// shell, which is no reason to take it back. A host of an older version does
// not tell, and told is false.
func (c *Conn) Taken() (taken, told bool) { return c.taken.Load(), c.tells }

// Close leaves the shell.
func (c *Conn) Close() error {
	var err error
	c.once.Do(func() { close(c.closed); err = c.conn.Close() })
	return err
}
