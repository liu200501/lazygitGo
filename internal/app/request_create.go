package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// Opening a pull or merge request in a dialog of the app's own. The branch is
// pushed first where that is needed, to a fork where it belongs in one, and
// what stands in the way is said before anything is sent. What was written
// stays when the dialog is closed, until the request is open.

// newRequestText is what is written of a request.
type newRequestText struct {
	title, body string
	// givenTitle and givenBody are what the form filled in. It fills them in
	// anew for another branch, as long as they were left alone.
	givenTitle, givenBody string
	draft                 bool
	reviewers             []pickItem
}

func (t newRequestText) written() bool {
	return t.title != t.givenTitle || t.body != t.givenBody || len(t.reviewers) > 0
}

// requestTemplate is a description of the project's to begin with. Those for
// issues may come with a title.
type requestTemplate struct{ name, title, text string }

// newRequestServer is what the server says about opening a request there.
type newRequestServer struct {
	forge.CreateOptions
	serial     uint64
	busy, read bool
	err        string
	// readOnly is why the token opens none, as UI text.
	readOnly  string
	templates []requestTemplate
}

// newRequestFacts is what the branch would bring, as far as it is known here.
type newRequestFacts struct {
	repository.RequestSource
	serial uint64
	cancel context.CancelFunc
	// of is the branch and the target they were read for.
	of        string
	busy      bool
	err       string
	conflicts int
	// twins are the open requests of the same branch, and twinsOf that branch.
	twins   []forge.ChangeRequest
	twinsOf string
}

type newRequestForm struct {
	open   bool
	branch repository.RequestBranch
	// target is the branch it goes into. targetChosen says the reader picked
	// it, so the server's default does not take its place.
	target       string
	targetChosen bool
	text         newRequestText
	// aside is what was written for other branches.
	aside map[string]newRequestText
	// template is the name of the one the description began with.
	template string
	// leaveOut says the commits the server lacks stay out of the request.
	leaveOut bool
	// commits says that they are listed.
	commits bool

	server newRequestServer
	facts  newRequestFacts

	// seen is the snapshot the form was read for, with what its refs and its
	// remotes were then.
	seen          uint64
	refs, remotes string

	forking, pushing, sending bool
	err                       string
}

const (
	noteTells = iota
	noteWarns
	noteStops // nothing can be sent before this is changed
)

// requestNote is a line of the form that says what stands in the way, or what
// is worth knowing, with the words of the buttons that help.
type requestNote struct {
	kind          int
	text          string // as it is shown
	action, other string // untranslated, "" for none
}

func (f *newRequestForm) stop() {
	if f.facts.cancel != nil {
		f.facts.cancel()
	}
}

// resetNewRequest forgets the form of the repository that was left.
func (a *app) resetNewRequest() {
	a.newRequest.stop()
	server, facts := a.newRequest.server.serial+1, a.newRequest.facts.serial+1
	a.newRequest = newRequestForm{}
	a.newRequest.server.serial, a.newRequest.facts.serial = server, facts
}

// newRequestTitle names a new request the way the provider does.
func (a *app) newRequestTitle() string {
	if provider, _, _ := a.newRequestProject(); provider == forge.GitLab {
		return "New merge request"
	}
	return "New pull request"
}

// requestCreateInApp says the New pull request button opens the app's own form.
// Whether the server takes one is said there.
func (a *app) requestCreateInApp() bool {
	return !a.jjMode() && a.canMutateGitWorkspace() && !a.gerritProject()
}

// --- branches ---

// requestBranchText is how a branch is written in the form: as Git names it.
func requestBranchText(branch repository.RequestBranch) string {
	if branch.Local != "" || branch.Remote == "" {
		return branch.Local
	}
	return branch.Remote + "/" + branch.Branch
}

func (a *app) currentRequestBranch() repository.RequestBranch {
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			return repository.RequestBranch{Local: branch.Name}
		}
	}
	return repository.RequestBranch{}
}

// requestBranches are the branches a request can come from: those here, the
// current one first, then those only a remote has.
func (a *app) requestBranches() []string {
	var names []string
	local := make(map[string]bool, len(a.snapshot.Branches))
	for _, branch := range a.snapshot.Branches {
		switch {
		case branch.DetachedHead:
			continue
		case branch.Head:
			names = append([]string{branch.Name}, names...)
		default:
			names = append(names, branch.Name)
		}
		local[branch.Name] = true
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if branch.Name != "HEAD" && !local[branch.Name] {
				names = append(names, remote.Name+"/"+branch.Name)
			}
		}
	}
	return names
}

func (a *app) requestBranchNamed(text string) repository.RequestBranch {
	if a.localBranchListed(text) {
		return repository.RequestBranch{Local: text}
	}
	for _, remote := range a.snapshot.Remotes {
		if name, ok := strings.CutPrefix(text, remote.Name+"/"); ok &&
			slices.ContainsFunc(remote.Branches, func(b repository.RemoteBranch) bool { return b.Name == name }) {
			return repository.RequestBranch{Remote: remote.Name, Branch: name}
		}
	}
	return repository.RequestBranch{}
}

// requestTargets are the branches of a remote a request can go into, the chosen
// one first. source is where it comes from, which it cannot go into.
func (a *app) requestTargets(remote, source, target string) []string {
	var targets []string
	for _, r := range a.snapshot.Remotes {
		if r.Name != remote {
			continue
		}
		for _, branch := range r.Branches {
			if branch.Name != source && branch.Name != "HEAD" && branch.Name != target {
				targets = append(targets, branch.Name)
			}
		}
	}
	if target != "" && target != source {
		targets = append([]string{target}, targets...)
	}
	return targets
}

