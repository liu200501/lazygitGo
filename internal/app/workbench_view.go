package app

import (
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) workbenchView() {
	ui.DynamicOn(live(func() *workbenchState { return a.workbench }), func(w *workbenchState) {
		if w == nil {
			return
		}
		page := func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				a.workbenchHeader(w)
				ui.Show(live(func() bool { return len(w.repos) == 0 }), func() { a.workbenchEmpty(w) }, func() {
					size := ui.Current().Size()
					// The list, with the pane's collapse button at the end of its toolbar
					// when it sits beside the details.
					list := func(corner func()) func() {
						return func() {
							ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
								card := islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip))).Label(tr("Workbench list"))
								// The columns are chosen for the width the list really has.
								w.listSize = card.Size()
								// What was measured belongs to the divider and window it was
								// measured under: after either moves, the estimate leads until
								// the new measure arrives, so the columns do not jump twice.
								measured := w.listSize
								ui.Watch(func() float32 { return measured.Get().Width }, func(_, _ float32) {
									w.measuredAt = wbMeasure{percent: w.mem.listPercent, window: size.Peek().Width}
								})
								card.Children(func() {
									a.workbenchToolbar(w, corner)
									wbRule()
									ui.Show(live(func() bool { return w.mem.flt.changes == "changed" && w.results.Unconfirmed > 0 }), func() {
										ui.Text(live(func() string {
											return trf("%d worktrees have no confirmed status yet: not read, out of date or failed.", w.results.Unconfirmed)
										})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(6, 20))
									})
									a.workbenchBody(w)
								})
							})
						}
					}
					// The details sit beside the list on a wide window, behind a divider
					// the user drags; the list's share is kept while the tab is closed.
					// Each pane has a collapse button: the table and the details can be shut
					// to give the other the room, and a diff takes it from both.
					diffOpen := live(func() bool { return w.cv != nil })
					host := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
					a.workbenchDetailsSlide(w, host.Size())
					host.Children(func() {
						beside := live(func() bool { return size.Get().Width >= 1080 && w.currentKey().kind != 0 })
						ui.Show(beside, func() {
							// Shut, with no diff open, the details leave the table the whole width and
							// a rail on the right for their button.
							ui.Show(live(func() bool { return w.detailsSliding.Get() || w.mem.infoShut && w.cv == nil }), func() {
								ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
									ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0)).Children(list(nil))
									a.workbenchDetailsSlot(w)
								})
							}, func() {
								a.collapsibleContentPaneSplitPercent(&w.mem.listPercent, &w.mem.listCollapsed, "Show the list",
									list(func() { paneCollapseButton(&w.mem.listCollapsed, "Collapse the list") }), func() {
										ui.Show(diffOpen, func() {
											// Shut, the details leave a rail for their button, as the list does.
											a.collapsibleContentPaneSplitPercent(&w.mem.diffPercent, &w.mem.detailsCollapsed, "Show the details",
												func() { a.workbenchDetails(w) }, func() { a.workbenchCommitDetails(w) })
										}, func() { a.workbenchDetails(w) })
									})
							})
						}, list(nil))
					})
				})
			})
		}
		// The page and the terminal dock share the window above the bottom island,
		// which carries the terminal button, the resource readout and the log.
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
			a.mainAreaOf(page)
			a.workbenchStatusBar()
		})
		a.workbenchScanDialog(w)
		a.workbenchRecentDialog(w)
		a.workbenchSyncDialog(w)
		a.workbenchFilterModal(w)
		a.workbenchNickModal(w)
		a.overviewSetupModal(w.groups)
	})
}

// workbenchStatusBar is the bottom island of the Workbench: what the
// repository tab's has that does not need a repository.
func (a *app) workbenchStatusBar() {
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	statusCard(ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 6))).PopoverMenu(safeEvent(a.statusBarMenu)).Children(func() {
		ui.Text(live(func() string {
			if a.working() {
				return tr("Working…")
			}
			return ""
		})).Style(s.Grow(1), s.TextColor(s.Palette.Warning), smallText(1))
		buttons := ui.Row().Style(s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(4))
		buttons.Children(func() {
			a.resourceUsageView()
			ui.Show(liveBool(func() bool { return a.terminals == nil && a.statusActionVisible("terminal") }), a.terminalButton)
			ui.Show(liveBool(func() bool { return a.statusActionVisible("command-log") }), func() {
				button := navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.Height(iconButtonHeight), radius,
					classicFrame(), classicBevel(true), s.Hover(s.Background(s.Palette.SurfaceHover))).
					Label(tr("Command log")).Tooltip(tr("Every Git command and its output (Ctrl+L)")).
					OnClick(handler(a.openCommandLog))
				button.Children(func() {
					ui.Icon(logIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
					ui.Text(tr("Command log")).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
				})
			})
		})
	})
}

// workbenchDetailsSlide makes what the slide of the details needs: the width
// it eases through and whether it is under way. room is the host's size.
func (a *app) workbenchDetailsSlide(w *workbenchState, room ui.Reader[ui.Size]) {
	w.detailsRoom = room
	w.detailsSliding = ui.NewSignal(false)
	w.detailsAnim = ui.NewAnimated(0, ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut})
	// The dividers ease when a diff opens or closes, so neither the list nor the
	// diff jumps into its place.
	w.splitAnim = ui.NewAnimated(1, ui.Animation{Duration: wbSplitDuration(), Ease: ui.EaseInOut})
	ui.Watch(func() float32 { return w.splitAnim.Get() }, func(at, _ float32) {
		if !w.split.active {
			return
		}
		m := w.split
		w.mem.listPercent = m.listFrom + (m.listTo-m.listFrom)*at
		w.mem.diffPercent = m.diffFrom + (m.diffTo-m.diffFrom)*at
		if at >= 1 {
			w.split.active = false
			w.mem.listPercent, w.mem.diffPercent = m.listTo, m.diffTo
		}
		redraw()
	})
	ui.Watch(func() bool { return w.detailsAnim.Settled() }, func(settled, _ bool) {
		if settled && w.detailsSliding.Peek() {
			w.detailsSliding.Set(false)
		}
	})
}

// toggleWorkbenchDetails shuts or opens the details beside the table. The
// table and a box of the details' width are laid side by side for the slide,
// and the split is made again once it is over.
func (a *app) toggleWorkbenchDetails(w *workbenchState) {
	shut := !w.mem.infoShut
	open := (100 - w.mem.listPercent) / 100 * w.detailsRoom.Peek().Width
	if paneCollapseDuration <= 0 || open <= paneRailWidth*2 {
		w.mem.infoShut = shut
		return
	}
	w.detailsOpenPx = open
	from, to := open, paneRailWidth
	if !shut {
		from, to = to, from
	}
	w.mem.infoShut = shut
	w.detailsSliding.Set(true)
	w.detailsAnim.Jump(from)
	w.detailsAnim.Animate(to, ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut})
}

// workbenchDetailsSlot is the room the details have beside the table while they
// slide or are shut: the details while it is wide enough to read, else the rail.
func (a *app) workbenchDetailsSlot(w *workbenchState) {
	width := func() float32 {
		if w.detailsSliding.Get() {
			return max(w.detailsAnim.Get(), paneRailWidth)
		}
		return paneRailWidth
	}
	ui.Box().Style(s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr { return s.Width(width()) })).Children(func() {
		ui.Show(liveBool(func() bool {
			return w.detailsSliding.Get() && width() > paneRailWidth+(w.detailsOpenPx-paneRailWidth)*.45
		}), func() {
			ui.Box().Style(s.Height(s.Fill), s.Dynamic(func() s.Attr { return s.Width(w.detailsOpenPx) })).Children(func() {
				a.workbenchDetails(w)
			})
		}, func() { a.workbenchDetailsRail(w) })
	})
}

