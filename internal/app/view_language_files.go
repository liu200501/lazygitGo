package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const languageRowHeight = 32

func (a *app) languageFilesModal() {
	state := &a.languageFiles
	modalOverlay(func() bool { return state.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("languages/close", "Escape", tr("Close a dialog or cancel the current step")), a.closeLanguageFiles)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Languages")).Style(s.Width(980), s.Height(700),
				s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), cockpitRadius(4))
			panel.OnPressOutside(handler(a.closeLanguageFiles))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.Icon(fileCodeIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(tr("Languages")).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(live(a.languageFilesSummary)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
					})
					iconButton("Close the languages", "Escape", closeIcon, nil, a.closeLanguageFiles)
				})
				input := searchField(bindFunc(func() string { return state.query.filter }, func(text string) {
					a.askLanguageFiles(func(query *languageQuery) { query.filter = text })
				})).Placeholder(tr("Search folders and files, such as src/app"))
				recordedField(input.Element).Label(tr("Search folders and files")).Style(s.Width(s.Fill), s.NoShrink(true))
				input.AutoFocus(ui.FocusOptions{Silent: true})
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
					segmentedChoice("What is listed", []string{"Folders", "Files"}, func() int { return state.query.list },
						func(i int) { a.askLanguageFiles(func(query *languageQuery) { query.list = i }) })
					segmentedChoice("Tests", []string{"All code", "Without tests", "Only tests"}, func() int { return state.query.tests },
						func(i int) { a.askLanguageFiles(func(query *languageQuery) { query.tests = i }) })
					ui.Spacer()
					segmentedChoice("Count in", []string{"Lines", "Size", "File count"}, a.languageMeasure,
						func(i int) { a.askLanguageFiles(func(query *languageQuery) { query.measure = i }) })
				})
				type readState struct {
					ready bool
					err   string
				}
				ui.DynamicOn(live(func() readState { return readState{state.index != nil, state.err} }), func(read readState) {
					switch {
					case read.err != "":
						ui.Column().Style(s.Grow(1), s.Gap(6), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
							ui.Text(tr("Could not read the languages")).Style(s.FontWeight(s.Bold))
							ui.Text(read.err).Style(s.TextColor(s.Palette.Danger), smallText(1))
						})
					case !read.ready:
						cockpitLoading(tr("Reading the files…"), 200)
					default:
						ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(16)).Children(func() {
							a.languageFilter()
							ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(6)).Children(func() {
								a.languageFolderTrail()
								ui.DynamicOn(live(func() uint64 { return state.shown }), func(uint64) { a.languageEntries() })
							})
						})
					}
				})
				ui.Text(live(func() string {
					if state.index != nil && state.index.LinesError != nil {
						return tr("The lines could not be counted, so sizes are shown.")
					}
					return tr("Counts the last commit, with comments and blank lines. Folders such as vendor and node_modules are left out.")
				})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.NoShrink(true))
			})
		})
	})
}

// languageFilesSummary is what is shown, in numbers.
func (a *app) languageFilesSummary() string {
	state := &a.languageFiles
	if state.index == nil {
		return ""
	}
	total := state.answer.Total
	parts := []string{trf("%s files", groupedNumber(total.Files)), formatBytes(total.Bytes)}
	if state.index.LinesError == nil {
		parts = append([]string{trf("%s lines", groupedNumber(total.Lines))}, parts...)
	}
	return strings.Join(parts, " · ")
}

// amountText writes an amount in what the dialog counts in.
func amountText(amount languageAmount, measure int) string {
	if measure == measureSize {
		return formatBytes(amount.Bytes)
	}
	return groupedNumber(int(amount.in(measure)))
}

// amountTip has all there is to say of an amount.
func (a *app) amountTip(name string, amount languageAmount) string {
	parts := []string{name}
	if a.languageFiles.index != nil && a.languageFiles.index.LinesError == nil {
		parts = append(parts, trf("%s lines", groupedNumber(amount.Lines)))
	}
	return strings.Join(append(parts, trf("%s files", groupedNumber(amount.Files)), formatBytes(amount.Bytes)), " · ")
}

// languageFilter lists the languages, any of which can be picked. It is made
// again only when what it says changes, so picking one keeps the focus on it.
func (a *app) languageFilter() {
	state := &a.languageFiles
	ui.Column().Style(s.Width(250), s.NoShrink(true), s.Height(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(tr("Filter by language")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Show(live(func() bool { return len(state.query.languages) > 0 }), func() {
				smallTextButton(navButton(tr("Clear"))).Label(tr("Show all languages")).OnClick(handler(func() {
					a.askLanguageFiles(func(query *languageQuery) { clear(query.languages) })
				}))
			})
		})
		ui.ScrollView().Label(tr("Filter by language")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			type listState struct {
				version uint64
				measure int
			}
			ui.DynamicOn(live(func() listState { return listState{state.languages, a.languageMeasure()} }), func(shown listState) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.Padding(0, 8, 0, 0)).Children(func() {
					scope := state.answer.Scope.in(shown.measure)
					for _, language := range state.answer.Languages {
						a.languageFilterRow(language, shown.measure, scope)
					}
				})
			})
		})
	})
}

