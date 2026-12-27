package repository

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func cleanList(t *testing.T, session FullSession, ignored bool) []string {
	t.Helper()
	paths, err := session.CleanPreview(context.Background(), ignored)
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// essentialWorkspace has a change of every kind the Changes page discards.
func essentialWorkspace(t *testing.T) (string, FullSession) {
	t.Helper()
	previous := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(previous) })
	dir, session := recoveryRepository(t)
	SetSafetyLevel(SafetyEssential)
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"partly.txt", "gone.txt", "old.txt", "crlf.txt", "mode.sh"} {
		write(name, "base of "+name+"\nsecond\nthird\n")
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-qm", "files")
	write("partly.txt", "staged\n")
	write("staged-new.txt", "in the index\n")
	runGit(t, dir, "add", "partly.txt", "staged-new.txt")
	write("partly.txt", "staged\nand not\n")
	write("staged-new.txt", "in the index\nand more\n")
	runGit(t, dir, "mv", "old.txt", "new name.txt")
	write("crlf.txt", "a\r\nb\r\nno end")
	write("dir/中文 [1].txt", "untracked\n")
	write("dir/quote\"d.txt", "quoted\n")
	write("intent.txt", "not staged yet\n")
	runGit(t, dir, "add", "-N", "intent.txt")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("partly.txt", filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "mode.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir, session
}

func statusOf(t *testing.T, dir string) string {
	t.Helper()
	return fullDigest(t, dir) + gitOutput(t, dir, "status", "--porcelain", "-uall")
}

// The default journal level gives back everything a discard or a clean took,
// byte for byte, staged versions included.
func TestEssentialJournalUndoesWholeFileDiscards(t *testing.T) {
	ctx := context.Background()
	for name, act := range map[string]func(t *testing.T, s FullSession) error{
		"every file":     func(t *testing.T, s FullSession) error { return s.DiscardFiles(ctx, snapshotFiles(t, s)) },
		"unstaged parts": func(t *testing.T, s FullSession) error { return s.DiscardUnstaged(ctx, snapshotFiles(t, s)) },
		"one file": func(t *testing.T, s FullSession) error {
			return s.Discard(ctx, fileByPath(t, snapshotFiles(t, s), "partly.txt"))
		},
		"a rename": func(t *testing.T, s FullSession) error {
			return s.Discard(ctx, fileByPath(t, snapshotFiles(t, s), "new name.txt"))
		},
		"restore": func(t *testing.T, s FullSession) error { return s.RestoreUnstaged(ctx) },
		"clean":   func(t *testing.T, s FullSession) error { return s.CleanWorktree(ctx, false, cleanList(t, s, false)) },
	} {
		t.Run(name, func(t *testing.T) {
			dir, session := essentialWorkspace(t)
			before := statusOf(t, dir)
			if err := act(t, session); err != nil {
				t.Fatal(err)
			}
			if statusOf(t, dir) == before {
				t.Fatal("nothing was discarded")
			}
			undoLatest(t, session)
			if after := statusOf(t, dir); after != before {
				t.Fatalf("undo did not bring everything back\nbefore:\n%s\nafter:\n%s", before, after)
			}
			if points, err := session.WorkSnapshots(ctx); err != nil || len(points) != 0 {
				t.Fatalf("the essential level took recovery points of the workspace: %v, %v", points, err)
			}
		})
	}
}

// Discarding from the unstaged list leaves what is staged alone.
func TestDiscardUnstagedKeepsTheStagedVersion(t *testing.T) {
	for _, level := range []SafetyLevel{SafetyOff, SafetyEssential, SafetyFull} {
		dir, session := essentialWorkspace(t)
		SetSafetyLevel(level)
		index := gitOutput(t, dir, "ls-files", "--stage", "partly.txt", "staged-new.txt")
		files := snapshotFiles(t, session)
		if err := session.DiscardUnstaged(context.Background(), []File{fileByPath(t, files, "partly.txt"), fileByPath(t, files, "staged-new.txt")}); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{"partly.txt": "staged\n", "staged-new.txt": "in the index\n"} {
			if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
				t.Errorf("level %d: %s is %q, want the staged %q", level, name, got, want)
			}
		}
		if now := gitOutput(t, dir, "ls-files", "--stage", "partly.txt", "staged-new.txt"); now != index {
			t.Errorf("level %d: the index changed:\n%s\n%s", level, index, now)
		}
	}
}

