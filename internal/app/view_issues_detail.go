package app

import (
	"fmt"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) issueDetailPane() {
	st := &a.issues
	islandCard(ui.Column().Style(s.Grow(1), s.Gap(12), s.Padding(16))).Children(func() {
		type face struct {
			number int
			detail *forge.IssueDetail
			err    string
			write  bool
			rules  issueRules
		}
		ui.DynamicOn(live(func() face {
			issue, ok := a.selectedIssue()
			if !ok {
				return face{}
			}
			now := face{number: issue.Number, err: st.detailErr, write: a.canWriteIssues(), rules: a.issueRules()}
			if st.detail != nil && st.detail.Issue.Number == issue.Number {
				now.detail = st.detail
			}
			return now
		}), func(now face) {
			issue, ok := a.selectedIssue()
			switch {
			case !ok:
				issueEmpty(issueIcon, s.Palette.TextMuted, tr("Select an issue"), tr("Its description and comments show here."), nil)
			case now.detail != nil:
				hostingPane(lazyScroll(&st.paneScroll), func() bool { return true }, func() {
					a.issueHeader(now.detail.Issue)
					ui.Divider()
				}, func() { a.issueConversation(*now.detail) })
			case now.err != "":
				a.issueHeader(issue)
				issueEmpty(warningIcon, s.Palette.Warning, tr("Could not load the issue"), now.err, func() {
					navPrimaryButton(tr("Retry")).OnClick(handler(func() { a.loadIssueDetail(true) }))
				})
			default:
				a.issueHeader(issue)
				loadingPane("Fetching", "Fetching…")
			}
		})
	})
}

// issueHeader is the number and title, then where the issue stands.
func (a *app) issueHeader(issue forge.Issue) {
	st := &a.issues
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Row().Style(s.Align(s.Start), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			a.underlinedLink(fmt.Sprintf("%s #%d", tr("Issue"), issue.Number), tr("Open this issue in your browser"), issue.URL)
			ui.Text(issue.Title).Selectable().Style(s.FontSize(hostingTitleSize), s.FontWeight(s.Bold))
		})
		flatIconButton("Open in browser", "Open this issue in your browser", externalLinkIcon, 15, 4,
			func() bool { return issue.URL == "" || a.openExternalURL == nil }, func() { a.openExternalURL(issue.URL) })
		flatIconButton("Refresh issue", "Reload the issue and its comments", refreshIcon, 15, 4,
			func() bool { return st.reading }, func() { a.loadIssueDetail(true) })
		a.markdownSourceButton()
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		// While a change is being made the old state is not shown.
		ui.DynamicOn(live(func() string { return st.busy }), func(busy string) {
			if busy != "" {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(3, 10), cornerRadius(12), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
					ui.Text(tr(busy)).Style(s.FontWeight(s.Bold))
				})
				return
			}
			label, color, icon := issueStateLook(issue.State)
			statePill(label, color, icon)
		})
		if issue.Author != "" {
			a.personAvatar(issue.Author, issue.AuthorAvatar)
			ui.Text(issue.Author).Style(s.FontWeight(s.Bold))
		}
		if age := relativeTime(issue.CreatedAt); age != "" {
			ui.Text(trf("opened this issue %s", age)).Style(muted).Tooltip(requestTime(issue.CreatedAt))
		}
		if issue.State == forge.StateClosed {
			if age := relativeTime(issue.ClosedAt); age != "" {
				ui.Text("· " + trf("closed %s", age)).Style(muted).Tooltip(requestTime(issue.ClosedAt))
			}
		}
	})
}

// issueConversation is the description and comments on one line down the page,
// with what the issue carries beside them.
func (a *app) issueConversation(detail forge.IssueDetail) {
	issue := detail.Issue
	st := &a.issues
	pageProblem(func() string { return st.writeErr })
	pageProblem(func() string {
		if len(detail.Unread) == 0 {
			return ""
		}
		return tr("Part of this issue could not be read.") + "\n" + unreadParts(detail.Unread)
	})
	newContentNotice(func() bool { return st.news != nil }, "There is new activity on this issue", func() {
		if news := st.news; news != nil {
			a.showIssueDetail(*news)
		}
	})
	// The place is kept while the same issue is read again.
	scroll := lazyScroll(&st.pageScroll)
	if st.pageScrollFor != issue.Number {
		st.pageScrollFor = issue.Number
		scrollToTop(scroll)
		scrollToTop(st.paneScroll)
	}
	hostingScroll(scroll).Children(func() {
		conversationPage(func() {
			writable := a.canWriteIssues()
			// The conversation ends with the comment box, or with why there is none.
			ended := !writable && a.issues.readOnly == ""
			last := len(detail.Comments) == 0 && ended
			a.issueComment(detail, forge.Discussion{
				Author: issue.Author, AuthorAvatar: issue.AuthorAvatar, Body: issue.Body, CreatedAt: issue.CreatedAt,
			}, true, last)
			for i, comment := range detail.Comments {
				last := i == len(detail.Comments)-1 && ended
				if comment.System {
					a.timelineEvent(comment, false, last, nil, a.issueMarkdown)
					continue
				}
				a.issueComment(detail, comment, false, last)
			}
			if writable {
				a.issueComposer(issue, detail.Viewer, detail.ViewerAvatar)
				return
			}
			if a.issues.readOnly != "" {
				a.timelineLocked(a.issues.readOnly)
			}
		}, func() { a.issueSidebar(detail) })
	})
}

