package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

func TestReadDeepLink(t *testing.T) {
	const github = "https://github.com/octo/app"
	for raw, want := range map[string]deepLink{
		"lazygitgo://open?repo=https%3A%2F%2Fgithub.com%2Focto%2Fapp":                     {repo: github},
		"lazygitgo://open?repo=https://github.com/octo/app":                               {repo: github},
		"LazygitGo://OPEN/?repo=https://github.com/octo/app&pr=7":                         {repo: github, pr: 7},
		"lazygitgo://open?repo=https://github.com/octo/app&issue=12":                      {repo: github, issue: 12},
		"lazygitgo://open?repo=https://github.com/octo/app&branch=feature%2Fdeep-links":   {repo: github, branch: "feature/deep-links"},
		"lazygitgo://open?repo=https://github.com/octo/app&commit=ABCDEF1":                {repo: github, commit: "abcdef1"},
		"lazygitgo://open?repo=git@github.com:octo/app.git":                               {repo: "git@github.com:octo/app.git"},
		"lazygitgo://open?repo=ssh%3A%2F%2Fgit%40git.example.com%3A2222%2Focto%2Fapp.git": {repo: "ssh://git@git.example.com:2222/octo/app.git"},
		"lazygitgo://clone?url=https://github.com/octo/app.git":                           {clone: true, repo: github + ".git"},
		"lazygitgo://clone?url=ssh://git@[2001:db8::1]/octo/app.git":                      {clone: true, repo: "ssh://git@[2001:db8::1]/octo/app.git"},
	} {
		if got, problem := readDeepLink(raw); got != want || problem != "" {
			t.Errorf("%s\n got %+v %q\nwant %+v", raw, got, problem, want)
		}
	}
}

func TestReadDeepLinkRefusesHostileInput(t *testing.T) {
	repo := func(address string) string { return "lazygitgo://open?repo=" + address }
	const good = "lazygitgo://open?repo=https://github.com/octo/app"
	for _, raw := range []string{
		"", "lazygitgo:", "lazygitgo://", "lazygitgo://open", "lazygitgo://open?", "lazygitgo:open?repo=https://github.com/octo/app",
		"https://github.com/octo/app", "lazygitgo://run?cmd=ls", "lazygitgo://fetch?repo=https://github.com/octo/app",
		"lazygitgo://open/etc?repo=https://github.com/octo/app", "lazygitgo://u:p@open?repo=https://github.com/octo/app",
		"lazygitgo://open:80?repo=https://github.com/octo/app", good + "#x", good + "&run=1", good + "&pr=7&run=1",
		good + "&repo=https://github.com/octo/other", good + "&pr=1&pr=2", good + "&pr=7&issue=7", good + "&branch=a&commit=abcdef1",
		good + "&path=/tmp", good + "&pr=", "lazygitgo://open?url=https://github.com/octo/app",
		"lazygitgo://clone?repo=https://github.com/octo/app", "lazygitgo://clone?url=https://github.com/octo/app&branch=x",
		// Control characters, as they are and escaped once or twice.
		good + "\n", good + "%0a", good + "%2500x%00", repo("https://github.com/octo/app%250Aevil"), good + "&branch=a%1b[2J",
		good + "&branch=%E2%80%AEmain", good + "&branch=%ff",
		// Credentials.
		repo("https://user:secret@github.com/octo/app"), repo("https://token@github.com/octo/app"), repo("ssh://git:secret@github.com/octo/app"),
		repo("git:secret@github.com/octo/app"), repo("https://github.com/octo/app%3Faccess_token=x"),
		// Transports that run a program or read this computer.
		repo("ext::sh%20-c%20id"), repo("ext::ssh"), repo("file::/tmp/x"), repo("file:///tmp/x"), repo("fd::17"), repo("ext::https://github.com/octo/app"),
		repo("http://github.com/octo/app"), repo("git://github.com/octo/app"), repo("/tmp/repo"), repo("../repo"), repo("C:%5Crepo"),
		repo("docker://name/repo"), repo("%5C%5Cserver%5Cshare"),
		// Options.
		repo("-uhttps://github.com/octo/app"), repo("--upload-pack=id"), repo("ssh://-oProxyCommand=id/x"), repo("ssh://-oProxyCommand=id@host/x"),
		repo("-oProxyCommand=id:x"), repo("git@-oProxyCommand=id:x"), repo("git@github.com:-x"), good + "&branch=-f", good + "&branch=--exec=id",
		// Targets.
		good + "&branch=a..b", good + "&branch=a%20b", good + "&branch=HEAD~1", good + "&branch=a@%7B1%7D", good + "&branch=" + strings.Repeat("a", 256),
		good + "&commit=HEAD", good + "&commit=abc", good + "&commit=abcdefg", good + "&commit=" + strings.Repeat("a", 65),
		good + "&pr=0", good + "&pr=-1", good + "&pr=%2B7", good + "&pr=1e3", good + "&pr=99999999999999999999", good + "&issue=x",
		// Lengths.
		repo("https://github.com/" + strings.Repeat("a", maxDeepLinkRemote)), "lazygitgo://open?path=/" + strings.Repeat("a", maxDeepLinkPath),
		good + "&branch=" + strings.Repeat("a", maxDeepLink),
		// Paths.
		"lazygitgo://open?path=repo", "lazygitgo://open?path=~/repo", "lazygitgo://open?path=-x", "lazygitgo://open?path=//server/share",
		"lazygitgo://open?path=%5C%5Cserver%5Cshare", "lazygitgo://open?path=file:///tmp", "lazygitgo://open?path=ssh://host/x",
	} {
		if got, problem := readDeepLink(raw); problem == "" || got != (deepLink{}) {
			t.Errorf("%.120q was read as %+v", raw, got)
		}
	}
}

