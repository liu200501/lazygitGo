package forge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The live tests write to real servers, each through the transport the app
// uses. LAZYGITGO_LIVE_FORGE names a JSON file listing throwaway projects:
//
//	[{"name": "gitea", "provider": "gitea", "repo": "/path/to/clone",
//	  "env": ["GITEA_URL=...", "GITEA_TOKEN=..."], "reviewer": ["GITEA_URL=...", "GITEA_TOKEN=..."]}]
//
// env and reviewer are the app's hosting variables; without env, gh and glab use
// their own sign-in. reviewer is a second account, for approvals. The clone can
// push to origin. A run leaves its requests and issues behind, closed or merged.
//
// The rest is optional, each the variables of another way to sign in: readOnly
// has a token that may only read, reader an account that may not merge, rejected
// a token the server does not know, anonymous none, and unreachable the address
// of no server. mayTalk says that a token of the server's that reads may still
// comment, as Bitbucket Data Center's may. local says the server is this
// computer's own and takes many calls at once.
type liveTarget struct {
	Name        string                         `json:"name"`
	Provider    repository.PullRequestProvider `json:"provider"`
	Repo        string                         `json:"repo"`
	Env         []string                       `json:"env"`
	Reviewer    []string                       `json:"reviewer"`
	ReadOnly    []string                       `json:"readOnly"`
	Reader      []string                       `json:"reader"`
	Rejected    []string                       `json:"rejected"`
	Anonymous   []string                       `json:"anonymous"`
	Unreachable []string                       `json:"unreachable"`
	MayTalk     bool                           `json:"mayTalk"`
	Local       bool                           `json:"local"`
}

func liveTargets(t *testing.T) []liveTarget {
	t.Helper()
	path := os.Getenv("LAZYGITGO_LIVE_FORGE")
	if path == "" {
		t.Skip("set LAZYGITGO_LIVE_FORGE to a list of throwaway projects")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var targets []liveTarget
	if err := json.Unmarshal(data, &targets); err != nil {
		t.Fatal(err)
	}
	return targets
}

type live struct {
	*testing.T
	ctx    context.Context
	target liveTarget
	dir    string
	// main is the project's default branch.
	main   string
	stamp  string
	client forge.Client
	// reviewer is nil without a second account.
	reviewer forge.Client
	session  repository.Session
	// noResolve is set for Forgejo, which resolves threads only on its pages.
	noResolve bool
}

func openLive(t *testing.T, target liveTarget) *live {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	t.Cleanup(cancel)
	l := &live{T: t, ctx: ctx, target: target, dir: filepath.Join(t.TempDir(), "clone"), noResolve: target.Name == "forgejo", stamp: time.Now().Format("0102-150405")}
	// A copy, so that runs do not meet in one working tree.
	if out, err := exec.Command("cp", "-R", target.Repo, l.dir).CombinedOutput(); err != nil {
		t.Fatalf("copy the clone: %v: %s", err, out)
	}
	l.session = l.sign(target.Env)
	l.client = forge.NewCLIClient(l.session.(forge.CommandRunner))
	if len(target.Reviewer) > 0 {
		l.reviewer = l.open(target.Reviewer)
	}
	l.git("fetch", "-q", "origin")
	l.main = strings.TrimPrefix(l.git("rev-parse", "--abbrev-ref", "origin/HEAD"), "origin/")
	l.git("checkout", "-q", "-B", l.main, "origin/"+l.main)
	return l
}

// sign opens the clone with the hosting variables of one way to sign in.
func (l *live) sign(env []string) repository.Session {
	l.Helper()
	session, err := (repository.Opener{}).Open(l.ctx, l.dir)
	l.must("open the clone", err)
	session.(interface {
		SetHostingEnvironment(repository.PullRequestProvider, []string)
	}).SetHostingEnvironment(l.target.Provider, env)
	return session
}

func (l *live) open(env []string) forge.Client {
	l.Helper()
	return forge.NewCLIClient(l.sign(env).(forge.CommandRunner))
}

func (l *live) git(args ...string) string {
	l.Helper()
	cmd := exec.CommandContext(l.ctx, "git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = l.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		l.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (l *live) write(path, text string) {
	l.Helper()
	path = filepath.Join(l.dir, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		l.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		l.Fatal(err)
	}
}

func (l *live) commit(message string) string {
	l.Helper()
	l.git("add", "-A")
	l.git("commit", "-q", "-m", message)
	return l.git("rev-parse", "HEAD")
}

// eventually waits for a server that settles what was written in its own time.
func (l *live) eventually(what string, ok func() (bool, string)) {
	l.Helper()
	last := ""
	for range 20 {
		done, state := ok()
		if done {
			return
		}
		last = state
		time.Sleep(1500 * time.Millisecond)
	}
	l.Fatalf("%s did not happen: %s", what, last)
}

func (l *live) must(what string, err error) {
	l.Helper()
	if err != nil {
		l.Fatalf("%s: %v", what, err)
	}
}

func (l *live) detail(r forge.ChangeRequest) forge.Detail {
	l.Helper()
	d, err := l.client.Get(l.ctx, r)
	l.must("read the request", err)
	return d
}

func (l *live) standing(r forge.ChangeRequest) forge.Standing {
	l.Helper()
	var standing forge.Standing
	l.eventually("the server's check of the merge", func() (bool, string) {
		var err error
		standing, err = l.client.Standing(l.ctx, r)
		l.must("standing", err)
		merge, _ := standing.Offer(forge.ActionMerge)
		return merge.Blocked != forge.BlockedChecking, merge.Blocked
	})
	return standing
}

// offered says the action can run now.
func (l *live) offered(r forge.ChangeRequest, kind forge.ActionKind, blocked string) {
	l.Helper()
	l.eventually(fmt.Sprintf("offer %s (blocked %q)", kind, blocked), func() (bool, string) {
		offer, ok := l.standing(r).Offer(kind)
		return ok && offer.Blocked == blocked, fmt.Sprintf("offered %v, blocked %q", ok, offer.Blocked)
	})
}

func (l *live) perform(r forge.ChangeRequest, action forge.Action) {
	l.Helper()
	l.must(string(action.Kind), l.client.Perform(l.ctx, r, action))
}

func (l *live) find(query forge.Query, number int) (forge.ChangeRequest, bool) {
	l.Helper()
	items, err := l.client.Search(l.ctx, query, 50)
	l.must(fmt.Sprintf("search %+v", query), err)
	i := slices.IndexFunc(items, func(r forge.ChangeRequest) bool { return r.Number == number })
	if i < 0 {
		return forge.ChangeRequest{}, false
	}
	return items[i], true
}

func (l *live) found(query forge.Query, number int) forge.ChangeRequest {
	l.Helper()
	var item forge.ChangeRequest
	l.eventually(fmt.Sprintf("finding #%d by %+v", number, query), func() (bool, string) {
		var ok bool
		item, ok = l.find(query, number)
		return ok, "not listed"
	})
	return item
}

func (l *live) discussion(r forge.ChangeRequest, body string) (forge.Discussion, bool) {
	l.Helper()
	for _, d := range l.detail(r).Discussions {
		if strings.Contains(d.Body, body) {
			return d, true
		}
	}
	return forge.Discussion{}, false
}

func (l *live) discussed(r forge.ChangeRequest, body string) forge.Discussion {
	l.Helper()
	var d forge.Discussion
	l.eventually("comment "+body, func() (bool, string) {
		var ok bool
		d, ok = l.discussion(r, body)
		return ok, "not in the conversation"
	})
	return d
}

func (l *live) mutate(r forge.ChangeRequest, mutation forge.Mutation) {
	l.Helper()
	l.must(string(mutation.Kind), l.client.Mutate(l.ctx, r, mutation))
}

func (l *live) lineTarget(d forge.Detail, path, previous string, oldLine, newLine int) forge.LineTarget {
	return forge.LineTarget{Path: path, PreviousPath: previous, OldLine: oldLine, NewLine: newLine,
		BaseSHA: d.BaseSHA, StartSHA: d.StartSHA, HeadSHA: d.HeadSHA}
}

const liveText = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"

// base puts the files the request changes on main, unless they are there and no
// earlier run merged its changes to them.
func (l *live) base() {
	l.Helper()
	_, missing := os.Stat(filepath.Join(l.dir, "live/lines.txt"))
	if missing == nil {
		_, missing = os.Stat(filepath.Join(l.dir, "live/old name.txt"))
	}
	_, unmerged := os.Stat(filepath.Join(l.dir, "live/added.txt"))
	if missing == nil && unmerged != nil {
		return
	}
	l.git("rm", "-rq", "--ignore-unmatch", "live")
	l.write("live/lines.txt", liveText)
	l.write("live/old name.txt", "moved\n"+liveText)
	l.write("live/gone.txt", "gone\n")
	l.commit("Files the live tests change")
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+l.main)
	l.git("fetch", "-q", "origin")
}

func (l *live) branch(name, file, text string) string {
	l.Helper()
	l.git("checkout", "-q", "-B", name, "origin/"+l.main)
	l.write(file, text)
	l.commit("Change " + file)
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+name)
	return name
}

