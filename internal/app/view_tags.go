package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type visibleTagRow struct {
	source int
	tag    repository.Tag
}

// visibleTags searches both the tag name and its annotation. Each visible
// row keeps its source index so actions still address snapshot.Tags.
func (a *app) visibleTags() []visibleTagRow {
	query := strings.ToLower(strings.TrimSpace(a.tagFilter))
	rows := make([]visibleTagRow, 0, len(a.snapshot.Tags))
	for i, tag := range a.snapshot.Tags {
		if (query == "" || strings.Contains(strings.ToLower(tag.Name), query) ||
			strings.Contains(strings.ToLower(tag.Message), query)) &&
			(!a.tagFilterState.applied.active() || tagPasses(tag, a.tagFilterState.applied)) {
			rows = append(rows, visibleTagRow{source: i, tag: tag})
		}
	}
	return rows
}

func (a *app) tagAt(row int) (repository.Tag, bool) {
	rows := a.visibleTags()
	if row < 0 || row >= len(rows) {
		return repository.Tag{}, false
	}
	return rows[row].tag, true
}

func (a *app) selectTagRow(row int) {
	previous := a.selectedTag
	a.selectedTagRow = row
	a.selectedTag = -1
	rows := a.visibleTags()
	if row >= 0 && row < len(rows) {
		a.selectedTag = rows[row].source
	}
	if a.selectedTag != previous {
		a.resetTagDetails()
	}
}

func (a *app) syncTagRow() {
	rows := a.visibleTags()
	for row, tag := range rows {
		if tag.source == a.selectedTag {
			a.selectedTagRow = row
			return
		}
	}
	a.selectTagRow(0)
}

func (a *app) beginCreateTag() {
	name := strings.TrimSpace(a.tagName)
	ref := strings.TrimSpace(a.tagRef)
	message := strings.TrimSpace(a.tagMessage)
	annotated := a.tagAnnotated
	// The form is the decision, and a tag is removed with one click, so it is
	// created without a second dialog.
	a.beginRepositoryActionMessage(trf("Tagged %s as %s", ref, name), "",
		func(ctx context.Context, session repository.Session) error {
			return session.CreateTag(ctx, name, ref, message, annotated)
		}, func() {
			a.wantTag = name
			a.chooseWantedTag()
			a.syncTagRow()
			a.tagName = ""
			a.tagRef = ""
			a.tagMessage = ""
			a.tagAnnotated = false
			a.showTagForm = false
		})
}

func (a *app) beginPushTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	a.confirmPushTag(a.snapshot.Tags[a.selectedTag].Name, strings.TrimSpace(a.tagRemote))
}

func (a *app) confirmPushTag(name, remote string) {
	a.confirmAttention("Push tag", name+" → "+remote, "This publishes a tag to the selected remote. Other users may rely on this published reference.", func() {
		a.beginRepositoryActionMessage(trf("Pushed tag %s to %s", name, remote), "",
			func(ctx context.Context, session repository.Session) error {
				return session.PushTag(ctx, remote, name)
			}, func() {
				a.showTagPushForm = false
			})
	})
}

func (a *app) confirmDeleteSelectedTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	a.confirmDeleteTag(a.snapshot.Tags[a.selectedTag])
}

func (a *app) confirmDeleteTag(tag repository.Tag) {
	if a.actionBusy || a.session == nil || !a.canFetchAndTag() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Tag",
		message:      trf("Delete local tag %s?", tag.Name),
		detail:       "A tag already published to a remote is not removed from that remote.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted tag %s", tag.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeleteTag(ctx, tag.Name)
				}, nil)
		},
	})
}