// workbenchDetailsRail is what is left of the details when they are shut: a
// slim rail on the right with the button that opens them again.
func (a *app) workbenchDetailsRail(w *workbenchState) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(islandGap/2)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Padding(wbToolbarTop-1+paneRestoreInset, 0, 4, 0), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr {
				return s.Of(s.Background(collapsedRailBackground(t)), s.Radius(chromeRadius(t.Radius+4)))
			})).Children(func() {
			button := paneRestoreButton("Show the details")
			button.OnClick(handler(func() { a.toggleWorkbenchDetails(w) }))
		})
	})
}

// wbRowGap is the open space between two rows of the table. It is padding
// inside each row, not a gap of the list, so a guide can run through it.
const wbRowGap float32 = 3

// wbChildIndent is how far a worktree or branch sits in from its repository:
// past the heading's chevron, and a little under its icon.
const wbChildIndent float32 = 62

// wbGuideX is where the guide under a repository runs: the middle of its icon,
// counted from the row's left edge.
const wbGuideX float32 = 57

// wbPickColumn is the column at the head of every row for the checkboxes that
// choose several repositories: header, rows and children all keep it, so what
// follows lines up whether or not the boxes are shown.
const wbPickColumn float32 = 18

// wbDetailsMinWidth is the least width the dragged divider leaves the details.
const wbDetailsMinWidth float32 = 260

func wbRule() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.55)))
}

// wbBranchInk is the colour of a branch's icon.
var wbBranchInk = s.Hex("#a78bfa")

func wbIcon(icon *ui.SVG, ink s.Color, size float32, selected func() bool) {
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(8),
		wbFill(selected, ink)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(size/2+1), wbInk(selected, ink))
	})
}

// wbInk is the colour of a text or icon in a row. It stays the same on the
// chosen row: a colour means something, so the fill does not repaint it.
func wbInk(_ func() bool, normal s.Color) s.Attr { return s.TextColor(normal) }

// wbMutedInk is a grey that gives way to the accent's ink on the chosen row,
// which is filled with the accent.
func wbMutedInk(selected func() bool, normal s.Color) s.Attr {
	return s.Dynamic(func() s.Attr {
		if selected != nil && selected() {
			return s.TextColor(s.Palette.AccentText)
		}
		return s.TextColor(normal)
	})
}

// wbOnAccent is the backing of a badge or the arrows on the chosen row, which
// is filled with the accent. A light theme has a dark accent, so the backing is
// white. A dark theme has a light accent and light colours, so the backing is a
// deeper shade of the accent. Either way the colours on it keep their hue.
func wbOnAccent(t *ui.Theme) s.Color {
	if t.Dark {
		return t.Accent.Mix(s.Hex("#000000"), .5)
	}
	return s.Hex("#ffffff").Alpha(.82)
}

// wbFill is the tinted backing of a badge. On the chosen row it is wbOnAccent.
func wbFill(selected func() bool, tint s.Color) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		if selected != nil && selected() {
			return s.Background(wbOnAccent(t))
		}
		return s.Background(tint.Alpha(.12))
	})
}

func wbControl(label string, run func()) ui.Element {
	return navButtonBase().Label(tr(label)).Tooltip(tr(label)).OnClick(handler(run)).Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(3, 8), cornerRadius(6), classicFrame(), classicBevel(true), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.BorderColor(s.Palette.Accent)))
}

func (a *app) workbenchHeader(w *workbenchState) {
	size := ui.Current().Size()
	workbenchHeaderBar().Children(func() {
		a.workbenchNavigation(w)
		ui.Box().Style(s.Grow(1))
		actions := func() {
			// The same framed, square-cornered buttons as every other page's bar: a
			// label while the window is wide, the icon alone when it is not.
			ui.DynamicOn(live(func() bool { return size.Get().Width >= 1250 }), func(wide bool) {
				action := func(label, tooltip string, icon *ui.SVG, primary bool, disabled func() bool, run func()) {
					if wide {
						iconTextButtonState(label, tooltip, icon, primary, disabled, run)
					} else {
						iconButton(label, tooltip, icon, disabled, run)
					}
				}
				action("Add recent repositories", "Add the repositories you opened recently", historyIcon, false, nil, a.importWorkbenchRecents)
				action("Scan folder", "Find Git repositories in this folder and its subfolders.", searchIcon, false, nil, func() { w.scan = &workbenchScan{} })
				action("Add folder", "Add a repository folder to Workbench", initRepoIcon, true, func() bool { return w.adding }, a.addWorkbenchFolder)
			})
		}
		group := ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true))
		group.Children(func() {
			ui.Show(live(func() bool { return w.groups.all }), func() { actions(); toolbarSeparator() }, func() {
				iconButton("Edit group", "Edit group", folderIcon, nil, a.openOverviewSetup)
			})
			iconButton("Refresh Workbench", "Read the repositories again (does not fetch)", refreshIcon,
				func() bool { return len(w.repos) == 0 }, func() { a.refreshWorkbench(true) })
			ui.Show(live(func() bool { return a.headerActionVisible("theme") }), a.themeButton)
			ui.Show(live(func() bool { return a.headerActionVisible("settings") }), func() {
				iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, nil, a.openSettings)
			})
		})
		// The details start where these buttons do, unless the user has moved the divider.
		align := func() {
			gw, ww := group.Size().Peek().Width, size.Peek().Width
			if gw <= 0 || ww <= 0 {
				return
			}
			target := min(max(100-(gw+10)/ww*100, 40), 75)
			if w.mem.listPercent == w.autoPercent || w.autoPercent == 0 && w.mem.listPercent == 68 {
				w.mem.listPercent, w.autoPercent = target, target
				redraw()
			}
		}
		ui.Watch(group.Size().Get, func(_, _ ui.Size) { align() })
		ui.Watch(size.Get, func(_, _ ui.Size) { align() })
	})
}

func (a *app) workbenchEmpty(w *workbenchState) {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(56), cornerRadius(16), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
			ui.Icon(workbenchIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
		})
		ui.Text(tr("Find any worktree or branch from one place")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(tr("Add the repositories you work in. Workbench reads them in the background and never fetches.")).
			Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			iconTextButtonState("Scan folder", "Find Git repositories in a folder and its subfolders", searchIcon, true,
				func() bool { return w.scan != nil }, func() { w.scan = &workbenchScan{} })
			iconTextButton("Add recent repositories", "Add the repositories you opened recently", historyIcon, false,
				a.importWorkbenchRecents)
		})
	})
}

// wbToolbarTop is the space above the search and filter row; the rail of a shut
// pane keeps its button level with that row.
const wbToolbarTop float32 = 12