func TestUndoOfACopiedDiscardKeepsNewerWork(t *testing.T) {
	dir, session := essentialWorkspace(t)
	ctx := context.Background()
	if err := session.Discard(ctx, fileByPath(t, snapshotFiles(t, session), "crlf.txt")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "crlf.txt")
	if err := os.WriteFile(path, []byte("newer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	record := onlyOperation(t, session)
	if err := session.UndoOperation(ctx, record.ID); err == nil {
		t.Fatal("undo wrote over newer work")
	}
	if got, _ := os.ReadFile(path); string(got) != "newer\n" {
		t.Fatalf("a refused undo changed the file: %q", got)
	}
	// It can still be looked at and taken back by itself, and the newer text
	// that goes for it is kept in turn.
	previews := session.(OperationPreviewSession)
	preview, err := previews.OperationPreview(ctx, record.ID, OperationBefore, nil)
	if err != nil || len(preview.Files) != 1 || preview.Files[0].Path != "crlf.txt" {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	if text, err := previews.OperationFileText(ctx, record.ID, OperationBefore, preview.Files[0]); err != nil || text.Then != "a\r\nb\r\nno end" || text.Now != "newer\n" {
		t.Fatalf("preview text: %+v, %v", text, err)
	}
	if err := previews.TakeBackOperationFiles(ctx, record.ID, OperationBefore, []string{"crlf.txt"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "a\r\nb\r\nno end" {
		t.Fatalf("taken back: %q", got)
	}
	undoLatest(t, session)
	if got, _ := os.ReadFile(path); string(got) != "newer\n" {
		t.Fatalf("undoing the take-back gave %q", got)
	}
}

// Only what the question listed is removed.
func TestCleanLeavesFilesMadeAfterItsList(t *testing.T) {
	for _, level := range []SafetyLevel{SafetyOff, SafetyEssential, SafetyFull} {
		dir, session := essentialWorkspace(t)
		SetSafetyLevel(level)
		paths := cleanList(t, session, false)
		if !slices.Contains(paths, "dir/") {
			t.Fatalf("the list is %q", paths)
		}
		late := filepath.Join(dir, "late.txt")
		if err := os.WriteFile(late, []byte("just written\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := session.CleanWorktree(context.Background(), false, paths); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(late); err != nil {
			t.Errorf("level %d: a file that was not listed was removed: %v", level, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "dir")); !os.IsNotExist(err) {
			t.Errorf("level %d: a listed folder is still there: %v", level, err)
		}
	}
}

func TestCleanPreviewNamesFilesAsTheyAre(t *testing.T) {
	dir, session := recoveryRepository(t)
	want := []string{"quote\"d.txt", "中文 名.txt"}
	for _, name := range want {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := cleanList(t, session, false)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if err := session.CleanWorktree(context.Background(), false, got); err != nil {
		t.Fatal(err)
	}
	if left := cleanList(t, session, false); len(left) != 0 {
		t.Fatalf("left %q", left)
	}
}

func TestFileStampsTellAWriteApart(t *testing.T) {
	dir, session := essentialWorkspace(t)
	files := snapshotFiles(t, session)
	before, err := session.StampFiles(context.Background(), files)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "partly.txt")
	info, _ := os.Stat(path)
	content, _ := os.ReadFile(path)
	content[0] = 'S'
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Time{}, info.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	now, err := session.StampFiles(context.Background(), files)
	if err != nil {
		t.Fatal(err)
	}
	if changed := before.Changed(now); !slices.Equal(changed, []string{"partly.txt"}) {
		t.Fatalf("changed: %q", changed)
	}
}

// Copies go with their entry: when it is deleted, cleared, or a week old.
func TestDiscardCopiesAreLetGoWithTheirEntry(t *testing.T) {
	ctx := context.Background()
	pins := func(dir string) string {
		return strings.TrimSpace(gitOutput(t, dir, "for-each-ref", "--format=%(refname)", journalRefPrefix))
	}
	discard := func() (string, FullSession) {
		dir, session := essentialWorkspace(t)
		if err := session.Discard(ctx, fileByPath(t, snapshotFiles(t, session), "crlf.txt")); err != nil {
			t.Fatal(err)
		}
		if pins(dir) == "" {
			t.Fatal("the copy is not pinned")
		}
		return dir, session
	}
	dir, session := discard()
	if err := session.DeleteOperation(ctx, onlyOperation(t, session).ID); err != nil {
		t.Fatal(err)
	}
	if left := pins(dir); left != "" {
		t.Errorf("deleting left %s", left)
	}
	dir, _ = discard()
	ClearSafetyJournal(filepath.Join(dir, ".git"))
	if left := pins(dir); left != "" {
		t.Errorf("clearing left %s", left)
	}
	dir, session = discard()
	git := session.(*gitSession)
	record := onlyOperation(t, session)
	record.CreatedAt -= int64(8 * 24 * time.Hour / time.Second)
	name, _ := git.operationPath(record.ID)
	if err := git.writeOperationRecord(name, record); err != nil {
		t.Fatal(err)
	}
	git.pruneSmallOperations(ctx)
	if left := pins(dir); left != "" {
		t.Errorf("a week later it left %s", left)
	}
}