// issueComment is one comment as a card under its author's name.
func (a *app) issueComment(detail forge.IssueDetail, comment forge.Discussion, description, last bool) {
	issue, viewer := detail.Issue, detail.Viewer
	mine := viewer != "" && strings.EqualFold(viewer, comment.Author)
	said := "commented %s"
	if description {
		said = "opened %s"
	}
	a.timelineComment(timelineCard{
		author: comment.Author, avatar: comment.AuthorAvatar, said: saidAgo(said, comment.CreatedAt), when: comment.CreatedAt,
		mine: func() bool { return mine }, first: description, last: last,
		badges: func() {
			if comment.ID == pendingComment {
				postingMark()
				return
			}
			if strings.EqualFold(comment.Author, issue.Author) {
				pill(tr("Author"), s.Palette.TextMuted, nil)
			}
			if mine && !description && comment.CommentID != "" && a.canWriteIssues() {
				iconButton("Delete comment", "Delete comment", trashIcon,
					liveBool(func() bool { return a.issues.busy != "" }),
					func() { a.confirmDeleteIssueComment(comment) })
			}
		},
		body: func() {
			timelineBody(func() {
				if strings.TrimSpace(comment.Body) == "" {
					ui.Text(tr("No description provided")).Style(s.TextColor(s.Palette.TextMuted))
					return
				}
				a.issueText(detail, comment, description)
			})
		},
	})
}

func (a *app) issueMarkdown(text string) {
	a.hostingMarkdown(text, func() *hostedReading { return a.issues.md })
}

// issueComposer writes the next comment, and closes or reopens the issue.
func (a *app) issueComposer(issue forge.Issue, viewer, avatar string) {
	st := &a.issues
	busy := func() bool { return st.busy != "" }
	a.timelineWriter(timelineComposer{
		id: "issue", draft: &st.comment, page: func() string { return issue.URL }, viewer: func() (string, string) { return viewer, avatar }, busy: busy,
		extra: func() {
			label := "Close issue"
			if issue.State == forge.StateClosed {
				label = "Reopen issue"
			}
			navButton(tr(label)).Disabled(liveBool(busy)).OnClick(handler(func() { a.confirmIssueState(issue) }))
		},
		post: a.postIssueComment,
	})
}

// issueSidebar is who is on the issue, its labels and milestone, and who has
// spoken.
func (a *app) issueSidebar(detail forge.IssueDetail) {
	issue := detail.Issue
	a.panelAssignees(issue.Assignees, true, a.issueFieldButton(issueAssignees))
	panelLabels(issue.Labels, func(name string) { styledLabel(name, issue.LabelStyles[name]) }, a.issueFieldButton(issueLabels))
	panelMilestone(issue.Milestone, a.issueFieldButton(issueMilestone))
	var people []forge.Person
	seen := map[string]bool{}
	add := func(name, avatar string) {
		if name != "" && !seen[name] {
			seen[name] = true
			people = append(people, forge.Person{Username: name, Avatar: avatar})
		}
	}
	add(issue.Author, issue.AuthorAvatar)
	for _, comment := range detail.Comments {
		if !comment.System {
			add(comment.Author, comment.AuthorAvatar)
		}
	}
	a.panelParticipants(people)
}

// newIssueModal writes a new issue: a title and a description.
func (a *app) newIssueModal() {
	st := &a.issues
	closeModal := func() {
		if !st.submitting {
			st.creating = false
		}
	}
	modalOverlay(func() bool { return st.creating }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("New issue")).
				Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12),
					s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(issueIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(tr("New issue")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, closeModal)
				})
				// A low window scrolls what is written and keeps the buttons.
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.NoShrink(true)).Children(func() {
						ui.Text(tr("Title")).Style(s.FontWeight(s.Bold))
						title := textInput(bind(&st.newTitle)).Placeholder(tr("What is the problem or idea?")).OnSubmit(handler(a.submitNewIssue))
						title.AutoFocus()
						recordedField(title.Element).Label(tr("Title")).Style(s.Width(s.Fill))
						templateField(func() []requestTemplate { return st.templates }, func() string {
							if st.template == "" {
								return noTemplate
							}
							return st.template
						}, a.useIssueTemplate)
						ui.Text(tr("Description")).Style(s.FontWeight(s.Bold))
						a.writingBox("new-issue", &st.newBody, a.issuesWebURL, 220, tr("Describe it, / for blocks"), tr("Description"), false, func() *ui.TextAreaElement {
							field := textArea(bind(&st.newBody)).Placeholder(tr("Describe it using Markdown"))
							field.Label(tr("Description")).Style(s.Width(s.Fill), s.Height(256))
							return field
						})
						a.newIssueFields()
					})
				})
				ui.Show(liveBool(func() bool { return st.createErr != "" }), func() {
					ui.Text(live(func() string { return st.createErr })).Style(s.TextColor(s.Palette.Danger))
				})
				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
					ui.Show(liveBool(func() bool { return st.submitting }), func() {
						ui.Spinner().Label(tr("Working"))
					})
					navButton(tr("Cancel")).OnClick(handler(closeModal))
					navPrimaryButton(tr("Create issue")).
						Disabled(liveBool(func() bool { return st.submitting || strings.TrimSpace(st.newTitle) == "" })).
						OnClick(handler(a.submitNewIssue))
				})
			})
		})
	})
}
