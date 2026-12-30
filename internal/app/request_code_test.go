package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// requestOf opens a request on the server from work done in another clone, so
// that nothing of it is here, and shows it.
func requestOf(t *testing.T, project string, more func(w *hostedWork)) (*hostedWork, forge.ChangeRequest) {
	t.Helper()
	var tip string
	w := newHostedWork(t, func(w *hostedWork) {
		if project != "octo/app" {
			w.host.project(project)
		}
		feature(w)
		tip = w.git("rev-parse", "HEAD")
		w.git("push", "-q", w.host.bare(project), "HEAD:refs/heads/feature/add-login", "main")
		head := "feature/add-login"
		if owner, _, _ := strings.Cut(project, "/"); owner != "octo" {
			head = owner + ":" + head
		}
		w.host.openPull("octo/app", head, "main", "Logging in", "")
		w.git("checkout", "-q", "main")
		w.git("branch", "-q", "-D", "feature/add-login")
		w.git("update-ref", "-d", "refs/remotes/origin/feature/add-login")
		w.git("reflog", "expire", "--expire=now", "--all")
		w.git("gc", "-q", "--prune=now")
		if more != nil {
			more(w)
		}
	})
	if w.app.session.(repository.RequestCheckoutSession).HasCommit(t.Context(), tip) {
		t.Fatal("the code is here already")
	}
	w.app.setWorkspaceTab(sectionPullRequests)
	w.until("the request", func() bool { return w.app.changeRequests.detail != nil })
	item, _ := w.app.selectedChangeRequest()
	return w, item
}

func TestRequestCodeIsFetchedWhereItIs(t *testing.T) {
	for _, test := range []struct {
		name, project, place string
		more                 func(w *hostedWork)
	}{
		{"the project's branch", "octo/app", "Not fetched yet", nil},
		{"deleted branch", "octo/app", "Not fetched yet", func(w *hostedWork) {
			runTestGit(w.t, w.host.bare("octo/app"), "update-ref", "-d", "refs/heads/feature/add-login")
		}},
		{"a fork", "ann/app", "In the fork ann/app", nil},
		{"a fork that has a remote", "ann/app", "In the fork at ann", func(w *hostedWork) {
			w.git("remote", "add", "ann", w.host.bare("ann/app"))
			runTestGit(w.t, w.host.bare("octo/app"), "update-ref", "-d", "refs/pull/1/head")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, item := requestOf(t, test.project, test.more)
			if !w.says(test.place) {
				t.Errorf("does not say %q but %q", test.place, w.app.requestPlace(item))
			}
			issueShot(t, w.harness, "request-code-"+strings.ReplaceAll(test.name, " ", "-"))
			head := w.app.requestHeadOf(item)
			w.app.compareRequest(item, compareModeBranch)
			w.until("the comparison", func() bool { return w.app.workspaceTab == sectionCompare && w.app.compare.files != nil })
			if files := w.app.compare.files; len(files) != 1 || files[0].Path != "login.txt" || w.app.compare.to != head {
				t.Fatalf("compares %q with %q: %+v", w.app.compare.from, w.app.compare.to, files)
			}
			if commits := w.app.compare.commits.comparison.Ahead; len(commits) != 2 {
				t.Errorf("shows %d commits", len(commits))
			}
		})
	}
}

// The button has two glyphs, which do not fit in the size of an icon button, and
// its menu leaves out what the button beside it does.
func TestRequestCodeButton(t *testing.T) {
	w, _ := requestOf(t, "octo/app", nil)
	w.refresh()
	code, ok := w.tester.Find("Use this request's code")
	if !ok {
		t.Fatalf("no button: %q", w.texts())
	}
	if glyphs := float32(15 + 2 + 10); code.W < glyphs+8 || code.H != iconButtonHeight {
		t.Errorf("the button is %v by %v", code.W, code.H)
	}
	if _, ok := w.tester.Find("Open in new worktree"); !ok {
		t.Error("the button for a worktree is gone")
	}
	w.tester.SetSystemMenus(false)
	mustClick(t, w.harness, "Use this request's code")
	issueShot(t, w.harness, "request-code-button")
	count := func(label string) (n int) {
		for _, text := range w.texts() {
			if text == label {
				n++
			}
		}
		return n
	}
	if count("Check out") != 1 || count("Open in new worktree") != 1 {
		t.Errorf("the open menu has %q", w.texts())
	}
}

func TestRequestIsCheckedOutHere(t *testing.T) {
	for _, test := range []struct{ project, branch string }{{"octo/app", "feature/add-login"}, {"ann/app", "pr-1"}} {
		t.Run(test.project, func(t *testing.T) {
			w, item := requestOf(t, test.project, nil)
			head := w.app.requestHeadOf(item)
			w.app.checkoutRequest(item)
			w.until("the checkout", func() bool { return !w.app.actionBusy && w.app.snapshot.Branch == test.branch })
			if w.git("rev-parse", "HEAD") != head {
				t.Fatal("another commit is checked out")
			}
			if w.app.requestPlace(item) != "Checked out here" {
				t.Errorf("says %q", w.app.requestPlace(item))
			}
			w.app.showRequestCommit(item, head, sectionGraph)
			w.until("the graph", func() bool { return w.app.workspaceTab == sectionGraph })
		})
	}
}

