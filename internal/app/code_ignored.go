package app

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// ignoredFolderEntryLimit caps the entries read from one ignored folder when it
// is opened (a node_modules or a cache can hold a great many).
const ignoredFolderEntryLimit = 5000

// listCodeIgnored lists what Git ignores at the top: files, and folders whose
// contents are read only when the user opens them. VS Code shows these too,
// dimmed, so .env and .venv are there to open.
func listCodeIgnored(root string) (files, directories []string) {
	command := repository.GitCommand(context.Background(), root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	repository.ConfigureBackgroundCommand(command)
	output, err := command.Output()
	if err != nil {
		return nil, nil
	}
	for _, name := range strings.Split(string(output), "\x00") {
		isDirectory := strings.HasSuffix(name, "/")
		name = strings.TrimSuffix(name, "/")
		if name == "" || !validCodeRelativePath(name) || strings.EqualFold(filepath.Base(name), ".git") {
			continue
		}
		info, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		switch {
		case statErr != nil:
		case isDirectory && info.IsDir():
			directories = append(directories, name)
		case !isDirectory && info.Mode().IsRegular():
			files = append(files, name)
		}
	}
	sort.Strings(files)
	sort.Strings(directories)
	return files, directories
}

// ignoredFileSet is ignoredFiles as a set. The tree's rows are read many times
// after every change, and a repository can ignore a great many files, so the
// set is made again only when the list is replaced or grows.
func (s *codeState) ignoredFileSet() map[string]bool {
	files, of := s.ignoredFiles, s.ignoredSetOf
	if s.ignoredSet != nil && len(files) == len(of) && (len(files) == 0 || &files[0] == &of[0]) {
		return s.ignoredSet
	}
	s.ignoredSet = make(map[string]bool, len(files))
	for _, file := range files {
		s.ignoredSet[file] = true
	}
	s.ignoredSetOf = files
	return s.ignoredSet
}

// loadOpenedIgnoredDirectories reads the entries of each ignored folder the
// user has opened and not read yet, and those of opened folders in them.
func (a *app) loadOpenedIgnoredDirectories() {
	var pending []string
	for directory, loaded := range a.code.ignoredDirs {
		if !loaded {
			pending = append(pending, directory)
		}
	}
	for ; len(pending) > 0; pending = pending[1:] {
		directory := pending[0]
		// A folder not yet seen by the tree has no entry: it starts folded.
		folded, known := a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)]
		// The path to the folder the tree is limited to is always open.
		if (folded || !known) && (!a.code.lazy || a.code.searchFolder == "" || !codePathWithin(a.code.searchFolder, directory)) {
			continue
		}
		a.code.ignoredDirs[directory] = true
		entries, _, err := readDirUpTo(filepath.Join(a.snapshot.Root, filepath.FromSlash(directory)), ignoredFolderEntryLimit)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := directory + "/" + entry.Name()
			if !validCodeRelativePath(name) || entry.Type()&os.ModeSymlink != 0 || strings.EqualFold(entry.Name(), ".git") {
				continue
			}
			if entry.IsDir() {
				a.code.ignoredDirs[name] = false
				pending = append(pending, name)
			} else if entry.Type().IsRegular() {
				a.code.ignoredFiles = append(a.code.ignoredFiles, name)
			}
		}
		if a.code.lazy {
			// What was opened can be found by name.
			a.code.namesChanged()
		}
	}
}
