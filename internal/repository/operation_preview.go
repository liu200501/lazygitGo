package repository

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// OperationSide is the moment of a journal entry a preview shows: just before
// the operation ran, or just after it.
type OperationSide int

const (
	OperationBefore OperationSide = iota
	OperationAfter
)

// PreviewScope is how much of a moment a journal entry kept.
type PreviewScope int

const (
	// PreviewRefs is an entry that kept only where HEAD or another ref was.
	PreviewRefs PreviewScope = iota
	// PreviewWorkspace kept the files, the index and HEAD.
	PreviewWorkspace
	// PreviewIndex kept the index alone.
	PreviewIndex
	// PreviewSingleFile kept the one file the operation rewrote.
	PreviewSingleFile
	// PreviewConflict kept one file as it was before its conflict was resolved.
	PreviewConflict
)

// PreviewGroup says what a file was at the moment shown.
type PreviewGroup int

const (
	PreviewConflicted PreviewGroup = iota
	PreviewStaged
	PreviewChanged
	PreviewUntracked
	// PreviewUnstagedThen is a file a staging action touched that was not
	// staged at the moment shown.
	PreviewUnstagedThen
)

// PreviewFileState compares a file of the moment shown with the one there is now.
type PreviewFileState int

const (
	// PreviewDiffers: taking the file back would change it.
	PreviewDiffers PreviewFileState = iota
	// PreviewSame: the file is already as it was.
	PreviewSame
	// PreviewNewer: the file was written again after the operation.
	PreviewNewer
)

// PreviewFile is one file of a moment that a journal entry kept.
type PreviewFile struct {
	Path   string
	Status byte // A, M or D against the commit of that moment
	Group  PreviewGroup
	State  PreviewFileState
	// AlsoChanged is a staged file that had further changes not staged.
	AlsoChanged bool
	// Object is the content kept, "" when the file did not exist then.
	Object string
	Size   int64
	// indexNow is the staged content there is now, for an index preview.
	indexNow string
}

// OperationPreview is what a journal entry can show of the moment before or
// after its operation, and how that differs from now.
type OperationPreview struct {
	Side  OperationSide
	Scope PreviewScope
	// Branch and Head are of that moment, BranchNow and HeadNow of now.
	Branch, Head       string
	BranchNow, HeadNow string
	// Point is the commit a branch made from this moment starts at.
	Point string
	// Regained counts the commits of that moment that HEAD no longer has, and
	// Beyond those HEAD has gained since. Commits are the first regained ones.
	Regained, Beyond int
	Commits          []string
	Files            []PreviewFile
	// MoreFiles is how many files there are beyond the MaxPreviewFiles kept.
	MoreFiles int
	// Missing says the entry's recovery point is gone.
	Missing bool
	// UndoBlocked is why the whole operation cannot be undone now, "" when
	// nothing found speaks against it. Undo itself checks everything again.
	UndoBlocked string
}

const (
	// MaxPreviewFiles bounds the files listed, and with them the reading a
	// preview does: only files in the list are compared with the disk.
	MaxPreviewFiles = 300
	// MaxPreviewText is the largest file whose changes a preview draws.
	MaxPreviewText = 1 << 20
	// previewCommits is how many regained commits are named.
	previewCommits = 8
	// previewArgs bounds the path names given to one command, below what
	// Windows takes on a command line.
	previewArgs = 20_000

	UndoBlockedMoved = "There are newer commits, or another branch is checked out"
	UndoBlockedNewer = "Files were changed after this operation"
	// UndoBlockedOverlap is why a checkpoint cannot be restored as a whole.
	UndoBlockedOverlap = "Files it holds have changes now"
)

// OperationFileText is the content of one file now and at the moment shown. A
// file that was not there is empty.
type OperationFileText struct {
	Now, Then string
	Binary    bool
	TooLarge  bool
}