func (l *live) onServer(branch string) bool {
	// Git also says where it was redirected to.
	return strings.Contains(l.git("ls-remote", "--heads", "origin", "refs/heads/"+branch), "\trefs/heads/"+branch)
}

func (l *live) create(source, title string, draft bool) forge.ChangeRequest {
	l.Helper()
	options, err := l.client.CreateOptions(l.ctx)
	l.must("create options", err)
	if options.DefaultTarget != l.main {
		l.Fatalf("default target = %q", options.DefaultTarget)
	}
	var created forge.ChangeRequest
	created, err = l.client.Create(l.ctx, forge.NewRequest{Source: source, Target: l.main, Title: title,
		Body: "First line — 说明 ✓\n\n- [ ] a task\n\n`code` & <b>html</b>", Draft: draft})
	l.must("create", err)
	if created.Number <= 0 || created.URL == "" || created.Draft != draft || created.Author == "" {
		l.Fatalf("created = %+v", created)
	}
	return created
}

func TestLiveRequests(t *testing.T) {
	for _, target := range liveTargets(t) {
		if target.Provider == repository.PullRequestGerrit {
			continue
		}
		t.Run(target.Name, func(t *testing.T) {
			t.Parallel()
			liveSteps(t, target, []liveStep{{"review", (*live).review}, {"merge", (*live).merges}, {"conflict", (*live).conflict},
				{"issues", (*live).issues}, {"texts", (*live).texts}, {"lines", (*live).lines}, {"refused", (*live).refused}, {"files", (*live).files}})
		})
	}
}

type liveStep struct {
	name string
	run  func(*live)
}

// liveSteps runs each step in a clone of its own, and on a local server all of
// them at once.
func liveSteps(t *testing.T, target liveTarget, steps []liveStep) {
	openLive(t, target).base()
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if target.Local {
				t.Parallel()
			}
			step.run(openLive(t, target))
		})
	}
}

// advance adds a commit to the target branch, on top of what is there.
func (l *live) advance(file, text, message string) string {
	l.Helper()
	for range 5 {
		l.git("fetch", "-q", "origin", l.main)
		l.git("checkout", "-q", "-B", "advance", "FETCH_HEAD")
		l.write(file, text)
		commit := l.commit(message)
		push := exec.CommandContext(l.ctx, "git", "push", "-q", "origin", "HEAD:refs/heads/"+l.main)
		push.Dir = l.dir
		if out, err := push.CombinedOutput(); err == nil {
			return commit
		} else {
			l.Logf("push again: %s", out)
		}
	}
	l.Fatal("the target branch never stood still")
	return ""
}

func (l *live) at(t *testing.T) *live {
	next := *l
	next.T = t
	return &next
}

