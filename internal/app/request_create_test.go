package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func feature(w *hostedWork) {
	w.git("checkout", "-q", "-b", "feature/add-login")
	w.commit("login.txt", "user\n", "Add a login\n\nIt asks for a name.")
	w.commit("login.txt", "user\npassword\n", "Ask for a password")
}

func TestNewRequestPushesTheBranchAndOpensTheRequest(t *testing.T) {
	w := newHostedWork(t, feature)
	form := w.form()
	issueShot(t, w.harness, "new-request")
	if form.text.title != "Ask for a password" || form.target != "main" {
		t.Fatalf("title %q into %q", form.text.title, form.target)
	}
	if !w.says("feature/add-login is not on the server yet. It is pushed to origin first.") || !w.says("2 commits") {
		t.Fatalf("the form does not say what happens: %q", w.texts())
	}
	w.click("Description")
	w.tester.Type("Users sign in now")
	w.click("Push and create")
	w.until("the request", func() bool { return !form.open && w.app.changeRequests.loaded })
	posted := w.host.changes("POST", "octo/app/pulls")
	if len(posted) != 1 || posted[0]["head"] != "feature/add-login" || posted[0]["base"] != "main" ||
		posted[0]["title"] != "Ask for a password" || !strings.Contains(posted[0]["body"].(string), "Users sign in now") {
		t.Fatalf("posted %v", posted)
	}
	if w.host.tip("octo/app", "feature/add-login") != w.git("rev-parse", "HEAD") {
		t.Fatal("the branch was not pushed")
	}
	if upstream := w.git("rev-parse", "--abbrev-ref", "@{upstream}"); upstream != "origin/feature/add-login" {
		t.Errorf("upstream = %q", upstream)
	}
	if item, ok := w.app.selectedChangeRequest(); !ok || item.Title != "Ask for a password" || w.app.workspaceTab != sectionPullRequests {
		t.Errorf("shows %+v", item)
	}
	if form.text.written() || form.text.title != "" {
		t.Errorf("the form kept %+v", form.text)
	}
}

// What a request says of itself is known before anything is sent.
func TestNewRequestSaysWhatStandsInTheWay(t *testing.T) {
	for _, test := range []struct {
		name    string
		prepare func(w *hostedWork)
		says    []string
		action  string
		stops   bool
	}{
		{"the target itself", nil,
			[]string{"main is the branch the request would go into. Make a branch of your own for your commits, or choose another one."}, "New branch", true},
		{"nothing new", func(w *hostedWork) { w.git("checkout", "-q", "-b", "empty") },
			[]string{"There is nothing to merge: main already has every commit of empty."}, "", true},
		{"open already", func(w *hostedWork) {
			feature(w)
			w.git("push", "-q", "origin", "HEAD")
			w.host.openPull("octo/app", "feature/add-login", "main", "Logging in", "")
		}, []string{"#1 Logging in already asks to merge this branch into main."}, "Show it", true},
		{"archived", func(w *hostedWork) { feature(w); w.host.set("octo/app", "archived", true) },
			[]string{"archived"}, "", true},
		{"no requests", func(w *hostedWork) { feature(w); w.host.set("octo/app", "has_pull_requests", false) },
			[]string{"requests"}, "", true},
		{"a token that only reads", func(w *hostedWork) { feature(w); w.host.readOnly = true },
			[]string{"token"}, "Git setup", true},
		{"no right to push", func(w *hostedWork) {
			feature(w)
			w.host.set("octo/app", "permissions", map[string]bool{"pull": true})
		}, []string{"Your account may not push to octo/app."}, "Fork…", false},
		{"another history", func(w *hostedWork) {
			w.git("checkout", "-q", "--orphan", "island")
			w.git("commit", "-q", "-m", "Begin anew")
		}, []string{"island and main have no commit in common, so one cannot be merged into the other."}, "", true},
		{"newer on the server", func(w *hostedWork) {
			feature(w)
			w.git("push", "-q", "-u", "origin", "HEAD")
			w.git("commit", "-q", "--amend", "-m", "Ask for a password too")
		}, []string{"origin has commits of this branch that are not here, so it cannot be pushed."}, "Pull…", true},
		{"conflicts", func(w *hostedWork) {
			w.git("checkout", "-q", "-b", "edit")
			w.commit("readme.txt", "one\nTWO\nthree\n", "Shout")
			w.git("checkout", "-q", "main")
			w.commit("readme.txt", "one\n2\nthree\n", "Count")
			w.git("push", "-q", "origin", "main")
			w.git("checkout", "-q", "edit")
		}, []string{"Merging it into main conflicts in 1 file.", "edit is not on the server yet."}, "Show conflicts", false},
		{"left out", func(w *hostedWork) {
			feature(w)
			w.git("push", "-q", "-u", "origin", "HEAD")
			w.commit("more.txt", "more\n", "More")
			if err := os.WriteFile(filepath.Join(w.dir, "draft.txt"), []byte("draft\n"), 0o644); err != nil {
				w.t.Fatal(err)
			}
		}, []string{"1 new commit is pushed to origin first.", "1 changed file is not committed and is not part of the request."}, "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := newHostedWork(t, test.prepare)
			w.form()
			w.until("the note", func() bool { return w.says(test.says[0]) })
			for _, text := range test.says[1:] {
				if !w.says(text) {
					t.Errorf("does not say %q: %q", text, w.texts())
				}
			}
			if test.action != "" && !w.tester.HasText(test.action) {
				t.Errorf("no way out: %q", w.texts())
			}
			if got := w.app.canSendNewRequest(); got == test.stops {
				t.Errorf("can be sent: %v", got)
			}
			issueShot(t, w.harness, "new-request-"+strings.ReplaceAll(test.name, " ", "-"))
		})
	}
}