// workbenchToolbar is the search, the filter and, at its end, what the page
// adds for the pane (its collapse button).
func (a *app) workbenchToolbar(w *workbenchState, trailing func()) {
	ui.Column().Style(s.Padding(wbToolbarTop, 20), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(9), s.Padding(0, 10), cornerRadius(7), s.Height(iconButtonHeight),
				s.Background(s.Palette.Text.Alpha(.035)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Hover(s.BorderColor(s.Palette.Accent)), classicBevel(false)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
				input := ui.TextInputBase(bind(&w.mem.query)).Placeholder(tr("Search repository, branch, folder or ticket number")).OnChange(handler(w.search)).OnSubmit(handler(func() {
					for i, item := range w.nodes() {
						if !item.key.isGroup() || !w.filtering() {
							w.list.chooseRow(i)
							w.list.Focus()
							w.list.ScrollIntoView(i)
							if !item.key.isGroup() {
								a.activateWorkbenchRow(w, item.key)
							}
							return
						}
					}
				}))
				recordedField(input.Element).Label(tr("Search Workbench")).Style(s.Height(iconButtonHeight-2), s.MinWidth(0), s.Grow(1)).AutoFocus()
				// The clear button is for the words typed here, not for a filter.
				ui.Show(live(func() bool { return w.mem.query != "" }), func() {
					bareIconButton("Clear search", "Clear search", closeIcon, func() { w.mem.query = ""; w.search() })
				})
			})
			a.workbenchFilterButton(w)
			ui.Show(live(func() bool { return w.mem.repoScope != "" }), func() {
				wbControl("Show every repository", func() { w.mem.repoScope = ""; w.search() }).Style(s.Background(s.Palette.Accent.Alpha(.12))).Children(func() {
					ui.Text(live(func() string {
						if r, ok := w.repoAt(w.mem.repoScope); ok {
							return r.DisplayName()
						}
						return tr("Only one repository")
					})).Style(s.MaxWidth(155), s.SingleLine(true))
					ui.Icon(closeIcon).Style(s.FontSize(12))
				})
			})
			if trailing != nil {
				trailing()
			}
		})
		a.workbenchPickBar(w)
	})
}

// setWorkbenchMulti turns the checkboxes on or off; off forgets every check.
func (a *app) setWorkbenchMulti(w *workbenchState, on bool) {
	w.multi = on
	if !on {
		w.picked = nil
	}
	redraw()
}

// pick checks or unchecks one repository.
func (w *workbenchState) pick(repo string) {
	if w.picked == nil {
		w.picked = map[string]bool{}
	}
	if w.picked[repo] {
		delete(w.picked, repo)
	} else {
		w.picked[repo] = true
	}
	redraw()
}

// pickedRepos are the checked repositories that are listed now, in list order:
// one a search or filter hides is never acted on.
func (w *workbenchState) pickedRepos() []*workbench.Repo {
	var out []*workbench.Repo
	if !w.multi {
		return nil
	}
	for _, item := range w.nodes() {
		if item.key.kind == wbRepo && w.picked[item.key.repo] {
			if r, ok := w.repoAt(item.key.repo); ok {
				out = append(out, r)
			}
		}
	}
	return out
}

// allRepositoriesPicked is whether every listed repository is checked.
func (w *workbenchState) allRepositoriesPicked() bool {
	n := 0
	for _, item := range w.nodes() {
		if item.key.kind == wbRepo {
			n++
			if !w.picked[item.key.repo] {
				return false
			}
		}
	}
	return n > 0
}

// pickAll checks every listed repository, or none.
func (w *workbenchState) pickAll(on bool) {
	if !on {
		w.picked = nil
		redraw()
		return
	}
	if w.picked == nil {
		w.picked = map[string]bool{}
	}
	for _, item := range w.nodes() {
		if item.key.kind == wbRepo {
			w.picked[item.key.repo] = true
		}
	}
	redraw()
}

// workbenchPickBar is the band above the table while repositories are being
// checked: how many on the left, what to do with them and Cancel on the right.
// The box that checks all of them is the table header's own first column.
func (a *app) workbenchPickBar(w *workbenchState) {
	ui.Show(live(func() bool { return w.multi }), func() {
		none := liveBool(func() bool { return len(w.pickedRepos()) == 0 })
		// Plain words on the band, as the bar of a table has them: no button face.
		action := func(label, tooltip string, danger bool, disabled func() bool, run func()) {
			off := live(disabled)
			ui.Row().Role(ui.RoleButton).Label(tr(label)).Tooltip(tr(tooltip)).TabStop(true).Disabled(off).
				Style(s.Align(s.Center), s.Padding(3, 8), cornerRadius(4), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.Palette.AccentText.Alpha(.16))), s.Dynamic(func() s.Attr {
						if danger {
							// Red on the band, as every destructive action is: a solid
							// danger face, so it reads on any accent colour.
							face := s.Of(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(s.Palette.Danger.Alpha(.85))))
							if off() {
								return s.Of(face, s.Opacity(.45))
							}
							return face
						}
						if off() {
							return s.Opacity(.45)
						}
						return s.Of()
					})).
				OnClick(handler(func() {
					if !off() {
						run()
					}
				})).Children(func() { ui.Text(tr(label)).Style(s.SingleLine(true)) })
		}
		ui.Row().Label(tr("Selected repositories")).Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 12),
			onBackground(), s.TextColor(s.Palette.AccentText)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", len(w.pickedRepos())) })).
				Style(s.SingleLine(true), s.Grow(1), s.FontWeight(s.Semibold))
			action("Fetch", "Fetch the checked repositories", false, func() bool { return none() }, func() { a.syncWorkbenchRepos(w, w.pickedRepos(), false) })
			action("Pull", "Pull the checked repositories, where the branch can move straight forward", false, func() bool { return none() }, func() { a.syncWorkbenchRepos(w, w.pickedRepos(), true) })
			action("View timeline", "View timeline", false, func() bool { return none() }, func() {
				var paths []string
				for _, r := range w.pickedRepos() {
					paths = append(paths, r.Path)
				}
				a.showTimeline(paths)
			})
			action("Remove from list", "Remove the checked repositories from the list", true, func() bool { return none() || a.confirm != nil },
				func() { a.confirmRemoveWorkbenchRepos(w) })
			ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 4), s.Background(s.Palette.AccentText.Alpha(.5)))
			action("Cancel", "Leave selecting repositories", false, func() bool { return false }, func() { a.setWorkbenchMulti(w, false) })
		})
	})
}

// confirmRemoveWorkbenchRepos asks, then forgets every checked repository; their
// files stay.
func (a *app) confirmRemoveWorkbenchRepos(w *workbenchState) {
	repos := w.pickedRepos()
	if len(repos) == 0 {
		return
	}
	paths := make([]string, len(repos))
	for i, r := range repos {
		paths[i] = r.Path
	}
	a.askConfirm(confirmRequest{
		title:        "Remove repositories",
		message:      w.removalMessage(paths, trf("Remove %d repositories from Workbench?", len(paths))),
		detail:       "The repositories and their files will remain on disk.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			if a.workbench != w {
				return
			}
			a.removeWorkbenchPaths(w, paths)
			a.setWorkbenchMulti(w, false)
		},
	})
}

func (a *app) workbenchBody(w *workbenchState) {
	ui.Show(live(func() bool { return len(w.nodes()) == 0 }), func() {
		ui.Show(live(func() bool { return w.loadingNow() }), func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr("Reading repositories…"))
				ui.Text(tr("Reading repositories…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.Show(live(w.filtering), func() { listSearchEmpty("Nothing matches this search") }, func() { listSearchEmpty("Nothing to show with these filters") })
		})
	}, func() {
		a.workbenchTableHeader(w)
		a.workbenchTree(w)
	})
}

