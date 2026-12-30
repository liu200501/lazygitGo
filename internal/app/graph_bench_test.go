package app

import (
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Read two pages through the app, then verify each row against one native
// walk and follow every painted edge across the block boundaries.
func TestGraphLargeRepositoryParentEdges(t *testing.T) {
	path := os.Getenv("LAZYGITGO_BENCH_REPO")
	if path == "" {
		t.Skip("set LAZYGITGO_BENCH_REPO to check a large history")
	}
	session, err := (repository.Opener{}).Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := session.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	session.(interface{ SetDeferCommitStats(bool) }).SetDeferCommitStats(true)
	search := requireCommitSearchSession(session)
	for _, f := range []repository.CommitFilter{
		{Branch: "HEAD", Order: repository.CommitOrderDate, Limit: 25_600},
		{Branch: "HEAD", Order: repository.CommitOrderDate, Limit: 6_400, Query: "fix"},
	} {
		args := []string{"-C", path, "log", "--no-show-signature", "--date-order", "--format=%H%x00%P%x00%s", "--max-count=" + strconv.Itoa(f.Limit*2)}
		if f.Query != "" {
			args = append(args, "-i", "-F", "--grep="+f.Query)
		}
		out, err := exec.CommandContext(t.Context(), "git", append(args, f.Branch, "--")...).Output()
		if err != nil {
			t.Fatal(err)
		}
		var commits []repository.Commit
		for range 2 {
			page, err := search.SearchCommits(t.Context(), f)
			if err != nil {
				t.Fatal(err)
			}
			commits = append(commits, page...)
			f.Skip += f.Limit
		}
		want := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if len(out) == 0 {
			want = nil
		}
		if len(commits) != len(want) {
			t.Fatalf("query %q: %d commits, git has %d", f.Query, len(commits), len(want))
		}
		for i, c := range commits {
			fields := strings.SplitN(want[i], "\x00", 3)
			if len(fields) != 3 || fields[0] != c.Hash || !slices.Equal(strings.Fields(fields[1]), c.Parents) || fields[2] != c.Subject {
				t.Fatalf("query %q row %d: %s %v %q, git has %q", f.Query, i, c.Hash, c.Parents, c.Subject, want[i])
			}
		}
		filtered := f.Query != ""
		checkGraphParents(t, commits, layoutGraph(commits, filtered), filtered)
		t.Logf("checked %d rows for query %q", len(commits), f.Query)
	}
}

// BenchmarkLargeRepositoryGraph reads the same history once for both cases.
// Git and commit parsing are outside the timed loops.
//
//	LAZYGITGO_BENCH_REPO=/path/to/linux go test ./internal/app -run '^$' -bench LargeRepositoryGraph -benchmem
func BenchmarkLargeRepositoryGraph(b *testing.B) {
	path := os.Getenv("LAZYGITGO_BENCH_REPO")
	if path == "" {
		b.Skip("set LAZYGITGO_BENCH_REPO to benchmark a large history")
	}
	session, err := (repository.Opener{}).Open(b.Context(), path)
	if err != nil {
		b.Fatal(err)
	}
	if closer, ok := session.(interface{ Close() error }); ok {
		b.Cleanup(func() { _ = closer.Close() })
	}
	session.(interface{ SetDeferCommitStats(bool) }).SetDeferCommitStats(true)
	commits, err := requireCommitSearchSession(session).SearchCommits(b.Context(), repository.CommitFilter{
		Branch: "HEAD", Limit: 51_200, Order: repository.CommitOrderDate,
	})
	if err != nil {
		b.Fatal(err)
	}
	if len(commits) < 2*graphCheckpointRows {
		b.Skip("history too short to exercise graph checkpoints")
	}
	b.Run("Layout", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			newGraphLayout(commits)
		}
		b.ReportMetric(float64(len(commits)), "commits")
	})
	b.Run("Scroll", func(b *testing.B) {
		a := newApp(fakeOpener{})
		a.path, a.pathUserData = path, b.TempDir()
		a.state, a.workspaceTab = stateReady, sectionGraph
		a.snapshot = repository.Snapshot{Root: path, Commits: commits}
		a.session = fakeSession{snapshot: a.snapshot}
		a.selectedCommit = -1
		tester := ui.NewTester(a.view, 1280, 900)
		b.Cleanup(tester.Close)
		for range 3 {
			tester.Frame()
		}
		// Cross checkpoints and miss the row cache on successive frames.
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			a.commitList.ScrollTo((11_000+i*983)%len(commits), s.Start)
			tester.Frame()
		}
		first, last := a.commitList.Visible()
		if last <= first || len(a.visibleCommits()) != len(commits) {
			b.Fatalf("unexpected graph viewport %d..%d of %d", first, last, len(a.visibleCommits()))
		}
		b.ReportMetric(float64(len(commits)), "commits")
	})
}
