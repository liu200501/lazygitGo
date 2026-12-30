package app

import (
	"net/url"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Which project of which server the repository's requests and issues are read
// from. A fork has two remotes on one server, so which of them is meant has to
// agree with what gh, glab and the app's own clients take.

var publicHostingServers = map[string]string{
	"github.com":    hostingProviderGitHub,
	"gitlab.com":    hostingProviderGitLab,
	"bitbucket.org": hostingProviderBitbucket,
	"codeberg.org":  hostingProviderGitea,
}

// publicHostingServer is the public server a host belongs to, such as
// ssh.github.com, or "".
func publicHostingServer(host string) string {
	for server := range publicHostingServers {
		if host == server || strings.HasSuffix(host, "."+server) {
			return server
		}
	}
	return ""
}

// sameHostingServer says a remote's address leads to the server that page is
// on. SSH may know that server by a name of its own, such as github.com-work,
// which only the user's SSH configuration explains.
func (a *app) sameHostingServer(address, page string) bool {
	remote, err := url.Parse(address)
	at, err2 := url.Parse(page)
	if err != nil || err2 != nil || remote.Host == "" || at.Host == "" {
		return false
	}
	host, server := strings.ToLower(remote.Hostname()), strings.ToLower(at.Hostname())
	if host == server {
		// Two servers on one machine have a port each.
		return remote.Port() == "" || at.Port() == "" || remote.Port() == at.Port()
	}
	if account, used := a.hostingAccountInUse(); used {
		names := append([]string{hostingHostname(account.URL)}, account.Aliases...)
		if slices.Contains(names, host) && slices.Contains(names, server) {
			return true
		}
	}
	if public := publicHostingServer(host); public != "" {
		return public == publicHostingServer(server)
	}
	if slices.ContainsFunc(a.settings.HostingAccounts, func(account hostingAccount) bool { return hostingHostname(account.URL) == host }) {
		return false
	}
	name, _, dotted := strings.Cut(server, ".")
	switch {
	case !strings.Contains(host, "."):
		return true
	case publicHostingServer(server) != "":
		return strings.Contains(host, name)
	case strings.Contains(host, server):
		return true
	}
	// Git may be served beside the pages, as git.example.com is beside
	// gitlab.example.com.
	_, domain, _ := strings.Cut(host, ".")
	_, serverDomain, _ := strings.Cut(server, ".")
	return dotted && domain == serverDomain && strings.Contains(domain, ".")
}

// hostingProjectPath is the path of a project as its server's interface names
// it, taken from the path of its page or of a clone address. root is what comes
// before every project of a server that has a path of its own.
func hostingProjectPath(provider forge.Provider, path, root string) string {
	path = strings.Trim(remoteWebRepositoryPath(path), "/")
	if provider == forge.GitLab || provider == forge.Gerrit {
		return strings.Trim(strings.TrimPrefix(path, root), "/")
	}
	parts := strings.Split(path, "/")
	n := len(parts)
	if n >= 4 && parts[n-2] == "repos" {
		switch parts[n-4] {
		case "projects":
			return parts[n-3] + "/" + parts[n-1]
		case "users":
			return "~" + parts[n-3] + "/" + parts[n-1]
		}
	}
	if n < 2 {
		return path
	}
	return parts[n-2] + "/" + parts[n-1]
}

// hostingProjectOf is hostingProjectPath for an address whose provider is not
// known: a project is in as many groups there as its path says.
func hostingProjectOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	path := strings.Trim(remoteWebRepositoryPath(parsed.Path), "/")
	if strings.HasPrefix(path, "scm/") || strings.Contains("/"+path, "/repos/") {
		return hostingProjectPath(forge.Bitbucket, path, "")
	}
	return path
}

// projectRemote is the remote that leads to the project at page, or "".
func (a *app) projectRemote(page string) string {
	want, near := strings.ToLower(hostingProjectOf(page)), ""
	if want == "" {
		return ""
	}
	for _, remote := range a.snapshot.Remotes {
		address := a.remoteWebAddress(remote)
		project := strings.ToLower(hostingProjectOf(address))
		if project == "" || !a.sameHostingServer(address, page) {
			continue
		}
		if project == want && strings.EqualFold(hostingHostname(address), hostingHostname(page)) {
			return remote.Name
		}
		// SSH knows the server by another name, or leaves the path out that
		// its pages are under.
		if near == "" && (project == want || strings.HasSuffix(want, "/"+project)) {
			near = remote.Name
		}
	}
	return near
}

