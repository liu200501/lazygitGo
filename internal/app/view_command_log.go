package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commandLogTimestampLayout is the full local timestamp in copied text and
// row tooltips. Compact rows show the clock, matching the rest of the log UI.
const commandLogTimestampLayout = "2006-01-02 15:04:05"

// commandLogModal is a read-only projection of one repository's canonical
// session logger. Its page size never controls command recording or output.
func (a *app) commandLogModal() {
	modalOverlay(func() bool { return a.commandLogOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		// A question asked from here (Clear) sits above the log: its clicks and
		// its Escape are the question's, not a way out of the log.
		leave := handler(func() {
			if a.confirm == nil {
				a.closeCommandLog()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, leave)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Command log")).Style(
				s.Width(940), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(92)), s.MaxHeight(s.Percent(92)),
				s.Padding(20), s.Gap(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(safeEvent0(leave))
			panel.Children(func() {
				a.commandLogHeader()
				ui.Divider()
				a.commandLogTabs()
				ui.Show(live(func() bool { return a.commandLogNotifications }), a.notificationLog, func() {
					ui.Show(live(func() bool { return a.commandLogHooks && !a.jjMode() }), a.hookHistory, func() {
						a.commandLogTools()
						a.commandLogBody()
						ui.Divider()
						a.commandLogFooter()
					})
				})
			})
		})
	})
}

// commandLogEntries copies the mutex-protected record before the frame walks
// it. Git and custom-command goroutines may continue recording concurrently.
func (a *app) commandLogEntries() []repository.CommandEntry {
	if a.commandLog == nil {
		return nil
	}
	return a.commandLog.Entries()
}

func (a *app) commandLogHeader() {
	services := currentServices()
	none := func() bool { return len(a.commandLogVisibleEntries()) == 0 }
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(logIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Command log")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			ui.Text(live(func() string {
				if a.commandLogNotifications {
					return tr("Notifications for this workspace, and those sent to the system.")
				}
				if a.commandLogHooks {
					return tr("Every time the push hooks ran, for a push or for a test.")
				}
				return tr("Git, hosting and custom commands run in this workspace, with what they printed.")
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Show(live(func() bool { return a.commandLogHooks && !a.jjMode() }), func() {}, func() {
			ui.Show(live(func() bool { return a.commandLogNotifications }), func() {
				notificationCopyButton("Copy notifications", func() string {
					var blocks []string
					for _, record := range a.visibleNotifications() {
						blocks = append(blocks, record.copyText())
					}
					return strings.Join(blocks, "\n\n")
				}, func() bool { return len(a.visibleNotifications()) == 0 })
				iconButton("Clear notifications", "Clear these notifications, and those the system still shows", trashIcon,
					func() bool { return len(a.notificationRecords()) == 0 }, a.clearNotifications)
			}, func() {
				pillBadge(live(func() string { return strconv.Itoa(len(a.commandLogVisibleEntries())) })).Label(tr("Matching commands"))
				iconButton("Copy log", "Copy every command and its output", copyIcon, none, func() {
					entries := a.commandLogVisibleEntries()
					services.WriteClipboard(formatCommandLog(entries))
					a.notifyCopy(tr("Copied command log"), trf("%d commands", len(entries)))
				})
				iconButton("Clear log", "Clear the command log", trashIcon, none, func() {
					a.confirmClearCommandLog(len(a.commandLogVisibleEntries()))
				})
			})
		})
		iconButton("Close command log", "Escape", closeIcon, nil, a.closeCommandLog)
	})
}

