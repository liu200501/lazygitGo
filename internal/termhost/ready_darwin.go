package termhost

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// waitReady waits until fd can be read or written, or wake was closed, which it
// reports. It calls select itself, as poll does not take terminals everywhere:
// libc's refuses descriptors from FD_SETSIZE (1024) on, which a host of many
// shells reaches, and the kernel takes sets of any size.
func waitReady(fd, wake int, write bool) (woken bool, err error) {
	top := max(fd, wake)
	read, written := make([]uint32, top/32+1), make([]uint32, top/32+1)
	for {
		clear(read)
		clear(written)
		read[wake/32] |= 1 << (wake % 32)
		if write {
			written[fd/32] |= 1 << (fd % 32)
		} else {
			read[fd/32] |= 1 << (fd % 32)
		}
		_, _, errno := syscall.Syscall6(unix.SYS_SELECT, uintptr(top+1), uintptr(unsafe.Pointer(&read[0])), uintptr(unsafe.Pointer(&written[0])), 0, 0, 0)
		switch errno {
		case 0:
			return read[wake/32]&(1<<(wake%32)) != 0, nil
		case unix.EINTR:
		default:
			return false, errno
		}
	}
}
