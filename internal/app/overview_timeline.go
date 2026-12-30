package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) overviewToolbar(o *overviewState) {
	changed := func() { a.overviewSearchChanged(o) }
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 20, 4), s.NoShrink(true)).Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8), s.Padding(3, 10),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.5))))
		bar.Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
			input := ui.TextInputBase(bind(&o.query)).
				Placeholder(tr("Search message, hash or repository — by:name filters the author")).
				OnChange(handler(changed))
			recordedField(input.Element).Label(tr("Search commits")).Style(s.Height(32), s.Grow(1))
			ui.Show(live(func() bool { return o.newCommitCount() > 0 }), func() {
				flatIconButton("Mark all as read", "Mark all as read", markReviewedIcon, 15, 4, nil,
					func() { a.markOverviewRead(o) }).
					Tooltip(live(func() string { return trf("Mark the %d new commits as read", o.newCommitCount()) }))
			})
			flatToggleIconButton("Only my commits", "Only my commits (by:@me, each repository's own git identity)",
				overviewMineIcon, 15, 4, func() bool { return overviewQueryIsMine(o.query) }, func() {
					o.query = overviewToggleMine(o.query)
					changed()
				})
			flatToggleIconButton("Unpushed commits", "Only commits that are not on the remote yet (is:unpushed)",
				overviewUnpushedIcon, 15, 4, func() bool { return overviewQueryIsUnpushed(o.query) }, func() {
					o.query = overviewToggleUnpushed(o.query)
					changed()
				})
			flatIconButton("Export commits", "Save the loaded commits as a Markdown or CSV file", overviewExportIcon, 15, 4,
				func() bool { return len(o.commits) == 0 }, func() { a.exportOverview(o) })
			ui.Show(live(func() bool { return strings.TrimSpace(o.query) != "" }), func() {
				iconButton("Clear search", "Clear search", closeIcon, nil, func() {
					o.query = ""
					changed()
				})
			})
		})
		ui.Show(live(func() bool { return o.failures() > 0 }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Background(s.Palette.Danger.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.35)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
				Children(func() {
					ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
					ui.Text(live(func() string {
						return trf("%d repositories could not be read — hover them in the list for the reason", o.failures())
					})).Style(smallText(1), s.Grow(1), s.SingleLine(true))
				})
		})
	})
}

func (a *app) overviewEmpty(o *overviewState, kind string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		switch kind {
		case "folder":
			ui.Box().Style(s.Width(56), s.Height(56), cornerRadius(16), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.12))).Children(func() {
				ui.Icon(overviewIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
			})
			ui.Text(tr("Follow your repositories in one place")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			iconTextButton("Choose repositories", "Edit group", folderIcon, true,
				a.openOverviewSetup)
		default:
			ui.Icon(historyIcon).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
			if strings.TrimSpace(o.query) != "" || o.filter != "" {
				ui.Text(tr("No commits match")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(tr("Try a different search, or show all repositories.")).Style(s.TextColor(s.Palette.TextMuted))
				return
			}
			ui.Text(tr("No commits in the selected period")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(tr("Nothing was committed in these repositories in that time.")).Style(s.TextColor(s.Palette.TextMuted))
			if o.period == nil && o.rangeIdx < len(overviewRanges)-1 {
				iconTextButton("Look further back", "Show a longer time range", historyIcon, false, func() {
					o.rangeIdx++
					a.saveOverviewRange()
					a.reloadOverview()
				})
			}
		}
	})
}

