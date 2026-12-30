package app

import (
	"errors"
	s "github.com/egoist/mygo/style"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) visibleReflog() []int {
	rows := filteredCachedWords(&a.reflogVisibleCache, a.snapshotSeq, len(a.snapshot.Reflog), a.reflogFilter, func(source int) string {
		entry := a.snapshot.Reflog[source]
		return strings.Join([]string{reflogEntrySearchText(entry), entry.ReflogID(), entry.ShortHash,
			entry.AuthorName, entry.AuthorEmail}, "\x00")
	})
	return a.filterReflogRows(rows, a.reflogFilter)
}

func (a *app) selectReflogRow(row int) {
	selectFilteredRow(a.visibleReflog(), row, &a.selectedReflogRow, &a.selectedReflog)
}

func (a *app) syncReflogRow() {
	syncFilteredRow(a.visibleReflog(), &a.selectedReflogRow, &a.selectedReflog)
}

func (a *app) reflogRowMenu(m *ui.Menu, entry repository.Commit, services uiServices) {
	if entry.OperationID() != "" {
		m.Item(tr("Copy operation ID")).OnClick(handler(func() {
			a.notifyCopied(services, "operation ID", entry.ReflogID())
		}))
		a.jjOperationMenu(m, entry)
		return
	}
	m.Item(tr("Copy commit hash")).OnClick(handler(func() {
		a.notifyCopied(services, "commit hash", entry.ReflogID())
	}))
	m.Item(tr("Toggle batch selection")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.toggleCommitForBatch(entry)
	}))
	if a.commitSelecting() && a.commitSelection[entry.Hash] {
		a.commitBatchMenu(m, services)
	}
	m.Separator()
	m.Item(tr("Show in History")).Disabled(!a.sectionVisible(sectionHistory)).OnClick(handler(func() {
		a.showCommitInSection(sectionHistory, entry.ReflogID())
	}))
	m.Item(tr("Show in Graph")).Disabled(!a.sectionVisible(sectionGraph)).OnClick(handler(func() {
		a.showCommitInSection(sectionGraph, entry.ReflogID())
	}))
	m.Separator()
	m.Item(tr("Checkout commit")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCheckoutCommit(entry)
	}))
	m.Item(tr("Create a branch here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openCommitBranchForm(entry)
	}))
	m.Item(tr("Create a tag here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openCommitTagForm(entry)
	}))
	m.Separator()
	m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCommitActionFor(entry, false)
	}))
	m.Item(tr("Revert commit")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmCommitActionFor(entry, true)
	}))
	m.Separator()
	m.Item(tr("Soft reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetSoft)
	}))
	m.Item(tr("Mixed reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetMixed)
	}))
	m.Item(tr("Hard reset here")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmResetCommit(entry, repository.ResetHard)
	}))
}

func (a *app) reflogActionBar(entry repository.Commit) {
	a.toolbarActionButton("Create branch from reflog", "New branch", "Create and check out a branch at this commit",
		branchIcon, func() { a.openCommitBranchForm(entry) })
	a.toolbarActionButton("Checkout reflog commit", "Checkout", "Check out this commit in detached HEAD mode",
		historyIcon, func() { a.confirmCheckoutCommit(entry) })
	a.toolbarActionButton("Mixed reset to reflog commit", "Reset", "Move the current branch here and keep changes unstaged",
		mixedResetIcon, func() { a.confirmResetCommit(entry, repository.ResetMixed) })
	a.commitMoreButton(func(m *ui.Menu) {
		toolbarMenuItem(m, "Copy as Markdown", copyIcon, func() { a.copyCommitMarkdown(entry) })
	})
}

// reflogSearchPage is how many entries one read takes when the whole reflog is
// wanted: pages of the size scrolling reads would start Git too many times.
const reflogSearchPage = 2000

// reflogReadsAll reports whether something on screen speaks for the whole
// reflog and not only the pages loaded so far: a search, a filter, or the
// filter dialog, which counts each operation.
func (a *app) reflogReadsAll() bool {
	return strings.TrimSpace(a.reflogFilter) != "" || a.reflogFilterApplied.active() || a.reflogFilterOpen
}

// reflogSearching reports whether older entries that may match are still to come.
func (a *app) reflogSearching() bool {
	return a.reflogReadsAll() && a.reflogMore && a.reflogError == ""
}