// A commit that no branch leads to is in no list, so its changes are shown.
func TestRequestCommitThatNoBranchHas(t *testing.T) {
	w, item := requestOf(t, "ann/app", nil)
	head := w.app.requestHeadOf(item)
	w.app.openRequestCommit(item, head)
	w.until("the changes", func() bool { return w.app.workspaceTab == sectionCompare && w.app.compare.files != nil })
	if w.app.compare.from != head+"~1" || w.app.compare.to != head || !w.says("No branch here has this commit yet") {
		t.Fatalf("shows %q to %q: %q", w.app.compare.from, w.app.compare.to, w.texts())
	}
	w.app.onRequestCommit(item, forge.ReviewCommit{SHA: head, Title: "Ask for a password"}, w.app.openCommitBranchForm)
	w.until("the form", func() bool { return w.app.showCommitBranchForm && w.app.commitBranchCommit.Hash == head })
}

func TestRequestCodeThatIsGoneIsExplained(t *testing.T) {
	gone := func(w *hostedWork) {
		runTestGit(w.t, w.host.bare("octo/app"), "update-ref", "-d", "refs/pull/1/head")
	}
	for _, test := range []struct{ project, says string }{
		{"octo/app", "origin has no branch feature/add-login any more"},
		{"ann/app", "It is on the branch feature/add-login of the fork ann/app."},
	} {
		t.Run(test.project, func(t *testing.T) {
			w, item := requestOf(t, test.project, func(w *hostedWork) {
				gone(w)
				if test.project == "octo/app" {
					runTestGit(w.t, w.host.bare("octo/app"), "update-ref", "-d", "refs/heads/feature/add-login")
				}
				runTestGit(w.t, w.host.bare("octo/app"), "reflog", "expire", "--expire=now", "--all")
				runTestGit(w.t, w.host.bare("octo/app"), "gc", "-q", "--prune=now")
			})
			for _, open := range []func(){
				func() { w.app.compareRequest(item, compareModeBranch) },
				func() { w.app.checkoutRequest(item) },
			} {
				w.app.pendingToasts = nil
				open()
				w.until("the explanation", func() bool { return !w.app.actionBusy && w.says("The code of #1 could not be fetched") })
				if !w.says(test.says) || slices.ContainsFunc(w.texts(), func(text string) bool { return strings.Contains(text, "fatal:") }) {
					t.Fatalf("explains %q", w.texts())
				}
			}
			if w.app.workspaceTab != sectionPullRequests || w.app.actionError != "" {
				t.Errorf("left the page, or an error %q", w.app.actionError)
			}
			issueShot(t, w.harness, "request-code-gone-"+strings.ReplaceAll(test.project, "/", "-"))
		})
	}
}

// Once a request is merged its target has its commits, so the two alone differ
// in nothing.
func TestMergedRequestComparesWithWhatWasBefore(t *testing.T) {
	w, item := requestOf(t, "octo/app", nil)
	head, detail := w.app.requestHeadOf(item), w.app.changeRequests.detail
	detail.BaseSHA = head
	detail.Commits = []forge.ReviewCommit{{SHA: head + "~1"}, {SHA: head}}
	item.State = forge.StateMerged
	w.app.changeRequests.items[w.app.changeRequests.selected].State = forge.StateMerged
	w.app.compareRequest(item, compareModeBranch)
	w.until("the comparison", func() bool { return w.app.workspaceTab == sectionCompare && w.app.compare.files != nil })
	if commits := w.app.compare.commits.comparison.Ahead; len(commits) != 2 || len(w.app.compare.files) != 1 {
		t.Fatalf("%q to %q: %d commits, %d files", w.app.compare.from, w.app.compare.to, len(commits), len(w.app.compare.files))
	}
}

func TestBranchLeadsToItsRequest(t *testing.T) {
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.git("push", "-q", "-u", "origin", "HEAD")
		w.host.openPull("octo/app", "feature/add-login", "main", "Logging in", "")
		w.git("branch", "other")
	})
	w.app.showBranchRequest("feature/add-login")
	w.until("the request", func() bool {
		item, ok := w.app.selectedChangeRequest()
		return ok && item.Number == 1 && w.app.workspaceTab == sectionPullRequests
	})
	if !w.says("Checked out here") {
		t.Errorf("does not say where the code is: %q", w.app.requestPlace(w.app.changeRequests.items[0]))
	}
	w.app.showBranchRequest("other")
	w.until("the offer", func() bool { return w.says("This branch has no pull request yet") })
	w.app.setWorkspaceTab(sectionCompare)
	w.app.showComparison("origin/main", "other", compareModeBranch)
	w.until("the comparison", func() bool { return w.app.compare.files != nil })
	w.click("New pull request")
	if form := &w.app.newRequest; !form.open || form.branch.Local != "other" || form.target != "main" {
		t.Fatalf("the form is for %+v into %q", form.branch, form.target)
	}
}

func TestRequestForkAddress(t *testing.T) {
	h := menuTestApp(t)
	for _, test := range []struct{ remote, page, want string }{
		{"git@github.com:octo/app.git", "https://github.com/me/app", "git@github.com:me/app.git"},
		{"https://github.com/octo/app.git", "https://github.com/me/app", "https://github.com/me/app.git"},
		{"ssh://git@bb.example.com:7999/oc/app.git", "https://bb.example.com/users/me/repos/app", "ssh://git@bb.example.com:7999/~me/app.git"},
		{"https://bb.example.com/scm/oc/app.git", "https://bb.example.com/users/me/repos/app", "https://bb.example.com/scm/~me/app.git"},
	} {
		h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{test.remote}}}
		if got := h.app.requestForkAddress(forge.ChangeRequest{SourceRepoURL: test.page}, "origin"); !strings.EqualFold(got, test.want) {
			t.Errorf("%s for %s: %q, want %q", test.page, test.remote, got, test.want)
		}
	}
}
