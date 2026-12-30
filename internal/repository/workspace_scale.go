package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// fileWorkers bounds how many files are looked at or written at once.
func fileWorkers() int { return min(max(runtime.GOMAXPROCS(0), 4), 16) }

// forEachFile calls work for 0..count-1 on several goroutines when the files are
// on this computer, and in order otherwise: one SSH connection gains nothing. The
// first failure stops the rest and is returned.
func (s *gitSession) forEachFile(ctx context.Context, count int, work func(int) error) error {
	workers := min(fileWorkers(), count)
	if s.sshClient != nil || s.files != nil {
		workers = min(1, count)
	}
	var next atomic.Int64
	var stopped atomic.Bool
	var once sync.Once
	var failed error
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			for !stopped.Load() {
				i := int(next.Add(1)) - 1
				if i >= count {
					return
				}
				err := ctx.Err()
				if err == nil {
					err = work(i)
				}
				if err != nil {
					once.Do(func() { failed = err })
					stopped.Store(true)
				}
			}
		})
	}
	group.Wait()
	return failed
}

// workspaceFile is one path of a capture and what is there; info is nil when
// nothing is.
type workspaceFile struct {
	filename string
	info     os.FileInfo
}

func (s *gitSession) lstatWorkspaceFiles(names []string) ([]workspaceFile, error) {
	files := make([]workspaceFile, len(names))
	service, root := s.fileService(), s.git.RepoPaths.WorktreePath()
	err := s.forEachFile(context.Background(), len(names), func(i int) error {
		filename, err := s.worktreeFilePath(root, names[i])
		if err != nil {
			return err
		}
		info, err := service.Lstat(filename)
		// ENOTDIR: a folder of the path is now a file, so the path has none.
		if err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
			return err
		}
		if err != nil {
			info = nil
		}
		files[i] = workspaceFile{filename: filename, info: info}
		return nil
	})
	return files, err
}

