package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// giteaHost is a small Gitea over bare repositories on disk: the app's own
// client talks to it, and Git pushes to what it serves.
type giteaHost struct {
	*httptest.Server
	t   *testing.T
	dir string

	mu sync.Mutex
	// projects are what the server says of each project.
	projects map[string]map[string]any
	pulls    []map[string]any
	// talk, reviews and lines are what was said of the first request: comments,
	// reviews and the comments of those on lines, by the review's id.
	talk, reviews []map[string]any
	lines         map[string][]map[string]any
	// said is what Git answered for the server.
	said map[string]string
	// assets counts the files that were attached.
	assets int
	// asked are the calls that would change something, with their bodies.
	asked []hostCall
	// readOnly refuses them as a token without write scopes is refused.
	readOnly bool
	// refuse, when set, answers a call in place of the server.
	refuse func(method, path string) (status int, message string)
}

type hostCall struct {
	method, path string
	body         map[string]any
}

func newGiteaHost(t *testing.T) *giteaHost {
	t.Helper()
	host := &giteaHost{t: t, dir: t.TempDir(), projects: map[string]map[string]any{}}
	host.Server = httptest.NewServer(http.HandlerFunc(host.serve))
	t.Cleanup(host.Close)
	return host
}

func (g *giteaHost) bare(project string) string { return filepath.Join(g.dir, project+".git") }

// project makes an empty project the account may push to.
func (g *giteaHost) project(name string) string {
	g.t.Helper()
	runTestGit(g.t, g.dir, "init", "-q", "--bare", "--initial-branch=main", g.bare(name))
	g.projects[name] = map[string]any{
		"full_name": name, "default_branch": "main", "html_url": g.URL + "/" + name, "has_pull_requests": true,
		"permissions": map[string]bool{"pull": true, "push": true},
	}
	return g.bare(name)
}

func (g *giteaHost) set(project, key string, value any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.projects[project][key] = value
}

