package app

import (
	"context"
	"errors"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"os"
	"sync"
	"time"
)

type remoteTestFileInfo struct {
	name    string
	size    int64
	mode    os.FileMode
	modTime time.Time
}

func (i remoteTestFileInfo) Name() string { return i.name }

func (i remoteTestFileInfo) Size() int64 { return i.size }

func (i remoteTestFileInfo) Mode() os.FileMode { return i.mode }

func (i remoteTestFileInfo) ModTime() time.Time { return i.modTime }

func (i remoteTestFileInfo) IsDir() bool { return i.mode.IsDir() }

func (i remoteTestFileInfo) Sys() any { return nil }

type remoteTestClient struct {
	mu             sync.Mutex
	infos          map[string]os.FileInfo
	contents       map[string][]byte
	run            func(context.Context, string, string, ...string) (sshworkspace.ExecResult, error)
	runStreaming   func(context.Context, sshworkspace.ExecOptions, string, ...string) (sshworkspace.ExecResult, error)
	runDir         string
	runName        string
	runArgs        []string
	runEnvironment map[string]string
	writeFile      func(string, []byte, os.FileMode) error
	atomicWrites   [][]byte
	readFileCalls  int
	remove         map[string]bool
	renameOld      string
	renameNew      string
	missingMethods error
}

func newRemoteTestClient() *remoteTestClient {
	return &remoteTestClient{
		infos: map[string]os.FileInfo{}, contents: map[string][]byte{}, remove: map[string]bool{},
		missingMethods: errors.New("remote test method not implemented"),
	}
}

func (c *remoteTestClient) Run(ctx context.Context, dir, name string, args ...string) (sshworkspace.ExecResult, error) {
	if c.run != nil {
		return c.run(ctx, dir, name, args...)
	}
	return sshworkspace.ExecResult{}, c.missingMethods
}

func (c *remoteTestClient) RunWithEnv(ctx context.Context, dir string, environment map[string]string, name string, args ...string) (sshworkspace.ExecResult, error) {
	c.runDir, c.runName = dir, name
	c.runArgs = append([]string(nil), args...)
	c.runEnvironment = environment
	return sshworkspace.ExecResult{}, nil
}

func (c *remoteTestClient) RunStreaming(ctx context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
	if c.runStreaming != nil {
		return c.runStreaming(ctx, options, name, args...)
	}
	return sshworkspace.ExecResult{ExitCode: 127}, c.missingMethods
}

func (c *remoteTestClient) ReadFile(name string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readFileCalls++
	content, ok := c.contents[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), content...), nil
}

func (c *remoteTestClient) ReadDir(string) ([]os.FileInfo, error) { return nil, c.missingMethods }

func (c *remoteTestClient) WriteFileAtomic(name string, data []byte, mode os.FileMode) error {
	if c.writeFile != nil {
		if err := c.writeFile(name, data, mode); err != nil {
			return err
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.atomicWrites = append(c.atomicWrites, append([]byte(nil), data...))
	c.contents[name] = append([]byte(nil), data...)
	c.infos[name] = remoteTestFileInfo{name: name, size: int64(len(data)), mode: mode, modTime: time.Unix(0, int64(len(c.atomicWrites)+10))}
	return nil
}

func (c *remoteTestClient) Remove(name string) error { c.remove[name] = true; return nil }

func (c *remoteTestClient) RemoveAll(name string) error {
	c.remove[name] = true
	return nil
}

func (c *remoteTestClient) Rename(oldName, newName string) error {
	c.renameOld, c.renameNew = oldName, newName
	return nil
}

func (c *remoteTestClient) Lstat(name string) (os.FileInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	info, ok := c.infos[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	return info, nil
}

func remoteTestRegular(name, content string, version int64) remoteTestFileInfo {
	return remoteTestFileInfo{name: name, size: int64(len(content)), mode: 0o644, modTime: time.Unix(0, version)}
}