// requestMoreReflog appends Git's next page after the last entry already
// loaded. The token keeps a slow read from crossing a snapshot replacement.
func (a *app) requestMoreReflog() {
	if a.session == nil || a.reflogLoading || !a.reflogMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	a.reflogToken++
	token := a.reflogToken
	a.reflogLoading = true
	a.reflogError = ""
	skip, limit := len(a.snapshot.Reflog), repository.SnapshotCommitLimit
	if a.reflogReadsAll() {
		limit = reflogSearchPage
	}
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	go func() {
		defer a.recoverBackground()
		entries, err := requireReflogSession(session).Reflog(ctx, limit, skip)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.reflogToken {
				return false
			}
			a.reflogLoading = false
			if err != nil {
				a.reflogError = safeError(err)
				return a.workspaceTab == sectionReflog
			}
			a.reflogMore = len(entries) == limit
			a.snapshot.Reflog = append(a.snapshot.Reflog, entries...)
			return a.workspaceTab == sectionReflog
		})
	}()
}

// reflogListFooter reports the next page without replacing the readable list
// or moving its selection. Retry repeats the page that failed.
func (a *app) reflogListFooter() {
	type state struct {
		loading bool
		err     string
	}
	ui.DynamicOn(live(func() state { return state{a.reflogLoading, a.reflogError} }), func(now state) {
		switch {
		case now.loading:
			afterDelay(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Loading older reflog entries"))
					ui.Text(tr("Loading older reflog entries…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			})
		case now.err != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Could not load older reflog entries.")).
						Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(a.requestMoreReflog))
				})
				ui.Text(now.err).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(now.err)
			})
		}
	})
}

func (a *app) reflogView() {
	chosen := func() (repository.Commit, bool) {
		if a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
			return repository.Commit{}, false
		}
		return a.snapshot.Reflog[a.selectedReflog], true
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(a.sideListWidth(), &a.workspacePaneCollapsed[sectionReflog],
			"Expand list pane", a.reflogListPane, func() {
				ui.Show(live(func() bool {
					entry, _ := chosen()
					return entry.OperationID() != ""
				}), func() {
					a.operationDetailCard(chosen)
				}, func() {
					a.commitDetailCard(chosen, "Select a reflog entry", a.reflogActionBar)
				})
			})
	})
}

// reflogItem is one listed record with the identity that survives records being
// prepended.
type reflogItem struct {
	entry repository.Commit
	id    reflogItemIdentity
}

func (a *app) reflogListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		// The operation log's entries are not commits to act on.
		selection := a.commitSelectionAction(2)
		selection.show = func() bool { return !a.jjMode() }
		actions := []headerAction{
			refreshAction(a.repositoryRefresh("Refresh reflog", "Read the reflog again (F5)"), 1),
			selection,
			filterAction("Filter reflog by operation, text, author, hash and time",
				func() bool { return a.reflogFilterApplied.active() }, a.openReflogFilter),
		}
		title := "Reflog"
		if a.jjMode() {
			title = "jj operation log"
		}
		paneHeader(reflogIcon, title, actions, func() {
			paneCollapseButton(&a.workspacePaneCollapsed[sectionReflog], "Collapse list pane")
		})
		a.commitSelectionBar()
		ui.Show(live(func() bool { return len(a.snapshot.Reflog) == 0 }), func() {
			a.emptyList(sectionReflog, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					emptyMark(reflogIcon, "No reflog entries")
				})
			})
		}, func() {
			filterBadgeRow(func() []string {
				if !a.reflogFilterApplied.active() {
					return nil
				}
				return a.reflogFilterApplied.parts()
			}, func() { clearFilterButton("Clear all filters", a.clearReflogFilter) })
			ui.Watch(uiRevision().Get, func(_, _ int) {
				if a.reflogSearching() && !a.reflogLoading {
					a.requestMoreReflog()
					redraw()
				}
				row, source := a.selectedReflogRow, a.selectedReflog
				normalizeFilteredRow(a.visibleReflog(), &a.selectedReflogRow, &a.selectedReflog)
				if row != a.selectedReflogRow || source != a.selectedReflog {
					redraw()
				}
			})
			listSearchFieldTip(&a.sectionSearch[sectionReflog], &a.reflogFilter,
				"Search reflog", "Filter by operation, hash, or author",
				func() string { return a.reflogCountTooltip(len(a.snapshot.Reflog)) },
				func() (int, int) { return len(a.visibleReflog()), len(a.snapshot.Reflog) },
				func() { a.selectReflogRow(0) })
			ui.Show(live(func() bool { return len(a.visibleReflog()) == 0 }), func() {
				// Nothing is known to be missing until the oldest entry is read. The
				// footer says that older ones are loading.
				ui.Show(live(a.reflogSearching), func() {
					ui.Column().Style(s.Grow(1))
				}, func() {
					listSearchEmpty("No reflog entries match this search")
				})
			}, func() {
				a.reflogList.Chosen = a.selectReflogRow
				// Every entry is two lines tall on one unbroken timeline: a long
				// message ends in an ellipsis, and the whole of it shows on hover.
				items := func() []reflogItem {
					rows := a.visibleReflog()
					items := make([]reflogItem, 0, len(rows))
					for _, source := range rows {
						items = append(items, reflogItem{a.snapshot.Reflog[source], reflogRowIdentity(a.snapshot.Reflog, source)})
					}
					return items
				}
				ui.DynamicOn(live(a.commitSubjectsFace), func(commitSubjectsFace) {
					list := a.keyboardList(&a.reflogList, items, func(item reflogItem) reflogItemIdentity { return item.id }, a.reflogListRow)
					list.RowHeight(reflogRowHeight)
					list.Style(s.Grow(1), s.MinHeight(0), s.Gap(0))
				})
			})
			a.reflogListFooter()
		})
		ui.Show(live(a.jjMode), a.jjUndoButtons)
	})
}