// tagRowMenu is the right-click menu for a tag row.
func (a *app) tagRowMenu(m *ui.Menu, at int, services uiServices) {
	rows := a.visibleTags()
	if at < 0 || at >= len(rows) {
		return
	}
	item := rows[at]
	tag := item.tag
	detailsDisabled := a.actionBusy || a.session == nil
	m.Item(tr("Compare with current branch")).Disabled(detailsDisabled).OnClick(handler(func() {
		a.openTagAction(tag, tagActionCompare)
	}))
	if !a.jjMode() {
		mergeReason := ""
		if detail, ready := a.selectedTagDetail(tag); ready {
			mergeReason = a.tagMergeBlockedReason(detail)
		} else if a.snapshot.Branch == "" {
			mergeReason = tr("HEAD is detached. Check out a branch first.")
		} else if a.snapshot.Operation != "" {
			mergeReason = trf("Finish or abort the %s operation first.", a.snapshot.Operation)
		}
		mergeItem := m.Item(tr("Merge into current branch")).Disabled(detailsDisabled || !a.canMutateGitWorkspace() || mergeReason != "")
		if mergeReason != "" {
			mergeItem.Tooltip(mergeReason)
		}
		mergeItem.OnClick(handler(func() {
			a.openTagAction(tag, tagActionMerge)
		}))
	}
	if !a.jjMode() {
		m.Item(tr("Create branch from tag")).Disabled(detailsDisabled || !a.canMutateGitWorkspace()).OnClick(handler(func() {
			a.openTagAction(tag, tagActionCreateBranch)
		}))
		m.Item(tr("Checkout tag")).Disabled(detailsDisabled || !a.canMutateGitWorkspace()).OnClick(handler(func() {
			a.openTagAction(tag, tagActionCheckout)
		}))
	}
	m.Item(tr("Show target in Graph")).Disabled(detailsDisabled || !a.sectionVisible(sectionGraph)).OnClick(handler(func() {
		a.openTagAction(tag, tagActionShowInGraph)
	}))
	m.Separator()
	m.Item(tr("Push tag")).Shortcut(a.menuKey("Tags", ui.Shift, ui.KeyP)).Disabled(a.actionBusy || !a.canFetchAndTag() || len(a.snapshot.Remotes) == 0).OnClick(handler(func() {
		a.selectedTag, a.selectedTagRow = item.source, at
		if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
			a.tagRemote = a.snapshot.Remotes[0].Name
		}
		a.showTagPushForm = true
	}))
	m.Separator()
	m.Item(tr("Toggle batch selection")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.toggleTagForBatch(tag.Name)
	}))
	m.Item(tr("Copy tag name")).OnClick(handler(func() {
		a.notifyCopied(services, "tag name", tag.Name)
	}))
	m.Separator()
	m.Item(tr("Delete tag")).Shortcut(a.menuKey("Tags", 0, ui.KeyD)).Disabled(a.actionBusy || !a.canFetchAndTag()).OnClick(handler(func() {
		a.selectedTag, a.selectedTagRow = item.source, at
		a.confirmDeleteTag(tag)
	}))
	m.Item(tr("Delete remote tag")).Disabled(a.actionBusy || !a.canFetchAndTag() || len(a.snapshot.Remotes) == 0).OnClick(handler(func() {
		a.openDeleteRemoteTag(tag)
	}))
}

func (a *app) tagFormModal() {
	a.repositoryFormModal(&a.showTagForm, 560, "Create Tag", "Name a fixed point in repository history.", tagsIcon, func() {
		invalid := func() bool {
			return strings.TrimSpace(a.tagName) == "" || refNameProblem(a.tagName) != "" ||
				(a.tagAnnotated && strings.TrimSpace(a.tagMessage) == "")
		}
		// Enter in any field creates the tag, as the button does.
		submit := handler(func() {
			if !a.actionBusy && !invalid() {
				a.beginCreateTag()
			}
		})
		field := func(value *string, label, placeholder string) ui.Element {
			input := textInput(bind(value)).Placeholder(tr(placeholder))
			input.OnSubmit(safeEvent0(submit))
			return recordedField(input.Element).Label(tr(label))
		}
		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			field(&a.tagName, "Tag name", "v1.0.0").Style(s.Grow(1)).AutoFocus()
			field(&a.tagRef, "Target ref", "HEAD").Style(s.Width(180))
		})
		fieldProblem(func() string { return refNameProblem(a.tagName) })
		recordedInput(ui.Checkbox(bind(&a.tagAnnotated), tr("Annotated tag")))
		ui.Show(live(func() bool { return a.tagAnnotated }), func() {
			field(&a.tagMessage, "Tag message", "Describe this release")
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(4)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
				OnClick(handler(func() { a.showTagForm = false }))
			navPrimaryButton(tr("Create")).Label(tr("Create tag")).Disabled(liveBool(func() bool { return a.actionBusy || invalid() })).
				OnClick(safeEvent0(submit))
		})
	})
}

