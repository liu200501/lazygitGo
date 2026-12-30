package app

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func patchLineNumber(line int) string {
	if line <= 0 {
		return ""
	}
	return strconv.Itoa(line)
}

func fileStatusColor(theme *ui.Theme, status string) s.Color {
	switch strings.ToLower(status) {
	case "added":
		return theme.Success
	case "deleted", "removed":
		return theme.Danger
	case "renamed":
		return theme.Accent
	}
	return theme.Warning
}

var (
	htmlListItem = regexp.MustCompile(`(?i)<li>`)
	htmlCode     = regexp.MustCompile(`(?i)</?code>`)
	htmlTags     = regexp.MustCompile(`(?i)</?(ul|ol|li|p|br)\s*/?>`)
)

// htmlNoteToMarkdown turns the small HTML GitLab puts in system notes (lists
// of commits, code spans) into Markdown the viewer can show.
func htmlNoteToMarkdown(body string) string {
	if !strings.Contains(body, "<") {
		return body
	}
	body = htmlListItem.ReplaceAllString(body, "\n- ")
	body = htmlCode.ReplaceAllString(body, "`")
	body = htmlTags.ReplaceAllString(body, "")
	return html.UnescapeString(body)
}

// line0 is where a timeline line starts: at the marker's centre for the first
// entry, at the top otherwise.
func line0(first bool, center float32) float32 {
	if first {
		return center
	}
	return 0
}

// requestColor reads a "#rrggbb" colour from the service, or reports false.
func requestColor(value string) (s.Color, bool) {
	value = strings.TrimSpace(value)
	if len(value) != 7 || value[0] != '#' {
		return s.Color{}, false
	}
	if _, err := strconv.ParseUint(value[1:], 16, 32); err != nil {
		return s.Color{}, false
	}
	return s.Hex(value), true
}

// requestLabel draws a label in the colours the service gives it, falling back
// to the theme's when it gave none.
func (a *app) requestLabel(name string) {
	item, _ := a.selectedChangeRequest()
	style, ok := item.LabelStyles[name]
	if detail := a.changeRequests.detail; !ok && detail != nil {
		style = detail.Side.Labels[name]
	}
	styledLabel(name, style)
}

// styledLabel is a label in the server's colors, or the theme's without them.
func styledLabel(name string, style forge.LabelStyle) {
	fill, ok := requestColor(style.Color)
	if !ok {
		labelPill(name)
		return
	}
	textColor, hasText := requestColor(style.TextColor)
	if !hasText {
		textColor = textOn(style.Color)
	}
	text := s.Of(s.FontWeight(s.Bold), smallText(2), s.SingleLine(true))
	scope, value, scoped := strings.Cut(name, "::")
	if !scoped || scope == "" || value == "" {
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), cornerRadius(9), s.Padding(1, 8), s.Background(fill)).Children(func() {
			ui.Text(name).Style(text, s.TextColor(textColor))
		})
		return
	}
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), cornerRadius(9), s.BorderWidth(1), s.BorderColor(fill),
		s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Padding(1, 7), s.Background(fill)).Children(func() {
			ui.Text(scope).Style(text, s.TextColor(textColor))
		})
		ui.Box().Style(s.Padding(1, 7), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text(value).Style(text, s.TextColor(s.Palette.Text))
		})
	})
}

// changeRequestSidebar is the panel beside the Overview: assignees, reviewers
// with their approvals, labels, milestone, time and participants.
func (a *app) changeRequestSidebar(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	side := detail.Side
	a.panelAssignees(side.Assignees, true, nil)
	a.reviewerSection(detail)
	if len(detail.Votes) > 0 {
		panelSection(tr("Review votes"), false, func() {
			for _, vote := range detail.Votes {
				color := s.Palette.TextMuted
				if strings.HasPrefix(vote.Score, "+") {
					color = s.Palette.Success
				} else if strings.HasPrefix(vote.Score, "-") {
					color = s.Palette.Danger
				}
				a.panelPerson(vote.Person, func() { pill(vote.Label+" "+vote.Score, color, nil) })
			}
		})
	}
	item, _ := a.selectedChangeRequest()
	panelLabels(item.Labels, a.requestLabel, nil)
	panelMilestone(side.Milestone, nil)
	if side.TimeSpent != "" || side.TimeEstimate != "" {
		panelSection(tr("Time tracking"), false, func() {
			if side.TimeSpent != "" {
				ui.Text(tr("Spent") + ": " + side.TimeSpent)
			}
			if side.TimeEstimate != "" {
				ui.Text(tr("Estimate") + ": " + side.TimeEstimate).Style(muted)
			}
		})
	}
	a.panelParticipants(side.Participants)
}

