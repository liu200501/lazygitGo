package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// Discarding whole files and cleaning keep a copy of just the files they take,
// at every journal level but Off. The full level's recovery point describes
// the whole workspace and takes many seconds in a large checkout; this one
// reads the named paths and the index, so discarding one file stays quick.
//
// The copy is a Git tree pinned by the record's ref: a manifest of the paths
// and, under objects/, every blob it names. Paths are only in the manifest, so
// a name no Git tree may hold is kept too.

// UndoRestorePaths puts back the files a discard took, and their index entries.
const UndoRestorePaths = "restore-paths"

const (
	pathsCopyManifest = "manifest.json"
	pathsCopyObjects  = "objects/"
)

// copiedFile is one file of a copy. A path may hold any bytes, which JSON text
// cannot, so it is stored as bytes.
type copiedFile struct {
	Path   []byte `json:"path"`
	Mode   string `json:"mode"` // 100644, 100755 or 120000
	Perm   uint32 `json:"perm,omitempty"`
	Object string `json:"object"`
	Size   int64  `json:"size"`
}

// pathsCopy is what a discard is about to change.
type pathsCopy struct {
	// Paths are all the paths it covers, those with no file included: Undo
	// removes what the discard put there.
	Paths [][]byte     `json:"paths"`
	Files []copiedFile `json:"files"`
	// Index holds their entries as `git ls-files --stage -z` prints them, and
	// Intent the ones added with "git add -N".
	Index  []byte   `json:"index"`
	Intent [][]byte `json:"intent,omitempty"`
}

func (c pathsCopy) names() []string {
	names := make([]string, len(c.Paths))
	for i, name := range c.Paths {
		names[i] = string(name)
	}
	return names
}

// pathsOnDisk are the paths of a discard with every folder among them replaced
// by the files in it, and what is on disk there now. A folder is an untracked
// repository, or one that took the place of a file. A submodule's folder stays:
// discarding does not touch what is in it.
func (s *gitSession) pathsOnDisk(ctx context.Context, targets []string, submodules map[string]bool) ([]string, []workspaceFile, error) {
	names := make([]string, 0, len(targets))
	for _, name := range targets {
		names = append(names, strings.TrimSuffix(name, "/"))
	}
	slices.Sort(names)
	names = slices.Compact(names)
	files, err := s.lstatWorkspaceFiles(names)
	if err != nil {
		return nil, nil, err
	}
	var inside func(name string) error
	inside = func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		folder, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), name)
		if err != nil {
			return err
		}
		entries, err := s.fileService().ReadDir(folder)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child := name + "/" + entry.Name()
			if entry.IsDir() {
				if err := inside(child); err != nil {
					return err
				}
				continue
			}
			names = append(names, child)
			files = append(files, workspaceFile{filename: s.joinPath(folder, entry.Name()), info: entry})
		}
		return nil
	}
	for i := range len(names) {
		if files[i].info != nil && files[i].info.IsDir() && !submodules[names[i]] {
			if err := inside(names[i]); err != nil {
				return nil, nil, err
			}
		}
	}
	return names, files, nil
}

// sameFiles says nothing was written to the files between two looks at them.
func sameFiles(names []string, files []workspaceFile, namesNow []string, filesNow []workspaceFile) bool {
	if !slices.Equal(names, namesNow) {
		return false
	}
	for i := range files {
		if fileStamp(files[i].info) != fileStamp(filesNow[i].info) {
			return false
		}
	}
	return true
}

// fileStamp tells two states of a file apart without reading it.
func fileStamp(info os.FileInfo) string {
	if info == nil {
		return "gone"
	}
	if info.IsDir() {
		return "folder"
	}
	return fmt.Sprintf("%o %d %d", info.Mode(), info.Size(), info.ModTime().UnixNano())
}

// indexEntriesOf are the index entries of the named paths, as `git ls-files
// --stage -z` prints them. It asks for the whole index: thousands of names do
// not fit on a command line.
func (s *gitSession) indexEntriesOf(names []string) (string, error) {
	output, err := s.cmd.New([]string{"git", "ls-files", "--stage", "-z"}).DontLog().RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("read the index: %w: %s", err, strings.TrimSpace(output))
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[strings.TrimSuffix(name, "/")] = true
	}
	var kept strings.Builder
	for entry := range strings.SplitSeq(output, "\x00") {
		if _, name, ok := strings.Cut(entry, "\t"); ok && wanted[name] {
			kept.WriteString(entry + "\x00")
		}
	}
	return kept.String(), nil
}