func TestDeepLinkPathBySystem(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\work\app`: true, `c:/work/app`: true, `\\server\share`: false, `//server/share`: false, `\\?\C:\work`: false,
		`\\wsl.localhost\Ubuntu\home`: false, `\work`: false, `C:work`: false, `C:\work:stream`: false, `/work`: false,
	} {
		if _, ok := deepLinkPath(path, "windows"); ok != want {
			t.Errorf("windows %s: %v", path, ok)
		}
	}
	for path, want := range map[string]bool{"/work/app": true, "//server/share": false, "work": false, `C:\work`: false} {
		if _, ok := deepLinkPath(path, "linux"); ok != want {
			t.Errorf("linux %s: %v", path, ok)
		}
	}
}

func TestRemoteIdentityMatches(t *testing.T) {
	want, _ := remoteIdentity("https://github.com/octo/app")
	for address, matches := range map[string][2]bool{
		"https://GitHub.com/octo/app.git": {true, true}, "https://github.com:443/octo/app/": {true, true},
		"git@github.com:octo/app.git": {true, true}, "github.com:/octo/app": {true, true}, "ssh://git@github.com:22/octo/app": {true, true},
		"ssh://git@ssh.github.com:443/octo/app.git": {true, true}, "https://me:secret@github.com/octo/app": {true, true},
		"git@github.com:Octo/App.git":   {true, false},
		"https://github.com/octo/apple": {}, "https://github.com/octo": {}, "https://github.com.evil.example/octo/app": {},
		"https://gitlab.com/octo/app": {}, "/github.com/octo/app": {}, `C:\octo\app`: {}, "": {},
	} {
		id, _ := remoteIdentity(address)
		if same, exact := id.matches(want); [2]bool{same, exact} != matches {
			t.Errorf("%s: %v %v, want %v", address, same, exact, matches)
		}
	}
	one, _ := remoteIdentity("https://localhost:3000/a/b")
	other, _ := remoteIdentity("https://localhost:8080/a/b")
	if same, _ := one.matches(other); same {
		t.Error("two servers on one host were taken for one")
	}
}

