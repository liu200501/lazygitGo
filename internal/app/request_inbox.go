package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The pull request inbox: the open requests of every repository an account can
// reach that wait for its review, are its own or are assigned to it. One of a
// repository on this computer opens in the app, any other in the browser.

var inboxKinds = []struct {
	kind         forge.InboxKind
	label, empty string
}{
	{forge.InboxReview, "Review requested", "Nobody is waiting for your review"},
	{forge.InboxCreated, "Created by you", "You have no open requests"},
	{forge.InboxAssigned, "Assigned to you", "Nothing is assigned to you"},
}

const (
	inboxRowHeight = float32(58)
	// inboxLocalLimit bounds how many recent repositories are asked for their
	// remotes, and inboxLocalTime how long that may take.
	inboxLocalLimit = 200
	inboxLocalTime  = 15 * time.Second
	// inboxReadLimit is how long an account may take to answer.
	inboxReadLimit = 45 * time.Second
)

// inboxList is one tab's requests.
type inboxList struct {
	items   []forge.InboxItem
	skipped []int // those that could not be read, without their numbers
	loading bool
	err     string
	// setup says the account cannot be read before something is set up, "" for
	// nothing: inboxNeedsTool or inboxNeedsSignIn.
	setup string
}

const (
	inboxNeedsTool   = "tool"
	inboxNeedsSignIn = "sign-in"
)

type requestInboxState struct {
	open   bool
	source string
	tab    int
	query  string
	lists  [3]inboxList
	// local are the folders of the recent repositories by their web address.
	local  map[string]string
	serial uint64
	cancel context.CancelFunc
}

func (a *app) openRequestInbox() {
	inbox := &a.requestInbox
	if inbox.open {
		return
	}
	inbox.open, inbox.query = true, ""
	inbox.source = a.hostingSource(inbox.source).key
	a.loadRequestInbox()
}

func (a *app) closeRequestInbox() {
	a.requestInbox.stop()
	a.requestInbox.open, a.requestInbox.lists = false, [3]inboxList{}
}

// stop gives up the reads under way, whose answers then no longer count.
func (i *requestInboxState) stop() {
	i.serial++
	if i.cancel != nil {
		i.cancel()
		i.cancel = nil
	}
}

func (i *requestInboxState) loading() bool {
	return i.lists[0].loading || i.lists[1].loading || i.lists[2].loading
}

func (i *requestInboxState) lacksTool() bool {
	return slices.ContainsFunc(i.lists[:], func(list inboxList) bool { return list.setup == inboxNeedsTool })
}

// recheckInboxTool reads the inbox again once the tool it lacked is there, as the
// window comes back to the front.
func (a *app) recheckInboxTool() {
	inbox := &a.requestInbox
	if !inbox.open || inbox.loading() || !inbox.lacksTool() {
		return
	}
	tool, _ := inboxTool(a.hostingSource(inbox.source).account)
	serial, refresh := inbox.serial, refreshToolPath
	go func() {
		defer a.recoverBackground()
		refresh()
		if _, err := repository.ResolveHostingProgramWith(tool, nil); err != nil {
			return
		}
		a.update(func() {
			if serial == a.requestInbox.serial {
				a.loadRequestInbox()
			}
		})
	}()
}

func (a *app) loadRequestInbox() {
	inbox := &a.requestInbox
	inbox.stop()
	serial, source := inbox.serial, a.hostingSource(inbox.source)
	lacked, refresh := inbox.lacksTool(), refreshToolPath
	for at := range inbox.lists {
		inbox.lists[at] = inboxList{loading: true}
	}
	ctx, cancel := context.WithTimeout(context.Background(), inboxReadLimit)
	inbox.cancel = cancel
	publish := func(change func(inbox *requestInboxState)) {
		a.updateChanged(func() bool {
			if serial != a.requestInbox.serial {
				return false
			}
			change(&a.requestInbox)
			return true
		})
	}
	recent := a.inboxLocalFolders()
	go func() {
		defer a.recoverBackground()
		local := readLocalProjects(ctx, recent)
		publish(func(inbox *requestInboxState) { inbox.local = local })
	}()
	go func() {
		defer a.recoverBackground()
		if lacked {
			// It may have been installed since.
			refresh()
		}
		host := a.repositoriesOf(source)
		var reads sync.WaitGroup
		for at, wanted := range inboxKinds {
			reads.Add(1)
			go func() {
				defer reads.Done()
				list := inboxList{err: tr("The requests could not be read.")}
				// Last, so that a read that fails still ends.
				defer func() { publish(func(inbox *requestInboxState) { inbox.lists[at] = list }) }()
				defer a.recoverBackground()
				reading, skipped := forge.CountSkipped(ctx)
				items, err := host.Inbox(reading, wanted.kind)
				// A number says little without its repository.
				list = inboxList{items: items, skipped: make([]int, skipped())}
				list.err, list.setup = inboxProblem(err)
			}()
		}
		reads.Wait()
	}()
}