// review opens a request, reads all of it, and discusses, finds and closes it.
func (l *live) review() {
	branch := "live/" + l.stamp + "/review #1"
	branch = strings.ReplaceAll(branch, " ", "-")
	l.git("checkout", "-q", "-B", branch, "origin/"+l.main)
	l.write("live/lines.txt", strings.Replace(strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1), "nine\n", "", 1))
	l.git("mv", "live/old name.txt", "live/new 名字.txt")
	l.git("rm", "-q", "live/gone.txt")
	l.write("live/added.txt", "added\n")
	head := l.commit("Review " + l.stamp + "\n\nWith a body.")
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+branch)

	title := "Live " + l.stamp + " \"quoted\" & 标题"
	r := l.create(branch, title, true)
	l.offered(r, forge.ActionMerge, forge.BlockedDraft)
	l.perform(r, forge.Action{Kind: forge.ActionReady})
	l.offered(r, forge.ActionMerge, "")
	l.offered(r, forge.ActionDraft, "")
	l.perform(r, forge.Action{Kind: forge.ActionDraft})
	l.offered(r, forge.ActionReady, "")
	l.perform(r, forge.Action{Kind: forge.ActionReady})
	l.offered(r, forge.ActionDraft, "")

	viewer := l.standing(r).Viewer
	if viewer == "" || !strings.EqualFold(viewer, r.Author) {
		l.Errorf("viewer = %q, author %q", viewer, r.Author)
	}
	facets, err := l.client.Facets(l.ctx)
	l.must("facets", err)
	if !strings.EqualFold(facets.Viewer, viewer) || !slices.Contains(facets.People, viewer) {
		l.Errorf("facets = %+v, viewer %q", facets, viewer)
	}

	d := l.detail(r)
	if d.HeadSHA != head || !strings.Contains(d.Description, "说明 ✓") || len(d.Commits) != 1 || !strings.HasPrefix(d.Commits[0].Title, "Review") {
		l.Errorf("detail = head %q (want %s), description %q, commits %+v", d.HeadSHA, head, d.Description, d.Commits)
	}
	files := map[string]forge.ChangedFile{}
	for _, f := range d.Files {
		files[f.Path] = f
	}
	if f := files["live/lines.txt"]; !strings.Contains(f.Patch, "+TWO "+l.stamp) || f.Additions != 1 || f.Deletions != 2 {
		l.Errorf("changed file = %+v", f)
	}
	if f := files["live/new 名字.txt"]; f.PreviousPath != "live/old name.txt" || f.Status != "Renamed" || f.Truncated {
		l.Errorf("renamed file = %+v of %+v", f, d.Files)
	}
	if f := files["live/gone.txt"]; f.Status != "Removed" && f.Status != "Deleted" {
		l.Errorf("deleted file = %+v", f)
	}
	if len(d.Files) != 4 {
		l.Errorf("%d files: %+v", len(d.Files), d.Files)
	}
	for path, want := range map[string]string{"live/new 名字.txt": "moved", "live/lines.txt": "TWO " + l.stamp} {
		text, err := l.client.(forge.FileReader).FileAt(l.ctx, path, d.HeadSHA)
		if err != nil || !strings.Contains(text, want) {
			l.Errorf("%s at the head = %q, %v", path, text, err)
		}
	}

	// The conversation.
	body := "General **" + l.stamp + "** 评论\n\n@nobody-here <i>x</i>"
	l.mutate(r, forge.Mutation{Kind: forge.MutationComment, Body: body, HeadSHA: d.HeadSHA})
	general := l.discussed(r, "General **"+l.stamp)
	if general.Body != body || !strings.EqualFold(general.Author, viewer) || general.CommentID == "" {
		l.Errorf("comment = %+v", general)
	}
	l.mutate(r, forge.Mutation{Kind: forge.MutationDelete, Discussion: general})
	l.eventually("deleting the comment", func() (bool, string) {
		_, ok := l.discussion(r, "General **"+l.stamp)
		return !ok, "it is still there"
	})

	// A line added, one removed, one unchanged, and one in a renamed file.
	for _, at := range []struct {
		name, path, previous string
		old, new, wantLine   int
		oldSide              bool
	}{
		{"added", "live/lines.txt", "", 0, 2, 2, false},
		{"removed", "live/lines.txt", "", 9, 0, 9, true},
		{"unchanged", "live/lines.txt", "", 3, 3, 3, false},
	} {
		text := "Line " + at.name + " " + l.stamp
		l.mutate(r, forge.Mutation{Kind: forge.MutationLineComment, Body: text, HeadSHA: d.HeadSHA,
			Line: l.lineTarget(d, at.path, at.previous, at.old, at.new)})
		thread := l.discussed(r, text)
		if thread.Path != at.path || thread.Line != at.wantLine || thread.OldSide != at.oldSide || thread.Resolvable == l.noResolve {
			l.Errorf("comment on the %s line = %+v", at.name, thread)
		}
	}
	added := "Line added " + l.stamp
	thread := l.discussed(r, added)
	l.mutate(r, forge.Mutation{Kind: forge.MutationReply, Body: "Reply " + l.stamp, Discussion: thread, HeadSHA: d.HeadSHA})
	l.eventually("the reply", func() (bool, string) {
		thread, _ = l.discussion(r, added)
		return slices.ContainsFunc(thread.Replies, func(c forge.Comment) bool { return c.Body == "Reply "+l.stamp }), fmt.Sprintf("%+v", thread)
	})
	if !l.noResolve {
		for _, resolved := range []bool{true, false} {
			l.mutate(r, forge.Mutation{Kind: forge.MutationResolve, Discussion: thread, Resolved: resolved})
			l.eventually(fmt.Sprintf("resolved = %v", resolved), func() (bool, string) {
				thread, _ = l.discussion(r, added)
				return thread.Resolved == resolved, fmt.Sprintf("%+v", thread)
			})
		}
	}
	// A comment on a line goes without the others.
	removed := l.discussed(r, "Line removed "+l.stamp)
	l.mutate(r, forge.Mutation{Kind: forge.MutationDelete, Discussion: removed})
	l.eventually("deleting the line comment", func() (bool, string) {
		_, ok := l.discussion(r, "Line removed "+l.stamp)
		return !ok, "it is still there"
	})
	l.discussed(r, added)

	// Finding it. GitHub's search follows its writes within a minute.
	today := time.Now().Format("2006-01-02")
	for _, query := range []forge.Query{
		{State: forge.FilterOpen},
		{State: forge.FilterOpen, SourceBranch: branch},
		{State: forge.FilterOpen, Author: viewer, TargetBranch: l.main},
		{State: forge.FilterOpen, UpdatedAfter: today, UpdatedBefore: today},
		{State: forge.FilterAll, Text: l.stamp, Draft: forge.DraftExclude},
		{State: forge.FilterOpen, OrderBy: forge.SortCreated, Sort: forge.SortDescending},
	} {
		if got := l.found(query, r.Number); got.Title != title || got.State != forge.StateOpen || got.Draft || got.SourceBranch != branch {
			l.Errorf("%+v found %+v", query, got)
		}
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	for _, query := range []forge.Query{
		{State: forge.FilterOpen, Author: "nobody-here"},
		{State: forge.FilterOpen, UpdatedBefore: yesterday},
		{State: forge.FilterMerged, SourceBranch: branch},
		{State: forge.FilterOpen, SourceBranch: branch, Draft: forge.DraftOnly},
	} {
		if items, err := l.client.Search(l.ctx, query, 50); err == nil {
			if slices.ContainsFunc(items, func(item forge.ChangeRequest) bool { return item.Number == r.Number }) {
				l.Errorf("%+v found the request", query)
			}
		} else if query.Author == "" {
			l.Errorf("%+v: %v", query, err)
		}
	}

	if l.reviewer != nil {
		l.must("approve", l.reviewer.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationApprove, HeadSHA: d.HeadSHA}))
		l.eventually("the approval", func() (bool, string) {
			d := l.detail(r)
			return slices.ContainsFunc(d.Side.Reviewers, func(p forge.Reviewer) bool { return p.Approved }), fmt.Sprintf("%+v", d.Side.Reviewers)
		})
		reviewer, err := l.reviewer.Standing(l.ctx, r)
		l.must("the reviewer's standing", err)
		l.found(forge.Query{State: forge.FilterOpen, Reviewer: reviewer.Viewer}, r.Number)
	} else {
		offer, _ := l.standing(r).Offer(forge.ActionApprove)
		if err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationApprove, HeadSHA: d.HeadSHA}); (err == nil) != (offer.Blocked == "") {
			l.Errorf("approving is blocked by %q, and the server says %v", offer.Blocked, err)
		}
	}

	l.perform(r, forge.Action{Kind: forge.ActionClose})
	l.found(forge.Query{State: forge.FilterClosed, SourceBranch: branch}, r.Number)
	l.offered(r, forge.ActionReopen, "")
	l.perform(r, forge.Action{Kind: forge.ActionReopen})
	l.offered(r, forge.ActionClose, "")
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	l.git("push", "-q", "origin", "--delete", "refs/heads/"+branch)
}

func (l *live) merges() {
	first := l.create(l.branch("live/"+l.stamp+"/methods", "live/methods-"+l.stamp+".txt", "x\n"), "Live methods "+l.stamp, false)
	methods := l.standing(first).Methods
	if len(methods) == 0 {
		l.Fatal("no way to merge")
	}
	for i, method := range methods {
		l.Run(string(method), func(t *testing.T) {
			l := l.at(t)
			branch := "live/" + l.stamp + "/" + string(method)
			file := "live/" + l.stamp + "-" + string(method) + ".txt"
			r := first
			if i > 0 {
				r = l.create(l.branch(branch, file, "first\n"), "Live "+string(method)+" "+l.stamp, false)
			} else {
				branch, file = "live/"+l.stamp+"/methods", "live/methods-"+l.stamp+".txt"
			}
			l.offered(r, forge.ActionMerge, "")
			stale := l.standing(r).Head

			// The branch moves after the page was read: the merge must refuse.
			l.git("checkout", "-q", branch)
			l.write(file, "second\n")
			head := l.commit("Change it again")
			l.git("push", "-q", "origin", "HEAD:refs/heads/"+branch)
			l.eventually("the new head", func() (bool, string) {
				got := l.standing(r).Head
				return got == head, got
			})
			err := l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionMerge, Method: method, ExpectedHead: stale})
			if err == nil {
				t.Fatal("merged a commit that was not the one looked at")
			}
			l.Logf("a stale merge says: %v", err)
			l.offered(r, forge.ActionMerge, "")

			message := "Merged " + string(method) + " " + l.stamp + "\n\nWhy, in 中文."
			remove := l.standing(r).CanDeleteBranch
			l.perform(r, forge.Action{Kind: forge.ActionMerge, Method: method, ExpectedHead: head, Message: message, DeleteBranch: remove})
			l.found(forge.Query{State: forge.FilterMerged, SourceBranch: branch}, r.Number)
			if state := l.detail(r).State; state != forge.StateMerged {
				l.Errorf("state = %q", state)
			}
			if offer, ok := l.standing(r).Offer(forge.ActionMerge); ok {
				l.Errorf("a merged request offers %+v", offer)
			}
			l.git("fetch", "-q", "origin", l.main)
			if got := l.git("show", "FETCH_HEAD:"+file); got != "second" {
				l.Errorf("main has %q", got)
			}
			if method != forge.MergeRebase {
				if got := l.git("log", "-1", "--format=%B", "FETCH_HEAD"); !strings.HasPrefix(got, "Merged "+string(method)+" "+l.stamp) || !strings.Contains(got, "Why, in 中文.") {
					// GitLab lands a squash commit under a merge commit.
					if second := l.git("log", "-3", "--format=%B", "FETCH_HEAD"); !strings.Contains(second, "Merged "+string(method)+" "+l.stamp) {
						l.Errorf("message = %q", got)
					}
				}
			}
			if remove {
				l.eventually("deleting the branch", func() (bool, string) { return !l.onServer(branch), "it is still there" })
			}
		})
	}
}

