package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// lfsRowHeight is the height of a row in the dialog's lists.
const lfsRowHeight = 32

// lfsLockBanner warns above a changed file that somebody else holds its lock.
func (a *app) lfsLockBanner(file repository.File) {
	ui.DynamicOn(live(func() string { return a.lfsLockWarning(file) }), func(warning string) {
		if warning == "" {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 9),
			s.Background(s.Palette.Warning.Alpha(0.12)), cockpitRadius(0)).Children(func() {
			ui.Icon(lockIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning))
			ui.Text(warning).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0))
			lineButton(tr("Show locks")).OnClick(handler(func() { a.openLFSPage(lfsLocks) }))
		})
	})
}

func (a *app) lfsModal() {
	covered := func() bool { return a.confirm != nil || a.gitLFSPathDialog.open }
	modalOverlay(func() bool { return a.lfs.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := handler(func() {
			if !covered() {
				a.closeLFS()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Git LFS"))
			panel.Style(s.Width(780), s.Height(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(dismiss)
			panel.Children(a.lfsBody)
		})
	})
}

func (a *app) lfsBody() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		settingsBadge(fileArchiveIcon, 34, 18, 5, 0.14)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Git LFS")).Style(s.FontSize(17), s.FontWeight(s.Bold))
			ui.Text(tr("Keep large files outside Git and lock the ones that cannot be merged")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton("Refresh Git LFS", "Read everything again", refreshIcon,
			func() bool { return a.lfs.loading || a.lfs.locksLoading || a.actionBusy }, func() {
				a.loadLFS()
				a.lfs.locksAsked = false
				a.showLFSPage(a.lfs.page)
			})
		iconButton("Close Git LFS", "Escape", closeIcon, nil, a.closeLFS)
	})
	const (
		unavailable = iota
		loading
		failed
		missing
		ready
	)
	ui.DynamicOn(live(func() int {
		switch {
		case a.lfsUnavailable() != "":
			return unavailable
		case a.lfs.err != "":
			return failed
		case a.lfs.status.Installed:
			return ready
		case a.lfs.loading:
			return loading
		}
		return missing
	}), func(state int) {
		switch state {
		case unavailable:
			lfsEmpty(warningIcon, a.lfsUnavailable(), "", nil)
		case loading:
			loadingPane("Loading Git LFS", "Reading Git LFS…")
		case failed:
			lfsEmpty(errorIcon, tr("Git LFS could not be read"), a.lfs.err, func() {
				navButton(tr("Try again")).OnClick(handler(a.loadLFS))
			})
		case missing:
			a.lfsMissing()
		case ready:
			a.lfsTabs()
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(live(func() int { return a.lfs.page }), func(page int) {
					[]func(){a.lfsOverviewPage, a.lfsPatternsPage, a.lfsFilesPage, a.lfsLocksPage}[page]()
				})
			})
		}
	})
	ui.Show(live(func() bool { return a.lfs.run != nil }), a.lfsProgressLine)
}

// lfsEmpty fills a page that has nothing to list with why, and what to do.
func lfsEmpty(icon *ui.SVG, title, detail string, action func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
		ui.Text(title).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center), s.MaxWidth(560))
		if detail != "" {
			ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), smallText(1), s.MaxWidth(560))
		}
		if action != nil {
			action()
		}
	})
}

func (a *app) lfsMissing() {
	if a.location.IsRemote() {
		lfsEmpty(fileArchiveIcon, tr("git-lfs is not installed there"),
			tr("Git runs on the machine or in the container that holds this repository. Install git-lfs there, then try again."), func() {
				navButton(tr("Try again")).OnClick(handler(a.loadLFS))
			})
		return
	}
	lfsEmpty(fileArchiveIcon, tr("git-lfs was not found"),
		tr("Install it from git-lfs.com or your package manager. If it is installed already, say where."), func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				navButton(tr("Try again")).OnClick(handler(a.loadLFS))
				navPrimaryButton(tr("Set path")).OnClick(handler(a.openGitLFSPath))
			})
		})
}

func (a *app) lfsTabs() {
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.NoShrink(true)).Label(tr("Git LFS pages")).Children(func() {
		for page, label := range []string{tr("Overview"), tr("Tracked patterns"), tr("Files"), tr("Locks")} {
			settingsOptionButton(label, func() bool { trackUI(); return a.lfs.page == page }).
				OnClick(handler(func() { a.showLFSPage(page) }))
		}
	})
}

func (a *app) lfsBusy() bool { return a.actionBusy || a.lfs.loading }