// OperationPreviewSession is a session whose journal entries can be looked at
// before anything is restored.
type OperationPreviewSession interface {
	// OperationPreview reads a moment of the entry. changedNow are the paths
	// with changes now, as the window already knows them.
	OperationPreview(ctx context.Context, id string, side OperationSide, changedNow []string) (OperationPreview, error)
	OperationFileText(ctx context.Context, id string, side OperationSide, file PreviewFile) (OperationFileText, error)
	// TakeBackOperationFiles puts the named files back as they were at the
	// moment, and leaves everything else alone.
	TakeBackOperationFiles(ctx context.Context, id string, side OperationSide, paths []string) error
}

// parallel runs the reads at once and joins their errors.
func parallel(reads ...func() error) error {
	errs := make([]error, len(reads))
	var group sync.WaitGroup
	for i, read := range reads {
		group.Add(1)
		go func() {
			defer group.Done()
			errs[i] = read()
		}()
	}
	group.Wait()
	return errors.Join(errs...)
}

// previewText runs a read-only git command that stays out of the command log.
func (s *gitSession) previewText(ctx context.Context, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	output, stderr, err := s.cmd.New(append([]string{"git", "--no-optional-locks", "--literal-pathspecs"}, args...)).DontLog().RunWithOutputs()
	if err != nil {
		return "", fmt.Errorf("read the recovery point: %w: %s", err, strings.TrimSpace(stderr))
	}
	return output, nil
}

// journalPoint is a recovery point taken apart into the objects it is made of.
type journalPoint struct {
	hash, base, index, metadata string
	// raw is a point whose working tree was saved byte for byte rather than by
	// git stash, so its files are not cleaned as those of the index are.
	raw bool
}

func (s *gitSession) readJournalPoint(ctx context.Context, snapshot *WorkSnapshot) (journalPoint, error) {
	object, err := s.previewText(ctx, "cat-file", "commit", snapshot.Hash)
	if err != nil {
		return journalPoint{}, err
	}
	header, message, _ := strings.Cut(object, "\n\n")
	var parents []string
	for _, line := range strings.Split(header, "\n") {
		if oid, ok := strings.CutPrefix(line, "parent "); ok && fileRecoveryOID(strings.TrimSpace(oid)) {
			parents = append(parents, strings.TrimSpace(oid))
		}
	}
	if len(parents) < 3 || !strings.Contains(message, strings.TrimSuffix(workspaceMetadataMarker, "\n")) {
		return journalPoint{}, fmt.Errorf("this recovery point is too old to be previewed")
	}
	point := journalPoint{hash: snapshot.Hash, base: parents[0], index: parents[1], metadata: parents[len(parents)-1]}
	index, err := s.previewText(ctx, "cat-file", "commit", point.index)
	point.raw = strings.Contains(index, rawIndexSnapshotMessage)
	return point, err
}

type pointChange struct {
	path   string
	status byte
	object string
}

// parsePointChanges reads `git diff --raw -z --no-renames --no-abbrev`.
func parsePointChanges(output string) []pointChange {
	fields := strings.Split(output, "\x00")
	var changes []pointChange
	for i := 0; i+1 < len(fields); i += 2 {
		columns := strings.Fields(fields[i])
		if len(columns) != 5 || columns[4] == "" {
			continue
		}
		changes = append(changes, pointChange{path: fields[i+1], status: columns[4][0], object: columns[3]})
	}
	return changes
}

func (s *gitSession) pointChanges(ctx context.Context, from, to string, paths ...string) ([]pointChange, error) {
	args := []string{"diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--no-ext-diff", from, to, "--"}
	output, err := s.previewText(ctx, append(args, paths...)...)
	return parsePointChanges(output), err
}