// submodulesIn names the submodules among index entries.
func submodulesIn(entries string) map[string]bool {
	found := make(map[string]bool)
	for entry := range strings.SplitSeq(entries, "\x00") {
		if head, name, ok := strings.Cut(entry, "\t"); ok && strings.HasPrefix(head, "160000 ") {
			found[name] = true
		}
	}
	return found
}

var errPathsKeepChanging = errors.New("the files kept changing while they were being saved")

// copyPaths saves the paths and returns the tree holding them. The files are
// looked at again once they are saved, right before the caller changes them: a
// write that came meanwhile is not in the copy, so it is taken again.
func (s *gitSession) copyPaths(ctx context.Context, targets []string) (string, pathsCopy, error) {
	for attempt := range recoveryAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", pathsCopy{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * 150 * time.Millisecond):
			}
		}
		index, err := s.indexEntriesOf(targets)
		if err != nil {
			return "", pathsCopy{}, err
		}
		submodules := submodulesIn(index)
		names, files, err := s.pathsOnDisk(ctx, targets, submodules)
		if err != nil {
			return "", pathsCopy{}, err
		}
		tree, saved, err := s.savePaths(names, files, index)
		if err != nil {
			return "", pathsCopy{}, err
		}
		if err := ctx.Err(); err != nil {
			return "", pathsCopy{}, err
		}
		namesNow, filesNow, err := s.pathsOnDisk(ctx, targets, submodules)
		if err != nil {
			return "", pathsCopy{}, err
		}
		indexNow, err := s.indexEntriesOf(targets)
		if err != nil {
			return "", pathsCopy{}, err
		}
		if index == indexNow && sameFiles(names, files, namesNow, filesNow) {
			return tree, saved, nil
		}
	}
	return "", pathsCopy{}, errPathsKeepChanging
}

func (s *gitSession) savePaths(names []string, files []workspaceFile, index string) (string, pathsCopy, error) {
	saved := pathsCopy{Paths: make([][]byte, len(names))}
	hashed := make([]string, len(names))
	var batch []int
	var input strings.Builder
	for i, name := range names {
		saved.Paths[i] = []byte(name)
		info := files[i].info
		if info == nil || !info.Mode().IsRegular() {
			continue
		}
		if oid, ok := s.cachedFileHash(files[i].filename, info); ok {
			hashed[i] = oid
		} else if !strings.ContainsAny(files[i].filename, "\n\"") {
			// Git reads these names a line at a time.
			input.WriteString(files[i].filename + "\n")
			batch = append(batch, i)
		}
	}
	if len(batch) > 0 {
		// A file that keeps changing fails the batch; each is then tried alone.
		if oids, err := s.hashWorktreeBatch(input.String(), len(batch)); err == nil {
			for at, i := range batch {
				hashed[i] = oids[at]
				s.rememberFileHash(files[i].filename, files[i].info, oids[at])
			}
		}
	}
	root := newWorkspaceTreeNode()
	keep := func(oid string) {
		root.insert(pathsCopyObjects+oid, workspaceTreeEntry{mode: "100644", oid: oid})
	}
	for i, name := range names {
		info := files[i].info
		if info == nil {
			continue
		}
		file := copiedFile{Path: []byte(name), Mode: "100644", Perm: uint32(info.Mode().Perm()), Object: hashed[i], Size: info.Size()}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := s.fileService().Readlink(files[i].filename)
			if err != nil {
				return "", pathsCopy{}, fmt.Errorf("save %s: %w", name, err)
			}
			file.Mode, file.Perm, file.Size = "120000", 0, int64(len(target))
			if file.Object, err = workspaceMetadataBlob(s, []byte(target)); err != nil {
				return "", pathsCopy{}, fmt.Errorf("save %s: %w", name, err)
			}
		case !info.Mode().IsRegular():
			continue // a folder, whose files are listed too, or a socket
		case file.Object == "":
			var err error
			if file.Object, err = s.hashWorktreeFile(files[i].filename); err != nil {
				return "", pathsCopy{}, fmt.Errorf("save %s: %w", name, err)
			}
		}
		if info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			file.Mode = "100755"
		}
		saved.Files = append(saved.Files, file)
		keep(file.Object)
	}
	intent, err := s.intentToAddPaths()
	if err != nil {
		return "", pathsCopy{}, err
	}
	for entry := range strings.SplitSeq(index, "\x00") {
		head, name, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		if slices.Contains(intent, name) {
			saved.Intent = append(saved.Intent, []byte(name))
			continue
		}
		saved.Index = append(saved.Index, entry+"\x00"...)
		if fields := strings.Fields(head); len(fields) == 3 && fields[0] != "160000" {
			keep(fields[1]) // a staged version may be in no commit
		}
	}
	manifest, err := json.Marshal(saved)
	if err != nil {
		return "", pathsCopy{}, err
	}
	oid, err := workspaceMetadataBlob(s, manifest)
	if err != nil {
		return "", pathsCopy{}, err
	}
	root.insert(pathsCopyManifest, workspaceTreeEntry{mode: "100644", oid: oid})
	tree, err := s.writeWorkspaceTree(root)
	return tree, saved, err
}