func (g *giteaHost) tip(project, branch string) string {
	out, err := exec.Command("git", "-C", g.bare(project), "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// changes are the calls recorded with this method whose path ends in suffix.
func (g *giteaHost) changes(method, suffix string) []map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	var found []map[string]any
	for _, call := range g.asked {
		if call.method == method && strings.HasSuffix(call.path, suffix) {
			found = append(found, call.body)
		}
	}
	return found
}

// openPull opens a request from head, "branch" or "owner:branch", in project.
func (g *giteaHost) openPull(project, head, base, title, body string) map[string]any {
	from, branch := project, head
	if owner, name, ok := strings.Cut(head, ":"); ok {
		_, repo, _ := strings.Cut(project, "/")
		from, branch = owner+"/"+repo, name
	}
	side := func(project, branch string) map[string]any {
		return map[string]any{"ref": branch, "label": branch, "sha": g.tip(project, branch),
			"repo": map[string]any{"full_name": project, "html_url": g.URL + "/" + project}}
	}
	number := len(g.pulls) + 1
	if g.tip(from, branch) != "" {
		// The server keeps the code under the request's number.
		g.git("fetch", "-q", g.bare(from), fmt.Sprintf("refs/heads/%s:refs/pull/%d/head", branch, number))
	}
	pull := map[string]any{
		"number": number, "title": title, "body": body, "state": "open", "html_url": fmt.Sprintf("%s/%s/pulls/%d", g.URL, project, number),
		"user": map[string]any{"login": "me"}, "merge_base": g.git("merge-base", g.tip(project, base), g.tip(from, branch)), "head": side(from, branch), "base": side(project, base), "mergeable": true,
		"created_at": "2026-12-24T10:00:00Z", "updated_at": "2026-12-24T10:00:00Z",
	}
	g.pulls = append(g.pulls, pull)
	if g.tip(from, branch) != "" {
		g.git("diff", g.span(pull, "..."))
		g.part(pull, "files")
		g.part(pull, "commits")
	}
	return pull
}

func (g *giteaHost) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	answer := func(status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}
	fail := func(status int, message string) { answer(status, map[string]string{"message": message}) }
	probe := strings.HasSuffix(path, "/issues/0/comments") || strings.HasSuffix(path, "/pulls/0/merge")
	var body map[string]any
	if r.Method != http.MethodGet && !probe {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		g.asked = append(g.asked, hostCall{r.Method, path, body})
	}
	if g.refuse != nil {
		if status, message := g.refuse(r.Method, path); status != 0 {
			fail(status, message)
			return
		}
	}
	if r.Method != http.MethodGet && g.readOnly {
		fail(http.StatusForbidden, "token does not have at least one of required scope(s), required=[write:repository]")
		return
	}
	if path == "version" {
		answer(http.StatusOK, map[string]any{"version": "1.25.0"})
		return
	}
	if path == "user" {
		answer(http.StatusOK, map[string]any{"login": "me"})
		return
	}
	if path == "settings/attachment" {
		answer(http.StatusOK, map[string]any{"enabled": true, "allowed_types": ".png,.log,.mp4", "max_size": 4})
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(path, "repos/"), "/", 3)
	if !strings.HasPrefix(path, "repos/") || len(parts) < 2 || g.projects[parts[0]+"/"+parts[1]] == nil {
		fail(http.StatusNotFound, "not found")
		return
	}
	project, rest := parts[0]+"/"+parts[1], ""
	if len(parts) == 3 {
		rest = parts[2]
	}
	if name, ok := strings.CutSuffix(rest, ".diff"); ok {
		number, _ := strconv.Atoi(strings.TrimPrefix(name, "pulls/"))
		_, _ = io.WriteString(w, g.git("diff", g.span(g.pulls[number-1], "...")))
		return
	}
	number := 0
	if name, ok := strings.CutPrefix(rest, "pulls/"); ok {
		name, rest, _ = strings.Cut(name, "/")
		number, _ = strconv.Atoi(name)
		rest = strings.TrimSuffix("pulls/N/"+rest, "/")
	}
	if number > 0 && number <= len(g.pulls) && r.Method == http.MethodGet && r.URL.Query().Get("page") != "2" {
		if part, ok := g.part(g.pulls[number-1], strings.TrimPrefix(rest, "pulls/N/")); ok {
			answer(http.StatusOK, part)
			return
		}
	}
	switch {
	case strings.HasPrefix(rest, "commits/"):
		answer(http.StatusOK, map[string]any{})
	case strings.HasSuffix(rest, "/assets") && r.Method == http.MethodPost:
		g.assets++
		answer(http.StatusCreated, map[string]any{"uuid": fmt.Sprintf("file-%d", g.assets)})
	case strings.HasPrefix(rest, "issues/") && strings.HasSuffix(rest, "/comments") && r.Method == http.MethodPost:
		answer(http.StatusCreated, map[string]any{"id": 91})
	case strings.HasPrefix(rest, "issues/") && r.Method == http.MethodPatch && !strings.Contains(rest, "comments/"):
		answer(http.StatusCreated, map[string]any{})
	case strings.HasPrefix(rest, "issues/") && strings.HasSuffix(rest, "/comments") && r.Method == http.MethodGet:
		answer(http.StatusOK, append([]map[string]any{}, g.talk...))
	case strings.HasPrefix(rest, "contents/") && r.Method == http.MethodGet:
		text := g.git("show", r.URL.Query().Get("ref")+":"+strings.TrimPrefix(rest, "contents/")) + "\n"
		answer(http.StatusOK, map[string]any{"type": "file", "encoding": "base64", "sha": "blob", "content": base64.StdEncoding.EncodeToString([]byte(text))})
	case strings.HasPrefix(rest, "issues/comments/") && !strings.Contains(rest, "/assets"):
		said := g.comment(strings.TrimPrefix(rest, "issues/comments/"))
		if text, ok := body["body"].(string); ok && said != nil && r.Method == http.MethodPatch {
			said["body"] = text
		}
		if said == nil {
			said = map[string]any{}
		}
		answer(http.StatusOK, said)
	case strings.HasPrefix(rest, "contents/"), strings.HasPrefix(rest, "issues/comments/"):
		answer(http.StatusOK, map[string]any{})
	case number > 0 && r.Method == http.MethodPatch:
		pull := g.pulls[number-1]
		for _, key := range []string{"title", "body"} {
			if body[key] != nil {
				pull[key] = body[key]
			}
		}
		answer(http.StatusCreated, pull)
	case number > 0 && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case rest == "":
		answer(http.StatusOK, g.projects[project])
	case rest == "reviewers":
		answer(http.StatusOK, []map[string]any{{"login": "ann", "full_name": "Ann Lee"}, {"login": "bob"}})
	case rest == "forks" && r.Method == http.MethodPost:
		_, name, _ := strings.Cut(project, "/")
		runTestGit(g.t, g.dir, "clone", "-q", "--bare", g.bare(project), g.bare("me/"+name))
		fork := map[string]any{"full_name": "me/" + name, "owner": map[string]any{"login": "me"}, "ssh_url": g.bare("me/" + name),
			"html_url": g.URL + "/me/" + name, "default_branch": "main", "parent": map[string]any{"full_name": project}}
		g.projects["me/"+name] = fork
		answer(http.StatusAccepted, fork)
	case rest == "pulls" && r.Method == http.MethodPost:
		g.create(project, body, answer, fail)
	case rest == "pulls":
		found := []map[string]any{}
		for _, pull := range g.pulls {
			if state := r.URL.Query().Get("state"); g.projectOf(pull) == project && (state == "all" || pull["state"] == state) {
				found = append(found, pull)
			}
		}
		w.Header().Set("X-Total-Count", strconv.Itoa(len(found)))
		if page := r.URL.Query().Get("page"); page != "" && page != "1" {
			found = found[:0]
		}
		answer(http.StatusOK, found)
	case number > 0 && number <= len(g.pulls) && rest == "pulls/N" && r.Method == http.MethodGet:
		answer(http.StatusOK, g.pulls[number-1])
	case number > 0 && number <= len(g.pulls) && r.Method == http.MethodPatch:
		if text, ok := body["body"].(string); ok {
			g.pulls[number-1]["body"] = text
		}
		answer(http.StatusCreated, g.pulls[number-1])
	case number > 0 && r.Method == http.MethodPost:
		if comments, ok := body["comments"].([]any); ok && g.lines != nil {
			g.lines["90"] = nil
			for i, comment := range comments {
				said, _ := comment.(map[string]any)["body"].(string)
				g.lines["90"] = append(g.lines["90"], map[string]any{"id": 92 + i, "body": said})
			}
		}
		answer(http.StatusCreated, map[string]any{"id": 90})
	case r.Method == http.MethodGet:
		answer(http.StatusOK, []any{})
	default:
		fail(http.StatusNotFound, "not found")
	}
}

