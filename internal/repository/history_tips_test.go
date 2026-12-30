package repository

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/utils"
)

// Starting from the unmerged tips must list what --all lists, in its order,
// with the same tags: old merged tags, a tag and a branch that were never
// merged, a merge, and a commit only another worktree's HEAD holds.
func TestUnmergedTipsReadTheSameHistoryAsAllRefs(t *testing.T) {
	root := t.TempDir()
	clock := 1_700_000_000
	run := func(args ...string) string { return gitIn(t, root, args...) }
	commit := func(subject string) {
		t.Helper()
		clock += 60
		date := fmt.Sprintf("%d +0000", clock)
		t.Setenv("GIT_AUTHOR_DATE", date)
		t.Setenv("GIT_COMMITTER_DATE", date)
		run("commit", "--allow-empty", "-m", subject)
	}
	run("init", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	commit("one")
	run("tag", "-a", "v1", "-m", "first")
	commit("two")
	run("tag", "v2")
	run("switch", "-c", "stale", "v1")
	commit("stale work")
	run("switch", "-c", "gone", "v1")
	commit("released on the side")
	run("tag", "-a", "v1.1", "-m", "side")
	run("switch", "-c", "topic", "v2")
	commit("topic work")
	run("switch", "main")
	commit("three")
	clock += 60
	run("merge", "--no-ff", "-m", "merge topic", "topic")
	run("branch", "-D", "gone")
	linked := filepath.Join(t.TempDir(), "linked")
	run("worktree", "add", "--detach", linked, "v2")
	gitIn(t, linked, "commit", "--allow-empty", "-m", "only in the worktree")
	hidden := strings.TrimSpace(run("commit-tree", "-m", "internal", "HEAD^{tree}"))
	run("update-ref", "refs/lazygitgo/recovery/x", hidden)

	opened, err := Opener{}.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(*gitSession)
	head := strings.TrimSpace(run("rev-parse", "HEAD"))
	if tips := s.unmergedTips(head); tips != nil {
		t.Fatalf("without a commit-graph the tips are %v, want none", tips)
	}
	run("commit-graph", "write", "--reachable")
	if !s.git.Version.IsAtLeast(2, 41, 0) {
		t.Skip("this Git reads from --all")
	}
	tips := s.unmergedTips(head)
	// HEAD, stale, v1.1 and the worktree; not v1, v2, topic or the internal ref.
	if len(tips) != 4 || slices.Contains(tips, hidden) {
		t.Fatalf("tips = %v, want 4 without %s", tips, hidden)
	}

	read := func(loader *git_commands.CommitLoader) (lines []string) {
		t.Helper()
		commits, err := loader.GetCommits(git_commands.GetCommitsOptions{
			Limit: 100, RefName: loaderRefExclusion, All: true,
			MainBranches: s.commitMainBranches, HashPool: &utils.StringPool{},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range commits {
			lines = append(lines, fmt.Sprint(c.Hash(), c.Name, c.Tags, c.Parents()))
		}
		return lines
	}
	all := s.git.Loaders.CommitLoader
	want, got := read(all), read(s.loaderFrom(all, tips))
	if len(want) != 8 || !slices.Equal(got, want) {
		t.Fatalf("from the tips:\n%s\nfrom --all:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
