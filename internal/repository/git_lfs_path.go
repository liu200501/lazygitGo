package repository

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Git starts git-lfs as a filter helper (git-lfs filter-process) by looking it
// up on PATH. An app launched from a desktop launcher does not inherit the
// shell PATH, so git-lfs from Homebrew or ~/.local/bin looks missing and every
// checkout or merge touching LFS files fails with "git-lfs: not found".
// SetGitLFSPath fixes that for every git process started afterwards, so a
// change takes effect immediately without restarting.

// Reasons CheckGitLFSPath rejects an entry.
var (
	ErrGitLFSPathMissing       = errors.New("not found")
	ErrGitLFSPathEmptyFolder   = errors.New("contains no git-lfs")
	ErrGitLFSPathWrongName     = errors.New("is not named git-lfs")
	ErrGitLFSPathNotExecutable = errors.New("is not executable")
)

// gitLFSProgramName is the executable's name on this platform.
func gitLFSProgramName() string {
	if runtime.GOOS == "windows" {
		return "git-lfs.exe"
	}
	return "git-lfs"
}

// gitLFSDirectory resolves an entry, a git-lfs executable or the folder that
// holds one, to the folder to put on PATH.
func gitLFSDirectory(entry string) (string, error) {
	path := expandHome(strings.TrimSpace(entry))
	info, err := os.Stat(path)
	if err != nil {
		return "", ErrGitLFSPathMissing
	}
	candidate := path
	if info.IsDir() {
		candidate = filepath.Join(path, gitLFSProgramName())
		if _, err := os.Stat(candidate); err != nil {
			return "", ErrGitLFSPathEmptyFolder
		}
	} else if name := strings.TrimSuffix(strings.ToLower(filepath.Base(path)), ".exe"); name != "git-lfs" {
		return "", ErrGitLFSPathWrongName
	}
	resolved, err := exec.LookPath(candidate)
	if err != nil {
		return "", ErrGitLFSPathNotExecutable
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		return "", ErrGitLFSPathNotExecutable
	}
	return filepath.Dir(absolute), nil
}

// CheckGitLFSPath reports whether an entry can be used as the git-lfs
// location, and the executable it names.
func CheckGitLFSPath(entry string) (string, error) {
	directory, err := gitLFSDirectory(entry)
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, gitLFSProgramName()), nil
}

// SetGitLFSPath puts the user's git-lfs folder first on this process's PATH,
// so every git started afterwards finds it. An empty entry, or one that cannot
// be used, restores the original PATH and then falls back to the usual package
// manager folders, but only when git-lfs is not on PATH already.
func SetGitLFSPath(entry string) error {
	toolPath.Lock()
	defer toolPath.Unlock()
	toolPath.lfs = strings.TrimSpace(entry)
	_, err := toolPath.apply()
	return err
}
