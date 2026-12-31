package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"path/filepath"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The shells on SSH hosts and in containers go on when the connection is lost,
// their repository's tab closes or the app quits, where the host has Python 3
// (sshworkspace/keeper.py). What the app knows of them is an ID.

// remoteTerminalKeeper is a connection whose host can keep shells.
type remoteTerminalKeeper interface {
	KeepsShells(ctx context.Context) bool
	OpenKeptTerminal(ctx context.Context, options sshworkspace.TerminalOptions, id, dir, mark string) (*sshworkspace.Terminal, []byte, bool, error)
	EndKeptTerminals(ctx context.Context, ids ...string) error
}

// openKeptRemote connects to a kept shell or starts one. It is nil without an
// error where the host cannot keep any.
func openKeptRemote(ctx context.Context, client remoteWorkspaceClient, id, dir string) (*remoteTerminalConn, error) {
	keeper, ok := client.(remoteTerminalKeeper)
	if !ok || !keeper.KeepsShells(ctx) {
		return nil, ctx.Err()
	}
	opened, rest, found, err := keeper.OpenKeptTerminal(ctx, sshworkspace.TerminalOptions{Columns: 80, Rows: 24}, id, dir, agents.MarkerVariable)
	if err != nil {
		return nil, err
	}
	made := &remoteTerminalConn{terminal: opened, client: client, mark: id, kept: true, found: found, rest: rest}
	made.past.Store(found)
	return made, nil
}

// repliesSettle is how long after a shell's old output the terminal may still
// answer what a program asked it back then.
const repliesSettle = 300 * time.Millisecond

func (c *remoteTerminalConn) in() io.Reader {
	if c.source != nil {
		return c.source
	}
	return c.terminal
}

func (c *remoteTerminalConn) out() io.Writer {
	if c.sink != nil {
		return c.sink
	}
	return c.terminal
}

// Read gives what the shell wrote before first. The shell gets no answers to it.
func (c *remoteTerminalConn) Read(data []byte) (int, error) {
	for {
		if c.past.Load() {
			ready := []byte(sshworkspace.KeeperReady)
			whole := bytes.Index(c.rest, ready)
			if whole == 0 {
				c.rest = c.rest[len(ready):]
				// This read comes after the terminal took in all of it.
				c.quiet.Store(time.Now().Add(repliesSettle).UnixNano())
				c.past.Store(false)
				continue
			}
			if whole < 0 {
				whole = len(c.rest) - len(ready) // it may have come in part
			}
			if whole > 0 {
				n := copy(data, c.rest[:whole])
				c.rest = c.rest[n:]
				return n, nil
			}
			buffer := make([]byte, 32<<10)
			n, err := c.in().Read(buffer)
			c.rest = append(c.rest, buffer[:n]...)
			if err != nil {
				c.past.Store(false)
			}
			continue
		}
		if len(c.rest) > 0 {
			n := copy(data, c.rest)
			c.rest = c.rest[n:]
			return n, nil
		}
		return c.in().Read(data)
	}
}

func (c *remoteTerminalConn) Write(data []byte) (int, error) {
	if c.past.Load() || len(data) > 3 && data[0] == 0x1b && time.Now().UnixNano() < c.quiet.Load() {
		return len(data), nil
	}
	return c.out().Write(data)
}

// keepsRemoteTerminals says whether new shells on the host are to be kept.
func (a *app) keepsRemoteTerminals() bool {
	return terminalBackgroundEnabled && a.settings.KeepTerminals && !a.cardOnly
}

// endRemoteTerminal ends a kept shell because its terminal was closed.
func (a *app) endRemoteTerminal(session terminalSessionState) {
	client, _ := session.away.place.(remoteWorkspaceClient)
	if client == nil {
		client, _ = a.remoteWorkspaceClient()
	}
	if client == nil {
		return
	}
	id, location := session.remoteID, a.location
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client, lease, err := a.freshRemoteClient(ctx, client, location, false)
		if err == nil {
			if lease != nil {
				defer lease.Close()
			}
			if keeper, ok := client.(remoteTerminalKeeper); ok {
				err = keeper.EndKeptTerminals(ctx, id)
			}
		}
		if err != nil {
			log.Printf("end a terminal on the host: %v", err)
		}
	}()
}

// remoteRetries are the waits before a lost shell is looked for again; the last
// is for all later ones, until remoteRetryLimit of them.
var remoteRetries = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second}

const remoteRetryLimit = 120

// retryRemoteTerminal connects to a kept shell again after a wait, and says so
// over its terminal.
func (a *app) retryRemoteTerminal(session *terminalSessionState) {
	if session.retries >= remoteRetryLimit {
		return
	}
	wait := remoteRetries[min(session.retries, len(remoteRetries)-1)]
	session.retries++
	session.ended = tr("The connection to the SSH host was lost. The terminal goes on there; connecting again…")
	id, attempt, generation := session.id, session.attempt, a.generation
	safego.AfterFunc(wait, func() {
		a.updateChanged(func() bool {
			index, current := a.terminalSessionByID(id)
			if current == nil || generation != a.generation || current.attempt != attempt || current.ended == "" {
				return false
			}
			current.quietly = true
			a.resumeAway(current)
			a.startTerminalAt(index)
			return a.terminalVisible()
		})
	})
}

// mayReconnect says a failure may be over later: the host or the network is
// away. One to do with who the user is stays, and is not tried again.
func mayReconnect(err error) bool {
	return retryableConnectionError(err) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}

// keptPlace is where the layout of the page's terminals is saved, and the root
// it is for. Those of other hosts are apart, as no list of repositories here
// has them.
func (a *app) keptPlace() (store termhost.Store, root string) {
	store, root = a.terminalStore(), a.snapshot.Root
	if a.location.IsRemote() && store.Dir != "" {
		return termhost.Store{Dir: filepath.Join(store.Dir, "remote")}, a.location.String()
	}
	return store, root
}

// resumeAway has the agent's conversation go on should the host have no shell of
// the terminal's any more, as after it started again. It is typed into a new one
// only.
func (a *app) resumeAway(session *terminalSessionState) {
	if !a.settings.ResumeAgentsOff && session.agent.Conversation != "" && session.resume == "" && !a.takenElsewhere(session) {
		session.resume = agents.ResumeCommand(session.agent.Agent, session.agent.Conversation)
	}
}

// savedRemoteTerminal is a terminal of another host as it was saved. The shell is
// taken up again if it still runs.
func (a *app) savedRemoteTerminal(saved keptTerminal) terminalSessionState {
	session := terminalSessionState{id: saved.Session, groupID: saved.Group, name: saved.Name, key: saved.Key, remoteID: saved.Remote, remoteDir: saved.Dir, agent: saved.agentNote}
	a.resumeAway(&session)
	return session
}