// chooseChangeRequestRow makes the request on index the chosen one and reads
// its details, unless it already is.
func (a *app) chooseChangeRequestRow(index int) {
	if a.changeRequests.selected != index {
		a.changeRequests.selected = index
		a.loadSelectedChangeRequestDetail(false)
	}
}

// changeRequestRowMenu is the context menu of one listed request. Everything in
// it reads or copies; nothing changes the request on the hosting site.
func (a *app) changeRequestRowMenu(m *ui.Menu, index int, services uiServices) {
	if index < 0 || index >= len(a.changeRequests.items) {
		return
	}
	item := a.changeRequests.items[index]
	choose := func() { a.chooseChangeRequestRow(index) }
	open := func(target string) {
		if target != "" && ui.SafeToOpen(target) && a.openExternalURL != nil {
			a.openExternalURL(target)
		}
	}
	canOpen := func(target string) bool { return target != "" && ui.SafeToOpen(target) && a.openExternalURL != nil }

	m.Item(tr("Open in browser")).Disabled(!canOpen(item.URL)).OnClick(handler(func() {
		open(item.URL)
	}))
	if a.canOpenRequestWorktree(item) {
		m.Item(tr("Check out")).Disabled(a.actionBusy).OnClick(handler(func() {
			choose()
			a.checkoutRequest(item)
		}))
		m.Item(tr("Open in new worktree")).Disabled(a.actionBusy).OnClick(handler(func() {
			choose()
			a.openRequestWorktree(item)
		}))
	}
	if a.canReachRequestCode(item) {
		m.Item(trf("Compare with %s", item.TargetBranch)).OnClick(handler(func() {
			choose()
			a.compareRequest(item, compareModeBranch)
		}))
	}
	m.Submenu(tr("Open page in browser"), func(sub *ui.Menu) {
		entries := []struct {
			label, target, branch string
		}{
			{"Commits", requestSectionURL(item, "commits"), ""},
			{"Changes", requestSectionURL(item, "changes"), ""},
			{"Source branch: %s", requestBranchURL(item, item.SourceBranch, true), item.SourceBranch},
			{"Target branch: %s", requestBranchURL(item, item.TargetBranch, false), item.TargetBranch},
		}
		for i, entry := range entries {
			if i == 2 {
				sub.Separator()
			}
			label := tr(entry.label)
			if entry.branch != "" {
				label = trf(entry.label, entry.branch)
			}
			sub.Item(label).Disabled(!canOpen(entry.target)).OnClick(handler(func() {
				open(entry.target)
			}))
		}
	})
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		command := a.requestCheckoutLine(item)
		sub.Item(tr("Link")).Disabled(item.URL == "").OnClick(handler(func() {
			a.notifyCopied(services, "request link", item.URL)
		}))
		a.copyDeepLinkItem(sub, services, a.requestDeepLink(item))
		sub.Item(tr("Number")).OnClick(handler(func() {
			a.notifyCopied(services, "request number", requestNumberText(item))
		}))
		sub.Item(tr("Title")).OnClick(handler(func() {
			a.notifyCopied(services, "request title", item.Title)
		}))
		sub.Separator()
		sub.Item(tr("Source branch name")).Disabled(item.SourceBranch == "").OnClick(handler(func() {
			a.notifyCopied(services, "branch name", item.SourceBranch)
		}))
		if !a.canMutateGitWorkspace() {
			return
		}
		sub.Item(tr("Checkout command")).Disabled(command == "").OnClick(handler(func() {
			a.notifyCopied(services, "checkout command", command)
		}))
	})
	if item.Author != "" {
		m.Separator()
		m.Item(trf("Show requests by %s", item.Author)).OnClick(handler(func() {
			choose()
			a.changeRequests.filters.Author = item.Author
			a.changeRequests.filterDraft = a.changeRequests.filters
			a.searchChangeRequests()
		}))
	}
}

// requestNumberText is the number the way the provider writes it.
func requestNumberText(item forge.ChangeRequest) string {
	if item.Provider == forge.GitLab {
		return fmt.Sprintf("!%d", item.Number)
	}
	return fmt.Sprintf("#%d", item.Number)
}