func (a *app) tagsView() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(a.sideListWidth(), &a.workspacePaneCollapsed[sectionTags],
			"Expand list pane", a.tagListPane, a.tagDetailPane)
	})
}

func (a *app) tagListPane() {
	busy := func() bool { return a.actionBusy || !a.canFetchAndTag() }
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		paneHeader(tagsIcon, "Repository tags", []headerAction{
			refreshAction(a.repositoryRefresh("Refresh tags", "Read the tags again (F5)"), 2),
			buttonAction("Create tag", "Tag a commit", plusIcon, 14, 3, 1, busy, a.openTagForm),
			buttonAction("Fetch tags", "Fetch every tag the remotes have (git fetch --tags)", fetchIcon, 14, 3, 3,
				func() bool { return a.actionBusy || !a.canFetchAndTag() || len(a.snapshot.Remotes) == 0 }, a.beginFetchTags),
			selectionAction("Select multiple tags", 4, func() bool { return a.tagSelectionMode },
				func() bool { return a.actionBusy }, a.tagSelectionModeButton, a.toggleTagSelectionMode),
			a.listFilterAction(&a.tagFilterState, a.tagFilterSpec()),
		}, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionTags], "Collapse list pane") })
		a.listFilterChip(&a.tagFilterState, a.tagFilterSpec())
		a.tagSelectionBar()
		ui.Show(live(func() bool { return len(a.snapshot.Tags) == 0 }), func() {
			a.emptyList(sectionTags, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					emptyMark(tagsIcon, "No tags")
				})
			})
		}, func() {
			listSearchField(&a.sectionSearch[sectionTags], &a.tagFilter, "Search repository tags", "Filter by tag name or message",
				func() (int, int) { return len(a.visibleTags()), len(a.snapshot.Tags) }, func() {
					a.selectTagRow(0)
					a.showTagPushForm = false
				})
			ui.Watch(uiRevision().Get, func(_, _ int) {
				if len(a.visibleTags()) > 0 && a.selectedTagRow < 0 {
					a.selectTagRow(0)
					redraw()
				}
			})
			ui.Show(live(func() bool { return len(a.visibleTags()) == 0 }), func() {
				listSearchEmpty("No repository tags match this search")
			}, func() {
				a.tagList.Chosen = func(row int) {
					a.selectTagRow(row)
					a.showTagPushForm = false
				}
				shown := func() []repository.Tag {
					rows := a.visibleTags()
					tags := make([]repository.Tag, len(rows))
					for i, row := range rows {
						tags[i] = row.tag
					}
					return tags
				}
				list := a.keyboardList(&a.tagList, shown, func(tag repository.Tag) repository.Tag { return tag }, a.tagListRow)
				list.Style(s.Grow(1), s.MinHeight(0), restyled(func(*ui.Theme) s.Attr {
					if !a.tagSelectionMode {
						return s.Of()
					}
					return s.Of(s.Gap(batchRowGap))
				}))
			})
		})
	})
}

func (a *app) tagListRow(tag repository.Tag, row ui.ListRow) {
	services := currentServices()
	choose := func() {
		if a.selectedTagRow != row.Index() {
			a.selectTagRow(row.Index())
		}
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(7, 8+scrollbarGutter(t), 7, 8)
	}))
	tintChecked(row, func() bool { return a.tagSelectionMode && a.tagSelection[tag.Name] })
	element.Children(func() {
		a.tagSelectionCheckbox(tag.Name)
		ui.Icon(tagsIcon).Style(s.FontSize(14), themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) }))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			// One line each, like every other list's rows: a long message cut
			// short (its whole text on hover) keeps the rows one height.
			ui.Text(tag.Name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(tag.Name)
			if tag.Message != "" {
				ui.Text(tag.Message).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
					themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })).Tooltip(tag.Message)
			}
		})
	})
	element.OnClick(handler(func() {
		choose()
		a.tagList.Focus()
		if a.tagSelectionMode {
			a.toggleTagForBatch(tag.Name)
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.tagRowMenu(m, row.Index(), services)
		redraw()
	}))
}