func (l *live) conflict() {
	name := "live/" + l.stamp + "/conflict"
	l.branch(name, "live/clash.txt", "theirs "+l.stamp+"\n")
	l.advance("live/clash.txt", "ours "+l.stamp+"\n", "Clash")
	r := l.create(name, "Live conflict "+l.stamp, false)
	l.offered(r, forge.ActionMerge, forge.BlockedConflicts)
	err := l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeCommit, ExpectedHead: l.standing(r).Head})
	if err == nil {
		l.Error("a request in conflict was merged")
	}
	l.Logf("merging a conflict says: %v", err)
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	l.git("push", "-q", "origin", "--delete", "refs/heads/"+name)
}

func (l *live) issues() {
	if !forge.HasIssues(l.provider()) {
		l.Skip("this host has no issues in the app")
	}
	client := l.client.(forge.IssueClient)
	before, err := client.CountIssues(l.ctx, forge.IssueQuery{})
	l.must("count issues", err)
	title := "Live issue " + l.stamp + " & 问题"
	issue, err := client.CreateIssue(l.ctx, title, "Body 正文\n\n- [ ] task")
	l.must("create an issue", err)
	if issue.Number <= 0 {
		l.Fatalf("created = %+v", issue)
	}
	listed := func(state forge.StateFilter, text string) (bool, string) {
		items, _, err := client.ListIssues(l.ctx, forge.IssueQuery{State: state, Text: text}, 50)
		l.must("list issues", err)
		return slices.ContainsFunc(items, func(i forge.Issue) bool { return i.Number == issue.Number && i.Title == title }), "not listed"
	}
	l.eventually("listing the issue", func() (bool, string) { return listed(forge.FilterOpen, "") })
	l.eventually("finding the issue", func() (bool, string) { return listed(forge.FilterOpen, l.stamp) })
	l.eventually("counting the issue", func() (bool, string) {
		after, err := client.CountIssues(l.ctx, forge.IssueQuery{})
		l.must("count issues", err)
		// Another step may open and close one meanwhile.
		return after.Open > before.Open || after.Closed > before.Closed, fmt.Sprintf("%+v, before %+v", after, before)
	})
	l.must("comment on the issue", client.CommentIssue(l.ctx, issue, "Issue comment 评论"))
	var comment forge.Discussion
	read := func() forge.IssueDetail {
		d, err := client.GetIssue(l.ctx, issue)
		l.must("read the issue", err)
		return d
	}
	l.eventually("the issue's comment", func() (bool, string) {
		d := read()
		i := slices.IndexFunc(d.Comments, func(c forge.Discussion) bool { return c.Body == "Issue comment 评论" })
		if i < 0 {
			return false, fmt.Sprintf("%+v", d.Comments)
		}
		comment = d.Comments[i]
		return strings.Contains(d.Issue.Body, "正文") && d.Viewer != "", fmt.Sprintf("%+v", d)
	})
	l.must("delete the issue's comment", client.DeleteIssueComment(l.ctx, issue, comment))
	l.eventually("deleting the issue's comment", func() (bool, string) {
		return !slices.ContainsFunc(read().Comments, func(c forge.Discussion) bool { return c.Body == "Issue comment 评论" }), "it is still there"
	})
	for _, open := range []bool{false, true, false} {
		l.must("set the issue's state", client.SetIssueOpen(l.ctx, issue, open))
		state := forge.FilterClosed
		if open {
			state = forge.FilterOpen
		}
		l.eventually(fmt.Sprintf("open = %v", open), func() (bool, string) { return listed(state, "") })
	}
}

// TestLiveGerrit pushes for review the way the app does, then reviews.
func TestLiveGerrit(t *testing.T) {
	for _, target := range liveTargets(t) {
		if target.Provider != repository.PullRequestGerrit {
			continue
		}
		t.Run(target.Name, func(t *testing.T) { openLive(t, target).gerrit() })
	}
}

func (l *live) changeID() string {
	l.Helper()
	return "I" + l.git("hash-object", "-t", "tree", "/dev/null")[:20] + fmt.Sprintf("%020x", time.Now().UnixNano())
}

// send commits what was written and pushes it for review the way the app does.
func (l *live) send(message, id string, amend bool) string {
	l.Helper()
	push := l.session.(repository.ReviewPushSession)
	l.git("add", "-A")
	args := []string{"commit", "-q", "-m", message + "\n\nChange-Id: " + id}
	if amend {
		args = append(args, "--amend")
	}
	l.git(args...)
	review, err := push.ReviewPush(l.ctx, "origin", l.main)
	l.must("read the push", err)
	if review.Total != 1 || !review.Commits[0].ChangeID {
		l.Fatalf("push = %+v", review)
	}
	l.must("push for review", push.PushForReview(l.ctx, review))
	return review.Head
}

// push sends a change and finds it.
func (l *live) push(title, id string, amend bool) forge.ChangeRequest {
	l.Helper()
	l.send(title+"\n\nBody 正文", id, amend)
	var r forge.ChangeRequest
	l.eventually("the change", func() (bool, string) {
		items, err := l.client.Search(l.ctx, forge.Query{State: forge.FilterOpen, Text: id}, 5)
		l.must("search", err)
		if len(items) == 1 {
			r = items[0]
		}
		return len(items) == 1, fmt.Sprintf("%+v", items)
	})
	return r
}

