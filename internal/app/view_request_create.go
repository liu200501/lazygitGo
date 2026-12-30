package app

import (
	"fmt"
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// newRequestModal is the dialog that opens a pull or merge request.
func (a *app) newRequestModal() {
	form := &a.newRequest
	closeModal := func() { form.open = false }
	a.hostingDialog(func() bool { return form.open }, 780, a.newRequestTitle, closeModal, func() {
		type head struct{ title, project string }
		ui.DynamicOn(live(func() head {
			_, project, page := a.newRequestProject()
			if at, err := url.Parse(page); err == nil && at.Host != "" {
				project = at.Host + "/" + project
			}
			return head{a.newRequestTitle(), project}
		}), func(now head) { dialogHeader(pullRequestIcon, tr(now.title), now.project, closeModal) })
		body := ui.ScrollView().Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0))
		a.onElementShortcut(body, ui.Cmd, ui.KeyEnter, shortcut("new-request/create", cmdShortcutChord()+"+Enter", tr("Create")), a.createNewRequest)
		body.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
				a.newRequestBranches()
				a.newRequestSummary()
				ui.DynamicOn(live(func() string { return fmt.Sprintf("%#v", a.newRequestNotes()) }), func(string) {
					for _, note := range a.newRequestNotes() {
						a.newRequestNote(note)
					}
				})
				dialogProblem(func() string { return form.err })
				a.newRequestTitleField()
				a.newRequestDescription()
				a.newRequestReviewers()
				ui.Row().Style(s.Gap(18), s.Align(s.Center), s.Wrap(true)).Children(func() {
					recordedInput(ui.Checkbox(bindFunc(func() bool { return form.text.draft }, func(on bool) { form.text.draft = on }), tr("Create as draft")))
					ui.Show(liveBool(func() bool { return form.facts.Pushed != "" && form.facts.Ahead > 0 && form.branch.Local != "" }), func() {
						recordedInput(ui.Checkbox(bindFunc(func() bool { return !form.leaveOut }, func(on bool) { form.leaveOut = !on }), tr("Push new commits first")))
					})
				})
			})
		})
		dialogFooter(func() bool { return a.newRequestBusy() || form.server.busy }, func() string {
			switch {
			case form.sending:
				return "Creating…"
			case form.pushing:
				return "Pushing…"
			case form.forking:
				return "Forking…"
			}
			return "Asking the server…"
		}, a.newRequestPageButton, func() {
			dialogSecondaryButton(tr("Close")).OnClick(handler(closeModal))
			ui.DynamicOn(live(form.needsPush), func(push bool) {
				label := "Create"
				if push {
					label = "Push and create"
				}
				navPrimaryButton(tr(label)).Disabled(liveBool(func() bool { return !a.canSendNewRequest() })).OnClick(handler(a.createNewRequest))
			})
		})
	})
}

func (a *app) newRequestPageButton() {
	form := &a.newRequest
	ui.Show(liveBool(func() bool { return a.openExternalURL != nil && a.newRequestPage(false) != "" }), func() {
		button := navButtonBase().Label(tr("Open on the web")).Style(s.Gap(6), s.Align(s.Center), s.Padding(5, 8), cornerRadius(6),
			s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfaceHover)))
		button.Tooltip(live(func() string {
			if form.needsPush() && a.canPushNewRequest() {
				return tr("Push the branch, then open the page that creates the request")
			}
			return tr("Open the page that creates a pull or merge request")
		})).Disabled(liveBool(a.newRequestBusy)).OnClick(handler(a.openNewRequestPage))
		button.Children(func() {
			ui.Icon(externalLinkIcon).Style(s.FontSize(13))
			ui.Text(tr("Open on the web")).Style(s.SingleLine(true))
		})
	})
}

// branchField shows a branch and searches the others as one types.
func branchField(label string, get func() string, set func(string), options func() []string) ui.Element {
	field := ui.Combobox(bindFunc(get, set), live(options)).Label(tr(label))
	return recordedInput(sunken(field)).Style(s.Width(230), s.Shrink(1), s.MinWidth(120))
}

