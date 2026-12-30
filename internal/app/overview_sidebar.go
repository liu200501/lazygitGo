package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// overviewHeader is the repository page's bar, adapted: the Overview's own name
// (a dropdown over all of them) where the repository's name and branch sit,
// and only the controls that mean something here on the right — refresh, the
// repository set, the theme and settings. Fetch, pull, push and the editor
// belong to one repository, so they are left out.
func (a *app) overviewHeader(o *overviewState) {
	workbenchHeaderBar().Children(func() {
		if w := a.workbench; w != nil {
			a.workbenchNavigation(w)
			ui.Show(live(func() bool { return o.selection != nil }), func() {
				ui.Text(live(func() string { return trf("%d selected", len(o.selection)) })).Style(smallText(1), s.SingleLine(true))
				iconButton("Clear selection", "Clear selection", closeIcon, nil, func() { a.showTimeline(nil) })
			})
		} else {
			a.overviewTitle(o)
		}
		ui.Show(live(func() bool { return o.cur() != nil && (a.workbench == nil || ui.Current().Size().Get().Width >= 1350) }), func() {
			ui.Text(live(func() string { return a.overviewSubtitle(o) })).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
		})
		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).Children(func() {
			type controls struct{ open, themeButton, settings bool }
			ui.DynamicOn(live(func() controls {
				return controls{o.cur() != nil, a.headerActionVisible("theme"), a.headerActionVisible("settings")}
			}), func(now controls) {
				if now.open {
					a.overviewRangeControl(o)
					toolbarSeparator()
					iconButton("Refresh timeline", "Read the repositories again (does not fetch)", refreshIcon,
						func() bool { return len(o.followed()) == 0 }, a.reloadOverview)
					if a.workbench == nil {
						iconButton("Edit group", "Edit group", folderIcon, nil, a.openOverviewSetup)
					}
				}
				if a.anyHeaderActionVisible("theme", "settings") && now.open {
					toolbarSeparator()
				}
				if now.themeButton {
					a.themeButton()
				}
				if now.settings {
					iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, nil, a.openSettings)
				}
			})
		})
	})
}

// overviewTitle labels the timeline when rendered independently.
func (a *app) overviewTitle(o *overviewState) {
	name := live(func() string {
		if def := o.cur(); def != nil {
			return def.Name
		}
		return tr("Overview")
	})
	ui.Icon(overviewIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
	ui.Text(name).Tooltip(name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MaxWidth(280))
}

func (a *app) overviewSubtitle(o *overviewState) string {
	n := len(o.followed())
	if n == 0 {
		return ""
	}
	text := trf("%d repositories", n)
	if n == 1 {
		text = tr("1 repository")
	}
	if o.anyLoading() {
		return text + " · " + tr("reading…")
	}
	if !o.loaded.IsZero() {
		text += " · " + trf("updated %s", o.loaded.Format("15:04"))
	}
	return text
}

// overviewSidebar lists the followed repositories with how each read went. A
// click narrows the timeline to one of them.
func (a *app) overviewSidebar(o *overviewState) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 6, 0, 8), s.Gap(6)).Children(func() {
			ui.Text(tr("Repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			flatIconButton("Choose repositories", "Edit group",
				overviewIcon, 14, 5, nil, a.openOverviewSetup)
		})
		ui.ScrollView().Label(tr("Followed repositories")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				a.overviewSidebarRow("", func() overviewSideRow {
					return overviewSideRow{
						name: tr("All repositories"), badge: strconvCount(len(o.commits)),
						selected: o.activeRepoFilter() == "", searching: o.searching(),
					}
				}, nil, func() { o.filter = ""; o.resetTimeline() })
				ui.For(func() []overviewRepo { trackUI(); return o.followed() }, func(r overviewRepo) string { return r.Path }, func(repo overviewRepo) {
					path := repo.Path
					a.overviewSidebarRow(path, func() overviewSideRow { return a.overviewSideRowOf(o, path) },
						func() s.Color { return o.repoColor(path) }, func() {
							if o.filter == path {
								o.filter = ""
							} else {
								o.filter = path
							}
							o.resetTimeline()
						})
				})
			})
		})
	})
}