// loadingNow says that nothing is listed yet because the first read of the
// repositories has not answered.
func (w *workbenchState) loadingNow() bool {
	repos, worktrees, branches := w.counts()
	if repos == 0 || worktrees+branches > 0 {
		return false
	}
	for i := range w.repos {
		if w.repos[i].Meta.Refreshing {
			return true
		}
	}
	return false
}

func (a *app) workbenchTree(w *workbenchState) {
	state := &w.list
	ui.AfterFrame(safeEvent0(func() {
		if w.visible && len(w.reads) > 0 {
			a.updateWorkbenchViewport(w)
		}
	}))
	state.Selected = &w.sel
	state.Chosen = func(row int) { w.choose(row) }
	items := func() []workbenchItem { return w.nodes() }
	// A row is built for the way the rows are listed (as a tree or flat), so a
	// change of layout makes new rows instead of reusing the old ones.
	type rowID struct {
		key  workbenchKey
		flat uint8
	}
	list := appList(state, items, func(item workbenchItem) rowID { return rowID{item.key, w.mem.view} },
		func(item workbenchItem, row ui.ListRow) { a.workbenchRow(w, item.key, row) })
	list.Style(s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(5, 12))
	list.RowHighlighted(func(workbenchItem) bool { return false })
	list.OnActivate(safeEvent(func(item workbenchItem) {
		handler(func() { a.activateWorkbenchRow(w, item.key) })()
	}))
}

// wbInfo is a comparable projection of a row. Never retain index pointers
// across refreshes. Only rebuild content whose displayed values changed.
type wbInfo struct {
	title, detail, qualifier, path, branch, repo, upstream, problem, remote, nick string
	remoteGone                                                                    bool
	trees, branches                                                               int
	wt                                                                            workbench.Worktree
	hasTree, opened, pinned                                                       bool
	commit                                                                        int64
	// Branch numbers: against its upstream, and against the default branch.
	ahead, behind, baseAhead, baseBehind int32
	base                                 string
	baseKnown, hasUpstream               bool
	diff                                 wbDiff
	diffKnown                            bool
	isBranch                             bool
	// det is the history and changed files of the chosen row, nil until read.
	det    *wbDetail
	status string
}

func (a *app) workbenchInfo(w *workbenchState, key workbenchKey) wbInfo {
	r, ok := w.repoAt(key.repo)
	if !ok {
		return wbInfo{}
	}
	d := wbInfo{det: w.details[key], repo: r.DisplayName(), qualifier: w.qualifiers[r.ID], path: r.Path, nick: r.Nick, pinned: r.Pinned, trees: linkedWorktrees(r), branches: len(r.Branches), problem: r.Meta.Err}
	if r.Meta.TimedOut {
		d.problem = tr("Timed out")
	}
	var wt *workbench.Worktree
	switch key.kind {
	case wbBranch:
		_, b, ok := w.branchAt(key)
		if !ok {
			return wbInfo{}
		}
		d.title, d.branch, d.commit, d.isBranch = b.Name, b.Name, b.Commit, true
		d.upstream = b.Upstream
		if b.Gone {
			d.upstream += " · " + tr("upstream gone")
		} else if b.Upstream == "" {
			d.upstream = tr("No upstream")
		}
		// The repository is named only where the list mixes several of them.
		d.detail = ""
		if w.mem.view != 0 && len(w.repos) > 1 {
			d.detail = d.repo
		}
		d.remote, d.remoteGone = workbenchRemoteBadge(b), b.Gone
		d.ahead, d.behind, d.hasUpstream = b.Ahead, b.Behind, b.Upstream != "" && !b.Gone
		d.base, d.baseKnown = r.Base, b.BaseAt != 0 && r.Base != ""
		d.baseAhead, d.baseBehind = b.BaseAhead, b.BaseBehind
		d.diff, d.diffKnown = w.diffs[key], false
		if _, ok := w.diffs[key]; ok {
			d.diffKnown = true
		}
		if b.WT >= 0 && int(b.WT) < len(r.Worktrees) {
			wt = &r.Worktrees[b.WT]
		}
	case wbWorktree:
		_, wt, _ = w.worktreeAt(key)
		if wt == nil {
			return wbInfo{}
		}
		d.title = wt.Name()
		// The folder's path is long and the details pane has it; the row keeps
		// only what is wrong with it (locked, missing).
		d.detail = strings.TrimPrefix(workbenchFlags(wt), "  ·  ")
	default:
		d.title, d.detail = d.repo, workbenchShortPath(d.path)
		if d.qualifier != "" {
			d.title = d.qualifier + "/" + d.repo
		}
		for i := range r.Worktrees {
			if r.Worktrees[i].Main || len(r.Worktrees) == 1 {
				wt = &r.Worktrees[i]
				break
			}
		}
	}
	if wt != nil {
		d.hasTree, d.wt = true, *wt
		d.opened = a.workbenchIsOpen != nil && a.workbenchIsOpen(wt.Path)
		if key.kind != wbBranch {
			d.branch = wt.Branch
			if wt.Detached {
				d.branch = tr("Detached HEAD") + " " + wt.Head
			}
			d.commit = wt.Commit
		}
		d.status = workbenchStatusLabel(wt.Status, time.Now().Unix())
	}
	return d
}

