//go:build !windows && !darwin

package termhost

import (
	"errors"

	"golang.org/x/sys/unix"
)

// waitReady waits until fd can be read or written, or wake was closed, which it
// reports. Unlike select, poll takes descriptors from FD_SETSIZE (1024) on,
// which a host of many shells reaches.
func waitReady(fd, wake int, write bool) (woken bool, err error) {
	events := int16(unix.POLLIN)
	if write {
		events = unix.POLLOUT
	}
	for {
		fds := []unix.PollFd{{Fd: int32(fd), Events: events}, {Fd: int32(wake), Events: unix.POLLIN}}
		_, err := unix.Poll(fds, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err == nil && fds[1].Revents != 0, err
	}
}