func (s *gitSession) readPathsCopy(tree string) (pathsCopy, error) {
	text, err := s.cmd.New([]string{"git", "cat-file", "blob", tree + ":" + pathsCopyManifest}).DontLog().RunWithOutput()
	if err != nil {
		return pathsCopy{}, fmt.Errorf("the saved copy of the files is gone")
	}
	var saved pathsCopy
	if err := json.Unmarshal([]byte(text), &saved); err != nil {
		return pathsCopy{}, fmt.Errorf("the saved copy of the files is damaged: %w", err)
	}
	return saved, nil
}

// pathsState fingerprints what the paths hold: the bytes and executable bit of
// each file, and the index entries.
func (s *gitSession) pathsState(ctx context.Context, names []string) (string, error) {
	files, err := s.lstatWorkspaceFiles(names)
	if err != nil {
		return "", err
	}
	objects, err := s.worktreeObjects(ctx, names)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	for i, name := range names {
		object, info := objects[name], files[i].info
		if object == "" && info != nil && info.Mode().IsRegular() {
			// The batch leaves out a name that does not fit on one line.
			if object, err = s.hashWorktreeFile(files[i].filename); err != nil {
				return "", err
			}
		}
		executable := info != nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
		fmt.Fprintf(sum, "%s\x00%s %t\x00", name, object, executable)
	}
	index, err := s.indexEntriesOf(names)
	if err != nil {
		return "", err
	}
	sum.Write([]byte(index))
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// mutatePaths runs an action that discards the named paths, after saving a copy
// of them. Nothing is discarded unless the copy was saved. The caller holds the
// worktree mutation lock.
func (s *gitSession) mutatePaths(ctx context.Context, kind, summary string, targets []string, mutate func() error) error {
	if !safetyRecords() {
		return mutate()
	}
	refuse := func(err error) error {
		return fmt.Errorf("nothing was changed, because a copy of the files could not be saved first: %w", err)
	}
	record, name, err := s.beginSmallRecord(kind, summary, UndoRestorePaths)
	if err != nil {
		return refuse(err)
	}
	drop := func(err error) error {
		s.discardSmallRecord(record)
		return refuse(err)
	}
	tree, saved, err := s.copyPaths(ctx, targets)
	if err != nil {
		return drop(err)
	}
	if record.RefName, err = s.pinJournalObject(record.ID, tree); err != nil {
		return drop(err)
	}
	record.PathsCopy = tree
	if err := s.writeOperationRecord(name, record); err != nil {
		return drop(err)
	}
	actionErr := mutate()
	// The copy is needed whatever comes of reading the result.
	after, err := s.pathsState(context.WithoutCancel(ctx), saved.names())
	if err != nil {
		record.Status, record.UndoKind = OperationInterrupted, ""
		_ = s.writeOperationRecord(name, record)
		return actionErr
	}
	record.PathsAfter = after
	return s.finishSmallRecord(ctx, record, name, after != s.copiedState(saved), actionErr)
}

// copiedState is the pathsState a complete restore of the copy gives, or ""
// when it cannot be told without restoring it.
func (s *gitSession) copiedState(saved pathsCopy) string {
	files := make(map[string]copiedFile, len(saved.Files))
	for _, file := range saved.Files {
		files[string(file.Path)] = file
	}
	if len(saved.Intent) > 0 {
		return ""
	}
	submodules := submodulesIn(string(saved.Index))
	sum := sha256.New()
	for _, name := range saved.names() {
		if submodules[name] {
			return ""
		}
		file := files[name]
		fmt.Fprintf(sum, "%s\x00%s %t\x00", name, file.Object, file.Mode == "100755")
	}
	sum.Write(saved.Index)
	return hex.EncodeToString(sum.Sum(nil))
}

// requireUnchangedPaths is the precondition of UndoRestorePaths: the paths are
// still what the discard left. Changes to other files do not matter.
func (s *gitSession) requireUnchangedPaths(ctx context.Context, record OperationRecord) error {
	if record.Worktree != s.git.RepoPaths.WorktreePath() {
		return fmt.Errorf("operation belongs to a different worktree")
	}
	branch, head, err := s.currentOperationIdentity()
	if err != nil {
		return err
	}
	if branch != record.BranchAfter || head != record.HeadAfter {
		return fmt.Errorf("HEAD or its branch moved after this operation; take the files back one by one from the Safety Journal instead")
	}
	if err := s.validateJournalPin(record.RefName, record.PathsCopy); err != nil {
		return err
	}
	saved, err := s.readPathsCopy(record.PathsCopy)
	if err != nil {
		return err
	}
	state, err := s.pathsState(ctx, saved.names())
	if err != nil {
		return err
	}
	if state != record.PathsAfter {
		return fmt.Errorf("the files were changed after this operation; undo would overwrite that newer work")
	}
	return nil
}

// undoPathsOperation puts the files and their index entries back.
func (s *gitSession) undoPathsOperation(ctx context.Context, record OperationRecord) error {
	saved, err := s.readPathsCopy(record.PathsCopy)
	if err != nil {
		return err
	}
	if err := s.checkOutBack(record); err != nil {
		return err
	}
	if err := s.writeCopiedFiles(ctx, saved, saved.names()); err != nil {
		return err
	}
	return s.restoreCopiedIndex(saved)
}

// writeCopiedFiles writes the named paths as the copy has them, and removes the
// files at those it has none for. The first batch is read before anything is
// changed, and each later one before it is written.
func (s *gitSession) writeCopiedFiles(ctx context.Context, saved pathsCopy, names []string) error {
	submodules := submodulesIn(string(saved.Index))
	kept := make(map[string]copiedFile, len(saved.Files))
	for _, file := range saved.Files {
		kept[string(file.Path)] = file
	}
	var files []copiedFile
	var gone []string
	for _, name := range names {
		if file, ok := kept[name]; ok {
			files = append(files, file)
		} else if !submodules[name] {
			gone = append(gone, name)
		}
	}
	oids := make([]string, len(files))
	for i, file := range files {
		oids[i] = file.Object
	}
	kinds, err := s.objectKinds(oids)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(kinds, func(kind string) bool { return kind != "blob" }); i >= 0 {
		return fmt.Errorf("the saved copy of %s is gone", files[i].Path)
	}
	stale, err := s.lstatWorkspaceFiles(gone)
	if err != nil {
		return err
	}
	for _, file := range stale {
		// A folder at a path that had no file is not what the discard put there.
		if file.info == nil || file.info.IsDir() {
			continue
		}
		if err := s.fileService().Remove(file.filename); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for part := range slices.Chunk(files, recoveryBlobBatch) {
		oids := make([]string, len(part))
		for i, file := range part {
			oids[i] = file.Object
		}
		payloads, err := s.readFileRecoveryBlobs(oids)
		if err != nil {
			return err
		}
		if err := s.forEachFile(ctx, len(part), func(i int) error {
			filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), string(part[i].Path))
			if err != nil {
				return err
			}
			return s.writeCopiedFile(filename, part[i], payloads[part[i].Object])
		}); err != nil {
			return fmt.Errorf("restore the files: %w", err)
		}
	}
	return nil
}

