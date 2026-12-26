package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// signHistoryPatches makes f sign every commit with an SSH key, and returns how
// to forbid the signing of one commit, by its subject, or of none.
func signHistoryPatches(t *testing.T, f historyPatchFixture) (refuse func(subject string)) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen is not installed")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key, "-C", "signer").CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	refused, signer := filepath.ToSlash(filepath.Join(dir, "refused")), filepath.Join(dir, "signer")
	// The last argument is the file with the commit to sign.
	script := "#!/bin/sh\nfor file; do :; done\nif test -s '" + refused + "' && grep -qxf '" + refused + "' \"$file\"; then echo 'signing cancelled' >&2; exit 1; fi\nexec ssh-keygen \"$@\"\n"
	if err := os.WriteFile(signer, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"gpg.format": "ssh", "gpg.ssh.program": filepath.ToSlash(signer), "user.signingkey": filepath.ToSlash(key), "commit.gpgsign": "true",
	} {
		runGit(t, f.dir, "config", name, value)
	}
	return func(subject string) {
		t.Helper()
		if subject != "" {
			subject += "\n"
		}
		if err := os.WriteFile(refused, []byte(subject), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// requireSignedSince fails when a commit after base has no signature.
func requireSignedSince(t *testing.T, f historyPatchFixture, base string) {
	t.Helper()
	revisions := "HEAD"
	if base != "" {
		revisions = base + "..HEAD"
	}
	commits := strings.Fields(gitOutput(t, f.dir, "rev-list", revisions))
	if len(commits) == 0 {
		t.Fatal("no rewritten commits")
	}
	for _, commit := range commits {
		if object := gitOutput(t, f.dir, "cat-file", "commit", commit); signatureKind(object) != SignatureSSH {
			t.Fatalf("a rewritten commit is not signed:\n%s", object)
		}
	}
}

func driveHistoryPatchAfterRestart(t *testing.T, f historyPatchFixture, action OperationAction) error {
	t.Helper()
	session, state := historyPatchStateAfterRestart(t, f.dir)
	return session.(OperationSession).DriveOperation(context.Background(), OperationDriveOptions{Action: action, ExpectedFingerprint: state.Fingerprint})
}

func requireHistoryPatchDone(t *testing.T, f historyPatchFixture, subjects string) {
	t.Helper()
	state, err := f.session.(OperationSession).OperationState(context.Background())
	if err != nil || state.Type != OperationTypeNone {
		t.Fatalf("operation left active: %#v, %v", state, err)
	}
	if got := strings.ReplaceAll(strings.TrimSpace(gitOutput(t, f.dir, "log", "--reverse", "--format=%s")), "\n", ","); got != subjects {
		t.Fatalf("history = %q, want %q", got, subjects)
	}
}

func TestHistoryPatchSignsRewrittenCommits(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		kind     HistoryPatchKind
		to       func(historyPatchFixture) string
		subjects string
		root     bool
		status   string
	}{
		{name: "remove", kind: HistoryPatchRemove, subjects: "base,source,later"},
		{name: "move to index", kind: HistoryPatchMoveIndex, subjects: "base,source,later", status: "M  a.txt"},
		{name: "move to older", kind: HistoryPatchMoveCommit, to: func(f historyPatchFixture) string { return f.base }, subjects: "base,source,later", root: true},
		{name: "move to newer", kind: HistoryPatchMoveCommit, to: func(f historyPatchFixture) string { return f.head }, subjects: "base,source,later"},
		{name: "new before", kind: HistoryPatchNewBefore, subjects: "base,extracted,source,later"},
		{name: "new after", kind: HistoryPatchNewAfter, subjects: "base,source,extracted,later"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := newHistoryPatchFixture(t)
			signHistoryPatches(t, f)
			request := f.request(test.kind)
			if test.to != nil {
				request.DestinationSHA = test.to(f)
			}
			if test.kind == HistoryPatchNewBefore || test.kind == HistoryPatchNewAfter {
				request.Summary = "extracted"
			}
			f.apply(t, request)
			requireHistoryPatchDone(t, f, test.subjects)
			base := f.base
			if test.root {
				base = ""
			}
			requireSignedSince(t, f, base)
			if got := strings.TrimSpace(gitOutput(t, f.dir, "status", "--porcelain")); got != test.status {
				t.Fatalf("status = %q, want %q", got, test.status)
			}
		})
	}
}

