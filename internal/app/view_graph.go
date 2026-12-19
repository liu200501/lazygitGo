package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// graphView is the Graph section: every branch's history drawn as lanes,
// newest first, beside the chosen commit's details. A filter narrows the
// lanes to its matches, which is how an older commit is found without
// scrolling the whole graph.
func (a *app) graphView() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		// The Graph opens on the branch checked out like History does, and
		// follows a checkout while it holds that default.
		a.keepCommitFilterDefault(sectionGraph)
		seen := a.graphHeadSeen
		a.selectGraphHead(a.visibleCommits())
		a.followGraphLane()
		if seen != a.graphHeadSeen {
			redraw()
		}
	})
	ui.DynamicOn(live(func() bool { return a.graphDetailCollapsed }), func(folded bool) {
		if folded {
			a.graphListPane()
			return
		}
		a.collapsibleContentPaneSplitPercent(&a.graphListPercent, &a.workspacePaneCollapsed[sectionGraph],
			"Expand list pane", a.graphListPane, a.commitDetailPane)
	})
}

func (a *app) graphListPane() {
	card := islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12)))
	// The lanes take a share of the list, whatever it is dragged to.
	a.graphPaneSize = card.Size()
	card.Children(func() {
		a.graphListHeader()
		a.graphTraceBar()
		a.commitSelectionBar()
		ui.Show(live(func() bool { return len(a.visibleCommits()) > 0 }), func() {
			ui.DynamicOn(live(func() string { return a.graphFilter.err }), func(err string) {
				if err != "" {
					ui.Text(err).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true)).Tooltip(err)
				}
			})
			ui.DynamicOn(live(func() bool { return a.settings.GraphRowsCompact }), func(compact bool) {
				a.commitListElement(func(commit repository.Commit, row ui.ListRow) { a.graphCommitRow(commit, row, compact) })
			})
			a.commitListFooter(sectionGraph)
		}, func() {
			a.commitEmptyView(sectionGraph)
		})
	})
}

// graphListHeader holds the title, what the graph reads and its controls.
func (a *app) graphListHeader() {
	filtered := func() bool { return a.graphFilter.narrows() }
	// The default (the branch or HEAD checked out) is not a filter the user
	// chose, so only another choice, All branches included, counts as one.
	chosen := func() bool { return !a.graphFilter.defaulted }
	userFiltered := func() bool { return chosen() && commitFilterNarrows(a.graphFilter.applied) }
	ui.Column().Style(s.Gap(6)).Children(func() {
		header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8))
		// A narrow list drops its buttons rather than letting the row run past
		// the pane's edge.
		size := header.Size()
		extra := func() float32 { // space for sort and clear-filter buttons
			var width float32
			if !a.jjMode() {
				width += 32
			}
			if userFiltered() {
				width += 32
			}
			return width
		}
		header.Children(func() {
			paneTitle(graphIcon, "Graph")
			type status struct{ filtered, loading, failed, some, room bool }
			ui.DynamicOn(live(func() status {
				return status{filtered(), a.graphFilter.loading, a.graphFilter.err != "", len(a.visibleCommits()) > 0,
					a.headerHasRoom(size, commitHeaderCountWidth+extra())}
			}), func(state status) {
				switch {
				case !state.room:
				case state.filtered && state.loading:
					afterDelay(func() { ui.Spinner().Label(tr("Searching commits")) })
				case state.filtered && !state.failed:
					commitCountBadge(func() (int, bool) { return len(a.visibleCommits()), a.graphFilter.more })
				case !state.filtered && state.some:
					commitCountBadge(func() (int, bool) { return len(a.visibleCommits()), a.commitsMore })
				}
			})
			ui.Spacer().Style(s.Grow(1))
			fits := func() bool { return a.headerHasRoom(size, commitHeaderRefreshWidth+extra()) }
			ui.Show(live(fits), a.commitRefreshButton)
			ui.Show(live(func() bool { return fits() || a.graphTracing() }), a.graphHighlightButton)
			// A narrow list drops the buttons that only tune the view; a mode
			// that is on keeps its way out.
			roomy := func() bool { return a.headerHasRoom(size, commitHeaderRoomyWidth+extra()) }
			ui.Show(live(func() bool { return roomy() || a.commitSelecting() }), a.commitSelectionModeButton)
			ui.Show(live(roomy), a.graphRowStyleButton)
			ui.Show(live(func() bool { return !a.jjMode() }), a.graphOrderButton)
			commitFilterButton("Search and filter the commit graph", func() bool { return chosen() && filtered() },
				func() { a.openCommitFilter(sectionGraph) })
			ui.Show(live(userFiltered), func() {
				clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionGraph) })
			})
			ui.Show(live(func() bool { return roomy() || a.graphMax.on }), func() { a.maximizeGraphButton() })
			// With the details folded away the list is all there is to show.
			ui.Show(live(func() bool { return !a.graphDetailCollapsed }), func() {
				paneCollapseButton(&a.workspacePaneCollapsed[sectionGraph], "Collapse list pane")
			})
		})
		// What the graph reads, and the filter narrowing it, have a line of
		// their own.
		type reading struct {
			all          bool
			ref, summary string
			// traced names the branches of the highlighted commit, so that
			// their tags are made anew when another commit or read changes them.
			traced string
		}
		ui.DynamicOn(live(func() reading {
			var state reading
			ref := a.graphFilter.applied.Branch
			switch {
			case ref == "" && chosen():
				state.all = true
			case ref != "" && !userFiltered():
				state.ref = ref
			}
			if userFiltered() {
				state.summary = commitFilterSummary(a.graphFilter.applied)
			}
			for _, ref := range a.graphTraceBranches() {
				state.traced += ref.Name + "\n"
			}
			return state
		}), func(state reading) {
			if state == (reading{}) {
				return
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				if state.all {
					ui.Badge(tr("All branches")).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
				} else if state.ref != "" {
					// Following the checkout: say which ref the graph is reading.
					ui.Badge(state.ref).Tooltip(tr("The graph follows the branch or HEAD checked out"))
				}
				if state.summary != "" {
					ui.Badge(state.summary)
				}
				if state.traced != "" {
					a.graphBranchTags()
				}
			})
		})
	})
}

