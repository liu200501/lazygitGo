package app

import (
	"context"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type customPatchSession struct {
	fakeSession
	previewSession repository.Session
	previewErr     error
	patchStarted   chan<- struct{}
	patchRelease   <-chan struct{}
}

func (s customPatchSession) CommitFilePatch(_ context.Context, commit repository.Commit, file repository.CommitFile) (string, error) {
	s.calls.record("custom-canonical:" + commit.Hash + ":" + file.Path)
	if s.patchStarted != nil {
		s.patchStarted <- struct{}{}
	}
	if s.patchRelease != nil {
		<-s.patchRelease
	}
	return strings.ReplaceAll(customPatchFixture, "changed.txt", file.Path), nil
}

func (s customPatchSession) PreviewPatchRequest(_ context.Context, request repository.PatchRequest) (repository.PatchPreview, error) {
	s.calls.record("custom-preview:" + request.Text)
	if s.previewErr != nil {
		return repository.PatchPreview{}, s.previewErr
	}
	if s.previewSession != nil {
		return requireChangesSession(s.previewSession).PreviewPatchRequest(context.Background(), request)
	}
	return repository.PatchPreview{
		Path: "Custom Patch", Text: request.Text, Target: request.Target, Reverse: request.Reverse, ThreeWay: request.ThreeWay, Clean: true,
		Files: []repository.PatchFile{{Path: "changed.txt"}}, Additions: 2, Deletions: 2,
	}, nil
}

func (s customPatchSession) ApplyPatch(_ context.Context, preview repository.PatchPreview) error {
	s.calls.record(fmt.Sprintf("custom-apply:%d:%t:%t:", preview.Target, preview.Reverse, preview.ThreeWay) + preview.Text)
	return nil
}

func customPatchPreviewSession(t *testing.T) repository.Session {
	t.Helper()
	root := t.TempDir()
	runGitIn(t, root, "init", "--quiet")
	runGitIn(t, root, "config", "user.name", "lazygitGo Tests")
	runGitIn(t, root, "config", "user.email", "lazygitgo@example.com")
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitIn(t, root, "add", "one.txt", "two.txt")
	runGitIn(t, root, "commit", "--quiet", "-m", "Base")
	session, err := (repository.Opener{}).Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return session
}
