package app

import (
	"os"
	"strconv"
	"strings"
)

// processFolder is the folder a process is in, "" if that cannot be told.
func processFolder(pid int) string {
	if pid <= 0 {
		return ""
	}
	dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil || strings.HasSuffix(dir, " (deleted)") {
		return ""
	}
	return dir
}