func (a *app) newRequestBranches() {
	form := &a.newRequest
	word := func(text string) {
		ui.Text(tr(text)).Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		word("From")
		branchField("Source branch", func() string { return requestBranchText(form.branch) }, a.setNewRequestBranch, a.requestBranches)
		word("into")
		branchField("Target branch", func() string { return form.target }, a.setNewRequestTarget, func() []string {
			source := ""
			if fork, _ := a.newRequestSource(); fork == "" {
				source = form.facts.RemoteBranch
			}
			return a.requestTargets(a.newRequestRemote(), source, form.target)
		})
		// A branch can go to a fork as well, where the remotes know one.
		type place struct {
			remote, project string
			several         bool
		}
		ui.DynamicOn(live(func() place {
			fork, here := a.newRequestSource()
			if !here || form.branch.Local == "" || form.facts.of == "" {
				return place{several: form.branch.Local != "" && form.facts.of != "" && len(a.pushRemotes()) > 0, remote: form.facts.Remote}
			}
			return place{form.facts.Remote, fork, len(a.pushRemotes()) > 1}
		}), func(now place) {
			switch {
			case now.several:
				word("pushed to")
				names := a.pushRemotes()
				field := selectField(bindFunc(func() string { return a.pushRemoteLabel(form.facts.Remote) }, func(label string) {
					for _, name := range names {
						if a.pushRemoteLabel(name) == label {
							a.setNewRequestRemote(name)
						}
					}
				}), func() []string {
					labels := make([]string, len(names))
					for i, name := range names {
						labels[i] = a.pushRemoteLabel(name)
					}
					return labels
				})
				recordedInput(field).Label(tr("Push to")).Style(s.MaxWidth(300), s.MinWidth(140), s.Shrink(1))
			case now.project != "":
				pill(trf("Fork: %s", now.project), s.Palette.Accent, branchesIcon)
			}
		})
	})
}

func (a *app) pushRemoteLabel(name string) string {
	remote, ok := a.remoteNamed(name)
	if !ok {
		return name
	}
	if project, _ := a.remoteProject(remote); project != "" {
		return name + " · " + project
	}
	return name
}

// newRequestSummary measures what the request brings, and lists its commits.
func (a *app) newRequestSummary() {
	form := &a.newRequest
	muted := s.TextColor(s.Palette.TextMuted)
	type size struct {
		commits, files, added, removed int
		shown                          bool
	}
	ui.DynamicOn(live(func() size {
		facts := &form.facts
		return size{form.brings(), facts.Files, facts.Added, facts.Removed, facts.Compared && facts.err == "" && facts.Total > 0}
	}), func(now size) {
		if !now.shown {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			list := navButtonBase().Label(contributorCountLabel(now.commits)).Tooltip(tr("Show the commits of the request")).
				Style(s.Gap(5), s.Align(s.Center), s.Padding(2, 6), cornerRadius(5), s.Hover(s.Background(s.Palette.SurfaceHover))).
				OnClick(handler(func() { form.commits = !form.commits }))
			list.Children(func() {
				ui.DynamicOn(live(func() bool { return form.commits }), func(on bool) {
					icon := chevronRightIcon
					if on {
						icon = chevronDownIcon
					}
					ui.Icon(icon).Style(s.FontSize(12), muted)
				})
				ui.Text(contributorCountLabel(now.commits)).Style(s.FontWeight(s.Bold), smallText(1))
			})
			ui.Text(oneOr(now.files, tr("1 file"), trf("%d files", now.files))).Style(muted, smallText(1))
			ui.Text(fmt.Sprintf("+%d", now.added)).Style(s.TextColor(s.Palette.Success), smallText(1))
			ui.Text(fmt.Sprintf("−%d", now.removed)).Style(s.TextColor(s.Palette.Danger), smallText(1))
			ui.Spacer()
			iconTextButton("Compare", "Look at the changes on the Compare page. What you wrote here stays.", compareIcon, false, func() { a.compareNewRequest(compareModeBranch) })
		})
		ui.DynamicOn(live(func() bool { return form.commits }), func(on bool) {
			if on {
				a.newRequestCommits()
			}
		})
	})
}

// requestCommitsShown is the most commits the form lists.
const requestCommitsShown = 100

func (a *app) newRequestCommits() {
	form := &a.newRequest
	muted := s.TextColor(s.Palette.TextMuted)
	commits := form.facts.Commits
	if form.leaveOut && form.facts.Behind == 0 {
		commits = commits[min(form.facts.Ahead, len(commits)):]
	}
	if len(commits) == 0 {
		return
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(170), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border), hostingRadius()).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0)).Children(func() {
			for _, commit := range commits[:min(len(commits), requestCommitsShown)] {
				ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Padding(4, 12)).Children(func() {
					ui.Text(commit.Hash[:min(8, len(commit.Hash))]).Style(s.TextColor(s.Palette.Accent), smallText(1), s.NoShrink(true),
						restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
					ui.Text(commit.Subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).Tooltip(strings.TrimSpace(commit.Subject + "\n\n" + commit.Body))
					ui.Text(commit.Author).Style(muted, smallText(1), s.SingleLine(true), s.NoShrink(true))
				})
			}
			if rest := form.facts.Total - requestCommitsShown; rest > 0 {
				ui.Text(trf("and %d more", rest)).Style(muted, smallText(1), s.Padding(4, 12))
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		navButton(tr("Add to the description")).Tooltip(tr("List these commits at the end of the description")).OnClick(handler(a.addCommitsToDescription))
	})
}

