package sshworkspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// keeperScript keeps a shell running on the host while nobody is connected. It
// needs Python 3 there, and is given to it on the command line: nothing is
// installed.
//
//go:embed keeper.py
var keeperScript string

// keeperLine is the script without what it does not need to run.
var keeperLine = regexp.MustCompile(`(?m)^#.*\n`).ReplaceAllString(strings.ReplaceAll(keeperScript, "\r\n", "\n"), "")

// What the keeper says before the shell's own output, and after what it kept.
const (
	keeperHello = "\x00lazygitgo "
	KeeperReady = "\x00lazygitgo now\x00"
)

// KeepsShells says whether shells can outlast this connection.
func (c *Client) KeepsShells(ctx context.Context) bool { return c.Python3Available(ctx) }

// OpenKeptTerminal connects to the shell with that ID, or starts it in dir. found
// says there was one: what it wrote before comes first, up to KeeperReady. The
// shell has its ID in the variable named mark.
func (c *Client) OpenKeptTerminal(ctx context.Context, options TerminalOptions, id, dir, mark string) (terminal *Terminal, rest []byte, found bool, err error) {
	options.Command = "exec python3 -I -c " + ShellQuote(keeperLine) + " attach " + ShellQuote(id) + " " + ShellQuote(dir) + " " + ShellQuote(mark)
	terminal, err = c.OpenTerminal(ctx, options)
	if err != nil {
		return nil, nil, false, err
	}
	stop := context.AfterFunc(ctx, func() { _ = terminal.Close() })
	defer stop()
	slow := time.AfterFunc(15*time.Second, func() { _ = terminal.Close() })
	defer slow.Stop()
	// A start-up file of the host may write something first.
	var read []byte
	buffer := make([]byte, 4096)
	for len(read) < 1<<16 {
		n, readErr := terminal.Read(buffer)
		read = append(read, buffer[:n]...)
		if _, after, ok := strings.Cut(string(read), keeperHello); ok {
			if state, output, ok := strings.Cut(after, "\x00"); ok {
				return terminal, []byte(output), state == "old", nil
			}
		}
		if readErr != nil {
			break
		}
	}
	_ = terminal.Close()
	if err := ctx.Err(); err != nil {
		return nil, nil, false, err
	}
	said := strings.TrimSpace(string(read))
	if said == "" {
		return nil, nil, false, errors.New("the shell on the host did not start")
	}
	return nil, nil, false, fmt.Errorf("the shell on the host did not start: %s", said[:min(len(said), 300)])
}

// EndKeptTerminals ends shells of OpenKeptTerminal.
func (c *Client) EndKeptTerminals(ctx context.Context, ids ...string) error {
	_, err := c.Run(ctx, "/", "python3", append([]string{"-I", "-c", keeperLine, "kill"}, ids...)...)
	return err
}