// commandLogBody virtualizes visible rows and reveals one exact command ID.
// EndReached is supplied by MyGo only after user scrolling, not initial layout
// or programmatic failure navigation. Expanding a page is in-memory UI work.
func (a *app) commandLogBody() {
	// revealed is the entry the log was opened or asked to show.
	var revealed uint64
	// The list holds only a page of rows and measures them as they are drawn, so
	// scrolling to a row that is not drawn yet lands in the wrong place. The
	// target therefore stays pending until the page is long enough to hold the
	// row, and the scroll is repeated for a few frames while the rows above it
	// settle to their real heights.
	scrollRow, settle := -1, 0
	widened := false
	reveal := func() {
		target := a.commandLogReveal
		if target == nil {
			if settle > 0 && scrollRow > 0 {
				settle--
				a.commandLogList.ScrollIntoView(scrollRow)
				redraw()
			}
			return
		}
		if target.log != nil && target.log != a.commandLog {
			a.commandLogReveal = nil
			return
		}
		entries := a.commandLogVisibleEntries()
		index := -1
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].ID() == target.id {
				index = i
				break
			}
		}
		if index < 0 {
			// A filter hides it: show everything once, then look again.
			if !widened {
				widened = true
				a.clearCommandLogFilters()
				redraw()
				return
			}
			a.commandLogReveal = nil
			return
		}
		row := len(entries) - 1 - index
		if row+1 > a.commandLogLimit {
			a.commandLogLimit = row + 1
			redraw()
			return
		}
		a.commandLogReveal = nil
		revealed, scrollRow, settle = target.id, row, 3
		if row > 0 {
			a.commandLogList.ScrollIntoView(row)
		}
		redraw()
	}
	reveal()
	ui.Watch(uiRevision().Get, func(_, _ int) { reveal() })

	type shape struct {
		empty, filtered, user, keys  bool
		query, status, source, since string
	}
	ui.DynamicOn(live(func() shape {
		now := shape{user: a.commandLogUser, keys: a.commandLogKeys, query: a.commandLogQuery,
			status: a.commandLogStatus, source: a.commandLogSource, since: a.commandLogRange}
		if len(a.commandLogVisibleEntries()) == 0 {
			now.empty = true
			origin := repository.CommandOriginGit
			if a.commandLogUser {
				origin = repository.CommandOriginUser
			}
			for _, entry := range a.commandLogEntries() {
				if entry.Origin == origin && (!a.commandLogKeys || commandLogEntrySource(entry) == "keyboard") {
					now.filtered = a.commandLogFiltersActive()
					break
				}
			}
		}
		return now
	}), func(now shape) {
		if now.empty {
			a.commandLogEmpty(now.user, now.keys, now.filtered)
			return
		}
		a.commandLogHistory(&revealed)
	})
}

func (a *app) commandLogEmpty(user, keys, filtered bool) {
	message := tr("No commands in this section yet.")
	hint := tr("Your configured and one-off commands appear in Your commands.")
	if !user {
		hint = tr("Git actions from lazygitGo appear in Background Git commands.")
	}
	if keys {
		hint = tr("Every key you press that runs an action is recorded here, with the action it ran.")
	}
	if filtered {
		message = tr("No commands match your search.")
		hint = tr("Try a different search, status, source or time range.")
	}
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
		ui.Icon(logIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
		ui.Text(message).Style(s.FontWeight(s.Bold))
		ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(360))
		if filtered {
			navButton(tr("Clear filters")).OnClick(handler(a.clearCommandLogFilters))
		}
	})
}

// commandLogRow is an entry and all its row shows, so the row is made again as
// any of it changes.
type commandLogRow struct {
	id       any
	entry    repository.CommandEntry
	expanded bool
	revealed bool
}

type commandLogRowKey struct {
	id       any
	status   string
	output   int
	expanded bool
	revealed bool
}

func (a *app) commandLogHistory(revealed *uint64) {
	// The newest entry is the first row.
	rows := func() []commandLogRow {
		entries := a.commandLogVisibleEntries()
		a.commandLogLimit = min(max(a.commandLogLimit, commandLogPageSize), len(entries))
		out := make([]commandLogRow, a.commandLogLimit)
		for row := range out {
			entry := entries[len(entries)-1-row]
			out[row] = commandLogRow{id: entry.ID(), entry: entry, expanded: a.commandLogOutputExpanded(entry),
				revealed: *revealed != 0 && entry.ID() == *revealed}
			if entry.ID() == 0 {
				// Directly constructed presentation fixtures have no logger identity.
				// Real records always have a nonzero monotonically increasing ID.
				out[row].id = fmt.Sprintf("untracked-row-%d", row)
			}
		}
		return out
	}
	a.commandLogList.Label = func(row int) string {
		if all := rows(); row >= 0 && row < len(all) {
			return commandLogEntryText(all[row].entry)
		}
		return ""
	}
	a.commandLogList.NearEnd = 0
	a.commandLogList.EndReached = func(int) {
		a.commandLogLimit = min(a.commandLogLimit+commandLogPageSize, len(a.commandLogVisibleEntries()))
	}
	list := appList(&a.commandLogList, rows, func(r commandLogRow) commandLogRowKey {
		return commandLogRowKey{r.id, string(commandLogEntryStatus(r.entry)), len(r.entry.Output), r.expanded, r.revealed}
	}, func(r commandLogRow, _ ui.ListRow) {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			a.commandLogEntry(r.entry, r.revealed)
			ui.Divider()
		})
	})
	list.Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Label(tr("Command history")).TrackScroll(lazyScroll(&a.commandLogScroll))
}

