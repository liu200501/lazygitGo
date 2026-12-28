package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A pull saves the staging before it runs only when there is some to keep:
// saving it reads every file of the repository.
func TestPullSavesTheStagingOnlyWhenThereIsSome(t *testing.T) {
	for _, staged := range []bool{false, true} {
		name := "nothing staged"
		if staged {
			name = "staged and edited again"
		}
		t.Run(name, func(t *testing.T) {
			dir, session, _, remoteTip := newDivergedPullSession(t)
			runGit(t, dir, "config", "pull.rebase", "true")
			runGit(t, dir, "config", "rebase.autoStash", "true")
			base := filepath.Join(dir, "base.txt")
			write := func(text string) {
				t.Helper()
				if err := os.WriteFile(base, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if staged {
				write("staged\n")
				runGit(t, dir, "add", "base.txt")
			}
			write("edited\n")

			trace := filepath.Join(t.TempDir(), "trace")
			t.Setenv("GIT_TRACE2_EVENT", trace)
			err := session.Pull(context.Background())
			t.Setenv("GIT_TRACE2_EVENT", "")
			if err != nil {
				t.Fatal(err)
			}
			commands, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			if saved := strings.Contains(string(commands), `"git","stash","create"]`); saved != staged {
				t.Errorf("git stash create ran = %v, want %v", saved, staged)
			}

			runGit(t, dir, "merge-base", "--is-ancestor", remoteTip, "HEAD")
			if text, err := os.ReadFile(base); err != nil || string(text) != "edited\n" {
				t.Errorf("the file holds %q, %v", text, err)
			}
			want := "base\n"
			if staged {
				want = "staged\n"
			}
			if got := gitOutput(t, dir, "show", ":base.txt"); got != want {
				t.Errorf("the index holds %q, want %q", got, want)
			}
		})
	}
}