// requestCheckoutCommand is the provider CLI command that checks the request out.
func requestCheckoutCommand(item forge.ChangeRequest) string {
	switch item.Provider {
	case forge.GitHub:
		return fmt.Sprintf("gh pr checkout %d", item.Number)
	case forge.GitLab:
		return fmt.Sprintf("glab mr checkout %d", item.Number)
	case forge.Bitbucket, forge.Gitea:
		// Bitbucket and Gitea have no CLI here; a same-repository request is just its branch.
		if item.SourceBranch != "" && !item.CrossRepo {
			return "git fetch origin " + checkoutBranchArgument(item.SourceBranch) + " && git switch " + checkoutBranchArgument(item.SourceBranch)
		}
	}
	return ""
}

// checkoutBranchArgument leaves an ordinary branch name readable and quotes
// anything a shell would treat specially.
func checkoutBranchArgument(branch string) string {
	for _, r := range branch {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/-", r)) {
			return shellQuote(branch)
		}
	}
	return branch
}

// requestListTitle is the title as the list shows it: a draft's own "Draft:"
// prefix is dropped because the row already marks it as a draft.
func requestListTitle(item forge.ChangeRequest) string {
	title := strings.TrimSpace(item.Title)
	if item.Draft {
		for _, prefix := range []string{"draft:", "[draft]", "(draft)"} {
			if len(title) > len(prefix) && strings.EqualFold(title[:len(prefix)], prefix) {
				return strings.TrimSpace(title[len(prefix):])
			}
		}
	}
	return title
}

func isDefaultBranchName(name string) bool {
	return name == "main" || name == "master"
}

// middleEllipsis shortens a name to at most limit characters by cutting its
// middle, keeping both the start and the end.
func middleEllipsis(name string, limit int) string {
	runes := []rune(name)
	if limit < 5 || len(runes) <= limit {
		return name
	}
	head := (limit - 1) / 2
	tail := limit - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

// parseChangeRequestSearch lets the search box carry filters as words:
// @user, user:name or author:user, assignee:, reviewer:, source:, target:, label:,
// after:YYYY-MM-DD, before:YYYY-MM-DD and draft:yes|no. Anything else is the
// text the host searches titles and descriptions for. A dialog filter wins
// over the same filter written here.
func parseChangeRequestSearch(search string) (text string, typed changeRequestFilterValues) {
	fields := map[string]*string{
		"author": &typed.Author, "user": &typed.Author, "assignee": &typed.Assignee, "reviewer": &typed.Reviewer,
		"source": &typed.Source, "head": &typed.Source, "target": &typed.Target, "base": &typed.Target,
		"label": &typed.Label, "after": &typed.After, "before": &typed.Before,
	}
	var words []string
	for _, word := range strings.Fields(search) {
		if len(word) > 1 && word[0] == '@' {
			name := word[1:]
			// "@user:name" is a common slip for "@name".
			if key, value, ok := strings.Cut(name, ":"); ok && value != "" &&
				(strings.EqualFold(key, "user") || strings.EqualFold(key, "author")) {
				name = value
			}
			if typed.Author == "" {
				typed.Author = name
				continue
			}
		} else if key, value, ok := strings.Cut(word, ":"); ok && value != "" {
			key = strings.ToLower(key)
			if key == "draft" {
				switch strings.ToLower(value) {
				case "yes", "true", "only":
					typed.Draft = 1
					continue
				case "no", "false", "exclude":
					typed.Draft = 2
					continue
				}
			} else if target := fields[key]; target != nil && *target == "" {
				if (key == "after" || key == "before") && !forge.ValidDate(value) {
					words = append(words, word)
					continue
				}
				*target = value
				continue
			}
		}
		words = append(words, word)
	}
	return strings.Join(words, " "), typed
}

// textOn is black or white, whichever reads on a label of the given color.
func textOn(color string) s.Color {
	value, err := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 32)
	if err != nil || len(strings.TrimPrefix(color, "#")) != 6 {
		return s.Palette.AccentText
	}
	r, g, b := float64(value>>16&0xff), float64(value>>8&0xff), float64(value&0xff)
	if 0.299*r+0.587*g+0.114*b > 150 {
		return s.RGBA(20, 20, 20, 1)
	}
	return s.RGBA(255, 255, 255, 1)
}
