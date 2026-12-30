package repository

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
)

// TakeBackOperationFiles puts the named files back as a journal entry kept
// them. It never moves HEAD or a branch, and it is itself recorded, so the
// files it writes over can be had again. A staging entry has only the index to
// give, so there the files are staged again and those on disk are left alone.
func (s *gitSession) TakeBackOperationFiles(ctx context.Context, id string, side OperationSide, paths []string) error {
	if strings.HasPrefix(id, conflictPreviewPrefix) {
		return fmt.Errorf("a conflict is restored as a whole")
	}
	record, err := s.previewRecord(id)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("choose the files to take back")
	}
	paths = slices.Clone(paths)
	slices.Sort(paths)
	paths = slices.Compact(paths)
	summary := fmt.Sprintf("Take back %d files from: %s", len(paths), record.Summary)
	if len(paths) == 1 {
		summary = fmt.Sprintf("Take back %s from: %s", paths[0], record.Summary)
	}
	if record.FilePath != "" {
		return s.takeBackSingleFile(ctx, record, side, summary)
	}
	for _, name := range paths {
		if err := snapshotRepositoryPath(name); err != nil {
			return err
		}
	}
	if record.PathsCopy != "" {
		return s.takeBackCopied(ctx, record, side, paths, summary)
	}
	if tree := recordIndexTree(record, side); tree != "" {
		return s.mutateIndex(ctx, OperationStage, summary, func() error { return s.takeBackIndex(ctx, tree, paths) })
	}
	snapshot := record.Snapshot
	if side == OperationAfter {
		snapshot = record.AfterSnapshot
	}
	if snapshot == nil {
		return fmt.Errorf("this entry kept no files")
	}
	return s.withWorkspaceMutation(ctx, OperationTakeBack, summary, false, func() error {
		return s.takeBackFiles(ctx, snapshot, paths)
	}, func(ctx context.Context) (WorkSnapshot, error) { return s.captureChangesSnapshot(ctx, summary, paths) })
}

// takeBackFiles writes the saved bytes of the files. All of them are read
// before the first is written, so a damaged point changes nothing.
func (s *gitSession) takeBackFiles(ctx context.Context, snapshot *WorkSnapshot, paths []string) error {
	if err := s.validateJournalSnapshot(snapshot); err != nil {
		return err
	}
	point, err := s.readJournalPoint(ctx, snapshot)
	if err != nil {
		return err
	}
	saved, err := s.savedFiles(ctx, point.metadata, "worktree/", paths)
	if err != nil {
		return err
	}
	permissions, err := s.readWorkspacePermissions(snapshot.Hash)
	if err != nil {
		return err
	}
	modes := make(map[string]os.FileMode, len(paths))
	for _, entry := range permissions {
		if _, wanted := saved[entry.Path]; wanted {
			modes[entry.Path] = os.FileMode(entry.Mode).Perm()
		}
	}
	type write struct {
		filename string
		content  []byte
		mode     os.FileMode
		link     bool
	}
	var writes []write
	var removals []string
	for _, name := range paths {
		filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), name)
		if err != nil {
			return err
		}
		info, err := s.fileService().Lstat(filename)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		exists := err == nil
		if exists && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s is a folder now; it was not replaced", name)
		}
		file, kept := saved[name]
		if !kept {
			if exists {
				removals = append(removals, filename)
			}
			continue
		}
		if file.kind != "blob" {
			return fmt.Errorf("%s is a submodule or a folder; it cannot be taken back here", name)
		}
		content, err := s.readFileRecoveryBlob(file.object)
		if err != nil {
			return fmt.Errorf("read the saved %s: %w", name, err)
		}
		mode, known := modes[name]
		if !known {
			mode = 0o644
			if file.mode == "100755" {
				mode = 0o755
			}
		}
		writes = append(writes, write{filename: filename, content: content, mode: mode, link: file.mode == "120000"})
	}
	for _, filename := range removals {
		if err := s.fileService().Remove(filename); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("take back the files: %w", err)
		}
	}
	for _, file := range writes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !file.link {
			if err := s.fileService().WriteFileAtomic(file.filename, file.content, file.mode); err != nil {
				return fmt.Errorf("take back the files: %w", err)
			}
			continue
		}
		if err := s.fileService().Remove(file.filename); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("take back the files: %w", err)
		}
		if err := s.fileService().Symlink(string(file.content), file.filename); err != nil {
			return fmt.Errorf("take back the files: %w", err)
		}
	}
	return nil
}

// takeBackIndex stages the paths as the tree has them, and unstages to nothing
// those it does not have.
func (s *gitSession) takeBackIndex(ctx context.Context, tree string, paths []string) error {
	saved, err := s.savedFiles(ctx, tree, "", paths)
	if err != nil {
		return err
	}
	var input strings.Builder
	for _, name := range paths {
		if file, kept := saved[name]; kept {
			fmt.Fprintf(&input, "%s %s 0\t%s\x00", file.mode, file.object, name)
		} else {
			fmt.Fprintf(&input, "0 %s\t%s\x00", strings.Repeat("0", len(tree)), name)
		}
	}
	if output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).SetStdin(input.String()).RunWithOutput(); err != nil {
		return fmt.Errorf("stage the saved files: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// takeBackSingleFile writes the copy an entry keeps of the one file it rewrote,
// whatever has happened to the file since.
func (s *gitSession) takeBackSingleFile(ctx context.Context, record OperationRecord, side OperationSide, summary string) error {
	if side == OperationAfter {
		return fmt.Errorf("this entry did not keep the file after the operation")
	}
	return s.mutateFile(ctx, record.Kind, summary, record.FilePath, func() error { return s.undoFileOperation(record) })
}
