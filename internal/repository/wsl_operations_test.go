package repository

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// opsRepo is a fresh repository with a remote, in the folder TEST_OPS_DIR
// names: inside WSL, or on Windows for comparison.
type opsRepo struct {
	t            *testing.T
	ctx          context.Context
	s            *gitSession
	base, root   string
	origin, url  string
	linuxOrWinfs func(string) string
}

func newOpsRepo(t *testing.T) *opsRepo {
	parent := os.Getenv("TEST_OPS_DIR")
	if parent == "" {
		t.Skip("set TEST_OPS_DIR")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	base, err := os.MkdirTemp(parent, "lzg-ops-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveAll(base) })
	r := &opsRepo{t: t, ctx: ctx, base: base, root: filepath.Join(base, "work"), origin: filepath.Join(base, "origin.git")}
	r.linuxOrWinfs = func(p string) string {
		if _, dir, ok := WSLLocation(p); ok {
			return dir
		}
		return filepath.ToSlash(p)
	}
	r.url = r.linuxOrWinfs(r.origin)
	r.gitIn(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	r.gitIn(base, "init", "-q", "-b", "main", "work")
	for _, kv := range [][2]string{{"user.name", "Test"}, {"user.email", "test@example.invalid"}, {"commit.gpgsign", "false"}, {"tag.gpgsign", "false"}, {"core.autocrlf", "false"}} {
		r.git("config", kv[0], kv[1])
	}
	r.write("a.txt", "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n")
	r.write("b.txt", "b\n")
	r.write("dir with space/中文.txt", "中\n")
	r.git("add", "-A")
	r.git("commit", "-qm", "initial")
	r.git("remote", "add", "origin", r.url)
	r.git("push", "-q", "-u", "origin", "main")
	session, err := Opener{}.Open(ctx, r.root)
	if err != nil {
		t.Fatal(err)
	}
	r.s = session.(*gitSession)
	t.Cleanup(func() { _ = r.s.Close() })
	return r
}

func (r *opsRepo) gitIn(dir string, args ...string) string {
	r.t.Helper()
	var stderr bytes.Buffer
	cmd := GitCommand(r.ctx, dir, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, stderr.String())
	}
	return strings.TrimRight(string(out), "\n")
}
func (r *opsRepo) git(args ...string) string { r.t.Helper(); return r.gitIn(r.root, args...) }

func (r *opsRepo) write(name, data string) {
	r.t.Helper()
	path := filepath.Join(r.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		r.t.Fatal(err)
	}
}
func (r *opsRepo) read(name string) string {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(data)
}
func (r *opsRepo) commit(name, data, subject string) {
	r.t.Helper()
	r.write(name, data)
	r.git("add", "-A")
	r.git("commit", "-qm", subject)
}
func (r *opsRepo) log() string { return strings.ReplaceAll(r.git("log", "--format=%s"), "\n", ",") }
func (r *opsRepo) status() string {
	return r.git("-c", "core.quotepath=false", "status", "--porcelain")
}

func (r *opsRepo) snapshot() Snapshot {
	r.t.Helper()
	snapshot, err := r.s.Snapshot(r.ctx)
	if err != nil {
		r.t.Fatal("snapshot: ", err)
	}
	return snapshot
}
func (r *opsRepo) file(path string) File {
	r.t.Helper()
	files := r.snapshot().Files
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == path })
	if i < 0 {
		r.t.Fatalf("no changed file %q in %+v", path, files)
	}
	return files[i]
}
func (r *opsRepo) find(subject string) Commit {
	r.t.Helper()
	commits := r.snapshot().Commits
	i := slices.IndexFunc(commits, func(c Commit) bool { return c.Subject == subject })
	if i < 0 {
		r.t.Fatalf("no commit %q", subject)
	}
	return commits[i]
}

