package app

import (
	"fmt"
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// resourceUsageText is what the status bar says: the app's processor share of
// the whole machine and its memory, averaged over the last few seconds.
func resourceUsageText(s resourceSnapshot) string {
	memory := formatBytes(int64(s.RSSBytes))
	if !s.HaveCPU {
		return tr("RAM") + " " + memory
	}
	return fmt.Sprintf("%s %s · %s %s", tr("CPU"), cpuPercentText(s.CPUPercent), tr("RAM"), memory)
}

func cpuPercentText(percent float64) string { return fmt.Sprintf("%.0f%%", percent) }

// resourceUsageView is the readout at the left of the status bar's buttons. A
// right click on it offers to hide it; the bar's own menu brings it back.
func (a *app) resourceUsageView() {
	a.resourceReadout(func() bool { return a.statusActionVisible("resource-usage") }, func() {
		a.settings.HiddenStatusActions = setToolbarActionVisible(a.settings.HiddenStatusActions, statusToolbarActions, "resource-usage", false)
	})
}

// cardUsageShown says the card beside the terminals has the readout too, which
// is shown and hidden apart from that of the status bar.
func (a *app) cardUsageShown() bool { return a.onCard != nil && !a.settings.CardUsageHidden }

// cardUsageItem shows or hides it from the menu of the bar under the card.
func (a *app) cardUsageItem(m *ui.Menu) {
	hidden := a.settings.CardUsageHidden
	m.Item(tr("CPU and memory usage")).Checked(!hidden).OnClick(handler(func() {
		a.settings.CardUsageHidden = !hidden
		a.settingsChanged()
	}))
}

// resourceReadout is the readout where visible says so. hide takes it away.
func (a *app) resourceReadout(visible func() bool, hide func()) {
	ui.Show(liveBool(func() bool { return resourceUsage.Get() != nil && visible() }), func() {
		read := func() resourceSnapshot {
			var shown resourceSnapshot
			if snapshot := resourceUsage.Get(); snapshot != nil {
				shown = *snapshot
			}
			// While the panel is open its measurement is the newer one, and
			// the two must not disagree.
			if state := &a.memoryDetails; state.open && state.data != nil {
				shown.RSSBytes = state.data.Held
			}
			return shown
		}
		text := live(func() string { return resourceUsageText(read()) })
		item := navButtonBase().Style(s.Align(s.Center), s.Padding(2, 6), s.Hover(s.Background(s.Palette.SurfaceHover)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Label(text)
		// Only a click opens the memory details; hovering the readout, like a
		// tooltip, does nothing.
		item.OnClick(handler(func() {
			if a.memoryDetails.open {
				a.memoryDetails.open = false
			} else {
				a.openMemoryDetails()
			}
		}))
		item.HasPopup(ui.PopupDialog).Expanded(liveBool(func() bool { return a.memoryDetails.open }))
		item.PopoverMenu(safeEvent(func(m *ui.Menu) {
			m.Item(tr("Hide CPU and memory usage")).OnClick(handler(func() {
				hide()
				a.memoryDetails.open = false
				a.settingsChanged()
			}))
		}))
		item.Children(func() {
			ui.Text(text).Style(s.SingleLine(true), restyled(func(t *ui.Theme) s.Attr {
				// Past half of what the app lets itself use, the numbers turn
				// to a warning.
				color := t.Text
				snapshot := read()
				if snapshot.HaveCPU && snapshot.CPUPercent >= 100*resourceCPUShare ||
					snapshot.TotalBytes > 0 && float64(snapshot.RSSBytes) >= resourceMemoryShare*float64(snapshot.TotalBytes) {
					color = t.Warning
				}
				return s.Of(s.FontSize(t.FontSize-1), s.TextColor(color))
			}))
		})
		// A press in the dialog over the panel is no press beside the panel.
		opened := bindFunc(func() bool { return a.memoryDetails.open }, func(open bool) {
			if open || !a.memoryDetails.terminals {
				a.memoryDetails.open = open
			}
		})
		ui.Popover(item, opened, func(panel ui.Element) {
			panel.Children(a.memoryDetailsPanel)
		})
	})
}

// memoryDetailsPanel says where the memory is: the system's total for the app
// and the parts that add up to it. Its figures change as they are measured
// again.
func (a *app) memoryDetailsPanel() {
	state := &a.memoryDetails
	muted := s.TextColor(s.Palette.TextMuted)
	bold := s.FontWeight(s.Bold)
	// info is the mark that says what a figure is when pointed at.
	info := func(about string) {
		if about == "" {
			return
		}
		ui.Row().Style(s.Shrink(0)).Label(about).Tooltip(about).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(13), muted)
		})
	}
	row := func(label string, value func() uint64, about string, attrs ...s.Attr) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Style(attrs...).Children(func() {
			ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(label).Style(s.Shrink(1), s.MinWidth(0))
				info(about)
			})
			ui.Text(live(func() string { return formatBytes(int64(value())) })).Style(bold)
		})
	}
	ui.Column().Style(s.Width(420), s.Gap(8), s.Padding(12)).Role(ui.RoleDialog).Label(tr("Memory details")).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Memory details")).Style(bold, themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 1) }), s.Grow(1))
			// Only the first measurement shows a spinner. Later ones run under
			// the figures already on screen, which just change.
			ui.Show(liveBool(func() bool { return state.loading && state.data == nil }), func() {
				ui.Spinner().Label(tr("Measuring…"))
			})
			iconButton("Close", "Escape", closeIcon, nil, func() { a.memoryDetails.open = false })
		})
		ui.Show(liveBool(func() bool { return state.data == nil }), func() {
			ui.Text(tr("Measuring…")).Style(muted)
		}, func() {
			held := func(read func() uint64) func() uint64 {
				return func() uint64 {
					if state.data == nil {
						return 0
					}
					return read()
				}
			}
			// group heads the figures of one kind of memory with their sum. On a
			// Mac all of it is system memory: Apple silicon has no separate video
			// memory.
			group := func(label, about string, value func() uint64) {
				ui.Divider()
				row(label, held(value), about, bold)
			}
			libraries := tr("Code and data of the system, its drivers and the libraries the app uses.")
			if runtime.GOOS == "darwin" {
				libraries = tr("Code and data of macOS and the libraries the app uses.")
			}
			inStatusBar := tr("The system total without the graphics driver.")
			if separateVideoMemory {
				inStatusBar = tr("The app's part of the computer's memory, without the graphics card's.")
			}
			sub := []s.Attr{s.PaddingLeft(12), muted}
			group(tr("CPU memory"), "", func() uint64 { return state.data.Total() - state.data.GPU() })
			row(tr("Go heap"), held(func() uint64 { return state.data.GoHeap }), tr("The app's own memory: files, commits, diffs and caches."), sub...)
			row(tr("System libraries and other"), held(func() uint64 { return state.data.Other() }), libraries, sub...)
			ui.Show(liveBool(func() bool { return state.data != nil && state.data.GPU() > 0 }), func() {
				if separateVideoMemory {
					group(tr("GPU memory"), tr("Held on the graphics card to draw the window, apart from the computer's memory."), func() uint64 { return state.data.GPU() })
					return
				}
				group(tr("GPU memory"), tr("Held in the computer's own memory: Apple chips have no separate video memory."), func() uint64 { return state.data.GPU() })
				row(tr("Window buffers"), held(func() uint64 { return state.data.WindowBuffers }), tr("The picture of the window. It grows with the window's size."), sub...)
				row(tr("Graphics driver"), held(func() uint64 { return state.data.GraphicsDriver }), tr("Apple's driver. About 100 MB while the window is drawing, freed a few seconds after."), sub...)
			})
			ui.Divider()
			row(tr("Total"), held(func() uint64 { return state.data.Total() }), "", bold)
			row(tr("Shown in the status bar"), held(func() uint64 { return state.data.Held }), inStatusBar, muted)
			ui.Show(liveBool(func() bool { return state.data != nil && state.data.LanguageServers > 0 }), func() {
				line := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(2, 0)).
					Label(tr("Language servers (not counted above)")).
					Tooltip(tr("Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.")).
					OnClick(handler(func() {
						a.memoryDetails.open = false
						a.confirmStopLanguageServers()
					}))
				line.Children(func() {
					ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(languageServerOnlineIcon).Style(s.FontSize(14), muted)
						ui.Text(tr("Language servers (not counted above)")).Style(s.Shrink(1), s.MinWidth(0), muted, s.Underline(true))
					})
					ui.Text(live(func() string {
						if state.data == nil {
							return ""
						}
						return formatBytes(int64(state.data.LanguageServers))
					})).Style(bold)
				})
			})
			a.terminalsUsePart(info)
			ui.Show(liveBool(func() bool { return a.code.searchIndex.progress.Building() }), func() {
				ui.Divider()
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(tr("Search index build (temporary)")).Style(bold)
					info(tr("Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears."))
				})
				row(tr("Held by the build"), held(func() uint64 { return state.data.IndexBuild }), tr("What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap."), muted)
				ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Text(tr("Files processed")).Style(s.Grow(1), muted)
					ui.Text(live(func() string {
						progress := a.code.searchIndex.progress
						if !progress.Building() {
							return ""
						}
						return fmt.Sprintf("%d / %d", progress.Done.Load(), progress.Total.Load())
					})).Style(bold)
				})
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(tr("Status bar refresh")).Style(s.Shrink(1), s.MinWidth(0), muted)
					info(tr("Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held."))
				})
				choice := bindFunc(func() int {
					if a.settings.ResourceRefresh == resourceRefreshLive {
						return 1
					}
					return 0
				}, func(v int) {
					a.settings.ResourceRefresh = []string{resourceFollowsActivity, resourceRefreshLive}[v]
					a.settingsChanged()
				})
				ui.Segmented(choice, tr("Follow activity"), tr("Live")).Label(tr("Status bar refresh"))
			})
		})
	})
}

