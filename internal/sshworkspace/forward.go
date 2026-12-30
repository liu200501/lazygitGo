package sshworkspace

import (
	"context"
	"errors"
	"fmt"
	"net"

	"golang.org/x/crypto/ssh"
)

var (
	// ErrForwardingRefused: the SSH server passes no connections on, which
	// AllowTcpForwarding or PermitOpen of its settings decide.
	ErrForwardingRefused = errors.New("forwarding is not allowed by the SSH server")
	// ErrNotReachedFromThere: the machine itself found no way to the address.
	ErrNotReachedFromThere = errors.New("not reached from the workspace's machine")
)

// DialContext connects to a TCP address from the remote machine: it looks the name
// up, and its network, VPN and firewall apply. The connection ends with the client.
func (c *Client) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := openCancelable(ctx, func() (net.Conn, error) { return c.ssh.Dial(network, address) }, func(conn net.Conn) {
		if conn != nil {
			_ = conn.Close()
		}
	})
	if err == nil {
		return conn, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("%s: %w: %w", address, ErrNotReachedFromThere, ctxErr)
	}
	var rejected *ssh.OpenChannelError
	if !errors.As(err, &rejected) {
		return nil, err
	}
	if rejected.Reason == ssh.Prohibited || rejected.Reason == ssh.UnknownChannelType {
		return nil, fmt.Errorf("%s: %w", address, ErrForwardingRefused)
	}
	return nil, fmt.Errorf("%s: %w (%s)", address, ErrNotReachedFromThere, rejected.Message)
}
