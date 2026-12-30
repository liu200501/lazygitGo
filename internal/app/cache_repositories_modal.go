package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

import ()

// repositoryCachesModal replaces the current Settings panel with its child
// manager, so only one primary modal owns input. Confirmation remains a
// separate child overlay in the established app-wide modal layer.
func (a *app) cacheRepositoriesModal() {
	modalOverlay(func() bool { return a.cacheRepositories.open }, func() {
		a.ensureRepositoryCaches()
		// A cleanup or a change of the recent list asks for a new measuring.
		ui.Watch(uiRevision().Get, func(_, _ int) {
			loading := a.cacheRepositories.loading
			a.ensureRepositoryCaches()
			if a.cacheRepositories.loading != loading {
				redraw()
			}
		})
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		closeManager := func() {
			if a.confirm == nil {
				a.cacheRepositories.close()
			}
		}
		a.onOverlayShortcut(back, 0, ui.KeyEscape,
			shortcut("settings/repository-caches-close", "Escape", tr("Back to Cache")), closeManager)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Repository caches"))
			panel.Style(s.Width(760), s.Height(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)),
				s.Padding(22), s.Gap(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(closeManager))
			panel.Children(a.cacheRepositoriesBody)
		})
	})
}

func (a *app) cacheRepositoriesBody() {
	confirming := func() bool { return a.confirm != nil }
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12)), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Manage repository caches")).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(tr("Free search-index space one project at a time")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton("Refresh repository caches", "Measure current published and unfinished index sizes", refreshIcon,
			func() bool { return a.confirm != nil || a.cacheCleanupBusy || a.cacheRepositories.loading }, a.refreshRepositoryCaches)
		iconButton("Close repository cache manager", "Back to cache settings", closeIcon, confirming, a.cacheRepositories.close)
	})
	ui.Text(tr("Clearing a search index keeps the repository and its recent entry. To forget a project too, use its separate Remove from recent action.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	type cacheView struct{ clearing, loading, empty bool }
	ui.DynamicOn(live(func() cacheView {
		return cacheView{
			clearing: a.cacheCleanupBusy,
			loading:  a.cacheRepositories.loading || !a.cacheRepositories.loaded,
			empty:    len(a.cacheRepositories.rows) == 0,
		}
	}), func(view cacheView) {
		busy := func(text string) {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1), s.Justify(s.Center)).Children(func() {
				ui.Spinner().Label(text)
				ui.Text(text).Style(s.TextColor(s.Palette.TextMuted))
			})
		}
		switch {
		case view.clearing:
			busy(tr("Clearing cache…"))
		case view.loading:
			busy(tr("Measuring repository caches…"))
		case view.empty:
			ui.Column().Style(s.Gap(6), s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No recent repositories or folders")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Recent projects will appear here when you open them.")).Style(s.TextColor(s.Palette.TextMuted))
			})
		default:
			a.cacheRepositoryList()
		}
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Shared author avatars")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Avatars are shared across projects and are not part of a repository's search index.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Show(live(func() bool { return a.cacheUsage.loaded }), func() {
			ui.Text(live(func() string { return formatRemoteTransferBytes(a.cacheUsage.avatarBytes) })).
				Style(s.TextColor(s.Palette.TextMuted))
		})
		iconTextButtonState("Clear avatars", "Clear author-image downloads shared by every repository", fileImageIcon, false,
			func() bool { return a.confirm != nil || !a.cacheUsage.loaded || a.cacheCleanupBusy }, a.confirmAvatarCaches)
	})
}

func (a *app) cacheRepositoryList() {
	// The rows are read anew by each measuring, so the whole list follows them.
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for _, row := range a.cacheRepositories.rows {
			fmt.Fprintf(&key, "%d|%s|%s|%d|%t\n", row.kind, row.indexKey, cacheRepositoryRowPath(row), row.bytes, row.protected)
		}
		return key.String()
	}), func(string) {
		ui.ScrollView().Label(tr("Recent repository caches")).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				previous := cachePublishedRecent
				for i, row := range a.cacheRepositories.rows {
					if i == 0 || row.kind != previous {
						label := tr("Recent projects")
						switch row.kind {
						case cachePublishedUnlisted:
							label = tr("Other published search indexes")
						case cacheIndexBuildTemporary:
							label = tr("Unfinished index builds")
						}
						ui.Text(label).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1))
					}
					previous = row.kind
					a.cacheRepositoryRow(row)
				}
			})
		})
	})
}

func (a *app) cacheRepositoryRow(row cacheRepositoryRow) {
	project := row.recent
	size := formatRemoteTransferBytes(row.bytes)
	if row.bytes == 0 && row.kind == cachePublishedRecent {
		size = tr("No cached index")
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(7), s.NoShrink(true), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).
		Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				icon := worktreesIcon
				switch {
				case row.kind == cacheIndexBuildTemporary:
					icon = refreshIcon
				case row.kind == cachePublishedUnlisted:
					icon = searchIcon
				case project.EditorOnly:
					icon = folderIcon
				}
				ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
				ui.Text(cacheRepositoryRowName(row)).Tooltip(cacheRepositoryRowPath(row)).
					Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
				if row.protected {
					ui.Text(tr("Shared or in use")).Style(smallText(1), s.TextColor(s.Palette.Warning))
				}
				ui.Text(size).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			})
			ui.Text(cacheRepositoryRowPath(row)).Tooltip(cacheRepositoryRowPath(row)).
				Style(s.MaxLines(1), s.MinWidth(0), smallText(1), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if row.kind == cachePublishedRecent && project.Worktree {
					ui.Text(tr("Worktree")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
				}
				if row.kind == cachePublishedRecent && project.EditorOnly {
					ui.Text(tr("Editor folder")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
				}
				ui.Box().Style(s.Grow(1))
				label, action := tr("Clear cache"), tr("Delete this project's search index, keeping its recent entry")
				if row.kind == cachePublishedUnlisted {
					label, action = tr("Clear this index"), tr("Delete this unlisted search index without changing recent entries")
				} else if row.kind == cacheIndexBuildTemporary {
					label, action = tr("Clear unfinished indexes"), tr("Stop index builds and delete only unfinished temporary indexes")
				}
				navButton(label).Tooltip(action).Label(trf("Clear cache for %s", cacheRepositoryRowName(row))).
					Disabled(live(func() bool { return a.cacheCleanupBusy || a.confirm != nil || row.bytes == 0 })).
					OnClick(handler(func() { a.confirmRepositoryCache(row, false) }))
				if row.kind != cachePublishedRecent {
					return
				}
				navButton(tr("Remove from recent")).
					Tooltip(tr("Clear this project's available search cache and remove its recent entry")).
					Label(trf("Clear cache and remove %s from recent", project.displayName())).
					Disabled(live(func() bool { return a.cacheCleanupBusy || a.confirm != nil })).
					OnClick(handler(func() { a.confirmRepositoryCache(row, true) }))
			})
		})
}
