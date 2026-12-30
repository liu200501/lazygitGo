package app

import (
	"net/url"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	requestOpenIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><circle cx="8" cy="8" r="6"/><circle cx="8" cy="8" r="2" fill="currentColor"/></svg>`))
	requestClosedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="8" cy="8" r="6"/><path d="m5.8 5.8 4.4 4.4M10.2 5.8l-4.4 4.4"/></svg>`))
	requestDraftIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M3 11.5 3.5 9l6-6 2.5 2.5-6 6z"/></svg>`))
	issueIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="8" cy="8" r="6"/><path d="M8 4.5v4"/><circle cx="8" cy="11.5" r=".75" fill="currentColor" stroke="none"/></svg>`))
)

// pill is a tinted rounded mark. color may be a palette token or a colour.
func pill(text string, color s.Color, icon *ui.SVG) {
	ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Padding(0, 7), s.NoShrink(true), cornerRadius(9),
		themed(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color)
			return s.Of(s.Background(c.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(c.Alpha(0.5)))
		})).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(11), s.TextColor(color))
		}
		ui.Text(text).Style(s.FontWeight(s.Bold), s.SingleLine(true), smallText(2), s.TextColor(color))
	})
}

func requestStateIcon(state forge.State) *ui.SVG {
	switch state {
	case forge.StateMerged:
		return mergeIcon
	case forge.StateClosed:
		return requestClosedIcon
	}
	return requestOpenIcon
}

// requestStatePill is the Open / Merged / Closed badge with its glyph.
func (a *app) requestStatePill(item forge.ChangeRequest) {
	statePill(requestStateLabel(item), a.requestStateColor(item.State), requestStateIcon(item.State))
}

// labelColor gives a label the same theme color every time it is drawn.
func labelColor(theme *ui.Theme, name string) s.Color {
	if scope, value, scoped := strings.Cut(name, "::"); scoped && scope != "" && value != "" {
		return theme.Accent
	}
	return theme.Success
}

// labelPill draws a label as GitLab does: "scope::value" is a solid scope
// beside a tinted value, any other label a single tinted pill.
func labelPill(name string) {
	colored := func(attr func(color s.Color) s.Attr) s.Attr {
		return themed(func(t *ui.Theme) s.Attr { return attr(labelColor(t, name)) })
	}
	scope, value, scoped := strings.Cut(name, "::")
	text := s.Of(s.FontWeight(s.Bold), smallText(2), s.SingleLine(true))
	if !scoped || scope == "" || value == "" {
		// A plain label is one solid pill.
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), cornerRadius(9), s.Padding(1, 8),
			colored(func(c s.Color) s.Attr { return s.Background(c) })).Children(func() {
			ui.Text(name).Style(text, s.TextColor(s.Palette.AccentText))
		})
		return
	}
	// A scoped label is a tinted scope beside a plain value, in one outline.
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), cornerRadius(9), s.Overflow(s.Clip), s.BorderWidth(1),
		colored(func(c s.Color) s.Attr { return s.BorderColor(c.Alpha(0.6)) })).Children(func() {
		ui.Box().Style(s.Padding(1, 7), colored(func(c s.Color) s.Attr { return s.Background(c.Alpha(0.22)) })).Children(func() {
			ui.Text(scope).Style(text, s.TextColor(s.Palette.Text))
		})
		ui.Box().Style(s.Padding(1, 7), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text(value).Style(text, s.TextColor(s.Palette.Text))
		})
	})
}

// decisionLabel is the wording shown for a review or merge status.
func decisionLabel(status string) string {
	if status == "Not approved" {
		return "Not approved yet"
	}
	return status
}

// requestWebBase is the repository page a request URL sits under:
// https://host/group/project/-/merge_requests/7 or https://host/owner/repo/pull/7.
func requestWebBase(requestURL string) (base string, gitlab bool) {
	if _, ok := bitbucketRequestBase(requestURL); ok {
		return "", false
	}
	for _, marker := range []string{"/-/merge_requests/", "/pull/"} {
		if i := strings.Index(requestURL, marker); i > 0 {
			return requestURL[:i], marker != "/pull/"
		}
	}
	return "", false
}

// bitbucketRequestBase is the repository page of a Bitbucket pull request:
// https://bitbucket.org/workspace/repo/pull-requests/7 or, on Data Center,
// https://host/projects/KEY/repos/repo/pull-requests/7.
func bitbucketRequestBase(requestURL string) (string, bool) {
	i := strings.Index(requestURL, "/pull-requests/")
	if i <= 0 {
		return "", false
	}
	return requestURL[:i], true
}

// giteaRequestBase is the repository page of a Gitea or Forgejo pull request:
// https://host/owner/repo/pulls/7.
func giteaRequestBase(requestURL string) (string, bool) {
	i := strings.LastIndex(requestURL, "/pulls/")
	if i <= 0 {
		return "", false
	}
	return requestURL[:i], true
}

// bitbucketServerWebBase tells a Data Center repository page from a Cloud one.
func bitbucketServerWebBase(base string) bool {
	return strings.Contains(base, "/projects/") && strings.Contains(base, "/repos/") ||
		strings.Contains(base, "/users/") && strings.Contains(base, "/repos/")
}

// bitbucketNewRequestURL is the page that starts a pull request in a project,
// whose address may be its page or what its remote was cloned from. Data Center
// clones from /scm/KEY/repo, or /KEY/repo over SSH.
func bitbucketNewRequestURL(project string) string {
	parsed, err := url.Parse(strings.TrimRight(project, "/"))
	if err != nil || parsed.Host == "" {
		return ""
	}
	if strings.EqualFold(parsed.Hostname(), "bitbucket.org") {
		return parsed.String() + "/pull-requests/new"
	}
	if !bitbucketServerWebBase(parsed.Path) {
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		if len(parts) < 2 {
			return ""
		}
		root, key, repo := parts[:len(parts)-2], parts[len(parts)-2], parts[len(parts)-1]
		if n := len(root); n > 0 && root[n-1] == "scm" {
			root = root[:n-1]
		}
		kind := "projects"
		if user, personal := strings.CutPrefix(key, "~"); personal {
			kind, key = "users", user
		}
		parsed.Path = "/" + strings.Join(append(root[:len(root):len(root)], kind, key, "repos", repo), "/")
		parsed.RawPath = ""
	}
	return parsed.String() + "/pull-requests?create"
}

func escapePathKeepingSlashes(value string) string {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// requestBranchURL is the page of a branch on the hosting site. The source
// branch of a fork's request lives in the fork, not in the repository the
// request is in: its address comes from the provider, and is left empty when
// the provider did not say, rather than pointing at the wrong repository.
// gerritRequestParts returns the server root and full project from the
// canonical change URL constructed by the forge adapter.
func gerritRequestParts(requestURL string) (root, project string, ok bool) {
	marker := strings.LastIndex(requestURL, "/c/")
	if marker <= 0 {
		return "", "", false
	}
	escaped, _, found := strings.Cut(requestURL[marker+3:], "/+/")
	if !found || escaped == "" {
		return "", "", false
	}
	project, err := url.PathUnescape(escaped)
	if err != nil || project == "" {
		return "", "", false
	}
	return requestURL[:marker], project, true
}

func requestBranchURL(item forge.ChangeRequest, branch string, source bool) string {
	if item.Provider == forge.Gerrit {
		if source || branch == "" {
			return ""
		}
		root, project, ok := gerritRequestParts(item.URL)
		if !ok {
			return ""
		}
		return root + "/q/" + url.QueryEscape("project:"+project+" branch:"+branch+" status:open")
	}
	if item.Provider == forge.Gitea {
		base, _ := giteaRequestBase(item.URL)
		if source && item.CrossRepo {
			base = item.SourceRepoURL
		}
		if base == "" || branch == "" {
			return ""
		}
		return base + "/src/branch/" + escapePathKeepingSlashes(branch)
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if source && item.CrossRepo {
			base = item.SourceRepoURL
		}
		if base == "" || branch == "" {
			return ""
		}
		if bitbucketServerWebBase(base) {
			return base + "/browse?at=" + url.QueryEscape("refs/heads/"+branch)
		}
		return base + "/branch/" + escapePathKeepingSlashes(branch)
	}
	base, gitlab := requestWebBase(item.URL)
	if source && item.CrossRepo {
		base = item.SourceRepoURL
	}
	if base == "" || branch == "" {
		return ""
	}
	if gitlab {
		return base + "/-/tree/" + escapePathKeepingSlashes(branch)
	}
	return base + "/tree/" + escapePathKeepingSlashes(branch)
}

func requestCommitURL(item forge.ChangeRequest, sha string) string {
	if item.Provider == forge.Gerrit {
		marker := strings.LastIndex(item.URL, "/c/")
		if marker <= 0 || sha == "" {
			return ""
		}
		return item.URL[:marker] + "/q/" + url.QueryEscape("commit:"+sha)
	}
	if item.Provider == forge.Gitea {
		base, _ := giteaRequestBase(item.URL)
		if base == "" || sha == "" {
			return ""
		}
		return base + "/commit/" + url.PathEscape(sha)
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if sha == "" {
			return ""
		}
		return base + "/commits/" + url.PathEscape(sha)
	}
	base, gitlab := requestWebBase(item.URL)
	if base == "" || sha == "" {
		return ""
	}
	if gitlab {
		return base + "/-/commit/" + url.PathEscape(sha)
	}
	return base + "/commit/" + url.PathEscape(sha)
}

// requestSectionURL is the request's own commits or changes page.
func requestSectionURL(item forge.ChangeRequest, section string) string {
	if item.URL == "" {
		return ""
	}
	if item.Provider == forge.Gerrit {
		// Gerrit has one change view rather than GitHub-shaped /commits or /files.
		return item.URL
	}
	if _, ok := bitbucketRequestBase(item.URL); ok {
		if section == "commits" {
			return item.URL + "/commits"
		}
		return item.URL + "/diff"
	}
	_, gitlab := requestWebBase(item.URL)
	switch {
	case section == "commits" && gitlab:
		return item.URL + "/commits"
	case section == "commits":
		return item.URL + "/commits"
	case gitlab:
		return item.URL + "/diffs"
	}
	return item.URL + "/files"
}

// branchChip is a branch name in a tinted, monospace chip. Clicking opens the
// branch on the hosting site; the button beside it copies the name.
func (a *app) branchChip(item forge.ChangeRequest, name string, source bool) {
	blue := s.Palette.Accent
	target := requestBranchURL(item, name, source)
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	// One badge holds the branch and its copy icon, each its own button.
	ui.Row().Style(s.Align(s.Center), s.Height(iconButtonHeight), s.Padding(0, 2, 0, 0), s.Gap(1), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(blue.Alpha(0.35)), s.Background(blue.Alpha(0.14)), rounded).Children(func() {
		part := func(left, right float32) ui.Element {
			return navButtonBase().Style(s.Align(s.Center), s.Justify(s.Center), s.Height(iconButtonHeight-6), s.Padding(0, right, 0, left),
				s.NoShrink(true), s.Hover(s.Background(blue.Alpha(0.20))), rounded)
		}
		open := part(7, 4).Label(trf("Open branch %s", name)).Tooltip(tr("Open branch in browser")).
			Disabled(liveBool(func() bool { return target == "" || a.openExternalURL == nil }))
		open.OnClick(handler(func() {
			if target != "" && a.openExternalURL != nil {
				a.openExternalURL(target)
			}
		}))
		services := currentServices()
		open.PopoverMenu(safeEvent(func(m *ui.Menu) { a.requestBranchMenu(m, item, name, source, services) }))
		open.Children(func() {
			ui.Text(name).Style(s.SingleLine(true), smallText(2), s.TextColor(blue),
				restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
		})
		copyName := part(4, 4).Label(tr("Copy branch name")).Tooltip(tr("Copy branch name"))
		copyName.OnClick(handler(func() { a.notifyCopied(services, "branch name", name) }))
		copyName.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(11), s.TextColor(blue)) })
	})
}

func decisionColor(text string) s.Color {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "not approved"), strings.Contains(lower, "required"), strings.Contains(lower, "changes"),
		strings.Contains(lower, "blocked"), strings.Contains(lower, "discussions"), strings.Contains(lower, "checking"):
		return s.Palette.Warning
	case strings.Contains(lower, "conflict"), strings.Contains(lower, "failed"), strings.Contains(lower, "cannot"):
		return s.Palette.Danger
	case strings.Contains(lower, "approved"), strings.Contains(lower, "mergeable"):
		return s.Palette.Success
	}
	return s.Palette.TextMuted
}

// relativeTime says how long ago t was, as "2 days ago".
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	age := time.Since(t)
	unit := func(n int, one, many string) string {
		if n == 1 {
			return trf("%d "+one+" ago", n)
		}
		return trf("%d "+many+" ago", n)
	}
	switch {
	case age < -clockSkew*time.Second:
		return tr("in the future")
	case age < time.Minute:
		return tr("just now")
	case age < time.Hour:
		return unit(int(age.Minutes()), "minute", "minutes")
	case age < 24*time.Hour:
		return unit(int(age.Hours()), "hour", "hours")
	case age < 30*24*time.Hour:
		return unit(int(age.Hours()/24), "day", "days")
	case age < 365*24*time.Hour:
		return unit(int(age.Hours()/24/30), "month", "months")
	}
	return unit(int(age.Hours()/24/365), "year", "years")
}

// monoChip is a branch name in a small tinted, monospace chip.
func (a *app) monoChip(name string, color s.Color) ui.Element {
	return ui.Row().Style(s.Align(s.Center), s.Padding(0, 6), s.Shrink(1), s.MinWidth(0), tintedChip(color, 0.14, 0.35),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Text(name).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), smallText(3), s.TextColor(color),
			restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
	})
}

// branchBadge is a branch (or worktree) name as a rounded, tinted badge with the
// branch glyph, in the theme's accent (success for a worktree).
func (a *app) branchBadge(name string, worktree bool) {
	color := s.Palette.Accent
	if worktree {
		color = s.Palette.Success
	}
	badgePill(branchIcon, name, name, color)
}

// smallText is the font size delta below the theme's.
func smallText(delta float32) s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - delta) })
}

func (a *app) requestStateColor(state forge.State) s.Color {
	switch state {
	case forge.StateMerged:
		return s.Palette.Accent
	case forge.StateClosed:
		return s.Palette.Danger
	}
	return s.Palette.Success
}

// rowBadge is ui.Badge in a list row. On the chosen row's accent fill the
// badge's own grey would vanish, so its colors turn over there, as the worktree
// list's Current mark does. selected reports whether the row is chosen; nil is for a
// badge outside a list.
func rowBadge[T ui.StringValue](text T, selected func() bool) ui.Element {
	badge := pillBadge(text)
	if selected != nil {
		badge.Style(themed(func(t *ui.Theme) s.Attr {
			// A Grok theme's chosen row is pale enough for the badge as it is.
			if !selected() || spaceTheme(t) {
				return s.Attr{}
			}
			return s.Of(s.Background(t.AccentText), s.TextColor(t.Accent))
		}))
	}
	return badge
}

// tintOnRow is a tint of a color whose hue says something, in a list row. On
// the chosen row it covers the accent fill, so that it looks as on any other.
func tintOnRow(t *ui.Theme, color s.Color, strength float32, chosen bool) s.Color {
	tint := t.Resolve(color).Alpha(strength)
	if !chosen {
		return tint
	}
	page := t.Resolve(t.Background)
	page.A = 255
	return tint.Over(page)
}

// tintedChip is the outline and tint a chip takes from a colour or a token.
func tintedChip(color s.Color, fill, border float32) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		c := t.Resolve(color)
		return s.Of(s.Background(c.Alpha(fill)), s.BorderWidth(1), s.BorderColor(c.Alpha(border)))
	})
}

func badgePill(icon *ui.SVG, text, tooltip string, color s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(0, 8), s.MinWidth(0), s.MaxWidth(300), s.Shrink(1), cornerRadius(9),
		tintedChip(color, 0.07, 0.25)).Tooltip(tooltip).Children(func() {
		ui.Icon(icon).Style(s.FontSize(11), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.TextColor(t.Resolve(color).Alpha(0.75)) }))
		ui.Text(text).Style(s.MinWidth(0), s.Shrink(1), s.SingleLine(true), smallText(2),
			themed(func(t *ui.Theme) s.Attr { return s.TextColor(t.Resolve(color).Alpha(0.9)) }))
	})
}