// overviewSideRow is what a row of the repository list shows.
type overviewSideRow struct {
	name, branch, badge, problem string
	// ahead, behind and dirty are drawn after the branch, each in its own colour.
	ahead, behind       int
	dirty               bool
	selected, searching bool
}

func (a *app) overviewSideRowOf(o *overviewState, path string) overviewSideRow {
	row := overviewSideRow{selected: o.activeRepoFilter() == path, searching: o.searching()}
	for _, repo := range o.followed() {
		if repo.Path == path {
			row.name = repo.displayName()
		}
	}
	if state := o.repos[path]; state != nil {
		row.branch = state.branch
		if row.branch == "" && state.revision != "" {
			row.branch = tr("Detached HEAD")
		}
		switch {
		case state.loading || o.searchTimer != nil:
			row.badge = "…"
		case state.err != "":
			row.problem, row.badge = state.err, "!"
		default:
			row.badge = strconvCount(state.count)
			if state.more {
				row.badge += "+"
			}
		}
	}
	if row.branch != "" {
		if status := o.sync[path]; status != nil {
			row.ahead, row.behind, row.dirty = status.Ahead, status.Behind, status.Dirty
		}
	}
	return row
}

func strconvCount(n int) string {
	return strconv.Itoa(n)
}

func overviewCount(label string, n int) string {
	return label + " ×" + strconv.Itoa(n)
}

func (a *app) overviewSidebarRow(key string, view func() overviewSideRow, color func() s.Color, run func()) {
	selected := func() bool { trackUI(); return view().selected }
	item := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(s.Palette.Accent.Alpha(0.12))
			}
			return s.Hover(s.Background(s.Palette.SurfaceHover))
		}))
	if key != "" {
		item.Style(s.Padding(0, 6, 0, 0))
	}
	item.Children(func() {
		name := live(func() string { return view().name })
		row := navButtonBase().Label(name).Disabled(live(func() bool { return view().searching })).
			Tooltip(live(func() string {
				now := view()
				tip := overviewRowTooltip(key, now.name, now.problem)
				if now.branch != "" {
					tip += "\n" + now.branch + overviewSyncLabel(&repository.RepoSyncStatus{Ahead: now.ahead, Behind: now.behind, Dirty: now.dirty})
				}
				return tip
			})).OnClick(handler(run))
		row.Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Gap(8), s.Padding(7, 8),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		row.Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(chromeRadius(4)), s.Dynamic(func() s.Attr {
				trackUI()
				if color == nil {
					return s.Background(s.Palette.Accent)
				}
				return s.Background(color())
			}))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.SingleLine(true), s.Dynamic(func() s.Attr {
					if selected() {
						return s.FontWeight(s.Bold)
					}
					return s.Attr{}
				}))
				ui.Show(live(func() bool { return view().branch != "" }), func() {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text(live(func() string { return view().branch })).
							Style(s.SingleLine(true), s.MinWidth(0), smallText(2), s.TextColor(s.Palette.TextMuted))
						// Ahead is green and behind is amber, as in the repository list.
						ui.Show(live(func() bool { return view().ahead > 0 }), func() {
							ui.Text(live(func() string { return fmt.Sprintf("↑%d", view().ahead) })).
								Style(s.SingleLine(true), s.NoShrink(true), smallText(2), s.TextColor(s.Palette.Success))
						})
						ui.Show(live(func() bool { return view().behind > 0 }), func() {
							ui.Text(live(func() string { return fmt.Sprintf("↓%d", view().behind) })).
								Style(s.SingleLine(true), s.NoShrink(true), smallText(2), s.TextColor(s.Palette.Warning))
						})
						ui.Show(live(func() bool { return view().dirty }), func() {
							ui.Text("*").Style(s.SingleLine(true), s.NoShrink(true), smallText(2), s.TextColor(s.Palette.Accent))
						})
					})
				})
			})
			ui.Show(live(func() bool { return view().badge != "" }), func() {
				ui.Text(live(func() string { return view().badge })).Style(smallText(1), s.Dynamic(func() s.Attr {
					trackUI()
					if view().problem != "" {
						return s.TextColor(s.Palette.Danger)
					}
					return s.TextColor(s.Palette.TextMuted)
				}))
			})
		})
	})
	if key == "" {
		return
	}
	// Rename, color and removal live in the row's context menu, so the row stays
	// a clean target for filtering the timeline.
	item.PopoverMenu(safeEvent(func(m *ui.Menu) {
		o := a.overview
		if w := a.workbench; w != nil {
			m.Item(tr("Reveal in Workbench")).OnClick(handler(func() { a.showRepositories(key) }))
			if o.all || o.selection != nil {
				return
			}
		}
		m.Item(tr("Rename")).Disabled(o.searching()).OnClick(handler(func() {
			o.rename = overviewRepo{Path: key, Name: view().name}
			o.renameErr = ""
		}))
		m.Item(tr("Change color")).OnClick(handler(func() {
			o.colorFor = key
			o.colorOpen = true
			o.colorCustom = s.Color{}
		}))
		m.Separator()
		m.Item(tr("Remove from group")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() {
			a.confirmRemoveOverviewRepo(key, view().name)
		}))
	}))
	open := bindFunc(func() bool {
		return a.overview != nil && a.overview.colorFor == key && a.overview.colorOpen
	}, func(shown bool) {
		if a.overview == nil {
			return
		}
		a.overview.colorOpen = shown
		if !shown {
			a.overview.colorFor = ""
		}
	})
	ui.Popover(item, open, func(ui.Element) { a.overviewColorPanel(a.overview, key) })
}

