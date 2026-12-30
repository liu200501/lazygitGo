package repository

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
)

// Why a path the user gave for jj cannot be used.
var (
	ErrJJPathMissing       = errors.New("not found")
	ErrJJPathEmptyFolder   = errors.New("contains no jj")
	ErrJJPathNotExecutable = errors.New("is not executable")
)

// jjGiven is where the user said jj is.
var jjGiven atomic.Pointer[string]

// SetJJPath records where jj is on this machine: the file, or the folder that
// holds it. Empty goes back to looking for it.
func SetJJPath(entry string) { jjGiven.Store(&entry) }

// CheckJJPath is the command that entry names.
func CheckJJPath(entry string) (string, error) {
	// A path copied from Explorer comes in quotes.
	path := expandHome(strings.Trim(strings.TrimSpace(entry), `"`))
	// A bare name or a relative path would depend on where the app started.
	if !filepath.IsAbs(path) {
		return "", ErrJJPathMissing
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", ErrJJPathMissing
	}
	if info.IsDir() {
		name := "jj"
		if runtime.GOOS == "windows" {
			name = "jj.exe"
		}
		path = filepath.Join(path, name)
		if info, err = os.Stat(path); err != nil || info.IsDir() {
			return "", ErrJJPathEmptyFolder
		}
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", ErrJJPathNotExecutable
	}
	return path, nil
}

// DetectJJ looks for jj on PATH and where it is usually installed: an app
// started from the desktop has a short PATH.
func DetectJJ() (string, bool) {
	path, err := findHostingProgram("jj", jjDirectories())
	return path, err == nil
}

// jjProgram is the jj to run on this machine: the one the user gave, if it
// works, or else the one found.
func jjProgram() string {
	if entry := jjGiven.Load(); entry != nil && *entry != "" {
		if path, err := CheckJJPath(*entry); err == nil {
			return path
		}
	}
	if path, ok := DetectJJ(); ok {
		return path
	}
	return "jj"
}