// hostingAccountInUse is the saved account the repository's requests are read
// with: the one chosen for it, else the only one on a server of its remotes.
func (a *app) hostingAccountInUse() (hostingAccount, bool) {
	if account, bound := a.boundHostingAccount(); bound {
		return account, true
	}
	if a.hostingNotApplied() {
		return hostingAccount{}, false
	}
	hosts := a.hostingRemoteHosts()
	var found hostingAccount
	matches := 0
	for _, account := range a.settings.HostingAccounts {
		if _, ok := matchedHostingProject(account, hosts); ok {
			found, matches = account, matches+1
		}
	}
	// Several are deliberately ambiguous until the repository chooses one.
	// Never pick an arbitrary account's token.
	return found, matches == 1
}

// hostingRemoteHosts maps each remote's web host to the project of the first
// remote there.
func (a *app) hostingRemoteHosts() map[string]string {
	hosts := map[string]string{}
	for _, remote := range a.snapshot.Remotes {
		web := a.remoteWebAddress(remote)
		host := hostingHostname(web)
		if host == "" {
			continue
		}
		if _, seen := hosts[host]; !seen {
			path := ""
			if parsed, err := url.Parse(web); err == nil {
				path = strings.TrimSuffix(strings.Trim(parsed.Path, "/"), ".git")
			}
			hosts[host] = path
		}
	}
	return hosts
}

// hostingProjectInUse is the saved account in use and the project it is aimed
// at: the one chosen, else the one of the first remote on its server.
func (a *app) hostingProjectInUse() (account hostingAccount, project string, used bool) {
	account, used = a.hostingAccountInUse()
	if !used || account.Project != "" {
		return account, account.Project, used
	}
	hosts := a.hostingRemoteHosts()
	project, matches := matchedHostingProject(account, hosts)
	if !matches && len(hosts) == 1 {
		// An explicit selection is allowed to override aliases. A single remote
		// still gives the CLI its project scope without pointing at another repo.
		for _, only := range hosts {
			project = only
		}
	}
	return account, project, true
}

// changeRequestRemoteProject is the project whose requests are read, as the
// tool that reads them takes it from the settings or the remotes.
func (a *app) changeRequestRemoteProject() (provider, project string) {
	if account, project, used := a.hostingProjectInUse(); used {
		if project == "" {
			return "", ""
		}
		address, err := url.JoinPath(account.URL, project)
		if err != nil {
			return "", ""
		}
		web, _ := normalizeRemoteWebURL(address)
		return account.Provider, web
	}
	provider, remotes := a.remotesByRank()
	for _, remote := range remotes {
		at, project := a.requestRemoteProject(remote, hostingAccount{}, false)
		if project != "" && (provider == "" || at == provider) {
			return at, project
		}
	}
	return "", ""
}

// remotesByRank lists the remotes in the order in which the tool that reads the
// requests looks at them, and the provider that chooses the tool.
func (a *app) remotesByRank() (provider string, remotes []repository.Remote) {
	preferred := ""
	for _, branch := range a.snapshot.Branches {
		if branch.Name == a.snapshot.Branch {
			preferred = branch.UpstreamRemote
			break
		}
	}
	for _, remote := range a.snapshot.Remotes {
		if preferred != "" && remote.Name != preferred {
			continue
		}
		if provider, _ = a.requestRemoteProject(remote, hostingAccount{}, false); provider != "" || preferred != "" {
			break
		}
	}
	rank := func(name string) int { return slices.Index([]string{"origin", preferred}, name) }
	if provider == hostingProviderGitHub || provider == hostingProviderGitLab {
		// The requests of a fork are in the project it was made from, so gh
		// and glab begin there.
		rank = func(name string) int { return slices.Index([]string{"origin", provider, "upstream"}, name) }
	}
	remotes = slices.Clone(a.snapshot.Remotes)
	slices.SortStableFunc(remotes, func(x, y repository.Remote) int { return rank(y.Name) - rank(x.Name) })
	return provider, remotes
}

