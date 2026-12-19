package repository

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func jjTestView(t *testing.T, s *gitSession) Snapshot {
	t.Helper()
	snap, err := s.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func jjApply(t *testing.T, s *gitSession, snap Snapshot, action JJAction) Snapshot {
	t.Helper()
	if err := s.ApplyJJAction(snap.ReadContext(context.Background()), action); err != nil {
		t.Fatalf("action %d: %v", action.Kind, err)
	}
	return jjTestView(t, s)
}

func TestJJNewEditUndoRedo(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	a := jjTestView(t, s)
	b := jjApply(t, s, a, JJAction{Kind: JJNew, Target: a.HeadHash})
	if a.HeadHash == b.HeadHash || !slices.Contains(b.Commits[0].Parents, a.HeadHash) {
		t.Fatal("new working copy is not a child")
	}
	if len(b.Reflog) == 0 || !b.CurrentJJOperation(b.Reflog[0].OperationID()) || b.Reflog[0].JJWorkspace() == "" {
		t.Fatal("missing operation identity")
	}
	c := jjApply(t, s, b, JJAction{Kind: JJUndo})
	if c.HeadHash != a.HeadHash {
		t.Fatal("undo did not restore working copy")
	}
	d := jjApply(t, s, c, JJAction{Kind: JJRedo})
	if d.HeadHash != b.HeadHash {
		t.Fatal("redo did not restore working copy")
	}
	e := jjApply(t, s, d, JJAction{Kind: JJEdit, Target: a.HeadHash})
	if e.HeadHash != a.HeadHash {
		t.Fatal("edit did not switch working copy")
	}
	runJJ(t, dir, "bookmark", "create", "topic", "-r", "@")
	if err := s.ApplyJJAction(e.ReadContext(context.Background()), JJAction{Kind: JJUndo}); !errors.Is(err, ErrJJOperationChanged) {
		t.Fatalf("stale undo = %v", err)
	}
}

func TestJJInsertBeforeAndAfter(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	a := jjTestView(t, s)
	b := jjApply(t, s, a, JJAction{Kind: JJInsertBefore, Target: a.HeadHash})
	if !slices.ContainsFunc(b.Commits, func(c Commit) bool {
		return c.ChangeID() == a.Commits[0].ChangeID() && slices.Contains(c.Parents, b.HeadHash)
	}) {
		t.Fatalf("original change did not move after inserted change: %+v", b.Commits)
	}
	c := jjApply(t, s, b, JJAction{Kind: JJInsertAfter, Target: b.HeadHash})
	if !slices.ContainsFunc(c.Commits, func(v Commit) bool {
		return v.WorkingCopy && slices.Contains(v.Parents, b.HeadHash)
	}) {
		t.Fatalf("missing parent after insert: %+v", c.Commits)
	}
}

func TestJJBookmarkActions(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	a := jjTestView(t, s)
	b := jjApply(t, s, a, JJAction{Kind: JJBookmarkCreate, Name: "feature a", Target: a.HeadHash})
	if !slices.ContainsFunc(b.Branches, func(v Branch) bool { return v.Name == "feature a" && v.JJBookmark.WorkingCopy }) {
		t.Fatalf("missing jj-only bookmark %v", b.Branches)
	}
	c := jjApply(t, s, b, JJAction{Kind: JJBookmarkRename, Name: "feature a", NewName: "review"})
	d := jjApply(t, s, c, JJAction{Kind: JJBookmarkMove, Name: "review", Target: a.Commits[1].Hash})
	e := jjApply(t, s, d, JJAction{Kind: JJBookmarkAdvance, Name: "review", Target: d.HeadHash})
	if !slices.ContainsFunc(e.Branches, func(v Branch) bool { return v.Name == "review" && v.JJBookmark.WorkingCopy }) {
		t.Fatal(e.Branches)
	}
	f := jjApply(t, s, e, JJAction{Kind: JJBookmarkForget, Name: "review"})
	if len(f.Branches) != 1 || f.Branches[0].Name != "main" {
		t.Fatal(f.Branches)
	}
}

func TestJJPartialCommitAndEditDescription(t *testing.T) {
	dir := newJJRepository(t)
	writeFile(t, filepath.Join(dir, "other.txt"), "remaining")
	s := openJJ(t, dir, true).(*gitSession)
	a := jjTestView(t, s)
	b := jjApply(t, s, a, JJAction{Kind: JJCommitFile, File: a.Files[0], Description: "one file"})
	if len(b.Files) != 1 || b.Files[0].Path == a.Files[0].Path {
		t.Fatal(b.Files)
	}
	c := jjApply(t, s, b, JJAction{Kind: JJDescribeRevision, Target: b.Commits[1].Hash, Description: "new title\n\nbody"})
	if c.Commits[1].JJDescription() != "new title\n\nbody" {
		t.Fatal(c.Commits[1].JJDescription())
	}
}

func TestJJTrackRemoteBookmark(t *testing.T) {
	dir := newJJRepository(t)
	src := newJJRepository(t)
	runJJ(t, src, "bookmark", "create", "topic", "-r", "@")
	runJJ(t, dir, "git", "remote", "add", "origin", src)
	s := openJJ(t, dir, true).(*gitSession)
	if err := s.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	a := jjTestView(t, s)
	b := jjApply(t, s, a, JJAction{Kind: JJBookmarkTrack, Name: "topic", Remote: "origin"})
	tracked := func(snap Snapshot) bool {
		return slices.ContainsFunc(snap.Remotes[0].Branches, func(v RemoteBranch) bool { return v.Name == "topic" && v.JJBookmark.Tracked })
	}
	if tracked(a) || !tracked(b) {
		t.Fatal(b.Remotes)
	}
	c := jjApply(t, s, b, JJAction{Kind: JJBookmarkUntrack, Name: "topic", Remote: "origin"})
	if tracked(c) {
		t.Fatal(c.Remotes)
	}
	d := jjApply(t, s, c, JJAction{Kind: JJBookmarkTrack, Name: "topic", Remote: "origin"})
	e := jjApply(t, s, d, JJAction{Kind: JJBookmarkDelete, Name: "topic"})
	if !slices.ContainsFunc(e.Remotes[0].Branches, func(v RemoteBranch) bool {
		return v.Name == "topic" && v.JJBookmark.PendingDeletion
	}) {
		t.Fatalf("remote deletion not marked as pending: %+v", e.Remotes)
	}
	if _, err := s.PreviewJJPush(e.ReadContext(context.Background()), "origin", "topic"); err == nil {
		t.Fatal("offered to push a deletion")
	}
}

func TestJJPushPreviewAndPublish(t *testing.T) {
	dir := newJJRepository(t)
	remote := t.TempDir()
	runJJ(t, remote, "git", "init", "--colocate")
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	runJJ(t, dir, "bookmark", "create", "review", "-r", "@-")
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	snap := jjTestView(t, s)
	preview, err := s.PreviewJJPush(snap.ReadContext(ctx), "origin", "review")
	if err != nil || !strings.Contains(preview.Summary, "review") {
		t.Fatalf("preview: %q, %v", preview.Summary, err)
	}
	if len(preview.Added) != 1 || preview.Added[0].Subject != "first" || len(preview.Removed) != 0 {
		t.Fatalf("initial push range: %+v", preview)
	}
	if got, err := s.gitText("ls-remote", "--heads", "origin"); err != nil || got != "" {
		t.Fatalf("preview wrote to remote: %q, %v", got, err)
	}
	runJJ(t, dir, "bookmark", "create", "other", "-r", "@-")
	if err := s.PushJJBookmark(ctx, preview); !errors.Is(err, ErrJJOperationChanged) {
		t.Fatalf("stale preview accepted: %v", err)
	}
	snap = jjTestView(t, s)
	preview, err = s.PreviewJJPush(snap.ReadContext(ctx), "origin", "review")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PushJJBookmark(ctx, preview); err != nil {
		t.Fatal(err)
	}
	if got, err := s.gitText("ls-remote", "--heads", "origin"); err != nil || !strings.HasSuffix(got, "refs/heads/review") || strings.Contains(got, "\n") {
		t.Fatalf("unexpected published refs: %q, %v", got, err)
	}
	// Publish an update to an already tracked bookmark.
	runJJ(t, dir, "commit", "-m", "next")
	next := jjTestView(t, s)
	target := next.Commits[1].Hash
	next = jjApply(t, s, next, JJAction{Kind: JJBookmarkAdvance, Name: "review", Target: target})
	update, err := s.PreviewJJPush(next.ReadContext(ctx), "origin", "review")
	if err != nil {
		t.Fatal(err)
	}
	if len(update.Added) != 1 || update.Added[0].Hash != target || len(update.Removed) != 0 {
		t.Fatalf("update range: %+v", update)
	}
	if err := s.PushJJBookmark(ctx, update); err != nil {
		t.Fatal(err)
	}
	if got, err := s.gitText("ls-remote", "--heads", "origin"); err != nil || got != target+"	refs/heads/review" {
		t.Fatalf("unexpected updated refs: %q, %v", got, err)
	}
}

func TestJJLineHistoryStartsAtWorkingCopy(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	snap := jjTestView(t, s)
	ctx := snap.ReadContext(context.Background())
	lines, err := s.LineHistoryFrom(ctx, "new.txt", 1, 1, "", 0, false, nil)
	if err != nil || len(lines) != 1 || !lines[0].Commit.WorkingCopy || lines[0].Commit.ChangeID() == "" || lines[0].Commit.Hash != snap.HeadHash {
		t.Fatalf("new file: %+v, %v", lines, err)
	}
	blame, err := s.BlameFile(ctx, snap.Files[0])
	if err != nil || len(blame) != 1 || blame[0].Hash != snap.HeadHash {
		t.Fatalf("new file blame: %+v, %v", blame, err)
	}
	lines, err = s.LineHistoryFrom(ctx, "a.txt", 1, 1, "refs/heads/main", 0, false, nil)
	if err != nil || len(lines) != 1 || lines[0].Commit.Subject != "first" {
		t.Fatalf("bookmark: %+v, %v", lines, err)
	}
}

func TestJJPushRejectsChangedDestination(t *testing.T) {
	dir := newJJRepository(t)
	remote, other := t.TempDir(), t.TempDir()
	for _, dest := range []string{remote, other} {
		runJJ(t, dest, "git", "init", "--colocate")
	}
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	p, err := s.PreviewJJPush(jjTestView(t, s).ReadContext(ctx), "origin", "main")
	if err != nil {
		t.Fatal(err)
	}
	// A Git config edit need not change the jj operation or the working copy.
	runGit(t, dir, "config", "--local", "remote.origin.pushurl", other)
	if err := s.PushJJBookmark(ctx, p); !errors.Is(err, ErrJJOperationChanged) {
		t.Fatalf("destination changed after dry run: %v", err)
	}
	for _, dest := range []string{remote, other} {
		if got, err := s.gitText("ls-remote", "--heads", dest); err != nil || got != "" {
			t.Fatalf("unexpected publication at %q: %q, %v", dest, got, err)
		}
	}
}

func TestJJPushPreservesConcurrentRemoteChange(t *testing.T) {
	dir := newJJRepository(t)
	remote := t.TempDir()
	runJJ(t, remote, "git", "init", "--colocate")
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	p, err := s.PreviewJJPush(jjTestView(t, s).ReadContext(ctx), "origin", "main")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(remote, "unrelated.txt"), "a concurrent change")
	runJJ(t, remote, "commit", "-m", "independent change")
	runJJ(t, remote, "bookmark", "create", "main", "-r", "@-")
	before, err := s.gitText("ls-remote", "--heads", "origin", "main")
	if err != nil || before == "" {
		t.Fatal(before, err)
	}
	if err := s.PushJJBookmark(ctx, p); err == nil {
		t.Fatal("concurrent remote creation was accepted")
	}
	if after, err := s.gitText("ls-remote", "--heads", "origin", "main"); err != nil || after != before {
		t.Fatalf("lost concurrent change: before %q after %q, %v", before, after, err)
	}
}