// --- projects ---

// newRequestProject is where the request goes: the server's word once it was
// asked, until then what the remotes say.
func (a *app) newRequestProject() (provider forge.Provider, project, page string) {
	if server := a.newRequest.server; server.read && server.Provider != "" {
		return server.Provider, server.Project, server.URL
	}
	name, page := a.changeRequestRemoteProject()
	provider = forge.Provider(name)
	if a.changeRequests.provider != "" {
		provider = a.changeRequests.provider
	}
	if parsed, err := url.Parse(page); err == nil && page != "" {
		project = hostingProjectPath(provider, parsed.Path, "")
	}
	return provider, project, page
}

// remoteProject is the project a remote leads to as its server names it. here
// says that this is the server the request goes to.
func (a *app) remoteProject(remote repository.Remote) (project string, here bool) {
	provider, target, page := a.newRequestProject()
	parsed, err := url.Parse(a.remoteWebAddress(remote))
	if err != nil || parsed.Host == "" {
		return "", false
	}
	root := ""
	if at, err := url.Parse(page); err == nil && provider == forge.GitLab {
		root = strings.TrimSuffix(strings.Trim(at.Path, "/"), target)
	}
	return hostingProjectPath(provider, parsed.Path, root), a.sameHostingServer(parsed.String(), page)
}

// newRequestRemote is the remote of the project the request goes into, or ""
// where none leads there.
func (a *app) newRequestRemote() string {
	_, target, _ := a.newRequestProject()
	for _, remote := range a.snapshot.Remotes {
		if project, here := a.remoteProject(remote); here && strings.EqualFold(project, target) {
			return remote.Name
		}
	}
	if a.newRequest.server.read {
		return ""
	}
	return a.requestRemoteName()
}

func (a *app) remoteNamed(name string) (repository.Remote, bool) {
	at := slices.IndexFunc(a.snapshot.Remotes, func(r repository.Remote) bool { return r.Name == name })
	if at < 0 {
		return repository.Remote{}, false
	}
	return a.snapshot.Remotes[at], true
}

// newRequestSource is the project the branch is in, or goes to, and whether the
// server of the request has it. fork is empty for the request's own project.
func (a *app) newRequestSource() (fork string, here bool) {
	remote, ok := a.remoteNamed(a.newRequest.facts.Remote)
	if !ok {
		return "", false
	}
	project, here := a.remoteProject(remote)
	if _, target, _ := a.newRequestProject(); strings.EqualFold(project, target) {
		return "", here
	}
	return project, here
}

// pushRemotes are the remotes a branch can be pushed to for the request: those
// on its server.
func (a *app) pushRemotes() []string {
	var names []string
	for _, remote := range a.snapshot.Remotes {
		if _, here := a.remoteProject(remote); here {
			names = append(names, remote.Name)
		}
	}
	return names
}

// --- opening and reading ---

// openNewRequest shows the form for the current branch.
func (a *app) openNewRequest() { a.openNewRequestFrom(a.currentRequestBranch()) }

// openNewRequestFrom shows the form for a branch, with what was written for it
// before.
func (a *app) openNewRequestFrom(branch repository.RequestBranch) {
	if a.session == nil || !a.canMutateGitWorkspace() {
		return
	}
	if a.jjMode() {
		a.openJJRequestForm()
		return
	}
	form := &a.newRequest
	if a.newRequestBusy() {
		form.open = true
		return
	}
	if requestBranchText(branch) != requestBranchText(form.branch) {
		if form.text.written() {
			if form.aside == nil {
				form.aside = map[string]newRequestText{}
			}
			form.aside[requestBranchText(form.branch)] = form.text
		}
		form.text = form.aside[requestBranchText(branch)]
		delete(form.aside, requestBranchText(branch))
		form.branch, form.template, form.leaveOut = branch, "", false
	}
	form.open, form.err = true, ""
	form.seen, form.refs, form.remotes = a.snapshotSeq, refsSignature(a.snapshot), remotesSignature(a.snapshot.Remotes)
	if form.target == "" {
		form.target = a.guessedTarget()
	}
	a.readNewRequestServer()
	a.readNewRequestFacts()
}

func remotesSignature(remotes []repository.Remote) string {
	var b strings.Builder
	for _, remote := range remotes {
		fmt.Fprintf(&b, "%s\x00%q\x00", remote.Name, remote.URLs)
	}
	return b.String()
}

// followNewRequest reads the open form's branch again once the repository has
// changed under it: a commit, a pull, a new remote.
func (a *app) followNewRequest() {
	form := &a.newRequest
	if !form.open || form.seen == a.snapshotSeq || a.actionBusy || a.newRequestBusy() {
		return
	}
	form.seen = a.snapshotSeq
	refs, remotes := refsSignature(a.snapshot), remotesSignature(a.snapshot.Remotes)
	if refs == form.refs {
		return
	}
	if form.target == "" {
		form.target = a.guessedTarget()
	}
	if remotes != form.remotes {
		a.readNewRequestServer()
	}
	form.refs, form.remotes = refs, remotes
	a.readNewRequestFacts()
}

// newRequestBranchMade goes on with a branch that was made from the open form.
func (a *app) newRequestBranchMade(name string) {
	if form := &a.newRequest; form.open && !a.newRequestBusy() {
		form.branch, form.leaveOut, form.err = repository.RequestBranch{Local: name}, false, ""
		a.readNewRequestFacts()
	}
}