func TestNewRequestComesFromAFork(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) { w.fork(); feature(w) })
	form := w.form()
	if !w.says("feature/add-login is not on the server yet. It is pushed to origin first.") || w.says("may not push") {
		t.Fatalf("the fork is not used: %q", w.texts())
	}
	issueShot(t, w.harness, "new-request-fork")
	w.click("Push and create")
	w.until("the request", func() bool { return !form.open && w.app.changeRequests.loaded })
	posted := w.host.changes("POST", "octo/app/pulls")
	if len(posted) != 1 || posted[0]["head"] != "me:feature/add-login" || posted[0]["base"] != "main" {
		t.Fatalf("posted %v", posted)
	}
	if w.host.tip("me/app", "feature/add-login") == "" || w.host.tip("octo/app", "feature/add-login") != "" {
		t.Fatal("the branch is not in the fork alone")
	}
}

// A branch made from the target follows it, which must not send the target.
func TestNewRequestFromABranchThatFollowsTheTarget(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		w.git("checkout", "-q", "-b", "work", "--track", "origin/main")
		w.commit("work.txt", "work\n", "Work")
	})
	form := w.form()
	w.click("Push and create")
	w.until("the request", func() bool { return !form.open })
	if posted := w.host.changes("POST", "octo/app/pulls"); len(posted) != 1 || posted[0]["head"] != "work" {
		t.Fatalf("posted %v", posted)
	}
	if w.host.tip("octo/app", "main") != w.git("rev-parse", "main") {
		t.Fatal("the push moved main")
	}
}

func TestNewRequestKeepsWhatWasWritten(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.git("push", "-q", "-u", "origin", "HEAD")
		w.git("branch", "other", "HEAD~1")
	})
	refused := true
	w.host.refuse = func(method, path string) (int, string) {
		if refused && method == "POST" && strings.HasSuffix(path, "/pulls") {
			return 422, "the title is not allowed"
		}
		return 0, ""
	}
	form := w.form()
	w.click("Description")
	w.tester.Type("Users sign in now")
	w.until("the text", func() bool { return strings.Contains(form.text.body, "Users sign in now") })
	w.click("Create")
	w.until("the refusal", func() bool { return !form.sending && form.err != "" })
	if !form.open || !w.says("the title is not allowed") || !strings.Contains(form.text.body, "Users sign in now") {
		t.Fatalf("after a refusal: open %v, body %q, %q", form.open, form.text.body, w.texts())
	}
	// Closed and opened again, and for another branch in between.
	w.click("Close")
	w.app.openNewRequestFrom(repository.RequestBranch{Local: "other"})
	w.formRead()
	if strings.Contains(form.text.body, "Users sign in") || form.text.title != "Add a login" {
		t.Fatalf("the other branch begins with %+v", form.text)
	}
	w.click("Close")
	w.form()
	issueShot(t, w.harness, "new-request-kept")
	if !strings.Contains(form.text.body, "Users sign in now") {
		t.Fatalf("came back as %+v", form.text)
	}
	refused = false
	w.click("Create")
	w.until("the request", func() bool { return !form.open })
}

