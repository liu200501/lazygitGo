package repository

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// errFingerprintNeedsGit says that Git itself has to tell what the lists of a
// repository derive from.
var errFingerprintNeedsGit = errors.New("the refs are not in files this can read")

// detailsFiles is what detailsFingerprint asks Git for, from the files Git
// keeps it in. Starting a program can take seconds where a virus scanner looks
// at each one, and this is asked every few seconds; reading files is not held up.
//
// It is as strict as Git's answers or stricter: moving a loose ref to
// packed-refs changes it although no ref moved, which only reads the lists again.
func (s *gitSession) detailsFiles() (string, error) {
	if s.remote != nil || s.sshClient != nil || s.jj.enabled() || isWSLDir(s.git.RepoPaths.WorktreePath()) {
		return "", errFingerprintNeedsGit
	}
	common, own := s.git.RepoPaths.RepoGitDirPath(), s.git.RepoPaths.WorktreeGitDirPath()
	// Another ref format leaves refs as a stub, and a link is not walked.
	if _, err := os.Lstat(filepath.Join(common, "reftable")); err == nil {
		return "", errFingerprintNeedsGit
	}
	if info, err := os.Lstat(filepath.Join(common, "refs")); err != nil || !info.IsDir() {
		return "", errFingerprintNeedsGit
	}
	var b strings.Builder
	add := func(path string) error {
		content, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // as good as empty, and stays so until it is written
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s\x00%d\x00%s\x00", path, len(content), content)
		return nil
	}
	refs := func(dir string) error {
		return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || entry.IsDir() || strings.HasSuffix(path, ".lock") {
				return err
			}
			return add(path)
		})
	}
	b.WriteString("files\x00")
	err := errors.Join(
		// Git looks at a loose ref first too, so one packed meanwhile is not missed.
		refs(filepath.Join(common, "refs")),
		add(filepath.Join(common, "packed-refs")),
		// The branch or commit checked out, here and in the main worktree.
		add(filepath.Join(own, "HEAD")),
		add(filepath.Join(own, "BISECT_LOG")),
		add(filepath.Join(common, "HEAD")),
		// The remotes and the branches' upstreams.
		add(filepath.Join(common, "config")),
		add(filepath.Join(own, "config.worktree")),
		// Renaming a stash moves no ref, but writes its reflog.
		add(filepath.Join(common, "logs", "refs", "stash")),
	)
	if own != common {
		err = errors.Join(err, refs(filepath.Join(own, "refs")))
	}
	linked, readErr := os.ReadDir(filepath.Join(common, "worktrees"))
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		err = errors.Join(err, readErr)
	}
	for _, entry := range linked {
		dir := filepath.Join(common, "worktrees", entry.Name())
		for _, name := range []string{"HEAD", "gitdir", "locked"} {
			err = errors.Join(err, add(filepath.Join(dir, name)))
		}
		// An empty reason locks it too, and one whose folder is gone can be pruned.
		_, unlocked := os.Stat(filepath.Join(dir, "locked"))
		gitFile, _ := os.ReadFile(filepath.Join(dir, "gitdir"))
		target := strings.TrimSpace(string(gitFile))
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, target)
		}
		_, gone := os.Stat(target)
		fmt.Fprintf(&b, "%s\x00%t\x00%t\x00", dir, unlocked == nil, gone == nil)
	}
	if err != nil {
		return "", err
	}
	return b.String(), nil
}