func (a *app) workbenchRow(w *workbenchState, key workbenchKey, row ui.ListRow) {
	services := currentServices()
	size := ui.Current().Size()
	selected := live(func() bool { return w.currentKey() == key })
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.MinWidth(0), s.Padding(wbRowGap/2, 0)).Children(func() {
		// Drawn after the row, so the chosen row's fill does not cover the guide.
		guides := func() {
			if w.mem.view == 0 {
				// A guide runs down from the repository's icon, with a tick into each
				// row it holds, so what belongs to a repository reads at a glance.
				guide := themed(func(t *ui.Theme) s.Attr { return s.Background(t.Border.Mix(t.Text, .25)) })
				if key.isGroup() {
					// Under an open repository the guide starts at its icon.
					ui.Show(live(func() bool {
						items := w.nodes()
						for i := range items {
							if items[i].key == key {
								return w.expanded(key) && i+1 < len(items) && !items[i+1].key.isGroup()
							}
						}
						return false
					}), func() {
						ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(wbGuideX+wbPickColumn), s.Bottom(0), s.Height(14+wbRowGap/2), s.Width(1), guide)
					})
				} else {
					// The last row of a repository ends the guide at its own tick, so
					// no line runs on below the corner.
					ui.Show(live(func() bool {
						items := w.nodes()
						for i := range items {
							if items[i].key == key {
								return i+1 >= len(items) || items[i+1].key.isGroup()
							}
						}
						return false
					}), func() {
						ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(wbGuideX+wbPickColumn), s.Top(0), s.Height(s.Percent(50)), s.Width(1), guide)
					}, func() {
						ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(wbGuideX+wbPickColumn), s.Top(0), s.Bottom(0), s.Width(1), guide)
					})
					ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(wbGuideX+wbPickColumn), s.Top(s.Percent(50)),
						s.Width(3+10+wbChildIndent-wbGuideX-2), s.Height(1), guide)
				}
			}
		}
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.MinWidth(0), cornerRadius(7),
			s.Dynamic(func() s.Attr {
				// The chosen row is filled with the theme colour, as the history
				// list's chosen row is.
				if selected() {
					return s.Of(s.Background(onFill()), s.TextColor(s.Palette.AccentText))
				}
				return s.Of()
			})).Children(func() {
			ui.Box().Style(s.Width(3), cornerRadius(2), s.Height(26), s.Dynamic(func() s.Attr {
				if selected() {
					return s.Background(s.Palette.AccentText.Alpha(.9))
				}
				return s.Of()
			}))
			ui.Box().Style(s.Width(wbPickColumn), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if !key.isGroup() {
					return
				}
				ui.Show(live(func() bool { return w.multi }), func() {
					checked := bindFunc(func() bool { return w.picked[key.repo] }, func(on bool) {
						if w.picked[key.repo] != on {
							w.pick(key.repo)
						}
					})
					recordedInput(ui.Checkbox(checked, "")).Label(tr("Select repository"))
				})
			})
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.MinHeight(rowHeight(key)), themed(func(t *ui.Theme) s.Attr {
				indent := float32(10)
				if w.mem.view == 0 {
					indent += float32(key.depth()) * wbChildIndent
				}
				return s.Padding(2, 14+scrollbarGutter(t), 2, indent)
			})).Children(func() {
				if key.isGroup() {
					// The list handles selection and keyboard activation. The entire
					// heading, including its chevron, has one click target.
					tintChecked(row, func() bool { return w.multi && w.picked[key.repo] })
					row.Element().OnClick(handler(func() {
						if w.multi {
							w.pick(key.repo)
							return
						}
						w.toggle(key)
					}))
					ui.Box().Style(s.Padding(4)).Label(tr("Open or close")).Children(func() {
						ui.Icon(live(func() *ui.SVG {
							if w.expanded(key) {
								return chevronDownIcon
							}
							return chevronRightIcon
						})).Style(s.FontSize(13), wbMutedInk(selected, s.Palette.TextMuted))
					})
				}
				ui.DynamicOn(live(func() wbInfo { return a.workbenchInfo(w, key) }), func(d wbInfo) {
					icon, ink := folderIcon, s.Palette.Accent
					// Each kind has its own colour, so the three read apart at a glance:
					// repositories blue, worktrees green, branches violet.
					if key.kind == wbBranch {
						icon, ink = branchIcon, wbBranchInk
					} else if key.kind == wbWorktree {
						icon, ink = worktreesIcon, s.Palette.Success
					}
					if key.kind == wbRepo {
						if color, ok := parseCustomAccent(w.groupPaths[d.path].Color); ok {
							ink = color
						}
					}
					if d.problem != "" {
						icon, ink = warningIcon, s.Palette.Warning
					}
					// A child's icon is smaller than its parent's.
					iconSize := float32(20)
					if key.kind == wbRepo {
						iconSize = 26
					}
					wbIcon(icon, ink, iconSize, selected)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
							ui.Text(d.title).Style(s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Semibold)).TooltipTruncated()
							if key.kind == wbBranch && d.hasTree && d.wt.Main {
								// The branch the repository's own folder has checked out.
								ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.NoShrink(true), s.Background(s.Palette.Success)).
									Tooltip(tr("Current branch"))
							}
							if key.kind == wbRepo && d.pinned {
								ui.Icon(pinIcon).Style(s.FontSize(12), s.NoShrink(true), wbInk(selected, s.Palette.Accent)).Tooltip(tr("Pinned to the top"))
							}
							if key.kind == wbRepo && d.nick != "" {
								ui.Text(d.nick).Style(s.SingleLine(true), s.NoShrink(true), smallText(2), s.Padding(1, 7), cornerRadius(8),
									wbFill(selected, s.Palette.Accent), wbInk(selected, s.Palette.Accent)).Tooltip(tr("Nickname"))
							}
							if key.kind == wbWorktree {
								ui.Show(func() bool { return !w.colShown("type", size.Get().Width) }, func() {
									ui.Text(workbenchCheckoutLabel(d.wt)).Style(s.SingleLine(true), smallText(2), s.Padding(1, 6), cornerRadius(4), wbFill(selected, s.Palette.Success), wbInk(selected, s.Palette.Success)).TooltipTruncated()
								})
							}
							if d.opened {
								ui.Text(tr("Open")).Style(smallText(2), wbInk(selected, s.Palette.Accent), s.NoShrink(true))
							}
						})
						// A branch or a worktree is one line: what it shows beyond its name has
						// columns of its own on the right. A list that mixes repositories names
						// them, and a worktree says what is wrong with it.
						ui.Show(func() bool {
							return d.detail != "" || key.kind == wbWorktree && d.branch != "" && !w.colShown("branch", size.Get().Width)
						}, func() {
							ui.Text(func() string {
								if !w.colShown("branch", size.Get().Width) && key.kind != wbBranch && d.branch != "" {
									if d.detail == "" {
										return d.branch
									}
									return d.branch + " · " + d.detail
								}
								return d.detail
							}).Style(s.SingleLine(true), smallText(1), themed(func(t *ui.Theme) s.Attr {
								// Fainter than the other muted text, so a column of paths
								// does not compete with the names above them.
								if selected() {
									return s.TextColor(t.AccentText.Alpha(.8))
								}
								if t.Dark {
									return s.TextColor(s.Hex("#7c7c7c"))
								}
								return s.TextColor(s.Hex("#8f8f8f"))
							})).TooltipTruncated()
						})
					})
					if d.problem != "" {
						ui.Text(d.problem).Style(s.SingleLine(true), s.MaxWidth(s.Percent(40)), smallText(1),
							s.Padding(3, 9), cornerRadius(6), s.Background(s.Palette.Danger.Alpha(.11)),
							themed(func(t *ui.Theme) s.Attr { return s.TextColor(t.Danger.Mix(t.Text, .23)) })).TooltipTruncated()
						if key.kind == wbRepo {
							path, name := d.path, d.repo
							bareIconButton("Remove from Workbench", "Remove this repository from Workbench", closeIcon,
								func() { a.confirmRemoveWorkbenchRepo(w, path, name) })
						}
						return
					}
					a.workbenchCells(w, key, d, func() float32 { return size.Get().Width })
				})
			})
		})
		guides()
	})
	// A right click shows which row the menu is about.
	row.Element().ObserveInput(a.rightClickChooses(handler(func() {
		w.list.chooseRow(row.Index())
		w.choose(row.Index())
	})))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) { a.workbenchRowMenu(m, w, key, services); redraw() }))
}

// rowHeight is the least height of a row. A repository is drawn 1.5 times as
// tall as a worktree or branch line so the top level reads as the outline.
func rowHeight(key workbenchKey) float32 {
	if key.kind == wbRepo {
		return 54
	}
	// Group headings, worktrees and branches are all the same height, so the
	// list never changes height from one row to the next.
	return 38
}

// linkedWorktrees counts the worktrees added to a repository, not its own folder.
func linkedWorktrees(r *workbench.Repo) int {
	n := 0
	for i := range r.Worktrees {
		if !r.Worktrees[i].Main {
			n++
		}
	}
	return n
}

// wbDivergence shows commits ahead (green, up) and behind (orange, down), as
// every other page of the app does. A
// side with none is dimmed, so what matters stands out.
func wbDivergence(ahead, behind int32, tip string) { wbDivergenceOn(ahead, behind, tip, nil) }