// OperationPreview reads what a journal entry kept of the moment before or
// after its operation. It changes nothing, takes no lock, and reads from the
// disk only the files it lists.
func (s *gitSession) OperationPreview(ctx context.Context, id string, side OperationSide, changedNow []string) (OperationPreview, error) {
	if recovery, ok := strings.CutPrefix(id, conflictPreviewPrefix); ok {
		return s.previewConflict(ctx, recovery)
	}
	record, err := s.previewRecord(id)
	if err != nil {
		return OperationPreview{}, err
	}
	preview := OperationPreview{Side: side, Branch: record.Branch, Head: record.HeadBefore}
	if side == OperationAfter {
		preview.Branch, preview.Head = record.BranchAfter, record.HeadAfter
	}
	preview.Point = preview.Head
	if record.Kind == OperationBranchDelete && side == OperationBefore {
		preview.Point = record.ObjectID
	}
	heads := func() error { return s.previewHeads(ctx, &preview) }

	switch {
	case record.UndoKind == UndoRestoreIndex || record.IndexBefore != "":
		preview.Scope = PreviewIndex
		err = parallel(heads, func() error { return s.previewIndexFiles(ctx, record, &preview) })
	case record.PathsCopy != "":
		preview.Scope = PreviewWorkspace
		err = parallel(heads, func() error { return s.previewCopiedFiles(ctx, record, &preview) })
	case record.FilePath != "":
		preview.Scope = PreviewSingleFile
		err = parallel(heads, func() error { return s.previewSingleFile(record, &preview) })
	case record.Snapshot != nil && (side == OperationBefore || record.AfterSnapshot != nil):
		preview.Scope = PreviewWorkspace
		err = parallel(heads, func() error { return s.previewWorkspaceFiles(ctx, record, &preview, changedNow) })
	default:
		err = heads()
	}
	if err != nil {
		return OperationPreview{}, err
	}
	if record.Kind == snapshotRecordKind {
		if slices.ContainsFunc(preview.Files, func(file PreviewFile) bool { return slices.Contains(changedNow, file.Path) }) {
			preview.UndoBlocked = UndoBlockedOverlap
		}
		return preview, nil
	}
	if !record.CanUndo() {
		return preview, nil
	}
	switch record.UndoKind {
	case UndoRestoreIndex, UndoRestoreFile, UndoRestoreRef:
		// These undo one small thing, and checking it is as quick as this.
		if blocked := s.requireUnchangedOperation(record); blocked != nil {
			preview.UndoBlocked = blocked.Error()
		}
	case UndoRecreateBranch, UndoRestoreStash:
	default:
		// A new commit says more than the files it left different.
		if preview.HeadNow != record.HeadAfter || preview.BranchNow != record.BranchAfter {
			preview.UndoBlocked = UndoBlockedMoved
		}
	}
	return preview, nil
}

func (s *gitSession) previewRecord(id string) (OperationRecord, error) {
	if strings.HasPrefix(id, snapshotPreviewPrefix) {
		return s.snapshotRecord(id)
	}
	name, err := s.operationPath(id)
	if err != nil {
		return OperationRecord{}, err
	}
	record, err := s.readOperationRecord(name)
	if err == nil && record.ID != id {
		err = fmt.Errorf("safety journal operation identity does not match its record")
	}
	return record, err
}

