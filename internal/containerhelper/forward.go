//go:build linux || darwin

package containerhelper

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// dialDelay is how long an address may take to answer.
const dialDelay = 20 * time.Second

// forward connects one channel to a TCP address, as the network of the container
// sees it (RFC 4254, 7.2). The app asks for it to reach a Git server that only the
// container can.
func forward(ctx context.Context, next ssh.NewChannel) {
	var asked struct {
		Host       string
		Port       uint32
		OriginHost string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(next.ExtraData(), &asked); err != nil || asked.Port == 0 || asked.Port > 65535 {
		_ = next.Reject(ssh.ConnectionFailed, "no address")
		return
	}
	dialer := net.Dialer{Timeout: dialDelay}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(asked.Host, strconv.FormatUint(uint64(asked.Port), 10)))
	if err != nil {
		_ = next.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	defer conn.Close()
	channel, requests, err := next.Accept()
	if err != nil {
		return
	}
	defer channel.Close()
	go ssh.DiscardRequests(requests)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	var copies sync.WaitGroup
	copies.Go(func() {
		_, _ = io.Copy(conn, channel)
		_ = conn.(*net.TCPConn).CloseWrite()
	})
	_, _ = io.Copy(channel, conn)
	_ = channel.CloseWrite()
	copies.Wait()
}
