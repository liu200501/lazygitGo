package sshworkspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Ping asks the other end for an answer on the connection itself, without
// starting a command there. It returns once an answer arrives, the transport
// ends or ctx does, so a connection that died while the computer slept cannot
// hold its caller. Giving up leaves the connection as it is.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.ssh == nil {
		return errors.New("SSH client is nil or uninitialized")
	}
	answered := make(chan error, 1)
	safego.Go(func() {
		// Servers refuse the request they do not know, which is an answer too.
		_, _, err := c.ssh.SendRequest("keepalive@openssh.com", true, nil)
		answered <- err
	})
	select {
	case err := <-answered:
		if err != nil {
			return fmt.Errorf("SSH connection does not answer: %w", err)
		}
		return nil
	case <-c.done:
		return errors.New("SSH connection has ended")
	case <-ctx.Done():
		return ctx.Err()
	}
}