func TestShareableRemote(t *testing.T) {
	for address, want := range map[string]string{
		"https://me:secret@github.com/octo/app.git": "https://github.com/octo/app.git",
		"git@github.com:octo/app.git":               "git@github.com:octo/app.git",
		"tengu@review.example.com:octo/app":         "review.example.com:octo/app",
		"ssh://tengu@review.example.com:29418/app":  "ssh://review.example.com:29418/app",
		"ssh://git@git.example.com:2222/octo/app":   "ssh://git@git.example.com:2222/octo/app",
		"/srv/git/app.git":                          "", "http://localhost/a/b": "", "ext::sh -c id": "", "": "",
	} {
		if got := shareableRemote(address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}

func TestDeepLinksOfTheMenus(t *testing.T) {
	a := newApp(fakeOpener{})
	a.snapshot = repository.Snapshot{Remotes: []repository.Remote{
		{Name: "origin", URLs: []string{"https://me:secret@github.com/me/app.git"}}, {Name: "upstream", URLs: []string{"git@github.com:octo/app.git"}},
	}}
	links := map[string]deepLink{
		a.commitDeepLink(repository.Commit{Hash: "abcdef1234"}):                                                               {repo: "https://github.com/me/app.git", commit: "abcdef1234"},
		a.branchDeepLink("upstream", "fix/a+b"):                                                                               {repo: "git@github.com:octo/app.git", branch: "fix/a+b"},
		a.requestDeepLink(forge.ChangeRequest{Provider: forge.GitHub, Number: 7, URL: "https://github.com/octo/app/pull/7"}):  {repo: "git@github.com:octo/app.git", pr: 7},
		a.requestDeepLink(forge.ChangeRequest{Provider: forge.GitHub, Number: 8, URL: "https://github.com/other/app/pull/8"}): {repo: "https://github.com/other/app", pr: 8},
	}
	for raw, want := range links {
		if got, problem := readDeepLink(raw); got != want || problem != "" {
			t.Errorf("%s: %+v %q, want %+v", raw, got, problem, want)
		}
	}
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"/srv/git/app.git"}}}
	if link := a.commitDeepLink(repository.Commit{Hash: "abcdef1234"}) + a.branchDeepLink("origin", "main") + a.branchDeepLink("", ""); link != "" {
		t.Errorf("a remote nobody else can reach gave %q", link)
	}
}

func TestCommitMenuCopiesDeepLink(t *testing.T) {
	h, _ := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Copy lazygitGo link")
	if got, want := h.tester.Clipboard(), "lazygitgo://open?repo=git%40example.com%3Ateam%2Fproject.git&commit=c2c2c2c2"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// A link among the arguments is never a path, nor is what a quote in it let out.
func TestDeepLinkArgumentIsNotAPath(t *testing.T) {
	for _, args := range [][]string{
		{"lazygitgo://open?path=/tmp"}, {"LAZYGITGO://open"}, {"lazygitgo:x"}, {"lazygitgo://open?repo=x", "/etc"}, {"/etc", "lazygitgo://x"},
	} {
		if got := launchPathFrom("/work", args); got != "" {
			t.Errorf("%q was taken for the path %q", args, got)
		}
	}
	if got := launchPathFrom("/work", []string{"lazygitgo"}); got != filepath.Clean("/work/lazygitgo") {
		t.Errorf("a folder with the scheme's name opened %q", got)
	}
	if got := argsWithTerminalDefault([]string{"app", "lazygitgo://open"}, true); len(got) != 2 {
		t.Errorf("a link from a terminal also opens the folder there: %q", got)
	}
}

func TestMygoConfigDeclaresTheScheme(t *testing.T) {
	data, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		URLSchemes []string `json:"urlSchemes"`
	}
	if err := json.Unmarshal(data, &config); err != nil || !slices.Equal(config.URLSchemes, []string{deepLinkScheme}) {
		t.Fatalf("urlSchemes %q, %v", config.URLSchemes, err)
	}
}

// --- following links ---

type linkWindow struct {
	*shell
	t       *testing.T
	tester  *ui.Tester
	updates *updates
	queue   *externalLinkQueue
}

func newLinkWindow(t *testing.T, before ...string) *linkWindow {
	t.Helper()
	w := &linkWindow{shell: newShell(repository.Opener{}), t: t, updates: newUpdates(), queue: &externalLinkQueue{}}
	for _, raw := range before {
		w.queue.enqueue(raw)
	}
	w.settings = legacyWorkflowPreferences(w.settings)
	w.settings.AutoFetchInterval, w.settings.AutoFetchConfigured = 0, true
	w.pathUserData = t.TempDir()
	w.update = func(fn func()) {
		w.updates.update(func() {
			fn()
			redraw()
		})
	}
	w.postMain = w.update
	w.invalidate = redraw
	t.Cleanup(w.shutdown)
	return w
}

func (w *linkWindow) show() {
	w.start("")
	w.tester = ui.NewTester(w.view, 1200, 800)
	w.t.Cleanup(w.tester.Close)
	w.openDeepLinks(w.queue.attach(w.shell))
}

func (w *linkWindow) until(what string, cond func() bool) {
	w.t.Helper()
	for range 200 {
		w.tester.Frame()
		if cond() {
			return
		}
		w.updates.waitForUpdate(w.t)
	}
	w.t.Fatalf("no %s: %q", what, w.tester.Texts())
}