// guessedTarget is the default branch as the remote last told it, until the
// server is asked.
func (a *app) guessedTarget() string {
	remote, ok := a.remoteNamed(a.newRequestRemote())
	if !ok {
		return ""
	}
	if remote.DefaultBranch != "" {
		return remote.DefaultBranch
	}
	for _, name := range []string{"main", "master"} {
		if slices.ContainsFunc(remote.Branches, func(b repository.RemoteBranch) bool { return b.Name == name }) {
			return name
		}
	}
	return ""
}

func (a *app) setNewRequestBranch(text string) {
	form := &a.newRequest
	branch := a.requestBranchNamed(text)
	if branch == (repository.RequestBranch{}) || requestBranchText(branch) == requestBranchText(form.branch) {
		return
	}
	form.branch, form.leaveOut, form.err = branch, false, ""
	a.readNewRequestFacts()
}

func (a *app) setNewRequestTarget(target string) {
	form := &a.newRequest
	if target == "" || target == form.target {
		return
	}
	form.target, form.targetChosen, form.err = target, true, ""
	a.readNewRequestFacts()
}

// setNewRequestRemote chooses where the branch is pushed.
func (a *app) setNewRequestRemote(remote string) {
	form := &a.newRequest
	if form.branch.Local == "" || remote == "" || remote == form.facts.Remote {
		return
	}
	form.branch.Remote, form.leaveOut, form.err = remote, false, ""
	a.readNewRequestFacts()
}

// readNewRequestServer asks the server what a request there begins with, and
// whether the account may open one.
func (a *app) readNewRequestServer() {
	form := &a.newRequest
	runner, ok := a.session.(forgeCommandSession)
	if !ok || a.hostingNotApplied() || len(a.snapshot.Remotes) == 0 {
		return
	}
	a.applyHostingHints(a.session)
	form.server.serial++
	form.server.busy, form.server.err = true, ""
	serial, generation := form.server.serial, a.generation
	client := forge.NewCLIClient(runner)
	parent := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, hostingReadLimit)
		defer cancel()
		capabilities := readCapabilities(ctx, client)
		options, err := client.CreateOptions(ctx)
		readOnly := (<-capabilities).ReadOnly
		a.updateChanged(func() bool {
			server := &a.newRequest.server
			if generation != a.generation || serial != server.serial {
				return false
			}
			server.busy = false
			if err != nil {
				server.read, server.err = false, safeError(err)
				server.Provider = options.Provider
				return true
			}
			server.CreateOptions, server.readOnly, server.read = options, readOnly, true
			form := &a.newRequest
			if options.DefaultTarget != "" && !form.targetChosen {
				form.target = options.DefaultTarget
			}
			a.readNewRequestTemplates()
			a.readNewRequestFacts()
			return true
		})
	}()
}

// requestTemplateLimit is the most templates offered.
const requestTemplateLimit = 30

// readNewRequestTemplates reads the project's templates from the branch the
// server takes them from.
func (a *app) readNewRequestTemplates() {
	form := &a.newRequest
	remote := a.newRequestRemote()
	if remote == "" || form.server.DefaultTarget == "" {
		return
	}
	serial := form.server.serial
	a.readTemplates(form.server.Provider, "refs/remotes/"+remote+"/"+form.server.DefaultTarget, forge.RequestTemplates, func(templates []requestTemplate) bool {
		if serial != a.newRequest.server.serial {
			return false
		}
		a.newRequest.server.templates = templates
		a.fillNewRequest()
		return true
	})
}

// readTemplates reads the templates of a project as they are at a revision.
// done takes them on the UI thread, and says whether anything changed.
func (a *app) readTemplates(provider forge.Provider, revision string, among func(forge.Provider, []string) []forge.Template, done func([]requestTemplate) bool) {
	reader, ok := a.session.(repository.RequestSourceSession)
	folders := forge.TemplateFolders(provider)
	if !ok || len(folders) == 0 {
		return
	}
	generation, ctx := a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		files, err := reader.TemplateFiles(ctx, revision, folders)
		if err != nil {
			// The branch was not fetched yet. The form does without.
			return
		}
		var templates []requestTemplate
		for _, template := range among(provider, files) {
			if len(templates) == requestTemplateLimit {
				break
			}
			content, err := reader.FileText(ctx, revision, template.Path)
			if err != nil {
				continue
			}
			text, settings := forge.TemplateText(content)
			label := template.Name
			if settings["name"] != "" {
				label = settings["name"]
			}
			name := label
			for n := 2; slices.ContainsFunc(templates, func(t requestTemplate) bool { return t.name == name }); n++ {
				name = label + " (" + strconv.Itoa(n) + ")"
			}
			templates = append(templates, requestTemplate{name, settings["title"], text})
		}
		a.updateChanged(func() bool { return generation == a.generation && done(templates) })
	}()
}

// newRequestTargetRef is the target as it was last fetched, or "".
func (a *app) newRequestTargetRef() string {
	remote, target := a.newRequestRemote(), a.newRequest.target
	if remote == "" || target == "" {
		return ""
	}
	return "refs/remotes/" + remote + "/" + target
}

