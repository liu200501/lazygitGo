package repository

import (
	"os"

	"golang.org/x/sys/unix"
)

// syncFileData hands a file's data to the drive. File.Sync also makes the drive
// empty its cache, which takes milliseconds: a caller that writes many files
// does that once, with the last one.
func syncFileData(file *os.File) error {
	return unix.Fsync(int(file.Fd()))
}