// graphOrderButton picks the order of the Git walk independently of which
// branches or filters the Graph is showing.
func (a *app) graphOrderButton() {
	button := navButtonBase().Label(tr("Sort graph")).Tooltip(live(func() string {
		if a.settings.GraphTopological {
			return tr("Topological order")
		}
		return tr("Date order")
	}))
	button.Style(s.Padding(3, 5), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Hover(s.Background(t.SurfaceHover)))
	}))
	button.Children(func() {
		ui.Icon(sortAscendingIcon).Style(s.FontSize(14))
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		m.Item(tr("Date order")).Radio(!a.settings.GraphTopological).
			Tooltip(tr("Show newer commits first, keeping parents below their children")).
			OnClick(handler(func() { a.setGraphTopological(false) }))
		m.Item(tr("Topological order")).Radio(a.settings.GraphTopological).
			Tooltip(tr("Keep commits on the same branch together")).
			OnClick(handler(func() { a.setGraphTopological(true) }))
	})
	keepStopArrows(button)
}

func (a *app) setGraphTopological(on bool) {
	if a.settings.GraphTopological == on {
		return
	}
	a.settings.GraphTopological = on
	a.saveSettings()
	a.reloadGraphOrder()
}

// Reuse the current filter and page depth, keeping the selected commit by hash.
func (a *app) reloadGraphOrder() {
	if a.session == nil || a.jjMode() {
		return
	}
	selected := commitHashAt(a.visibleCommits(), a.selectedCommit)
	if !a.graphFilter.narrows() {
		a.graphFilter.all = true
	}
	a.graphReordered = true
	a.runCommitFilterMode(sectionGraph, selected, false)
}