// wbDivergenceOn is wbDivergence for a row that may be the chosen one.
func wbDivergenceOn(ahead, behind int32, tip string, selected func() bool) {
	one := func(icon *ui.SVG, n int32, ink s.Color) {
		if n == 0 {
			ink = s.Palette.TextMuted.Alpha(.5)
		}
		face := func() s.Attr {
			return s.Dynamic(func() s.Attr {
				// A side with none is dim, but not so dim that it vanishes on the
				// chosen row's backing.
				if selected != nil && selected() && n == 0 {
					return s.TextColor(s.Palette.TextMuted)
				}
				return s.TextColor(ink)
			})
		}
		ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(13), face())
			ui.Text(strconv.Itoa(int(n))).Style(smallText(1), face(), s.SingleLine(true))
		})
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true), s.Padding(2, 6), cornerRadius(5), themed(func(t *ui.Theme) s.Attr {
		// On the chosen row the arrows sit on wbOnAccent, so green and amber
		// read on it.
		if selected != nil && selected() {
			return s.Background(wbOnAccent(t))
		}
		return s.Of()
	})).Tooltip(tip).Children(func() {
		one(arrowUpIcon, ahead, s.Palette.Success)
		one(arrowDownIcon, behind, s.Palette.Warning)
	})
}

func wbStatus(d wbInfo) {
	if !d.hasTree {
		return
	}
	ink := s.Palette.TextMuted
	label := d.status
	if strings.HasPrefix(label, "● ") {
		label = trf("%d changed", d.wt.Status.Dirty()) + strings.TrimPrefix(label, workbenchChangeText(d.wt.Status))
	}
	if d.wt.Missing {
		label, ink = tr("Missing"), s.Palette.Danger
	} else if d.wt.Status.State(time.Now().Unix(), workbenchTTL) == workbench.StateFresh {
		ink = s.Palette.Success
		if d.wt.Status.Dirty() > 0 {
			ink = s.Palette.Accent
		}
		if d.wt.Status.Conflicts > 0 {
			ink = s.Palette.Danger
		}
	}
	ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(128), s.TextColor(ink), s.Background(ink.Alpha(.11)), s.Padding(3, 8), cornerRadius(6), smallText(1)).TooltipTruncated()
}

func (a *app) workbenchDetails(w *workbenchState) {
	services := currentServices()
	islandCard(ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip))).Label(tr("Workbench details")).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			top := func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					a.workbenchDetailsBody(w, services)
				})
			}
			// The divider between the details and the history is dragged; until it is,
			// the details are as tall as what they hold, so no room is left empty.
			selectable := live(func() bool {
				k := w.mem.selected
				return k.kind == wbRepo || k.kind == wbWorktree || k.kind == wbBranch
			})
			ui.Show(selectable, func() {
				collapsiblePaneSplitVertical(&w.topHeight, &w.mem.infoCollapsed, "Show the details", top, func() { a.workbenchCommits(w) })
			}, top)
		})
	})
}

func (a *app) workbenchDetailsBody(w *workbenchState, services uiServices) {
	type selection struct {
		key  workbenchKey
		info wbInfo
	}
	ui.DynamicOn(live(func() selection { k := w.currentKey(); return selection{k, a.workbenchInfo(w, k)} }), func(sel selection) {
		k, d := sel.key, sel.info
		column := ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(8))
		column.Draw(safeDraw(func(_ *ui.Painter, r ui.Rect) { a.fitDetailsTop(w, r.H) }))
		column.Children(func() {
			card := ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(5), cornerRadius(8), s.BorderWidth(1),
				s.BorderColor(s.Palette.Border.Alpha(.6)), s.Background(s.Palette.Text.Alpha(.035)))
			card.Children(func() {
				// The icon is the colour the row has in the list.
				label, icon, ink := "Repository", folderIcon, s.Palette.Accent
				switch k.kind {
				case wbBranch:
					label, icon, ink = "Branch", branchIcon, wbBranchInk
				case wbWorktree:
					label, icon, ink = "Worktree", worktreesIcon, s.Palette.Success
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.MinWidth(0)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(ink))
					ui.Text(d.title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).TooltipTruncated()
					ui.Text(tr(label)).Style(smallText(2), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
					// While a diff is open the details can shut to make room for it.
					ui.Show(live(func() bool { return w.cv != nil }), func() {
						paneCollapseButton(&w.mem.detailsCollapsed, "Collapse the details")
					}, func() {
						button := paneToggle(navButtonBase()).Label(tr("Collapse the details")).Tooltip(tr("Collapse the details"))
						button.OnClick(handler(func() { a.toggleWorkbenchDetails(w) }))
						button.Children(func() { ui.Icon(paneExpandedIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Text)) })
					})
				})
				// One line each: a short label, then the value, cut at the end with the
				// whole of it in the tooltip.
				line := func(name, value, whole string, copyable bool) {
					if value == "" {
						return
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
						ui.Text(tr(name)).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
						ui.Text(value).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1), smallText(1)).Tooltip(whole)
						if copyable {
							copyLabel := "Copy path"
							if name == "Branch" {
								copyLabel = "Copy branch name"
							}
							bareIconButton(copyLabel, copyLabel, copyIcon, func() { a.notifyCopied(services, name, whole) })
						}
					})
				}
				if k.kind != wbRepo && !k.isGroup() {
					line("Repository", d.repo, d.repo, false)
				}
				path := d.path
				if !k.isGroup() && d.hasTree {
					path = d.wt.Path
				}
				line("Path", workbenchShortPath(path), path, true)
				if d.problem != "" {
					ui.Text(d.problem).Style(s.TextColor(s.Palette.Danger), smallText(1))
					return
				}
				if k.kind == wbBranch {
					line("Upstream", d.upstream, d.upstream, false)
					if d.hasUpstream {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Push / pull")).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
							wbDivergence(d.ahead, d.behind, trf("%d to push, %d to pull", d.ahead, d.behind))
						})
					}
				} else {
					line("Branch", d.branch, d.branch, !d.wt.Detached)
				}
				if d.commit > 0 {
					line("Last commit", relTime(d.commit), relTime(d.commit), false)
				}
				if d.hasTree {
					line("Checkout", workbenchCheckoutLabel(d.wt)+workbenchFlags(&d.wt), d.wt.Name(), false)
					if d.wt.Status.At != 0 && !d.wt.Missing {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(tr("Changes")).Style(s.Width(74), s.NoShrink(true), smallText(1), s.TextColor(s.Palette.TextMuted))
							wbStatus(d)
							ui.Text(trf("%d tracked · %d untracked · %d conflicts", d.wt.Status.Changed, d.wt.Status.Untracked, d.wt.Status.Conflicts)).
								Style(smallText(2), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
						})
					}
				} else if k.kind == wbBranch {
					line("Worktree", tr("Not checked out"), tr("No worktree has this branch checked out"), false)
				}
				if k.kind == wbBranch {
					a.workbenchBranchNumbers(d)
				}
			})
			if d.problem == "" && d.hasTree && !d.wt.Missing && !d.wt.Bare {
				action := "Open in tab"
				if d.opened {
					action = "Go to tab"
				}
				wbControl(action, func() { a.openWorkbenchWorktree(&d.wt) }).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.Padding(7), s.Hover(s.Background(s.Palette.Accent.Alpha(.85)))).Children(func() {
					ui.Icon(openInTabIcon).Style(s.FontSize(14))
					ui.Text(tr(action)).Style(s.FontWeight(s.Semibold), smallText(1))
				})
			}
			if d.problem == "" {
				a.workbenchHistory(d)
			}
		})
	})
}

// Git lists the original checkout along with directories added by git worktree.
func workbenchCheckoutLabel(wt workbench.Worktree) string {
	switch {
	case wt.Bare:
		return tr("Bare repository")
	case wt.Main:
		return tr("Main checkout")
	default:
		return tr("Linked worktree")
	}
}

