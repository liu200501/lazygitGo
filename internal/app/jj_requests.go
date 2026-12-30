package app

import (
	"net/url"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A hosted request names remote refs. The header may name a parent of @,
// and a same-named local bookmark may have moved since its last push.
type jjRequestProject struct {
	provider, project, remote string
	sources, targets          []string
	ids                       map[string]string
}

func (a *app) jjRequestProject() (jjRequestProject, bool) {
	provider, project := a.changeRequestRemoteProject()
	if project == "" || (provider != hostingProviderGitHub && provider != hostingProviderGitLab) {
		return jjRequestProject{}, false
	}
	account, bound := a.hostingAccountInUse()
	local := make(map[string]string)
	for _, b := range a.snapshot.Branches {
		if b.JJBookmark.ConflictTargets == "" {
			local[b.Name] = b.JJBookmark.Target
		}
	}
	var best jjRequestProject
	for _, r := range a.snapshot.Remotes {
		host, web := a.requestRemoteProject(r, account, bound)
		if host != provider || web != project {
			continue
		}
		p := jjRequestProject{provider: provider, project: project, remote: r.Name, ids: make(map[string]string)}
		for _, b := range r.Branches {
			state := b.JJBookmark
			if state.PendingDeletion || state.ConflictTargets != "" || state.Target == "" {
				continue
			}
			p.targets = append(p.targets, b.Name)
			p.ids[b.Name] = state.Target
			if local[b.Name] == state.Target {
				p.sources = append(p.sources, b.Name)
			}
		}
		if len(p.sources) > 0 && len(p.targets) > 1 && (best.remote == "" || r.Name == "origin") {
			best = p
		}
	}
	return best, best.remote != ""
}

func (p jjRequestProject) address(source, target string) string {
	if source == target || !slices.Contains(p.sources, source) || !slices.Contains(p.targets, target) {
		return ""
	}
	base, ok := normalizeRemoteWebURL(p.project)
	if !ok {
		return ""
	}
	base = strings.TrimRight(base, "/")
	switch p.provider {
	case hostingProviderGitHub:
		return base + "/compare/" + url.PathEscape(target) + "..." + url.PathEscape(source) + "?quick_pull=1"
	case hostingProviderGitLab:
		q := url.Values{}
		q.Set("merge_request[source_branch]", source)
		q.Set("merge_request[target_branch]", target)
		return base + "/-/merge_requests/new?" + q.Encode()
	}
	return ""
}

func (p jjRequestProject) targetOptions(source string) []string {
	options := make([]string, 0, len(p.targets))
	for _, name := range p.targets {
		if name != source {
			options = append(options, name)
		}
	}
	return options
}

func (a *app) openJJRequestForm() {
	if !a.jjMode() || a.actionBusy || a.confirm != nil || a.openExternalURL == nil {
		return
	}
	if a.hostingNotApplied() {
		a.notifyHostingNotApplied()
		return
	}
	p, ok := a.jjRequestProject()
	if !ok {
		a.notify("info", tr("New pull request"), tr("Fetch the GitHub or GitLab project and publish the source bookmark. A different remote target is required."))
		return
	}
	source := p.sources[0]
	for _, name := range p.sources {
		if p.ids[name] == a.snapshot.HeadHash || source == "main" || source == "master" {
			source = name
		}
		if p.ids[name] == a.snapshot.HeadHash {
			break
		}
	}
	options := p.targetOptions(source)
	target := options[0]
	if slices.Contains(options, "main") {
		target = "main"
	}
	a.askConfirm(confirmRequest{
		title: "New pull request", message: p.project + " · " + p.remote,
		detail:       "Review the published bookmarks in your browser before submitting the request.",
		confirmLabel: "Open in browser",
		fields: func() {
			selectSource := bindFunc(func() string { return source }, func(name string) {
				source = name
				options = p.targetOptions(source)
				if target == source {
					target = options[0]
				}
			})
			mutedNote(tr("Source branch"))
			recordedInput(selectField(selectSource, p.sources)).Label(tr("Source branch")).Style(s.Width(s.Fill))
			mutedNote(tr("Target branch"))
			recordedInput(selectField(bind(&target), live(func() []string { return options }))).Label(tr("Target branch")).Style(s.Width(s.Fill))
		},
		run: func() {
			current, ok := a.jjRequestProject()
			if !ok || !a.jjMode() || a.hostingNotApplied() || current.project != p.project ||
				current.provider != p.provider || current.remote != p.remote ||
				current.ids[source] != p.ids[source] || current.ids[target] != p.ids[target] ||
				!slices.Contains(current.sources, source) {
				a.notifyError(repository.ErrJJOperationChanged)
				return
			}
			if address := p.address(source, target); address != "" && ui.SafeToOpen(address) && a.openExternalURL != nil {
				a.openExternalURL(address)
			}
		},
	})
}