func (a *app) newRequestNote(note requestNote) {
	buttons := func() {
		for _, word := range []string{note.action, note.other} {
			if word != "" {
				var button ui.Element
				if word == "Fork on the web" {
					button = externalLinkButton(navButton, tr(word), "")
				} else {
					button = navButton(tr(word))
				}
				button.Disabled(liveBool(a.newRequestBusy)).OnClick(handler(func() { a.newRequestAction(word) }))
			}
		}
	}
	switch note.kind {
	case noteStops:
		dialogNote(s.Palette.Danger, note.text, buttons)
		return
	case noteWarns:
		dialogNote(s.Palette.Warning, note.text, buttons)
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(0, 4)).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(note.text).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MinWidth(0), s.Shrink(1))
		buttons()
	})
}

func (a *app) newRequestTitleField() {
	form := &a.newRequest
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
		title := textInput(bindFunc(func() string { return form.text.title }, func(v string) { form.text.title = v })).Placeholder(tr("Title"))
		recordedField(title.Element).Label(tr("Title")).Style(s.Grow(1), s.MinWidth(0)).AutoFocus()
		ui.Show(liveBool(func() bool { return len(form.titleIdeas()) > 0 }), func() {
			more := quietButton(5).Label(tr("Suggested titles")).Tooltip(tr("Take the title from a commit or from the branch's name"))
			more.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
				for _, idea := range form.titleIdeas() {
					m.Item(idea).OnClick(handler(func() { form.text.title = idea }))
				}
			}))
			more.Children(func() { ui.Icon(chevronDownIcon).Style(s.FontSize(13)) })
		})
	})
}

// templateField chooses among the project's templates, where it has some.
func templateField(templates func() []requestTemplate, get func() string, choose func(string)) {
	key := func() string {
		names := ""
		for _, template := range templates() {
			names += template.name + "\x00"
		}
		return names
	}
	ui.DynamicOn(live(key), func(now string) {
		if now == "" {
			return
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Template")).Style(s.TextColor(s.Palette.TextMuted))
			none := tr(noTemplate)
			field := selectField(bindFunc(func() string {
				if name := get(); len(templates()) > 0 && name != noTemplate {
					return name
				}
				return none
			}, func(name string) {
				if name == none {
					name = noTemplate
				}
				choose(name)
			}), append(strings.Split(strings.TrimSuffix(now, "\x00"), "\x00"), none))
			recordedInput(field).Label(tr("Template")).Style(s.MaxWidth(320), s.MinWidth(160))
		})
	})
}

func (a *app) newRequestDescription() {
	form := &a.newRequest
	templateField(func() []requestTemplate { return form.server.templates }, func() string {
		if form.template == "" && len(form.server.templates) > 0 {
			return form.server.templates[0].name
		}
		return form.template
	}, a.useRequestTemplate)
	page := func() string { _, _, page := a.newRequestProject(); return page }
	a.writingBox("new-request", &form.text.body, page, 190, tr("Describe the change"), tr("Description"), false, func() *ui.TextAreaElement {
		field := textArea(bind(&form.text.body)).Placeholder(tr("Describe the change using Markdown"))
		field.Label(tr("Description")).Style(s.Width(s.Fill), s.Height(226))
		return field
	})
}

func (a *app) newRequestReviewers() {
	form := &a.newRequest
	ui.Show(liveBool(func() bool { return form.server.read && forge.CanCreate(form.server.Provider) }), func() {
		ui.DynamicOn(live(func() string {
			key := ""
			for _, item := range form.text.reviewers {
				key += item.key + "\x00"
			}
			return key
		}), func(string) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(tr("Reviewers")).Style(s.TextColor(s.Palette.TextMuted))
				for _, item := range form.text.reviewers {
					ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Padding(2, 4, 2, 6), cornerRadius(12), tintedChip(s.Palette.Accent, 0.08, 0.35)).Children(func() {
						ui.Text(item.name).Style(smallText(1), s.SingleLine(true))
						flatIconButton("Remove reviewer", "Remove reviewer", closeIcon, 10, 2, a.newRequestBusy, func() {
							form.text.reviewers = withoutPicks(form.text.reviewers, []pickItem{item})
						})
					})
				}
				iconTextButtonState("Choose reviewers", "Choose who is asked to review it", personIcon, false, a.newRequestBusy, a.chooseNewReviewers)
			})
		})
	})
}

func (a *app) chooseNewReviewers() {
	form := &a.newRequest
	runner, ok := a.session.(forgeCommandSession)
	if !ok || !form.server.read {
		return
	}
	request := reviewersPicker(forge.NewCLIClient(runner), forge.ChangeRequest{Provider: form.server.Provider})
	request.subject, request.chosen = form.text.title, form.text.reviewers
	request.done = func(chosen, _, _ []pickItem) { a.newRequest.text.reviewers = chosen }
	a.openPicker(request)
}