func TestJJBookmarkConflictSelection(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "bookmark", "create", "review", "-r", "main")
	runJJ(t, dir, "describe", "-m", "left")
	runJJ(t, dir, "bookmark", "create", "left", "-r", "@")
	runJJ(t, dir, "new", "main", "-m", "right")
	s := openJJ(t, dir, true).(*gitSession)
	base := jjTestView(t, s)
	// Two writers move the same bookmark to different children of main.
	runJJ(t, dir, "bookmark", "move", "review", "--to", "left")
	runJJ(t, dir, "--at-operation="+base.jjOperation, "bookmark", "move", "review", "--to", "@")
	snap := jjTestView(t, s)
	var ids []string
	for _, b := range snap.Branches {
		if b.Name == "review" {
			ids = strings.Split(b.JJBookmark.ConflictTargets, ", ")
		}
	}
	if len(ids) != 2 || !slices.Contains(ids, snap.HeadHash) {
		t.Fatalf("unexpected conflict targets %v, want two including %s", ids, snap.HeadHash)
	}
	if _, err := s.CompareFiles(snap.ReadContext(context.Background()), "review", "@", DiffOptions{}); err == nil {
		t.Fatal("an ambiguous bookmark was accepted as a single target")
	}
	resolved := jjApply(t, s, snap, JJAction{Kind: JJBookmarkMove, Name: "review", Target: snap.HeadHash})
	if !slices.ContainsFunc(resolved.Branches, func(b Branch) bool {
		return b.Name == "review" && b.JJBookmark.WorkingCopy && b.JJBookmark.ConflictTargets == ""
	}) {
		t.Fatal(resolved.Branches)
	}
}