// ok reports a failed step and goes on; is compares what it left.
func (r *opsRepo) ok(step string, err error) bool {
	r.t.Helper()
	if err != nil {
		r.t.Errorf("%s: %v", step, err)
		return false
	}
	return true
}
func (r *opsRepo) is(step, got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Errorf("%s: got %q, want %q", step, got, want)
	}
}

func TestOperations(t *testing.T) {
	scenarios := []struct {
		name string
		run  func(t *testing.T, r *opsRepo)
	}{
		{"stage and commit", func(t *testing.T, r *opsRepo) {
			r.write("a.txt", "changed\n")
			r.write("new file.txt", "new\n")
			r.write("dir with space/中文.txt", "改\n")
			snapshot := r.snapshot()
			r.is("files", fmt.Sprint(len(snapshot.Files)), "3")
			r.ok("diff", func() error { _, err := r.s.Diff(r.ctx, r.file("a.txt"), DiffOptions{ContextLines: 3}); return err }())
			r.ok("diff untracked", func() error {
				_, err := r.s.Diff(r.ctx, r.file("new file.txt"), DiffOptions{ContextLines: 3})
				return err
			}())
			r.ok("stage", r.s.Stage(r.ctx, r.file("dir with space/中文.txt")))
			r.ok("unstage", r.s.Unstage(r.ctx, r.file("dir with space/中文.txt")))
			r.ok("stage all", r.s.StageAll(r.ctx))
			r.ok("unstage all", r.s.UnstageAll(r.ctx))
			r.ok("stage files", r.s.StageFiles(r.ctx, r.snapshot().Files))
			r.ok("unstage files", r.s.UnstageFiles(r.ctx, r.snapshot().Files))
			r.ok("stage again", r.s.StageAll(r.ctx))
			r.ok("commit", r.s.Commit(r.ctx, "subject 中文 \"quoted\" $x", "body\nsecond line", false))
			r.is("message", r.git("log", "-1", "--format=%B"), "subject 中文 \"quoted\" $x\n\nbody\nsecond line")
			r.ok("amend", r.s.Commit(r.ctx, "amended", "", true))
			r.is("log", r.log(), "amended,initial")
		}},
		{"discard and ignore", func(t *testing.T, r *opsRepo) {
			r.write("a.txt", "changed\n")
			r.write("junk", "x\n")
			r.write("sub/junk2", "x\n")
			r.ok("discard", r.s.Discard(r.ctx, r.file("a.txt")))
			r.ok("discard files", r.s.DiscardFiles(r.ctx, r.snapshot().Files))
			r.is("status", r.status(), "")
			r.write("ignored.log", "x\n")
			r.ok("ignore", r.s.IgnoreFile(r.ctx, r.file("ignored.log")))
			r.write("excluded.tmp", "x\n")
			r.ok("exclude", r.s.ExcludeFile(r.ctx, r.file("excluded.tmp")))
			r.is("after", r.status(), "?? .gitignore")
			r.write("junk", "x\n")
			_, err := r.s.CleanPreview(r.ctx, false)
			r.ok("clean preview", err)
			r.ok("clean", r.s.CleanWorktree(r.ctx, false, cleanList(t, r.s, false)))
			r.is("cleaned", r.status(), "?? ignored.log")
		}},
		{"partial staging", func(t *testing.T, r *opsRepo) {
			r.write("a.txt", "ONE\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nTEN\n")
			patch := r.git("diff") + "\n"
			r.ok("stage patch", r.s.ApplyCachedPatch(r.ctx, patch, false))
			r.is("staged", r.status(), "M  a.txt")
			r.ok("unstage patch", r.s.ApplyCachedPatch(r.ctx, patch, true))
			r.ok("discard patch", r.s.ApplyWorkingTreePatch(r.ctx, patch, true))
			r.is("clean", r.status(), "")
		}},
		{"branches", func(t *testing.T, r *opsRepo) {
			r.ok("create", r.s.CreateBranch(r.ctx, "feature/x", "main"))
			r.ok("checkout", r.s.CheckoutBranch(r.ctx, "feature/x"))
			r.commit("f", "f\n", "feature")
			r.ok("rename", r.s.RenameBranch(r.ctx, "feature/x", "feature/y"))
			r.ok("note", r.s.SetBranchNote(r.ctx, "feature/y", "a note\nline 2"))
			notes, err := r.s.BranchNotes(r.ctx)
			r.ok("notes", err)
			r.is("note text", notes["feature/y"], "a note\nline 2")
			r.ok("back", r.s.CheckoutBranch(r.ctx, "main"))
			_, err = r.s.BranchTips(r.ctx)
			r.ok("tips", err)
			unmerged, err := r.s.BranchUnmerged(r.ctx, "feature/y")
			r.ok("unmerged", err)
			r.is("is unmerged", fmt.Sprint(unmerged), "true")
			_, err = r.s.CompareDiff(r.ctx, "main", "feature/y", DiffOptions{ContextLines: 3})
			r.ok("compare", err)
			_, err = r.s.PreviewMerge(r.ctx, "feature/y")
			r.ok("preview merge", err)
			_, err = r.s.BranchHealth(r.ctx)
			r.ok("health", err)
			r.ok("backup", r.s.BackupBranch(r.ctx, "feature/y", "backup/y"))
			r.ok("delete", r.s.DeleteBranch(r.ctx, "feature/y", true))
			r.ok("checkout commit", r.s.CheckoutCommit(r.ctx, r.find("initial")))
			r.ok("force checkout", r.s.ForceCheckoutBranch(r.ctx, "main"))
		}},
		{"merge conflicts", func(t *testing.T, r *opsRepo) {
			r.git("switch", "-qc", "other")
			r.commit("a.txt", "theirs\n", "theirs")
			r.git("switch", "-q", "main")
			r.commit("a.txt", "ours\n", "ours")
			if r.s.MergeBranch(r.ctx, "other") == nil {
				t.Error("merge should conflict")
			}
			state, err := r.s.OperationState(r.ctx)
			r.ok("state", err)
			r.is("state type", fmt.Sprint(state.MergeMessage != ""), "true")
			_, err = r.s.ConflictStages(r.ctx, r.file("a.txt"))
			r.ok("stages", err)
			_, err = r.s.Diff(r.ctx, r.file("a.txt"), DiffOptions{ContextLines: 3})
			r.ok("conflict diff", err)
			r.ok("abort", r.s.AbortOperation(r.ctx))
			r.is("aborted", r.status(), "")
			_ = r.s.MergeBranch(r.ctx, "other")
			r.ok("resolve", r.s.ResolveConflict(r.ctx, r.file("a.txt"), false))
			r.ok("continue", r.s.ContinueOperation(r.ctx))
			r.is("merged", r.read("a.txt"), "theirs\n")
			r.is("parents", fmt.Sprint(len(strings.Fields(r.git("log", "-1", "--format=%P")))), "2")
		}},
		{"merge methods and tags", func(t *testing.T, r *opsRepo) {
			r.git("switch", "-qc", "other")
			r.commit("f", "f\n", "feature")
			r.git("switch", "-q", "main")
			r.ok("squash", r.s.MergeBranchWith(r.ctx, "other", MergeSquash))
			r.git("reset", "-q", "--hard")
			r.ok("no commit", r.s.MergeBranchWith(r.ctx, "other", MergeNoCommit))
			r.ok("abort", r.s.AbortOperation(r.ctx))
			r.ok("merge commit", r.s.MergeBranchWith(r.ctx, "other", MergeCommit))
			r.ok("tag", r.s.CreateTag(r.ctx, "v1", "HEAD", "release\nnotes", true))
			r.ok("light tag", r.s.CreateTag(r.ctx, "v2", "HEAD", "", false))
			_, err := r.s.TagDetails(r.ctx, "v1")
			r.ok("tag details", err)
			r.ok("push tag", r.s.PushTag(r.ctx, "origin", "v1"))
			r.ok("push all tags", r.s.PushAllTags(r.ctx))
			r.ok("fetch tags", r.s.FetchTags(r.ctx))
			r.ok("delete remote tag", r.s.DeleteRemoteTag(r.ctx, "origin", "v1"))
			r.ok("delete tag", r.s.DeleteTag(r.ctx, "v1"))
		}},
		{"rebase", func(t *testing.T, r *opsRepo) {
			r.git("switch", "-qc", "other")
			r.commit("a.txt", "theirs\n", "theirs")
			r.git("switch", "-q", "main")
			r.commit("m", "m\n", "main work")
			r.git("switch", "-q", "other")
			r.ok("rebase", r.s.RebaseOntoBranch(r.ctx, "main"))
			r.is("log", r.log(), "theirs,main work,initial")
			r.git("switch", "-q", "main")
			r.commit("a.txt", "ours\n", "ours")
			r.git("switch", "-q", "other")
			if r.s.RebaseOntoBranch(r.ctx, "main") == nil {
				t.Error("rebase should conflict")
			}
			r.ok("abort", r.s.AbortOperation(r.ctx))
			_ = r.s.RebaseOntoBranch(r.ctx, "main")
			r.ok("resolve", r.s.ResolveConflict(r.ctx, r.file("a.txt"), false))
			r.ok("continue", r.s.ContinueOperation(r.ctx))
			r.is("after", r.log(), "theirs,ours,main work,initial")
		}},
		{"rebase plan", func(t *testing.T, r *opsRepo) {
			r.git("switch", "-qc", "other")
			r.commit("x", "x\n", "x")
			r.commit("y", "y\n", "y")
			r.git("switch", "-q", "main")
			r.commit("m", "m\n", "m")
			r.git("switch", "-q", "other")
			plan, err := r.s.PrepareRebasePlan(r.ctx, RebasePlanOptions{TargetRef: "refs/heads/main"})
			if !r.ok("prepare", err) {
				return
			}
			var lines []string
			for _, line := range strings.Split(plan.Text, "\n") {
				if strings.HasPrefix(line, "pick ") && strings.HasSuffix(line, " x") {
					line = "drop " + strings.TrimPrefix(line, "pick ")
				}
				lines = append(lines, line)
			}
			r.ok("start", r.s.StartRebasePlan(r.ctx, plan, strings.Join(lines, "\n")))
			r.is("log", r.log(), "y,m,initial")
		}},
		{"history", func(t *testing.T, r *opsRepo) {
			for _, n := range []string{"c1", "c2", "c3", "c4", "c5"} {
				r.commit(n, n+"\n", n)
			}
			r.ok("reword head", r.s.RewordCommit(r.ctx, r.find("c5"), "c5", "body"))
			r.ok("reword", r.s.RewordCommit(r.ctx, r.find("c2"), "c2 'new' \"q\"", "line\n\nmore 中文"))
			r.ok("drop", r.s.DropCommit(r.ctx, r.find("c3")))
			r.ok("move", r.s.MoveCommit(r.ctx, r.find("c4"), MoveCommitNewer))
			r.write("c1", "fixed\n")
			r.git("add", "c1")
			r.ok("fixup", r.s.CreateFixupCommit(r.ctx, r.find("c1")))
			r.ok("apply fixups", r.s.ApplyFixupCommits(r.ctx, r.find("c1")))
			r.ok("combine", r.s.CombineCommit(r.ctx, r.find("c4"), CombineFixup))
			r.ok("set author", r.s.SetCommitAuthor(r.ctx, r.find("c1"), "Some One <some@example.invalid>"))
			r.ok("co-author", r.s.AddCommitCoAuthor(r.ctx, r.find("c1"), "Co Author <co@example.invalid>"))
			r.ok("reset author", r.s.ResetCommitAuthor(r.ctx, r.find("c1")))
			r.ok("range author", r.s.AmendCommitRange(r.ctx, []Commit{r.find("c1")}, AttributeAuthor, "R <r@example.invalid>"))
			r.ok("dates", r.s.SetCommitDates(r.ctx, []Commit{r.find("c1")}, CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: -time.Hour}))
			r.ok("revert", r.s.RevertCommit(r.ctx, r.find("c1")))
			r.ok("undo", r.s.Undo(r.ctx))
			r.ok("redo", r.s.Redo(r.ctx))
			r.ok("reset soft", r.s.ResetToCommit(r.ctx, r.find("c1"), ResetSoft))
			r.ok("reset mixed", r.s.ResetToCommit(r.ctx, r.find("c1"), ResetMixed))
			r.ok("reset hard", r.s.ResetToCommit(r.ctx, r.find("initial"), ResetHard))
			_, err := r.s.Reflog(r.ctx, 20, 0)
			r.ok("reflog", err)
		}},
		{"cherry pick and patches", func(t *testing.T, r *opsRepo) {
			r.git("switch", "-qc", "other")
			r.commit("p", "p\n", "p1")
			r.commit("q", "q\n", "p2")
			p1, p2 := r.find("p1"), r.find("p2")
			r.git("switch", "-q", "main")
			r.ok("cherry pick", r.s.CherryPickCommit(r.ctx, p1))
			r.ok("cherry pick many", r.s.CherryPickCommits(r.ctx, []Commit{p2}))
			files, err := r.s.CommitFiles(r.ctx, r.find("p1"))
			if r.ok("commit files", err) && len(files) == 1 {
				_, err = r.s.CommitFileDiff(r.ctx, r.find("p1"), files[0], DiffOptions{ContextLines: 3})
				r.ok("commit diff", err)
			}
			patch, err := r.s.CommitPatch(r.ctx, p2)
			r.ok("patch", err)
			out := filepath.Join(r.base, "patches")
			r.ok("mkdir", os.Mkdir(out, 0o755))
			paths, err := r.s.ExportPatches(r.ctx, []Commit{p2}, out)
			if r.ok("export", err) && len(paths) == 1 {
				r.git("reset", "-q", "--hard", "HEAD~1")
				data, err := os.ReadFile(paths[0])
				r.ok("read patch", err)
				r.ok("am", r.s.AmPatch(r.ctx, filepath.Base(paths[0]), data))
				r.is("am log", r.log(), "p2,p1,initial")
				r.git("reset", "-q", "--hard", "HEAD~1")
				preview, err := r.s.PreviewPatch(r.ctx, paths[0])
				if r.ok("preview file", err) {
					r.ok("apply file", r.s.ApplyPatch(r.ctx, preview))
				}
				r.git("reset", "-q", "--hard")
				r.git("clean", "-qfd")
			}
			windows := t.TempDir()
			paths, err = r.s.ExportPatches(r.ctx, []Commit{r.find("p1")}, windows)
			if r.ok("export to Windows", err) && len(paths) == 1 {
				preview, err := r.s.PreviewPatch(r.ctx, paths[0])
				if r.ok("preview from Windows", err) {
					_ = preview
				}
			}
			r.git("reset", "-q", "--hard", "HEAD~1")
			preview, err := r.s.PreviewPatchText(r.ctx, patch)
			if r.ok("preview text", err) {
				r.ok("apply text", r.s.ApplyPatch(r.ctx, preview))
			}
		}},
		{"history patch", func(t *testing.T, r *opsRepo) {
			r.write("h2", "h2\n")
			r.commit("h", "h\n", "add h")
			r.commit("i", "i\n", "add i")
			source := r.find("add h")
			patch, err := r.s.CommitPatch(r.ctx, source)
			r.ok("patch", err)
			patch = patch[strings.Index(patch, "diff --git"):]
			patch = patch[:strings.Index(patch[10:], "diff --git")+10]
			r.ok("remove", r.s.ApplyHistoryPatch(r.ctx, HistoryPatchRequest{Kind: HistoryPatchRemove, Patch: patch, SourceSHA: source.Hash,
				ExpectedHeadSHA: r.git("rev-parse", "HEAD"), ExpectedHeadRef: "refs/heads/main"}))
		}},
		{"stash", func(t *testing.T, r *opsRepo) {
			dirty := func() { r.write("a.txt", "dirty\n"); r.write("untracked 中", "u\n") }
			dirty()
			r.ok("stash", r.s.StashChanges(r.ctx, "one \"q\"", true))
			r.is("stashed", r.status(), "")
			r.ok("rename", r.s.RenameStash(r.ctx, 0, "renamed"))
			files, err := r.s.StashFiles(r.ctx, 0)
			if r.ok("files", err) && len(files) > 0 {
				_, err = r.s.StashFileDiff(r.ctx, 0, files[0], DiffOptions{ContextLines: 3})
				r.ok("file diff", err)
				r.ok("apply file", r.s.ApplyStashFile(r.ctx, 0, files[0]))
				r.git("reset", "-q", "--hard")
				r.git("clean", "-qfd")
			}
			_, err = r.s.StashDiffPatch(r.ctx, 0)
			r.ok("diff patch", err)
			r.ok("apply", r.s.ApplyStash(r.ctx, 0, false))
			r.git("reset", "-q", "--hard")
			r.git("clean", "-qfd")
			r.ok("pop", r.s.ApplyStash(r.ctx, 0, true))
			r.ok("staged", r.s.StageFiles(r.ctx, []File{r.file("a.txt")}))
			r.ok("stash staged", r.s.StashStagedChanges(r.ctx, "s"))
			r.write("b.txt", "unstaged\n")
			r.write("a.txt", "staged again\n")
			r.git("add", "a.txt")
			r.write("b.txt", "unstaged2\n")
			r.ok("stash unstaged", r.s.StashUnstagedChanges(r.ctx, "u"))
			r.ok("drop", r.s.DropStash(r.ctx, 0))
			dirty()
			r.git("add", "a.txt")
			r.ok("keep index", r.s.StashKeepingIndex(r.ctx, "k"))
			r.git("reset", "-q", "--hard")
			r.git("clean", "-qfd")
			dirty()
			r.ok("selected", r.s.StashSelectedFiles(r.ctx, "sel", r.snapshot().Files, true))
			dirty()
			r.ok("save files", r.s.SaveFilesToStash(r.ctx, "save", r.snapshot().Files))
			_, err = r.s.SaveChangesCopy(r.ctx, "copy")
			r.ok("save copy", err)
		}},
		{"remotes", func(t *testing.T, r *opsRepo) {
			other := filepath.Join(r.base, "other")
			r.gitIn(r.base, "clone", "-q", r.url, "other")
			r.gitIn(other, "config", "user.name", "O")
			r.gitIn(other, "config", "user.email", "o@example.invalid")
			r.gitIn(other, "config", "commit.gpgsign", "false")
			theirs := func(subject string) {
				r.gitIn(other, "commit", "-qm", subject, "--allow-empty")
				r.gitIn(other, "push", "-q", "origin", "HEAD")
			}
			theirs("t1")
			r.ok("fetch", r.s.Fetch(r.ctx))
			r.ok("fetch prune", r.s.FetchPrune(r.ctx))
			r.ok("fetch progress", r.s.FetchWithProgress(r.ctx, "origin", true, func(FetchProgress) {}))
			r.ok("fetch remote", r.s.FetchRemote(r.ctx, "origin"))
			r.ok("pull", r.s.Pull(r.ctx))
			theirs("t2")
			r.commit("m1", "m\n", "m1")
			r.ok("pull rebase", r.s.PullWithStrategy(r.ctx, PullRebase))
			r.ok("push", r.s.Push(r.ctx))
			r.gitIn(other, "pull", "-q", "--rebase")
			theirs("t3")
			r.commit("m2", "m\n", "m2")
			r.ok("pull merge", r.s.PullWithStrategy(r.ctx, PullMerge))
			review, err := r.s.PushReview(r.ctx)
			if r.ok("push review", err) {
				r.ok("push reviewed", r.s.PushReviewed(r.ctx, review, PushOptions{}))
			}
			r.git("commit", "-q", "--amend", "-m", "rewritten")
			r.ok("force push", r.s.ForcePushWithLease(r.ctx))
			r.ok("add remote", r.s.AddRemote(r.ctx, "second", r.url))
			r.ok("update remote", r.s.UpdateRemote(r.ctx, "second", "third", r.url))
			r.ok("remove remote", r.s.RemoveRemote(r.ctx, "third"))
			r.git("switch", "-qc", "topic")
			r.commit("t", "t\n", "topic")
			r.ok("push new branch", r.s.Push(r.ctx))
			r.ok("set upstream", r.s.SetUpstream(r.ctx, "origin", "topic", "topic"))
			r.ok("unset upstream", r.s.UnsetUpstream(r.ctx, "topic"))
			r.git("switch", "-q", "main")
			r.ok("checkout remote", r.s.CheckoutRemoteBranch(r.ctx, "origin", "topic", "topic2"))
			r.ok("fetch to local", r.s.FetchRemoteBranchToLocal(r.ctx, "origin", "topic"))
			r.ok("delete remote branch", r.s.DeleteRemoteBranch(r.ctx, "origin", "topic"))
			r.git("switch", "-q", "main")
			r.gitIn(other, "pull", "-q", "--rebase")
			theirs("t4")
			r.ok("update all", func() error { _, err := r.s.UpdateAllBranches(r.ctx); return err }())
			r.git("branch", "-f", "behind", "HEAD~1")
			r.git("branch", "-q", "-u", "origin/main", "behind")
			r.ok("fast forward", r.s.FastForwardBranch(r.ctx, "behind"))
		}},
		{"worktrees", func(t *testing.T, r *opsRepo) {
			path := filepath.Join(r.base, "tree one")
			r.ok("create", r.s.CreateWorktree(r.ctx, WorktreeCreateOptions{Path: path, Base: "main", Branch: "wt"}))
			rows, err := r.s.ListWorktrees(r.ctx)
			r.ok("list", err)
			if len(rows) == 2 {
				_, err = r.s.LoadWorktreeStatuses(r.ctx, rows)
				r.ok("statuses", err)
			} else {
				t.Errorf("worktrees: %+v", rows)
			}
			r.ok("lock", r.s.LockWorktree(r.ctx, path, "why not"))
			r.ok("unlock", r.s.UnlockWorktree(r.ctx, path))
			moved := filepath.Join(r.base, "tree two")
			r.ok("move", r.s.MoveWorktree(r.ctx, path, moved, false))
			r.ok("delete", r.s.DeleteWorktree(r.ctx, moved, true))
			_, err = r.s.PreviewPruneWorktrees(r.ctx, "now")
			r.ok("preview prune", err)
			r.ok("prune", r.s.PruneWorktrees(r.ctx, "now"))
			r.ok("sparse", r.s.SetSparseCheckout(r.ctx, r.root, []string{"dir with space"}))
			_, err = r.s.SparseCheckoutPaths(r.ctx, r.root)
			r.ok("sparse paths", err)
		}},
		{"submodules", func(t *testing.T, r *opsRepo) {
			t.Setenv("GIT_ALLOW_PROTOCOL", "file")
			t.Setenv("WSLENV", "GIT_ALLOW_PROTOCOL")
			if !r.ok("add", r.s.AddSubmodule(r.ctx, "lib", "vendor/lib", r.url)) {
				return
			}
			r.git("commit", "-qm", "add submodule")
			r.snapshot()
			r.ok("sync", r.s.SyncSubmodules(r.ctx, []string{"vendor/lib"}))
			r.ok("deinit", r.s.DeinitSubmodules(r.ctx, []string{"vendor/lib"}))
			r.ok("update", r.s.UpdateSubmodule(r.ctx, "vendor/lib"))
			r.ok("update many", r.s.UpdateSubmodules(r.ctx, []string{"vendor/lib"}, true, false))
			r.ok("set url", r.s.SetSubmoduleURL(r.ctx, "vendor/lib", r.url))
			r.git("add", "-A")
			r.git("commit", "-qm", "url", "--allow-empty")
			r.ok("delete", r.s.DeleteSubmodule(r.ctx, "vendor/lib"))
		}},
		{"bisect", func(t *testing.T, r *opsRepo) {
			for _, n := range []string{"c1", "c2", "c3", "c4"} {
				r.commit(n, n+"\n", n)
			}
			r.ok("start", r.s.BisectStart(r.ctx, "HEAD", r.find("initial").Hash))
			_, err := r.s.BisectState(r.ctx)
			r.ok("state", err)
			_, err = r.s.BisectMark(r.ctx, "good", "HEAD")
			r.ok("mark", err)
			r.ok("reset", r.s.BisectReset(r.ctx))
		}},
		{"history reading", func(t *testing.T, r *opsRepo) {
			r.commit("a.txt", "changed\n", "second")
			for step, f := range map[string]func() error{
				"blame":       func() error { _, err := r.s.BlameWorkingTreeFile(r.ctx, "a.txt"); return err },
				"blame rev":   func() error { _, err := r.s.BlameFileRevision(r.ctx, "HEAD", "dir with space/中文.txt"); return err },
				"file log":    func() error { _, err := r.s.FileCommits(r.ctx, "a.txt", 10, 0); return err },
				"line log":    func() error { _, err := r.s.LineHistory(r.ctx, "a.txt", 1, 1, nil); return err },
				"search":      func() error { _, err := r.s.SearchCommits(r.ctx, CommitFilter{Query: "second", Limit: 10}); return err },
				"authors":     func() error { _, err := r.s.Authors(r.ctx); return err },
				"contributor": func() error { _, err := r.s.ContributorSummary(r.ctx, "main"); return err },
				"languages":   func() error { _, err := r.s.LanguageStats(r.ctx); return err },
				"volume":      func() error { _, err := r.s.CodeVolume(r.ctx, "main", 0, 100); return err },
				"performance": func() error { _, err := r.s.Performance(r.ctx); return err },
				"identity":    func() error { _, _, err := r.s.UserIdentity(r.ctx); return err },
				"checkpoint": func() error {
					r.write("a.txt", "wip\n")
					snap, err := r.s.CreateCheckpoint(r.ctx, "cp")
					if err != nil {
						return err
					}
					r.git("reset", "-q", "--hard")
					return r.s.RestoreWorkSnapshot(r.ctx, snap)
				},
				"recovery": func() error {
					r.write("a.txt", "wip2\n")
					if err := r.s.Discard(r.ctx, r.file("a.txt")); err != nil {
						return err
					}
					_, err := r.s.ListFileRecovery(r.ctx)
					return err
				},
			} {
				r.ok(step, f())
			}
		}},
		{"watch", func(t *testing.T, r *opsRepo) {
			ctx, cancel := context.WithCancel(r.ctx)
			defer cancel()
			changes, err := r.s.Watch(ctx)
			if !r.ok("watch", err) {
				return
			}
			time.Sleep(2 * time.Second)
			r.write("watched", "x\n")
			select {
			case <-changes:
			case <-time.After(15 * time.Second):
				t.Error("no change reported")
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { scenario.run(t, newOpsRepo(t)) })
	}
}