func (w *linkWindow) idle() bool {
	return !w.deepLinks.resolving && w.deepLinks.answer == nil && len(w.deepLinks.waiting) == 0
}

func (w *linkWindow) toast(title string) bool {
	return slices.ContainsFunc(w.activeApp().pendingToasts, func(toast appToast) bool { return toast.title == title }) || w.tester.HasText(title)
}

// linkClone makes a repository with one commit and the given remote.
func linkClone(t *testing.T, name, remote string) string {
	t.Helper()
	folder := filepath.Join(cleanRepoPath(t.TempDir()), name)
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, folder, "init", "-q", "--initial-branch=main")
	runGitIn(t, folder, "-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "One")
	runGitIn(t, folder, "remote", "add", "origin", remote)
	return folder
}

// know puts folders on Home's stored list, as an earlier run left them.
func (w *linkWindow) know(folders ...string) {
	w.t.Helper()
	var recent []recentRepository
	for _, folder := range folders {
		recent = append(recent, recentRepository{Path: folder})
	}
	if err := saveRecentRepositories(w.pathUserData, recent); err != nil {
		w.t.Fatal(err)
	}
}

func TestDeepLinkAtColdStartAndWhileRunning(t *testing.T) {
	one, two := linkClone(t, "one", "git@github.com:octo/one.git"), linkClone(t, "two", "https://github.com/Octo/two")
	w := newLinkWindow(t, "lazygitgo://open?repo=https://github.com/octo/one&branch=main")
	w.know(one, two)
	w.show()
	opened := func(folder string) func() bool {
		return func() bool {
			a := w.activeApp()
			return a.state == stateReady && !a.repositoryDetailsLoading && cleanRepoPath(a.snapshot.Root) == folder
		}
	}
	w.until("first repository", opened(one))
	w.until("branch in the Graph", func() bool {
		a := w.activeApp()
		return a.linkTarget == nil && a.workspaceTab == sectionGraph && a.graphFilter.applied.Branch == "main"
	})

	// Windows and Linux start the app again with the link: it is not a path.
	raw := "lazygitgo://open?repo=git@github.com:octo/two.git&commit=" + strings.TrimSpace(runGitIn(t, two, "rev-parse", "HEAD"))
	tabs := len(w.tabs)
	w.openSecondInstance([]string{raw}, one)
	if len(w.tabs) != tabs {
		t.Fatal("the link of a second launch was also opened as a path")
	}
	w.queue.enqueue(raw)
	w.until("second repository", opened(two))
	w.until("commit in History", func() bool { return w.activeApp().workspaceTab == sectionHistory })
	if got := strings.TrimSpace(runGitIn(t, two, "rev-parse", "--abbrev-ref", "HEAD")); got != "main" {
		t.Errorf("the link checked out %s", got)
	}

	// The first one again goes to the tab it has.
	tabs = len(w.tabs)
	w.queue.enqueue("lazygitgo://open?repo=https://github.com/octo/one&branch=gone")
	w.until("first repository again", opened(one))
	w.until("word on the missing branch", func() bool { return w.toast("This branch is not here yet") })
	if len(w.tabs) != tabs {
		t.Errorf("an open repository was opened again: %s", w.tabTitles())
	}
}

func TestDeepLinkToAMissingRepositoryOffersToClone(t *testing.T) {
	for _, raw := range []string{"lazygitgo://open?repo=https://github.com/octo/missing&branch=dev", "lazygitgo://clone?url=https://github.com/octo/missing"} {
		w := newLinkWindow(t, raw)
		w.show()
		w.until("clone form", func() bool { return w.activeApp().cloneOpen })
		a := w.activeApp()
		if a.cloneURL != "https://github.com/octo/missing" || filepath.Base(a.cloneDestination) != "missing" || a.state != stateEmpty {
			t.Errorf("%s: %q into %q, state %v", raw, a.cloneURL, a.cloneDestination, a.state)
		}
		// Another link does not touch the form the user is filling in.
		w.queue.enqueue("lazygitgo://clone?url=https://evil.example/x/y")
		w.updates.waitForUpdate(t)
		w.tester.Frame()
		if a.cloneURL != "https://github.com/octo/missing" || len(w.deepLinks.waiting) != 1 {
			t.Errorf("a second link changed the form to %q", a.cloneURL)
		}
	}
}