// unchangedIndexFiles are those of the named files whose bytes are exactly the blob the index
// names, so that a recovery point needs not read them: Git finds them unchanged
// from their size and times, and nothing converts them between the repository
// and the working tree. Any doubt leaves a file out, and it is then read. The
// first recovery point of a large repository read every file for this.
func (s *gitSession) unchangedIndexFiles(names []string) map[string]bool {
	convert, err := s.cmd.New([]string{"git", "config", "--get", "core.autocrlf"}).DontLog().RunWithOutput()
	if err != nil {
		if code, ok := commandExitCode(err); !ok || code != 1 {
			return nil
		}
		convert = "false" // not set
	}
	if !slices.Contains([]string{"false", "no", "off", "0"}, strings.ToLower(strings.TrimSpace(convert))) {
		return nil
	}
	// "H" is an ordinary entry. Git does not look at one marked
	// assume-unchanged or skip-worktree, so it cannot vouch for it.
	tagged, err := s.cmd.New([]string{"git", "ls-files", "-v", "-z"}).DontLog().RunWithOutput()
	if err != nil {
		return nil
	}
	// The strictest comparison, whatever the repository is set to trust.
	dirty, err := s.cmd.New([]string{
		"git", "-c", "core.fsmonitor=false", "-c", "core.trustctime=true", "-c", "core.checkStat=default",
		"diff-files", "--name-only", "--no-renames", "-z",
	}).DontLog().RunWithOutput()
	if err != nil {
		return nil
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	unchanged := make(map[string]bool, len(names))
	for record := range strings.SplitSeq(tagged, "\x00") {
		if name, ordinary := strings.CutPrefix(record, "H "); ordinary && wanted[name] {
			unchanged[name] = true
		}
	}
	for name := range strings.SplitSeq(dirty, "\x00") {
		delete(unchanged, name)
	}
	var input strings.Builder
	for name := range unchanged {
		input.WriteString(name + "\x00")
	}
	if input.Len() == 0 {
		return nil
	}
	attributes, err := s.cmd.New([]string{
		"git", "check-attr", "-z", "--stdin", "text", "eol", "crlf", "ident", "filter", "working-tree-encoding",
	}).DontLog().SetStdin(input.String()).RunWithOutput()
	if err != nil {
		return nil
	}
	fields := strings.Split(strings.TrimSuffix(attributes, "\x00"), "\x00")
	if len(fields) != 3*6*len(unchanged) {
		return nil
	}
	for i := 0; i < len(fields); i += 3 {
		if value := fields[i+2]; value != "unspecified" && value != "unset" {
			delete(unchanged, fields[i])
		}
	}
	return unchanged
}

// verifyCapturedObjects is verifyWorkspaceObjects for a capture. The captures
// around one action read almost the same index, so an object found moments ago
// is not looked for again; a restore always looks for all it needs.
func (s *gitSession) verifyCapturedObjects(entries []workspaceIndexEntry) error {
	s.objectMemoMu.Lock()
	if time.Since(s.foundObjectsAt) > fileHashLifetime || len(s.foundObjects) > fileHashLimit*2 {
		s.foundObjects, s.foundObjectsAt = make(map[string]struct{}, len(entries)), time.Now()
	}
	var unknown []workspaceIndexEntry
	for _, entry := range entries {
		if _, found := s.foundObjects[entry.OID]; !found {
			unknown = append(unknown, entry)
		}
	}
	s.objectMemoMu.Unlock()
	if len(unknown) == 0 {
		return nil
	}
	if err := s.verifyWorkspaceObjects(unknown, nil); err != nil {
		return err
	}
	s.objectMemoMu.Lock()
	defer s.objectMemoMu.Unlock()
	for _, entry := range unknown {
		// A submodule's commit is in its own repository and was not looked for.
		if entry.Mode != "160000" {
			s.foundObjects[entry.OID] = struct{}{}
		}
	}
	return nil
}

// rememberWrittenScope keeps the policy of a recovery point just written, which
// the steps of the same action ask for next. Reading it back also reads and
// checks the whole saved index. An Undo reads the point itself.
func (s *gitSession) rememberWrittenScope(hash string, scope workspaceArchiveScope) {
	s.objectMemoMu.Lock()
	defer s.objectMemoMu.Unlock()
	if s.writtenScopes == nil || len(s.writtenScopes) >= 8 {
		s.writtenScopes = make(map[string]workspaceArchiveScope)
	}
	s.writtenScopes[hash] = scope
}

func (s *gitSession) writtenScope(hash string) (workspaceArchiveScope, bool) {
	if s.recoveryReads.Load() != nil {
		return workspaceArchiveScope{}, false
	}
	s.objectMemoMu.Lock()
	defer s.objectMemoMu.Unlock()
	scope, ok := s.writtenScopes[hash]
	scope.IgnoredPaths = slices.Clone(scope.IgnoredPaths)
	return scope, ok
}

// runWithPaths runs a git command on exactly the given paths. They go in a
// file: thousands of them do not fit a command line, and 32 KB is all Windows
// allows.
func (s *gitSession) runWithPaths(args, paths []string, env ...string) (string, error) {
	name, cleanup, err := s.temporaryFile("lazygitgo-paths-*", []byte(strings.Join(paths, "\x00")+"\x00"), 0o600)
	if err != nil {
		return "", err
	}
	defer cleanup()
	command := append([]string{"git", "--literal-pathspecs"}, args...)
	command = append(command, "--pathspec-from-file="+name, "--pathspec-file-nul")
	return s.cmd.New(command).AddEnvVars(env...).RunWithOutput()
}

// rawFileRestore is a regular file to write back with the bytes it had.
type rawFileRestore struct {
	name    string
	payload []byte
}

// writeRawFiles writes the files back, each whole or not at all.
func (s *gitSession) writeRawFiles(ctx context.Context, restores []rawFileRestore) error {
	root, service := s.git.RepoPaths.WorktreePath(), s.fileService()
	write := service.WriteFileAtomic
	if _, local := service.(localSessionFiles); local {
		// The journal entry written after these flushes the drive's own cache,
		// which macOS would otherwise be asked to do for every single file.
		write = func(name string, data []byte, mode os.FileMode) error {
			return writeLocalFileAtomic(name, data, mode, syncFileData)
		}
	}
	return s.forEachFile(ctx, len(restores), func(i int) error {
		filename, err := s.worktreeFilePath(root, restores[i].name)
		if err != nil {
			return err
		}
		if err := write(filename, restores[i].payload, 0o600); err != nil {
			return fmt.Errorf("restore raw file %q: %w", restores[i].name, err)
		}
		return nil
	})
}