func (l *live) gerrit() {
	if _, err := os.Stat(filepath.Join(l.dir, "live/lines.txt")); err != nil {
		l.base()
	}
	id := l.changeID()
	send := func(text string, amend bool) string {
		l.Helper()
		l.write("live/lines.txt", text)
		return l.send("Live "+l.stamp+" 标题\n\nBody 正文", id, amend)
	}
	l.git("checkout", "-q", "-B", "topic", "origin/"+l.main)
	current, _ := os.ReadFile(filepath.Join(l.dir, "live/lines.txt"))
	first, _, _ := strings.Cut(string(current), "\n")
	text := strings.Replace(liveText, "one\n", first+"\n", 1)
	stale := send(strings.Replace(text, "two\n", "TWO "+l.stamp+"\n", 1), false)

	var r forge.ChangeRequest
	l.eventually("the change", func() (bool, string) {
		items, err := l.client.Search(l.ctx, forge.Query{State: forge.FilterOpen, Text: l.stamp}, 50)
		l.must("search", err)
		if len(items) == 1 {
			r = items[0]
		}
		return len(items) == 1, fmt.Sprintf("%+v", items)
	})
	today := time.Now().Format("2006-01-02")
	l.found(forge.Query{State: forge.FilterOpen, UpdatedAfter: today, UpdatedBefore: today}, r.Number)
	if _, ok := l.find(forge.Query{State: forge.FilterOpen, UpdatedBefore: time.Now().AddDate(0, 0, -1).Format("2006-01-02")}, r.Number); ok {
		l.Error("found among those of yesterday")
	}
	l.offered(r, forge.ActionMerge, forge.BlockedApprovals)
	d := l.detail(r)
	if d.HeadSHA != stale || len(d.Files) == 0 {
		l.Errorf("detail = %+v", d)
	}

	l.mutate(r, forge.Mutation{Kind: forge.MutationComment, Body: "General " + l.stamp + " 评论", HeadSHA: d.HeadSHA})
	l.discussed(r, "General "+l.stamp)
	l.say(r)
	if err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationComment, Body: strings.Repeat("x", 20000), HeadSHA: d.HeadSHA}); err == nil || !strings.Contains(err.Error(), "size exceeds limit") {
		l.Errorf("a comment that is too long says: %v", err)
	}
	for name, at := range map[string][2]int{"added": {0, 2}, "removed": {2, 0}, "unchanged": {5, 5}} {
		body := "Line " + name + " " + l.stamp
		l.mutate(r, forge.Mutation{Kind: forge.MutationLineComment, Body: body, Line: l.lineTarget(d, "live/lines.txt", "", at[0], at[1])})
		thread := l.discussed(r, body)
		if thread.Path != "live/lines.txt" || thread.Line != max(at[1], at[0]) || thread.OldSide != (name == "removed") || !thread.Resolvable || thread.Resolved {
			l.Errorf("comment on the %s line = %+v", name, thread)
		}
	}
	added := "Line added " + l.stamp
	thread := l.discussed(r, added)
	l.mutate(r, forge.Mutation{Kind: forge.MutationReply, Body: "Reply " + l.stamp, Discussion: thread})
	for _, resolved := range []bool{true, false, true} {
		thread = l.discussed(r, added)
		l.mutate(r, forge.Mutation{Kind: forge.MutationResolve, Discussion: thread, Resolved: resolved})
		l.eventually(fmt.Sprintf("resolved = %v", resolved), func() (bool, string) {
			thread, _ = l.discussion(r, added)
			return thread.Resolved == resolved && len(thread.Replies) > 0, fmt.Sprintf("%+v", thread)
		})
	}

	for _, step := range []struct{ do, then forge.ActionKind }{
		{forge.ActionDraft, forge.ActionReady}, {forge.ActionReady, forge.ActionDraft},
		{forge.ActionClose, forge.ActionReopen}, {forge.ActionReopen, forge.ActionClose},
	} {
		l.offered(r, step.do, "")
		l.perform(r, forge.Action{Kind: step.do})
		l.offered(r, step.then, "")
	}

	// A new patch set: what was read before it can be neither approved nor merged.
	head := send(strings.Replace(text, "two\n", "TWO again "+l.stamp+"\n", 1), true)
	l.eventually("the new patch set", func() (bool, string) { got := l.standing(r).Head; return got == head, got })
	approver := l.client
	if l.reviewer != nil {
		approver = l.reviewer
	}
	l.must("approve", approver.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationApprove, HeadSHA: head}))
	// The project asks for every thread to be resolved, as Gerrit's own does.
	l.offered(r, forge.ActionMerge, forge.BlockedDiscussions)
	for _, name := range []string{"removed", "unchanged"} {
		l.mutate(r, forge.Mutation{Kind: forge.MutationResolve, Discussion: l.discussed(r, "Line "+name+" "+l.stamp), Resolved: true})
	}
	l.offered(r, forge.ActionMerge, "")
	err := l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeCommit, ExpectedHead: stale})
	if err == nil {
		l.Fatal("submitted a patch set that was not the one looked at")
	}
	l.Logf("a stale submit says: %v", err)
	l.perform(r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeCommit, ExpectedHead: head})
	l.found(forge.Query{State: forge.FilterMerged}, r.Number)
	if err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationComment, Body: " "}); err == nil || errors.Is(err, context.Canceled) {
		l.Errorf("an empty comment: %v", err)
	}
}

// TestLiveBitbucket makes a request through Data Center's own API, as its own
// page would, and checks what the app reads of it.
func TestLiveBitbucket(t *testing.T) {
	for _, target := range liveTargets(t) {
		if target.Provider != repository.PullRequestBitbucket {
			continue
		}
		t.Run(target.Name, func(t *testing.T) { openLive(t, target).bitbucket() })
	}
}

// bitbucketAPI sends a call to the repository's REST address as env's account.
func (l *live) bitbucketAPI(env []string, method, path string, body, out any) {
	l.Helper()
	values := map[string]string{}
	for _, pair := range env {
		name, value, _ := strings.Cut(pair, "=")
		values[name] = value
	}
	project, name, _ := strings.Cut(values["BITBUCKET_REPO"], "/")
	data, err := json.Marshal(body)
	l.must("encode", err)
	request, err := http.NewRequestWithContext(l.ctx, method,
		values["BITBUCKET_URL"]+"/rest/api/latest/projects/"+project+"/repos/"+name+path, bytes.NewReader(data))
	l.must("request", err)
	request.Header.Set("Authorization", "Bearer "+values["BITBUCKET_TOKEN"])
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	l.must(path, err)
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	l.must(path, err)
	if response.StatusCode >= 300 {
		l.Fatalf("%s %s: %s: %s", method, path, response.Status, answer)
	}
	if out != nil {
		l.must("decode", json.Unmarshal(answer, out))
	}
}

