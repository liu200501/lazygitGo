package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestLineHistoryOnALargeRepository checks, on a big checkout, that the line
// history of a range of lines names every commit Git's own line log does, in
// the same order across pages, that the commits that wrote the lines now are
// among them, and that a part of a range finds no commit its range does not;
// and it times it. It does nothing unless LAZYGITGO_BENCH_REPO names a
// checkout whose working tree is clean at the files it reads:
//
//	LAZYGITGO_BENCH_REPO=~/work/linux go test ./internal/repository -run TestLineHistoryOnALargeRepository -v -count=1 -timeout 120m
//
// LAZYGITGO_LINE_FILES lists the files to read, separated by commas.
func TestLineHistoryOnALargeRepository(t *testing.T) {
	repo := os.Getenv("LAZYGITGO_BENCH_REPO")
	if repo == "" {
		t.Skip("set LAZYGITGO_BENCH_REPO to read the line history of a large repository")
	}
	files := []string{"kernel/sched/core.c", "mm/memory.c", "Makefile", "fs/ext4/inode.c", "include/linux/sched.h", "drivers/net/ethernet/intel/e1000e/netdev.c", "fs/namei.c"}
	if v := os.Getenv("LAZYGITGO_LINE_FILES"); v != "" {
		files = strings.Split(v, ",")
	}
	ctx := context.Background()
	opened, err := Opener{}.Open(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(LineHistoryPagedSession)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(out)
	}
	// ours reads every page of the history of the lines.
	ours := func(file string, first, last int) (hashes []string, pages int, firstPage, total time.Duration, patchless []string) {
		start := time.Now()
		for skip := 0; ; {
			t0 := time.Now()
			changes, err := session.LineHistoryFrom(ctx, file, first, last, "", skip, false, nil)
			if err != nil {
				t.Fatalf("%s:%d-%d skip %d: %v", file, first, last, skip, err)
			}
			if pages == 0 {
				firstPage = time.Since(t0)
			}
			pages++
			for _, c := range changes {
				hashes = append(hashes, c.Commit.Hash)
				// A merge that changed the lines against no parent's, as by
				// settling a conflict, has no diff for them to show.
				if strings.TrimSpace(c.Patch) == "" && len(strings.Fields(git("show", "-s", "--format=%P", c.Commit.Hash))) < 2 {
					patchless = append(patchless, c.Commit.Hash[:12]+" "+c.Commit.Subject)
				}
			}
			if len(changes) < LineHistoryLimit {
				break
			}
			skip += len(changes)
		}
		return hashes, pages, firstPage, time.Since(start), patchless
	}
	// reference is Git's own line log, read whole in one go.
	reference := func(file string, first, last int) []string {
		args := append(slices.Clone(lineHistoryConfig), "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature")
		args = append(args, lineHistoryRenames...)
		args = append(args, "--format=%x01%H", fmt.Sprintf("-L%d,%d:%s", first, last, file), "HEAD", "--")
		var hashes []string
		for _, line := range strings.Split(git(args...), "\n") {
			if strings.HasPrefix(line, "\x01") {
				hashes = append(hashes, line[1:])
			}
		}
		return hashes
	}
	// writers are the commits that wrote the lines as they are now.
	writers := func(file string, first, last int) map[string]bool {
		set := map[string]bool{}
		for _, line := range strings.Split(git("blame", "--porcelain", fmt.Sprintf("-L%d,%d", first, last), "HEAD", "--", file), "\n") {
			if f := strings.Fields(line); len(f) >= 3 && len(f[0]) == 40 && !strings.ContainsAny(f[0], "/.") {
				set[f[0]] = true
			}
		}
		return set
	}

	t.Logf("%-46s %9s %8s %6s %10s %10s", "file:lines", "commits", "pages", "wrote", "first page", "all pages")
	for _, file := range files {
		n := len(strings.Split(strings.TrimSuffix(git("show", "HEAD:"+file), "\n"), "\n"))
		ranges := [][2]int{
			{1, 1},
			{n / 4, n / 4},
			{n / 3, n/3 + 19},
			{n / 2, n/2 + 99},
			{n - 9, n},
			{2*n/3 - 40, 2*n/3 + 40},
		}
		for _, r := range ranges {
			first, last := r[0], r[1]
			if first < 1 || last > n {
				continue
			}
			name := fmt.Sprintf("%s:%d-%d", file, first, last)
			got, pages, firstPage, total, patchless := ours(file, first, last)
			want := reference(file, first, last)
			wrote := writers(file, first, last)
			t.Logf("%-46s %9d %8d %6d %10s %10s", name, len(got), pages, len(wrote), firstPage.Round(time.Millisecond), total.Round(time.Millisecond))
			// Git's line log, with the writers blame names that it lacks.
			var rest []string
			for _, h := range got {
				if !slices.Contains(want, h) {
					rest = append(rest, h)
					if !wrote[h] {
						t.Errorf("%s: %s is named though neither the log nor blame has it", name, h[:12])
					}
				}
			}
			if !slices.Equal(slices.DeleteFunc(slices.Clone(got), func(h string) bool { return slices.Contains(rest, h) }), want) {
				t.Errorf("%s: %d commits, Git's own log has %d (and %d are writers it lacks); first difference at %d", name, len(got), len(want), len(rest), firstDifference(got, want))
			}
			if len(rest) > 0 {
				t.Logf("%s: %d writers Git's log lacks were added", name, len(rest))
			}
			seen := map[string]bool{}
			for _, h := range got {
				if seen[h] {
					t.Errorf("%s: %s is named twice", name, h)
				}
				seen[h] = true
			}
			var missing []string
			for h := range wrote {
				if !seen[h] {
					missing = append(missing, h[:12])
				}
			}
			if len(missing) > 0 {
				t.Errorf("%s: the commits that wrote these lines are missing: %v", name, missing)
			}
			if len(patchless) > 0 {
				// Git's own line log lists such a commit with no diff too.
				t.Logf("%s: %d commits come without a diff for the lines, as in Git's own log: %q", name, len(patchless), patchless)
			}
			// A part of the range finds nothing the range does not.
			if last > first {
				mid := first + (last-first)/2
				part, _, _, _, _ := ours(file, first, mid)
				var extra []string
				for _, h := range part {
					if !seen[h] {
						extra = append(extra, h[:12])
					}
				}
				if len(extra) > 0 {
					t.Errorf("%s: lines %d-%d name commits the whole range does not: %v", name, first, mid, extra)
				}
			}
		}
	}
}

func firstDifference(a, b []string) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}