// previewHeads fills in where HEAD is now and the commits between.
func (s *gitSession) previewHeads(ctx context.Context, preview *OperationPreview) error {
	var err error
	if preview.BranchNow, preview.HeadNow, err = s.currentOperationIdentity(); err != nil {
		return err
	}
	if preview.Point == "" || preview.HeadNow == "" || preview.Point == preview.HeadNow {
		return nil
	}
	var counts, subjects string
	err = parallel(func() (err error) {
		counts, err = s.previewText(ctx, "rev-list", "--left-right", "--count", preview.HeadNow+"..."+preview.Point, "--")
		return err
	}, func() (err error) {
		subjects, err = s.previewText(ctx, "log", "--no-show-signature", "--format=%h %s", "-n", strconv.Itoa(previewCommits), preview.HeadNow+".."+preview.Point, "--")
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Git has collected the commit since: no branch can start there.
		preview.Point = ""
		return nil
	}
	if fields := strings.Fields(counts); len(fields) == 2 {
		preview.Beyond, _ = strconv.Atoi(fields[0])
		preview.Regained, _ = strconv.Atoi(fields[1])
	}
	if subjects = strings.TrimSpace(subjects); subjects != "" {
		preview.Commits = strings.Split(subjects, "\n")
	}
	return nil
}

// previewWorkspaceFiles lists the changes a full recovery point holds.
func (s *gitSession) previewWorkspaceFiles(ctx context.Context, record OperationRecord, preview *OperationPreview, changedNow []string) error {
	var before, after journalPoint
	var beforeErr, afterErr error
	_ = parallel(func() error {
		before, beforeErr = s.readJournalPoint(ctx, record.Snapshot)
		return nil
	}, func() error {
		if record.AfterSnapshot != nil {
			after, afterErr = s.readJournalPoint(ctx, record.AfterSnapshot)
		}
		return nil
	})
	if err := ctx.Err(); err != nil {
		return err
	}
	point, pointErr := before, beforeErr
	if preview.Side == OperationAfter {
		point, pointErr = after, afterErr
	}
	if pointErr != nil {
		preview.Missing = true
		return nil
	}

	var staged, changed, untracked []pointChange
	var conflicts map[string]bool
	err := parallel(func() (err error) {
		staged, err = s.pointChanges(ctx, point.base, point.index)
		return err
	}, func() (err error) {
		changed, err = s.pointWorktreeChanges(ctx, point)
		return err
	}, func() (err error) {
		if point.raw {
			conflicts, err = s.pointConflicts(ctx, point)
		}
		return err
	}, func() error {
		var err error
		switch {
		case record.Kind == snapshotRecordKind:
			untracked, err = s.pointUntracked(ctx, point)
			return err
		case preview.Side == OperationBefore:
			untracked = untrackedChanges(record.UntrackedBefore)
			return nil
		}
		untracked, err = s.untrackedAfter(ctx, record, before, after)
		return err
	})
	if err != nil {
		return err
	}
	preview.Files = groupPreviewFiles(conflicts, staged, changed, untracked)
	if extra := len(preview.Files) - MaxPreviewFiles; extra > 0 {
		preview.MoreFiles, preview.Files = extra, preview.Files[:MaxPreviewFiles]
	}

	// The files listed and those changed now are compared by their bytes: with
	// the point, and with what the operation left.
	paths := make([]string, 0, len(preview.Files)+len(changedNow))
	for _, file := range preview.Files {
		paths = append(paths, file.Path)
	}
	checked := len(paths)
	if record.CanUndo() {
		paths = append(paths, changedNow[:min(len(changedNow), MaxPreviewFiles)]...)
	}
	var then, left map[string]savedFile
	var now map[string]string
	err = parallel(func() (err error) {
		then, err = s.savedFiles(ctx, point.metadata, "worktree/", paths[:checked])
		return err
	}, func() (err error) {
		if after.metadata != "" {
			left, err = s.savedFiles(ctx, after.metadata, "worktree/", paths)
		}
		return err
	}, func() (err error) {
		now, err = s.worktreeObjects(ctx, paths)
		return err
	})
	if err != nil {
		return err
	}
	for i := range preview.Files {
		file := &preview.Files[i]
		file.Object, file.Size = then[file.Path].object, then[file.Path].size
		switch current := now[file.Path]; {
		case current == file.Object:
			file.State = PreviewSame
		case after.metadata != "" && current != left[file.Path].object:
			file.State = PreviewNewer
		}
	}
	if after.metadata != "" {
		for _, name := range paths {
			if now[name] != left[name].object {
				preview.UndoBlocked = UndoBlockedNewer
				break
			}
		}
	}
	return nil
}

func untrackedChanges(names []string) []pointChange {
	changes := make([]pointChange, 0, len(names))
	for _, name := range names {
		if name != "" && !strings.HasSuffix(name, "/") { // a nested repository
			changes = append(changes, pointChange{path: name, status: 'A'})
		}
	}
	return changes
}

// untrackedAfter lists the untracked files an operation left: those there
// were, less the ones it removed, and the ones it added.
func (s *gitSession) untrackedAfter(ctx context.Context, record OperationRecord, before, after journalPoint) ([]pointChange, error) {
	if before.metadata == "" || after.metadata == "" {
		return nil, nil
	}
	moved, err := s.pointChanges(ctx, before.metadata, after.metadata, "untracked")
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(record.UntrackedBefore))
	for _, name := range record.UntrackedBefore {
		names[name] = true
	}
	for _, change := range moved {
		name := strings.TrimPrefix(change.path, "untracked/")
		switch change.status {
		case 'A':
			names[name] = true
		case 'D':
			delete(names, name)
		}
	}
	return untrackedChanges(sortedWorkspacePaths(names)), nil
}

