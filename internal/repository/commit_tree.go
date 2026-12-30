package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// CommitTreeEntry is a file or folder a commit holds.
type CommitTreeEntry struct {
	Path string
	// Folder says it holds others, Submodule that it is a commit of another
	// repository.
	Folder, Submodule bool
}

// CommitTreeFile is a file as a commit has it.
type CommitTreeFile struct {
	// Data is the content byte for byte, for a symbolic link the path it names.
	Data []byte
	// Link says the file is a symbolic link. Submodule is the commit the path
	// stands for in another repository.
	Link      bool
	Submodule string
	// Missing says the commit has no such file. TooLarge and Absent leave Data
	// out: one is over the limit, the other was never downloaded, as in a
	// partial clone.
	Missing, TooLarge, Absent bool
}

// CommitTreeSession is optional: a session that reads the files of a commit
// whether or not the commit changed them.
type CommitTreeSession interface {
	// CommitTree lists what is directly in folders of revision, "" for its
	// root. A folder the revision does not have holds nothing.
	CommitTree(ctx context.Context, revision string, folders []string) ([]CommitTreeEntry, error)
	// CommitTreePaths lists every file of revision, submodules included.
	CommitTreePaths(ctx context.Context, revision string) ([]string, error)
	CommitTreeFile(ctx context.Context, revision, path string) (CommitTreeFile, error)
}

var _ CommitTreeSession = (*gitSession)(nil)

// commitTreeFolders is how many folders one command lists, as a command line
// has a limit; commitTreeFileLimit is the largest file read.
const (
	commitTreeFolders   = 100
	commitTreeFileLimit = 1 << 20
)

func (s *gitSession) CommitTree(ctx context.Context, revision string, folders []string) ([]CommitTreeEntry, error) {
	if revision == "" || strings.HasPrefix(revision, "-") {
		return nil, fmt.Errorf("read the files of a commit: invalid revision")
	}
	wanted, seen := make(map[string]bool, len(folders)), map[string]bool{}
	for _, folder := range folders {
		wanted[folder] = true
	}
	var entries []CommitTreeEntry
	list := func(paths []string) error {
		// -t lists a folder whose own content is asked for too, which Git
		// otherwise replaces by that content.
		args := []string{"--literal-pathspecs", "ls-tree", "-z", "-t", "--full-tree", revision}
		if len(paths) > 0 {
			args = append(append(args, "--"), paths...)
		}
		output, err := s.historyChangeGit(ctx, "", args...)
		if err != nil {
			return fmt.Errorf("read the files of a commit: %w", err)
		}
		for line := range strings.SplitSeq(output, "\x00") {
			about, name, ok := strings.Cut(line, "\t")
			if fields := strings.Fields(about); ok && len(fields) > 1 && wanted[parentFolder(name)] && !seen[name] {
				seen[name] = true
				entries = append(entries, CommitTreeEntry{Path: name, Folder: fields[1] == "tree", Submodule: fields[1] == "commit"})
			}
		}
		return nil
	}
	var inside []string
	for _, folder := range folders {
		if folder != "" {
			inside = append(inside, folder+"/")
		} else if err := list(nil); err != nil {
			return nil, err
		}
	}
	for len(inside) > 0 {
		n := min(len(inside), commitTreeFolders)
		if err := list(inside[:n]); err != nil {
			return nil, err
		}
		inside = inside[n:]
	}
	return entries, nil
}

// parentFolder is the folder a path of a tree is in, "" for the root.
func parentFolder(name string) string {
	at := strings.LastIndexByte(name, '/')
	return name[:max(at, 0)]
}

func (s *gitSession) CommitTreePaths(ctx context.Context, revision string) ([]string, error) {
	if revision == "" || strings.HasPrefix(revision, "-") {
		return nil, fmt.Errorf("read the files of a commit: invalid revision")
	}
	output, err := s.historyChangeGit(ctx, "", "ls-tree", "-r", "-z", "--name-only", "--full-tree", revision)
	if err != nil {
		return nil, fmt.Errorf("read the files of a commit: %w", err)
	}
	if output == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(output, "\x00"), "\x00"), nil
}

func (s *gitSession) CommitTreeFile(ctx context.Context, revision, path string) (CommitTreeFile, error) {
	if revision == "" || strings.HasPrefix(revision, "-") {
		return CommitTreeFile{}, fmt.Errorf("read %s: invalid revision", path)
	}
	// What the path is comes from the tree, not from how reading it fails.
	output, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "ls-tree", "-z", "--full-tree", revision, "--", path)
	if err != nil {
		return CommitTreeFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	entry, _, _ := strings.Cut(output, "\x00")
	about, name, _ := strings.Cut(entry, "\t")
	fields := strings.Fields(about)
	if len(fields) != 3 || name != path || fields[1] == "tree" {
		return CommitTreeFile{Missing: true}, nil
	}
	if fields[1] == "commit" {
		return CommitTreeFile{Submodule: fields[2]}, nil
	}
	file := CommitTreeFile{Link: fields[0] == "120000"}
	check, err := s.historyChangeGit(ctx, fields[2]+"\n", "cat-file", "--batch-check=%(objecttype) %(objectsize)")
	if err != nil {
		return CommitTreeFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	size, isBlob := strings.CutPrefix(strings.TrimSpace(check), "blob ")
	count, err := strconv.ParseInt(size, 10, 64)
	switch {
	case !isBlob || err != nil:
		file.Absent = true
		return file, nil
	case count > commitTreeFileLimit:
		file.TooLarge = true
		return file, nil
	}
	data, err := s.historyChangeGit(ctx, "", "cat-file", "blob", fields[2])
	if err != nil {
		return CommitTreeFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	if int64(len(data)) != count {
		return CommitTreeFile{}, fmt.Errorf("read %s: got %d of %d bytes", path, len(data), count)
	}
	file.Data = []byte(data)
	return file, nil
}