const reflogRowHeight = 48

// reflogLineInsets is how far the timeline stays from the top and the bottom of
// a row: half the row where no entry follows on that side.
func reflogLineInsets(index, count int) (top, bottom float32) {
	if index == 0 {
		top = reflogRowHeight / 2
	}
	if index == count-1 {
		bottom = reflogRowHeight / 2
	}
	return top, bottom
}

// reflogNode is an entry's place on the timeline: what kind of operation wrote
// it, by icon and colour, on the chosen row too. The line joins the rows above and
// below, so it starts at the first entry shown and ends at the last.
func (a *app) reflogNode(look reflogEntryLook, row ui.ListRow) {
	const size = 24
	ui.Row().Style(s.Width(size), s.AlignSelf(s.Stretch), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(size/2-1), s.Width(2),
			s.Dynamic(func() s.Attr {
				trackUI()
				top, bottom := reflogLineInsets(row.Index(), len(a.visibleReflog()))
				return s.Of(s.Top(top), s.Bottom(bottom))
			}),
			themed(func(t *ui.Theme) s.Attr {
				if row.Selected() {
					return s.Background(t.AccentText.Alpha(.3))
				}
				return s.Background(t.Border)
			}))
		tone := look.tone
		// The face is opaque, or the line would show through it.
		ui.Row().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), cornerRadius(size/2), themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Background(tintOnRow(t, tone, .18, true)), s.TextColor(tone))
		})).Children(func() {
			ui.Icon(look.icon).Style(s.FontSize(14))
		})
	})
}

func (a *app) reflogListRow(item reflogItem, row ui.ListRow) {
	entry := item.entry
	services := currentServices()
	choose := func() {
		if a.selectedReflogRow != row.Index() {
			a.selectReflogRow(row.Index())
		}
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Height(reflogRowHeight), s.Gap(10), s.Align(s.Center), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(0, 8+scrollbarGutter(t), 0, 8)
	}))
	tintChecked(row, func() bool {
		return entry.OperationID() == "" && a.commitSelecting() && a.commitSelection[entry.Hash]
	})
	look := reflogLookOf(entry)
	element.Children(func() {
		if entry.OperationID() == "" {
			a.commitSelectionCheckbox(entry)
		}
		a.reflogNode(look, row)
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Baseline), s.MinWidth(0)).Children(func() {
				// A commit's entry repeats its subject, which reads here as it
				// does in every other list of commits.
				if look.commit {
					a.taggedSubject(look.detail, row.Selected, smallText(2), nil).Style(s.Grow(1))
				} else {
					ui.Text(look.detail).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1)).Tooltip(entry.Subject)
				}
				if id := entry.OperationID(); id != "" {
					ui.Show(live(func() bool { return a.snapshot.CurrentJJOperation(id) }), func() {
						pillBadge(tr("Current")).Style(s.NoShrink(true)).Tooltip(tr("The repository is at this operation"))
					})
				}
				if entry.UnixTimestamp > 0 && !entry.OperationRoot() {
					ui.Text(live(func() string { return relTime(entry.UnixTimestamp) })).
						Style(commitMetaStyle(row), s.NoShrink(true), s.SingleLine(true)).
						Tooltip(i18n.FullDateTimeLabel(time.Unix(entry.UnixTimestamp, 0), currentLanguage))
				}
			})
			if entry.OperationRoot() {
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline), s.MinWidth(0)).Children(func() {
				// The node beside it already has the operation's colour.
				ui.Text(look.kind).Style(commitMetaStyle(row), s.FontWeight(s.Medium),
					s.SingleLine(true), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
						if row.Selected() {
							return s.TextColor(t.AccentText)
						}
						return s.TextColor(t.TextMuted)
					}))
				ui.Text(entry.ShortHash).Style(commitMetaStyle(row), s.Font(a.settings.BufferFont), s.SingleLine(true), s.MinWidth(0))
			})
		})
	})
	element.OnClick(handler(func() {
		choose()
		a.reflogList.Focus()
		if a.commitSelecting() && entry.OperationID() == "" {
			a.toggleCommitForBatch(entry)
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.reflogRowMenu(m, entry, services)
		redraw()
	}))
}