func (a *app) languageFilterRow(language languageCount, measure int, scope int64) {
	state := &a.languageFiles
	picked := live(func() bool { return state.query.languages[language.Name] })
	button := navButtonBase().Role(ui.RoleCheckBox).Checked(picked).Label(language.Name).
		Tooltip(a.amountTip(language.Name, language.languageAmount))
	button.Style(s.Width(s.Fill), s.MinWidth(0), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.NoShrink(true), cockpitRadius(0),
		restyled(func(*ui.Theme) s.Attr {
			switch {
			case picked():
				return s.Of(s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Text))
			case len(state.query.languages) > 0:
				return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
		}))
	button.OnClick(handler(func() { a.toggleLanguageFilter(language.Name) }))
	button.Children(func() {
		languageDot(language.Name)
		ui.Text(language.Name).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		ui.Text(amountText(language.languageAmount, measure)).Style(smallText(1), s.SingleLine(true), s.NoShrink(true))
		ui.Text(languagePercent(language.in(measure), scope)).Style(s.Width(46), s.TextAlign(s.End), smallText(1),
			s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
	})
}

func languageDot(name string) {
	ui.Box().Style(s.Width(9), s.Height(9), cornerRadius(5), s.NoShrink(true), s.Background(languageColor(name)))
}

// languageFolderTrail is the way back out of the folder shown.
func (a *app) languageFolderTrail() {
	state := &a.languageFiles
	ui.DynamicOn(live(func() string { return state.query.folder }), func(folder string) {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(26), s.Align(s.Center), s.Gap(2), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
			step := func(name, path string, last bool) {
				button := smallTextButton(navButtonBase()).Label(name).Style(s.Padding(2, 6), s.MinWidth(0), cockpitRadius(0),
					s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
				if last {
					button.Style(s.FontWeight(s.Bold))
				}
				button.OnClick(handler(func() { a.askLanguageFiles(func(query *languageQuery) { query.folder = path }) }))
				button.Children(func() { ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)) })
			}
			step(repoName(a.snapshot.Root), "", folder == "")
			for end := range len(folder) + 1 {
				if folder == "" || end < len(folder) && folder[end] != '/' {
					continue
				}
				path := folder[:end]
				ui.Icon(chevronRightIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				step(path[strings.LastIndex(path, "/")+1:], path, end == len(folder))
			}
		})
	})
}

func (a *app) languageEntries() {
	state := &a.languageFiles
	entries, measure, total := state.answer.Entries, a.languageMeasure(), state.answer.Total
	if len(entries) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Text(tr("No source files found")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	// One file is one file: its lines say more.
	if measure == measureFiles && state.query.list == listFiles {
		if measure = measureLines; state.index.LinesError != nil {
			measure = measureSize
		}
	}
	most := entries[0].in(measure)
	// Only the rows in sight are made, however many files there are.
	ui.List(entries, func(entry languageEntry) string { return entry.Path }, func(entry languageEntry, _ ui.ListRow) {
		a.languageEntryRow(entry, measure, most, total.in(measure))
	}).RowHeight(languageRowHeight).Label(tr("Folders and files")).Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.MinHeight(0))
}

func (a *app) languageEntryRow(entry languageEntry, measure int, most, total int64) {
	row := navButtonBase().Label(entry.Name).Tooltip(a.amountTip(entry.Path, entry.languageAmount))
	row.Style(s.Width(s.Fill), s.MinWidth(0), s.Height(languageRowHeight), s.Gap(9), s.Padding(0, 8), s.Align(s.Center),
		s.Overflow(s.Clip), cockpitRadius(0), s.Background(s.Transparent), s.Hover(s.Background(s.Palette.SurfaceHover)))
	row.OnClick(handler(func() { a.openLanguageEntry(entry) }))
	row.Children(func() {
		ui.Box().Style(s.Width(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if entry.Folder {
				ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
			} else {
				languageDot(entry.Language)
			}
		})
		dir, name := "", entry.Name
		if cut := strings.LastIndex(name, "/"); cut >= 0 {
			dir, name = name[:cut], name[cut+1:]
		}
		ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
			ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			if dir != "" {
				ui.Text(dir).Style(s.SingleLine(true), s.Ellipsis("…"), s.Width(0), s.Grow(1), s.MinWidth(40), smallText(1), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Box().Style(s.Width(130), s.Height(8), s.NoShrink(true)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			if most <= 0 {
				return
			}
			draw := func(x, w float32, name string) {
				p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, languageColor(name), 0)
			}
			if !entry.Folder {
				draw(r.X, max(r.W*float32(entry.in(measure))/float32(most), 1), entry.Language)
				return
			}
			x := r.X
			for i, part := range entry.Languages {
				w := r.W * float32(part.in(measure)) / float32(most)
				if i == 0 {
					w = max(w, 1)
				}
				draw(x, w, part.Name)
				x += w
			}
		}))
		ui.Text(amountText(entry.languageAmount, measure)).Style(s.Width(76), s.TextAlign(s.End), s.SingleLine(true), s.NoShrink(true))
		ui.Text(languagePercent(entry.in(measure), total)).Style(s.Width(50), s.TextAlign(s.End), smallText(1),
			s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
	})
}