func (a *app) tagDetailPane() {
	empty := func() {
		a.emptyRegion("empty-tag", tr("Select a tag"), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).
			Children(func() {
				emptyMark(tagsIcon, "Select a tag")
			})
	}
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() repository.Tag {
			if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
				return repository.Tag{}
			}
			return a.snapshot.Tags[a.selectedTag]
		}), func(tag repository.Tag) {
			if tag.Name == "" {
				empty()
				return
			}
			a.tagDetail(tag, empty)
		})
	})
}

// tagDetail is the chosen tag: what can be done with it, and its target.
func (a *app) tagDetail(tag repository.Tag, empty func()) {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		before := a.tagDetails.key
		a.requestTagDetails(tag)
		if a.tagDetails.key != before {
			redraw()
		}
	})
	busy := func() bool { return a.actionBusy || !a.canFetchAndTag() }
	detail := func() (repository.TagDetails, bool) { return a.selectedTagDetail(tag) }
	run := func(action tagAction) func() {
		return func() {
			if d, ready := detail(); ready {
				a.runTagAction(tag, d, action)
			}
		}
	}
	notReady := func() bool { _, ready := detail(); return a.actionBusy || !ready }
	mergeReason := func() string {
		if d, ready := detail(); ready {
			return a.tagMergeBlockedReason(d)
		}
		return ""
	}
	noRemote := func() bool { return a.actionBusy || !a.canFetchAndTag() || len(a.snapshot.Remotes) == 0 }
	defaultRemote := func() {
		if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
			a.tagRemote = a.snapshot.Remotes[0].Name
		}
	}
	ui.Text(tag.Name).Style(s.FontSize(18), s.FontWeight(s.Bold))
	if tag.Message != "" {
		ui.Text(tag.Message).Style(s.TextColor(s.Palette.TextMuted))
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		iconTextButtonState("Compare", "Compare this tag with the current branch", compareIcon, false, func() bool {
			d, ready := detail()
			return a.actionBusy || !ready || d.HeadHash == ""
		}, run(tagActionCompare))
		if !a.jjMode() {
			iconTextButtonState("Merge tag", "Merge this tag into the current branch", mergeIcon, true, func() bool {
				_, ready := detail()
				return !a.canMutateGitWorkspace() || a.actionBusy || !ready || mergeReason() != ""
			}, run(tagActionMerge)).Tooltip(live(func() string {
				if reason := mergeReason(); reason != "" {
					return reason
				}
				return tr("Merge this tag into the current branch")
			}))
			iconTextButtonState("Create branch", "Create and check out a branch at this tag", branchIcon, false, func() bool { return !a.canMutateGitWorkspace() || notReady() },
				run(tagActionCreateBranch))
		}
		iconButton("Show target in Graph", "Show this tag's target commit in Graph", graphIcon, func() bool {
			return notReady() || !a.sectionVisible(sectionGraph)
		}, run(tagActionShowInGraph))
		toolbarSeparator()
		ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap)).Children(func() {
			syncIconButton("Push tag", "Push tag", pushIcon, noRemote, func() {
				a.showTagPushForm = true
				defaultRemote()
			})
			iconButton("Delete tag", "Delete tag", trashIcon, busy, a.confirmDeleteSelectedTag)
			iconButton("Delete remote tag", "Delete remote tag", deleteRemoteTagIcon, noRemote, func() { a.openDeleteRemoteTag(tag) })
			syncIconButton("Push all tags", "Push all tags", pushAllTagsIcon, noRemote, a.beginPushAllTags)
		})
	})
	remoteForm := func(shown *bool, cancel, confirm, name string, run func()) {
		ui.Show(live(func() bool { return *shown }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				input := textInput(bind(&a.tagRemote))
				input.AutoFocus()
				input.OnSubmit(handler(func() {
					if !a.actionBusy && strings.TrimSpace(a.tagRemote) != "" {
						run()
					}
				}))
				recordedField(input.Element).Label(tr("Remote name")).Style(s.Grow(1))
				navButton(tr(cancel)).Disabled(liveBool(busy)).OnClick(handler(func() { *shown = false }))
				// The button says the short verb; assistive technology and the
				// tests name it for what it does to the selected tag.
				confirmOrDanger(tr(confirm), strings.HasPrefix(confirm, "Delete")).Label(tr(name)).Disabled(liveBool(func() bool {
					return a.actionBusy || strings.TrimSpace(a.tagRemote) == ""
				})).OnClick(handler(run))
			})
		})
	}
	remoteForm(&a.showTagPushForm, "Cancel push", "Push", "Push selected tag", a.beginPushTag)
	remoteForm(&a.showTagRemoteDeleteForm, "Cancel delete", "Delete remote tag", "Delete remote tag", a.confirmDeleteRemoteTag)
	type state struct {
		loading, ready bool
		err, hash      string
	}
	ui.DynamicOn(live(func() state {
		d, ready := detail()
		return state{a.tagDetails.loading && a.tagDetails.detail.Name == "", ready, a.tagDetails.err, d.Commit.Hash}
	}), func(now state) {
		switch {
		case now.loading:
			loadingPane("Loading tag details", "Reading this tag's target and its relationship to HEAD…")
		case now.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
				ui.Text(tr("Could not load tag details")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				ui.Text(now.err).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				navButton(tr("Retry")).OnClick(handler(func() { a.tagDetails.key = "" }))
			})
		case !now.ready:
			empty()
		default:
			d := ui.Untrack(func() repository.TagDetails { current, _ := detail(); return current })
			a.tagMetadata(d)
			// What a tag means for the checked-out branch is a Git question.
			if !a.jjMode() {
				a.tagRelationCard(d)
			}
			ui.Divider().Style(s.Width(s.Fill))
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(commitIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Target commit")).Style(s.FontWeight(s.Bold))
			})
			a.commitDetailBody(func() (repository.Commit, bool) {
				current, ready := detail()
				return current.Commit, ready
			}, "This tag does not point to a commit.", nil, a.historyCommitDetailViewState())
		}
	})
}

