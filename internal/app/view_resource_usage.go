package app

import (
	"fmt"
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
	return fmt.Sprintf("%s %.0f%% · %s %s", tr("CPU"), s.CPUPercent, tr("RAM"), memory)
}

// resourceUsageView is the readout at the left of the status bar's buttons. A
// right click on it offers to hide it; the bar's own menu brings it back.
func (a *app) resourceUsageView() {
	ui.Show(liveBool(func() bool { return resourceUsage.Get() != nil && a.statusActionVisible("resource-usage") }), func() {
		read := func() resourceSnapshot {
			if snapshot := resourceUsage.Get(); snapshot != nil {
				return *snapshot
			}
			return resourceSnapshot{}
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
		item.PopoverMenu(func(m *ui.Menu) {
			m.Item(tr("Hide CPU and memory usage")).OnClick(handler(func() {
				a.settings.HiddenStatusActions = setToolbarActionVisible(a.settings.HiddenStatusActions, statusToolbarActions, "resource-usage", false)
				a.memoryDetails.open = false
				a.settingsChanged()
			}))
		})
		item.Children(func() {
			ui.Text(text).Style(s.SingleLine(true), restyled(func(t *ui.Theme) s.Attr {
				// Past half of what the app lets itself use, the numbers turn
				// to a warning.
				color := t.TextMuted
				snapshot := read()
				if snapshot.HaveCPU && snapshot.CPUPercent >= 100*resourceCPUShare ||
					snapshot.TotalBytes > 0 && float64(snapshot.RSSBytes) >= resourceMemoryShare*float64(snapshot.TotalBytes) {
					color = t.Warning
				}
				return s.Of(s.FontSize(t.FontSize-1), s.TextColor(color))
			}))
		})
		ui.Popover(item, bind(&a.memoryDetails.open), func(panel ui.Element) {
			panel.Children(a.memoryDetailsPanel)
		})
	})
}

// memoryDetailsPanel says where the memory is: the system's figure for the app
// against what the Go heap, the stacks and the rest account for, the biggest
// allocations still in use. Its figures are read again
// as they are measured, about once a second.
func (a *app) memoryDetailsPanel() {
	state := &a.memoryDetails
	muted := s.TextColor(s.Palette.TextMuted)
	small := themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) })
	bold := s.FontWeight(s.Bold)
	row := func(label string, value func() uint64, tip string) {
		line := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16))
		if tip != "" {
			line.Tooltip(tip)
		}
		line.Children(func() {
			ui.Text(label).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), muted)
			ui.Text(live(func() string { return formatBytes(int64(value())) })).Style(bold)
		})
	}
	ui.Column().Style(s.Width(420), s.Gap(8), s.Padding(12)).Role(ui.RoleDialog).Label(tr("Memory details")).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Memory details")).Style(bold, themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 1) }), s.Grow(1))
			// Only the first measurement shows a spinner. Later ones run every
			// second under the figures already on screen, which just change.
			ui.Show(liveBool(func() bool { return state.loading && state.data == nil }), func() {
				ui.Spinner().Label(tr("Measuring…"))
			})
			iconButton("Close", "Escape", closeIcon, nil, func() { a.memoryDetails.open = false })
		})
		ui.Text(tr("What the app holds right now. The Go heap is its own data; the rest is the runtime and the graphics stack.")).Style(muted, small)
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
			ui.Divider()
			row(tr("Held by the app"), held(func() uint64 { return state.data.Held }), tr("What the system counts for this process, without shared libraries."))
			row("  "+tr("Go heap, live data"), held(func() uint64 { return state.data.HeapLive }), tr("Data the app can still reach: its files, commits, diffs, caches and pictures."))
			row("  "+tr("Go heap, freed but not yet returned"), held(func() uint64 { return state.data.HeapIdle }), tr("Memory the app is done with but has not given back to the system. \"Return idle memory\" gives it back."))
			row("  "+tr("Thread stacks"), held(func() uint64 { return state.data.Stacks }), "")
			row("  "+tr("Everything else (graphics, runtime)"), held(func() uint64 { return state.data.Other() }), tr("Drawing buffers, the runtime's tables and libraries the app uses."))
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
			ui.Show(liveBool(func() bool { return a.code.searchIndex.progress.building() }), func() {
				ui.Divider()
				ui.Text(tr("Search index build (temporary)")).Style(bold)
				row(tr("Held by the build"), held(func() uint64 { return state.data.IndexBuild }), tr("What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap."))
				ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Text(tr("Files processed")).Style(s.Grow(1), muted)
					ui.Text(live(func() string {
						progress := a.code.searchIndex.progress
						if !progress.building() {
							return ""
						}
						return fmt.Sprintf("%d / %d", progress.done.Load(), progress.total.Load())
					})).Style(bold)
				})
				ui.Text(tr("Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.")).Style(muted, small)
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				iconTextButtonState("Return idle memory", "Give the memory the app is done with back to the system", clearHistoryIcon, true, nil, a.returnIdleMemory)
			})
		})
	})
}
