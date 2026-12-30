package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// listCodeFiles returns tracked files and untracked files that Git does not
// ignore. Deleted index entries and non-file entries, such as submodules, are
// left out because the Code page edits the working tree.
var listCodeFiles = func(root string) ([]string, error) {
	// Tracked files come with their modes, so symlinks and submodules are told
	// apart without touching the disk once per file; a repository of hundreds
	// of thousands of files would otherwise pay that many system calls. Only
	// the untracked files, which Git cannot describe, and the tracked files
	// Git reports as deleted need a look.
	run := func(args ...string) ([]byte, error) {
		return repository.GitCommand(context.Background(), root, args...).Output()
	}
	var cached, others []byte
	var cachedErr, othersErr error
	var deleted map[string]bool
	var wait sync.WaitGroup
	wait.Go(func() { cached, cachedErr = run("ls-files", "-z", "--stage") })
	wait.Go(func() { others, othersErr = run("ls-files", "-z", "--others", "--exclude-standard") })
	wait.Go(func() {
		// Not ls-files --deleted, which looks at one file after another: five
		// seconds on Windows for the 90,000 files of Linux, where diff-files,
		// which looks at them in parallel, takes a tenth of one.
		output, _ := run("--no-optional-locks", "diff-files", "-z", "--name-status", "--diff-filter=DU", "--no-renames", "--ignore-submodules=all")
		deleted = deletedCodeFiles(root, output)
	})
	wait.Wait()
	if err := errors.Join(cachedErr, othersErr); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, bytesCount(cached, 0))
	paths := make([]string, 0, bytesCount(cached, 0)+bytesCount(others, 0))
	for _, entry := range strings.Split(string(cached), "\x00") {
		// "<mode> <object> <stage>\t<path>"
		meta, name, found := strings.Cut(entry, "\t")
		if !found || name == "" || seen[name] || deleted[name] || !validCodeRelativePath(name) {
			continue
		}
		if mode, _, _ := strings.Cut(meta, " "); mode != "100644" && mode != "100755" {
			// A symlink (120000) or a submodule (160000).
			continue
		}
		// A copy: the name is a slice of the whole listing, which would
		// stay in memory for as long as the list does.
		name = strings.Clone(name)
		seen[name] = true
		paths = append(paths, name)
	}
	for _, name := range strings.Split(string(others), "\x00") {
		if name == "" || !validCodeRelativePath(name) || seen[name] {
			continue
		}
		info, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		name = strings.Clone(name)
		seen[name] = true
		paths = append(paths, name)
	}
	sort.Strings(paths)
	return paths, nil
}