func workbenchFlags(wt *workbench.Worktree) string {
	var flags []string
	if wt.Locked {
		flags = append(flags, tr("locked"))
	}
	if wt.Missing {
		flags = append(flags, tr("missing"))
	} else if wt.Prunable {
		flags = append(flags, tr("prunable"))
	}
	if len(flags) == 0 {
		return ""
	}
	return "  ·  " + strings.Join(flags, " · ")
}

func (a *app) workbenchRowMenu(m *ui.Menu, w *workbenchState, key workbenchKey, services uiServices) {
	if w.multi && key.kind == wbRepo && w.picked[key.repo] {
		a.workbenchPickedMenu(m, w, services)
		return
	}
	var repo *workbench.Repo
	path, branch := "", ""
	switch key.kind {
	case wbWorktree:
		r, wt, ok := w.worktreeAt(key)
		if !ok {
			return
		}
		repo, path, branch = r, wt.Path, wt.Branch
	case wbBranch:
		r, b, ok := w.branchAt(key)
		if !ok {
			return
		}
		repo, branch = r, b.Name
		if b.WT >= 0 && int(b.WT) < len(r.Worktrees) {
			path = r.Worktrees[b.WT].Path
		}
	default:
		r, ok := w.repoAt(key.repo)
		if !ok {
			return
		}
		repo, path = r, r.Path
	}
	label := "Open"
	if key.isGroup() {
		label = "Expand"
		if w.expanded(key) {
			label = "Collapse"
		}
	}
	m.Item(tr(label)).OnClick(handler(func() { a.activateWorkbenchRow(w, key) }))
	if path != "" && a.openTab != nil {
		m.Submenu(tr("Open in"), func(sub *ui.Menu) {
			sub.Item(tr("Open in new tab")).OnClick(handler(func() { a.openTab(path, openGitOnly) }))
			if a.openEditorTab != nil {
				sub.Item(tr("Open in editor")).OnClick(handler(func() { a.openEditorTab(path) }))
			}
			sub.Item(tr("Open in terminal")).OnClick(handler(func() { a.openTerminalIn(path) }))
			sub.Item(tr(fileManagerName())).OnClick(handler(func() {
				if err := revealInFileManager(path); err != nil {
					a.notify("error", tr("Cannot show this folder"), safeError(err))
				}
			}))
		})
	}
	commit := workbenchRowCommit(w, key)
	if path != "" || branch != "" || commit != "" {
		m.Submenu(tr("Copy"), func(sub *ui.Menu) {
			if path != "" {
				sub.Item(tr("Copy absolute path")).OnClick(handler(func() { a.notifyCopied(services, "path", path) }))
				sub.Item(tr("Copy relative path")).OnClick(handler(func() { a.notifyCopied(services, "path", workbenchShortPath(path)) }))
			}
			if branch != "" {
				sub.Item(tr("Copy branch name")).OnClick(handler(func() { a.notifyCopied(services, "branch name", branch) }))
			}
			if key.kind == wbWorktree && path != "" {
				sub.Item(tr("Copy cd command")).OnClick(handler(func() { a.notifyCopied(services, "command", "cd "+shellQuote(path)) }))
			}
			if commit != "" {
				sub.Item(tr("Copy commit hash")).OnClick(handler(func() { a.notifyCopied(services, "commit hash", commit) }))
			}
		})
	}
	m.Separator()
	id, repoPath, name := repo.ID, repo.Path, repo.DisplayName()
	// What is about the timeline and the groups stays together.
	a.workbenchTimelineMenu(m, []string{repoPath})
	m.Separator()
	m.Submenu(tr("Repository"), func(sub *ui.Menu) {
		pinLabel := "Pin to top"
		if repo.Pinned {
			pinLabel = "Unpin from top"
		}
		sub.Item(tr(pinLabel)).OnClick(handler(func() { a.setWorkbenchPinned(w, []string{repoPath}, !repo.Pinned) }))
		syncItem := func(label string, pull bool) {
			sub.Item(tr(label)).OnClick(handler(func() {
				if r, ok := w.repoAt(id); ok {
					a.syncWorkbenchRepos(w, []*workbench.Repo{r}, pull)
				}
			}))
		}
		syncItem("Fetch", false)
		syncItem("Pull", true)
		sub.Item(tr("Refresh this repository")).OnClick(handler(func() { a.refreshWorkbenchRepo(w, repoPath) }))
		sub.Item(tr("Set nickname")).OnClick(handler(func() { a.openWorkbenchNick(w, id) }))
		sub.Item(tr("Show only this repository")).OnClick(handler(func() {
			w.mem.repoScope = id
			w.search()
		}))
	})
	m.Separator()
	a.workbenchDeleteItems(m, w, key)
	m.Item(tr("Remove from list")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() {
		a.confirmRemoveWorkbenchRepo(w, repoPath, name)
	}))
}

// workbenchPickedMenu is the menu of a checked repository while several are
// checked: only what acts on all of them.
func (a *app) workbenchPickedMenu(m *ui.Menu, w *workbenchState, services uiServices) {
	repos := w.pickedRepos()
	if len(repos) == 0 {
		return
	}
	paths := make([]string, len(repos))
	pinned := true
	for i, r := range repos {
		paths[i] = r.Path
		pinned = pinned && r.Pinned
	}
	a.workbenchTimelineMenu(m, paths)
	m.Item(tr("Copy paths")).OnClick(handler(func() { a.notifyCopied(services, "paths", strings.Join(paths, "\n")) }))
	pinLabel := "Pin to top"
	if pinned {
		pinLabel = "Unpin from top"
	}
	m.Item(tr(pinLabel)).OnClick(handler(func() { a.setWorkbenchPinned(w, paths, !pinned) }))
	m.Item(tr("Fetch selected repositories")).OnClick(handler(func() { a.syncWorkbenchRepos(w, w.pickedRepos(), false) }))
	m.Item(tr("Pull selected repositories")).OnClick(handler(func() { a.syncWorkbenchRepos(w, w.pickedRepos(), true) }))
	m.Item(tr("Refresh selected repositories")).OnClick(handler(func() {
		for _, path := range paths {
			a.refreshWorkbenchRepo(w, path)
		}
	}))
	m.Separator()
	m.Item(tr("Remove from list")).Danger().Disabled(a.confirm != nil).OnClick(handler(func() { a.confirmRemoveWorkbenchRepos(w) }))
}

// workbenchRowCommit is the commit a row stands at, when it has one.
func workbenchRowCommit(w *workbenchState, key workbenchKey) string {
	switch key.kind {
	case wbWorktree:
		if _, wt, ok := w.worktreeAt(key); ok {
			return wt.Head
		}
	}
	return ""
}

// setWorkbenchPinned pins or unpins repositories, by path.
func (a *app) setWorkbenchPinned(w *workbenchState, paths []string, pinned bool) {
	changed := false
	for _, path := range paths {
		if w.config.SetPinned(path, pinned) {
			changed = true
			if i := w.repoIndexByPath(path); i >= 0 {
				w.repos[i].Pinned = pinned
			}
		}
	}
	if !changed {
		return
	}
	a.saveWorkbenchConfig(w)
	w.rebuild()
}