// overviewTimeline draws the rows newest first, under a heading per day.
func (a *app) overviewTimeline(o *overviewState) {
	// item is a day's heading, or a commit under it.
	type item struct {
		key     string
		heading bool
		made    time.Time
		count   int
		row     overviewCommit
	}
	items := func() []item {
		trackUI()
		rows := o.visibleCommits()
		counts := make(map[string]int)
		for _, row := range rows {
			counts[time.Unix(row.Commit.UnixTimestamp, 0).Local().Format(time.DateOnly)]++
		}
		var out []item
		day := ""
		for _, row := range rows[:min(len(rows), o.shown)] {
			made := time.Unix(row.Commit.UnixTimestamp, 0).Local()
			if key := made.Format(time.DateOnly); key != day {
				day = key
				out = append(out, item{key: fmt.Sprintf("day:%s:%d", key, counts[key]), heading: true, made: made, count: counts[key]})
			}
			out = append(out, item{key: row.Repo + ":" + row.Commit.Hash, row: row, made: made})
		}
		return out
	}
	scroll := lazyScroll(&o.scroll)
	view := ui.ScrollView().TrackScroll(scroll).Label(tr("Recent commits")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	var content ui.Element
	view.Children(func() {
		content = ui.Column().Style(s.Width(s.Fill), s.Padding(4, 20, 24), s.Gap(4), s.NoShrink(true))
		content.Children(func() {
			ui.For(items, func(i item) string { return i.key }, func(i item) {
				if !i.heading {
					a.overviewRow(o, i.row, i.made)
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(14, 4, 6)).Children(func() {
					ui.Text(overviewDayLabel(i.made, time.Now())).Style(s.FontWeight(s.Bold), smallText(1))
					ui.Text(contributorCountLabel(i.count)).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(live(func() bool { return o.shown >= len(o.visibleCommits()) && o.anyLoading() }), func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(12)).Children(func() {
					ui.Spinner().Label(tr("Reading repositories…"))
				})
			})
		})
	})
	// Near the end, more rows are shown, then more are read. It is asked after
	// each frame, when the list has been laid out.
	ui.AfterFrame(safeEvent0(func() {
		port, all := view.Bounds(), content.Bounds()
		if port.H <= 0 || all.Y+all.H > port.Y+port.H+96 {
			return
		}
		switch {
		case o.shown < len(o.visibleCommits()):
			o.shown += overviewPageRows
			redraw()
		case o.canLoadMore() && !o.anyLoading():
			a.readOverviewPages(o, false)
			redraw()
		}
	}))
}

func (a *app) overviewRow(o *overviewState, row overviewCommit, made time.Time) {
	type shape struct {
		expanded, loading, fresh bool
		name, body, err          string
		files, shared, linked    int
		color                    s.Color
	}
	detail := func() *overviewCommitDetail {
		d := o.detail
		if d == nil || d.row.Repo != row.Repo || d.row.Commit.Hash != row.Commit.Hash {
			return nil
		}
		return d
	}
	card := ui.Column().Style(s.Width(s.Fill), s.NoShrink(true))
	if w := a.workbench; w != nil {
		card.PopoverMenu(safeEvent(func(m *ui.Menu) {
			m.Item(tr("View diff")).OnClick(handler(func() { a.openWorkbenchDiffAt(w, row.Repo, row.Commit) }))
			m.Item(tr("Reveal in Workbench")).OnClick(handler(func() { a.showRepositories(row.Repo) }))
		}))
	}
	card.Children(func() {
		ui.DynamicOn(live(func() shape {
			now := shape{color: o.repoColor(row.Repo), fresh: o.seenBefore > 0 && row.Commit.UnixTimestamp > o.seenBefore}
			for _, repo := range o.followed() {
				if repo.Path == row.Repo {
					now.name = repo.displayName()
				}
			}
			if row.MR != "" {
				now.shared = o.mrCounts[row.MR]
			}
			if row.Issue != "" {
				now.linked = len(o.issueRepos[row.Issue])
			}
			if d := detail(); d != nil {
				now.expanded, now.loading, now.body, now.err, now.files = true, d.loading, d.body, d.err, len(d.files)
			}
			return now
		}), func(now shape) {
			a.overviewCommitHeading(o, row, now.name, made, now.expanded)
			if now.expanded {
				a.overviewCommitPreview(o, detail(), made)
			}
		})
	})
}

func (a *app) overviewCommitHeading(o *overviewState, row overviewCommit, name string, made time.Time, expanded bool) {
	commit := row.Commit
	color := o.repoColor(row.Repo)
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	line := navButtonBase().Label(name + " " + commit.ShortHash + " " + commit.Subject).
		Expanded(expanded).Tooltip(commit.Subject).OnClick(handler(func() { a.toggleOverviewCommit(row) }))
	// At rest a row wears a faint wash and hairline, so on a white card the
	// rows read as a list of items rather than loose text.
	line.Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Padding(8, 10), rounded,
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.25)), themed(func(t *ui.Theme) s.Attr {
			if expanded {
				return s.Background(t.SurfaceHover)
			}
			return s.Of(s.Background(overviewRowResting(t)), s.Hover(s.Background(t.SurfaceHover)))
		}))
	chip := func(text, tip string) {
		ui.Row().Tooltip(tip).Style(s.Padding(1, 6), rounded, s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
			ui.Text(text).Style(smallText(2), s.TextColor(s.Palette.Accent), s.SingleLine(true))
		})
	}
	line.Children(func() {
		muted := s.Of(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.NoShrink(true), s.Background(color))
		ui.Text(made.Format("15:04")).Style(muted, s.Width(40))
		ui.Row().Style(s.Width(132), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.MaxWidth(132), s.Padding(2, 8), rounded, s.Background(color.Alpha(0.16))).Children(func() {
				ui.Text(name).Style(smallText(1), s.SingleLine(true))
			})
		})
		ui.Text(commit.ShortHash).Style(muted, s.Width(64))
		if o.seenBefore > 0 && commit.UnixTimestamp > o.seenBefore {
			ui.Row().Tooltip(tr("New since you last opened this timeline")).
				Style(s.Padding(0, 6), s.NoShrink(true), rounded, s.Background(s.Palette.Accent.Alpha(0.18))).Children(func() {
				ui.Text(tr("New")).Style(smallText(3), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			})
		}
		ui.Text(commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if shared := o.mrCounts[row.MR]; row.MR != "" && shared > 1 {
			chip(overviewCount(row.MR, shared), trf("Merge request %s has %d commits here", row.MR, shared))
		}
		if linked := len(o.issueRepos[row.Issue]); row.Issue != "" && linked > 1 {
			chip(trf("%d repos", linked), trf("Issue %s appears in %d repositories", row.Issue, linked))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), cornerRadius(10), s.Align(s.Center), s.Justify(s.Center),
				s.Background(overviewHashColor(commit.AuthorEmail+commit.AuthorName).Alpha(0.22))).Children(func() {
				ui.Text(overviewInitial(commit.AuthorName, commit.AuthorEmail)).Style(smallText(3), s.FontWeight(s.Bold))
			})
			ui.Text(authorLabel(commit.AuthorName, commit.AuthorEmail)).Style(muted, s.MaxWidth(120))
		})
		glyph, tone := chevronRightIcon, s.Palette.TextMuted.Alpha(0.4)
		if expanded {
			glyph, tone = chevronDownIcon, s.Palette.Text
		}
		ui.Icon(glyph).Style(s.FontSize(13), s.TextColor(tone))
	})
}