func (s *gitSession) writeCopiedFile(filename string, file copiedFile, content []byte) error {
	if file.Mode != "120000" {
		return s.fileService().WriteFileAtomic(filename, content, os.FileMode(file.Perm))
	}
	if err := s.fileService().MkdirAll(parentPath(filename), 0o755); err != nil {
		return err
	}
	if err := s.fileService().Remove(filename); err != nil && !os.IsNotExist(err) {
		return err
	}
	return s.fileService().Symlink(string(content), filename)
}

func parentPath(filename string) string {
	if at := strings.LastIndexAny(filename, `/\`); at > 0 {
		return filename[:at]
	}
	return filename
}

func (s *gitSession) restoreCopiedIndex(saved pathsCopy) error {
	now, err := s.indexEntriesOf(saved.names())
	if err != nil {
		return err
	}
	var input strings.Builder
	removed := make(map[string]bool)
	for entry := range strings.SplitSeq(now, "\x00") {
		head, name, ok := strings.Cut(entry, "\t")
		if fields := strings.Fields(head); ok && len(fields) == 3 && !removed[name] {
			removed[name] = true
			fmt.Fprintf(&input, "0 %s\t%s\x00", strings.Repeat("0", len(fields[1])), name)
		}
	}
	input.Write(saved.Index)
	if input.Len() > 0 && now != string(saved.Index) {
		if output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).SetStdin(input.String()).RunWithOutput(); err != nil {
			return fmt.Errorf("the files are back, but not what was staged: %w: %s", err, strings.TrimSpace(output))
		}
	}
	// It reports files that are modified as an error, which they are.
	_, _ = s.cmd.New([]string{"git", "update-index", "-q", "--refresh"}).RunWithOutput()
	intent := make([]string, len(saved.Intent))
	for i, name := range saved.Intent {
		intent[i] = string(name)
	}
	return s.markIntentToAdd(intent)
}

// takeBackCopied puts some of a discard's files back, whatever happened since.
func (s *gitSession) takeBackCopied(ctx context.Context, record OperationRecord, side OperationSide, paths []string, summary string) error {
	if side == OperationAfter {
		return fmt.Errorf("this entry did not keep the files after the operation")
	}
	saved, err := s.readPathsCopy(record.PathsCopy)
	if err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	// What is written over is itself kept.
	return s.mutatePaths(ctx, OperationTakeBack, summary, paths, func() error { return s.writeCopiedFiles(ctx, saved, paths) })
}

// previewCopiedFiles lists the files a discard took.
func (s *gitSession) previewCopiedFiles(ctx context.Context, record OperationRecord, preview *OperationPreview) error {
	saved, err := s.readPathsCopy(record.PathsCopy)
	if preview.Side == OperationAfter || err != nil {
		preview.Missing = true
		return nil
	}
	indexed := make(map[string]bool)
	for entry := range strings.SplitSeq(string(saved.Index), "\x00") {
		if _, name, ok := strings.Cut(entry, "\t"); ok {
			indexed[name] = true
		}
	}
	files := make(map[string]copiedFile, len(saved.Files))
	for _, file := range saved.Files {
		files[string(file.Path)] = file
	}
	submodules := submodulesIn(string(saved.Index))
	var paths []string
	for _, name := range saved.names() {
		file, kept := files[name]
		if submodules[name] || !kept && !indexed[name] {
			continue
		}
		if len(preview.Files) == MaxPreviewFiles {
			preview.MoreFiles++
			continue
		}
		shown := PreviewFile{Path: name, Status: 'M', Group: PreviewChanged, Object: file.Object, Size: file.Size}
		switch {
		case !kept:
			shown.Status = 'D'
		case !indexed[name]:
			shown.Status, shown.Group = 'A', PreviewUntracked
		}
		preview.Files = append(preview.Files, shown)
		paths = append(paths, name)
	}
	now, err := s.worktreeObjects(ctx, paths)
	if err != nil {
		return err
	}
	for i := range preview.Files {
		if now[preview.Files[i].Path] == preview.Files[i].Object {
			preview.Files[i].State = PreviewSame
		}
	}
	return nil
}

// FileStamps is how files stood on disk at one moment, without their content.
type FileStamps map[string]string

// StampFiles looks at the files without reading or locking anything.
func (s *gitSession) StampFiles(ctx context.Context, files []File) (FileStamps, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = file.Path
	}
	found, err := s.lstatWorkspaceFiles(names)
	if err != nil {
		return nil, err
	}
	stamps := make(FileStamps, len(names))
	for i, name := range names {
		stamps[name] = fileStamp(found[i].info)
	}
	return stamps, nil
}

// Changed names the files that are not as they were.
func (before FileStamps) Changed(now FileStamps) []string {
	var changed []string
	for name, stamp := range before {
		if now[name] != stamp {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}