// requestRemoteProject is the project a remote leads to and its provider, where
// the server is a public one or the account's.
func (a *app) requestRemoteProject(remote repository.Remote, account hostingAccount, bound bool) (string, string) {
	web := a.remoteWebAddress(remote)
	parsed, err := url.Parse(web)
	if err != nil || !strings.Contains(strings.Trim(parsed.Path, "/"), "/") {
		return "", ""
	}
	parsed.Path = remoteWebRepositoryPath(parsed.Path)
	parsed.RawPath, parsed.RawQuery, parsed.Fragment = "", "", ""
	parsed.ForceQuery = false
	host := strings.ToLower(parsed.Hostname())
	if !bound {
		provider := publicHostingServers[host]
		if provider == "" {
			return "", ""
		}
		return provider, parsed.String()
	}
	if host != hostingHostname(account.URL) && !slices.Contains(account.Aliases, host) {
		return "", ""
	}
	project, err := url.JoinPath(account.URL, parsed.EscapedPath())
	if err != nil {
		return "", ""
	}
	return account.Provider, project
}

// requestProjectPage is the page of the project whose requests are shown: as
// the requests name it, else as the settings and remotes do.
func (a *app) requestProjectPage() string {
	for _, item := range a.changeRequests.items {
		if item.Provider == forge.Gerrit {
			if root, project, ok := gerritRequestParts(item.URL); ok {
				return root + "/admin/repos/" + url.PathEscape(project)
			}
			continue
		}
		if project := forge.RequestProjectURL(item.URL); project != "" {
			return project
		}
	}
	_, project := a.changeRequestRemoteProject()
	return project
}

func (a *app) changeRequestProjectLabel() string {
	web, ok := normalizeRemoteWebURL(a.requestProjectPage())
	if !ok {
		return ""
	}
	parsed, err := url.Parse(web)
	if err != nil {
		return ""
	}
	return parsed.Host + strings.TrimRight(parsed.Path, "/")
}

// requestRemoteName is the remote of the project whose requests are shown. Where
// none leads there it is origin, else the first remote.
func (a *app) requestRemoteName() string {
	if name := a.projectRemote(a.requestProjectPage()); name != "" {
		return name
	}
	name := ""
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == "origin" {
			return remote.Name
		}
		if name == "" {
			name = remote.Name
		}
	}
	return name
}

// --- choosing ---

// hostedProject is a project the remotes lead to.
type hostedProject struct{ remote, path, page string }

// hostedProjects are the projects on the server in use that the remotes lead
// to, one line each: a fork and what it was made from, most often.
func (a *app) hostedProjects() []hostedProject {
	page := a.requestProjectPage()
	provider := a.hostedProvider()
	if page == "" || provider == "" || provider == hostingProviderGerrit ||
		a.location.IsRemote() && a.chosenHostingRoute() != repository.HostingRouteThrough && a.chosenHostingRoute() != repository.HostingRouteHere {
		// On an SSH host gh and glab run there, with settings of their own.
		return nil
	}
	server, err := url.Parse(page)
	if err != nil {
		return nil
	}
	root := ""
	if account, used := a.hostingAccountInUse(); used {
		if at, err := url.Parse(account.URL); err == nil {
			root = strings.Trim(at.Path, "/")
		}
	}
	var projects []hostedProject
	for _, remote := range a.snapshot.Remotes {
		address := a.remoteWebAddress(remote)
		if !a.sameHostingServer(address, page) {
			continue
		}
		parsed, err := url.Parse(address)
		if err != nil {
			continue
		}
		path := hostingProjectPath(forge.Provider(provider), parsed.Path, root)
		if !strings.Contains(path, "/") || slices.ContainsFunc(projects, func(p hostedProject) bool { return strings.EqualFold(p.path, path) }) {
			continue
		}
		at := *server
		at.Path, at.RawPath = "/"+strings.TrimPrefix(root+"/"+path, "/"), ""
		projects = append(projects, hostedProject{remote.Name, path, at.String()})
	}
	return projects
}

// hostedProvider is the provider of the requests shown, as far as it is known.
func (a *app) hostedProvider() string {
	if a.changeRequests.provider != "" {
		return string(a.changeRequests.provider)
	}
	provider, _ := a.changeRequestRemoteProject()
	return provider
}

// showsHostedProject says the page shows this project's requests now.
func (a *app) showsHostedProject(project hostedProject) bool {
	return strings.EqualFold(hostingProjectOf(a.requestProjectPage()), hostingProjectOf(project.page))
}

