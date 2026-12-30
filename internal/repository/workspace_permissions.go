package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

const (
	workspacePermissionVersion = 1
	workspacePermissionMarker  = "Lazygitgo-Workspace-Permissions: 1\n"
)

type workspacePermissionManifest struct {
	Version int                        `json:"version"`
	Files   []workspacePermissionEntry `json:"files"`
}

type workspacePermissionEntry struct {
	Path string `json:"path"`
	Mode uint32 `json:"mode"`
}

// attachWorkspacePermissions retains the legacy message representation while
// the metadata tree holds the authoritative manifest for new snapshots.
func (s *gitSession) attachWorkspacePermissions(hash, message string, manifest workspacePermissionManifest, metadataParents ...string) (string, error) {
	payload, err := json.Marshal(manifest)
	if err != nil {
		return "", fmt.Errorf("capture workspace permissions: %w", err)
	}
	return s.commitWorkspaceMetadata(hash, message+"\n\n"+workspacePermissionMarker+string(payload)+"\n\n"+workspaceMetadataMarker, metadataParents...)
}

// workspacePermissionsOf lists the modes of the regular files of a capture.
func workspacePermissionsOf(files map[string]workspaceFile) workspacePermissionManifest {
	manifest := workspacePermissionManifest{Version: workspacePermissionVersion}
	for name, file := range files {
		if file.info.Mode().IsRegular() {
			manifest.Files = append(manifest.Files, workspacePermissionEntry{Path: name, Mode: uint32(file.info.Mode().Perm())})
		}
	}
	sort.Slice(manifest.Files, func(i, j int) bool { return manifest.Files[i].Path < manifest.Files[j].Path })
	return manifest
}

// commitWorkspaceMetadata preserves the tree and original work snapshot
// parents. An additional parent pins raw workspace/index/operation metadata.
func (s *gitSession) commitWorkspaceMetadata(hash, message string, metadataParents ...string) (string, error) {
	object, err := s.gitText("cat-file", "commit", hash)
	if err != nil {
		return "", fmt.Errorf("read workspace snapshot: %w", err)
	}
	header, _, found := strings.Cut(object, "\n\n")
	if !found {
		return "", fmt.Errorf("read workspace snapshot: commit has no message")
	}
	var tree string
	var parents []string
	for _, line := range strings.Split(header, "\n") {
		if strings.HasPrefix(line, "tree ") {
			tree = strings.TrimSpace(strings.TrimPrefix(line, "tree "))
			continue
		}
		if strings.HasPrefix(line, "parent ") {
			parents = append(parents, strings.TrimSpace(strings.TrimPrefix(line, "parent ")))
		}
	}
	if tree == "" {
		return "", fmt.Errorf("read workspace snapshot: commit has no tree")
	}
	args := []string{"git", "commit-tree", tree}
	for _, parent := range append(parents, metadataParents...) {
		if !fileRecoveryOID(parent) {
			return "", fmt.Errorf("read workspace snapshot: invalid parent")
		}
		args = append(args, "-p", parent)
	}
	id, err := s.cmd.New(args).SetStdin(message).RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("write workspace permissions: %w: %s", err, strings.TrimSpace(id))
	}
	return strings.TrimSpace(id), nil
}

// readWorkspacePermissions prefers the authoritative new metadata tree.
// Legacy snapshots retain their original executable/symlink restoration.
func (s *gitSession) readWorkspacePermissions(hash string) ([]workspacePermissionEntry, error) {
	metadata, present, err := workspaceMetadataLocation(s, hash)
	if err != nil {
		return nil, err
	}
	if present {
		payload, err := keptRead(s, func(r *recoveryReads) map[string][]byte { return r.permissions }, metadata, func() ([]byte, error) {
			output, err := s.cmd.New([]string{"git", "ls-tree", "-z", metadata, "--", "permissions.json"}).RunWithOutput()
			if err != nil {
				return nil, err
			}
			objects, err := decodeWorkspaceTree(output)
			if err != nil || len(objects) != 1 || objects[0].Path != "permissions.json" || objects[0].Kind != "blob" || objects[0].Mode != "100644" {
				return nil, fmt.Errorf("saved workspace permissions are missing or invalid")
			}
			blobs, err := s.readFileRecoveryBlobs([]string{objects[0].OID})
			return blobs[objects[0].OID], err
		})
		if err != nil {
			return nil, err
		}
		// Decoded each time: it also checks the paths against the files there now.
		return s.decodeWorkspacePermissions(payload)
	}
	object, err := s.recoveryCommit(hash)
	if err != nil {
		return nil, fmt.Errorf("read workspace permissions: %w", err)
	}
	_, message, found := strings.Cut(object, "\n\n")
	if !found {
		return nil, fmt.Errorf("saved workspace snapshot has no message")
	}
	marker := "\n" + workspacePermissionMarker
	start := strings.Index(message, marker)
	if start < 0 {
		if strings.Contains(message, "\nLazygitgo-Workspace-Permissions:") {
			return nil, fmt.Errorf("saved workspace permissions use an unsupported version")
		}
		return nil, nil
	}
	payload := message[start+len(marker):]
	metadataMarker := "\n\n" + strings.TrimSuffix(workspaceMetadataMarker, "\n")
	if end := strings.Index(payload, metadataMarker); end >= 0 {
		payload = payload[:end]
	}
	return s.decodeWorkspacePermissions([]byte(payload))
}

func (s *gitSession) decodeWorkspacePermissions(payload []byte) ([]workspacePermissionEntry, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var manifest workspacePermissionManifest
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("saved workspace permissions are invalid: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("saved workspace permissions contain trailing data")
	}
	if manifest.Version != workspacePermissionVersion {
		return nil, fmt.Errorf("saved workspace permissions use an unsupported version")
	}
	seen := make(map[string]struct{}, len(manifest.Files))
	for _, entry := range manifest.Files {
		if err := validateFileRecoveryPath(entry.Path); err != nil {
			return nil, fmt.Errorf("saved workspace permission path %q is invalid: %w", entry.Path, err)
		}
		if entry.Mode&^uint32(os.ModePerm) != 0 {
			return nil, fmt.Errorf("saved workspace permissions for %q are invalid", entry.Path)
		}
		if _, duplicate := seen[entry.Path]; duplicate {
			return nil, fmt.Errorf("saved workspace permissions contain duplicate path %q", entry.Path)
		}
		seen[entry.Path] = struct{}{}
		if _, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), entry.Path); err != nil {
			return nil, fmt.Errorf("saved workspace permission path %q is invalid: %w", entry.Path, err)
		}
	}
	return manifest.Files, nil
}

func (s *gitSession) restoreWorkspacePermissions(hash string) error {
	entries, err := s.readWorkspacePermissions(hash)
	if err != nil {
		return err
	}
	return s.forEachFile(context.Background(), len(entries), func(i int) error {
		entry := entries[i]
		filename, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), entry.Path)
		if err != nil {
			return err
		}
		info, err := s.fileService().Lstat(filename)
		if err != nil {
			return fmt.Errorf("restore permissions for %q: %w", entry.Path, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("restore permissions for %q: restored path is no longer a regular file", entry.Path)
		}
		// Setting even the same mode moves a file's change time, and Git then
		// reads it again: that would be every file of the repository.
		if info.Mode().Perm() == os.FileMode(entry.Mode) {
			return nil
		}
		if err := s.fileService().Chmod(filename, os.FileMode(entry.Mode)); err != nil {
			return fmt.Errorf("restore permissions for %q: %w", entry.Path, err)
		}
		return nil
	})
}
