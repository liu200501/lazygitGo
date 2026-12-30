//go:build !windows

package repository

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// handBackIndex gives the index back to the user when root now owns it.
func (s *gitSession) handBackIndex(run func(command ...string) (string, error)) {
	index := filepath.Join(s.git.RepoPaths.RepoGitDirPath(), "index")
	info, err := os.Stat(index)
	if err != nil {
		return
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) == os.Getuid() {
		return
	}
	_, _ = run("chown", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()), index)
}