// pointWorktreeChanges lists the changes that were not staged. A raw point
// holds the bytes on disk, which differ from the index in every text file
// where Git converts line ends, and in every file a filter rewrites; those
// differences are no changes.
func (s *gitSession) pointWorktreeChanges(ctx context.Context, point journalPoint) ([]pointChange, error) {
	changes, err := s.pointChanges(ctx, point.index, point.hash)
	if err != nil || !point.raw || len(changes) == 0 {
		return changes, err
	}
	// The raw tree of a point also holds the untracked files.
	changes = slices.DeleteFunc(changes, func(change pointChange) bool { return change.status == 'A' })
	var modified strings.Builder
	count := 0
	for _, change := range changes {
		if change.status != 'D' {
			modified.WriteString(change.path + "\x00")
			count++
		}
	}
	if count == 0 {
		return changes, nil
	}
	real := make(map[string]bool)
	if count <= 10*MaxPreviewFiles { // more than that is a whole converted checkout
		var stats, filters string
		err := parallel(func() (err error) {
			stats, err = s.previewText(ctx, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-cr-at-eol", point.index, point.hash, "--")
			return err
		}, func() (err error) {
			filters, err = s.cmd.New([]string{"git", "check-attr", "-z", "--stdin", "filter"}).SetStdin(modified.String()).DontLog().RunWithOutput()
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(stats, "\x00") {
			if columns := strings.SplitN(line, "\t", 3); len(columns) == 3 && (columns[0] != "0" || columns[1] != "0") {
				real[columns[2]] = true
			}
		}
		fields := strings.Split(filters, "\x00")
		for i := 0; i+2 < len(fields); i += 3 {
			if value := fields[i+2]; value != "unspecified" && value != "unset" {
				delete(real, fields[i])
			}
		}
	}
	return slices.DeleteFunc(changes, func(change pointChange) bool { return change.status != 'D' && !real[change.path] }), nil
}

// pointConflicts are the paths that were unresolved at a point.
func (s *gitSession) pointConflicts(ctx context.Context, point journalPoint) (map[string]bool, error) {
	stages, err := s.previewText(ctx, "cat-file", "blob", point.metadata+":index/stages")
	if err != nil {
		return nil, err
	}
	conflicts := make(map[string]bool)
	for stages != "" {
		var line string
		line, stages, _ = strings.Cut(stages, "\x00")
		if head, name, ok := strings.Cut(line, "\t"); ok && !strings.HasSuffix(head, " 0") {
			conflicts[name] = true
		}
	}
	return conflicts, nil
}

// groupPreviewFiles makes one row for each path, in the order the window
// shows them: conflicts, staged, changed, untracked.
func groupPreviewFiles(conflicts map[string]bool, staged, changed, untracked []pointChange) []PreviewFile {
	files := make([]PreviewFile, 0, len(conflicts)+len(staged)+len(changed)+len(untracked))
	at := make(map[string]int)
	for _, name := range sortedWorkspacePaths(conflicts) {
		at[name] = len(files)
		files = append(files, PreviewFile{Path: name, Status: 'M', Group: PreviewConflicted})
	}
	add := func(changes []pointChange, group PreviewGroup) {
		for _, change := range changes {
			if i, listed := at[change.path]; listed {
				files[i].AlsoChanged = files[i].Group == PreviewStaged
				continue
			}
			at[change.path] = len(files)
			files = append(files, PreviewFile{Path: change.path, Status: change.status, Group: group})
		}
	}
	add(staged, PreviewStaged)
	add(changed, PreviewChanged)
	add(untracked, PreviewUntracked)
	return files
}

type savedFile struct {
	mode, kind, object string
	size               int64
}

// savedFiles reads the entries of the paths below prefix in a tree.
func (s *gitSession) savedFiles(ctx context.Context, tree, prefix string, paths []string) (map[string]savedFile, error) {
	files := make(map[string]savedFile, len(paths))
	for start := 0; start < len(paths); {
		args := []string{"ls-tree", "-l", "-z", tree, "--"}
		for size := 0; start < len(paths) && size < previewArgs; start++ {
			args = append(args, prefix+paths[start])
			size += len(prefix) + len(paths[start]) + 3
		}
		output, err := s.previewText(ctx, args...)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(output, "\x00") {
			head, name, ok := strings.Cut(line, "\t")
			columns := strings.Fields(head)
			if !ok || len(columns) != 4 {
				continue
			}
			file := savedFile{mode: columns[0], kind: columns[1], object: columns[2]}
			file.size, _ = strconv.ParseInt(columns[3], 10, 64)
			files[strings.TrimPrefix(name, prefix)] = file
		}
	}
	return files, nil
}

// worktreeObjects names the content of files as Git would, without cleaning it
// and without storing anything. A file that is gone has no entry.
func (s *gitSession) worktreeObjects(ctx context.Context, paths []string) (map[string]string, error) {
	paths = slices.Clone(paths)
	sort.Strings(paths)
	paths = slices.Compact(paths)
	objects := make([]string, len(paths))
	names := make([]string, len(paths))
	// Over SSH each look at a file is a round trip, so a few go at once.
	var group sync.WaitGroup
	slots := make(chan struct{}, 16)
	for i, name := range paths {
		slots <- struct{}{}
		group.Add(1)
		go func() {
			defer func() { <-slots; group.Done() }()
			filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), name)
			if err != nil || ctx.Err() != nil {
				return
			}
			info, err := s.fileService().Lstat(filename)
			switch {
			case err != nil:
			case info.Mode()&os.ModeSymlink != 0:
				if target, err := s.fileService().Readlink(filename); err == nil {
					objects[i] = blobName(target, s.objectIDLength())
				}
			case !info.Mode().IsRegular():
				objects[i] = "directory"
			default:
				// The memory of hashes is only read here: an entry in it also
				// says that Git holds the content, which hashing alone does not.
				if oid, ok := s.cachedFileHash(filename, info); ok {
					objects[i] = oid
				} else {
					names[i] = filename
				}
			}
		}()
	}
	group.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var input strings.Builder
	var asked []int
	for i, name := range names {
		if name != "" && !strings.ContainsAny(name, "\n\"") {
			input.WriteString(name + "\n")
			asked = append(asked, i)
		}
	}
	if len(asked) > 0 {
		output, err := s.cmd.New([]string{"git", "hash-object", "--no-filters", "--stdin-paths"}).SetStdin(input.String()).DontLog().RunWithOutput()
		oids := strings.Fields(output)
		if err != nil || len(oids) != len(asked) {
			return nil, fmt.Errorf("compare the files with the recovery point: %w", errors.Join(err, errPreviewRace))
		}
		for i, at := range asked {
			objects[at] = oids[i]
		}
	}
	result := make(map[string]string, len(paths))
	for i, name := range paths {
		if objects[i] != "" {
			result[name] = objects[i]
		}
	}
	return result, nil
}

var errPreviewRace = errors.New("a file changed while it was read")

func (s *gitSession) objectIDLength() int {
	if format, err := s.gitText("rev-parse", "--show-object-format"); err == nil && format == "sha256" {
		return 64
	}
	return 40
}

func blobName(content string, length int) string {
	data := fmt.Appendf(nil, "blob %d\x00%s", len(content), content)
	if length == 64 {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])
}