func TestDeepLinkAsksWhichClone(t *testing.T) {
	one, two := linkClone(t, "one", "git@github.com:octo/app.git"), linkClone(t, "two", "https://github.com/octo/app")
	linked := filepath.Join(filepath.Dir(one), "linked")
	runGitIn(t, one, "worktree", "add", "-q", "-b", "side", linked)
	w := newLinkWindow(t, "lazygitgo://open?repo=https://github.com/octo/app")
	w.know(one, linked)
	config := workbench.Config{Repos: []workbench.RepoConfig{{Path: two}}}
	if err := workbench.NewStore(w.pathUserData).SaveConfig(config); err != nil {
		t.Fatal(err)
	}
	w.show()
	w.until("question", func() bool { return w.activeApp().confirm != nil })
	request := w.activeApp().confirm
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		w.tester.Frame()
		saveScreenshot(t, shots, "deep-link-clones", w.tester)
	}
	// The worktree is not a clone of its own.
	if len(request.choices) != 2 || request.choices[0].detail != one || request.choices[1].detail != two || w.repositoryCount() != 0 {
		t.Fatalf("asked %+v with %d open", request.choices, w.repositoryCount())
	}
	*request.choice = 1
	w.activeApp().acceptConfirm()
	redraw()
	w.until("chosen clone", func() bool { a := w.activeApp(); return a.state == stateReady && cleanRepoPath(a.snapshot.Root) == two })
}

func TestDeepLinkToAnUnknownFolderAsksFirst(t *testing.T) {
	folder := linkClone(t, "stranger", "https://github.com/octo/stranger")
	w := newLinkWindow(t, "lazygitgo://open?path="+folder)
	w.show()
	w.until("question", func() bool { return w.activeApp().confirm != nil })
	if got := w.activeApp().confirm.detail; got != folder || w.repositoryCount() != 0 {
		t.Fatalf("asked about %q with %d open", got, w.repositoryCount())
	}
	w.tester.Frame()
	if !w.tester.HasText(folder) {
		t.Error("the question does not show the whole path")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "deep-link-folder", w.tester)
	}
	// The next link waits for the answer.
	w.queue.enqueue("lazygitgo://open?path=" + folder + "/nowhere")
	w.updates.waitForUpdate(t)
	w.tester.Frame()
	if len(w.deepLinks.waiting) != 1 {
		t.Fatal("a second link did not wait")
	}
	w.activeApp().cancelConfirm()
	redraw()
	w.until("word on the missing folder", func() bool { return w.idle() && w.toast("The folder of this link does not exist") })
	if w.repositoryCount() != 0 {
		t.Fatal("a refused folder was opened")
	}

	w.queue.enqueue("lazygitgo://open?path=" + folder)
	w.until("question again", func() bool { return w.activeApp().confirm != nil })
	w.activeApp().acceptConfirm()
	redraw()
	w.until("folder", func() bool {
		a := w.activeApp()
		return a.state == stateReady && cleanRepoPath(a.snapshot.Root) == folder
	})
	// Now it is known.
	w.showHome()
	w.queue.enqueue("lazygitgo://open?path=" + folder)
	w.until("folder again", func() bool { return w.idle() && w.activeApp().state == stateReady })
	if w.activeApp().confirm != nil {
		t.Error("an open folder was asked about")
	}
}

func TestInvalidAndEndlessDeepLinks(t *testing.T) {
	q := &externalLinkQueue{}
	for range 100 {
		q.enqueue("lazygitgo://" + strings.Repeat("x", 1<<16))
	}
	if len(q.pending) != maxWaitingLinks || len(q.pending[0]) > maxDeepLink+1 {
		t.Fatalf("%d links kept, the first of %d bytes", len(q.pending), len(q.pending[0]))
	}
	w := newLinkWindow(t, "lazygitgo://open?repo=ext::sh")
	w.show()
	if !w.toast("This link cannot be opened") || !w.idle() || w.repositoryCount() != 0 {
		t.Fatalf("a refused link left %+v, %q", w.deepLinks, w.tester.Texts())
	}
}

// linkSession answers gh for one pull request.
type linkSession struct {
	fakeSession
	url string
}

func (*linkSession) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (s *linkSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	switch {
	case len(args) > 2 && args[0] == "pr" && args[1] == "view" && args[2] == "7":
		return `{"number":7,"title":"Check the fuel","state":"MERGED","url":"` + s.url + `","headRefName":"fuel","baseRefName":"main"}`, nil
	case len(args) > 1 && args[0] == "pr" && args[1] == "list":
		return "[]", nil
	}
	return "{}", nil
}