// readNewRequestFacts reads what the branch would bring, then whether it could
// be merged and whether it has a request already.
func (a *app) readNewRequestFacts() {
	form := &a.newRequest
	reader, ok := a.session.(repository.RequestSourceSession)
	form.stop()
	form.facts.serial++
	if !ok || form.branch == (repository.RequestBranch{}) || len(a.snapshot.Remotes) == 0 {
		form.facts = newRequestFacts{serial: form.facts.serial}
		return
	}
	branch, target := form.branch, a.newRequestTargetRef()
	of := requestBranchText(branch) + "\x00" + branch.Remote + "\x00" + target
	serial, generation := form.facts.serial, a.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	form.facts.cancel, form.facts.busy, form.facts.err = cancel, true, ""
	session := a.session
	current := func(facts *newRequestFacts) bool { return generation == a.generation && serial == facts.serial }
	go func() {
		defer a.recoverBackground()
		source, err := reader.RequestSource(ctx, branch, target)
		a.updateChanged(func() bool {
			facts := &a.newRequest.facts
			if !current(facts) {
				return false
			}
			facts.busy, facts.of, facts.conflicts = false, of, 0
			if facts.RequestSource = source; err != nil {
				facts.err = safeError(err)
				return true
			}
			if fork := a.forkToPushTo(); fork != "" {
				a.newRequest.branch.Remote = fork
				a.readNewRequestFacts()
				return true
			}
			a.fillNewRequest()
			a.readRequestTwins()
			return true
		})
		checker, able := session.(mergeCheckSession)
		if err != nil || !able || !source.Compared || source.Total == 0 || source.Unrelated {
			return
		}
		// Not into err, which the update above may still be reading.
		check, failed := checker.CheckMerge(repository.WithoutMergeCheckLog(ctx), target, source.Head)
		if failed != nil || len(check.Conflicts) == 0 {
			return
		}
		a.updateChanged(func() bool {
			facts := &a.newRequest.facts
			if !current(facts) {
				return false
			}
			facts.conflicts = len(check.Conflicts)
			return true
		})
	}()
}

// forkToPushTo is the remote a new branch goes to where the account may not push
// to the project itself, or "" where it goes well as it is.
func (a *app) forkToPushTo() string {
	form := &a.newRequest
	if !form.server.read || !form.server.NoPush || form.branch.Local == "" || form.branch.Remote != "" || form.facts.Pushed != "" {
		return ""
	}
	if fork, here := a.newRequestSource(); fork != "" || !here {
		return ""
	}
	for _, name := range a.pushRemotes() {
		if name != form.facts.Remote && name != a.newRequestRemote() {
			return name
		}
	}
	return ""
}

// readRequestTwins looks for open requests of the same branch.
func (a *app) readRequestTwins() {
	form := &a.newRequest
	runner, ok := a.session.(forgeCommandSession)
	if !ok || !form.server.read || form.facts.Pushed == "" {
		return
	}
	fork, here := a.newRequestSource()
	name := form.facts.RemoteBranch
	of := fork + "\x00" + name
	if !here || form.facts.twinsOf == of {
		return
	}
	form.facts.twins, form.facts.twinsOf = nil, of
	generation := a.generation
	client, parent := forge.NewCLIClient(runner), a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, hostingReadLimit)
		defer cancel()
		// Without the answer the server refuses a second one by itself.
		found, err := client.Search(ctx, forge.Query{State: forge.FilterOpen, SourceBranch: name}, 20)
		if err != nil {
			return
		}
		a.updateChanged(func() bool {
			facts := &a.newRequest.facts
			if generation != a.generation || facts.twinsOf != of {
				return false
			}
			facts.twins = slices.DeleteFunc(found, func(item forge.ChangeRequest) bool {
				if item.SourceBranch != name || item.CrossRepo != (fork != "") {
					return true
				}
				return fork != "" && item.SourceRepoURL != "" && !strings.HasSuffix(strings.ToLower(item.SourceRepoURL), "/"+strings.ToLower(fork))
			})
			return true
		})
	}()
}

// --- the text ---

// fillNewRequest writes what is known of the text, where the reader has left
// alone what the form wrote.
func (a *app) fillNewRequest() {
	form := &a.newRequest
	text := &form.text
	if text.title == text.givenTitle {
		title := ""
		if commits := form.facts.Commits; len(commits) > 0 {
			title = commits[0].Subject
		}
		text.title, text.givenTitle = title, title
	}
	if text.body == text.givenBody {
		body := form.givenDescription()
		text.body, text.givenBody = body, body
	}
}

// noTemplate is the choice of an empty description.
const noTemplate = "None"

// givenDescription is what the description begins with: the project's own, a
// template or what the only commit says.
func (f *newRequestForm) givenDescription() string {
	body := ""
	for i, template := range f.server.templates {
		if template.name == f.template || f.template == "" && i == 0 {
			body = template.text
		}
	}
	if body == "" && f.template == "" {
		body = f.server.Body
	}
	if body == "" && f.template != noTemplate && len(f.facts.Commits) == 1 && f.facts.Total == 1 {
		return f.facts.Commits[0].Body
	}
	if f.server.Provider == forge.GitLab {
		body = f.expandVariables(body)
	}
	return body
}

// expandVariables replaces what GitLab's page would in a template.
func (f *newRequestForm) expandVariables(text string) string {
	if !strings.Contains(text, "%{") {
		return text
	}
	commits := f.facts.Commits
	message := func(c repository.RequestCommit) string { return strings.TrimSpace(c.Subject + "\n\n" + c.Body) }
	first, several, about := "", "", ""
	var all, people []string
	for i := len(commits) - 1; i >= 0; i-- {
		commit := commits[i]
		if first == "" {
			first = message(commit)
		}
		if several == "" && commit.Body != "" {
			several, about = message(commit), commit.Body
		}
		all = append(all, "* "+strings.ReplaceAll(message(commit), "\n", "\n  "))
		for line := range strings.Lines(commit.Body) {
			line = strings.TrimSpace(line)
			if name, _, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "Co-authored-by") && !slices.Contains(people, line) {
				people = append(people, line)
			}
		}
	}
	return strings.NewReplacer(
		"%{source_branch}", f.facts.RemoteBranch, "%{target_branch}", f.target,
		"%{first_commit}", first, "%{first_multiline_commit}", several, "%{first_multiline_commit_description}", about,
		"%{all_commits}", strings.Join(all, "\n\n"), "%{co_authored_by}", strings.Join(people, "\n"),
	).Replace(text)
}