// deletedCodeFiles returns the files that git diff-files --name-status -z
// tells are gone. It tells a file in conflict only as such, there or not, so
// those take a look.
func deletedCodeFiles(root string, output []byte) map[string]bool {
	deleted := make(map[string]bool)
	fields := strings.Split(string(output), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status, name := fields[i], fields[i+1]
		if status == "U" {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		deleted[name] = true
	}
	return deleted
}

// listCodeEmptyDirectories supplements the file index with empty, non-ignored
// working-tree directories. Git otherwise has no path entry from which the
// Explorer could synthesize them. Failure only omits this supplementary view;
// listCodeFiles remains authoritative for the index itself.
func listCodeEmptyDirectories(root string) []string {
	command := repository.GitCommand(context.Background(), root, "ls-files", "-z", "--others", "--exclude-standard", "--directory")
	output, err := command.Output()
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var directories []string
	for _, name := range strings.Split(string(output), "\x00") {
		if !strings.HasSuffix(name, "/") {
			continue
		}
		name = strings.TrimSuffix(name, "/")
		if !validCodeRelativePath(name) || seen[name] {
			continue
		}
		filename := filepath.Join(root, filepath.FromSlash(name))
		info, statErr := os.Lstat(filename)
		if statErr != nil || !info.IsDir() {
			continue
		}
		entries, readErr := os.ReadDir(filename)
		if readErr != nil || len(entries) != 0 {
			continue
		}
		seen[name] = true
		directories = append(directories, name)
	}
	sort.Strings(directories)
	return directories
}

// plainFileLimit caps how many files the plain-folder explorer lists. It is
// generous for a source tree and keeps a workspace opened on a giant system
// image from flooding the interface, memory or the interactivity of the page.
const plainFileLimit = 25000

type plainFileList struct {
	// Paths are the listed files, in lexical order.
	Paths []string
	// ExtraDirectories are known directories the Explorer should show
	// alongside the files, even if none of their contents were listed.
	ExtraDirectories []string
	// Skipped counts entries that could not be read or were skipped as
	// mount points.
	Skipped int
	// Truncated reports that the root holds more regular files than the
	// limit. The listing favors entries closer to the root.
	Truncated bool
}

var listPlainCodeFiles = func(root string) (plainFileList, error) {
	return scanPlainCodeFolder(root, plainFileLimit)
}

// readDirUpTo is os.ReadDir for no more than limit entries, so one folder of
// millions is not read whole. more says it holds others.
func readDirUpTo(path string, limit int) (entries []os.DirEntry, more bool, err error) {
	folder, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer folder.Close()
	entries, err = folder.ReadDir(limit + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if len(entries) > limit {
		entries, more = entries[:limit], true
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, more, err
}

// scanPlainCodeFolder lists shallow entries before descending, so a large
// subtree cannot crowd its siblings out of the initial Explorer view.
func scanPlainCodeFolder(root string, limit int) (plainFileList, error) {
	found := plainFileList{}
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() {
		return found, err
	}
	directories := []string{""}
	// A tree of countless folders is bounded as its files are, a few folders
	// to a file.
	more := false
	for next := 0; next < len(directories); next++ {
		directory := directories[next]
		entries, cut, err := readDirUpTo(filepath.Join(root, filepath.FromSlash(directory)), 4*limit)
		more = more || cut
		if err != nil {
			if directory == "" {
				return plainFileList{}, err
			}
			found.Skipped++
			found.ExtraDirectories = append(found.ExtraDirectories, directory)
			continue
		}
		hasEntries := false
		for _, entry := range entries {
			name := filepath.ToSlash(filepath.Join(directory, entry.Name()))
			if !validCodeRelativePath(name) {
				continue
			}
			if strings.EqualFold(entry.Name(), ".git") || entry.Type()&os.ModeSymlink != 0 {
				hasEntries = true
				continue
			}
			if found.Truncated && !entry.IsDir() {
				continue
			}
			info, err := entry.Info()
			if err != nil || (entry.IsDir() && isPlainFolderMountPoint(info)) {
				found.Skipped++
				continue
			}
			hasEntries = true
			if entry.IsDir() {
				if len(directories) > 4*limit {
					more = true
					continue
				}
				directories = append(directories, name)
			} else if info.Mode().IsRegular() {
				if len(found.Paths) == limit {
					found.Truncated = true
					// Finish this directory so its sibling entries are discovered.
					continue
				}
				found.Paths = append(found.Paths, name)
			}
		}
		if !hasEntries && directory != "" {
			found.ExtraDirectories = append(found.ExtraDirectories, directory)
		}
		if found.Truncated {
			found.ExtraDirectories = append(found.ExtraDirectories, directories[next+1:]...)
			break
		}
	}
	found.Truncated = found.Truncated || more
	sort.Strings(found.Paths)
	sort.Strings(found.ExtraDirectories)
	return found, nil
}

func bytesCount(data []byte, value byte) int {
	count := 0
	for _, item := range data {
		if item == value {
			count++
		}
	}
	return count
}

func validCodeRelativePath(path string) bool {
	// A leading slash is not relative either, though filepath.IsAbs says no to
	// "/tmp/x" on Windows.
	if path == "" || filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\x00\\") {
		return false
	}
	for component := range strings.SplitSeq(path, "/") {
		if strings.EqualFold(component, ".jj") {
			return false
		}
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	return clean == path && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func filterCodePaths(paths []string, query string) []string {
	return filterCodePathsFzf(paths, query)
}