// reflogCountTooltip explains the reflog's count: how far the list has loaded,
// and how to reach older entries.
func (a *app) reflogCountTooltip(loaded int) string {
	if a.reflogMore {
		return trf("%d reflog entries loaded so far. Scroll down to load more, or use the filter to search by operation, hash or author.", loaded)
	}
	return trf("%d reflog entries shown. This is the whole reflog.", loaded)
}

type operationDetail struct {
	id            repository.OperationID
	generation    uint64
	loading       bool
	text, failure string
	// view reads the operation as parts. It is nil when jj's report could
	// not be taken apart, and the text above is shown as it came.
	view *operationView
}

func (a *app) operationDetailCard(chosen func() (repository.Commit, bool)) {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		entry, ok := chosen()
		if ok && a.requestOperationDetail(entry.OperationID()) {
			redraw()
		}
	})
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		type shown struct {
			operationDetail
			spinner bool
		}
		ui.DynamicOn(live(func() shown {
			entry, _ := chosen()
			detail := a.operationDetail
			if detail.id != entry.OperationID() || detail.generation != a.generation {
				detail = operationDetail{loading: true}
			}
			// The gate follows the read itself, so each new read waits its
			// 250ms again instead of showing at once.
			return shown{detail, a.loadingVisible("operation-detail-pane", detail.loading)}
		}), func(now shown) {
			detail := now.operationDetail
			switch {
			case detail.loading && !now.spinner:
				ui.Column().Style(s.Grow(1))
			case detail.loading:
				loadingPane("Loading the operation", "Loading the operation…")
			case detail.failure != "":
				ui.Text(detail.failure).Style(s.TextColor(s.Palette.Danger)).Selectable()
				navButton(tr("Retry")).OnClick(handler(func() {
					a.operationDetail = operationDetail{}
					a.requestOperationDetail(detail.id)
				}))
			case detail.view != nil:
				a.operationDetailBody(detail.view)
			default:
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Text(detail.text).Selectable()
				})
			}
		})
	})
}

func (a *app) requestOperationDetail(id repository.OperationID) bool {
	generation := a.generation
	if id == "" || (a.operationDetail.id == id && a.operationDetail.generation == generation) {
		return false
	}
	session, ok := a.session.(repository.OperationDetailsSession)
	if !ok {
		return false
	}
	var entry repository.Commit
	if at := slices.IndexFunc(a.snapshot.Reflog, func(c repository.Commit) bool { return c.OperationID() == id }); at >= 0 {
		entry = a.snapshot.Reflog[at]
	}
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	a.operationDetail = operationDetail{id: id, generation: generation, loading: true}
	go func() {
		defer a.recoverBackground()
		// The parts are read first; the plain text is only the fallback, so a
		// huge operation is not read twice.
		var detail string
		var err error
		var changes repository.OperationChanges
		var changesErr error = errNoOperationChanges
		if reader, ok := any(session).(repository.OperationChangesSession); ok {
			changes, changesErr = reader.OperationChanges(ctx, id)
		}
		if changesErr != nil || changes.ID == "" {
			detail, err = session.OperationDetails(ctx, id)
		}
		a.updateChanged(func() bool {
			if a.generation != generation || a.operationDetail.id != id || ctx.Err() != nil {
				return false
			}
			a.operationDetail.loading = false
			if err != nil {
				a.operationDetail.failure = safeError(err)
			} else {
				a.operationDetail.text = detail
				if changesErr == nil && changes.ID != "" {
					a.operationDetail.view = a.startOperationView(entry, changes)
				}
			}
			return a.workspaceTab == sectionReflog
		})
	}()
	return true
}

var errNoOperationChanges = errors.New("the session cannot read an operation as parts")
