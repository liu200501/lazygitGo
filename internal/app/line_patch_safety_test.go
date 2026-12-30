package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui/editor"
)

// Staging selected lines takes them exactly as they are in the file, whatever
// the repository's apply settings and the file's name.
func TestStagingSelectedLinesKeepsThemAsTheyAre(t *testing.T) {
	for name, c := range map[string]struct{ path, config string }{
		"apply.whitespace=fix":   {"file.txt", "fix"},
		"apply.whitespace=error": {"file.txt", "error"},
		"a tab in the name":      {"a\tb.txt", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(c.path, "\t") {
				t.Skip("Windows file names cannot contain tabs")
			}
			dir := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
				if err != nil {
					t.Fatalf("git %v: %v", args, err)
				}
				return string(out)
			}
			write := func(content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, c.path), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			git("init", "-q")
			git("config", "user.email", "test@example.invalid")
			git("config", "user.name", "test")
			write("one\ntwo\nthree\n")
			git("add", "-A")
			git("commit", "-qm", "base")
			if c.config != "" {
				git("config", "apply.whitespace", c.config)
			}
			write("one\nTWO   \nthree\nfour\n")

			ctx := context.Background()
			session, err := repository.Opener{}.Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			file := repository.File{Path: c.path, Tracked: true, Unstaged: true, Status: " M"}
			diff, err := requireChangesSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
			if err != nil {
				t.Fatal(err)
			}
			// The second line of the new side is the changed "two".
			selection := editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}
			text, whole, err := partialPatchFromView(diff.Patch, diff.Patch, file, []editor.DiffLineRange{selection}, false)
			if err != nil || whole {
				t.Fatalf("patch: %v, whole %v", err, whole)
			}
			if err := previewAndApplyPatch(ctx, session, repository.PatchRequest{Text: text, Target: repository.PatchIndex}); err != nil {
				t.Fatal(err)
			}
			if got, want := git("show", ":"+c.path), "one\nTWO   \nthree\n"; got != want {
				t.Fatalf("index = %q, want %q", got, want)
			}
		})
	}
}