// chooseHostedProject reads requests and issues from another project of the
// same server from now on, in this repository only.
func (a *app) chooseHostedProject(project hostedProject) {
	provider := a.hostedProvider()
	if a.session == nil || provider == "" || a.showsHostedProject(project) {
		return
	}
	account, used := a.hostingAccountInUse()
	if !used {
		if account, used = a.savedHostingServer(provider, project.page); !used {
			// Several accounts are saved for this server. Which one reads
			// this repository is chosen there, and the project with it.
			a.openHostingAccess()
			return
		}
	}
	a.bindHostingProject(hostingBindingKey(a.remoteWebRepositoryKey()), account.ID, project.path)
}

// hostedProjectLine names the project a list is read from. With a fork the
// remotes lead to two, and it opens the choice between them.
func (a *app) hostedProjectLine() {
	muted := s.TextColor(s.Palette.TextMuted)
	type line struct {
		label   string
		several bool
	}
	ui.DynamicOn(live(func() line { return line{a.changeRequestProjectLabel(), len(a.hostedProjects()) > 1} }), func(now line) {
		switch {
		case now.label == "":
			return
		case !now.several:
			ui.Text(now.label).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(now.label)
			return
		}
		button := navButtonBase().Label(trf("Project: %s", now.label)).
			Tooltip(tr("Choose the project whose requests and issues are shown")).
			Style(s.Gap(4), s.Align(s.Center), s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100)), s.Padding(1, 5), cornerRadius(5),
				muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
		button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
			for _, project := range a.hostedProjects() {
				m.Item(project.path + " · " + project.remote).Radio(a.showsHostedProject(project)).
					OnClick(handler(func() { a.chooseHostedProject(project) }))
			}
		}))
		button.Children(func() {
			ui.Text(now.label).Style(smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
			ui.Icon(chevronDownIcon).Style(s.FontSize(11), s.NoShrink(true))
		})
	})
}

// otherHostedProjects offers the projects that an empty list was not read from.
func (a *app) otherHostedProjects() {
	ui.DynamicOn(live(func() string {
		key := a.requestProjectPage()
		for _, project := range a.hostedProjects() {
			key += "\x00" + project.path
		}
		return key
	}), func(string) {
		for _, project := range a.hostedProjects() {
			if !a.showsHostedProject(project) {
				navButton(trf("Look in %s", project.path)).Tooltip(tr("Show the requests and issues of this project instead")).
					OnClick(handler(func() { a.chooseHostedProject(project) }))
			}
		}
	})
}

// savedHostingServer is the saved account of a page's server, made now where
// there is none. It is not used where several would do.
func (a *app) savedHostingServer(provider, page string) (hostingAccount, bool) {
	server, ok := normalizeHostingURL(page)
	if !ok {
		return hostingAccount{}, false
	}
	host := hostingHostname(server)
	var found hostingAccount
	for _, saved := range a.settings.HostingAccounts {
		if hostingHostname(saved.URL) != host && !slices.Contains(saved.Aliases, host) {
			continue
		}
		if found.ID != "" || saved.Provider != provider {
			return hostingAccount{}, false
		}
		found = saved
	}
	if found.ID != "" {
		return found, true
	}
	id, err := newHostingProfileID()
	if err != nil {
		return hostingAccount{}, false
	}
	found = hostingAccount{ID: id, Provider: provider, URL: server}
	found.Name = uniqueHostingProfileName(a.settings.HostingAccounts, defaultHostingProfileName(found), "")
	a.settings.HostingAccounts = append(a.settings.HostingAccounts, found)
	return found, true
}

// bindHostingProject has a repository read a project with a saved account.
func (a *app) bindHostingProject(repoKey, profileID, project string) {
	if a.settings.HostingBindings == nil {
		a.settings.HostingBindings = make(map[string]hostingBinding)
	}
	a.settings.HostingBindings[repoKey] = hostingBinding{ProfileID: profileID, Project: project}
	a.saveSettings()
	a.notifyHostingAccessChanged()
	if a.changeRequests.loaded || a.workspaceTab == sectionPullRequests || a.newRequest.open {
		a.reloadChangeRequestsAfterAccessChange()
	}
	a.reloadIssuesAfterAccessChange()
}
