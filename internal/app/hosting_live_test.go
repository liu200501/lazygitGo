package app

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestLiveRequestPages goes through the pages as a user does, against the
// servers internal/forge/live_test.go describes: it opens a request, comments
// with pictures from both editors, comments on a line, replies, closes the
// request and writes an issue.
func TestLiveRequestPages(t *testing.T) { eachLivePages(t, liveRequestPages) }

func eachLivePages(t *testing.T, run func(t *testing.T, provider repository.PullRequestProvider, repo string, env []string)) {
	t.Helper()
	path := os.Getenv("LAZYGITGO_LIVE_FORGE")
	if path == "" {
		t.Skip("set LAZYGITGO_LIVE_FORGE to a list of throwaway projects")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var targets []struct {
		Name     string                         `json:"name"`
		Provider repository.PullRequestProvider `json:"provider"`
		Repo     string                         `json:"repo"`
		Env      []string                       `json:"env"`
	}
	if err := json.Unmarshal(data, &targets); err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if !forge.CanCreate(forge.Provider(target.Provider)) {
			continue
		}
		t.Run(target.Name, func(t *testing.T) { run(t, target.Provider, target.Repo, target.Env) })
	}
}

// livePages is the app over a clone of a live project, which has a branch with
// one new file on the server.
type livePages struct {
	*harness
	t       *testing.T
	ctx     context.Context
	session repository.Session
	client  forge.Client
	stamp   string
	branch  string
	wait    func(what string, ok func() bool)
	shot    func(name string)
}

func openLivePages(t *testing.T, provider repository.PullRequestProvider, repo string, env []string) *livePages {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	stamp := time.Now().Format("0102-150405")
	dir := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("cp", "-R", repo, dir).CombinedOutput(); err != nil {
		t.Fatalf("copy the clone: %v: %s", err, out)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	branch := "live/" + stamp + "/pages"
	git("fetch", "-q", "origin")
	git("checkout", "-q", "-B", branch, "origin/HEAD", "--no-track")
	if err := os.WriteFile(filepath.Join(dir, "pages-"+stamp+".txt"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "Pages "+stamp)
	git("push", "-q", "-u", "origin", branch)
	t.Cleanup(func() {
		_ = exec.Command("git", "-C", dir, "push", "-q", "origin", "--delete", "refs/heads/"+branch).Run()
	})

	session, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client := forge.NewCLIClient(session.(forge.CommandRunner))

	h := menuTestApp(t)
	a := h.app
	a.path, a.snapshot, a.session, a.state = dir, snapshot, session, stateReady
	given := map[string]string{}
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		given[name] = value
	}
	// GitLab's names the server and the project at once.
	if at, err := url.Parse(given["GITLAB_REPO"]); err == nil && at.Host != "" {
		given["GITLAB_URL"], given["GITLAB_REPO"] = at.Scheme+"://"+at.Host, strings.Trim(at.Path, "/")
	}
	// A server with a token has it from an account in Git setup; gh
	// and glab use their own sign-in.
	a.sshSecretBackend = &fakeSSHKeychain{}
	for _, server := range []string{"GITEA", "BITBUCKET", "GITLAB"} {
		token := given[server+"_TOKEN"]
		if token == "" {
			continue
		}
		account := hostingAccount{ID: "live", Name: "Live", Provider: string(provider), URL: given[server+"_URL"]}
		a.settings.HostingAccounts = []hostingAccount{account}
		a.settings.HostingBindings = map[string]hostingBinding{a.remoteWebRepositoryKey(): {ProfileID: "live", Project: given[server+"_REPO"]}}
		if err := a.sshSecrets().Set(hostingSecretRef(account), token); err != nil {
			t.Fatal(err)
		}
	}
	a.applyHostingAccess(session)
	a.openExternalURL = func(string) {}
	shot := func(name string) { issueShot(t, h, "live-"+string(provider)+"-"+name) }
	wait := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(60 * time.Second); !ok(); {
			if time.Now().After(deadline) {
				t.Fatalf("%s did not happen: %q", what, h.texts())
			}
			h.updates.flushPending()
			h.refresh()
			time.Sleep(20 * time.Millisecond)
		}
		h.refresh()
	}
	return &livePages{harness: h, t: t, ctx: ctx, session: session, client: client, stamp: stamp, branch: branch, wait: wait, shot: shot}
}

