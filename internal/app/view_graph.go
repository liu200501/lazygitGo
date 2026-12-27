package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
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
		a.readStaleCommits(sectionGraph)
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
		a.collapsibleContentPaneSplit(a.graphListWidth(), &a.workspacePaneCollapsed[sectionGraph],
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
			a.commitWindowBar(sectionGraph)
			ui.DynamicOn(live(a.graphRowsFace), func(face commitRowsFace) {
				a.commitListElement(func(commit repository.Commit, row ui.ListRow) { a.graphCommitRow(commit, row, face.compact) })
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
		header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(4))
		size := header.Size()
		header.Children(func() {
			// The mode switch leads both headers, so it stays under the pointer
			// while the buttons after the title come and go.
			a.commitModeButton(func() bool {
				width := size.Get().Width
				return width > 0 && width < graphHeaderNameWidth
			})
			type status struct{ filtered, loading, failed, some, room bool }
			ui.DynamicOn(live(func() status {
				return status{filtered(), a.graphFilter.loading, a.graphFilter.err != "", len(a.visibleCommits()) > 0,
					headerHasRoomForCount(size)}
			}), func(state status) {
				switch {
				case !state.room:
				case state.filtered && state.loading:
					afterDelay(func() { ui.Spinner().Label(tr("Searching commits")) })
				case state.filtered && !state.failed:
					commitCountBadge(func() (int, bool) { return a.graphFilter.base + len(a.visibleCommits()), a.graphFilter.more })
				case !state.filtered && state.some:
					commitCountBadge(func() (int, bool) { return len(a.visibleCommits()), a.commitsMore })
				}
			})
			trace := func() {
				if a.graphTracing() {
					a.clearGraphTrace()
					return
				}
				a.graphTrace.follow = true
			}
			maximize := headerAction{
				rank: 3, keep: func() bool { return a.graphMax.on }, button: a.maximizeGraphButton,
				menu: menuToggle("Maximize graph", a.toggleMaximizeGraph),
				on:   func() bool { return a.graphMax.on },
				icon: fullscreenIcon,
			}
			topological := func() bool { return a.settings.GraphTopological }
			headerActions([]headerAction{
				refreshAction(a.repositoryRefresh("Refresh commits", "Reload the commit list"), 1),
				{rank: 2, keep: a.graphTracing, button: a.graphHighlightButton,
					menu: menuToggle("Highlight this branch", trace), icon: branchIcon, on: a.graphTracing},
				a.commitSelectionAction(4),
				rowStyleAction(6, func() bool { return a.settings.GraphRowsCompact }, a.toggleGraphRows),
				{rank: 5, show: func() bool { return !a.jjMode() }, button: a.graphOrderButton, menu: func(m *ui.Menu) *ui.MenuItem {
					return m.Submenu(tr("Sort graph"), orderMenu(topological, a.setGraphTopological))
				}, icon: sortAscendingIcon},
				filterAction("Search and filter the commit graph", func() bool { return chosen() && filtered() },
					func() { a.openCommitFilter(sectionGraph) }),
				maximize,
			}, nil, func() {
				// With the details folded away the list is all there is to show.
				ui.Show(live(func() bool { return !a.graphDetailCollapsed }), func() {
					paneCollapseButton(&a.workspacePaneCollapsed[sectionGraph], "Collapse list pane")
				})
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
				state.summary = joinFilterBadges(commitFilterParts(a.graphFilter.applied))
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
					pillBadge(tr("All branches")).Style(onBackground(), s.TextColor(s.Palette.AccentText))
				} else if state.ref != "" {
					// Following the checkout: say which ref the graph is reading.
					pillBadge(state.ref).Tooltip(tr("The graph follows the branch or HEAD checked out"))
				}
				if state.traced != "" {
					a.graphBranchTags()
				}
			})
			// The filter's own badges have a line of their own.
			filterBadgesOf(state.summary, func() {
				clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionGraph) })
			})
		})
	})
}

// graphOrderButton picks the order of the Git walk independently of which
// branches or filters the Graph is showing.
func (a *app) graphOrderButton() {
	orderButton(func() bool { return a.settings.GraphTopological }, a.setGraphTopological)
}

