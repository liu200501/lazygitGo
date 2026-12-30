//go:build windows

package repository

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var getConnection = windows.NewLazySystemDLL("mpr.dll").NewProc("WNetGetConnectionW")

// mappedShare is the share a network drive letter such as "Z:" stands for.
func mappedShare(drive string) (string, bool) {
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_REMOTE {
		return "", false
	}
	local, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return "", false
	}
	buffer := make([]uint16, 1024)
	size := uint32(len(buffer))
	result, _, _ := getConnection.Call(uintptr(unsafe.Pointer(local)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if result != 0 {
		return "", false
	}
	return windows.UTF16ToString(buffer), true
}

func driveExists(letter string) bool {
	root, err := windows.UTF16PtrFromString(letter + `:\`)
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_FIXED
}