// refreshWorkbenchRepo reads one repository again, with the status of each of
// its worktrees. Nothing is fetched.
func (a *app) refreshWorkbenchRepo(w *workbenchState, path string) {
	if w.sched == nil || w.repoIndexByPath(path) < 0 {
		return
	}
	w.cancelRead("repo:" + path)
	a.queueWorkbenchRepo(path, workbench.PriorityVisible)
	i := w.repoIndexByPath(path)
	for j := range w.repos[i].Worktrees {
		wt := &w.repos[i].Worktrees[j]
		if !wt.Missing && !wt.Bare {
			w.cancelRead("wt:" + wt.Path)
			a.queueWorkbenchStatus(wt.Path, workbench.PriorityVisible)
		}
	}
	a.afterWorkbenchChange(w)
}

// confirmRemoveWorkbenchRepo asks, then forgets the repository; its files stay.
func (a *app) confirmRemoveWorkbenchRepo(w *workbenchState, repoPath, name string) {
	a.askConfirm(confirmRequest{
		title:        "Remove repository",
		message:      w.removalMessage([]string{repoPath}, trf("Remove %s from Workbench?", name)),
		detail:       "The repository and its files will remain on disk.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			if a.workbench == w {
				a.removeWorkbenchPaths(w, []string{repoPath})
			}
		},
	})
}

// workbenchBranchNumbers is what the chosen branch is worth against the default
// branch: how far apart they are and how much it changes. They are read when
// the branch is looked at, so a number may still say it is being read.
func (a *app) workbenchBranchNumbers(d wbInfo) {
	if d.base == "" {
		return
	}
	ui.Text(trf("Compared with %s", d.base)).Style(s.FontWeight(s.Semibold), smallText(1), s.Padding(4, 0, 0, 0))
	row := func(name string, body func()) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr(name)).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted), smallText(1))
			body()
		})
	}
	if d.baseKnown {
		row("Ahead / behind", func() {
			wbDivergence(d.baseAhead, d.baseBehind, trf("%d commits ahead of %s, %d behind", d.baseAhead, d.base, d.baseBehind))
		})
	}
	row("Changed files", func() {
		switch {
		case !d.diffKnown:
			ui.Text("…").Style(s.TextColor(s.Palette.TextMuted))
		case d.diff.bad:
			ui.Text("—").Style(s.TextColor(s.Palette.TextMuted))
		default:
			ui.Text(strconv.Itoa(int(d.diff.size.Files))).Style(s.FontWeight(s.Semibold))
			ui.Text("+"+strconv.Itoa(int(d.diff.size.Added))).Style(smallText(1), s.TextColor(s.Palette.Success))
			ui.Text("−"+strconv.Itoa(int(d.diff.size.Removed))).Style(smallText(1), s.TextColor(s.Palette.Danger))
		}
	})
}

// workbenchRemoteBadge is the short name of a branch's upstream: just the
// remote when the branch has the same name there, which is the usual case.
func workbenchRemoteBadge(b *workbench.Branch) string {
	switch {
	case b.Upstream == "":
		return tr("local only")
	case b.Gone:
		return tr("gone from") + " " + b.Upstream
	}
	remote, name, ok := strings.Cut(b.Upstream, "/")
	if ok && name == b.Name {
		return remote
	}
	return b.Upstream
}

// workbenchHistory lists the changed files of the chosen row. Names only: no
// file is opened and no diff is drawn.
func (a *app) workbenchHistory(d wbInfo) {
	if d.det == nil && d.isBranch && d.base == "" {
		return // the files of a branch are read once the default branch is known
	}
	if d.det == nil {
		// Shown only when the read is slow, so a quick one does not flash it.
		w := a.workbench
		ui.Show(live(func() bool { return a.wbSlowReading(w, &w.slowFiles, w.mem.selected, true) }), func() {
			wbRule()
			ui.Text(tr("Reading changed files…")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	a.workbench.slowFiles.reset()
	det := d.det
	if det.failed && len(det.files.List) == 0 {
		return
	}
	if det.files.Total > 0 {
		wbRule()
		w := a.workbench
		// Uncommitted changes start closed; what a branch changes starts open.
		open := func() bool {
			if v, ok := w.filesOpen[d.isBranch]; ok {
				return v
			}
			return d.isBranch
		}
		header := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 0)).Label(tr("Open or close"))
		header.OnClick(handler(func() {
			if w.filesOpen == nil {
				w.filesOpen = map[bool]bool{}
			}
			w.filesOpen[d.isBranch] = !open()
		}))
		header.Children(func() {
			ui.Icon(live(func() *ui.SVG {
				if open() {
					return chevronDownIcon
				}
				return chevronRightIcon
			})).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(det.filesTitle).Style(s.Grow(1), s.FontWeight(s.Semibold))
			ui.Text(strconv.Itoa(det.files.Total)).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(live(open), func() {
			rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for i, f := range det.files.List {
					dir, name := path.Split(f.Path)
					status := repository.File{Added: f.Status == "A" || f.Status == "?", Deleted: f.Status == "D"}
					row := ui.Row().Tooltip(f.Path).Style(s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 8))
					if i%2 != 0 {
						row.Style(s.Background(s.Palette.Surface))
					}
					row.Children(func() {
						ui.Box().Style(s.Width(22), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), rounded,
							themed(func(t *ui.Theme) s.Attr { return s.Background(statusColor(t, status).Alpha(0.13)) })).Children(func() {
							ui.Text(f.Status).Style(themed(func(t *ui.Theme) s.Attr { return s.TextColor(statusColor(t, status)) }), smallText(2), s.SingleLine(true))
						})
						fileTypeMark(f.Path, 14, nil)
						ui.Text(name).Style(smallText(1), s.SingleLine(true), s.MinWidth(0))
						ui.Text(dir).Style(smallText(2), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
					})
				}
				if more := det.files.Total - len(det.files.List); more > 0 {
					ui.Text(trf("and %d more", more)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8))
				}
			})
		})
	}
}

// fitDetailsTop makes the details as tall as their content, up to 60% of the
// window, until the user drags the divider: a height set by hand is kept.
func (a *app) fitDetailsTop(w *workbenchState, content float32) {
	if w.topHeight != 0 && w.topHeight != w.autoTop {
		return
	}
	limit := ui.Untrack(func() float32 { return ui.Current().Size().Get().Height }) * 0.6
	want := min(max(content+2, 90), max(limit, 160))
	if want-w.topHeight < 1 && w.topHeight-want < 1 {
		return
	}
	a.update(func() {
		if a.workbench == w && (w.topHeight == 0 || w.topHeight == w.autoTop) {
			w.topHeight, w.autoTop = want, want
		}
	})
}

// wbSplitDuration is how long the list and the diff take to ease into place.
func wbSplitDuration() time.Duration {
	if paneCollapseDuration <= 0 {
		return 0
	}
	return 250 * time.Millisecond
}

// easeSplit moves the list's and the diff's shares to the given ones over a
// moment, or at once when motion is off.
func (w *workbenchState) easeSplit(listFrom, listTo, diffFrom, diffTo float32) {
	if wbSplitDuration() <= 0 || w.splitAnim == nil || (listFrom == listTo && diffFrom == diffTo) {
		w.split.active = false
		w.mem.listPercent, w.mem.diffPercent = listTo, diffTo
		return
	}
	w.mem.listPercent, w.mem.diffPercent = listFrom, diffFrom
	w.split = wbSplitMove{true, listFrom, listTo, diffFrom, diffTo}
	w.splitAnim.Jump(0)
	w.splitAnim.Animate(1, ui.Animation{Duration: wbSplitDuration(), Ease: ui.EaseInOut})
}