func (a *app) saveOverviewRepoName(o *overviewState) {
	def := o.cur()
	if def == nil || o.rename.Path == "" {
		return
	}
	// Two repositories in one Overview must not read the same in the sidebar
	// and the timeline pills.
	want := strings.TrimSpace(o.rename.Name)
	if want == "" {
		want = repoName(o.rename.Path)
	}
	for _, repo := range def.Repos {
		if repo.Path != o.rename.Path && strings.EqualFold(repo.displayName(), want) {
			o.renameErr = trf("Another repository in this group is already named \"%s\".", want)
			return
		}
	}
	o.renameErr = ""
	// Copy the draft before persisting so a failed save leaves the visible name intact.
	target := *def
	target.Repos = append([]overviewRepo(nil), target.Repos...)
	for i := range target.Repos {
		if target.Repos[i].Path != o.rename.Path {
			continue
		}
		target.Repos[i].Name = recentNameForStorage(o.rename.Path, o.rename.Name)
		saved, err := saveOverviewDef(a.dataDir(), target, false)
		if err != nil {
			o.renameErr = safeError(err)
			return
		}
		o.config = saved
		o.rename = overviewRepo{}
		if o.searching() {
			a.reloadOverview()
		}
		return
	}
}

func (a *app) overviewRenameModal(o *overviewState) {
	closeModal := func() { o.rename = overviewRepo{} }
	save := func() { a.saveOverviewRepoName(o) }
	modalOverlay(func() bool { return o.rename.Path != "" }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Rename repository"))
			panel.Style(s.Width(420), s.MaxWidth(s.Percent(94)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Text(tr("Rename repository")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				input := textInput(bind(&o.rename.Name)).Placeholder(repoName(o.rename.Path)).OnSubmit(handler(save))
				recordedField(input.Element).Label(tr("Repository name")).AutoFocus()
				ui.Show(live(func() bool { return o.renameErr != "" }), func() {
					ui.Text(live(func() string { return o.renameErr })).Style(s.TextColor(s.Palette.Danger))
				})
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeModal))
					navPrimaryButton(tr("Save")).OnClick(handler(save))
				})
			})
		})
	})
}

