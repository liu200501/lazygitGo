package sshworkspace

import (
	"bytes"
	"context"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// StartPython3Probe checks once per SSH transport while Git discovers the
// repository. Only a consumer of the optional file-statistics helper waits.
func (c *Client) StartPython3Probe() {
	c.pythonOnce.Do(func() {
		c.pythonReady = make(chan struct{})
		go func() {
			defer close(c.pythonReady)
			defer func() {
				if recovered := recover(); recovered != nil {
					safego.Report(recovered)
					c.DisablePython3Helper()
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			// Require actual interpreter output: a launcher stub can exit zero.
			const probe = "import sys\nif sys.version_info >= (3, 6): print('lazygitgo-python3')"
			var stdout bytes.Buffer
			_, err := c.RunStreaming(ctx, ExecOptions{Stdout: &stdout}, "python3", "-I", "-c", probe)
			if err != nil || stdout.String() != "lazygitgo-python3\n" {
				c.DisablePython3Helper()
			}
		}()
	})
}

func (c *Client) Python3Available(ctx context.Context) bool {
	c.StartPython3Probe()
	select {
	case <-c.pythonReady:
		return ctx.Err() == nil && !c.pythonUnavailable.Load()
	case <-ctx.Done():
		return false
	}
}

// DisablePython3Helper remembers a failed helper until this connection closes.
func (c *Client) DisablePython3Helper() { c.pythonUnavailable.Store(true) }
