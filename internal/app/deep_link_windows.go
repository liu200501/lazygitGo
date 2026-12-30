//go:build windows

package app

import "golang.org/x/sys/windows"

// onNetworkDrive reports whether a path is on a drive letter that stands for a
// share. The path starts with the letter.
func onNetworkDrive(path string) bool {
	root, err := windows.UTF16PtrFromString(path[:2] + `\`)
	return err != nil || windows.GetDriveType(root) == windows.DRIVE_REMOTE
}
