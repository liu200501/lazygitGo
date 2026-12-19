package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

// indexIcon is a small database drum: the repository's search index.
var indexIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="2"/><path d="M3 3.8v8.4c0 1.1 2.2 2 5 2s5-.9 5-2V3.8"/><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>`))

// codeSearchIndexButton shows whether this repository's search index exists, in
// the Code sidebar's header, and builds it when it does not. The icon's color
// is the answer: green for an index that is ready, amber for one that is too
// large, the text color while there is none.
func (a *app) codeSearchIndexButton() {
	type state struct {
		hidden, unsupported, enabled, paused, building, truncated bool
		status, documents                                         int
		bytes                                                     int64
		skips                                                     string
	}
	ui.DynamicOn(live(func() state {
		index := a.code.searchIndex
		out := state{
			hidden:      a.currentZoektRepositoryRoot() == "",
			unsupported: !codeSearchIndexingSupported(),
			truncated:   a.code.filesTruncated,
			enabled:     a.zoektCodeSearchEnabled(), paused: a.codeSearchIndexStopped(),
			// A check of an index that is already ready (as on switching back to
			// the tab) is quiet: the icon stays "ready" and does not animate as
			// though the repository were being indexed again.
			building: (index.busy && index.status != codeSearchIndexReady) || index.status == codeSearchIndexChecking,
			status:   int(index.status), documents: int(index.documents), bytes: int64(index.bytes),
		}
		if len(a.code.smartSkips) > 0 && !a.settings.SmartSearchSkipDisabled {
			out.skips = strings.Join(a.code.smartSkips, "\n")
		}
		return out
	}), func(current state) {
		if current.hidden {
			return
		}
		a.codeSearchIndexControl(current.unsupported, current.building, current.skips)
	})
}

func (a *app) codeSearchIndexControl(unsupported, building bool, skips string) {
	theme := ui.Untrack(ui.Current().Theme)
	index := a.code.searchIndex
	color := theme.TextMuted
	var label, tooltip, notice string
	var run func()
	switch {
	case a.code.filesTruncated:
		color = theme.Danger
		label = tr("Code search index is not available")
		tooltip = tr("This folder has too many files to index, so search uses ripgrep.")
	case unsupported:
		// Where the index cannot be built (Windows) the icon stays, dimmed,
		// so the missing index reads as a limit of the platform, not a fault.
		color = theme.TextMuted.Alpha(0.5)
		label = tr("Code search index is not available")
		tooltip = tr("This platform cannot build the code search index yet, so search uses ripgrep.")
	case !a.zoektCodeSearchEnabled():
		label = tr("Code search index is off")
		tooltip = tr("Code search index is off for this repository. Click to turn it on and build it.")
		run = a.enableZoekt
	case a.codeSearchIndexStopped():
		// Critical: the repository is not being indexed, and will not be until
		// the user says so.
		color = theme.Danger
		label = tr("Code search indexing is stopped")
		notice = tr("Indexing is stopped for this repository, so search uses ripgrep.")
		tooltip = tr("Click to start indexing.")
		run = a.confirmStartCodeSearchIndex
	case building:
		color = theme.Warning
		label = tr("Building the code search index")
		tooltip = tr("Building the code search index. This can take a while, and it is what makes searching the whole codebase fast. Until it is ready, search uses ripgrep.") + "\n" + tr("Click to stop indexing.")
		run = a.confirmStopCodeSearchIndex
	case index.status == codeSearchIndexReady:
		color = theme.Success
		label = tr("Code search index is ready")
		tooltip = trf("Indexed: %d files, %s on disk.", index.documents, formatRemoteTransferBytes(index.bytes))
		run = a.showCodeSearchIndexReady
	case index.status == codeSearchIndexUnavailable:
		color = theme.Warning
		label = tr("Code search index is too large")
		tooltip = trf("This repository is over the %d GiB index limit, so search uses ripgrep. Click to change the limit in Settings.", codeSearchIndexSourceBytesLimit()>>30)
		run = func() { a.openSettingsSection(settingsPageCache) }
	default:
		label = tr("Code search is not indexed")
		tooltip = tr("This repository is not indexed, so search uses ripgrep. Click to build the index.")
		run = a.confirmStartCodeSearchIndex
	}
	button := navButtonBase().Style(s.Padding(4), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Hover(s.Background(s.Palette.SurfaceHover))).Label(label)
	tip := richTip{Title: label, Body: tooltip, Notice: notice}
	if skips != "" {
		folders := strings.Split(skips, "\n")
		tip.Body += "\n\n" + trf("Skipping %d folders:", len(folders))
		const shown = 6
		for _, folder := range folders[:min(len(folders), shown)] {
			tip.Mono = append(tip.Mono, folder)
		}
		if len(folders) > shown {
			tip.Mono = append(tip.Mono, trf("+%d more", len(folders)-shown))
		}
	}
	richTooltip(button, tip)
	button.Children(func() {
		const size = 18
		if !building {
			ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			return
		}
		// While the index is being built the drum fills from the bottom to the
		// top again and again, slowly, until the index is ready.
		fill := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 2600 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
		ui.Box().Style(s.Width(size), s.Height(size), s.Radius(4), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Background(color.Alpha(0.4)),
				s.Dynamic(func() s.Attr { return s.Height(size * fill.Get()) }))
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			})
		})
	})
	if run != nil {
		button.OnClick(handler(run))
	}
}

// startCodeSearchIndex builds the index now, or checks that the one on disk is
// current: it reads the file list first when that is not done yet.
func (a *app) startCodeSearchIndex() {
	if a.code.filesTruncated || a.codeSearchIndexStopped() {
		return
	}
	a.code.searchIndexWanted = true
	state := &a.code.searchIndex
	if !a.code.filesLoaded {
		a.requestCodeFiles()
		return
	}
	if state.busy {
		return
	}
	state.requested = false
	if state.status == codeSearchIndexUnavailable {
		state.status = codeSearchIndexMissing
	}
	a.ensureCodeSearchIndex()
}

// codeSearchIndexStoppedBannerShown says the Search tab should offer to start the
// index again: the user stopped it, and nothing else will.
func (a *app) codeSearchIndexStoppedBannerShown() bool {
	return a.codeSearchIndexStopped() && !a.code.filesTruncated && codeSearchIndexingSupported() &&
		a.zoektCodeSearchEnabled()
}

// codeSearchIndexStoppedBanner is the way back from a stopped index, in the
// color of the stopped icon: the button asks before it starts anything.
func (a *app) codeSearchIndexStoppedBanner() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 8),
		s.Background(s.Palette.Danger.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.45)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger), s.NoShrink(true))
		ui.Text(tr("Indexing is stopped")).Style(smallText(1), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		navButton(tr("Start indexing")).Tooltip(tr("Click to start indexing.")).OnClick(handler(a.confirmStartCodeSearchIndex))
	})
}

// showCodeSearchIndexReady says the repository is already indexed. It starts
// nothing: the index keeps itself current in the background.
func (a *app) showCodeSearchIndexReady() {
	index := a.code.searchIndex
	a.askConfirm(confirmRequest{
		title:         "This repository is already indexed",
		message:       "The code search index is ready, so searching the whole codebase is fast. It keeps itself up to date as files change.",
		detail:        trf("Indexed: %d files, %s on disk.", index.documents, formatRemoteTransferBytes(index.bytes)) + "\n" + tr("You can clean up the cache anytime in Settings → Cache."),
		confirmLabel:  "OK",
		informational: true,
	})
}
