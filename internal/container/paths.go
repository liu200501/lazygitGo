package container

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Why a path the user gave for an engine cannot be used.
var (
	ErrPathMissing       = errors.New("not found")
	ErrPathEmptyFolder   = errors.New("the folder does not contain the command")
	ErrPathNotExecutable = errors.New("the file is not executable")
)

// given is where the user said each engine's command is.
var given sync.Map

// SetPath records where an engine's command is: the file, or the folder that
// holds it. Empty goes back to looking for it.
func SetPath(engine, entry string) {
	if ValidEngine(engine) {
		given.Store(engine, entry)
	}
}

// CheckPath is the command that entry names for engine.
func CheckPath(engine, entry string) (string, error) {
	// A path copied from Explorer comes in quotes.
	path := strings.Trim(strings.TrimSpace(entry), `"`)
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, rest)
	}
	// A bare name or a relative path would depend on where the app started.
	if !filepath.IsAbs(path) {
		return "", ErrPathMissing
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", ErrPathMissing
	}
	if info.IsDir() {
		path = filepath.Join(path, commandName(engine))
		if info, err = os.Stat(path); err != nil || info.IsDir() {
			return "", ErrPathEmptyFolder
		}
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", ErrPathNotExecutable
	}
	return path, nil
}

func commandName(engine string) string {
	if runtime.GOOS == "windows" {
		return engine + ".exe"
	}
	return engine
}