// overviewColorPanel is the color picker a repository offers: the accent
// swatches, a well for any color, and the way back to the automatic one. A
// choice is saved with the Overview and shows at once.
func (a *app) overviewColorPanel(o *overviewState, path string) {
	current := func() string {
		if def := o.cur(); def != nil {
			for _, repo := range def.Repos {
				if repo.Path == path {
					return repo.Color
				}
			}
		}
		return ""
	}
	choose := func(color string) {
		a.setOverviewRepoColor(o, path, color)
		o.colorOpen = false
		o.colorFor = ""
	}
	ui.Column().Style(s.Gap(10), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Repository color")).Style(s.FontWeight(s.Bold))
			ui.Spacer().Style(s.Grow(1))
			ui.Show(live(func() bool { return current() != "" }), func() {
				navButton(tr("Use automatic color")).OnClick(handler(func() { choose("") }))
			})
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := func() bool { trackUI(); return current() != "" && current() == formatCustomAccent(color) }
				// A swatch is a finished choice: apply it and put the panel away.
				swatch := navButtonBase().Label(tr(name)).Tooltip(tr(name)).
					OnClick(handler(func() { choose(formatCustomAccent(color)) }))
				swatch.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(color),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }),
					s.Hover(s.BorderWidth(2), s.BorderColor(s.Palette.Text.Alpha(0.5))),
					s.Dynamic(func() s.Attr {
						if chosen() {
							return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
						}
						return s.Attr{}
					}))
				swatch.Children(func() {
					ui.Show(chosen, func() { ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color))) })
				})
			}
			well := bindFunc(func() s.Color {
				if o.colorCustom != (s.Color{}) {
					return o.colorCustom
				}
				if chosen, ok := parseCustomAccent(current()); ok {
					return chosen
				}
				return o.repoColor(path)
			}, func(color s.Color) {
				o.colorCustom = color
				a.setOverviewRepoColor(o, path, formatCustomAccent(s.RGB(color.R, color.G, color.B)))
			})
			recordedInput(ui.ColorWell(well)).Label(tr("Custom color")).Tooltip(tr("Choose a custom color"))
		})
	})
}

