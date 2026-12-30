package repository

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func jjRemoteHeads(t *testing.T, s *gitSession) string {
	t.Helper()
	heads, err := s.gitText("ls-remote", "--heads", "origin")
	if err != nil {
		t.Fatal(err)
	}
	return heads
}

func jjCommitNamed(t *testing.T, snap Snapshot, subject string) Commit {
	t.Helper()
	i := slices.IndexFunc(snap.Commits, func(c Commit) bool { return c.Subject == subject })
	if i < 0 {
		t.Fatalf("no commit %q in %+v", subject, snap.Commits)
	}
	return snap.Commits[i]
}

func TestJJPushDeletion(t *testing.T) {
	dir, remote := newJJRepository(t), t.TempDir()
	runGit(t, remote, "init", "--bare")
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	runJJ(t, dir, "git", "push", "--remote", "origin", "-b", "main")
	runJJ(t, dir, "commit", "-m", "topic")
	runJJ(t, dir, "bookmark", "create", "review", "-r", "@-")
	runJJ(t, dir, "git", "push", "--remote", "origin", "-b", "review")
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	snap := jjTestView(t, s)
	if _, err := s.PreviewJJPushDeletion(snap.ReadContext(ctx), "origin", "review"); err == nil {
		t.Fatal("offered to delete a bookmark that is still here")
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJBookmarkDelete, Name: "review"})
	p, err := s.PreviewJJPushDeletion(snap.ReadContext(ctx), "origin", "review")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Deletes || len(p.Removed) != 1 || p.Removed[0].Subject != "topic" || len(p.Added) != 0 {
		t.Fatalf("deletion preview: %+v", p)
	}
	if !strings.Contains(jjRemoteHeads(t, s), "refs/heads/review") {
		t.Fatal("the preview deleted the remote bookmark")
	}
	if err := s.PushJJBookmark(ctx, p); err != nil {
		t.Fatal(err)
	}
	if heads := jjRemoteHeads(t, s); strings.Contains(heads, "review") || !strings.Contains(heads, "refs/heads/main") {
		t.Fatalf("remote after deletion: %q", heads)
	}
	for _, r := range jjTestView(t, s).Remotes {
		if slices.ContainsFunc(r.Branches, func(b RemoteBranch) bool { return b.Name == "review" }) {
			t.Fatal("the deleted bookmark is still listed")
		}
	}
}

func TestJJPushChangeWithoutBookmark(t *testing.T) {
	dir, remote := newJJRepository(t), t.TempDir()
	runGit(t, remote, "init", "--bare")
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	runJJ(t, dir, "git", "push", "--remote", "origin", "-b", "main")
	runJJ(t, dir, "commit", "-m", "topic")
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	snap := jjTestView(t, s)
	topic := jjCommitNamed(t, snap, "topic")
	p, err := s.PreviewJJPushChange(snap.ReadContext(ctx), "origin", topic.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Added) != 1 || p.Added[0].Hash != topic.Hash || !strings.Contains(p.Summary, "push-") {
		t.Fatalf("change preview: %+v", p)
	}
	if after := jjTestView(t, s); len(after.Branches) != len(snap.Branches) {
		t.Fatal("the preview made a bookmark")
	}
	if err := s.PushJJBookmark(ctx, p); err != nil {
		t.Fatal(err)
	}
	if heads := jjRemoteHeads(t, s); !strings.Contains(heads, topic.Hash+"\trefs/heads/push-") {
		t.Fatalf("remote after push: %q", heads)
	}
}

func TestJJMergeAndRebaseOntoTwo(t *testing.T) {
	dir := newJJRepository(t)
	for _, name := range []string{"left", "right", "third"} {
		runJJ(t, dir, "new", "main", "-m", name)
		writeFile(t, filepath.Join(dir, name+".txt"), name)
	}
	s := openJJ(t, dir, true).(*gitSession)
	snap := jjTestView(t, s)
	left, right, third := jjCommitNamed(t, snap, "left").Hash, jjCommitNamed(t, snap, "right").Hash, jjCommitNamed(t, snap, "third").Hash
	merged := jjApply(t, s, snap, JJAction{Kind: JJMerge, Revisions: []string{left, right}})
	if at := merged.Commits[slices.IndexFunc(merged.Commits, func(c Commit) bool { return c.WorkingCopy })]; !slices.Equal(at.Parents, []string{left, right}) {
		t.Fatalf("merge parents = %q", at.Parents)
	}
	moved := jjApply(t, s, merged, JJAction{Kind: JJRebaseSource, Target: third, Destination: left, AlsoOnto: right})
	if got := jjCommitNamed(t, moved, "third").Parents; !slices.Equal(got, []string{left, right}) {
		t.Fatalf("rebased parents = %q", got)
	}
	for _, bad := range []JJAction{
		{Kind: JJMerge, Revisions: []string{left}},
		{Kind: JJMerge, Revisions: []string{left, left}},
		{Kind: JJRebaseSource, Target: third, Destination: left, AlsoOnto: left},
	} {
		if _, err := bad.args(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestJJMarksDivergentChanges(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "commit", "-m", "topic")
	s := openJJ(t, dir, true).(*gitSession)
	snap := jjTestView(t, s)
	if jjCommitNamed(t, snap, "topic").Divergent {
		t.Fatal("an ordinary change is marked divergent")
	}
	runJJ(t, dir, "describe", "-r", "@-", "-m", "one")
	runJJ(t, dir, "--at-operation="+snap.jjOperation, "describe", "-r", "@-", "-m", "two")
	snap = jjTestView(t, s)
	one, two := jjCommitNamed(t, snap, "one"), jjCommitNamed(t, snap, "two")
	if !one.Divergent || !two.Divergent || one.ChangeID() != two.ChangeID() {
		t.Fatalf("not marked: %+v %+v", one, two)
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJAbandon, Target: two.Hash})
	if jjCommitNamed(t, snap, "one").Divergent {
		t.Fatal("still divergent after abandoning the other version")
	}
}