func (l *live) bitbucket() {
	l.base()
	me, reviewer := l.target.Env, l.target.Reviewer
	branch := "live/" + l.stamp + "/review-#1"
	l.git("checkout", "-q", "-B", branch, "origin/"+l.main)
	l.write("live/lines.txt", strings.Replace(strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1), "nine\n", "", 1))
	l.git("mv", "live/old name.txt", "live/new 名字.txt")
	l.git("rm", "-q", "live/gone.txt")
	l.write("live/added.txt", "added\n")
	head := l.commit("Review " + l.stamp)
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+branch)

	title := "Live " + l.stamp + " & 标题"
	var made struct{ ID, Version int }
	l.bitbucketAPI(me, "POST", "/pull-requests", map[string]any{"title": title, "description": "说明 ✓",
		"fromRef": map[string]string{"id": "refs/heads/" + branch}, "toRef": map[string]string{"id": "refs/heads/" + l.main},
		"reviewers": []any{map[string]any{"user": map[string]string{"name": "lgreviewer"}}}}, &made)
	path := fmt.Sprintf("/pull-requests/%d", made.ID)
	var comment struct{ ID int }
	l.bitbucketAPI(reviewer, "POST", path+"/comments", map[string]any{"text": "General " + l.stamp + " 评论"}, &comment)
	l.bitbucketAPI(me, "POST", path+"/comments", map[string]any{"text": "Reply " + l.stamp, "parent": map[string]int{"id": comment.ID}}, nil)
	line := func(name string, number int, lineType, fileType string) {
		l.bitbucketAPI(reviewer, "POST", path+"/comments", map[string]any{"text": "Line " + name + " " + l.stamp, "anchor": map[string]any{
			"path": "live/lines.txt", "line": number, "lineType": lineType, "fileType": fileType, "diffType": "EFFECTIVE"}}, nil)
	}
	line("added", 2, "ADDED", "TO")
	line("removed", 9, "REMOVED", "FROM")

	r := l.found(forge.Query{State: forge.FilterOpen}, made.ID)
	if r.Title != title || r.SourceBranch != branch || r.TargetBranch != l.main || r.Author != "lgtest" || r.URL == "" || r.Draft {
		l.Errorf("request = %+v", r)
	}
	today, yesterday := time.Now().Format("2006-01-02"), time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	for _, query := range []forge.Query{
		{State: forge.FilterOpen, SourceBranch: branch}, {State: forge.FilterOpen, TargetBranch: l.main},
		{State: forge.FilterOpen, SourceBranch: branch, TargetBranch: l.main},
		{State: forge.FilterOpen, Author: "lgtest", Reviewer: "lgreviewer"}, {State: forge.FilterAll, Text: l.stamp},
		{State: forge.FilterOpen, Draft: forge.DraftExclude}, {State: forge.FilterOpen, UpdatedAfter: today, UpdatedBefore: today},
	} {
		l.found(query, made.ID)
	}
	for _, query := range []forge.Query{
		{State: forge.FilterMerged}, {State: forge.FilterClosed}, {State: forge.FilterOpen, Author: "lgreviewer"},
		{State: forge.FilterOpen, Draft: forge.DraftOnly}, {State: forge.FilterOpen, UpdatedBefore: yesterday},
		{State: forge.FilterOpen, SourceBranch: branch, TargetBranch: "other"}, {State: forge.FilterOpen, Author: "nobody-here"},
	} {
		if _, ok := l.find(query, made.ID); ok {
			l.Errorf("%+v found the request", query)
		}
	}
	facets, err := l.client.Facets(l.ctx)
	if err != nil || !slices.Contains(facets.People, "lgreviewer") {
		l.Errorf("facets = %+v, %v", facets, err)
	}

	d := l.detail(r)
	if d.HeadSHA != head || d.Description != "说明 ✓" || len(d.Commits) != 1 || d.MergeStatus != "Mergeable" || len(d.Files) != 4 {
		l.Errorf("detail = %+v", d)
	}
	for _, f := range d.Files {
		switch f.Path {
		case "live/lines.txt":
			if f.Additions != 1 || f.Deletions != 2 || !strings.Contains(f.Patch, "+TWO "+l.stamp) {
				l.Errorf("changed file = %+v", f)
			}
		case "live/new 名字.txt":
			if f.PreviousPath != "live/old name.txt" || f.Status != "Renamed" || f.Truncated {
				l.Errorf("renamed file = %+v", f)
			}
		case "live/gone.txt":
			if f.Status != "Deleted" || f.Deletions != 1 {
				l.Errorf("deleted file = %+v", f)
			}
		}
	}
	if general := l.discussed(r, "General "+l.stamp); len(general.Replies) != 1 || general.Author != "lgreviewer" {
		l.Errorf("comment = %+v", general)
	}
	if at := l.discussed(r, "Line added "+l.stamp); at.Path != "live/lines.txt" || at.Line != 2 || at.OldSide {
		l.Errorf("comment on the added line = %+v", at)
	}
	if at := l.discussed(r, "Line removed "+l.stamp); at.Line != 9 || !at.OldSide {
		l.Errorf("comment on the removed line = %+v", at)
	}
	if text, err := l.client.(forge.FileReader).FileAt(l.ctx, "live/new 名字.txt", d.HeadSHA); err != nil || !strings.HasPrefix(text, "moved") {
		l.Errorf("file at the head = %q, %v", text, err)
	}

	l.bitbucketAPI(reviewer, "PUT", path+"/participants/lgreviewer", map[string]any{"status": "APPROVED"}, nil)
	if d = l.detail(r); !slices.ContainsFunc(d.Side.Reviewers, func(p forge.Reviewer) bool { return p.Approved }) {
		l.Errorf("reviewers = %+v", d.Side.Reviewers)
	}
	l.bitbucketAPI(me, "GET", path, nil, &made)
	l.bitbucketAPI(me, "POST", fmt.Sprintf("%s/merge?version=%d", path, made.Version), map[string]any{}, nil)
	if merged := l.found(forge.Query{State: forge.FilterMerged}, made.ID); merged.State != forge.StateMerged || merged.EndedAt.IsZero() {
		l.Errorf("merged = %+v", merged)
	}
}

// liveTexts are what a comment may hold that a shell, a form or JSON could spoil.
var liveTexts = []string{
	"@file.txt",
	"=a=b&c=d%20+e",
	"-starts with a dash",
	"true",
	"12345",
	"null",
	`{"json": [1, "two"]}`,
	`"quoted" 'single' \\ back\slash $HOME $(id) %s %d`,
	"emoji 👩‍👩‍👧 🇨🇦 é and 中文、日本語、한국어, עברית",
	"<b>html</b> &amp; &lt; <!-- hidden --> <script>alert(1)</script>",
	"line one  \nhard break\n\n\n\nblank lines",
	"# Title\n\n- [ ] task\n- [x] done\n  - nested\n\n1. one\n2. two\n\n> quote\n> > deeper\n\n| a | b |\n| - | -: |\n| 1 | `x\\|y` |\n\n```go\nfunc main() {\n\tprintln(\"`tick`\")\n}\n```\n\n~~gone~~ **bold** *it* [link](https://example.com/?a=1&b=2)",
	"```suggestion\nnew line\n```",
	"# :+1: $x^2$ #1 !1 @nobody-here",
	"{owner} {repo} :fullpath {repository}",
}

// texts posts each of them, and a long one, and reads the same back.
func (l *live) texts() {
	r := l.create(l.branch("live/"+l.stamp+"/texts", "live/texts-"+l.stamp+".txt", "x\n"), "Live texts "+l.stamp, false)
	l.say(r)
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	l.git("push", "-q", "origin", "--delete", "refs/heads/live/"+l.stamp+"/texts")
}

// long is how often a sentence is repeated for a long comment. Gerrit takes
// 16 KiB and Bitbucket 32,768 characters; both say so for one that is longer.
func (l *live) long() int {
	switch l.target.Provider {
	case repository.PullRequestGerrit:
		return 500
	case repository.PullRequestBitbucket:
		return 1200
	}
	return 1800
}

// say posts each text on r and reads it back.
func (l *live) say(r forge.ChangeRequest) {
	head := l.detail(r).HeadSHA
	texts := append(slices.Clone(liveTexts), strings.Repeat("A long line of 中文 text. ", l.long()))
	for i, text := range texts {
		mark := fmt.Sprintf("\n\nn%d-%s", i, l.stamp)
		l.mutate(r, forge.Mutation{Kind: forge.MutationComment, Body: text + mark, HeadSHA: head})
	}
	l.discussed(r, fmt.Sprintf("n%d-%s", len(texts)-1, l.stamp))
	bodies := l.detail(r).Discussions
	for i, text := range texts {
		mark := fmt.Sprintf("\n\nn%d-%s", i, l.stamp)
		at := slices.IndexFunc(bodies, func(d forge.Discussion) bool { return strings.HasSuffix(d.Body, mark) })
		if at < 0 {
			l.Errorf("comment %d is missing: %.60q", i, text)
		} else if got := strings.ReplaceAll(bodies[at].Body, "\r\n", "\n"); got != text+mark {
			l.Errorf("comment %d reads %.200q, wrote %.200q", i, got, text+mark)
		}
	}
}