// The list waited for the repository's details for good when it was asked for
// right after an action.
func TestRequestsLoadRightAfterAnAction(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.git("push", "-q", "origin", "HEAD")
		w.host.openPull("octo/app", "feature/add-login", "main", "Logging in", "")
	})
	a := w.app
	a.beginRepositoryActionMessage("Done", "", func(context.Context, repository.Session) error { return nil }, func() {
		a.setWorkspaceTab(sectionPullRequests)
	})
	w.until("the list", func() bool { return a.changeRequests.loaded && len(a.changeRequests.items) == 1 })
}

func TestNewRequestForksTheProject(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.host.set("octo/app", "permissions", map[string]bool{"pull": true})
	})
	form := w.form()
	w.click("Fork…")
	issueShot(t, w.harness, "new-request-fork-ask")
	if !form.open || !w.says("A copy of octo/app is made in your own account on 127.0.0.1") {
		t.Fatalf("no question above the form: %q", w.texts())
	}
	w.click("Fork")
	w.until("the fork", func() bool { return form.branch.Remote == "me" && !form.facts.busy && !w.app.repositoryDetailsLoading })
	if !w.says("feature/add-login is not on the server yet. It is pushed to me first.") || w.says("may not push") {
		t.Fatalf("the fork is not used: %q", w.texts())
	}
	w.until("the form", w.app.canSendNewRequest)
	w.click("Push and create")
	w.until("the request", func() bool { return !form.open })
	if posted := w.host.changes("POST", "octo/app/pulls"); len(posted) != 1 || posted[0]["head"] != "me:feature/add-login" {
		t.Fatalf("posted %v", posted)
	}
	if w.host.tip("me/app", "feature/add-login") == "" || w.host.tip("octo/app", "feature/add-login") != "" {
		t.Fatal("the branch is not in the fork alone")
	}
}

// Someone who may not push to the project, and has a remote for a fork, needs
// to choose nothing.
func TestNewRequestGoesToTheForkThereIs(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		w.git("remote", "add", "me", w.host.project("me/app"))
		w.host.set("octo/app", "permissions", map[string]bool{"pull": true})
		feature(w)
	})
	form := w.form()
	w.until("the fork", func() bool { return form.facts.Remote == "me" && !form.facts.busy })
	if !w.says("It is pushed to me first.") || w.says("may not push") {
		t.Fatalf("the fork is not used: %q", w.texts())
	}
	// The reader may know better.
	w.app.setNewRequestRemote("origin")
	w.formRead()
	if form.facts.Remote != "origin" || !w.says("Your account may not push to octo/app.") {
		t.Fatalf("the choice was not kept: %q", w.texts())
	}
}

// What the form opens lies on top of it, and Escape closes that alone.
func TestNewRequestStaysUnderItsDialogs(t *testing.T) {
	w := newHostedWork(t, nil)
	a, form := w.app, w.form()
	w.until("the note", func() bool { return w.tester.HasText("New branch") })
	w.click("New branch")
	if !form.open || !a.showBranchForm {
		t.Fatalf("form open %v, branch form open %v", form.open, a.showBranchForm)
	}
	issueShot(t, w.harness, "new-request-new-branch")
	w.tester.Key(0, ui.KeyEscape)
	w.refresh()
	if !form.open || a.showBranchForm {
		t.Fatalf("Escape left form open %v, branch form open %v", form.open, a.showBranchForm)
	}
	w.click("New branch")
	w.tester.Type("topic")
	w.click("Create branch")
	w.until("the branch", func() bool {
		return !a.showBranchForm && form.branch.Local == "topic" && !form.facts.busy && form.facts.RemoteBranch == "topic"
	})
	// Work done meanwhile shows without opening the form again.
	form.text.title = "My own title"
	w.commit("topic.txt", "topic\n", "Topic")
	w.until("the commit", func() bool {
		if !a.refreshBusy && !a.actionBusy {
			a.requestQuietRefresh()
		}
		return form.facts.Total == 1 && !form.facts.busy
	})
	if form.text.title != "My own title" || !w.says("1 commit") {
		t.Fatalf("the form is %+v: %q", form.text, w.texts())
	}
	w.app.openHostingAccess()
	w.refresh()
	w.refresh()
	w.tester.Key(0, ui.KeyEscape)
	w.refresh()
	if !form.open || a.hostingAccess.open {
		t.Fatalf("Escape left form open %v, settings open %v", form.open, a.hostingAccess.open)
	}
	w.tester.Key(0, ui.KeyEscape)
	w.refresh()
	if form.open {
		t.Fatal("Escape does not close the form")
	}
}