// beginFetchTags downloads the tags the remotes have. It only adds tags, so it
// runs at once, as Fetch does.
func (a *app) beginFetchTags() {
	if a.actionBusy || a.session == nil || !a.canFetchAndTag() {
		return
	}
	if _, ok := a.session.(repository.TagFetchSession); !ok {
		return
	}
	a.beginRepositoryActionMessage(tr("Fetched all tags"), "",
		func(ctx context.Context, session repository.Session) error {
			return session.(repository.TagFetchSession).FetchTags(ctx)
		}, nil)
}

// beginPushAllTags publishes every local tag to the current branch's push
// remote. The confirmation spells out that the set is broader than the
// selected tag, because this is the bulk action.
func (a *app) beginPushAllTags() {
	a.confirmAttention("Push All Tags", a.snapshot.Branch,
		"This publishes every local tag to the remote. Tags are immutable references other users may already depend on.", func() {
			a.beginRepositoryActionMessage(tr("Pushed all tags"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).PushAllTags(ctx)
				}, nil)
		})
}

// openDeleteRemoteTag shows the same remote field the push form uses, but for
// deleting the advertised remote reference only.
func (a *app) openDeleteRemoteTag(tag repository.Tag) {
	a.selectedTag = selectedTagIndex(a.snapshot.Tags, tag.Name)
	a.syncTagRow()
	if a.tagRemote == "" && len(a.snapshot.Remotes) > 0 {
		a.tagRemote = a.snapshot.Remotes[0].Name
	}
	a.showTagRemoteDeleteForm = true
}

func (a *app) confirmDeleteRemoteTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) {
		return
	}
	tag := a.snapshot.Tags[a.selectedTag]
	remote := strings.TrimSpace(a.tagRemote)
	if remote == "" || a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Tag",
		message:      trf("Delete tag %s from %s?", tag.Name, remote),
		detail:       tr("The tag is deleted only on the remote. Your local tag remains."),
		confirmLabel: "Delete remote tag",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted tag %s from %s", tag.Name, remote), "",
				func(ctx context.Context, session repository.Session) error {
					return session.DeleteRemoteTag(ctx, remote, tag.Name)
				}, func() {
					a.showTagRemoteDeleteForm = false
				})
		},
	})
}

// chooseWantedTag chooses the tag just created once the list has it.
func (a *app) chooseWantedTag() {
	if a.wantTag == "" {
		return
	}
	for i, tag := range a.snapshot.Tags {
		if tag.Name == a.wantTag {
			a.selectedTag, a.wantTag = i, ""
			return
		}
	}
}