// lines comments on every kind of changed file, and on a request that moved on.
func (l *live) lines() {
	name := "live/" + l.stamp + "/lines+&%25=中文"
	l.git("checkout", "-q", "-B", name, "origin/"+l.main)
	l.write("live/lines.txt", "zero\n"+strings.TrimSuffix(strings.Replace(liveText, "six\n", "SIX\n", 1), "\n"))
	l.git("mv", "live/old name.txt", "live/new 名字 (1)#&.txt")
	l.write("live/new 名字 (1)#&.txt", "moved\n"+strings.Replace(liveText, "ten\n", "TEN\n", 1))
	l.git("rm", "-q", "live/gone.txt")
	l.write("live/added+file.txt", "one\r\ntwo\r\n")
	l.commit("Lines")
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+name)
	r := l.create(name, "Live lines "+l.stamp, false)
	if r.SourceBranch != name {
		l.Errorf("source = %q", r.SourceBranch)
	}
	d := l.detail(r)
	const renamed, old = "live/new 名字 (1)#&.txt", "live/old name.txt"
	for _, at := range []struct {
		name, path, previous string
		old, new, want       int
		oldSide              bool
	}{
		{"first line", "live/lines.txt", "", 0, 1, 1, false},
		{"last line without newline", "live/lines.txt", "", 0, 11, 11, false},
		{"unchanged after an insertion", "live/lines.txt", "", 5, 6, 6, false},
		{"in the renamed file", renamed, old, 0, 11, 11, false},
		{"removed in the renamed file", renamed, old, 11, 0, 11, true},
		{"in the added file", "live/added+file.txt", "", 0, 2, 2, false},
		{"in the deleted file", "live/gone.txt", "", 1, 0, 1, true},
	} {
		text := "Edge " + at.name + " " + l.stamp
		err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationLineComment, Body: text, HeadSHA: d.HeadSHA,
			Line: l.lineTarget(d, at.path, at.previous, at.old, at.new)})
		if err != nil {
			l.Errorf("%s: %v", at.name, err)
			continue
		}
		thread := l.discussed(r, text)
		if thread.Path != at.path && thread.Path != at.previous || thread.Line != at.want || thread.OldSide != at.oldSide || thread.Outdated {
			l.Errorf("%s = %+v", at.name, thread)
		}
	}
	// A line the server cannot take says why.
	err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationLineComment, Body: "nowhere", HeadSHA: d.HeadSHA,
		Line: l.lineTarget(d, "live/lines.txt", "", 0, 4000)})
	l.Logf("a line beyond the file says: %v", err)

	// The commented line goes with a new commit; the thread can still be used.
	l.write("live/lines.txt", "ZERO\n"+liveText)
	l.commit("Lines again")
	l.git("push", "-q", "origin", "HEAD:refs/heads/"+name)
	head := l.git("rev-parse", "HEAD")
	l.eventually("the new head", func() (bool, string) { got := l.detail(r).HeadSHA; return got == head, got })
	first := "Edge first line " + l.stamp
	thread := l.discussed(r, first)
	l.eventually("the thread of a changed line is outdated", func() (bool, string) {
		thread = l.discussed(r, first)
		return thread.Outdated, fmt.Sprintf("%+v", thread)
	})
	if other := l.discussed(r, "Edge in the renamed file "+l.stamp); other.Outdated || other.Line != 11 {
		l.Errorf("the thread of an untouched line = %+v", other)
	}
	if err := l.client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationReply, Body: "Late reply " + l.stamp, Discussion: thread, HeadSHA: head}); err != nil {
		l.Errorf("reply to an outdated thread: %v", err)
	} else {
		l.eventually("the late reply", func() (bool, string) {
			thread = l.discussed(r, first)
			return len(thread.Replies) == 1, fmt.Sprintf("%+v", thread)
		})
	}
	if !l.noResolve {
		l.mutate(r, forge.Mutation{Kind: forge.MutationResolve, Discussion: thread, Resolved: true})
		l.eventually("resolving the outdated thread", func() (bool, string) { return l.discussed(r, first).Resolved, "" })
	}
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	l.git("push", "-q", "origin", "--delete", "refs/heads/"+name)
}

// refused asks for what cannot be, which must fail with a reason.
func (l *live) refused() {
	name := l.branch("live/"+l.stamp+"/refused", "live/refused-"+l.stamp+".txt", "x\n")
	r := l.create(name, strings.Repeat("长", 80)+" "+l.stamp, false)
	refuse := func(what string, request forge.NewRequest) {
		created, err := l.client.Create(l.ctx, request)
		if err == nil {
			l.Errorf("%s was created: %+v", what, created)
			_ = l.client.Perform(l.ctx, created, forge.Action{Kind: forge.ActionClose})
			return
		}
		l.Logf("%s says: %v", what, err)
	}
	refuse("a second request of the branch", forge.NewRequest{Source: name, Target: l.main, Title: "Again"})
	refuse("a request into a missing branch", forge.NewRequest{Source: name, Target: "no-such-branch", Title: "Nowhere"})
	refuse("a request of a missing branch", forge.NewRequest{Source: "no-such-branch", Target: l.main, Title: "Nothing"})
	refuse("a title that is too long", forge.NewRequest{Source: name, Target: l.main, Title: strings.Repeat("x", 5000)})
	if _, err := l.client.Get(l.ctx, forge.ChangeRequest{Provider: r.Provider, Number: 999999}); err == nil {
		l.Error("read a request that is not there")
	} else {
		l.Logf("a missing request says: %v", err)
	}
	// Without a description, and back into main under another title.
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	again, err := l.client.Create(l.ctx, forge.NewRequest{Source: name, Target: l.main, Title: `WIP "x" <y> 'z' ` + l.stamp})
	l.must("a request after closing the first", err)
	if d := l.detail(again); d.Description != "" {
		l.Errorf("description = %q", d.Description)
	}
	l.perform(again, forge.Action{Kind: forge.ActionClose})
	l.git("push", "-q", "origin", "--delete", "refs/heads/"+name)
}