// git reads octo/app, which has the code of every request. What it answered
// once it still says when the code is gone, as a server keeps a request's diff.
func (g *giteaHost) git(args ...string) string {
	key := strings.Join(args, " ")
	if said, ok := g.said[key]; ok && exec.Command("git", append([]string{"-C", g.bare("octo/app")}, args...)...).Run() != nil {
		return said
	}
	said := runTestGit(g.t, g.bare("octo/app"), args...)
	if g.said == nil {
		g.said = map[string]string{}
	}
	g.said[key] = said
	return said
}

func (g *giteaHost) span(pull map[string]any, dots string) string {
	return pull["merge_base"].(string) + dots + pull["head"].(map[string]any)["sha"].(string)
}

// comment is one that was made of the first request, by its id, or nil.
func (g *giteaHost) comment(id string) map[string]any {
	all := slices.Clone(g.talk)
	for _, lines := range g.lines {
		all = append(all, lines...)
	}
	for _, said := range all {
		if fmt.Sprint(said["id"]) == id {
			return said
		}
	}
	return nil
}

// part is what the server says of one side of a request.
func (g *giteaHost) part(pull map[string]any, name string) (any, bool) {
	if id, ok := strings.CutPrefix(name, "reviews/"); ok {
		id, ok = strings.CutSuffix(id, "/comments")
		return append([]map[string]any{}, g.lines[id]...), ok
	}
	list := []map[string]any{}
	switch name {
	case "files":
		for line := range strings.Lines(g.git("diff", "--numstat", g.span(pull, "..."))) {
			fields := strings.Fields(line)
			added, _ := strconv.Atoi(fields[0])
			removed, _ := strconv.Atoi(fields[1])
			list = append(list, map[string]any{"filename": fields[2], "status": "changed", "additions": added, "deletions": removed})
		}
	case "commits":
		for line := range strings.Lines(g.git("log", "--format=%H %s", g.span(pull, ".."))) {
			sha, subject, _ := strings.Cut(strings.TrimSpace(line), " ")
			list = append(list, map[string]any{"sha": sha, "commit": map[string]any{"message": subject, "author": map[string]any{"name": "Me", "date": "2026-12-24T09:00:00Z"}}})
		}
	case "reviews":
		list = append(list, g.reviews...)
	default:
		return nil, false
	}
	return list, true
}