func commandLogEntryStatusStyle(entry repository.CommandEntry) (string, s.Color, *ui.SVG) {
	switch commandLogEntryStatus(entry) {
	case commandLogStatusFailed:
		return tr("Failed"), s.Palette.Danger, conflictIcon
	case commandLogStatusRunning:
		return tr("Running"), s.Palette.Warning, refreshIcon
	default:
		return tr("Succeeded"), s.Palette.Success, commandSuccessIcon
	}
}

func (a *app) commandLogEntrySourceText(entry repository.CommandEntry) string {
	repositoryName := repoName(a.location.String())
	if repositoryName == "" {
		repositoryName = repoName(a.snapshot.Root)
	}
	if repositoryName == "" {
		repositoryName = tr("Current repository")
	}
	if entry.Shortcut != nil && entry.Shortcut.ID != "" {
		// A key press names the action it ran, so the log of keys can be traced
		// back to the action and not only the chord.
		return tr("Key press") + " · " + entry.Shortcut.ID + " · " + repositoryName
	}
	return commandLogSourceLabel(commandLogEntrySource(entry)) + " · " + tr("Session") + " · " + repositoryName
}

func (a *app) commandLogEntry(entry repository.CommandEntry, reveal ...bool) {
	status, statusColor, statusIcon := commandLogEntryStatusStyle(entry)
	container := ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(8, 6)).Selectable().
		Role(ui.RoleRegion).Label(commandLogEntryText(entry))
	if entry.Failed {
		container.Style(s.Background(s.Palette.Danger.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.55)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius - 1)) }))
	}
	if len(reveal) > 0 && reveal[0] {
		container.Style(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
	}
	container.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
			// The adjacent badge owns the accessible status name; announcing
			// the same status again for this decorative icon would be redundant.
			ui.Icon(statusIcon).Style(s.FontSize(16), s.TextColor(statusColor)).Tooltip(status)
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				// A long command wraps onto more lines rather than being cut off,
				// so all of it can be read and selected.
				commandLogHighlighted(commandLogEntryText(entry), a.commandLogQuery, s.Palette.Text).Style(s.MinWidth(0))
			})
			pillBadge(status).Style(s.Background(statusColor.Alpha(0.14)), s.TextColor(statusColor), smallText(2)).
				Tooltip(tr("Command status"))
			// Only a command that took a noticeable time shows how long: it is
			// what tells a slow repository from a slow command.
			if entry.Duration >= time.Second {
				ui.Text(commandLogDuration(entry.Duration)).Style(s.TextColor(s.Palette.Warning), smallText(1)).
					Tooltip(tr("How long the command ran"))
			}
			if !entry.At.IsZero() {
				absolute := entry.At.Local().Format(commandLogTimestampLayout)
				ui.Text(entry.At.Local().Format("15:04")).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).
					Tooltip(absolute).Label(absolute)
			}
			// Before the copy button, which so stays at the edge on every record.
			a.commandLogOutputToggle(entry)
			flatIconButton("Copy command and output", "Copy the command and its output", copyIcon, 14, 4, nil, func() {
				currentServices().WriteClipboard(commandLogEntryFullText(entry))
				a.notifyCopy(tr("Copied"), tr("The command and its output are on the clipboard."))
			})
		})
		ui.Row().Style(s.Padding(0, 26), s.Width(s.Fill)).Children(func() {
			ui.Text(a.commandLogEntrySourceText(entry)).
				Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…")).
				Tooltip(commandLogSourceLabel(commandLogEntrySource(entry)) + " · " + tr("Session"))
		})
		output := strings.TrimRight(entry.Output, "\n")
		if output != "" && a.commandLogOutputExpanded(entry) {
			// The indent is padding of a row, not a margin of the box: a full-width
			// box with a left margin ran past the dialog's right edge.
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 0, 0, 26)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(7, 9), s.Background(s.Palette.Surface),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius - 1)) })).Children(func() {
					for line := range strings.SplitSeq(output, "\n") {
						commandLogHighlighted(line, a.commandLogQuery, s.Palette.TextMuted).Style(s.MinWidth(0))
					}
				})
			})
		}
	})
}