func liveRequestPages(t *testing.T, provider repository.PullRequestProvider, repo string, env []string) {
	l := openLivePages(t, provider, repo, env)
	h, a, ctx, client, stamp, branch := l.harness, l.app, l.ctx, l.client, l.stamp, l.branch
	wait, shot, cr := l.wait, l.shot, &a.changeRequests
	click := func(label string) {
		t.Helper()
		for range 3 {
			h.refresh()
		}
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v: %q", label, err, h.texts())
		}
		h.refresh()
		h.refresh()
	}
	picture, err := os.ReadFile("testdata/paste.png")
	if err != nil {
		t.Fatal(err)
	}
	paste := func(draft *string) {
		t.Helper()
		before := strings.Count(*draft, draftFilePrefix)
		h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture))))
		h.tester.Key(ui.Cmd, ui.KeyEnd)
		h.tester.Key(ui.Cmd, ui.KeyV)
		wait("pasting a picture", func() bool { return strings.Count(*draft, draftFilePrefix) == before+1 })
	}
	// Each posted picture is read as the page reads it.
	shown := func(what, body, page string, signed map[string]string) {
		t.Helper()
		found := draftFileAddress.FindString(body)
		addresses := markdownImageAddress(body)
		if found != "" || len(addresses) == 0 {
			t.Errorf("%s holds no uploaded picture: %q", what, body)
		}
		for _, address := range addresses {
			if _, err := a.commentImages(ctx, page, signed).load(address); err != nil {
				t.Errorf("%s: the picture %s does not show: %v", what, address, err)
			}
		}
	}

	a.setWorkspaceTab(sectionPullRequests)
	wait("the list", func() bool { return cr.loaded && !cr.loading })

	// A new request, written in the block editor.
	a.openNewRequest()
	wait("the form", func() bool {
		form := &a.newRequest
		return form.open && form.server.read && form.facts.of != "" && !form.facts.busy
	})
	if stop := a.newRequestStop(); stop.kind == noteStops && stop.text != "" {
		t.Fatalf("the form is stopped: %s", stop.text)
	}
	click("Description")
	h.tester.Type("Opened from the page ")
	var body string
	h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture))))
	h.tester.Key(ui.Cmd, ui.KeyV)
	wait("the picture in the description", func() bool {
		if e := a.draftEditors["new-request"]; e != nil {
			body = e.synced
		}
		return strings.Contains(body, draftFilePrefix)
	})
	shot("form")
	click("Create")
	wait("the request", func() bool {
		item, ok := a.selectedChangeRequest()
		return ok && item.SourceBranch == branch && cr.detail != nil && !cr.detailLoading && !cr.loading && !a.newRequest.sending
	})
	item, _ := a.selectedChangeRequest()
	if item.Title != "Pages "+stamp {
		t.Errorf("title = %q", item.Title)
	}
	shown("the description", cr.detail.Description, item.URL, cr.detail.Images)

	read := func(text string) (forge.Discussion, string, forge.Detail) {
		t.Helper()
		for range 15 {
			detail, err := client.Get(ctx, item)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range detail.Discussions {
				bodies := []string{d.Body}
				for _, reply := range d.Replies {
					bodies = append(bodies, reply.Body)
				}
				for _, body := range bodies {
					if strings.HasPrefix(body, text) {
						return d, body, detail
					}
				}
			}
			time.Sleep(time.Second)
		}
		t.Fatalf("the server has no %q", text)
		return forge.Discussion{}, "", forge.Detail{}
	}
	idle := func() bool {
		if cr.mutationErr != "" {
			t.Fatalf("refused: %s", cr.mutationErr)
		}
		return !cr.mutationBusy && !cr.detailLoading && !cr.detailRereading
	}
	settled := func() { t.Helper(); wait("the server's answer", idle) }

	// The pictures above the box make the page grow as they arrive.
	reach := func(label string) {
		t.Helper()
		// Down first, then all the way back up for what was passed.
		for i := range 90 {
			h.updates.flushPending()
			h.refresh()
			if testControlFullyVisible(h.tester, label) {
				return
			}
			step := float32(300)
			if i >= 30 {
				step = -150
			}
			h.tester.Scroll(ui.Point{X: 800, Y: 600}, 0, step)
			time.Sleep(20 * time.Millisecond)
		}
		shot("lost")
		t.Fatalf("%q is out of reach", label)
	}

	// A comment from each editor.
	for _, tab := range []string{"Rich text", "Markdown"} {
		reach(tab)
		click(tab)
		reach("Add comment")
		click("Add comment")
		h.tester.Type(tab + " comment 中文 ")
		h.refresh()
		if !strings.HasPrefix(cr.commentDraft, tab+" comment 中文") {
			t.Fatalf("typed in %s, the draft is %q", tab, cr.commentDraft)
		}
		paste(&cr.commentDraft)
		shot("comment-" + strings.ReplaceAll(tab, " ", "-"))
		reach("Post comment")
		click("Post comment")
		settled()
		if cr.commentDraft != "" {
			t.Errorf("the box kept %q", cr.commentDraft)
		}
		_, body, detail := read(tab + " comment 中文")
		shown("the "+tab+" comment", body, item.URL, detail.Images)
	}
	reach("Add comment")
	shot("comments")

	// A comment on a line, still in the Markdown tab, and a reply to it.
	cr.tab = 2
	wait("the diff", func() bool { return cr.diffState != nil && cr.diffState.OnGutterButton != nil })
	cr.diffState.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	wait("the line's box", func() bool { return cr.lineTarget != nil && h.tester.HasText("Post") })
	click("Comment on line")
	h.tester.Type("On line two ")
	paste(&cr.lineDraft)
	shot("line")
	click("Post line comment")
	settled()
	thread, body, detail := read("On line two")
	if thread.Line != 2 || thread.OldSide || thread.Outdated || thread.Path != "pages-"+stamp+".txt" {
		t.Errorf("the line comment is at %+v", thread)
	}
	shown("the line comment", body, item.URL, detail.Images)
	h.refresh()
	shot("line-posted")

	cr.tab = 0
	h.refresh()
	cr.openReply(thread.ID)
	h.refresh()
	h.refresh()
	cr.replyDraft = "An answer"
	a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationReply, Body: cr.replyDraft, Discussion: thread, HeadSHA: detail.HeadSHA})
	settled()
	if thread, _, _ := read("An answer"); len(thread.Replies) != 1 {
		t.Errorf("the reply went elsewhere: %+v", thread)
	}

	if err := client.Perform(ctx, item, forge.Action{Kind: forge.ActionClose}); err != nil {
		t.Error(err)
	}
	if !forge.HasIssues(item.Provider) {
		return
	}
	// An issue with a picture.
	a.setWorkspaceTab(sectionIssues)
	wait("the issues", func() bool { return !a.issues.loading && a.issues.err == "" && a.canWriteIssues() })
	a.openNewIssue()
	a.issues.newTitle = "Pages " + stamp
	h.refresh()
	click("Rich text")
	click("Description")
	h.tester.Type("Seen ")
	paste(&a.issues.newBody)
	shot("issue")
	a.submitNewIssue()
	wait("the issue", func() bool {
		if a.issues.createErr != "" {
			t.Fatalf("the issue was refused: %s", a.issues.createErr)
		}
		return !a.issues.submitting && !a.issues.creating && a.issues.detail != nil && a.issues.detail.Issue.Title == "Pages "+stamp
	})
	about := a.issues.detail
	shown("the issue", about.Issue.Body, about.Issue.URL, about.Images)
	if err := forge.NewIssueClient(l.session.(forge.CommandRunner)).SetIssueOpen(ctx, about.Issue, false); err != nil {
		t.Error(err)
	}
}

// markdownImageAddress lists the pictures a body names.
func markdownImageAddress(body string) []string {
	var addresses []string
	for _, part := range strings.Split(body, "![")[1:] {
		if _, rest, ok := strings.Cut(part, "]("); ok {
			if address, _, ok := strings.Cut(rest, ")"); ok {
				addresses = append(addresses, address)
			}
		}
	}
	return addresses
}
