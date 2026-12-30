package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func jjTestID(t *testing.T, s *gitSession, revset string) string {
	t.Helper()
	id, err := s.jjOutput(context.Background(), "log", "--no-graph", "-r", revset, "-T", "commit_id")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(id)
}

func jjTestRead(t *testing.T, s *gitSession, args ...string) string {
	t.Helper()
	out, err := s.jjOutput(context.Background(), args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// jjChain is main with the changes one, two and three on it, each with a file
// of its name, and an empty working copy.
func jjChain(t *testing.T) (string, *gitSession, Snapshot) {
	t.Helper()
	dir := newJJRepository(t)
	runJJ(t, dir, "commit", "-m", "one")
	for _, name := range []string{"two", "three"} {
		writeFile(t, filepath.Join(dir, name+".txt"), name+"\n")
		runJJ(t, dir, "commit", "-m", name)
	}
	s := openJJ(t, dir, true).(*gitSession)
	return dir, s, jjTestView(t, s)
}

func TestJJRevertUndoesAChangeBelowTheWorkingCopy(t *testing.T) {
	dir, s, snap := jjChain(t)
	writeFile(t, filepath.Join(dir, "wip.txt"), "wip\n")
	snap = jjTestView(t, s)
	jjApply(t, s, snap, JJAction{Kind: JJRevert, Target: jjTestID(t, s, `description(substring:"two")`)})
	if _, err := os.Stat(filepath.Join(dir, "two.txt")); !os.IsNotExist(err) {
		t.Fatalf("the reverted file is still there: %v", err)
	}
	if got := jjTestRead(t, s, "diff", "-r", "@", "--name-only"); strings.TrimSpace(got) != "wip.txt" {
		t.Fatalf("the edits in progress are now %q", got)
	}
}

func TestJJSquashIntoAnyChange(t *testing.T) {
	_, s, snap := jjChain(t)
	one, three := jjTestID(t, s, `subject(exact:"one")`), jjTestID(t, s, `subject(exact:"three")`)
	jjApply(t, s, snap, JJAction{Kind: JJSquashInto, Target: three, Destination: one, Paths: []string{"three.txt"}})
	if got := jjTestRead(t, s, "diff", "-r", `subject(exact:"one")`, "--name-only"); !strings.Contains(got, "three.txt") {
		t.Fatalf("one holds %q", got)
	}
	if err := s.ApplyJJAction(jjTestView(t, s).ReadContext(context.Background()), JJAction{Kind: JJSquashInto, Target: one, Destination: one}); err == nil {
		t.Fatal("a change was squashed into itself")
	}
}

func TestJJRebasePlacements(t *testing.T) {
	_, s, snap := jjChain(t)
	id := func(name string) string { return jjTestID(t, s, `subject(exact:"`+name+`")`) }
	snap = jjApply(t, s, snap, JJAction{Kind: JJRebaseRevision, Target: id("three"), Destination: id("two"), Placement: JJBefore})
	if parent := jjTestID(t, s, `subject(exact:"two")-`); parent != id("three") {
		t.Fatal("three is not before two")
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJRebaseRevision, Target: id("one"), Destination: id("two"), Placement: JJAfter})
	if parent := jjTestID(t, s, `subject(exact:"one")-`); parent != id("two") {
		t.Fatal("one is not after two")
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJNew, Target: id("first")})
	other := snap.HeadHash
	jjApply(t, s, snap, JJAction{Kind: JJRebaseBranch, Target: id("one"), Destination: other})
	if parent := jjTestID(t, s, `subject(exact:"three")-`); parent != other {
		t.Fatal("the root of the branch did not move")
	}
}

