package repository

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// absorbRawGit runs Git with nothing of the user's configuration and gives its
// output as made.
func absorbRawGit(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exit, ok := err.(*exec.ExitError); ok {
			stderr = exit.Stderr
		}
		t.Fatalf("git %v: %v\n%s", args, err, stderr)
	}
	return string(out)
}

// randomEdit inserts, deletes and replaces a few runs of lines.
func randomEdit(r *rand.Rand, lines []string, tag string) []string {
	lines = slices.Clone(lines)
	for n := range 1 + r.IntN(3) {
		at := r.IntN(len(lines) + 1)
		removed := min(r.IntN(3), len(lines)-at)
		var added []string
		for i := range r.IntN(3) {
			// Some lines repeat, as braces and blank lines do in code.
			if r.IntN(4) == 0 {
				added = append(added, "}")
			} else {
				added = append(added, fmt.Sprintf("%s-%d-%d", tag, n, i))
			}
		}
		lines = slices.Replace(lines, at, at+removed, added...)
	}
	return lines
}

// patchID is what a commit changes, whatever its line numbers.
func patchID(t *testing.T, dir, rev string) string {
	t.Helper()
	patch := absorbRawGit(t, dir, "", "diff-tree", "-p", "-U0", "--no-ext-diff", "--no-renames", "--root", rev)
	id, _, _ := strings.Cut(absorbRawGit(t, dir, patch, "patch-id", "--stable"), " ")
	return id
}

// Random histories and staged edits, checked against what an absorb must keep:
// the index and working tree, every message and author, the patch of every
// commit that took no hunk, and an exact Undo.
func TestAbsorbKeepsItsPromisesOnRandomHistories(t *testing.T) {
	t.Parallel()
	seeds := 40
	if n, err := strconv.Atoi(os.Getenv("LAZYGITGO_ABSORB_SEEDS")); err == nil {
		seeds = n
	}
	absorbed, left := 0, 0
	for seed := range seeds {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		ctx := context.Background()
		dir := t.TempDir()
		git := func(args ...string) string { t.Helper(); return absorbRawGit(t, dir, "", args...) }
		git("init", "-q", "--initial-branch=work")
		git("config", "user.name", "Committer")
		git("config", "user.email", "committer@example.com")
		git("config", "core.autocrlf", "false")
		// Settings that change how Git prints a diff.
		git("config", "color.ui", "always")
		git("config", "diff.noprefix", "true")
		git("config", "diff.context", "0")
		git("config", "diff.interhunkcontext", "5")
		git("config", "diff.algorithm", []string{"myers", "patience", "minimal"}[seed%3])

		names := []string{"a.txt", "dir/sub dir/b é.txt", "dir/c.sh"}
		files := map[string][]string{}
		ending := map[string]string{names[0]: "\n", names[1]: "\r\n", names[2]: "\n"}
		final := map[string]bool{names[0]: true, names[1]: true, names[2]: seed%2 == 0}
		write := func(name string, lines []string) {
			t.Helper()
			text := strings.Join(lines, ending[name])
			if final[name] && len(lines) > 0 {
				text += ending[name]
			}
			full := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range names {
			for i := range 30 {
				files[name] = append(files[name], fmt.Sprintf("base-%d", i))
			}
			write(name, files[name])
		}
		git("add", "-A")
		git("commit", "-qm", "base")
		git("branch", "start")
		git("config", "branch.work.remote", ".")
		for c := range 2 + r.IntN(7) {
			for _, name := range names {
				if r.IntN(2) == 0 {
					files[name] = randomEdit(r, files[name], fmt.Sprintf("c%d", c))
					write(name, files[name])
				}
			}
			git("add", "-A")
			message := fmt.Sprintf("commit %d\n\n# a line starting with a hash\n\n  indented, ünïcode\n", c)
			git("commit", "-q", "--allow-empty", "--cleanup=verbatim", "-m", message,
				"--author=Åuthor <nobody+x@example.com>", fmt.Sprintf("--date=%d +0545", 1_600_000_000+c))
		}
		staged := map[string][]string{}
		for _, name := range names {
			staged[name] = files[name]
			if r.IntN(3) > 0 {
				staged[name] = randomEdit(r, files[name], "staged")
				write(name, staged[name])
			}
		}
		git("add", "-A")
		for _, name := range names {
			if r.IntN(3) == 0 {
				write(name, randomEdit(r, staged[name], "unstaged"))
			}
		}

		commits := func() []string {
			return strings.Fields(git("log", "--format=%H", "HEAD"))
		}
		identity := func() string {
			return git("log", "--no-color", "--format=%an%x00%ae%x00%ad%x00%B%x00", "--date=raw", "HEAD")
		}
		before := commits()
		tree, unstaged, who := git("write-tree"), git("diff", "--binary", "--no-color"), identity()
		var ids []string
		for _, hash := range before {
			ids = append(ids, patchID(t, dir, hash))
		}

		session := absorbSession(t, dir)
		plan, err := session.(AbsorbSession).PlanAbsorb(ctx, true)
		if err == ErrNothingStaged || err == ErrNothingToAbsorbInto {
			continue
		}
		if err != nil {
			t.Fatalf("seed %d: plan: %v", seed, err)
		}
		targets := make([]int, len(plan.Hunks))
		took := map[int]bool{}
		count := 0
		for i, hunk := range plan.Hunks {
			targets[i] = hunk.Target
			// Now and then a hunk goes into a newer commit, or stays.
			if hunk.Target >= 0 && r.IntN(5) == 0 {
				targets[i] = r.IntN(hunk.Target+1) - r.IntN(2)
				targets[i] = max(targets[i], -1)
			}
			if targets[i] >= 0 {
				took[targets[i]] = true
				count++
			}
		}
		if count == 0 {
			continue
		}
		if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err != nil {
			t.Fatalf("seed %d: absorb: %v", seed, err)
		}
		absorbed, left = absorbed+count, left+len(targets)-count

		after := commits()
		if len(after) != len(before) {
			t.Fatalf("seed %d: %d commits became %d", seed, len(before), len(after))
		}
		if got := git("write-tree"); got != tree {
			t.Errorf("seed %d: the index changed", seed)
		}
		if got := git("diff", "--binary", "--no-color"); got != unstaged {
			t.Errorf("seed %d: the unstaged changes changed", seed)
		}
		if got := identity(); got != who {
			t.Errorf("seed %d: messages or authors changed:\n%q\n%q", seed, got, who)
		}
		if count == len(targets) && git("rev-parse", "HEAD^{tree}") != tree {
			t.Errorf("seed %d: everything was absorbed, yet HEAD is not what was staged", seed)
		}
		for i := range after {
			if !took[i] && patchID(t, dir, after[i]) != ids[i] {
				t.Errorf("seed %d: commit %d took no hunk but changes something else:\n%s", seed, i,
					git("diff-tree", "-p", "-U0", before[i], after[i]))
			}
		}
		git("fsck", "--no-dangling", "--no-progress")
		if err := session.(HistorySession).Undo(ctx); err != nil {
			t.Fatalf("seed %d: undo: %v", seed, err)
		}
		if got := commits(); !slices.Equal(got, before) || git("write-tree") != tree || git("diff", "--binary", "--no-color") != unstaged {
			t.Errorf("seed %d: undo did not give everything back", seed)
		}
		if t.Failed() {
			return
		}
	}
	t.Logf("%d hunks absorbed, %d left staged", absorbed, left)
	if absorbed < seeds {
		t.Errorf("only %d hunks were absorbed: the histories test too little", absorbed)
	}
}
