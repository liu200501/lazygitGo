package repository

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"
)

// TestLargeRepoTimings times the loads a user waits for on a big repository.
// It does nothing unless LAZYGITGO_BENCH_REPO names a checkout, and it only
// reads: run it with
//
//	LAZYGITGO_BENCH_REPO=/path/to/repo go test ./internal/repository -run TestLargeRepoTimings -v -count=1
//
// LAZYGITGO_BENCH_RUNS sets how many times each step is repeated (default 5).
func TestLargeRepoTimings(t *testing.T) {
	path := os.Getenv("LAZYGITGO_BENCH_REPO")
	if path == "" {
		t.Skip("set LAZYGITGO_BENCH_REPO to time a large repository")
	}
	runs := 5
	if v, err := strconv.Atoi(os.Getenv("LAZYGITGO_BENCH_RUNS")); err == nil && v > 0 {
		runs = v
	}
	ctx := context.Background()

	var session *gitSession
	statsRun := 0
	steps := []struct {
		name string
		run  func() error
	}{
		{"open repository", func() error {
			s, err := Opener{}.Open(ctx, path)
			if err == nil {
				session = s.(*gitSession)
				// The window reads line counts after it shows the rows.
				session.SetDeferCommitStats(true)
			}
			return err
		}},
		{"full snapshot (status, branches, tags, first commits)", func() error {
			_, err := session.Snapshot(ctx)
			return err
		}},
		{"first 300 commits, all refs", func() error {
			_, err := session.RecentCommits(ctx, 300, 0)
			return err
		}},
		{"next 300 commits (scroll)", func() error {
			_, err := session.RecentCommits(ctx, 300, 300)
			return err
		}},
		{"commits at depth 5000", func() error {
			_, err := session.RecentCommits(ctx, 300, 5000)
			return err
		}},
		{"line counts of 300 more commits (shown after the rows)", func() error {
			commits, err := session.RecentCommits(ctx, 300, 20000+statsRun*300)
			statsRun++
			if err != nil {
				return err
			}
			_, err = session.CommitLineStats(ctx, commits)
			return err
		}},
		{"files of the newest commit, then the diff of its first file", func() error {
			commits, err := session.RecentCommits(ctx, 1, 0)
			if err != nil || len(commits) == 0 {
				return err
			}
			files, err := session.CommitFiles(ctx, commits[0])
			if err != nil || len(files) == 0 {
				return err
			}
			_, err = session.CommitFileDiff(ctx, commits[0], files[0], DiffOptions{})
			return err
		}},
		{"first 300 commits in graph order (opening the Graph)", func() error {
			session.SetTopologicalHistory(true)
			defer session.SetTopologicalHistory(false)
			_, err := session.RecentCommits(ctx, 300, 0)
			return err
		}},
		{"search commits by message", func() error {
			_, err := session.SearchCommits(ctx, CommitFilter{Query: "fix", Limit: 300})
			return err
		}},
		{"file history of Makefile, first 300 (opening the drawer)", func() error {
			_, err := session.FileCommits(WithoutRenameFollow(ctx), "Makefile", 300, 0)
			return err
		}},
		{"file history of Makefile, first 300, following renames", func() error {
			_, err := session.FileCommits(ctx, "Makefile", 300, 0)
			return err
		}},
		{"tips of every branch", func() error {
			_, err := session.BranchTips(ctx)
			return err
		}},
	}

	defer func() {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		fmt.Printf("\nGo heap in use at the end: %d MiB (the git processes are separate)\n", mem.HeapInuse>>20)
	}()
	fmt.Printf("\n%-55s %9s %9s %9s\n", "step", "first", "median", "worst")
	for _, step := range steps {
		var times []time.Duration
		for i := 0; i < runs; i++ {
			start := time.Now()
			if err := step.run(); err != nil {
				t.Fatalf("%s: %v", step.name, err)
			}
			times = append(times, time.Since(start))
		}
		sorted := append([]time.Duration(nil), times...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		fmt.Printf("%-55s %9s %9s %9s\n", step.name,
			times[0].Round(time.Millisecond), sorted[len(sorted)/2].Round(time.Millisecond), sorted[len(sorted)-1].Round(time.Millisecond))
	}
}