// recordIndexTree is the index a staging entry kept for the side.
func recordIndexTree(record OperationRecord, side OperationSide) string {
	if side == OperationAfter {
		return record.IndexAfter
	}
	return record.IndexBefore
}

// previewIndexFiles lists what was staged at the moment and what the staging
// action touched, compared with what is staged now.
func (s *gitSession) previewIndexFiles(ctx context.Context, record OperationRecord, preview *OperationPreview) error {
	tree, head := recordIndexTree(record, preview.Side), preview.Head
	if head == "" {
		head = emptyTreeHash
	}
	var staged, touched []pointChange
	err := errors.New("no index was kept")
	if tree != "" {
		err = parallel(func() (err error) {
			staged, err = s.pointChanges(ctx, head, tree)
			return err
		}, func() (err error) {
			if record.IndexBefore != "" && record.IndexAfter != "" {
				touched, err = s.pointChanges(ctx, record.IndexBefore, record.IndexAfter)
			}
			return err
		})
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		preview.Missing = true // Git keeps the index after an action only for a while.
		return nil
	}
	preview.Files = groupPreviewFiles(nil, staged, nil, nil)
	listed := make(map[string]bool, len(staged))
	for _, change := range staged {
		listed[change.path] = true
	}
	for _, change := range touched {
		if !listed[change.path] {
			preview.Files = append(preview.Files, PreviewFile{Path: change.path, Status: change.status, Group: PreviewUnstagedThen})
		}
	}
	if extra := len(preview.Files) - MaxPreviewFiles; extra > 0 {
		preview.MoreFiles, preview.Files = extra, preview.Files[:MaxPreviewFiles]
	}
	paths := make([]string, len(preview.Files))
	for i, file := range preview.Files {
		paths[i] = file.Path
	}
	var then map[string]savedFile
	var now map[string]string
	if err := parallel(func() (err error) {
		then, err = s.savedFiles(ctx, tree, "", paths)
		return err
	}, func() (err error) {
		now, err = s.indexObjects(ctx, paths)
		return err
	}); err != nil {
		return err
	}
	for i := range preview.Files {
		file := &preview.Files[i]
		file.Object, file.Size = then[file.Path].object, then[file.Path].size
		file.indexNow = now[file.Path]
		if file.indexNow == file.Object {
			file.State = PreviewSame
		}
	}
	return nil
}