// commandLogEntryFullText is everything a record shows, for a bug report: the
// command, how it ended, and all of its output.
func commandLogEntryFullText(entry repository.CommandEntry) string {
	status, _, _ := commandLogEntryStatusStyle(entry)
	text := commandLogEntryText(entry) + "\n" + status
	if !entry.At.IsZero() {
		text += " · " + entry.At.Local().Format(commandLogTimestampLayout)
	}
	if output := strings.TrimRight(entry.Output, "\n"); output != "" {
		text += "\n\n" + output
	}
	return text
}

func (a *app) commandLogOutputExpanded(entry repository.CommandEntry) bool {
	if a.commandLogCollapsed[entry.ID()] {
		return false
	}
	if entry.Failed || a.commandLogExpanded[entry.ID()] {
		return true
	}
	// Any nonempty search makes matching output available too, including a
	// command whose output matched but whose command text did not.
	return strings.TrimSpace(a.commandLogQuery) != ""
}

// commandLogOutputToggle opens and folds a record's output, if it has any.
func (a *app) commandLogOutputToggle(entry repository.CommandEntry) {
	if strings.TrimSpace(entry.Output) == "" {
		return
	}
	expanded := func() bool { return a.commandLogOutputExpanded(entry) }
	label := live(func() string {
		if expanded() {
			return tr("Hide output")
		}
		return tr("Show output")
	})
	button := compactIconButton(navButton("")).Label(label).Tooltip(label)
	button.OnClick(handler(func() {
		if a.commandLogCollapsed == nil {
			a.commandLogCollapsed = make(map[uint64]bool)
		}
		if expanded() {
			a.commandLogCollapsed[entry.ID()] = true
			return
		}
		delete(a.commandLogCollapsed, entry.ID())
		if a.commandLogExpanded == nil {
			a.commandLogExpanded = make(map[uint64]bool)
		}
		a.commandLogExpanded[entry.ID()] = true
	}))
	keepStopArrows(button)
	button.Children(func() {
		ui.DynamicOn(live(expanded), func(open bool) {
			icon := chevronDownIcon
			if open {
				icon = chevronUpIcon
			}
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
		})
	})
}

func (a *app) commandLogFooter() {
	more := func() bool { return a.commandLogLimit < len(a.commandLogVisibleEntries()) }
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		a.downloadLogButton()
		ui.Text(live(func() string {
			total := len(a.commandLogVisibleEntries())
			if shown := min(a.commandLogLimit, total); shown < total {
				return trf("Showing %d of %d commands", shown, total)
			}
			return commandCount(total)
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.Text(live(func() string {
			if more() {
				return tr("Scroll down to load more")
			}
			return ""
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeCommandLog))
	})
}

func commandCount(count int) string {
	if count == 1 {
		return tr("1 command")
	}
	return trf("%d commands", count)
}

// downloadLogButton is the button at the bottom left of every tab of the log.
// It says it saves only the tab shown.
func (a *app) downloadLogButton() {
	flatIconButton("Download this tab's log", "Downloads only the tab you are looking at, as a .log file", exportIcon, 15, 5,
		func() bool { trackUI(); return a.commandLogTabEmpty() }, a.downloadLogTab)
}

// commandLogTabEmpty reports that the tab shown has nothing to save.
func (a *app) commandLogTabEmpty() bool {
	switch a.commandLogTab() {
	case commandLogTabNotifications:
		return len(a.visibleNotifications()) == 0
	case commandLogTabHooks:
		return len(a.hooksRun.log) == 0
	}
	return len(a.commandLogVisibleEntries()) == 0
}

// formatCommandLog includes full local timestamps as well as the complete
// output even when that output is collapsed in a compact row.
func formatCommandLog(entries []repository.CommandEntry) string {
	var text strings.Builder
	for _, entry := range entries {
		if !entry.At.IsZero() {
			fmt.Fprintf(&text, "[%s] ", entry.At.Format(commandLogTimestampLayout))
		}
		fmt.Fprintf(&text, "%s", commandLogEntryText(entry))
		if entry.Duration >= time.Second {
			fmt.Fprintf(&text, " (%s)", commandLogDuration(entry.Duration))
		}
		text.WriteString("\n")
		if output := strings.TrimRight(entry.Output, "\n"); output != "" {
			text.WriteString(output)
			text.WriteString("\n")
		}
	}
	return text.String()
}

// commandLogDuration writes a duration the way the log shows it: seconds with
// one decimal under a minute, minutes and seconds beyond.
func commandLogDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