const testTemplate = "<!-- Say what changes, and why. -->\n\n## What\n\n- [ ] Tests\n- [ ] Docs\n\n| a | b |\n| --- | --- |\n| 1 | 2 |"

func TestNewRequestBeginsWithTheProjectsTemplate(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		w.commit(".gitea/PULL_REQUEST_TEMPLATE.md", testTemplate+"\n", "Add a template")
		w.commit(".gitea/PULL_REQUEST_TEMPLATE/fix.md", "---\nname: Bug fix\n---\nWhat was wrong?\n", "Add another")
		w.commit(".gitea/ISSUE_TEMPLATE/bug.md", "---\nname: Bug report\ntitle: \"[Bug] \"\n---\nSteps:\n", "And one for issues")
		w.git("push", "-q", "origin", "main")
		feature(w)
		w.git("push", "-q", "-u", "origin", "HEAD")
	})
	a, form := w.app, w.form()
	w.until("the templates", func() bool { return len(form.server.templates) > 0 })
	issueShot(t, w.harness, "new-request-template")
	if form.text.body != testTemplate || form.text.written() {
		t.Fatalf("begins with %q, written %v", form.text.body, form.text.written())
	}
	names := []string{}
	for _, template := range form.server.templates {
		names = append(names, template.name)
	}
	t.Logf("templates: %q", names)
	// Writing with the block editor keeps what it does not show.
	w.click("Description")
	w.tester.Key(ui.Cmd, ui.KeyEnd)
	w.tester.Key(ui.Cmd, ui.KeyDown)
	w.tester.Type("More")
	w.until("the text", func() bool { return strings.Contains(form.text.body, "More") })
	for _, part := range []string{"<!-- Say what changes, and why. -->", "## What", "- [ ] Tests", "| 1"} {
		if !strings.Contains(form.text.body, part) {
			t.Errorf("%q was lost: %q", part, form.text.body)
		}
	}
	if len(names) > 1 {
		a.useRequestTemplate(names[1])
		if a.confirm == nil {
			t.Error("another template replaces the text unasked")
		} else {
			w.click("Replace")
			if form.text.body != "What was wrong?" {
				t.Errorf("the other template gives %q", form.text.body)
			}
		}
	}
	form.open = false
	a.setWorkspaceTab(sectionIssues)
	w.until("the issues", func() bool { return a.canWriteIssues() && a.issues.loaded })
	a.openNewIssue()
	w.until("the issue templates", func() bool { return len(a.issues.templates) == 1 })
	if a.issues.newBody != "" {
		t.Errorf("an issue begins with %q unasked", a.issues.newBody)
	}
	a.useIssueTemplate(a.issues.templates[0].name)
	w.refresh()
	issueShot(t, w.harness, "new-issue-template")
	if a.issues.templates[0].name != "Bug report" || a.issues.newTitle != "[Bug] " || a.issues.newBody != "Steps:" {
		t.Errorf("the issue begins with %q %q", a.issues.newTitle, a.issues.newBody)
	}
}