func (g *giteaHost) projectOf(pull map[string]any) string {
	return pull["base"].(map[string]any)["repo"].(map[string]any)["full_name"].(string)
}

func (g *giteaHost) create(project string, body map[string]any, answer func(int, any), fail func(int, string)) {
	word := func(key string) string { text, _ := body[key].(string); return text }
	from, branch := project, word("head")
	if owner, name, ok := strings.Cut(branch, ":"); ok {
		_, repo, _ := strings.Cut(project, "/")
		from, branch = owner+"/"+repo, name
	}
	if g.projects[from] == nil || g.tip(from, branch) == "" || g.tip(project, word("base")) == "" {
		fail(http.StatusNotFound, "The target couldn't be found.")
		return
	}
	for _, pull := range g.pulls {
		head := pull["head"].(map[string]any)
		if pull["state"] == "open" && head["ref"] == branch && head["repo"].(map[string]any)["full_name"] == from &&
			pull["base"].(map[string]any)["ref"] == word("base") && g.projectOf(pull) == project {
			fail(http.StatusConflict, "pull request already exists for these targets")
			return
		}
	}
	answer(http.StatusCreated, g.openPull(project, word("head"), word("base"), word("title"), word("body")))
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "user.name=Me", "-c", "user.email=me@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// hostedWork is the app on a clone of a project of a giteaHost.
type hostedWork struct {
	*harness
	t    *testing.T
	host *giteaHost
	dir  string
}

// newHostedWork clones octo/app, which has one commit on main. prepare works on
// the clone and the server before the app opens it.
func newHostedWork(t *testing.T, prepare func(w *hostedWork)) *hostedWork {
	t.Helper()
	w := &hostedWork{t: t, host: newGiteaHost(t), dir: filepath.Join(t.TempDir(), "app")}
	bare := w.host.project("octo/app")
	runTestGit(t, w.host.dir, "clone", "-q", bare, w.dir)
	w.git("checkout", "-q", "-B", "main")
	w.commit("readme.txt", "one\ntwo\nthree\n", "Begin")
	w.git("push", "-q", "-u", "origin", "main")
	w.git("remote", "set-head", "origin", "main")
	if prepare != nil {
		prepare(w)
	}
	w.harness = menuTestApp(t)
	w.open()
	return w
}

func (w *hostedWork) git(args ...string) string { w.t.Helper(); return runTestGit(w.t, w.dir, args...) }

func (w *hostedWork) commit(path, content, message string) {
	w.t.Helper()
	file := filepath.Join(w.dir, path)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
	w.git("add", "-A")
	w.git("commit", "-q", "-m", message)
}

// fork makes me/app and the remote that leads to it. origin is the fork then,
// as it is after gh repo clone, and octo/app is upstream.
func (w *hostedWork) fork() {
	w.t.Helper()
	bare := w.host.project("me/app")
	w.host.projects["me/app"]["parent"] = map[string]any{"full_name": "octo/app"}
	w.host.projects["octo/app"]["permissions"] = map[string]bool{"pull": true, "push": false}
	w.git("remote", "rename", "origin", "upstream")
	w.git("remote", "add", "origin", bare)
	w.git("push", "-q", "origin", "main")
}

// open shows the repository as the app would, signed in to the server.
func (w *hostedWork) open() {
	w.t.Helper()
	session, err := (repository.Opener{}).Open(context.Background(), w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	a := w.app
	a.path, a.snapshot, a.session, a.state = w.dir, snapshot, session, stateReady
	a.sshSecretBackend = &fakeSSHKeychain{}
	a.openExternalURL = func(string) {}
	key := a.remoteWebRepositoryKey()
	pages := map[string]string{"me": w.host.URL + "/me/app"}
	for _, remote := range snapshot.Remotes {
		for _, address := range remote.URLs {
			if rest, err := filepath.Rel(w.host.dir, address); err == nil && !strings.HasPrefix(rest, "..") {
				pages[remote.Name] = w.host.URL + "/" + strings.TrimSuffix(filepath.ToSlash(rest), ".git")
			}
		}
	}
	a.settings.RemoteWebURLs = map[string]map[string]string{key: pages}
	account := hostingAccount{ID: "test", Name: "Test", Provider: hostingProviderGitea, URL: w.host.URL}
	a.settings.HostingAccounts = []hostingAccount{account}
	a.settings.HostingBindings = map[string]hostingBinding{key: {ProfileID: account.ID, Project: "octo/app"}}
	if err := a.sshSecrets().Set(hostingSecretRef(account), "test"); err != nil {
		w.t.Fatal(err)
	}
	a.applyHostingAccess(session)
	w.refresh()
}

// form opens the new request form and waits until all of it was read.
func (w *hostedWork) form() *newRequestForm {
	w.t.Helper()
	w.app.openNewRequest()
	w.formRead()
	return &w.app.newRequest
}

func (w *hostedWork) formRead() {
	w.t.Helper()
	form := &w.app.newRequest
	w.until("the form", func() bool {
		return form.open && !form.server.busy && !form.facts.busy && (form.facts.of != "" || form.facts.err != "" || form.server.err != "")
	})
}

// until waits for work in the background, which may take several updates.
func (w *hostedWork) until(what string, done func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			form := &w.app.newRequest
			issueShot(w.t, w.harness, "stuck-"+strings.ReplaceAll(w.t.Name(), "/", "-"))
			cr := &w.app.changeRequests
			w.t.Logf("requests: loaded %v loading %v err %q items %d detail busy %v err %q", cr.loaded, cr.loading, cr.err, len(cr.items), cr.detailLoading, cr.detailErr)
			w.t.Fatalf("%s did not happen; form err %q, server err %q, facts err %q of %q, busy %v %v %v %v; screen %q", what,
				form.err, form.server.err, form.facts.err, form.facts.of, form.server.busy, form.facts.busy, form.pushing, form.sending, w.texts())
		}
		w.updates.flushPending()
		w.refresh()
	}
	w.refresh()
	w.refresh()
}

func (w *hostedWork) click(label string) {
	w.t.Helper()
	w.refresh()
	w.refresh()
	if err := w.tester.Click(label); err != nil {
		w.t.Fatalf("%s: %v: %q", label, err, w.texts())
	}
	w.refresh()
}

// says reports whether a line of the form holds this text.
func (w *hostedWork) says(text string) bool {
	w.refresh()
	return slices.ContainsFunc(w.texts(), func(line string) bool { return strings.Contains(line, text) })
}