func TestJJPushRangeUsesKnownRemoteAndShowsDroppedCommits(t *testing.T) {
	dir := newJJRepository(t)
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare")
	runJJ(t, dir, "git", "remote", "add", "origin", remote)
	runJJ(t, dir, "git", "push", "--remote", "origin", "-b", "main")
	runJJ(t, dir, "commit", "-m", "left")
	runJJ(t, dir, "bookmark", "create", "review", "-r", "@-")
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	preview := func() JJPushPreview {
		t.Helper()
		p, err := s.PreviewJJPush(jjTestView(t, s).ReadContext(ctx), "origin", "review")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := preview()
	if len(p.Added) != 1 || p.Added[0].Subject != "left" || p.MoreAdded {
		t.Fatalf("expected to exclude main: %+v", p)
	}
	if err := s.PushJJBookmark(ctx, p); err != nil {
		t.Fatal(err)
	}
	runJJ(t, dir, "new", "main", "-m", "right")
	writeFile(t, filepath.Join(dir, "right.txt"), "replacement")
	runJJ(t, dir, "bookmark", "move", "review", "--to", "@")
	rewrite := preview()
	if len(rewrite.Added) != 1 || rewrite.Added[0].Subject != "right" || len(rewrite.Removed) != 1 || rewrite.Removed[0].Hash != p.Added[0].Hash {
		t.Fatalf("rewrite: %+v", rewrite)
	}
}

func TestJJFetchAuthenticationError(t *testing.T) {
	dir := newJJRepository(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_ASKPASS", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", "Basic realm=test")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	runJJ(t, dir, "git", "remote", "add", "origin", server.URL+"/test.git")
	s := openJJ(t, dir, true).(*gitSession)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.FetchRemote(ctx, "origin"); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("expected an authentication error, got %v", err)
	}
}