// orderButton chooses between date order and topological order.
func orderButton(topological func() bool, set func(bool)) {
	button := navButtonBase().Label(tr("Sort graph")).Tooltip(live(func() string {
		if topological() {
			return tr("Topological order")
		}
		return tr("Date order")
	}))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Hover(s.Background(t.SurfaceHover)))
	}))
	button.Children(func() {
		ui.Icon(sortAscendingIcon).Style(s.FontSize(14))
	})
	button.PopoverMenuButton(safeEvent(orderMenu(topological, set)))
	keepStopArrows(button)
}

func orderMenu(topological func() bool, set func(bool)) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.Item(tr("Date order")).Radio(!topological()).
			Tooltip(tr("Show newer commits first, keeping parents below their children")).
			OnClick(handler(func() { set(false) }))
		m.Item(tr("Topological order")).Radio(topological()).
			Tooltip(tr("Keep commits on the same branch together")).
			OnClick(handler(func() { set(true) }))
	}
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
	pad := float32(6)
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
	// The whole row drags its branch, and takes another one dropped on it.
	// The words on this row: of its own drop as it is dragged, or of a label
	// dropped on it, which leaves it in sight.
	carrying := ui.NewSignal("")
	element.DragFrom(func() any {
		if !a.graphDragAllowed() {
			return nil
		}
		ref, _ := a.graphBranchOf(commit)
		return graphBranchDrag{ref: ref, commit: commit.Hash, hint: carrying}
	}).OnDragging(safeEvent(func(bool) { carrying.Set("") }))
	dragCard(element, row.Selected)
	dropping := ui.NewSignal("")
	element.OnDragOver(safeEvent2(func(dragged graphBranchDrag, over bool) {
		hint := ""
		if over {
			hint = a.graphDropHint(dragged, commit)
		}
		if own := dragged.hint; own != nil {
			// Leaving a row must not take away what the next one said.
			if hint != "" || own.Peek() == dropping.Peek() {
				own.Set(hint)
			}
		} else {
			carrying.Set(hint)
		}
		dropping.Set(hint)
		element.Repaint()
	}))
	element.OnDrop(safeEvent2(func(dragged graphBranchDrag, _ ui.Point) {
		dropping.Set("")
		carrying.Set("")
		element.Repaint()
		a.dropGraphBranch(dragged, commit)
		redraw()
	}))
	traced := func() *graphTraced {
		commits := a.visibleCommits()
		layout, _ := a.graphLayoutFor(commits)
		return a.graphTraceFor(commits, layout)
	}
	checked := func() bool { return a.commitSelecting() && a.commitSelection[commit.Hash] }
	element.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		graph := lanes.Peek()
		a.drawGraphRow(p, r, *graph.row, graph.count, ui.Untrack(row.Selected), hovered, checked(), p.Theme(), traced(), a.graphWindowNow(graph.count))
		if dropping.Peek() != "" {
			p.Fill(r, p.Theme().Accent.Alpha(0.28), 6)
		}
	}))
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
	secondary := commitMetaStyle(row)
	element.Children(func() {
		ui.DynamicOn(carrying.Get, func(hint string) {
			if hint == "" {
				return
			}
			ui.Row().Style(s.Position(s.Absolute), s.Right(16), s.Top(0), s.Bottom(0), s.Align(s.Center), s.ZIndex(1)).Children(func() {
				ui.Text(hint).Style(s.Padding(3, 10), cornerRadius(6), s.SingleLine(true), s.FontWeight(s.Bold), smallText(1),
					s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
			})
		})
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
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Baseline), faded).Children(func() {
				a.commitRefBadgesFollowing(commit, row.Selected, follow)
				a.commitSubjectText(commit, row, s.Grow(1))
				ui.Text(commit.AuthorName).Style(secondary, s.SingleLine(true), s.Width(130), s.NoShrink(true))
			})
			return
		}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), faded).Children(func() {
			a.authorAvatarSized(commit, a.avatarSize)
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
					a.commitRefBadgesFollowing(commit, row.Selected, follow)
					a.commitSubjectText(commit, row)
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
	highlightButton(a.graphTracing, func() {
		if a.graphTracing() {
			a.clearGraphTrace()
			return
		}
		a.graphTrace.follow = true
	})
}

// highlightButton lights the branch of the chosen commit, and puts it out.
func highlightButton(tracing func() bool, toggle func()) {
	on := liveBool(tracing)
	button := navButton("").Label(tr("Highlight this branch")).Checked(on)
	button.Tooltip(live(func() string {
		if tracing() {
			return tr("Stop highlighting (Esc)")
		}
		return tr("Highlight the branch of the chosen commit")
	}))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
		if tracing() {
			return s.Of(s.Background(onColor(t)), s.BorderWidth(1), s.BorderColor(onColor(t)),
				s.TextColor(t.AccentText), s.Hover(s.Background(onHover(t))))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(toggle))
	button.Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(13))
	})
}

