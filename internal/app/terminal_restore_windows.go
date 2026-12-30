package app

import "golang.org/x/sys/windows"

var getSystemMetrics = windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")

func systemIsEnding() bool {
	const shuttingDown = 0x2000
	ending, _, _ := getSystemMetrics.Call(shuttingDown)
	return ending != 0
}
