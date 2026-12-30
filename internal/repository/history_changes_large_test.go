package repository

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Search one file of a large repository against the truth read from its blobs.
// LAZYGITGO_SEARCH_REPO names the repository; nothing in it is changed.
func TestHistoryChangeSearchOnALargeRepository(t *testing.T) {
	dir := os.Getenv("LAZYGITGO_SEARCH_REPO")
	if dir == "" {
		t.Skip("set LAZYGITGO_SEARCH_REPO")
	}
	truth := &searchTruth{t: t, dir: dir, blobs: map[string]string{}, patch: map[string]string{}}
	session := absorbSession(t, dir).(HistoryChangeSession)
	search := func(query HistoryChangeQuery, pages int) (map[string]bool, int, time.Duration) {
		t.Helper()
		found, scanned, began := map[string]bool{}, 0, time.Now()
		cursor := HistoryChangeCursor{}
		for range pages {
			page, err := session.SearchHistoryChanges(context.Background(), query, cursor, nil)
			if err != nil {
				t.Fatal(err)
			}
			scanned += page.Scanned
			for _, hit := range page.Hits {
				found[hit.Commit.Hash] = true
			}
			if !page.More {
				break
			}
			cursor = page.Next
		}
		return found, scanned, time.Since(began)
	}
	for _, path := range []string{"block/blk-map.c", "block/blk-ioc.c"} {
		names := truth.names(path)
		log := strings.TrimSpace(truth.git(append([]string{"log", "--full-history", "--parents", "--format=%x01%H", "--"}, names...)...))
		t.Logf("%s was also %q", path, names[1:])
		// Every commit that could hold a change, with its true parents.
		var commits []string
		for line := range strings.Lines(log) {
			if hash, ok := strings.CutPrefix(strings.TrimSpace(line), "\x01"); ok {
				commits = append(commits, strings.Fields(hash)[0])
			}
		}
		changes := map[string][]changedBlob{}
		// The listed parents are rewritten; ask for the true ones, and for the
		// copies each merge holds, in one git each: a large history lists far
		// too many merges to start a process for every one.
		trueParents := map[string][]string{}
		for line := range strings.Lines(absorbRawGit(t, dir, strings.Join(commits, "\n")+"\n",
			"rev-list", "--no-walk=unsorted", "--parents", "--stdin")) {
			fields := strings.Fields(line)
			trueParents[fields[0]] = fields[1:]
		}
		var merges []string
		var asked strings.Builder
		for _, commit := range commits {
			if parents := trueParents[commit]; len(parents) == 2 && len(names) == 1 {
				merges = append(merges, commit)
				for _, revision := range []string{commit, parents[0], parents[1]} {
					asked.WriteString(revision + ":" + path + "\n")
				}
			}
		}
		copies := map[string][]string{}
		if len(merges) > 0 {
			blobs := strings.Split(absorbRawGit(t, dir, asked.String(), "cat-file", "--batch-check=%(objectname)"), "\n")
			for i, commit := range merges {
				copies[commit] = blobs[i*3 : i*3+3]
			}
		}
		for _, commit := range commits {
			parents := trueParents[commit]
			// Merging two copies of the file that are alike gives that copy,
			// so such a merge needs no merging to compare with.
			if len(parents) == 2 && len(names) == 1 {
				blobs := copies[commit]
				same := func(a, b string) bool {
					return strings.TrimSuffix(a, " missing") == strings.TrimSuffix(b, " missing") ||
						strings.HasSuffix(a, " missing") && strings.HasSuffix(b, " missing")
				}
				if same(blobs[1], blobs[2]) && same(blobs[0], blobs[1]) {
					continue
				}
			}
			changes[commit] = truth.changes(commit, parents, path)
		}
		for _, query := range []HistoryChangeQuery{
			{Text: "GFP_KERNEL"}, {Text: "GFP_KERNEL", Occurrences: true}, {Text: "if (!bio)"},
			{Text: "return -ENOMEM;", Occurrences: true}, {Text: "return  -ENOMEM;"},
		} {
			query.Path = path
			var want []string
			for _, commit := range commits {
				if slices.ContainsFunc(changes[commit], func(c changedBlob) bool { return truth.matches(c, query) }) {
					want = append(want, commit)
				}
			}
			found, scanned, took := search(query, 1000)
			var missing, extra []string
			for _, commit := range want {
				if !found[commit] {
					missing = append(missing, commit[:12])
				}
				delete(found, commit)
			}
			for commit := range found {
				extra = append(extra, commit[:12])
			}
			t.Logf("%s %q occurrences=%v: %d expected, %d candidates, %v", path, query.Text, query.Occurrences, len(want), scanned, took)
			if len(missing)+len(extra) > 0 {
				t.Errorf("missing %v, extra %v", missing, extra)
			}
		}
	}
	// One page of the whole history, for the time it takes.
	for _, query := range []HistoryChangeQuery{{Text: "zz_no_such_text"}, {Text: "zz_no_such_text", Occurrences: true}} {
		_, scanned, took := search(query, 1)
		t.Logf("one page of everything, occurrences=%v: %d commits in %v", query.Occurrences, scanned, took)
	}
}