// inboxProblem is what to say of a failed read, and what has to be set up first.
func inboxProblem(err error) (problem, setup string) {
	var missing *repository.HostingToolMissingError
	switch {
	case err == nil:
		return "", ""
	case errors.As(err, &missing):
		return safeError(err), inboxNeedsTool
	case errors.Is(err, repository.ErrPullRequestSetup):
		return safeError(err), inboxNeedsSignIn
	case errors.Is(err, context.DeadlineExceeded):
		return tr("The server did not answer in time. Check the connection, then try again."), ""
	}
	return safeError(err), ""
}

// inboxTool is the command line tool an account is read through, and its page.
func inboxTool(account hostingAccount) (tool, page string) {
	if account.Provider == hostingProviderGitLab {
		return "glab", "https://gitlab.com/gitlab-org/cli#installation"
	}
	return "gh", "https://cli.github.com"
}

// inboxSignIn is the command that signs the tool in to the account's server.
func inboxSignIn(account hostingAccount) string {
	tool, _ := inboxTool(account)
	command := tool + " auth login"
	if host := hostingHostname(account.URL); host != "" && host != "github.com" && host != "gitlab.com" {
		command += " --hostname " + host
	}
	return command
}

// inboxLeavesOut says whether the user has an account of a service the inbox does
// not read.
func (a *app) inboxLeavesOut() bool {
	return slices.ContainsFunc(a.settings.HostingAccounts, func(account hostingAccount) bool {
		return !forge.CanHostRepositories(forge.Provider(account.Provider))
	})
}

// inboxLocalFolders are the recent repositories on this computer, main
// checkouts before linked worktrees.
func (a *app) inboxLocalFolders() []string {
	var main, linked []string
	for _, recent := range a.recentRepositories {
		if recent.EditorOnly || strings.Contains(recent.Path, "://") {
			continue
		}
		if recent.Worktree {
			linked = append(linked, recent.Path)
		} else {
			main = append(main, recent.Path)
		}
	}
	folders := append(main, linked...)
	return folders[:min(len(folders), inboxLocalLimit)]
}

// projectKey is what two addresses of one project share.
func projectKey(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return strings.ToLower(parsed.Hostname() + remoteWebRepositoryPath(parsed.Path))
}

// readLocalProjects finds which folder holds which project, by the remotes in
// each one's configuration. The first folder of a project keeps it.
func readLocalProjects(ctx context.Context, folders []string) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, inboxLocalTime)
	defer cancel()
	projects := map[string]string{}
	for _, folder := range folders {
		if ctx.Err() != nil {
			break
		}
		// A folder that is gone or has no remote just answers nothing.
		output, _ := executil.CommandContext(ctx, "git", "-C", folder, "config", "--get-regexp", `^remote\..*\.url$`).Output()
		for _, line := range strings.Split(string(output), "\n") {
			_, address, ok := strings.Cut(strings.TrimSpace(line), " ")
			if !ok {
				continue
			}
			if key := projectKey(deriveRemoteWebURL(address)); key != "" && projects[key] == "" {
				projects[key] = folder
			}
		}
	}
	return projects
}

// folderOf is the local folder of the request's repository, or "".
func (i *requestInboxState) folderOf(item forge.InboxItem) string {
	return i.local[projectKey(forge.RequestProjectURL(item.URL))]
}

// shown are the chosen tab's requests that have every word of the search.
func (i *requestInboxState) shown() []forge.InboxItem {
	items := i.lists[i.tab].items
	words := strings.Fields(strings.ToLower(i.query))
	if len(words) == 0 {
		return items
	}
	var found []forge.InboxItem
	for _, item := range items {
		text := strings.ToLower(item.Repository + " " + requestNumberText(item.ChangeRequest) + " " + item.Title + " " + item.Author)
		all := true
		for _, word := range words {
			all = all && strings.Contains(text, word)
		}
		if all {
			found = append(found, item)
		}
	}
	return found
}