// graphRowStyleButton switches between the compact one-line rows and the roomy
// two-line ones. It is the size of its neighbours, the selection and filter
// buttons, and filled with the accent while the rows are compact.
func (a *app) graphRowStyleButton() {
	rowStyleButton(func() bool { return a.settings.GraphRowsCompact }, a.toggleGraphRows)
}

// historyRowStyleButton is the same switch for the commit list.
func (a *app) historyRowStyleButton() {
	rowStyleButton(func() bool { return a.settings.HistoryRowsCompact }, a.toggleHistoryRows)
}

func rowStyleButton(compact func() bool, toggle func()) {
	button := navButton("").Label(tr("Compact rows")).Checked(liveBool(compact))
	button.Tooltip(live(func() string {
		if compact() {
			return tr("Show compact one-line rows")
		}
		return tr("Show roomy rows with avatars and details")
	}))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
		if compact() {
			return s.Of(s.Background(onColor(t)), s.BorderWidth(1), s.BorderColor(onColor(t)),
				s.TextColor(t.AccentText), s.Hover(s.Background(onHover(t))))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(toggle))
	button.Children(func() {
		ui.Icon(diffUnifiedIcon).Style(s.FontSize(13))
	})
}

// commitModeButton is the title of the commit pages and the switch between
// them: Commits and Graph side by side in one frame, the open one lit. Both
// modes carry it in the same place, so the other half is always where the
// pointer was.
func (a *app) commitModeButton(compact func() bool) {
	graph := func() bool { return a.workspaceTab == sectionGraph }
	modeSwitch("commit-mode-pill", compact, []modeSegment{
		{graphIcon, "Graph", "Show graph", tr("Show the commit graph with branch lanes"), graph, func() { a.toggleCommitMode() }},
		{commitNodeIcon, "Commits", "Show commits", tr("Show the plain commit list"), func() bool { return !graph() }, func() { a.toggleCommitMode() }},
	})
}

// modeSegment is one half of a mode switch: its icon, the name the open half
// shows, its accessible label and tooltip, whether it is the open one, and what
// opening it does.
type modeSegment struct {
	icon             *ui.SVG
	name, label, tip string
	lit              func() bool
	open             func()
}

// modeSwitch draws segments side by side in one frame, the open one lit. The
// open one names itself and the others are their icon alone. The lit fill
// flies between pages that each draw the switch anew, matched by match.
func modeSwitch(match string, compact func() bool, segments []modeSegment) {
	// A compact switch is its two icons alone, for a row with no room to name
	// the open half.
	small := func() bool { return compact != nil && compact() }
	segment := func(m modeSegment) {
		lit := m.lit
		button := navButton("").Label(tr(m.label)).Checked(liveBool(lit)).Tooltip(m.tip)
		button.Style(s.Padding(0), restyled(func(t *ui.Theme) s.Attr {
			if lit() {
				// The pill inside is the lit half's fill.
				return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(s.Transparent)))
			}
			return s.Of(s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
		}))
		button.OnClick(handler(func() {
			if !lit() {
				m.open()
			}
		}))
		button.Children(func() {
			// Clipped, not squeezed: in flight the pill is narrower than its
			// name for a moment.
			body := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Overflow(s.Clip),
				s.Dynamic(func() s.Attr {
					if small() {
						return s.Padding(3, 5)
					}
					return s.Padding(3, 8)
				}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
			if lit() {
				modePill(body, match)
			}
			body.Children(func() {
				ui.Icon(m.icon).Style(s.FontSize(14))
				ui.Show(liveBool(func() bool { return lit() && !small() }), func() {
					ui.Text(tr(m.name)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
				})
			})
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
		for _, m := range segments {
			segment(m)
		}
	})
}

// commitModeGlide is the spring the switch's pill travels on: quick, with a
// slight overshoot.
var commitModeGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.25}}