// graphCommitRow is one commit of the Graph. The lanes are painted on the row
// itself, so they run its full height and meet the rows above and below.
func (a *app) graphCommitRow(commit repository.Commit, row ui.ListRow, compact bool) {
	// The row's lanes follow the whole list, which grows under a kept row.
	type rowLanes struct {
		row   *graphRow
		count int
	}
	empty := graphRow{}
	lanes := ui.NewMemo(live(func() rowLanes {
		commits := a.visibleCommits()
		layout, count := a.graphLayoutFor(commits)
		if index := row.Index(); index >= 0 && index < layout.len() {
			return rowLanes{layout.row(commits, index), count}
		}
		return rowLanes{&empty, count}
	}))
	pad := float32(5)
	if compact {
		pad = 3
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(pad, 6+scrollbarGutter(t), pad, 6)
	}))
	element.OnScroll(safeEventBool(func(ev ui.ScrollEvent) bool { return a.panGraph(ev, lanes.Peek().count) }))
	ui.Watch(live(func() float32 { return a.graphPan }), func(_, _ float32) { element.Repaint() })
	hovered := false
	element.OnHover(safeEvent(func(in bool) {
		hovered = in
		element.Repaint()
	}))
	traced := func() *graphTraced {
		commits := a.visibleCommits()
		layout, _ := a.graphLayoutFor(commits)
		return a.graphTraceFor(commits, layout)
	}
	element.Draw(func(p *ui.Painter, r ui.Rect) {
		graph := lanes.Peek()
		drawGraphRow(p, r, *graph.row, graph.count, ui.Untrack(row.Selected), hovered, p.Theme(), traced(), a.graphWindowNow(graph.count))
	})
	ui.Watch(live(func() graphTraceCache { traced(); return a.graphTrace.cache }), func(_, _ graphTraceCache) { element.Repaint() })
	ui.Watch(live(a.graphTraceHash), func(_, _ string) { element.Repaint() })
	// The text of a commit that is not followed fades with its dot. The lanes
	// are painted on the row itself, so the row as a whole cannot.
	faded := restyled(func(*ui.Theme) s.Attr {
		if traced().commit(commit.Hash) {
			return s.Opacity(1)
		}
		return s.Opacity(graphTraceDim)
	})
	ui.Watch(lanes.Get, func(_, _ rowLanes) { element.Repaint() })
	ui.Watch(row.Selected, func(_, _ bool) { element.Repaint() })
	secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	element.Children(func() {
		// A box as wide as this row's own lanes: sizing it from the busiest row
		// would leave a single-lane commit's text marooned far right.
		ui.Box().Style(s.NoShrink(true), s.Width(func() s.Length {
			graph := lanes.Get()
			trackUI()
			return s.Px(graphRowInset(graph.row.width, graph.count, a.graphWindowNow(graph.count)))
		}))
		a.commitSelectionCheckbox(commit)
		follow := func() {
			a.commitList.chooseRow(row.Index())
			a.toggleGraphTrace(commit.Hash)
		}
		if compact {
			// One line: labels and subject, then who and when, at the right.
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), faded).Children(func() {
				a.commitRefBadgesFollowing(commit, row.Selected, follow)
				ui.Text(commitSubject(commit)).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(commitSubject(commit))
				ui.Text(commit.AuthorName).Style(secondary, s.SingleLine(true), s.Width(130), s.NoShrink(true))
			})
			return
		}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), faded).Children(func() {
			a.authorAvatar(commit, 18)
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					a.commitRefBadgesFollowing(commit, row.Selected, follow)
					ui.Text(commitSubject(commit)).Style(s.SingleLine(true), s.MinWidth(0))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(commit.ShortHash).Style(secondary)
					ui.Text(commit.AuthorName).Style(secondary, s.SingleLine(true))
					if relTime(commit.UnixTimestamp) != "" {
						ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).Style(secondary, s.SingleLine(true))
					}
				})
			})
			a.commitDiffStatBlocks(commit, row.Selected)
		})
	})
	// A click on the dot follows the commit; anywhere else only chooses it.
	onDot := false
	element.OnPointer(safeEvent(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			graph := lanes.Peek()
			onDot = graphDotHit(ev.X, ev.Y, element.Bounds().H, *graph.row, graph.count, a.graphWindowNow(graph.count))
		}
	}))
	a.commitRowClick(element, commit, row, func() {
		if !onDot {
			return
		}
		// A dot held at the edge takes the column to its lane first.
		graph := lanes.Peek()
		window := a.graphWindowNow(graph.count)
		if _, beyond := graphDotX(graph.row.pos, graph.count, window); beyond {
			a.graphPan = window.revealing(graph.row.pos, graph.count).pan
			redraw()
			return
		}
		a.toggleGraphTrace(commit.Hash)
	}, func(m *ui.Menu, services uiServices) {
		a.commitRowMenu(m, commit, services)
	})
}

// graphHighlightButton makes the highlight follow the chosen commit, and
// takes any highlight off again.
func (a *app) graphHighlightButton() {
	on := liveBool(a.graphTracing)
	button := navButton("").Label(tr("Highlight this branch")).Checked(on)
	button.Tooltip(live(func() string {
		if a.graphTracing() {
			return tr("Stop highlighting (Esc)")
		}
		return tr("Highlight the branch of the chosen commit")
	}))
	button.Style(s.Padding(3, 5), restyled(func(t *ui.Theme) s.Attr {
		if a.graphTracing() {
			return s.Of(s.Background(t.Accent), s.BorderWidth(1), s.BorderColor(t.Accent),
				s.TextColor(t.AccentText), s.Hover(s.Background(t.AccentHover)))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(func() {
		if a.graphTracing() {
			a.clearGraphTrace()
			return
		}
		a.graphTrace.follow = true
	}))
	button.Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(13))
	})
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton() {
	compact := func() bool { return a.settings.GraphRowsCompact }
	button := navButton("").Label(tr("Compact rows")).Checked(liveBool(compact))
	button.Tooltip(live(func() string {
		if compact() {
			return tr("Show compact one-line rows")
		}
		return tr("Show roomy rows with avatars and details")
	}))
	button.Style(s.Padding(3, 5), restyled(func(t *ui.Theme) s.Attr {
		if compact() {
			return s.Of(s.Background(t.Accent), s.BorderWidth(1), s.BorderColor(t.Accent),
				s.TextColor(t.AccentText), s.Hover(s.Background(t.AccentHover)))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(a.toggleGraphRows))
	button.Children(func() {
		ui.Icon(diffUnifiedIcon).Style(s.FontSize(13))
	})
}

// selectGraphHead chooses the commit HEAD is on and scrolls to it, once for each
// HEAD, so a checkout shows where it landed even in a graph of every branch.
// Until the commit is among those read, nothing is marked as done.
func (a *app) selectGraphHead(commits []repository.Commit) {
	head := a.snapshot.HeadHash
	if head == "" || head == a.graphHeadSeen || a.graphFilter.loading {
		return
	}
	for index, commit := range commits {
		if commit.Hash == head {
			a.graphHeadSeen = head
			a.selectedCommit = index
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}
}
