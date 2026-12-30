package repository

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// A checkpoint, a recovery point and a conflict kept for later are looked at
// through OperationPreviewSession as a journal entry is, under these IDs.
const (
	snapshotPreviewPrefix = "snapshot:"
	conflictPreviewPrefix = "conflict:"
	// snapshotRecordKind marks the entry made up for a snapshot. It is never
	// written to the journal.
	snapshotRecordKind = "snapshot"
)

// PreviewID names the snapshot to OperationPreviewSession.
func (w WorkSnapshot) PreviewID() string {
	return snapshotPreviewPrefix + w.Kind + ":" + w.ID
}

// PreviewID names the recovery to OperationPreviewSession.
func (r FileRecoveryRecord) PreviewID() string { return conflictPreviewPrefix + r.OperationID }

// snapshotRecord stands a snapshot in for an entry of the journal, one that
// kept the files but did nothing.
func (s *gitSession) snapshotRecord(id string) (OperationRecord, error) {
	kind, hash, _ := strings.Cut(strings.TrimPrefix(id, snapshotPreviewPrefix), ":")
	ref, err := workSnapshotRef(kind, hash)
	if err != nil {
		return OperationRecord{}, err
	}
	output, err := s.gitText("for-each-ref", "--format=%(objectname)%00%(parent)%00%(contents:subject)", ref)
	fields := strings.Split(strings.TrimSpace(output), "\x00")
	if err != nil || len(fields) != 3 {
		return OperationRecord{}, fmt.Errorf("recovery entry no longer exists")
	}
	base, _, _ := strings.Cut(fields[1], " ")
	return OperationRecord{
		ID: id, Kind: snapshotRecordKind, Summary: fields[2], Status: OperationSucceeded, HeadBefore: base,
		Snapshot: &WorkSnapshot{ID: hash, Hash: fields[0], Kind: kind, Name: fields[2]},
	}, nil
}

// pointUntracked lists the untracked files a point holds.
func (s *gitSession) pointUntracked(ctx context.Context, point journalPoint) ([]pointChange, error) {
	output, err := s.previewText(ctx, "ls-tree", "-r", "-z", "--name-only", point.metadata, "untracked/")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range strings.Split(output, "\x00") {
		names = append(names, strings.TrimPrefix(name, "untracked/"))
	}
	return untrackedChanges(names), nil
}

// previewConflict shows the one file of a conflict kept before it was resolved.
func (s *gitSession) previewConflict(ctx context.Context, id string) (OperationPreview, error) {
	record, err := s.ReadFileRecovery(ctx, id)
	if err != nil {
		return OperationPreview{}, err
	}
	filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), record.Path)
	if err != nil {
		return OperationPreview{}, err
	}
	now := ""
	content, err := s.fileService().ReadFile(filename)
	switch {
	case err == nil:
		now = fileRecoveryDigest(content)
	case !os.IsNotExist(err):
		return OperationPreview{}, err
	}
	saved := record.Initial.Worktree
	file := PreviewFile{Path: record.Path, Status: 'M', Group: PreviewConflicted, Object: saved.Digest, Size: saved.Size}
	if !saved.Present {
		file.Status, file.Object = 'D', ""
	}
	preview := OperationPreview{Scope: PreviewConflict}
	left := ""
	if record.After.Worktree.Present {
		left = record.After.Worktree.Digest
	}
	switch now {
	case file.Object:
		file.State = PreviewSame
	case left:
	default:
		file.State, preview.UndoBlocked = PreviewNewer, UndoBlockedNewer
	}
	preview.Files = []PreviewFile{file}
	return preview, nil
}

func (s *gitSession) conflictFileText(file PreviewFile) (OperationFileText, error) {
	if file.Size > MaxPreviewText {
		return OperationFileText{TooLarge: true}, nil
	}
	var text OperationFileText
	if file.Object != "" {
		payload, err := s.fileRecoveryPayloadPath(file.Object)
		if err != nil {
			return OperationFileText{}, err
		}
		data, err := s.fileService().ReadFile(payload)
		if err != nil {
			return OperationFileText{}, fmt.Errorf("read the saved file: %w", err)
		}
		text.Then = string(data)
	}
	filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path)
	if err != nil {
		return OperationFileText{}, err
	}
	if text.Now, text.TooLarge, err = s.fileTextNow(filename); err != nil {
		return OperationFileText{}, err
	}
	if text.TooLarge {
		return OperationFileText{TooLarge: true}, nil
	}
	text.Binary = looksBinary(text.Now) || looksBinary(text.Then)
	return text, nil
}