func (a *app) useRequestTemplate(name string) {
	form := &a.newRequest
	put := func() {
		form := &a.newRequest
		form.template = name
		body := form.givenDescription()
		form.text.body, form.text.givenBody = body, body
	}
	if form.text.body == form.text.givenBody {
		put()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Use another template", message: "Replace what you wrote in the description?",
		confirmLabel: "Replace", destructive: true, run: put,
	})
}

// titleIdeas are titles to choose from: what the commits say, and the branch's
// name in words.
func (f *newRequestForm) titleIdeas() []string {
	var ideas []string
	add := func(idea string) {
		if idea != "" && !slices.Contains(ideas, idea) {
			ideas = append(ideas, idea)
		}
	}
	for i, commit := range f.facts.Commits {
		if i < 10 {
			add(commit.Subject)
		}
	}
	add(branchInWords(f.facts.RemoteBranch))
	return ideas
}

// branchInWords makes "feature/add-login" say "Add login".
func branchInWords(branch string) string {
	branch = branch[strings.LastIndex(branch, "/")+1:]
	words := strings.Join(strings.FieldsFunc(branch, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) }), " ")
	first, size := utf8.DecodeRuneInString(words)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + words[size:]
}

// addCommitsToDescription lists the commits at the end of the description,
// oldest first.
func (a *app) addCommitsToDescription() {
	form := &a.newRequest
	var lines []string
	for _, commit := range slices.Backward(form.facts.Commits) {
		lines = append(lines, "- "+commit.Subject)
	}
	if len(lines) > 0 {
		form.text.body = strings.TrimSpace(strings.TrimSpace(form.text.body) + "\n\n" + strings.Join(lines, "\n"))
	}
}

// --- what stands in the way ---

func (a *app) newRequestBusy() bool {
	form := &a.newRequest
	return form.sending || (form.pushing || form.forking) && a.actionBusy
}

// needsPush says the server lacks commits that belong to the request.
func (f *newRequestForm) needsPush() bool {
	return f.branch.Local != "" && (f.facts.Pushed == "" || f.facts.Ahead > 0 && !f.leaveOut)
}

// brings counts the commits of the request.
func (f *newRequestForm) brings() int {
	if f.leaveOut && f.facts.Behind == 0 {
		return max(f.facts.Total-f.facts.Ahead, 0)
	}
	return f.facts.Total
}

// newRequestStop is why nothing can be sent as the form stands. Its text is
// empty where that can be done.
func (a *app) newRequestStop() requestNote {
	form := &a.newRequest
	server, facts := &form.server, &form.facts
	stop := func(text string, actions ...string) requestNote {
		note := requestNote{kind: noteStops, text: text}
		if len(actions) > 0 {
			note.action = actions[0]
		}
		if len(actions) > 1 {
			note.other = actions[1]
		}
		return note
	}
	switch {
	case a.hostingNotApplied():
		return stop(tr(hostingNotAppliedMessage), "Git setup")
	case len(a.snapshot.Remotes) == 0:
		return stop(tr("This repository has no remote yet. Add the address of its project first."), "Add remote")
	case server.err != "":
		return stop(server.err, "Try again", "Git setup")
	case server.read && server.Provider == forge.Gerrit:
		return stop(tr("Gerrit makes a change of each commit that is pushed for review."), "Push for review")
	case server.Blocked != "":
		return stop(tr(server.Blocked))
	case server.readOnly != "":
		return stop(tr(server.readOnly), "Git setup")
	case form.branch == (repository.RequestBranch{}):
		return stop(tr("Choose the branch the request comes from."))
	case facts.err != "":
		return stop(facts.err, "Try again")
	case facts.of == "" || !server.read:
		// Still being read; the form says so by itself.
		return requestNote{}
	}
	if _, known := a.remoteNamed(facts.Remote); !known && a.repositoryDetailsLoading {
		// The remote was just added.
		return requestNote{}
	}
	fork, here := a.newRequestSource()
	source := facts.RemoteBranch
	_, project, _ := a.newRequestProject()
	twin := slices.IndexFunc(facts.twins, func(item forge.ChangeRequest) bool { return item.TargetBranch == form.target })
	switch {
	case !here:
		return stop(trf("%s is not on the server of this project, so a request cannot come from there. Choose another place to push the branch to.", facts.Remote))
	case fork == "" && source == form.target:
		return stop(trf("%s is the branch the request would go into. Make a branch of your own for your commits, or choose another one.", source), "New branch")
	case twin >= 0:
		item := facts.twins[twin]
		return stop(trf("%s already asks to merge this branch into %s.", requestNumberText(item)+" "+item.Title, form.target), "Show it")
	case facts.Unrelated:
		return stop(trf("%s and %s have no commit in common, so one cannot be merged into the other.", source, form.target))
	case facts.Compared && form.brings() == 0:
		return stop(trf("There is nothing to merge: %s already has every commit of %s.", form.target, source))
	case form.needsPush() && facts.Behind > 0:
		text := trf("%s has commits of this branch that are not here, so it cannot be pushed. Pull them first, or leave your new commits out.", facts.Remote)
		if form.branch.Local == a.snapshot.Branch {
			return stop(text, "Pull…")
		}
		return stop(text)
	case form.needsPush() && fork == "" && server.NoPush:
		// The token's account may not be the one Git signs in with, so the
		// push itself is left to the reader to try.
		note := requestNote{kind: noteWarns, text: trf("Your account may not push to %s. Push the branch to a fork of your own, then open the request from there.", project)}
		switch {
		case len(a.pushRemotes()) > 1:
			// The place it goes to can be chosen above.
		case server.CanFork:
			note.action = "Fork…"
		default:
			note.action, note.other = "Fork on the web", "Add remote"
		}
		return note
	}
	return requestNote{}
}