// setOverviewRepoColor saves the color of one followed repository with its
// Overview; "" gives it back the automatic one. The change shows at once, in
// the list and on the timeline's pills.
func (a *app) setOverviewRepoColor(o *overviewState, path, color string) {
	current := o.cur()
	if current == nil {
		return
	}
	def := *current
	def.Repos = slices.Clone(def.Repos)
	found := false
	for i := range def.Repos {
		if def.Repos[i].Path == path {
			def.Repos[i].Color = color
			found = true
		}
	}
	if !found {
		return
	}
	saved, err := saveOverviewDef(a.dataDir(), def, false)
	if err != nil {
		a.notifyError(err)
		return
	}
	o.config = saved
	o.colors = nil
}

func (a *app) confirmRemoveOverviewRepo(path, name string) {
	o := a.overview
	if o == nil || o.cur() == nil {
		return
	}
	id := o.cur().ID
	a.askConfirm(confirmRequest{
		title:        "Remove repository",
		message:      trf("Remove %s from this group?", name),
		detail:       "The repository and its files will remain on disk.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			if a.overview == o && o.cur() != nil && o.cur().ID == id {
				a.removeOverviewRepo(o, id, path)
			}
		},
	})
}

func (a *app) removeOverviewRepo(o *overviewState, id, path string) {
	current := o.config.byID(id)
	if current == nil {
		return
	}
	def := *current
	def.Repos = slices.DeleteFunc(slices.Clone(def.Repos), func(repo overviewRepo) bool { return repo.Path == path })
	saved, err := saveOverviewDef(a.dataDir(), def, false)
	if err != nil {
		a.notifyError(err)
		return
	}
	o.config = saved
	if a.workbench != nil {
		a.selectWorkbenchGroup(id)
		return
	}
	delete(o.repos, path)
	o.commits = slices.DeleteFunc(o.commits, func(row overviewCommit) bool { return row.Repo == path })
	if o.detail != nil && o.detail.row.Repo == path {
		if o.detail.cancel != nil {
			o.detail.cancel()
		}
		o.detail = nil
	}
	if o.filter == path {
		o.filter = ""
		o.resetTimeline()
	}
	if len(def.Repos) == 0 {
		a.stopOverview()
	}
}

func overviewRowTooltip(path, name, problem string) string {
	if path == "" {
		return name
	}
	if problem != "" {
		return path + "\n" + problem
	}
	return path
}

func (a *app) overviewMain(o *overviewState) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Show(live(func() bool { return o.cur() == nil || len(o.followed()) == 0 }), func() {
			a.overviewEmpty(o, "folder")
		}, func() {
			a.overviewToolbar(o)
			type body struct {
				kind                string
				searching, filtered bool
				further             bool
			}
			ui.DynamicOn(live(func() body {
				rows := o.visibleCommits()
				switch {
				case o.searchTimer != nil || (len(rows) == 0 && (o.anyLoading() || o.canLoadMore())):
					return body{kind: "loading", searching: o.searching()}
				case len(rows) == 0:
					return body{kind: "quiet", filtered: strings.TrimSpace(o.query) != "" || o.filter != "",
						further: o.period == nil && o.rangeIdx < len(overviewRanges)-1}
				}
				return body{kind: "timeline"}
			}), func(now body) {
				switch now.kind {
				case "loading":
					label := "Reading repositories…"
					if now.searching {
						label = "Searching commits…"
					}
					ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Spinner().Label(tr(label))
						ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted))
					})
					// A filtered repository may have its commits in a page not read yet.
					read := func() {
						if o.anyLoading() {
							return
						}
						a.readOverviewPages(o, false)
						if o.anyLoading() {
							redraw()
						}
					}
					read()
					ui.Watch(uiRevision().Get, func(_, _ int) { read() })
				case "quiet":
					a.overviewEmpty(o, "quiet")
				default:
					a.overviewTimeline(o)
				}
			})
		})
	})
}
