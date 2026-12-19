package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each patch, applied to a clone of HEAD, gives what that side holds, whatever
// the repository says about how diffs are written.
func TestChangesPatchAppliesOnEachSide(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	for name, content := range map[string]string{"a.txt": "one\ntwo\nthree\n", "b.txt": "b\n", "old.txt": "renamed\nas it\nis\n", "gone.txt": "gone\n"} {
		writePatchImportFile(t, dir, name, []byte(content))
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")
	for _, setting := range [][2]string{{"diff.noprefix", "true"}, {"diff.mnemonicPrefix", "true"}, {"diff.context", "0"}} {
		runGit(t, dir, "config", setting[0], setting[1])
	}

	writePatchImportFile(t, dir, "a.txt", []byte("ONE\ntwo\nthree\n"))
	runGit(t, dir, "mv", "old.txt", "new.txt")
	runGit(t, dir, "rm", "-q", "gone.txt")
	runGit(t, dir, "add", "a.txt")
	writePatchImportFile(t, dir, "a.txt", []byte("ONE\ntwo\nTHREE\n"))
	writePatchImportFile(t, dir, "b.txt", []byte("B\n"))
	writePatchImportFile(t, dir, "fresh.bin", []byte{0, 1, 2, 0})

	session := workingTreePatchSession(t, dir)
	indexBefore := gitOutput(t, dir, "ls-files", "--stage")
	patchOf := func(side ChangesSide, only ...File) string {
		var patch strings.Builder
		if err := session.ChangesPatch(context.Background(), side, &patch, only...); err != nil {
			t.Fatal(err)
		}
		return patch.String()
	}

	apply := func(t *testing.T, patches ...string) string {
		clone := t.TempDir()
		runGit(t, clone, "clone", "-q", dir, ".")
		for _, patch := range patches {
			file := filepath.Join(t.TempDir(), "changes.patch")
			if err := os.WriteFile(file, []byte(patch), 0o600); err != nil {
				t.Fatal(err)
			}
			runGit(t, clone, "apply", "--index", file)
		}
		return gitOutput(t, clone, "ls-files", "--stage")
	}
	staged := patchOf(StagedSide)
	if got, want := apply(t, staged), indexBefore; got != want {
		t.Errorf("staged patch gives\n%swant\n%s\n%s", got, want, staged)
	}
	unstaged, both := patchOf(UnstagedSide), patchOf(BothSides)
	if one := patchOf(UnstagedSide, File{Path: "fresh.bin"}); !strings.Contains(one, "fresh.bin") || strings.Contains(one, "b.txt") {
		t.Errorf("one untracked file's patch:\n%s", one)
	}
	if one := patchOf(StagedSide, File{Path: "new.txt", PreviousPath: "old.txt"}); !strings.Contains(one, "rename from old.txt") || strings.Contains(one, "a.txt") {
		t.Errorf("one renamed file's patch:\n%s", one)
	}
	if after := gitOutput(t, dir, "ls-files", "--stage"); after != indexBefore {
		t.Errorf("downloading changed the index:\n%swas\n%s", after, indexBefore)
	}
	// The unstaged changes go on top of the staged ones, and give the same as
	// the patch of both at once.
	if got, want := apply(t, staged, unstaged), apply(t, both); got != want {
		t.Errorf("staged then unstaged gives\n%sboth gives\n%s", got, want)
	}
	clone := t.TempDir()
	runGit(t, clone, "clone", "-q", dir, ".")
	file := filepath.Join(t.TempDir(), "both.patch")
	if err := os.WriteFile(file, []byte(both), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, clone, "apply", file)
	for name, want := range map[string]string{"a.txt": "ONE\ntwo\nTHREE\n", "b.txt": "B\n", "new.txt": "renamed\nas it\nis\n", "fresh.bin": "\x00\x01\x02\x00"} {
		got, err := os.ReadFile(filepath.Join(clone, name))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"old.txt", "gone.txt"} {
		if _, err := os.Stat(filepath.Join(clone, name)); err == nil {
			t.Errorf("%s is still there", name)
		}
	}
}

// The comparison's patch turns one ref into the other, binary files and
// renames included, whatever the settings write diffs like.
func TestWriteComparePatchApplies(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	writePatchImportFile(t, dir, "a.txt", []byte("one\ntwo\n"))
	writePatchImportFile(t, dir, "old.bin", []byte{0, 1, 2, 3})
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "switch", "-q", "-c", "side")
	writePatchImportFile(t, dir, "a.txt", []byte("one\nTWO\n"))
	writePatchImportFile(t, dir, "new.bin", []byte{0, 9, 9, 0})
	runGit(t, dir, "mv", "old.bin", "moved.bin")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "side")
	for _, setting := range [][2]string{{"diff.noprefix", "true"}, {"diff.renameLimit", "1"}, {"diff.context", "0"}} {
		runGit(t, dir, "config", setting[0], setting[1])
	}

	session := workingTreePatchSession(t, dir)
	var patch strings.Builder
	if err := session.WriteComparePatch(context.Background(), "main", "side", &patch); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "compare.patch")
	if err := os.WriteFile(file, []byte(patch.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "switch", "-q", "main")
	runGit(t, dir, "apply", "--index", file)
	if got, want := gitOutput(t, dir, "write-tree"), gitOutput(t, dir, "rev-parse", "side^{tree}"); got != want {
		t.Errorf("applied tree %s, want %s\n%s", got, want, patch.String())
	}
}