func TestJJRewrites(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	base := jjTestView(t, s).HeadHash
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runJJ(t, dir, "new", "-m", "parent")
	write("one.txt")
	runJJ(t, dir, "new", "-m", "child")
	write("two.txt")
	write("three.txt")
	view := jjTestView(t, s)
	child := view.HeadHash

	preview, err := s.PreviewJJRewrite(view.ReadContext(context.Background()), child)
	if err != nil || len(preview.Affected) != 1 || len(preview.Files) != 2 {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	descriptions := func(v Snapshot) []string {
		var all []string
		for _, c := range v.Commits {
			all = append(all, c.Subject)
		}
		return all
	}
	split := jjApply(t, s, view, JJAction{Kind: JJSplit, Target: child, Paths: []string{"two.txt"}, Description: "only two"})
	if !slices.Contains(descriptions(split), "only two") || !slices.Contains(descriptions(split), "child") {
		t.Fatalf("after split: %v", descriptions(split))
	}
	restored := jjApply(t, s, split, JJAction{Kind: JJRestore, Target: split.HeadHash, Paths: []string{"three.txt"}})
	if _, err := os.Stat(filepath.Join(dir, "three.txt")); !os.IsNotExist(err) {
		t.Fatalf("restore kept the file: %v", err)
	}
	doubled := jjApply(t, s, restored, JJAction{Kind: JJDuplicate, Target: restored.HeadHash})
	if len(doubled.Commits) != len(restored.Commits)+1 {
		t.Fatalf("duplicate: %v", descriptions(doubled))
	}
	moved := jjApply(t, s, doubled, JJAction{Kind: JJRebaseSource, Target: doubled.HeadHash, Destination: base})
	if !slices.ContainsFunc(moved.Commits, func(c Commit) bool { return c.WorkingCopy && slices.Contains(c.Parents, base) }) {
		t.Fatalf("rebase: %+v", moved.Commits)
	}
	squashed := jjApply(t, s, moved, JJAction{Kind: JJSquashParent, Target: moved.HeadHash, Description: "squashed"})
	if !slices.Contains(descriptions(squashed), "squashed") {
		t.Fatalf("squash: %v", descriptions(squashed))
	}
	abandoned := jjApply(t, s, squashed, JJAction{Kind: JJAbandon, Target: squashed.HeadHash})
	if abandoned.HeadHash == squashed.HeadHash {
		t.Fatal("abandon kept the change")
	}
	if _, err := (JJAction{Kind: JJSplit, Target: child, Description: "x"}).args(); err == nil {
		t.Fatal("a split without files was accepted")
	}
}

func TestJJResolveConflictSides(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base\n")
	runJJ(t, dir, "describe", "-m", "base")
	runJJ(t, dir, "new", "-m", "left")
	write("left\n")
	runJJ(t, dir, "new", `subject(exact:"base")`, "-m", "right")
	write("right\n")
	runJJ(t, dir, "new", `subject(exact:"left")`, "@", "-m", "merge")
	view := jjTestView(t, s)
	i := slices.IndexFunc(view.Files, func(f File) bool { return f.Path == "f.txt" })
	if i < 0 || !view.Files[i].JJConflict {
		t.Fatalf("no conflict listed: %+v", view.Files)
	}
	done := jjApply(t, s, view, JJAction{Kind: JJResolveFirst, File: view.Files[i]})
	text, err := os.ReadFile(filepath.Join(dir, "f.txt"))
	if err != nil || string(text) != "left\n" {
		t.Fatalf("first side = %q, %v", text, err)
	}
	if slices.ContainsFunc(done.Files, func(f File) bool { return f.JJConflict }) {
		t.Fatal("still conflicted")
	}
}

func TestJJOperationRevertAndRestore(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	start := jjTestView(t, s)
	runJJ(t, dir, "bookmark", "create", "one", "-r", "@")
	first := jjTestView(t, s)
	runJJ(t, dir, "bookmark", "create", "two", "-r", "@")
	view := jjTestView(t, s)
	names := func() string {
		out, _, err := s.jjOutputs(context.Background(), "bookmark", "list", "-T", `name ++ " "`)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	rows, _, err := s.JJStateAt(context.Background(), OperationID(start.jjOperation))
	if err != nil || len(rows) == 0 || strings.Contains(rows[0].Subject, "one") {
		t.Fatalf("state at the start = %+v, %v", rows, err)
	}
	reverted := jjApply(t, s, view, JJAction{Kind: JJOperationRevert, Operation: OperationID(first.jjOperation)})
	if got := names(); strings.Contains(got, "one") || !strings.Contains(got, "two") {
		t.Fatalf("revert: %q", got)
	}
	jjApply(t, s, reverted, JJAction{Kind: JJOperationRestore, Operation: OperationID(start.jjOperation)})
	if got := names(); strings.Contains(got, "two") {
		t.Fatalf("restore: %q", got)
	}
}

func TestJJCompareResolvesRevsets(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	runJJ(t, dir, "new", "-m", "left")
	runJJ(t, dir, "new", "@-", "-m", "right")
	ctx := context.Background()
	if _, to, _, err := s.jjCompareRevisions(ctx, "@-", `subject(exact:"left")`); err != nil || len(to) != 40 {
		t.Fatalf("revset = %q, %v", to, err)
	}
	var ambiguous *AmbiguousRevisionError
	if _, _, _, err := s.jjCompareRevisions(ctx, "@", `subject(exact:"left") | subject(exact:"right")`); !errors.As(err, &ambiguous) || len(ambiguous.Candidates) != 2 {
		t.Fatalf("candidates = %v", err)
	}
	if _, _, _, err := s.jjCompareRevisions(ctx, "@", "no-such-name"); err == nil {
		t.Fatal("accepted a name nothing has")
	}
}

// Blame reads the commit the file list was taken at, with Git, which follows a
// rename where jj file annotate 0.48 does not.
func TestJJBlameFollowsRenamesAndStaysPinned(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runJJ(t, dir, "new", "-m", "written")
	write("old.txt", "alpha\nbeta\ngamma\n")
	runJJ(t, dir, "new", "-m", "renamed")
	if err := os.Rename(filepath.Join(dir, "old.txt"), filepath.Join(dir, "moved.txt")); err != nil {
		t.Fatal(err)
	}
	write("moved.txt", "alpha\nbeta\ngamma\ndelta\n")
	view := jjTestView(t, s)
	i := slices.IndexFunc(view.Files, func(f File) bool { return f.Path == "moved.txt" })
	if i < 0 {
		t.Fatalf("files = %+v", view.Files)
	}
	// A change made elsewhere after the list was read must not move the blame.
	runJJ(t, dir, "new", "-m", "later")
	write("moved.txt", "rewritten\n")
	runJJ(t, dir, "status")
	lines, err := s.BlameFile(context.Background(), view.Files[i])
	if err != nil || len(lines) != 4 {
		t.Fatalf("blame = %+v, %v", lines, err)
	}
	if lines[0].Subject != "written" || lines[3].Subject != "renamed" {
		t.Fatalf("subjects = %q, %q", lines[0].Subject, lines[3].Subject)
	}
}

// A merge's lines go to the side that wrote them, and a conflicted file is not
// blamed at all: its committed form is jj's storage, not the file.
func TestJJBlameAcrossAForkAndAConflict(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	blame := func() ([]BlameLine, error) {
		view := jjTestView(t, s)
		i := slices.IndexFunc(view.Files, func(f File) bool { return f.Path == "f.txt" })
		if i < 0 {
			t.Fatalf("files = %+v", view.Files)
		}
		return s.BlameFile(context.Background(), view.Files[i])
	}
	runJJ(t, dir, "new", "-m", "base")
	write("1\n2\n3\n4\n5\n6\n7\n")
	runJJ(t, dir, "new", "-m", "left")
	write("L\n2\n3\n4\n5\n6\n7\n")
	runJJ(t, dir, "new", `subject(exact:"base")`, "-m", "right")
	write("1\n2\n3\n4\n5\n6\nR\n")
	runJJ(t, dir, "new", `subject(exact:"left")`, `subject(exact:"right")`, "-m", "merge")
	write("L\n2\n3\nM\n5\n6\nR\n")
	lines, err := blame()
	if err != nil || len(lines) != 7 {
		t.Fatalf("blame = %+v, %v", lines, err)
	}
	for at, want := range map[int]string{0: "left", 1: "base", 3: "merge", 6: "right"} {
		if lines[at].Subject != want {
			t.Errorf("line %d = %q, want %q", at+1, lines[at].Subject, want)
		}
	}
	runJJ(t, dir, "new", `subject(exact:"base")`, "-m", "other")
	write("O\n2\n3\n4\n5\n6\n7\n")
	runJJ(t, dir, "new", `subject(exact:"left")`, "@", "-m", "clash")
	// jj annotates a conflicted file, markers and all.
	lines, err = blame()
	if err != nil || len(lines) < 8 || !strings.HasPrefix(lines[0].Text, "<<<<<<<") || lines[0].Hash == "" {
		t.Fatalf("blame of a conflict = %+v, %v", lines, err)
	}
}

func TestJJAbsorbSimplifyAndEvolution(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runJJ(t, dir, "new", "-m", "lines")
	write("1\n2\n3\n")
	runJJ(t, dir, "new", "-m", "fix")
	write("1\ntwo\n3\n")
	view := jjTestView(t, s)
	rows, _, err := s.JJEvolution(view.ReadContext(context.Background()), view.HeadHash)
	if err != nil || len(rows) == 0 {
		t.Fatalf("evolution = %+v, %v", rows, err)
	}
	done := jjApply(t, s, view, JJAction{Kind: JJAbsorb, Target: view.HeadHash})
	if slices.ContainsFunc(done.Files, func(f File) bool { return f.Path == "f.txt" }) {
		t.Fatalf("the edit stayed: %+v", done.Files)
	}
	// main is an ancestor of "lines", so a merge of both has a spare parent.
	runJJ(t, dir, "new", `subject(exact:"lines")`, "main", "-m", "spare")
	view = jjTestView(t, s)
	done = jjApply(t, s, view, JJAction{Kind: JJSimplifyParents, Target: view.HeadHash})
	i := slices.IndexFunc(done.Commits, func(c Commit) bool { return c.WorkingCopy })
	if i < 0 || len(done.Commits[i].Parents) != 1 {
		t.Fatalf("parents: %+v", done.Commits)
	}
}

func TestJJWorkspaces(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	other := filepath.Join(t.TempDir(), "second")
	view := jjTestView(t, s)
	view = jjApply(t, s, view, JJAction{Kind: JJWorkspaceAdd, Name: "second", Path: other})
	list, err := s.JJWorkspaces(context.Background())
	if err != nil || len(list) != 2 || !list[0].Current || list[1].Name != "second" || list[1].Current {
		t.Fatalf("workspaces = %+v, %v", list, err)
	}
	second := openJJ(t, other, true).(*gitSession)
	there := jjTestView(t, second)
	if !second.jj.enabled() || there.JJStale {
		t.Fatalf("second workspace: jj=%v stale=%v", second.jj.enabled(), there.JJStale)
	}
	// Rewriting its change from the first workspace leaves the second behind.
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	runJJ(t, dir, "squash", "--into", "second@", "--use-destination-message")
	there = jjTestView(t, second)
	if !there.JJStale {
		t.Fatalf("not reported stale: %+v", there.JJDescription)
	}
	there = jjApply(t, second, there, JJAction{Kind: JJUpdateStale})
	if there.JJStale {
		t.Fatal("still stale after the update")
	}
	view = jjTestView(t, s)
	jjApply(t, s, view, JJAction{Kind: JJWorkspaceForget, Name: "second"})
	if list, err = s.JJWorkspaces(context.Background()); err != nil || len(list) != 1 {
		t.Fatalf("after forget = %+v, %v", list, err)
	}
}

func TestJJSetupSparseAndUntrack(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	if lines, err := s.JJDiagnostics(ctx); err != nil || !strings.HasPrefix(lines[0], "jj ") {
		t.Fatalf("diagnostics = %v, %v", lines, err)
	}
	writeFile(t, filepath.Join(dir, "keep.log"), "x\n")
	view := jjTestView(t, s)
	writeFile(t, filepath.Join(dir, ".gitignore"), "keep.log\n")
	view = jjTestView(t, s)
	view = jjApply(t, s, view, JJAction{Kind: JJUntrack, Paths: []string{"keep.log"}})
	if slices.ContainsFunc(view.Files, func(f File) bool { return f.Path == "keep.log" }) {
		t.Fatalf("still tracked: %+v", view.Files)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.log")); err != nil {
		t.Fatal(err)
	}
	view = jjApply(t, s, view, JJAction{Kind: JJSparseSet, Paths: []string{".gitignore"}})
	if paths, err := s.JJSparsePatterns(ctx); err != nil || !slices.Equal(paths, []string{".gitignore"}) {
		t.Fatalf("sparse = %v, %v", paths, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("a.txt stayed: %v", err)
	}
	jjApply(t, s, view, JJAction{Kind: JJSparseSet, Paths: []string{"."}})

	plain := t.TempDir()
	if output, err := exec.Command("git", "-C", plain, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	git := openJJ(t, plain, true).(*gitSession)
	if err := git.InitJJ(ctx); err != nil {
		t.Fatal(err)
	}
	if again := openJJ(t, plain, true).(*gitSession); !again.JJ() {
		t.Fatal("jj does not read the repository it was set up in")
	}
	cloned := t.TempDir()
	if output, err := exec.Command("git", "-C", cloned, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	if err := colocateJJ(ctx, cloned); err != nil {
		t.Fatal(err)
	}
}
