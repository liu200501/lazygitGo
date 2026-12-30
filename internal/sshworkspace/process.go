package sshworkspace

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Process is a command that keeps running on the remote host while the caller
// talks to it, as a language server does. It holds one SSH session until it
// ends. Closing the connection ends it as well.
type Process struct {
	// Stdin and Stdout are the process's own; Stdout ends with it.
	Stdin   io.WriteCloser
	Stdout  io.Reader
	session *ssh.Session
}

// Start runs a quoted command in options.Dir and returns once it runs. ctx
// bounds only the start. Of the streams in options only Stderr is used; the
// others are the Process's.
func (c *Client) Start(ctx context.Context, options ExecOptions, name string, args ...string) (*Process, error) {
	command, err := ShellCommand(name, args...)
	if err != nil {
		return nil, err
	}
	// The shell makes way for the process, so that nothing is between it and
	// what started it when either ends.
	command = "exec " + command
	if options.Dir != "" {
		if strings.ContainsRune(options.Dir, '\x00') {
			return nil, errors.New("remote working directory contains NUL")
		}
		command = "cd -- " + ShellQuote(options.Dir) + " && " + command
	}
	session, err := c.commandSession(ctx)
	if err != nil {
		return nil, err
	}
	process := &Process{session: session}
	session.Stderr = options.Stderr
	if process.Stdin, err = session.StdinPipe(); err == nil {
		process.Stdout, err = session.StdoutPipe()
	}
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	started := make(chan struct{})
	safego.Go(func() {
		select {
		case <-ctx.Done():
			_ = session.Close()
		case <-started:
		}
	})
	err = session.Start(command)
	close(started)
	if err != nil {
		_ = session.Close()
		return nil, errors.Join(ctx.Err(), err)
	}
	return process, nil
}

// Wait is called once Stdout has ended or is not wanted any more, and returns
// how the process ended. One that lingers after that is killed.
func (p *Process) Wait() error {
	linger := time.AfterFunc(time.Second, p.Kill)
	defer linger.Stop()
	err := p.session.Wait()
	_ = p.session.Close()
	return err
}

// Kill ends the process and its session.
func (p *Process) Kill() {
	_ = p.session.Signal(ssh.SIGKILL)
	_ = p.session.Close()
}