// ---- Setup dialog ----------------------------------------------------------

func (a *app) overviewSetupModal(o *overviewState) {
	setup := &o.setup
	modalOverlay(func() bool { return setup.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("overview/setup-close", "Escape", tr("Close")), a.closeOverviewSetup)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Choose repositories"))
			panel.Style(s.Width(640), s.Height(580), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(a.closeOverviewSetup))
			panel.Children(func() { a.overviewSetupForm(o) })
		})
	})
}

func (a *app) overviewSetupForm(o *overviewState) {
	setup := &o.setup
	isNew := setup.isNew
	title, confirmLabel := tr("Edit group"), tr("Save")
	if isNew {
		title, confirmLabel = tr("New group"), tr("Create")
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			ui.Icon(overviewIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(tr("The group is shared by Repositories and Timeline.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton("Close", "Close (Esc)", closeIcon, nil, a.closeOverviewSetup)
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(tr("Name")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1))
		field := ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Padding(3, 12), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }),
			s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.5))))
		field.Children(func() {
			input := ui.TextInputBase(bind(&setup.name)).Placeholder(tr("For example: Backend services")).
				OnSubmit(handler(func() {
					if o.selectedCount() > 0 {
						a.applyOverviewSetup()
					}
				}))
			name := recordedField(input.Element).Label(tr("Group name")).Style(s.Height(30), s.Grow(1))
			if isNew {
				name.AutoFocus()
			}
		})
	})
	ui.ScrollView().Label(tr("Repositories to follow")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		// Keep the rows clear of the floating scroll bar.
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t)+8, 0, 0) })).Children(func() {
			ui.Show(live(func() bool { return setup.resolving }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text(tr("Reading repositories…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				local, remote := a.followableRecents()
				a.overviewSetupRecents(o, local, remote)
				a.overviewSetupCustom(o)
			})
		})
	})
	ui.Show(live(func() bool { return setup.err != "" }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Background(s.Palette.Danger.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.4)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
			Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
				ui.Text(live(func() string { return setup.err })).Style(s.Grow(1), smallText(1))
			})
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		iconTextButtonState("Add folder", "Add a repository that is not in the recent list", initRepoIcon,
			false, func() bool { return setup.checking || setup.resolving }, a.addOverviewFolder)
		ui.Show(live(func() bool { return setup.checking }), func() { ui.Spinner().Label(tr("Checking folder…")) })
		ui.Text(live(func() string { return trf("%d selected", o.selectedCount()) })).
			Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.Padding(0, 0, 0, 6))
		dialogSecondaryButton(tr("Cancel")).Label(tr("Cancel")).OnClick(handler(a.closeOverviewSetup))
		navPrimaryButton(confirmLabel).Label(confirmLabel).Tooltip(tr("Read the selected repositories")).
			Disabled(live(func() bool { return setup.resolving || o.selectedCount() == 0 })).
			OnClick(handler(a.applyOverviewSetup))
	})
}

