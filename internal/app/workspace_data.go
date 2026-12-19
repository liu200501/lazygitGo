package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The workspace location includes the SSH profile and worktree. Keep metadata
// out of the checkout, and separate Git refs from jj revision expressions.
func (a *app) workspaceDataPath(name string) string {
	root := a.snapshot.Root
	if a.location.IsRemote() {
		root = a.location.String()
	}
	return workspaceFile(a.pathUserData, root, a.jjMode(), name)
}

func workspaceFile(dir, root string, jj bool, name string) string {
	if dir == "" || root == "" {
		return ""
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("%t\x00%s", jj, root)))
	return filepath.Join(dir, "workspaces", fmt.Sprintf("%x", key), name+".json")
}

const workspaceDataLimit = 1 << 20

func readWorkspaceData(path string, dest any) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, workspaceDataLimit+1))
	if err != nil {
		return err
	}
	if len(data) > workspaceDataLimit {
		return io.ErrShortBuffer
	}
	return json.Unmarshal(data, dest)
}

func writeWorkspaceData(path string, value any) error {
	if path == "" {
		return os.ErrInvalid
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > workspaceDataLimit {
		return io.ErrShortBuffer
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