// newRequestNotes are the lines under the branches: what stands in the way, or
// else what will happen and what is worth knowing.
func (a *app) newRequestNotes() []requestNote {
	form := &a.newRequest
	facts := &form.facts
	var notes []requestNote
	if stop := a.newRequestStop(); stop.text != "" {
		if notes = append(notes, stop); stop.kind == noteStops && (form.server.Parent == "" || !form.server.read) {
			return notes
		}
	}
	if parent := form.server.Parent; parent != "" && form.server.read {
		notes = append(notes, requestNote{noteTells, trf("%s is a fork of %s. To ask the owners of that project, open the request there.", form.server.Project, parent), "Open it there", ""})
		if notes[0].kind == noteStops {
			return notes
		}
	}
	if facts.of == "" || facts.busy && facts.Head == "" {
		return notes
	}
	if facts.conflicts > 0 {
		notes = append(notes, requestNote{noteWarns, oneOr(facts.conflicts, trf("Merging it into %s conflicts in 1 file.", form.target),
			trf("Merging it into %s conflicts in %d files.", form.target, facts.conflicts)), "Show conflicts", ""})
	}
	for _, item := range facts.twins {
		if item.TargetBranch != form.target {
			notes = append(notes, requestNote{noteTells, trf("%s is open for this branch too, into %s.", requestNumberText(item)+" "+item.Title, item.TargetBranch), "Show it", ""})
			break
		}
	}
	if form.needsPush() {
		text := trf("%s is not on the server yet. It is pushed to %s first.", form.branch.Local, facts.Remote)
		if facts.Pushed != "" {
			text = oneOr(facts.Ahead, trf("1 new commit is pushed to %s first.", facts.Remote), trf("%d new commits are pushed to %s first.", facts.Ahead, facts.Remote))
		}
		notes = append(notes, requestNote{noteTells, text, "", ""})
	}
	if facts.Behind > 0 && (facts.Ahead == 0 || form.leaveOut) {
		notes = append(notes, requestNote{noteTells, trf("%s has newer commits of this branch. They are part of the request.", facts.Remote), "", ""})
	}
	if changed := len(a.snapshot.Files); changed > 0 && form.branch.Local != "" && form.branch.Local == a.snapshot.Branch {
		notes = append(notes, requestNote{noteTells, oneOr(changed, tr("1 changed file is not committed and is not part of the request."),
			trf("%d changed files are not committed and are not part of the request.", changed)), "", ""})
	}
	if form.server.read && !facts.busy && !facts.Compared && form.target != "" {
		if a.newRequestRemote() == "" {
			_, project, _ := a.newRequestProject()
			notes = append(notes, requestNote{noteTells, trf("No remote leads to %s, so the commits cannot be compared here.", project), "", ""})
		} else {
			notes = append(notes, requestNote{noteTells, trf("%s was not fetched yet, so the commits cannot be compared here.", form.target), "Fetch", ""})
		}
	}
	return notes
}

// newRequestAction does what a note's button says.
func (a *app) newRequestAction(word string) {
	form := &a.newRequest
	switch word {
	case "Git setup":
		a.openHostingAccess()
	case "Add remote":
		a.openAddRemote()
	case "Fork…":
		a.askForkForRequest()
	case "Fork on the web":
		if _, _, page := a.newRequestProject(); page != "" && a.openExternalURL != nil {
			a.openExternalURL(page + "/fork")
		}
	case "Try again":
		a.readNewRequestServer()
		a.readNewRequestFacts()
	case "Push for review":
		form.open = false
		a.openReviewPush()
	case "New branch":
		a.openBranchForm(form.branch.Local)
	case "Show it":
		at := slices.IndexFunc(form.facts.twins, func(item forge.ChangeRequest) bool { return item.TargetBranch == form.target })
		if at = max(at, 0); at < len(form.facts.twins) {
			form.open = false
			a.showRequest(form.facts.twins[at])
		}
	case "Pull…":
		for _, branch := range a.snapshot.Branches {
			if branch.Name == form.branch.Local {
				a.beginPullBranch(branch)
			}
		}
	case "Open it there":
		form.target, form.targetChosen = "", false
		a.chooseHostedProject(hostedProject{path: form.server.Parent, page: form.server.URL})
	case "Show conflicts":
		a.compareNewRequest(compareModeConflicts)
	case "Fetch":
		a.fetchNewRequestTarget()
	}
}

// askForkForRequest makes a copy of the project the reader may push to.
func (a *app) askForkForRequest() {
	_, project, page := a.newRequestProject()
	host := ""
	if at, err := url.Parse(page); err == nil {
		host = at.Host
	}
	a.askConfirm(confirmRequest{
		title:        "Fork the project",
		message:      trf("A copy of %s is made in your own account on %s and added here as a remote. Your branch is pushed there.", project, host),
		confirmLabel: "Fork", run: a.forkForRequest,
	})
}