func (a *app) openInboxRequest(item forge.InboxItem) {
	folder := a.requestInbox.folderOf(item)
	if folder == "" || a.openRequestTab == nil {
		a.openInboxInBrowser(item)
		return
	}
	a.rememberHostingSource(a.requestInbox.source)
	a.closeRequestInbox()
	a.openRequestTab(folder, item.ChangeRequest)
}

func (a *app) openInboxInBrowser(item forge.InboxItem) {
	if item.URL != "" && ui.SafeToOpen(item.URL) && a.openExternalURL != nil {
		a.openExternalURL(item.URL)
	}
}

// showRequest goes to a request on the Pull Request page. One the list does not
// have is put at its top.
func (a *app) showRequest(item forge.ChangeRequest) {
	if !a.sectionVisible(sectionPullRequests) {
		a.setSectionVisible(sectionPullRequests, true)
		a.saveSettings()
	}
	cr := &a.changeRequests
	cr.filter, cr.selected = 0, -1
	cr.search, cr.filters = "", changeRequestFilterValues{}
	cr.created = &item
	a.setWorkspaceTab(sectionPullRequests)
	a.refreshChangeRequests()
}

func (a *app) requestInboxModal() {
	inbox := &a.requestInbox
	const title = "Pull request inbox"
	a.hostingDialog(func() bool { return inbox.open }, 760, func() string { return title }, a.closeRequestInbox, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(inboxIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(tr("Open requests from all your repositories")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			iconButton("Close the inbox", "Escape", closeIcon, nil, a.closeRequestInbox)
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(260), s.NoShrink(true)).Children(func() {
				a.hostingSourceSelect(func() string { return inbox.source }, func(key string) {
					if key != inbox.source {
						inbox.source = key
						a.loadRequestInbox()
					}
				})
			})
			iconButton("Add an account or your own server", "Add an account or your own server", plusIcon, nil, a.openHostingAccess)
			field := searchField(bind(&inbox.query)).Placeholder(tr("Search by repository, title or author"))
			recordedField(field.Element).Label(tr("Search the inbox")).AutoFocus().Style(s.Grow(1), s.MinWidth(0))
			iconButton("Read the inbox again", "Read the inbox again", refreshIcon, inbox.loading, a.loadRequestInbox)
		})
		stateTabRow(tr("Why it is in the inbox"), bind(&inbox.tab), len(inboxKinds), func(i int) string {
			list, label := inbox.lists[i], tr(inboxKinds[i].label)
			switch {
			case list.loading || list.err != "":
				return label
			case len(list.items) >= forge.InboxLimit:
				return trf("%s (%d+)", label, forge.InboxLimit)
			}
			return trf("%s (%d)", label, len(list.items))
		})
		// An account may have been added or signed in to in the settings.
		ui.Watch(live(func() bool { return a.gitReady.open }), func(open, _ bool) {
			if !open && inbox.open {
				a.loadRequestInbox()
			}
		})
		// A fixed height, so that the dialog stays still while the lists arrive.
		ui.Column().Style(s.Width(s.Fill), s.Height(420), s.Shrink(1), s.MinHeight(120), s.Gap(8)).Children(a.requestInboxList)
		skippedEntriesNote(func() []int { return inbox.lists[inbox.tab].skipped })
		// Always there, so that a missing service does not look like a fault.
		ui.Text(tr("Works with GitHub, GitLab, Gitea and Forgejo. Bitbucket and Gerrit are not supported here yet: open the repository to see its requests.")).
			Style(s.Width(s.Fill), s.NoShrink(true), smallText(1), s.Dynamic(func() s.Attr {
				trackUI()
				if a.inboxLeavesOut() {
					return s.TextColor(s.Palette.Warning)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
	})
}

func (a *app) requestInboxList() {
	inbox := &a.requestInbox
	type shape struct {
		tab                   int
		loading               bool
		problem, setup, empty string
	}
	ui.DynamicOn(live(func() shape {
		list := inbox.lists[inbox.tab]
		now := shape{tab: inbox.tab, loading: list.loading, problem: list.err, setup: list.setup}
		switch {
		case list.loading || list.err != "" || len(inbox.shown()) > 0:
		case len(list.items) == 0:
			now.empty = inboxKinds[inbox.tab].empty
		default:
			now.empty = "No matching requests"
		}
		return now
	}), func(now shape) {
		message := func(body func()) {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(body)
		}
		switch {
		case now.setup != "":
			message(func() { a.inboxSetup(now.setup) })
		case now.problem != "":
			a.hostingProblem(now.problem, a.loadRequestInbox)
		case now.loading:
			message(func() {
				ui.Spinner().Label(tr("Reading the inbox…"))
				ui.Text(tr("Reading the inbox…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case now.empty != "":
			message(func() { ui.Text(tr(now.empty)).Style(s.TextColor(s.Palette.TextMuted)) })
		default:
			// The folder is part of the row, so one found late draws it anew.
			framedList(func() []inboxRow {
				items := inbox.shown()
				rows := make([]inboxRow, len(items))
				for i, item := range items {
					rows[i] = inboxRow{item, inbox.folderOf(item)}
				}
				return rows
			}, func(row inboxRow) string { return row.item.URL + "\n" + row.folder }, inboxRowHeight, tr("Requests"), a.requestInboxRow)
		}
	})
}

// inboxSetup says how to connect the account, instead of an error.
func (a *app) inboxSetup(needs string) {
	account, services := ui.Untrack(func() hostingAccount { return a.hostingSource(a.requestInbox.source).account }), currentServices()
	tool, page := inboxTool(account)
	line := func(text string) {
		ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(460))
	}
	ui.Icon(inboxIcon).Style(s.FontSize(30), s.TextColor(s.Palette.Accent))
	ui.Text(trf("Connect %s to see your requests", hostingHostname(account.URL))).Style(s.FontSize(15), s.FontWeight(s.Bold))
	if needs == inboxNeedsTool {
		line(trf("%s is read through its command line tool, %s, which is not on this computer. Install it, then sign in.", hostingProviderName(account.Provider), tool))
	} else {
		line(trf("Run %s in a terminal, or add an access token in Git setup.", inboxSignIn(account)))
	}
	line(tr("A GitLab, Gitea or GitHub Enterprise server of your own is added in Git setup too."))
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.Padding(6, 0, 0)).Children(func() {
		if needs == inboxNeedsTool {
			externalLinkButton(navPrimaryButton, trf("Get %s", tool), page).OnClick(handler(func() {
				if a.openExternalURL != nil {
					a.openExternalURL(page)
				}
			}))
		} else {
			navPrimaryButton(tr("Copy command")).OnClick(handler(func() { a.notifyCopied(services, "command", inboxSignIn(account)) }))
		}
		navButton(tr("Git setup")).OnClick(handler(a.openHostingAccess))
		navButton(tr("Try again")).OnClick(handler(a.loadRequestInbox))
	})
}

type inboxRow struct {
	item   forge.InboxItem
	folder string
}

func (a *app) requestInboxRow(shown inboxRow) ui.Element {
	item, services := shown.item, currentServices()
	muted := s.TextColor(s.Palette.TextMuted)
	tip, icon := tr("Open in your browser: this repository is not on Home's recent list"), externalLinkIcon
	if shown.folder != "" {
		tip, icon = trf("Open in %s", shown.folder), chevronRightIcon
	}
	row := navButtonBase().Label(trf("Open %s", item.Repository+" "+requestNumberText(item.ChangeRequest))).Tooltip(tip).
		OnClick(handler(func() { a.openInboxRequest(item) }))
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		if shown.folder != "" {
			m.Item(tr("Open in the app")).OnClick(handler(func() { a.openInboxRequest(item) }))
		}
		m.Item(tr("Open in browser")).OnClick(handler(func() { a.openInboxInBrowser(item) }))
		m.Item(tr("Copy link")).OnClick(handler(func() { a.notifyCopied(services, "request link", item.URL) }))
		a.copyDeepLinkItem(m, services, newDeepLink(shareableRemote(forge.RequestProjectURL(item.URL)), "pr", strconv.Itoa(item.Number)))
	}))
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(inboxRowHeight), s.Align(s.Center), s.Padding(0, 12), s.Gap(12))
	return row.Children(func() {
		ui.Icon(pullRequestIcon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(s.Palette.Success))
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(requestListTitle(item.ChangeRequest)).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				if item.Draft {
					pickerBadge(tr("Draft"))
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(item.Repository+" "+requestNumberText(item.ChangeRequest)).Style(muted, smallText(2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				ui.Text(item.Author).Style(muted, smallText(2), s.SingleLine(true), s.NoShrink(true))
			})
		})
		if !item.UpdatedAt.IsZero() {
			ui.Text(relTime(item.UpdatedAt.Unix())).Style(muted, smallText(2), s.SingleLine(true), s.NoShrink(true))
		}
		ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true), muted)
	})
}
