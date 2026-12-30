//go:build !darwin

package repository

import "os"

func syncFileData(file *os.File) error { return file.Sync() }