// indexObjects names the staged content of the paths.
func (s *gitSession) indexObjects(ctx context.Context, paths []string) (map[string]string, error) {
	objects := make(map[string]string, len(paths))
	for start := 0; start < len(paths); {
		args := []string{"ls-files", "--stage", "-z", "--"}
		for size := 0; start < len(paths) && size < previewArgs; start++ {
			args = append(args, paths[start])
			size += len(paths[start]) + 3
		}
		output, err := s.previewText(ctx, args...)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(output, "\x00") {
			head, name, ok := strings.Cut(line, "\t")
			if columns := strings.Fields(head); ok && len(columns) == 3 {
				objects[name] = columns[1]
			}
		}
	}
	return objects, nil
}

// previewSingleFile describes an entry that kept the one file it rewrote.
func (s *gitSession) previewSingleFile(record OperationRecord, preview *OperationPreview) error {
	if preview.Side == OperationAfter {
		// Only a fingerprint of the result is kept, not the result.
		preview.Missing = true
		return nil
	}
	file := PreviewFile{Path: s.recordFileName(record), Status: 'M', Group: PreviewChanged}
	current, err := s.fileService().ReadFile(record.FilePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	exists := err == nil
	if record.FileExisted {
		before, err := s.fileService().ReadFile(s.beforeFilePath(record.ID))
		if err != nil {
			preview.Missing = true
			return nil
		}
		file.Object, file.Size = digestHex(before), int64(len(before))
	} else {
		file.Status = 'D'
	}
	now := ""
	if exists {
		now = digestHex(current)
	}
	switch now {
	case file.Object:
		file.State = PreviewSame
	case record.FileAfter:
	default:
		file.State = PreviewNewer
	}
	preview.Files = []PreviewFile{file}
	return nil
}

// recordFileName is the entry's file as the window names files: relative to
// the working tree, or its whole path where it lies outside.
func (s *gitSession) recordFileName(record OperationRecord) string {
	root := filepath.ToSlash(s.git.RepoPaths.WorktreePath())
	name := filepath.ToSlash(record.FilePath)
	if inside, ok := strings.CutPrefix(name, strings.TrimSuffix(root, "/")+"/"); ok {
		return inside
	}
	return name
}

// OperationFileText reads one listed file as it is now and as it was.
func (s *gitSession) OperationFileText(ctx context.Context, id string, side OperationSide, file PreviewFile) (OperationFileText, error) {
	if strings.HasPrefix(id, conflictPreviewPrefix) {
		return s.conflictFileText(file)
	}
	record, err := s.previewRecord(id)
	if err != nil {
		return OperationFileText{}, err
	}
	if file.Size > MaxPreviewText {
		return OperationFileText{TooLarge: true}, nil
	}
	var text OperationFileText
	then := func() error {
		if file.Object == "" {
			return nil
		}
		if record.FilePath != "" {
			data, err := s.fileService().ReadFile(s.beforeFilePath(record.ID))
			text.Then = string(data)
			return err
		}
		var err error
		text.Then, err = s.previewText(ctx, "cat-file", "blob", file.Object)
		return err
	}
	now := func() error {
		if recordIndexTree(record, side) != "" {
			if file.indexNow == "" {
				return nil
			}
			size, err := s.previewText(ctx, "cat-file", "-s", file.indexNow)
			if err != nil {
				return err
			}
			if count, _ := strconv.ParseInt(strings.TrimSpace(size), 10, 64); count > MaxPreviewText {
				text.TooLarge = true
				return nil
			}
			text.Now, err = s.previewText(ctx, "cat-file", "blob", file.indexNow)
			return err
		}
		filename := record.FilePath
		if filename == "" {
			if filename, err = s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path); err != nil {
				return err
			}
		}
		text.Now, text.TooLarge, err = s.fileTextNow(filename)
		return err
	}
	if err := parallel(then, now); err != nil {
		return OperationFileText{}, err
	}
	if text.TooLarge {
		return OperationFileText{TooLarge: true}, nil
	}
	text.Binary = looksBinary(text.Now) || looksBinary(text.Then)
	return text, nil
}

func looksBinary(text string) bool { return strings.IndexByte(text[:min(len(text), 8000)], 0) >= 0 }

// fileTextNow reads a file on disk, or where a link leads. A file that is not
// there is empty.
func (s *gitSession) fileTextNow(filename string) (text string, tooLarge bool, err error) {
	info, err := s.fileService().Lstat(filename)
	switch {
	case os.IsNotExist(err):
		return "", false, nil
	case err != nil:
		return "", false, err
	case info.Mode()&os.ModeSymlink != 0:
		text, err = s.fileService().Readlink(filename)
		return text, false, err
	case !info.Mode().IsRegular():
		return "", false, nil
	case info.Size() > MaxPreviewText:
		return "", true, nil
	}
	data, err := s.fileService().ReadFile(filename)
	return string(data), false, err
}