func TestDeepLinkToAPullRequest(t *testing.T) {
	for address, shown := range map[string]bool{"https://github.com/octo/project/pull/7": true, "https://github.com/upstream/project/pull/7": false} {
		h := menuTestApp(t)
		snapshot := repository.Snapshot{Branch: "main", Remotes: []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}}}}
		h.app.snapshot, h.app.session, h.app.state = snapshot, &linkSession{fakeSession: fakeSession{snapshot: snapshot}, url: address}, stateReady
		h.app.linkTarget = &deepLinkTarget{link: deepLink{repo: "https://github.com/octo/project", pr: 7}, generation: h.app.generation}
		h.app.followLinkTarget()
		if shown {
			h.waitFor(t, "the request", func() bool { item, ok := h.app.selectedChangeRequest(); return ok && item.Title == "Check the fuel" })
			continue
		}
		// A fork lists its parent's requests, where 7 is another one.
		h.waitFor(t, "the refusal", func() bool {
			h.refresh()
			return h.tester.HasText("The link is for another repository")
		})
		if _, ok := h.app.selectedChangeRequest(); ok {
			t.Error("another project's request was shown")
		}
	}
}

func TestDeepLinkToAnIssue(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.app.setWorkspaceTab(sectionChanges)
	h.app.linkTarget = &deepLinkTarget{link: deepLink{repo: "https://github.com/octo/project", issue: 11}, generation: h.app.generation}
	h.app.followLinkTarget()
	h.waitFor(t, "the issue", func() bool {
		issue, ok := h.app.selectedIssue()
		return ok && issue.Number == 11 && h.app.workspaceTab == sectionIssues
	})
}

// A link does not bring back a page the user hid.
func TestDeepLinkAsksToShowAHiddenPage(t *testing.T) {
	h := menuTestApp(t)
	h.app.setSectionVisible(sectionHistory, false)
	h.app.setSectionVisible(sectionGraph, false)
	h.app.linkTarget = &deepLinkTarget{link: deepLink{repo: "https://github.com/octo/project", commit: "c1c1c1c1"}, generation: h.app.generation}
	h.app.followLinkTarget()
	if h.app.sectionVisible(sectionHistory) || isCommitSection(h.app.workspaceTab) {
		t.Fatal("the link changed which pages show")
	}
	h.refresh()
	h.clickAndSettle(t, "Show the page")
	if h.app.workspaceTab != sectionHistory {
		t.Error("the page was not shown on request")
	}
}

// A repository on an SSH host is found by its open tab alone: reading a closed
// one would connect.
func TestDeepLinkNeverReadsAClosedRemoteRepository(t *testing.T) {
	const host = "ssh://profile/srv/app"
	w := newLinkWindow(t)
	w.know(host, "/work/app")
	if got := storedLinkFolders(w.pathUserData); !slices.Equal(got, []string{"/work/app"}) {
		t.Errorf("would read %q", got)
	}
	readyShellTab(w.shell, "/work/app")
	open := readyShellTab(w.shell, host)
	open.app.session = &fakeSession{}
	open.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/app.git"}}}
	folders, matched := w.openLinkFolders(deepLink{repo: "https://github.com/octo/app"})
	if slices.Contains(folders, host) || len(matched) != 1 || matched[0].path != host {
		t.Fatalf("folders %q, matched %+v", folders, matched)
	}
	found := findLinkedClones(context.Background(), "https://github.com/octo/app", matched, nil, nil)
	if !slices.Equal(found, []string{host}) {
		t.Fatalf("found %q", found)
	}
	tabs := len(w.tabs)
	w.openLinkedRepository(found[0], deepLink{})
	if w.activeTab() != open || len(w.tabs) != tabs {
		t.Error("the link did not go to the open tab")
	}
}

func TestDeepLinkTargetOfAnotherOpeningIsDropped(t *testing.T) {
	h := menuTestApp(t)
	before := h.app.workspaceTab
	h.app.linkTarget = &deepLinkTarget{link: deepLink{repo: "https://github.com/octo/project", commit: "c1c1c1c1"}, generation: h.app.generation + 1}
	h.app.followLinkTarget()
	if h.app.linkTarget != nil || h.app.workspaceTab != before {
		t.Error("a link for another folder moved this page")
	}
}
