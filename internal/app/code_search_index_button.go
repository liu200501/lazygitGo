package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/flit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// indexIcon is a small database drum: the repository's search index.
var indexIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="2"/><path d="M3 3.8v8.4c0 1.1 2.2 2 5 2s5-.9 5-2V3.8"/><path d="M3 8c0 1.1 2.2 2 5 2s5-.9 5-2"/></svg>`))

// codeSearchIndexButton shows whether this repository's search index exists, in
// the Code sidebar's header, and builds it when it does not. The icon's color
// is the answer: green for an index that is ready, a softly pulsing green for
// one still being checked, amber for one that is too large, the text color while
// there is none.
func (a *app) codeSearchIndexButton() {
	type state struct {
		hidden, unsupported, enabled, paused, building, opening, held bool
		status, documents                                             int
		bytes                                                         int64
		built                                                         time.Duration
		skips, large, omitted                                         string
	}
	ui.DynamicOn(live(func() state {
		index := a.code.searchIndex
		out := state{
			large: index.largeFiles, omitted: index.oversized,
			hidden:      a.currentFlitRepositoryRoot() == "" && !a.location.IsRemote(),
			unsupported: !flit.Supported(),
			held:        a.codeIndexHeld(),
			enabled:     a.flitCodeSearchEnabled(), paused: a.codeSearchIndexStopped(),
			// A check of an index that is already ready (as on switching back to
			// the tab) is quiet: the icon stays "ready" and does not animate as
			// though the repository were being indexed again.
			building: !index.opening && ((index.busy && index.status != flit.StatusReady) || index.status == flit.StatusChecking),
			opening:  index.opening,
			status:   int(index.status), documents: int(index.documents), bytes: int64(index.bytes), built: index.built,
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
	opening, remote := false, a.location.IsRemote()
	switch {
	case a.code.filesTruncated && remote:
		color = theme.Danger
		label = tr("Code search index is not available")
		tooltip = tr("This folder has too many files to index, so search is unavailable.")
	case unsupported:
		// Where the index cannot be built (Windows) the icon stays, dimmed,
		// so the missing index reads as a limit of the platform, not a fault.
		color = theme.TextMuted.Alpha(0.5)
		label = tr("Code search index is not available")
		tooltip = tr("This platform cannot build the code search index yet, so search is unavailable.")
	case a.codeIndexHeld():
		label = tr("Large folder, not indexed")
		tooltip = tr("This folder has a lot of files, so it is not indexed unless you ask. Click to index it.")
		run = a.confirmIndexLargeFolder
	case a.codeSearchIndexStopped():
		// Critical: the repository is not being indexed, and will not be until
		// the user says so.
		color = theme.Danger
		label = tr("Code search indexing is stopped")
		notice = tr("Indexing is stopped for this repository, so search is unavailable.")
		tooltip = tr("Click to start indexing.")
		run = a.confirmStartCodeSearchIndex
	case index.opening:
		opening = true
		color = theme.Success
		label = a.codeSearchOpeningLabel()
		tooltip = tr("This folder is already indexed. Search is available in a moment.")
		if !remote {
			tooltip = tr("This folder is already indexed. Checking which files have changed; search is ready in a moment.")
		}
	case remote && building:
		color = theme.Warning
		label = tr("Building the code search index")
		tooltip = tr("Downloading the remote files to build the search index on this computer. Search is available once it is ready.") + "\n" + tr("Click to stop indexing.")
		run = a.confirmStopCodeSearchIndex
	case remote && index.status != flit.StatusReady:
		label = tr("Code search is not indexed")
		tooltip = tr("The remote files are not indexed, so search is unavailable. Click to build the index on this computer.")
		if index.err != "" {
			color = theme.Danger
			notice = index.err
		}
		run = a.retryRemoteSearchIndex
	case !remote && !a.flitCodeSearchEnabled():
		label = tr("Code search index is off")
		tooltip = tr("Code search index is off for this repository. Click to turn it on and build it.")
		run = a.enableFlit
	case building:
		color = theme.Warning
		label = tr("Building the code search index")
		tooltip = tr("Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.") + "\n" + tr("Click to stop indexing.")
		run = a.confirmStopCodeSearchIndex
	case index.status == flit.StatusReady:
		color = theme.Success
		label = tr("Code search index is ready")
		tooltip = codeSearchIndexedSummary(index.documents, index.bytes) + codeSearchIndexBuildTime(index.built) + "\n" +
			tr("Search uses Flit, the built-in index engine.")
		run = a.showCodeSearchIndexReady
	case index.status == flit.StatusUnavailable:
		color = theme.Warning
		label = tr("Code search index is too large")
		tooltip = trf("This repository is over the %d GiB index limit, so search is unavailable. Click to index it anyway.", flit.SourceLimit()>>30)
		run = a.confirmIndexOversizedRepository
	default:
		label = tr("Code search is not indexed")
		tooltip = tr("This repository is not indexed, so search is unavailable. Click to build the index.")
		run = a.confirmStartCodeSearchIndex
	}
	button := navButtonBase().Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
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
	if index.largeFiles != "" {
		tip.Body += "\n" + trf("Large files (read-only): %d", strings.Count(index.largeFiles, "\n")+1)
	}
	if oversized := a.code.searchIndex.oversized; oversized != "" {
		tip.Body += "\n\n" + trf("%d files are too large to search. Click to see them.", strings.Count(oversized, "\n")+1)
	}
	richTooltip(button, tip)
	button.Children(func() {
		const size = 18
		if opening {
			// There is an index, but it is not to be searched yet. One that opens
			// at once does not flicker.
			const dim = 0.45
			afterDelay(func() {
				pulse := ui.Keyframes([]ui.Keyframe{{At: 0, Value: dim}, {At: 900 * time.Millisecond, Value: 0.9}, {At: 1800 * time.Millisecond, Value: dim}},
					ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
				ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color), s.Dynamic(func() s.Attr { return s.Opacity(pulse.Get()) }))
			}, func() {
				ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color), s.Opacity(dim))
			})
			return
		}
		if !building {
			ui.Icon(indexIcon).Style(s.FontSize(14), s.TextColor(color))
			return
		}
		// While the index is being built the drum fills from the bottom to the
		// top again and again, slowly, until the index is ready.
		fill := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 2600 * time.Millisecond, Value: 1}},
			ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
		ui.Box().Style(s.Width(size), s.Height(size), cornerRadius(4), s.Overflow(s.Clip)).Children(func() {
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

// codeSearchOpeningLabel says what a saved index waits for. One of this computer
// is compared with its files, one of a remote workspace is only loaded.
func (a *app) codeSearchOpeningLabel() string {
	if a.location.IsRemote() {
		return tr("Loading the saved code search index")
	}
	return tr("Checking the code search index")
}

// startCodeSearchIndex builds the index now, or checks that the one on disk is
// current: it reads the file list first when that is not done yet.
func (a *app) startCodeSearchIndex() {
	if a.codeIndexHeld() || a.codeSearchIndexStopped() {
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
	// A failed SSH build is not retried by itself; asking again does.
	state.requested, state.err = false, ""
	if state.status == flit.StatusUnavailable {
		state.status = flit.StatusMissing
	}
	a.ensureCodeSearchIndex()
}

// codeSearchIndexStoppedBannerShown says the Search tab should offer to start the
// index again: the user stopped it, and nothing else will.
func (a *app) codeSearchIndexStoppedBannerShown() bool {
	return a.codeSearchIndexStopped() && !a.codeIndexHeld() && flit.Supported() &&
		(a.location.IsRemote() || a.flitCodeSearchEnabled())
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
		title:   "This repository is already indexed",
		message: "The code search index is ready, so searching the whole codebase is fast. It keeps itself up to date as files change.",
		detail: codeSearchIndexedSummary(index.documents, index.bytes) + codeSearchIndexBuildTime(index.built) + "\n" +
			tr("Search uses Flit, the built-in index engine.") + "\n" + tr("You can clean up the cache anytime in Settings → Cache."),
		fields:           a.codeSearchIndexSkippedLists,
		confirmLabel:     "OK",
		informational:    true,
		alternativeLabel: "Reindex",
		alternative:      a.reindexCodeSearch,
	})
}

// reindexCodeSearch throws the repository's index away and builds a fresh one
// from scratch, which also records how long the build takes.
func (a *app) reindexCodeSearch() {
	if a.snapshot.Root == "" {
		return
	}
	directory := codeSearchIndexDirectory(a.pathCache, a.snapshot.Root)
	if a.location.IsRemote() {
		directory = remoteSearchIndexDirectory(a.pathCache, a.location.String())
	}
	a.resetCodeSearchIndex()
	go func() {
		defer a.recoverBackground()
		removeCodeSearchIndexDirectory(directory)
		a.updateChanged(func() bool {
			a.ensureCodeSearchIndex()
			return true
		})
	}()
}

// codeSearchIndexBuildTime is the sentence naming how long the build took,
// with a leading space to follow the sizes; empty when it was not recorded.
func codeSearchIndexBuildTime(built time.Duration) string {
	if built <= 0 {
		return ""
	}
	var text string
	switch {
	case built < time.Second:
		text = fmt.Sprintf("%d ms", built.Milliseconds())
	case built < time.Minute:
		text = fmt.Sprintf("%.1f s", built.Seconds())
	default:
		text = fmt.Sprintf("%d min %d s", int(built.Minutes()), int(built.Seconds())%60)
	}
	return " " + trf("Built in %s.", text)
}

// codeSearchIndexedSummary is the "Indexed: N files, S on disk." sentence, with
// the count grouped in thousands so a large number reads at a glance.
func codeSearchIndexedSummary(documents int, bytes int64) string {
	count := strconv.Itoa(documents)
	for i := len(count) - 3; i > 0; i -= 3 {
		count = count[:i] + "," + count[i:]
	}
	text := strings.Replace(tr("Indexed: %d files, %s on disk."), "%d", count, 1)
	return fmt.Sprintf(text, formatRemoteTransferBytes(bytes))
}

// confirmIndexOversizedRepository lets the user index a repository that is over
// the budget anyway, and points at the setting that raises the limit for all.
func (a *app) confirmIndexOversizedRepository() {
	a.askConfirm(confirmRequest{
		title:            "Index this large repository anyway?",
		message:          trf("This repository is over the %d GiB index limit. Indexing it can take a while and use a lot of disk space. To change the limit for every repository, open Settings → Cache.", flit.SourceLimit()>>30),
		confirmLabel:     "Index anyway",
		run:              a.indexOversizedRepository,
		alternativeLabel: "Open Settings",
		alternative:      func() { a.openSettingsSection(settingsPageCache) },
	})
}

func (a *app) indexOversizedRepository() {
	if resolved, err := flit.ResolveRoot(a.snapshot.Root); err == nil {
		flit.LiftSourceLimit(resolved)
	}
	a.startCodeSearchIndex()
}

// codeSearchIndexSkippedLists shows, under the already-indexed dialog, what the
// search leaves out: the folders it skips and the files too big to search. The
// lists can be long, so they scroll.
func (a *app) codeSearchIndexSkippedLists() {
	var folders []string
	if !a.settings.SmartSearchSkipDisabled {
		folders = a.code.smartSkips
	}
	var files []string
	if oversized := a.code.searchIndex.oversized; oversized != "" {
		files = strings.Split(oversized, "\n")
	}
	var large []string
	if names := a.code.searchIndex.largeFiles; names != "" {
		large = strings.Split(names, "\n")
	}
	if len(folders) == 0 && len(files) == 0 && len(large) == 0 {
		return
	}
	const shown = 500
	section := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		ui.Text(title).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Margin(6, 0, 0, 0))
		for _, item := range items[:min(len(items), shown)] {
			ui.Box().Style(s.Padding(2, 7), s.Background(s.Palette.Accent.Alpha(0.12)), s.BorderWidth(1),
				s.BorderColor(s.Palette.Accent.Alpha(0.3)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Text(item).Style(smallText(1)).Label(item)
			})
		}
		if len(items) > shown {
			ui.Text(trf("+%d more", len(items)-shown)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		}
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			section(trf("Skipping %d folders:", len(folders)), folders)
			section(trf("Large files (read-only): %d", len(large)), large)
			section(tr("Not searched (file limit or repository budget)"), files)
		})
	})
}
