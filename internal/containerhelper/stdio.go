//go:build linux || darwin

package containerhelper

import (
	"io"
	"net"
	"time"
)

// Stdio is the connection over a process's own input and output.
func Stdio(in io.ReadCloser, out io.WriteCloser) net.Conn { return stdio{in, out} }

type stdio struct {
	in  io.ReadCloser
	out io.WriteCloser
}

func (c stdio) Read(p []byte) (int, error)     { return c.in.Read(p) }
func (c stdio) Write(p []byte) (int, error)    { return c.out.Write(p) }
func (c stdio) Close() error                   { _ = c.in.Close(); return c.out.Close() }
func (stdio) LocalAddr() net.Addr              { return &net.UnixAddr{Name: "stdio", Net: "unix"} }
func (stdio) RemoteAddr() net.Addr             { return &net.UnixAddr{Name: "stdio", Net: "unix"} }
func (stdio) SetDeadline(time.Time) error      { return nil }
func (stdio) SetReadDeadline(time.Time) error  { return nil }
func (stdio) SetWriteDeadline(time.Time) error { return nil }
