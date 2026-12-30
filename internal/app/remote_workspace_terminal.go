package app

import (
	"context"
	"errors"
	"io"
	"math"
	"path"
	"strings"
	"sync/atomic"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// remoteTerminalConn adapts the SSH uint32 PTY API to MyGo's signed cell
// dimensions. Every terminal owns its own conn; Close and Resize never touch
// another terminal channel on the shared SSH client.
type remoteTerminalConn struct {
	terminal *sshworkspace.Terminal
	// lease holds a connection made for this terminal alone, after the
	// repository's own was lost.
	lease io.Closer
	// client is the connection the shell is on, and mark what it is told by there.
	client remoteWorkspaceClient
	mark   string
	// kept says the shell outlasts the connection, and found that it ran
	// already. rest is output that was read but not given on, past says it is
	// still from before, and quiet until when answers to that are dropped.
	kept, found bool
	rest        []byte
	past        atomic.Bool
	quiet       atomic.Int64
	// source and sink stand in for the terminal in tests.
	source io.Reader
	sink   io.Writer
}

func (c *remoteTerminalConn) ExitStatus() (int, bool) { return c.terminal.ExitStatus() }
func (c *remoteTerminalConn) Close() error {
	err := c.terminal.Close()
	if c.lease != nil {
		err = errors.Join(err, c.lease.Close())
	}
	return err
}
func (c *remoteTerminalConn) Resize(columns, rows int) error {
	columns, rows = max(1, columns), max(1, rows)
	columns, rows = min(columns, math.MaxUint32), min(rows, math.MaxUint32)
	return c.terminal.Resize(uint32(columns), uint32(rows))
}

type remoteTerminalOpener interface {
	OpenTerminal(context.Context, sshworkspace.TerminalOptions) (*sshworkspace.Terminal, error)
}

func openRemoteTerminal(ctx context.Context, client remoteWorkspaceClient, root string) (*remoteTerminalConn, error) {
	opener, ok := client.(remoteTerminalOpener)
	if !ok {
		return nil, errors.New("SSH workspace does not provide interactive terminals")
	}
	// The login shell is started in the repository directly by an exec request:
	// no line is typed into a shell, so it cannot reach the remote history, be
	// swallowed by a startup file's prompt, or flash on screen. -l keeps the
	// environment a login shell would have had. sh starts it, as fish, which may
	// be the one that reads this, does not know ${SHELL:-…}.
	mark := awayMark()
	command := "cd -- " + sshworkspace.ShellQuote(root) + " && exec env " + agents.MarkerVariable + "=" + mark + " sh -c " + sshworkspace.ShellQuote(`exec "${SHELL:-/bin/sh}" -l`)
	terminal, err := opener.OpenTerminal(ctx, sshworkspace.TerminalOptions{Columns: 80, Rows: 24, Command: command})
	if err != nil {
		return nil, err
	}
	connection := &remoteTerminalConn{terminal: terminal, client: client, mark: mark}
	return connection, nil
}

// freshRemoteClient gives a terminal a live connection. The repository's own is
// used while it lasts; once it has dropped, the pool dials the host again, and
// the returned lease keeps that connection for as long as the terminal is open.
// Without ask it fails where the user would have to answer something.
func (a *app) freshRemoteClient(ctx context.Context, client remoteWorkspaceClient, location workspace.Location, ask bool) (remoteWorkspaceClient, io.Closer, error) {
	current, ok := client.(*sshworkspace.Client)
	if !ok || current == nil {
		return client, nil, nil
	}
	select {
	case <-current.Done():
	default:
		return client, nil, nil
	}
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return client, nil, nil
	}
	lease, err := opener.acquireInstead(ctx, location, nil, ask)
	if err != nil {
		return nil, nil, err
	}
	return lease.Client(), lease, nil
}

// remoteTerminalFileLink resolves a printed path against cwd, the directory the
// remote shell last reported, or against root when it reports none.
func remoteTerminalFileLink(root, cwd, link string) (string, int, bool) {
	link = strings.TrimSpace(link)
	if root == "" || link == "" || !path.IsAbs(root) {
		return "", 0, false
	}
	name, line := splitTerminalLine(link)
	if terminalLinkHasScheme(name) || name == "~" || strings.HasPrefix(name, "~/") {
		return "", 0, false
	}
	var relative string
	if path.IsAbs(name) {
		cleanRoot, cleanName := path.Clean(root), path.Clean(name)
		switch {
		case cleanName == cleanRoot:
			return "", 0, false
		case strings.HasPrefix(cleanName, cleanRoot+"/"):
			relative = strings.TrimPrefix(cleanName, cleanRoot+"/")
		default:
			return "", 0, false
		}
	} else {
		if !path.IsAbs(cwd) {
			cwd = root
		}
		cleanRoot, cleanName := path.Clean(root), path.Join(cwd, name)
		if !strings.HasPrefix(cleanName, strings.TrimSuffix(cleanRoot, "/")+"/") {
			return "", 0, false
		}
		relative = strings.TrimPrefix(cleanName, strings.TrimSuffix(cleanRoot, "/")+"/")
	}
	if !validCodeManagedPath(relative) {
		return "", 0, false
	}
	return relative, line, true
}