// modePill fills the open half of a mode switch. History and Graph each
// draw the switch anew, so the pill is matched between the two: it flies from
// where the other page had it, over their cross-fade, stretching to its new
// size. A desktop that asks for less motion gets no flight.
func modePill(pill ui.Element, match string) {
	pill.Style(themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Background(onColor(t)), s.TextColor(t.AccentText))
	}))
	if modalMotionEnabled && !modalsRebuilding {
		pill.Style(ui.Animate(&ui.Transition{
			Animation: commitModeGlide, Match: match, Fly: true, Position: true, Size: true,
		}))
	}
}

// toggleCommitMode moves between History and Graph, keeping the chosen commit,
// a filter the user shaped, and whether the list pane is folded.
func (a *app) toggleCommitMode() {
	from, to := sectionGraph, sectionHistory
	if a.workspaceTab != sectionGraph {
		from, to = sectionHistory, sectionGraph
	}
	source := a.commitQueryFor(from)
	carried := !source.defaulted && !source.pending && commitFilterNarrows(source.applied)
	filter := source.applied
	a.workspacePaneCollapsed[to] = a.workspacePaneCollapsed[from]
	a.setWorkspaceTab(to)
	if !carried {
		return
	}
	// The other mode keeps its own default scope until the user filters;
	// once they have, the filter follows them across.
	target := a.commitQueryFor(to)
	if commitFiltersEqual(target.applied, filter) && !target.defaulted {
		return
	}
	if a.reuseCommitResults(from, to, filter) {
		return
	}
	a.filterTarget = to
	target.draft = filter
	a.applyCommitFilter()
}

// reuseCommitResults shows the other mode the commits the filter already found,
// so switching between History and Graph never searches again. It declines, and
// the other mode reads for itself, when the matches cannot stand in: the search
// is still running or failed, it reaches into the internal recovery refs that
// only the Graph reads, or the Graph would get them in an order its lanes
// cannot be drawn from.
func (a *app) reuseCommitResults(from, to int, filter repository.CommitFilter) bool {
	source := a.commitQueryFor(from)
	if source.loading || source.err != "" || source.base > 0 || source.matches == nil || !source.narrows() || filter.IncludeInternalRefs {
		return false
	}
	if to == sectionGraph && !childrenBeforeParents(source.matches) {
		return false
	}
	target := a.commitQueryFor(to)
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	target.stop()
	target.stale = false
	// A read still running for this mode is not wanted any more.
	target.token++
	target.applied = normalizeCommitFilter(filter)
	target.draft = target.applied
	target.defaulted, target.pending = false, false
	target.all = to == sectionGraph && target.applied.Branch == ""
	target.err = ""
	target.loading = false
	limit := source.limit
	if limit <= 0 {
		limit = repository.SnapshotCommitLimit
	}
	target.limit = limit
	a.publishCommitFilter(to, selectedHash, limit, false, slices.Clone(source.matches), nil)
	target.more = source.more
	return true
}

// childrenBeforeParents reports whether no commit is listed after one of its
// parents that the list holds, the order a graph's lanes are laid out in.
func childrenBeforeParents(commits []repository.Commit) bool {
	position := make(map[string]int, len(commits))
	for i, commit := range commits {
		position[commit.Hash] = i
	}
	for i, commit := range commits {
		for _, parent := range commit.Parents {
			if at, ok := position[parent]; ok && at < i {
				return false
			}
		}
	}
	return true
}

// selectGraphHead chooses the commit HEAD is on and scrolls to it, once for each
// HEAD, so opening a repository or a checkout shows where HEAD is even in a
// graph of every branch, and the row is highlighted rather than off screen.
// Until the commit is among those read, nothing is marked as done.
func (a *app) selectGraphHead(commits []repository.Commit) {
	head := a.snapshot.HeadHash
	if head != a.graphHeadWanted {
		a.graphHeadWanted, a.graphHeadMoves = head, a.commitList.moves
	}
	if head == "" || head == a.graphHeadSeen || a.graphFilter.loading {
		return
	}
	for index, commit := range commits {
		if commit.Hash == head {
			a.graphHeadSeen = head
			if a.graphHeadMoves != a.commitList.moves {
				// Found further down by a reader who has scrolled there: the
				// list stays where they are.
				return
			}
			a.selectedCommit = index
			a.commitList.ScrollTo(index, s.Center)
			return
		}
	}
}