// lfsFact is one line of the overview: what it is, its value, and a button
// when there is something to do about it.
func lfsFact(label string, value func() string, good func() bool, action func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.MinHeight(28)).Children(func() {
		ui.Text(label).Style(s.Width(150), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		ui.DynamicOn(live(good), func(good bool) {
			icon, color := commandSuccessIcon, s.Palette.Success
			if !good {
				icon, color = warningIcon, s.Palette.Warning
			}
			ui.Icon(icon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(color))
		})
		ui.Text(live(value)).Tooltip(live(value)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		if action != nil {
			action()
		}
	})
}

func (a *app) lfsOverviewPage() {
	ui.ScrollView().Label(tr("Overview")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			yes := func() bool { return true }
			lfsFact(tr("Version"), func() string { return a.lfs.status.Version }, yes, nil)
			lfsFact(tr("This repository"), func() string {
				switch status := a.lfs.status; {
				case status.Ready():
					return tr("Set up: Git runs LFS here")
				case status.Filters:
					return tr("A push does not send LFS files yet: the hook is missing")
				}
				return tr("Not set up: Git would commit large files as they are")
			}, func() bool { return a.lfs.status.Ready() }, func() {
				ui.Show(live(func() bool { return !a.lfs.status.Ready() }), func() {
					navPrimaryButton(tr("Set up")).Tooltip(tr("Run \"git lfs install\" for this repository only")).
						Disabled(liveBool(a.lfsBusy)).OnClick(handler(a.installLFS))
				})
			})
			lfsFact(tr("Server"), func() string {
				if a.lfs.status.Server == "" {
					return tr("None. Add a remote to share LFS files and to lock them.")
				}
				return a.lfs.status.Server
			}, func() bool { return a.lfs.status.Server != "" }, nil)
			lfsFact(tr("Files"), a.lfsFilesSummary, func() bool { _, absent, _ := a.lfsFileTotals(); return absent == 0 && a.lfs.filesErr == "" }, nil)
			ui.Divider()
			offline := func() bool { return a.lfsBusy() || a.lfs.status.Server == "" }
			action := func(label, detail string, icon *ui.SVG, disabled func() bool, run func()) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(4, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(tr(label)).Style(s.FontWeight(s.Semibold))
						ui.Text(tr(detail)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					flatIconButton(label, detail, icon, 16, 7, disabled, run)
				})
			}
			action("Pull LFS files", "Download the files of this checkout and put them in place", downloadIcon, offline,
				func() { a.transferLFS(repository.LFSPull) })
			action("Fetch LFS files", "Download the files of this checkout without touching the working tree", fetchIcon, offline,
				func() { a.transferLFS(repository.LFSFetch) })
			action("Push LFS files", "Upload the files of the current branch. A normal push does this by itself.", uploadIcon, offline,
				func() { a.transferLFS(repository.LFSPush) })
			action("Push LFS files of all branches", "Upload the files of every branch and tag, for a new or repaired server", cloudSyncIcon, offline,
				func() { a.transferLFS(repository.LFSPushAll) })
			action("Prune LFS files…", "See which old versions can be deleted from this computer, then decide", trashIcon,
				func() bool { return a.lfsBusy() || a.lfs.checking }, a.previewLFSPrune)
			ui.Show(live(func() bool { return a.lfs.checking }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Label(tr("Looking for old LFS files…"))
					ui.Text(tr("Looking for old LFS files…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			})
		})
	})
}

func (a *app) lfsFileTotals() (count, absent int, size int64) {
	for _, file := range a.lfs.files {
		size += file.Size
		if !file.Local {
			absent++
		}
	}
	return len(a.lfs.files), absent, size
}

func (a *app) lfsFilesSummary() string {
	if a.lfs.filesErr != "" {
		return a.lfs.filesErr
	}
	count, absent, size := a.lfsFileTotals()
	switch {
	case count == 0:
		return tr("No file of this checkout is in Git LFS")
	case absent > 0:
		return trf("%d files, %s. %d not downloaded.", count, formatBytes(size), absent)
	}
	return trf("%d files, %s, all on this computer", count, formatBytes(size))
}

func (a *app) lfsPatternsPage() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			input := textInput(bind(&a.lfs.pattern)).Placeholder(tr("For example *.psd")).OnSubmit(handler(a.submitLFSPattern))
			recordedField(input.Element).Label(tr("Pattern to track")).Style(s.Grow(1), s.MinWidth(0))
			recordedInput(ui.Checkbox(bind(&a.lfs.lockable), tr("Lockable"))).
				Tooltip(tr("The files are read-only until you lock them, so two people do not change one at once"))
			navPrimaryButton(tr("Track")).Disabled(liveBool(func() bool {
				return a.lfsBusy() || repository.CheckLFSPattern(strings.TrimSpace(a.lfs.pattern)) != nil
			})).OnClick(handler(a.submitLFSPattern))
		})
		ui.DynamicOn(live(func() string {
			pattern := strings.TrimSpace(a.lfs.pattern)
			if err := repository.CheckLFSPattern(pattern); pattern != "" && err != nil {
				return "!" + lfsProblem(err)
			}
			return " " + tr(lfsTrackEffect)
		}), func(note string) {
			color := s.TextColor(s.Palette.TextMuted)
			if note[0] == '!' {
				color = s.TextColor(s.Palette.Danger)
			}
			ui.Text(note[1:]).Style(color, smallText(1))
		})
		ui.Divider()
		ui.Show(live(func() bool { return len(a.lfs.patterns) == 0 }), func() {
			lfsEmpty(fileArchiveIcon, tr("Nothing is tracked yet"), tr("Track the kinds of files that are large and binary, such as *.psd, *.fbx or *.mp4."), nil)
		}, func() {
			ui.List(live(func() []repository.LFSPattern { return a.lfs.patterns }),
				func(p repository.LFSPattern) repository.LFSPattern { return p }, a.lfsPatternRow).
				RowHeight(lfsRowHeight).Label(tr("Tracked patterns")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

func lfsRow(content func()) {
	ui.Row().Style(s.Width(s.Fill), s.Height(lfsRowHeight), s.Align(s.Center), s.Gap(10), s.Padding(0, 8)).Children(content)
}

func lfsName(name string) {
	ui.Text(name).Tooltip(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
}

func lfsMuted(text string) ui.Element {
	return ui.Text(text).Style(s.NoShrink(true), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), smallText(1))
}

func (a *app) lfsPatternRow(pattern repository.LFSPattern, _ ui.ListRow) {
	lfsRow(func() {
		lfsName(pattern.Pattern)
		if pattern.Lockable {
			pillBadge(tr("Lockable")).Style(s.NoShrink(true))
		}
		lfsMuted(pattern.Source)
		flatIconButton("Stop tracking", "Stop tracking", trashIcon, 14, 5, a.lfsBusy, func() { a.confirmUntrackLFS(pattern) })
	})
}

// lfsShownFiles are the files the search leaves in the list.
func (a *app) lfsShownFiles() []repository.LFSFile {
	query := strings.ToLower(strings.TrimSpace(a.lfs.query))
	if query == "" {
		return a.lfs.files
	}
	var shown []repository.LFSFile
	for _, file := range a.lfs.files {
		if strings.Contains(strings.ToLower(file.Path), query) {
			shown = append(shown, file)
		}
	}
	return shown
}

func (a *app) lfsFilesPage() {
	ui.DynamicOn(live(func() [2]string {
		state := "list"
		if len(a.lfs.files) == 0 {
			state = "empty"
		}
		return [2]string{a.lfs.filesErr, state}
	}), func(state [2]string) {
		switch {
		case state[0] != "":
			lfsEmpty(errorIcon, tr("The LFS files could not be listed"), state[0], nil)
			return
		case state[1] == "empty":
			lfsEmpty(fileArchiveIcon, tr("No file of this checkout is in Git LFS"),
				tr("Track a pattern, then add and commit files that match it."), nil)
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
				field := searchField(bind(&a.lfs.query)).Placeholder(tr("Search files"))
				recordedField(field.Element).Label(tr("Search files")).Style(s.Grow(1), s.MinWidth(0))
				ui.Text(live(a.lfsFilesSummary)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.NoShrink(true))
			})
			ui.List(live(a.lfsShownFiles), func(f repository.LFSFile) repository.LFSFile { return f }, a.lfsFileRow).
				RowHeight(lfsRowHeight).Label(tr("LFS files")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

func (a *app) lfsFileRow(file repository.LFSFile, _ ui.ListRow) {
	lfsRow(func() {
		lfsName(file.Path)
		if !file.Local {
			pillBadge(tr("Not downloaded")).Style(s.NoShrink(true))
		}
		lfsMuted(formatBytes(file.Size))
		ui.DynamicOn(live(func() repository.LFSLock { lock, _ := a.lfsLock(file.Path); return lock }), func(lock repository.LFSLock) {
			if lock.Path == "" {
				flatIconButton("Lock file", "Lock this file on the server so nobody else changes it", unlockIcon, 14, 5,
					func() bool { return a.lfsBusy() || a.lfs.status.Server == "" }, func() { a.lockLFS(file.Path) })
				return
			}
			a.lfsLockButton(lock)
		})
	})
}

// lfsLockButton gives back one's own lock, or offers to break another's.
func (a *app) lfsLockButton(lock repository.LFSLock) {
	if lock.Ours {
		flatIconButton("Unlock file", "Give back your lock on this file", lockIcon, 14, 5, a.lfsBusy,
			func() { a.unlockLFS(lock, false) }).Style(s.TextColor(s.Palette.Accent))
		return
	}
	tip := trf("Locked by %s", lfsOwner(lock))
	flatIconButton("Force unlock…", "Force unlock…", lockIcon, 14, 5, a.lfsBusy, func() { a.confirmForceUnlockLFS(lock) }).
		Tooltip(tip).Style(s.TextColor(s.Palette.Warning))
}

func (a *app) lfsLocksPage() {
	const (
		loading = iota
		noServer
		failed
		empty
		list
	)
	type view struct {
		state int
		err   error
	}
	ui.DynamicOn(live(func() view {
		switch {
		case !a.lfs.loading && a.lfs.status.Server == "":
			return view{state: noServer}
		case a.lfs.locksLoading:
			return view{state: loading}
		case a.lfs.locksErr != nil:
			return view{failed, a.lfs.locksErr}
		case len(a.lfs.locks) == 0:
			return view{state: empty}
		}
		return view{state: list}
	}), func(now view) {
		retry := func() { navButton(tr("Try again")).OnClick(handler(a.loadLFSLocks)) }
		switch now.state {
		case loading:
			loadingPane("Loading locks", "Asking the server for locks…")
		case noServer:
			lfsEmpty(lockIcon, tr("No server to ask"), tr("Locks are kept by the LFS server of a remote. Add a remote first."), nil)
		case failed:
			lfsEmpty(errorIcon, tr("The locks could not be read"), lfsProblem(now.err), retry)
		case empty:
			lfsEmpty(unlockIcon, tr("No file is locked"),
				tr("Lock a file from the Files page or from its menu in Changes before you edit something that cannot be merged."), nil)
		case list:
			ui.List(live(func() []repository.LFSLock { return a.lfs.locks }),
				func(lock repository.LFSLock) repository.LFSLock { return lock }, a.lfsLockRow).
				RowHeight(lfsRowHeight).Label(tr("Locks")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		}
	})
}

func (a *app) lfsLockRow(lock repository.LFSLock, _ ui.ListRow) {
	lfsRow(func() {
		lfsName(lock.Path)
		if lock.Ours {
			pillBadge(tr("Yours")).Style(s.NoShrink(true))
		}
		who := lfsOwner(lock)
		if !lock.LockedAt.IsZero() {
			who += " · " + relativeTime(lock.LockedAt)
		}
		lfsMuted(who)
		if lock.Ours {
			lineButton(tr("Unlock")).Label(tr("Unlock file") + " " + lock.Path).Disabled(liveBool(a.lfsBusy)).
				OnClick(handler(func() { a.unlockLFS(lock, false) }))
		}
		lineButton(tr("Force unlock…")).Label(tr("Force unlock…") + " " + lock.Path).Disabled(liveBool(a.lfsBusy)).
			OnClick(handler(func() { a.confirmForceUnlockLFS(lock) }))
	})
}

// lfsProgressText is how far the running action has got.
func (a *app) lfsProgressText() string {
	run := a.lfs.run
	if run == nil {
		return ""
	}
	progress := run.progress
	if progress.Total == 0 {
		return tr("Working…")
	}
	phase := tr("Working…")
	switch progress.Phase {
	case "Downloading":
		phase = tr("Downloading LFS files")
	case "Uploading":
		phase = tr("Uploading LFS files")
	case "Deleting":
		phase = tr("Deleting LFS files")
	}
	parts := []string{phase, strconv.Itoa(progress.Percent) + "%", strconv.Itoa(progress.Done) + "/" + strconv.Itoa(progress.Total)}
	if progress.Size != "" {
		parts = append(parts, progress.Size)
	}
	return strings.Join(parts, " · ")
}

func (a *app) lfsProgressLine() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(6, 10), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Background(t.Text.Alpha(0.025)))
	})).Children(func() {
		ui.Spinner().Label(tr("Working…"))
		ui.Text(live(a.lfsProgressText)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), smallText(1))
		lineButton(tr("Cancel")).Label(tr("Cancel the Git LFS action")).OnClick(handler(a.cancelLFS))
	})
}