// terminalsUseShown is how many terminals the panel has room for. The others are
// in a dialog.
const terminalsUseShown = 5

// panelRows are the terminals the panel lists, how many it leaves out, and the
// process that keeps them, which is always there.
func (l *terminalsLoad) panelRows() (rows []terminalLoad, more int, host []terminalLoad) {
	if l == nil {
		return nil, 0, nil
	}
	rows = l.Rows
	if last := len(rows) - 1; last >= 0 && rows[last].Key == terminalsHostKey {
		rows, host = rows[:last], rows[last:]
	}
	// The line that leads to the others takes the room of one.
	if len(rows) > terminalsUseShown+1 {
		rows, more = rows[:terminalsUseShown], len(rows)-terminalsUseShown
	}
	return rows, more, host
}

func (a *app) terminalsUse() *terminalsLoad {
	if data := a.memoryDetails.data; data != nil {
		return data.Terminals
	}
	return nil
}

func (a *app) terminalsUseTotal() string {
	if shown := a.terminalsUse(); shown != nil {
		return resourceUsageText(resourceSnapshot{CPUPercent: shown.Total.CPUPercent, HaveCPU: shown.Total.HaveCPU, RSSBytes: shown.Total.Memory})
	}
	return ""
}

func terminalsUseRows(rows func() []terminalLoad) {
	ui.For(live(rows), func(row terminalLoad) string { return row.Key }, func(row terminalLoad) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			// A tip takes the first Escape, so only a name that is cut has one.
			ui.Text(row.Name).TooltipTruncated().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
			ui.Text(row.text()).Style(s.Shrink(0), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// terminalsUsePart lists what runs in the terminals, which is not the app's own.
func (a *app) terminalsUsePart(info func(string)) {
	ui.Show(liveBool(func() bool { return a.terminalsUse() != nil }), func() {
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(tr("Terminals (not counted above)")).Style(s.Shrink(1), s.MinWidth(0), s.FontWeight(s.Bold))
				info(tr("What the shells and the programs in them use. It belongs to them, not to the app, and is left out of the status bar. CPU is the share of the whole computer."))
			})
			ui.Text(live(a.terminalsUseTotal)).Style(s.FontWeight(s.Bold), s.Shrink(0))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingLeft(12), s.PaddingRight(8)).Children(func() {
			terminalsUseRows(func() []terminalLoad { rows, _, _ := a.terminalsUse().panelRows(); return rows })
			more := func() int { _, more, _ := a.terminalsUse().panelRows(); return more }
			ui.Show(liveBool(func() bool { return more() > 0 }), func() {
				navButtonBase().Style(s.AlignSelf(s.Start)).Tooltip(tr("Show all terminals")).
					OnClick(handler(func() { a.memoryDetails.terminals = true })).Children(func() {
					ui.Text(live(func() string { return trf("More (%d)", more()) })).
						Style(s.TextColor(s.Palette.Accent), s.Underline(true), s.SingleLine(true))
				})
			})
			terminalsUseRows(func() []terminalLoad { _, _, host := a.terminalsUse().panelRows(); return host })
		})
	})
}

// terminalsUseDialog lists every terminal, over the panel that has some.
func (a *app) terminalsUseDialog() {
	shown := func() bool { return a.memoryDetails.terminals }
	closeDialog := func() { a.memoryDetails.terminals = false }
	a.actionDialog(shown, 560, "Terminals", closeDialog, func(panel, back ui.Element) {
		a.dialogHeader(terminalIcon, tr("Terminals"), a.terminalsUseTotal, "Close", closeDialog)
		ui.ScrollView().Label(tr("Terminals")).Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.MaxHeight(420)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingRight(12)).Children(func() {
				terminalsUseRows(func() []terminalLoad {
					if use := a.terminalsUse(); use != nil {
						return use.Rows
					}
					return nil
				})
			})
		})
	})
}