// files uploads pictures, videos and other files and reads them back.
func (l *live) files() {
	session := l.session.(interface {
		HostingUploads(context.Context) repository.UploadKinds
		HostingAccepts(context.Context, string, int64) error
		HostingUpload(context.Context, string, []byte) (repository.HostedFile, error)
		HostingAttaches(context.Context) bool
		HostingAttachment(context.Context, string) ([]byte, error)
	})
	refused := func(name string, size int64) repository.UploadRefusal {
		var refusal repository.UploadRefusal
		errors.As(session.HostingAccepts(l.ctx, name, size), &refusal)
		return refusal
	}
	kinds := session.HostingUploads(l.ctx)
	if kinds == repository.UploadsNothing {
		why := refused("a.png", 1)
		if why == "" {
			l.Error("nobody says why this host takes no files")
		}
		l.Skipf("takes no files: %s", why)
	}
	r := l.create(l.branch("live/"+l.stamp+"/files", "live/files-"+l.stamp+".txt", "x\n"), "Live files "+l.stamp, false)
	png, err := os.ReadFile("../app/testdata/paste.png")
	l.must("read", err)
	files := map[string][]byte{
		"a.png": png,
		"b.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8" fill="red"/></svg>`),
		"c.gif": []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\xff\x00\x00\x00\x00\x00!\xf9\x04\x00\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"),
		"d.jpg": l.encoded(func(w io.Writer, i image.Image) error { return jpeg.Encode(w, i, nil) }),
		"e.mp4": []byte("\x00\x00\x00\x20ftypisom\x00\x00\x02\x00isomiso2avc1mp41" + strings.Repeat("\x00", 200)),
	}
	others := map[string][]byte{
		"notes [1] (a).txt": []byte("a note\n"), "日志.log": []byte("行\n"), "doc.pdf": []byte("%PDF-1.4\n%%EOF\n"),
		"pack.zip": []byte("PK\x05\x06" + strings.Repeat("\x00", 18)), "fix.patch": []byte("--- a\n+++ b\n"),
	}
	for name, data := range others {
		if kinds == repository.UploadsFiles {
			files[name] = data
		} else if why := refused(name, 9); why != repository.UploadMediaOnly {
			l.Errorf("%s is refused by %q", name, why)
		}
	}
	for name, size := range map[string]int64{"empty.png": 0, "huge.mp4": 1 << 40} {
		if why := refused(name, size); why == "" {
			l.Errorf("nobody refuses %s of %d bytes", name, size)
		}
	}
	names := slices.Sorted(maps.Keys(files))
	// The text as the app posts it, with every file named, one of them twice.
	attaches := session.HostingAttaches(l.ctx)
	text, standIns := "", map[string]forge.File{}
	for i, name := range append(names, names[0]) {
		if err := session.HostingAccepts(l.ctx, name, int64(len(files[name]))); err != nil {
			l.Errorf("%s is refused: %v", name, err)
		}
		address, playing := fmt.Sprintf("lazygit-upload/%016x%s", i%len(names), filepath.Ext(name)), ""
		if attaches {
			standIns[address] = forge.File{Name: name, Data: files[name]}
		} else {
			stored, err := session.HostingUpload(l.ctx, name, files[name])
			if err != nil {
				l.Errorf("upload %s: %v", name, err)
				continue
			}
			address, playing = stored.Address, stored.Playing
		}
		label := strings.NewReplacer("[", `\[`, "]", `\]`).Replace(name)
		switch {
		case playing != "":
			text += "\n\n" + playing
		case slices.Contains([]string{".png", ".svg", ".gif", ".jpg"}, filepath.Ext(name)):
			text += "\n\n![" + label + "](" + address + ")"
		default:
			text += "\n\n[" + label + "](" + address + ")"
		}
	}
	ctx := forge.WithFiles(l.ctx, standIns)
	shown := func(what, body string, signed map[string]string) {
		l.Helper()
		// Gitea's and Forgejo's page plays a video from a tag of its own.
		body = liveVideo.ReplaceAllString(body, "![$2]($1)")
		found := liveFile.FindAllStringSubmatch(body, -1)
		if want := len(names) + 1; len(found) != want && !(kinds == repository.UploadsMedia && len(found) == want-1) {
			l.Errorf("%s has %d files, want %d: %q", what, len(found), want, body)
			return
		}
		for _, match := range found {
			name, address := strings.NewReplacer(`\[`, "[", `\]`, "]").Replace(match[1]), match[2]
			if name == "e" {
				name = "e.mp4"
			}
			if signed[address] != "" {
				answer, err := http.Get(signed[address])
				l.must("read "+name, err)
				read, _ := io.ReadAll(answer.Body)
				answer.Body.Close()
				if answer.StatusCode != http.StatusOK || !bytes.Equal(read, files[name]) {
					l.Errorf("%s: %s cannot be shown: HTTP %d, %d bytes", what, name, answer.StatusCode, len(read))
				}
				continue
			}
			read, err := session.HostingAttachment(l.ctx, address)
			// GitLab writes a JPEG again without its metadata.
			same := bytes.Equal(read, files[name])
			if config, kind, bad := image.DecodeConfig(bytes.NewReader(read)); !same && bad == nil {
				same = kind == "jpeg" && config.Width == 9 && config.Height == 7
			}
			if err != nil || !same {
				l.Errorf("%s: %s at %s cannot be shown: read %d bytes, %v", what, name, address, len(read), err)
			}
		}
	}
	post := func(what string, mutation forge.Mutation) forge.Discussion {
		l.Helper()
		mutation.Body = what + " " + l.stamp + text
		l.must(what, l.client.Mutate(ctx, r, mutation))
		var got forge.Discussion
		var written string
		l.eventually(what, func() (bool, string) {
			for _, thread := range l.detail(r).Discussions {
				bodies := []string{thread.Body}
				for _, reply := range thread.Replies {
					bodies = append(bodies, reply.Body)
				}
				for _, body := range bodies {
					if strings.HasPrefix(body, what+" "+l.stamp) && !strings.Contains(body, "lazygit-upload/") {
						got, written = thread, body
						return true, ""
					}
				}
			}
			return false, "not there"
		})
		shown(what, written, l.detail(r).Images)
		return got
	}
	d := l.detail(r)
	post("Comment with files", forge.Mutation{Kind: forge.MutationComment})
	thread := post("Line with files", forge.Mutation{Kind: forge.MutationLineComment, HeadSHA: d.HeadSHA, Line: l.lineTarget(d, "live/files-"+l.stamp+".txt", "", 0, 1)})
	post("Reply with files", forge.Mutation{Kind: forge.MutationReply, HeadSHA: d.HeadSHA, Discussion: thread})
	l.perform(r, forge.Action{Kind: forge.ActionClose})
	created, err := l.client.Create(ctx, forge.NewRequest{Source: "live/" + l.stamp + "/files", Target: l.main, Title: "Live request with files " + l.stamp, Body: "Described" + text})
	l.must("a request with files", err)
	r = created
	d = l.detail(r)
	shown("the description", d.Description, d.Images)
	if attaches && !liveVideo.MatchString(d.Description) {
		l.Errorf("the page does not play the video: %q", d.Description)
	}

	defer func() {
		l.perform(r, forge.Action{Kind: forge.ActionClose})
		l.git("push", "-q", "origin", "--delete", "refs/heads/live/"+l.stamp+"/files")
	}()
	if !forge.HasIssues(l.provider()) {
		return
	}
	issues := forge.NewIssueClient(l.session.(forge.CommandRunner))
	issue, err := issues.CreateIssue(ctx, "Live issue with files "+l.stamp, "Reported"+text)
	l.must("an issue with files", err)
	l.must("an issue comment with files", issues.CommentIssue(ctx, issue, "Seen"+text))
	about, err := issues.GetIssue(l.ctx, issue)
	l.must("read the issue", err)
	shown("the issue", about.Issue.Body, about.Images)
	if len(about.Comments) != 1 {
		l.Errorf("issue comments = %+v", about.Comments)
	} else {
		shown("the issue's comment", about.Comments[0].Body, about.Images)
	}
	l.must("close the issue", issues.SetIssueOpen(l.ctx, issue, false))
}

// liveVideo is a video as Gitea and Forgejo write it.
var liveVideo = regexp.MustCompile(`<video src="([^"]+)" title="([^"]+)" controls></video>`)

// liveFile is a picture or a link written on a line of its own.
var liveFile = regexp.MustCompile(`(?m)^!?\[((?:\\.|[^\]\\])+)\]\(([^)]+)\)`)

func (l *live) encoded(encode func(io.Writer, image.Image) error) []byte {
	var out bytes.Buffer
	l.must("encode a picture", encode(&out, image.NewRGBA(image.Rect(0, 0, 9, 7))))
	return out.Bytes()
}