func TestHistoryPatchContinuesAfterSigningFails(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, refused string
		newer         bool
	}{
		{name: "amended source", refused: "source"},
		{name: "replayed commit", refused: "later"},
		{name: "destination", refused: "later", newer: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := newHistoryPatchFixture(t)
			refuse := signHistoryPatches(t, f)
			refuse(test.refused)
			request := f.request(HistoryPatchRemove)
			if test.newer {
				request.Kind, request.DestinationSHA = HistoryPatchMoveCommit, f.head
			}
			err := f.session.(HistoryPatchSession).ApplyHistoryPatch(context.Background(), request)
			if err == nil || !strings.Contains(err.Error(), "signing cancelled") {
				t.Fatalf("a refused signature = %v", err)
			}
			// Refused again: it stays where it is, and can still be continued.
			if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); err == nil || !strings.Contains(err.Error(), "signing cancelled") {
				t.Fatalf("a signature refused twice = %v", err)
			}
			refuse("")
			if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); err != nil {
				t.Fatal(err)
			}
			requireHistoryPatchDone(t, f, "base,source,later")
			requireSignedSince(t, f, f.base)
			if got := gitOutput(t, f.dir, "show", "HEAD^:a.txt"); strings.Contains(got, "SELECTED") {
				t.Fatalf("the source kept the patch: %q", got)
			}
			if got := gitOutput(t, f.dir, "show", "HEAD:a.txt"); strings.Contains(got, "SELECTED") != test.newer {
				t.Fatalf("the newest commit holds %q", got)
			}
			if got := gitOutput(t, f.dir, "show", "HEAD:later.txt"); got != "later\n" {
				t.Fatalf("the replayed commit holds %q", got)
			}
			if got := gitOutput(t, f.dir, "status", "--porcelain"); got != "" {
				t.Fatalf("files were left changed: %q", got)
			}
		})
	}
}

func TestHistoryPatchSigningFailureKeepsNewWorkAndCanBeAborted(t *testing.T) {
	t.Parallel()
	f := newHistoryPatchFixture(t)
	refuse := signHistoryPatches(t, f)
	refuse("later")
	if err := f.session.(HistoryPatchSession).ApplyHistoryPatch(context.Background(), f.request(HistoryPatchRemove)); err == nil {
		t.Fatal("the refused signature was not reported")
	}
	refuse("")
	for _, staged := range []bool{false, true} {
		writePatchImportFile(t, f.dir, "b.txt", []byte("my own work\n"))
		if staged {
			runGit(t, f.dir, "add", "b.txt")
		}
		if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); !errors.Is(err, ErrOperationChanged) {
			t.Fatalf("continue over new work (staged %v) = %v", staged, err)
		}
		if got, err := os.ReadFile(filepath.Join(f.dir, "b.txt")); err != nil || string(got) != "my own work\n" {
			t.Fatalf("new work was lost: %q, %v", got, err)
		}
	}
	if err := driveHistoryPatchAfterRestart(t, f, OperationActionAbort); err != nil {
		t.Fatal(err)
	}
	requireHistoryPatchDone(t, f, "base,source,later")
	if got := strings.TrimSpace(gitOutput(t, f.dir, "rev-parse", "HEAD")); got != f.head {
		t.Fatalf("abort left HEAD at %s, want %s", got, f.head)
	}
}

// Git commits a resolved conflict, and a merge, in other ways than a pick.
func TestHistoryPatchContinuesConflictsAndMergesAfterSigningFails(t *testing.T) {
	t.Parallel()
	t.Run("resolved conflict", func(t *testing.T) {
		t.Parallel()
		f := historyPatchReplayConflictFixture(t)
		refuse := signHistoryPatches(t, f)
		if err := f.session.(HistoryPatchSession).ApplyHistoryPatch(context.Background(), f.request(HistoryPatchRemove)); err == nil {
			t.Fatal("the replay had no conflict")
		}
		writePatchImportFile(t, f.dir, "a.txt", []byte("one\nRESOLVED\nthree\nfour\n"))
		runGit(t, f.dir, "add", "a.txt")
		refuse("later")
		if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); err == nil {
			t.Fatal("the refused signature was not reported")
		}
		refuse("")
		if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); err != nil {
			t.Fatal(err)
		}
		requireHistoryPatchDone(t, f, "base,source,later")
		requireSignedSince(t, f, f.base)
		if got := gitOutput(t, f.dir, "show", "HEAD:a.txt"); got != "one\nRESOLVED\nthree\nfour\n" {
			t.Fatalf("the resolution was lost: %q", got)
		}
	})
	t.Run("merge", func(t *testing.T) {
		t.Parallel()
		f := newHistoryPatchFixture(t)
		runGit(t, f.dir, "checkout", "-q", "-b", "side", f.source)
		writePatchImportFile(t, f.dir, "side.txt", []byte("side\n"))
		runGit(t, f.dir, "add", "side.txt")
		runGit(t, f.dir, "commit", "-m", "side")
		runGit(t, f.dir, "checkout", "-q", "main")
		runGit(t, f.dir, "merge", "--no-ff", "side", "-m", "joined")
		f.head = strings.TrimSpace(gitOutput(t, f.dir, "rev-parse", "HEAD"))
		refuse := signHistoryPatches(t, f)
		refuse("joined")
		if err := f.session.(HistoryPatchSession).ApplyHistoryPatch(context.Background(), f.request(HistoryPatchRemove)); err == nil {
			t.Fatal("the refused signature was not reported")
		}
		refuse("")
		if err := driveHistoryPatchAfterRestart(t, f, OperationActionContinue); err != nil {
			t.Fatal(err)
		}
		requireSignedSince(t, f, f.base)
		if got := strings.Fields(gitOutput(t, f.dir, "log", "-1", "--format=%P")); len(got) != 2 {
			t.Fatalf("the merge has parents %v", got)
		}
		if got := gitOutput(t, f.dir, "show", "HEAD:side.txt"); got != "side\n" {
			t.Fatalf("the merge lost its side: %q", got)
		}
	})
}