func TestJJIgnoreStopsTrackingAnAddedFile(t *testing.T) {
	for _, local := range []bool{false, true} {
		dir, s, _ := jjChain(t)
		writeFile(t, filepath.Join(dir, "odd [1].log"), "log\n")
		snap := jjTestView(t, s)
		at := slices.IndexFunc(snap.Files, func(f File) bool { return f.Path == "odd [1].log" })
		snap = jjApply(t, s, snap, JJAction{Kind: JJIgnore, Files: snap.Files[at : at+1], Local: local})
		if slices.ContainsFunc(snap.Files, func(f File) bool { return f.Path == "odd [1].log" }) {
			t.Fatalf("local %t: still tracked", local)
		}
		if _, err := os.Stat(filepath.Join(dir, "odd [1].log")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJJMetaEdit(t *testing.T) {
	_, s, snap := jjChain(t)
	one, two := jjTestID(t, s, `subject(exact:"one")`), jjTestID(t, s, `subject(exact:"two")`)
	jjApply(t, s, snap, JJAction{Kind: JJMetaEdit, Revisions: []string{one, two}, Author: "Ann <ann@example.com>", AuthorDate: "2020-02-03T04:05:06Z"})
	for _, name := range []string{"one", "two"} {
		got := jjTestRead(t, s, "log", "--no-graph", "-r", `subject(exact:"`+name+`")`, "-T", `author.name() ++ " " ++ author.email() ++ " " ++ author.timestamp().utc().format("%Y")`)
		if strings.TrimSpace(got) != "Ann ann@example.com 2020" {
			t.Fatalf("%s: %q", name, got)
		}
	}
	snap = jjTestView(t, s)
	jjApply(t, s, snap, JJAction{Kind: JJResetAuthor, Revisions: []string{jjTestID(t, s, `subject(exact:"one")`)}})
	if got := jjTestRead(t, s, "log", "--no-graph", "-r", `subject(exact:"one")`, "-T", "author.name()"); got != "Test User" {
		t.Fatalf("author %q", got)
	}
	if err := s.ApplyJJAction(jjTestView(t, s).ReadContext(context.Background()), JJAction{Kind: JJMetaEdit, Revisions: []string{one}, Author: "nobody"}); err == nil {
		t.Fatal("an author without an email was taken")
	}
}

func TestJJNextAndPrev(t *testing.T) {
	_, s, snap := jjChain(t)
	three, two := jjTestID(t, s, `subject(exact:"three")`), jjTestID(t, s, `subject(exact:"two")`)
	snap = jjApply(t, s, snap, JJAction{Kind: JJPrev})
	if jjTestID(t, s, "@-") != two {
		t.Fatal("prev did not move to the parent")
	}
	jjApply(t, s, snap, JJAction{Kind: JJNext})
	if jjTestID(t, s, "@-") != three {
		t.Fatal("next did not move to the child")
	}
}

func TestJJWorkspaceRenameAndRemove(t *testing.T) {
	_, s, snap := jjChain(t)
	other := filepath.Join(t.TempDir(), "other")
	snap = jjApply(t, s, snap, JJAction{Kind: JJWorkspaceAdd, Name: "other", Path: other})
	snap = jjApply(t, s, snap, JJAction{Kind: JJWorkspaceRename, NewName: "base"})
	if !slices.ContainsFunc(snap.JJWorkspaces, func(w JJWorkspace) bool { return w.Current && w.Name == "base" }) {
		t.Fatalf("workspaces %v", snap.JJWorkspaces)
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJWorkspaceRemove, Name: "other"})
	if len(snap.JJWorkspaces) != 1 {
		t.Fatalf("workspaces %v", snap.JJWorkspaces)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatalf("the directory is still there: %v", err)
	}
}

func TestJJBookmarkDrops(t *testing.T) {
	dir, s, _ := jjChain(t)
	runJJ(t, dir, "bookmark", "create", "top", "-r", "@-")
	ctx := jjTestView(t, s).ReadContext(context.Background())
	rows, _, err := s.JJBookmarkDrops(ctx, "top", jjTestID(t, s, `subject(exact:"one")`))
	if err != nil || len(rows) != 2 {
		t.Fatalf("drops %v, %v", rows, err)
	}
	rows, _, err = s.JJBookmarkDrops(ctx, "main", jjTestID(t, s, "@"))
	if err != nil || len(rows) != 0 {
		t.Fatalf("a move forward drops %v, %v", rows, err)
	}
}

func TestJJRemotesArePutWithJJ(t *testing.T) {
	dir, s, _ := jjChain(t)
	bare := filepath.Join(t.TempDir(), "bare.git")
	runGit(t, dir, "init", "--bare", bare)
	ctx := context.Background()
	if err := s.AddRemote(ctx, "origin", bare); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateRemote(ctx, "origin", "upstream", bare); err != nil {
		t.Fatal(err)
	}
	if got := jjTestRead(t, s, "git", "remote", "list"); !strings.HasPrefix(got, "upstream ") {
		t.Fatalf("remotes %q", got)
	}
	runJJ(t, dir, "bookmark", "create", "top", "-r", "@-")
	view := jjTestView(t, s).ReadContext(ctx)
	p, err := s.PreviewJJPushBookmarks(view, "upstream", true)
	if err != nil || len(p.Added) != 4 {
		t.Fatalf("preview %+v, %v", p, err)
	}
	if err := s.PushJJBookmark(view, p); err != nil {
		t.Fatal(err)
	}
	snap := jjTestView(t, s)
	snap = jjApply(t, s, snap, JJAction{Kind: JJBookmarkMove, Name: "top", Target: jjTestID(t, s, `subject(exact:"two")`)})
	jjApply(t, s, snap, JJAction{Kind: JJBookmarkCreate, Name: "unpushed", Target: jjTestID(t, s, `subject(exact:"three")`)})
	view = jjTestView(t, s).ReadContext(ctx)
	p, err = s.PreviewJJPushBookmarks(view, "upstream", false)
	if err != nil || strings.Contains(p.Summary, "unpushed") || !strings.Contains(p.Summary, "top") {
		t.Fatalf("tracked preview %+v, %v", p, err)
	}
	if err := s.RemoveRemote(ctx, "upstream"); err != nil {
		t.Fatal(err)
	}
	if got := jjTestRead(t, s, "git", "remote", "list"); got != "" {
		t.Fatalf("remotes %q", got)
	}
}

func TestJJRunAndBisect(t *testing.T) {
	dir, s, snap := jjChain(t)
	id := func(name string) string { return jjTestID(t, s, `subject(exact:"`+name+`")`) }
	ctx, cancel := context.WithTimeout(snap.ReadContext(context.Background()), time.Minute)
	defer cancel()
	out, err := s.JJRun(ctx, JJRunRequest{Kind: JJRunCheck, Command: `ls "two.txt" 2>/dev/null; echo "it's $((1+1))"`, Revisions: []string{id("one"), id("two")}})
	if err != nil || strings.Count(out, "it's 2") != 2 || strings.Count(out, "two.txt") != 1 {
		t.Fatalf("check printed %q, %v", out, err)
	}
	if _, err = s.JJRun(ctx, JJRunRequest{Kind: JJRunRewrite, Command: "echo made > made.txt", Revisions: []string{id("two")}}); err != nil {
		t.Fatal(err)
	}
	if got := jjTestRead(t, s, "diff", "-r", `subject(exact:"two")`, "--name-only"); !strings.Contains(got, "made.txt") {
		t.Fatalf("two holds %q", got)
	}
	snap = jjTestView(t, s)
	head := snap.HeadHash
	out, err = s.JJRun(snap.ReadContext(ctx), JJRunRequest{Kind: JJRunBisect, Command: "test ! -e two.txt", Good: id("first"), Bad: id("three")})
	if err != nil || !strings.Contains(out, "two") {
		t.Fatalf("bisect printed %q, %v", out, err)
	}
	snap = jjTestView(t, s)
	if out, err = s.JJRun(snap.ReadContext(ctx), JJRunRequest{Kind: JJRunBisect, Command: "test ! -e two.txt", Good: "main", Bad: id("three")}); err != nil || !strings.Contains(out, "two") {
		t.Fatalf("bisect from a bookmark printed %q, %v", out, err)
	}
	if _, err = s.JJRun(snap.ReadContext(ctx), JJRunRequest{Kind: JJRunBisect, Command: "true", Good: "nowhere", Bad: id("three")}); err == nil {
		t.Fatal("an unknown good change was taken")
	}
	if now := jjTestView(t, s); now.HeadHash != head {
		t.Fatal("the search left the working copy elsewhere")
	}
	if _, err := os.Stat(filepath.Join(dir, "three.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestJJConflictTextAndResult(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "commit", "-m", "base")
	runJJ(t, dir, "new", "main", "-m", "left")
	writeFile(t, filepath.Join(dir, "a.txt"), "left\n")
	runJJ(t, dir, "bookmark", "create", "left", "-r", "@")
	runJJ(t, dir, "new", "main", "-m", "right")
	writeFile(t, filepath.Join(dir, "a.txt"), "right\n")
	runJJ(t, dir, "new", "left", "@", "-m", "merge")
	s := openJJ(t, dir, true).(*gitSession)
	snap := jjTestView(t, s)
	at := slices.IndexFunc(snap.Files, func(f File) bool { return f.JJConflict })
	if at < 0 {
		t.Fatalf("no conflict in %v", snap.Files)
	}
	text, err := s.JJConflictText(snap.ReadContext(context.Background()), snap.Files[at])
	if err != nil || !strings.Contains(text, "<<<<<<<") || !strings.Contains(text, "=======\n") || !strings.Contains(text, "|||||||") {
		t.Fatalf("text %q, %v", text, err)
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJWriteResult, File: snap.Files[at], Result: "both\n"})
	if slices.ContainsFunc(snap.Files, func(f File) bool { return f.JJConflict }) {
		t.Fatal("the file is still in conflict")
	}
}

func TestJJConvergeAndInterdiff(t *testing.T) {
	dir, s, _ := jjChain(t)
	op := strings.TrimSpace(jjTestRead(t, s, "op", "log", "--no-graph", "-n", "1", "-T", "self.id()"))
	runJJ(t, dir, "describe", "-r", `subject(exact:"three")`, "-m", "three here")
	runJJ(t, dir, "--at-operation", op, "metaedit", "--author", "Ann <ann@example.com>", `subject(exact:"three")`)
	snap := jjTestView(t, s)
	var versions []Commit
	for _, c := range snap.Commits {
		if c.Divergent && strings.HasPrefix(c.Subject, "three") {
			versions = append(versions, c)
		}
	}
	if len(versions) != 2 {
		t.Fatalf("divergent versions %v", versions)
	}
	if text, err := s.JJInterdiff(snap.ReadContext(context.Background()), versions[0].Hash, versions[1].Hash); err != nil || !strings.Contains(text, "+three here") || strings.Contains(text, "three.txt") {
		t.Fatalf("interdiff %q, %v", text, err)
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJConverge, Name: versions[0].ChangeID()})
	for _, c := range snap.Commits {
		if c.Divergent && c.ChangeID() == versions[0].ChangeID() {
			t.Fatalf("still divergent: %v", c)
		}
	}
}

func TestJJFilterReadsRevsetsAndBases(t *testing.T) {
	dir, s, snap := jjChain(t)
	runJJ(t, dir, "bookmark", "create", "topic", "-r", `subject(exact:"two")`)
	runJJ(t, dir, "tag", "set", "v2", "-r", `subject(exact:"two")`)
	snap = jjTestView(t, s)
	names := func(filter CommitFilter) string {
		t.Helper()
		filter.Limit = 50
		found, err := s.jjSearchCommits(snap.ReadContext(context.Background()), filter)
		if err != nil {
			t.Fatal(err)
		}
		var subjects []string
		for _, c := range found {
			subjects = append(subjects, c.Subject)
		}
		return strings.Join(subjects, ",")
	}
	if got := names(CommitFilter{Raw: `subject(exact:"two") | subject(exact:"one")`}); got != "two,one" {
		t.Fatalf("revset: %q", got)
	}
	if got := names(CommitFilter{Branch: "@", Base: "main"}); got != ",three,two,one" {
		t.Fatalf("base: %q", got)
	}
	if got := names(CommitFilter{Branch: "@", Base: "main", Walk: WalkFirstParent, NoMerges: true}); got != ",three,two,one" {
		t.Fatalf("first parent: %q", got)
	}
	if got := names(CommitFilter{Branch: "main", Base: "@", Symmetric: true}); got != ",three,two,one" {
		t.Fatalf("one side: %q", got)
	}
	// What the fields give as examples.
	for _, filter := range []CommitFilter{
		{Branch: "@~2"}, {Branch: "HEAD~2"}, {Branch: "topic"}, {Branch: "v2"}, {Branch: jjTestRead(t, s, "log", "--no-graph", "-r", "topic", "-T", "commit_id.short(8)")},
	} {
		filter.Base = "HEAD~3"
		if got := names(filter); got != "two" {
			t.Fatalf("%+v: %q", filter, got)
		}
	}
	if got := names(CommitFilter{Branch: "@", Walk: WalkMerges}); got != "" {
		t.Fatalf("merges: %q", got)
	}
}

// Git's line-ending setting is for its own checkouts: a file jj holds keeps the
// endings it has when part of it moves.
func TestJJHunkKeepsLineEndings(t *testing.T) {
	// Over the value the test environment pins.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.autocrlf")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	snap := jjTestView(t, s)
	patch := "--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+n\n"
	jjApply(t, s, snap, JJAction{Kind: JJHunkSquash, Target: snap.HeadHash, Paths: []string{"new.txt"}, Patch: patch})
	if got := jjTestRead(t, s, "file", "show", "-r", "@-", `root-file:"new.txt"`); got != "n\n" {
		t.Fatalf("the parent holds %q", got)
	}
}