func (a *app) overviewSetupRecents(o *overviewState, local, remote []recentRepository) {
	setup := &o.setup
	// One checkbox over the rows' own, in the same column: ticked when every
	// recent repository is followed, and a click ticks or clears them all.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(0, 10)).Children(func() {
		all := bindFunc(func() bool {
			for _, repo := range local {
				if !setup.selected[repo.Path] {
					return false
				}
			}
			return len(local) > 0
		}, func(on bool) {
			if !on {
				setup.selected = map[string]bool{}
				return
			}
			for _, repo := range local {
				setup.selected[repo.Path] = true
			}
		})
		recordedInput(ui.Checkbox(all, "")).Label(tr("Select all recent repositories")).Disabled(len(local) == 0)
		ui.Text(tr("Recent repositories")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
	})
	if len(local) == 0 {
		ui.Text(tr("No recent repositories yet. Use Add folder… to pick one.")).Style(s.TextColor(s.Palette.TextMuted))
	}
	for _, repo := range local {
		path := repo.Path
		checked := func() bool { trackUI(); return setup.selected[path] }
		name := setup.names[path]
		if name == "" {
			name = repo.displayName()
		}
		row := navButtonBase().Label(name).Tooltip(path).OnClick(handler(func() { setup.selected[path] = !setup.selected[path] }))
		row.Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(8, 10), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
				if checked() {
					return s.Background(s.Palette.Accent.Alpha(0.08))
				}
				return s.Hover(s.Background(s.Palette.SurfaceHover))
			}))
		row.Children(func() {
			value := bindFunc(func() bool { return setup.selected[path] }, func(on bool) { setup.selected[path] = on })
			recordedInput(ui.Checkbox(value, "")).Label(tr("Follow") + " " + name)
			ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.Background(overviewRepoColor(path)))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if repo.Branch != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Icon(branchIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(repo.Branch).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.MaxWidth(120), s.SingleLine(true))
				})
			}
		})
	}
	if len(remote) > 0 {
		ui.Text(trf("%d SSH workspaces are not supported by Workbench yet", len(remote))).
			Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.Padding(4, 2))
	}
}

func (a *app) overviewSetupCustom(o *overviewState) {
	setup := &o.setup
	ui.Show(live(func() bool { return len(setup.custom) > 0 }), func() {
		ui.Text(tr("Added folders")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(10, 0, 0))
		ui.For(func() []string { trackUI(); return slices.Clone(setup.custom) }, func(path string) string { return path }, func(path string) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), s.NoShrink(true),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.Background(overviewRepoColor(path)))
				ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(repoName(path)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
				iconButton("Remove "+repoName(path), "Stop following this folder", closeIcon, nil, func() {
					setup.custom = slices.DeleteFunc(slices.Clone(setup.custom), func(other string) bool { return other == path })
				})
			})
		})
	})
}

// Icons that say what the search-bar buttons do: a person marked as "me", a
// cloud crossed out for "not on the remote", and a document with an arrow out.
var (
	overviewMineIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="6.2" cy="5" r="2.4"/><path d="M1.8 13.4c.4-2.4 2.2-3.8 4.4-3.8s4 1.4 4.4 3.8"/><path d="m10.6 6.6 1.6 1.6 2.8-3"/></svg>`))
	overviewUnpushedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.4 12.4h6.6a2.6 2.6 0 0 0 .5-5.1 3.7 3.7 0 0 0-7.1-.9 2.9 2.9 0 0 0 0 6z"/><path d="M2.2 2.2l11.6 11.6"/></svg>`))
	overviewExportIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9.2 1.8H4.4a1 1 0 0 0-1 1v10.4a1 1 0 0 0 1 1h7.2a1 1 0 0 0 1-1V5.4z"/><path d="M9.2 1.8v3.6h3.6"/><path d="M8 7.6v4.2"/><path d="m6.2 10.2 1.8 1.8 1.8-1.8"/></svg>`))
)

// overviewRowResting is the fill of a commit row that is neither hovered nor
// open: a step off the card's own color in either theme.
func overviewRowResting(theme *ui.Theme) s.Color {
	if theme.Dark {
		return theme.Background.Mix(s.RGBA(1, 1, 1, 1), 0.02)
	}
	return theme.Background.Mix(black, 0.012)
}