func TestNewRequestSaysWhatWentWrongAfterwards(t *testing.T) {
	w := newHostedWork(t, feature)
	a, form := w.app, w.form()
	hook := filepath.Join(w.host.bare("octo/app"), "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'names must begin with a ticket' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	form.text.body = "Kept"
	w.click("Push and create")
	w.until("the refused push", func() bool { return form.err != "" && !a.actionBusy })
	issueShot(t, w.harness, "new-request-push-refused")
	if !form.open || !w.says("names must begin with a ticket") || form.text.body != "Kept" || len(w.host.changes("POST", "/pulls")) != 0 {
		t.Fatalf("open %v, body %q, err %q", form.open, form.text.body, form.err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	// The request is open by the time its reviewers are refused.
	w.host.refuse = func(method, path string) (int, string) {
		if method == "POST" && strings.HasSuffix(path, "/requested_reviewers") {
			return 403, "only the owner may ask"
		}
		return 0, ""
	}
	form.text.reviewers = []pickItem{personItem(forge.Person{Username: "ann", Name: "Ann Lee"})}
	w.until("the form", func() bool { return a.canSendNewRequest() })
	w.click("Push and create")
	w.until("the request", func() bool { return !form.open })
	if !w.says("Created, but the reviewers were not asked") {
		t.Errorf("does not say so: %q", w.texts())
	}
	if posted := w.host.changes("POST", "octo/app/pulls"); len(posted) != 1 || posted[0]["body"] != "Kept" {
		t.Errorf("posted %v", posted)
	}
}

func TestEnterInTheDescriptionOpensNoRequest(t *testing.T) {
	w := newHostedWork(t, feature)
	form := w.form()
	w.click("Description")
	w.tester.Type("One")
	w.tester.Key(0, ui.KeyEnter)
	w.tester.Type("Two")
	w.until("the text", func() bool { return strings.Contains(form.text.body, "Two") })
	if !form.open || form.pushing || form.sending || len(w.host.changes("POST", "/pulls")) != 0 {
		t.Fatal("Enter sent the request")
	}
	w.tester.Key(ui.Cmd, ui.KeyEnter)
	w.until("the request", func() bool { return !form.open })
	if posted := w.host.changes("POST", "octo/app/pulls"); len(posted) != 1 || !strings.Contains(posted[0]["body"].(string), "One") {
		t.Fatalf("posted %v", posted)
	}
}

func TestNewRequestNeedsARemote(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) { feature(w); w.git("remote", "remove", "origin") })
	a := w.app
	a.openNewRequest()
	w.refresh()
	if !w.says("This repository has no remote yet.") || a.canSendNewRequest() {
		t.Fatalf("says %q", w.texts())
	}
	w.click("Add remote")
	if !a.showRemoteForm || !a.newRequest.open {
		t.Fatal("the remote's form is not above this one")
	}
}

func TestServersOfRemotes(t *testing.T) {
	a := menuTestApp(t).app
	for _, test := range []struct {
		address, page string
		same          bool
	}{
		{"https://github.com/octo/app", "https://github.com/octo/app", true},
		{"https://github.com-work/octo/app", "https://github.com/octo/app", true},
		{"https://ssh.github.com/octo/app", "https://github.com/octo/app", true},
		{"https://gitlab.com/octo/app", "https://github.com/octo/app", false},
		{"https://git.example.com/octo/app", "https://gitlab.example.com/octo/app", true},
		{"https://git.example.com/octo/app", "https://git.example.org/octo/app", false},
		{"http://localhost:3000/octo/app", "http://localhost:3301/octo/app", false},
		{"http://localhost/octo/app", "http://localhost:3301/octo/app", true},
		{"https://work/octo/app", "https://github.com/octo/app", true},
		{"", "https://github.com/octo/app", false},
	} {
		if got := a.sameHostingServer(test.address, test.page); got != test.same {
			t.Errorf("%s and %s: %v", test.address, test.page, got)
		}
	}
}

func TestNewRequestPages(t *testing.T) {
	for _, test := range []struct {
		provider             forge.Provider
		page, forkPage, fork string
		want                 string
	}{
		{forge.GitHub, "https://github.com/octo/app", "https://github.com/octo/app", "", "https://github.com/octo/app/compare/main...feature/a%23b?expand=1"},
		{forge.GitHub, "https://github.com/octo/app", "https://github.com/me/app", "me/app", "https://github.com/octo/app/compare/main...me:feature/a%23b?expand=1"},
		{forge.Gitea, "https://git.example.com/octo/app", "https://git.example.com/me/app", "me/app", "https://git.example.com/octo/app/compare/main...me:feature/a%23b"},
		{forge.GitLab, "https://gitlab.com/g/octo/app", "https://gitlab.com/me/app", "me/app", "https://gitlab.com/me/app/-/merge_requests/new?merge_request%5Bsource_branch%5D=feature%2Fa%23b&merge_request%5Btarget_branch%5D=main"},
		{forge.Bitbucket, "https://bitbucket.org/octo/app", "https://bitbucket.org/octo/app", "", "https://bitbucket.org/octo/app/pull-requests/new?dest=main&source=feature%2Fa%23b"},
		{forge.Bitbucket, "https://bb.example.com/projects/OCTO/repos/app", "https://bb.example.com/projects/OCTO/repos/app", "", "https://bb.example.com/projects/OCTO/repos/app/pull-requests?create&sourceBranch=refs%2Fheads%2Ffeature%2Fa%23b&targetBranch=refs%2Fheads%2Fmain"},
	} {
		if got := newRequestPageURL(test.provider, test.page, test.forkPage, test.fork, "feature/a#b", "main"); got != test.want {
			t.Errorf("%s: %s\nwant %s", test.provider, got, test.want)
		}
	}
}