func (a *app) forkForRequest() {
	form := &a.newRequest
	runner, ok := a.session.(forgeCommandSession)
	if !ok || a.actionBusy || a.newRequestBusy() {
		return
	}
	base, projects := "", map[string]string{}
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == a.newRequestRemote() && len(remote.URLs) > 0 {
			base = remote.URLs[0]
		}
		projects[remote.Name], _ = a.remoteProject(remote)
	}
	client, name, generation := forge.NewCLIClient(runner), "", a.generation
	form.forking, form.err = true, ""
	a.beginRepositoryActionMessage(tr("Forked the project"), "", func(ctx context.Context, session repository.Session) error {
		fork, err := client.Fork(ctx)
		if err == nil {
			name, err = addForkRemote(ctx, session, fork, base, projects)
		}
		if err != nil {
			a.updateChanged(func() bool {
				if generation != a.generation {
					return false
				}
				a.newRequest.forking, a.newRequest.err = false, safeError(err)
				return true
			})
		}
		return err
	}, func() {
		a.newRequest.forking, a.newRequest.branch.Remote = false, name
		a.readNewRequestFacts()
	})
}

// addForkRemote adds the remote that leads to a fork, named after its owner, and
// answers the name. projects are those the remotes lead to already.
func addForkRemote(ctx context.Context, session repository.Session, fork forge.Fork, base string, projects map[string]string) (string, error) {
	for name, project := range projects {
		if strings.EqualFold(project, fork.Owner+"/"+fork.Name) {
			return name, nil
		}
	}
	address, err := forge.ForkAddress(base, fork)
	if err != nil {
		return "", err
	}
	owner := strings.TrimPrefix(strings.ToLower(fork.Owner[strings.LastIndex(fork.Owner, "/")+1:]), "~")
	name := owner
	for n := 2; name == "" || hasKey(projects, name); n++ {
		name = strings.TrimPrefix(owner+"-fork", "-")
		if n > 2 {
			name += strconv.Itoa(n)
		}
	}
	return name, requireBranchRemoteSession(session).AddRemote(ctx, name, address)
}

func hasKey(names map[string]string, name string) bool { _, ok := names[name]; return ok }

// oneOr picks the words for a single one, as languages that tell it apart do.
func oneOr(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// compareNewRequest shows the request's changes on the Compare page.
func (a *app) compareNewRequest(mode compareMode) {
	form := &a.newRequest
	target := a.newRequestTargetRef()
	if target == "" || form.facts.Head == "" {
		return
	}
	source := "refs/heads/" + form.branch.Local
	if form.branch.Local == "" {
		source = "refs/remotes/" + form.branch.Remote + "/" + form.branch.Branch
	}
	form.open = false
	a.showComparison(target, source, mode)
}

// showComparison opens the Compare page on two refs.
func (a *app) showComparison(from, to string, mode compareMode) {
	a.openCompare()
	a.resetComparison()
	a.compare.from, a.compare.to, a.compare.mode = a.preferShortRef(from), a.preferShortRef(to), mode
	a.beginCompare()
}

func (a *app) fetchNewRequestTarget() {
	form := &a.newRequest
	remote, target := a.newRequestRemote(), form.target
	if remote == "" || target == "" || a.actionBusy {
		return
	}
	a.beginRepositoryActionMessage(trf("Fetched %s", remote+"/"+target), "", func(ctx context.Context, session repository.Session) error {
		fetcher, ok := session.(repository.RequestCheckoutSession)
		if !ok {
			return errors.New("this repository cannot fetch requests")
		}
		return fetcher.FetchRemoteTracking(ctx, remote, target)
	}, func() { a.readNewRequestTemplates(); a.readNewRequestFacts() })
}

// --- sending ---

// canSendNewRequest says the button does something: all is read, nothing stands
// in the way and there is a title.
func (a *app) canSendNewRequest() bool {
	form := &a.newRequest
	return a.canPushNewRequest() && form.server.read && forge.CanCreate(form.server.Provider) && a.newRequestStop().kind != noteStops &&
		strings.TrimSpace(form.text.title) != "" && form.target != ""
}

// canPushNewRequest is the part of that which matters for the branch alone.
func (a *app) canPushNewRequest() bool {
	form := &a.newRequest
	return !a.newRequestBusy() && !form.server.busy && !form.facts.busy && form.facts.err == "" && form.facts.Head != "" &&
		!(form.needsPush() && (a.actionBusy || form.facts.Behind > 0))
}

func (a *app) createNewRequest() {
	if a.canSendNewRequest() {
		a.withRequestBranchPushed(a.sendNewRequest)
	}
}

// withRequestBranchPushed runs then once the server has what the request is to
// be made of.
func (a *app) withRequestBranchPushed(then func()) {
	form := &a.newRequest
	form.err = ""
	if !form.needsPush() {
		then()
		return
	}
	hooked := repository.PushHookRequest{Branch: form.branch.Local}
	if form.branch.Remote != "" {
		hooked.Remote, hooked.Target = form.facts.Remote, form.facts.RemoteBranch
	}
	of := form.facts.of
	a.guardPushRequests([]repository.PushHookRequest{hooked}, func() {
		if form := &a.newRequest; form.facts.of == of && a.canPushNewRequest() {
			a.pushNewRequest(then)
		}
	})
}

func (a *app) pushNewRequest(then func()) {
	form := &a.newRequest
	branch, remote, generation := form.branch.Local, form.branch.Remote, a.generation
	form.pushing = true
	a.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(ctx context.Context, session repository.Session) error {
		pusher, ok := session.(repository.RequestSourceSession)
		if !ok {
			return errors.New("this repository cannot push the branch")
		}
		err := pusher.PushRequestBranch(ctx, branch, remote)
		if err != nil {
			a.updateChanged(func() bool {
				if generation != a.generation {
					return false
				}
				a.newRequest.pushing, a.newRequest.err = false, safeError(err)
				return true
			})
		}
		return err
	}, func() {
		a.newRequest.pushing = false
		a.requestPushed()
		then()
		// What was read of the branch is out of date now.
		if !a.newRequest.sending {
			a.readNewRequestFacts()
		}
	})
}

// sendNewRequest opens the request. The branch is on the server by now.
func (a *app) sendNewRequest() {
	form := &a.newRequest
	runner, ok := a.session.(forgeCommandSession)
	if !ok || form.sending {
		return
	}
	fork, _ := a.newRequestSource()
	request := forge.NewRequest{
		Source: form.facts.RemoteBranch, Target: form.target, SourceProject: fork,
		Title: form.text.title, Body: form.text.body, Draft: form.text.draft, Reviewers: pickedPeople(form.text.reviewers),
	}
	form.sending, form.err = true, ""
	generation := a.generation
	client, page, uploader := forge.NewCLIClient(runner), a.changeRequestWorkContext(), a.uploader()
	go func() {
		defer a.recoverBackground()
		var created forge.ChangeRequest
		err := a.draftFiles.post(page, uploader, func(ctx context.Context) (err error) {
			created, err = client.Create(ctx, request)
			return err
		}, &request.Body)
		a.updateChanged(func() bool {
			if generation != a.generation {
				return a.notifyLeftWrite("The request was not created", request.Title, err)
			}
			a.finishNewRequest(request, created, err)
			return true
		})
	}()
}

func (a *app) finishNewRequest(request forge.NewRequest, created forge.ChangeRequest, err error) {
	form := &a.newRequest
	form.sending = false
	lost, unasked := forge.PostedWithoutFiles(err), errors.Is(err, forge.ErrReviewersNotAsked)
	if err != nil && !lost && !unasked {
		form.err = safeError(err)
		if !form.open {
			a.notify("error", "The request was not created", request.Title+": "+form.err)
		}
		// Whether there is one already may be the reason.
		form.facts.twinsOf = ""
		a.readNewRequestFacts()
		return
	}
	shown, aside := form.open, form.aside
	a.resetNewRequest()
	a.newRequest.aside = aside
	switch {
	case lost:
		a.notify("error", "Created, but its files were not added", safeError(err))
	case unasked:
		a.notify("error", "Created, but the reviewers were not asked", safeError(err))
	default:
		a.notify("success", "Created the request", requestNumberText(created)+" "+created.Title)
	}
	if shown {
		a.showRequest(created)
	} else if a.changeRequests.loaded {
		a.refreshChangeRequests()
	}
}

// --- the server's page ---

// newRequestPage is the page of the server that opens a request, with the
// branches filled in once the server has the branch.
func (a *app) newRequestPage(pushed bool) string {
	form := &a.newRequest
	provider, _, page := a.newRequestProject()
	fork, here := a.newRequestSource()
	if page == "" || provider == forge.Gerrit || a.hostingNotApplied() {
		create, _ := a.changeRequestToolbarURLs()
		return create
	}
	if !pushed && form.facts.Pushed == "" || !here || form.target == "" || form.facts.RemoteBranch == "" {
		return defaultNewChangeRequestURL(string(provider), page)
	}
	source, target := form.facts.RemoteBranch, form.target
	forkPage := page
	if fork != "" {
		if remote, ok := a.remoteNamed(form.facts.Remote); ok {
			forkPage = a.remoteWebAddress(remote)
		}
	}
	return newRequestPageURL(provider, page, forkPage, fork, source, target)
}

// newRequestPageURL is the page that opens a request from source into target.
// forkPage is the page of the project the source is in, and fork its path where
// that is another one.
func newRequestPageURL(provider forge.Provider, page, forkPage, fork, source, target string) string {
	switch provider {
	case forge.GitLab:
		query := url.Values{"merge_request[source_branch]": {source}, "merge_request[target_branch]": {target}}
		return forkPage + "/-/merge_requests/new?" + query.Encode()
	case forge.Bitbucket:
		address := bitbucketNewRequestURL(forkPage)
		switch {
		case address == "":
			return ""
		case strings.HasSuffix(address, "?create"):
			return address + "&" + url.Values{"sourceBranch": {"refs/heads/" + source}, "targetBranch": {"refs/heads/" + target}}.Encode()
		}
		return address + "?" + url.Values{"source": {source}, "dest": {target}}.Encode()
	}
	from := escapePathKeepingSlashes(source)
	if owner, _, ok := strings.Cut(fork, "/"); ok {
		from = url.PathEscape(owner) + ":" + from
	}
	address := page + "/compare/" + escapePathKeepingSlashes(target) + "..." + from
	if provider == forge.GitHub {
		address += "?expand=1"
	}
	return address
}

// openNewRequestPage goes on in the browser, with the branch pushed first where
// the server lacks it.
func (a *app) openNewRequestPage() {
	open := func(pushed bool) {
		if address := a.newRequestPage(pushed); address != "" && ui.SafeToOpen(address) && a.openExternalURL != nil {
			a.openExternalURL(address)
		}
	}
	form := &a.newRequest
	if stop := a.newRequestStop(); form.needsPush() && a.canPushNewRequest() && (stop.kind != noteStops || form.server.readOnly != "") {
		a.withRequestBranchPushed(func() { open(true) })
		return
	}
	open(form.facts.Pushed != "")
}
