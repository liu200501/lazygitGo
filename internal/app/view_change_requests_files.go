package app

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// browserLink is a quiet text button that opens a page on the hosting site.
func (a *app) browserLink(label, address string) {
	iconTextButtonState(label, "Open in your browser", externalLinkIcon, false,
		func() bool { return address == "" || a.openExternalURL == nil }, func() { a.openExternalURL(address) })
}

// underlinedLink is a short underlined word that opens a page in the browser,
// with the full description as its tooltip.
func (a *app) underlinedLink(label, tooltip, address string) {
	if address == "" || !ui.SafeToOpen(address) {
		ui.Text(label).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	recordedInput(ui.Link(label, address)).Tooltip(tooltip).Style(s.AlignSelf(s.Start))
}

func sha1Hex(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

// requestFileURL jumps to one file's diff on the request's changes page, using
// the anchor each site gives that file.
func requestFileURL(item forge.ChangeRequest, path string) string {
	section := requestSectionURL(item, "changes")
	if section == "" {
		return ""
	}
	if base, ok := bitbucketRequestBase(item.URL); ok {
		if bitbucketServerWebBase(base) {
			return section + "#" + escapePathKeepingSlashes(path)
		}
		return section + "#chg-" + escapePathKeepingSlashes(path)
	}
	if item.Provider == forge.Gitea {
		return section + "#diff-" + sha1Hex(path)
	}
	if _, gitlab := requestWebBase(item.URL); gitlab {
		return section + "#" + sha1Hex(path)
	}
	sum := sha256.Sum256([]byte(path))
	return section + "#diff-" + hex.EncodeToString(sum[:])
}

// changeRequestChecks lists the CI runs of the head commit, worst first.
func (a *app) changeRequestChecks(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	rank := func(check forge.Check) int {
		switch {
		case check.Status != "completed":
			return 1
		case check.Conclusion == "failure" || check.Conclusion == "timed_out" || check.Conclusion == "cancelled" || check.Conclusion == "action_required":
			return 0
		case check.Conclusion == "success":
			return 3
		}
		return 2
	}
	checks := slices.Clone(detail.Checks)
	sort.SliceStable(checks, func(i, j int) bool { return rank(checks[i]) < rank(checks[j]) })
	failed, running := 0, 0
	for _, check := range checks {
		switch rank(check) {
		case 0:
			failed++
		case 1:
			running++
		}
	}
	summary := trf("%d checks", len(checks))
	switch {
	case failed > 0:
		summary = trf("%d failing, %d total", failed, len(checks))
	case running > 0:
		summary = trf("%d running, %d total", running, len(checks))
	}
	ui.Text(summary).Style(muted)
	for _, check := range checks {
		color, label := s.Palette.TextMuted, check.Conclusion
		switch rank(check) {
		case 0:
			color = s.Palette.Danger
		case 1:
			color, label = s.Palette.Warning, strings.ReplaceAll(check.Status, "_", " ")
		case 3:
			color = s.Palette.Success
		}
		label = strings.ReplaceAll(label, "_", " ")
		a.requestLinkCard("Open check in browser", check.URL, 7, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(check.Name).Style(s.SingleLine(true)).Tooltip(check.Name)
				if sub := strings.TrimSpace(check.Summary); sub != "" {
					ui.Text(sub).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(sub)
				} else if check.App != "" {
					ui.Text(check.App).Style(muted, smallText(1), s.SingleLine(true))
				}
			})
			pill(label, color, nil)
			ui.Icon(externalLinkIcon).Style(s.FontSize(12), muted)
		})
	}
}

// requestLinkCard is a bordered row that opens target in the browser.
func (a *app) requestLinkCard(tooltip, target string, padding float32, content func()) {
	off := func() bool { return target == "" || a.openExternalURL == nil }
	card := navButtonBase().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(padding, 10),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
		Tooltip(tr(tooltip)).Disabled(liveBool(off))
	card.OnClick(handler(func() {
		if !off() {
			a.openExternalURL(target)
		}
	}))
	card.Children(content)
}

func (a *app) changeRequestCommits(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	item, _ := a.selectedChangeRequest()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center),
		themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
		ui.Text(fmt.Sprintf("%d", len(detail.Commits))+" "+tr("Commits")).Style(muted, s.Grow(1))
		a.underlinedLink(tr("All"), tr("All commits in browser"), requestSectionURL(item, "commits"))
	})
	if len(detail.Commits) == 0 {
		ui.Text(tr("No commits reported")).Style(muted)
	}
	// The cards sit close together in their own column: the page's wide gap is
	// for its sections, and a long history would otherwise be mostly empty space.
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, commit := range detail.Commits {
			a.requestLinkCard("Open commit in browser", requestCommitURL(item, commit.SHA), 5, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(commit.Title).Style(s.SingleLine(true)).Tooltip(commit.Title)
					ui.Text(commit.Author).Style(muted, smallText(1))
				})
				if len(commit.SHA) >= 8 {
					ui.Text(commit.SHA[:8]).Style(muted, smallText(1),
						restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
				}
				ui.Icon(externalLinkIcon).Style(s.FontSize(12), muted)
			})
		}
	})
}

// requestFullPatch gives a provider's per-file hunks the git header the shared
// diff viewer expects.
func requestFullPatch(file forge.ChangedFile) string {
	if strings.HasPrefix(file.Patch, "diff --git ") || strings.HasPrefix(file.Patch, "--- ") {
		return file.Patch
	}
	oldPath := file.PreviousPath
	if oldPath == "" {
		oldPath = file.Path
	}
	from, to := "a/"+oldPath, "b/"+file.Path
	header := "diff --git " + from + " " + to + "\n"
	switch strings.ToLower(file.Status) {
	case "added":
		header += "new file mode 100644\n"
		from = "/dev/null"
	case "deleted", "removed":
		header += "deleted file mode 100644\n"
		to = "/dev/null"
	}
	patch := file.Patch
	if !strings.HasSuffix(patch, "\n") {
		patch += "\n"
	}
	return header + "--- " + from + "\n+++ " + to + "\n" + patch
}

// requestDiffState builds, once per file, the viewer state for a request's file.
func (a *app) requestDiffState(item forge.ChangeRequest, file forge.ChangedFile, contextLines int) *editor.DiffState {
	state := &a.changeRequests
	key := fmt.Sprintf("%s|%s|%d", changeRequestKey(item), file.Path, len(file.Patch))
	if state.diffKey == key {
		return state.diffState
	}
	if state.diffKey != "" {
		state.diffCache = append([]requestDiffEntry{{state.diffKey, state.diffState, state.diffErr}}, state.diffCache...)
		if len(state.diffCache) > requestDiffCacheSize {
			state.diffCache = state.diffCache[:requestDiffCacheSize]
		}
	}
	for i, entry := range state.diffCache {
		if entry.key == key {
			state.diffCache = append(state.diffCache[:i:i], state.diffCache[i+1:]...)
			state.diffKey, state.diffState, state.diffErr = key, entry.state, entry.err
			return entry.state
		}
	}
	state.diffKey, state.diffState, state.diffErr = key, nil, ""
	built, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: file.Path},
		repository.Diff{Patch: requestFullPatch(file), Kind: "Request"}, repository.DiffOptions{ContextLines: contextLines})
	if err != nil {
		state.diffErr = safeError(err)
		return nil
	}
	if built != nil {
		built.Font = selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
		built.LineHeight = float32(a.settings.DiffLineHeight)
	}
	state.diffState = built
	a.showWholeFileResult(built, repository.DiffOptions{ContextLines: contextLines}, false)
	return built
}

func fileStatusInitial(status string) string {
	switch strings.ToLower(status) {
	case "added":
		return "A"
	case "deleted", "removed":
		return "D"
	case "renamed":
		return "R"
	}
	return "M"
}

// requestChosenFile is the file the Changes tab shows: the one picked, or the
// first when none is.
func (a *app) requestChosenFile(detail forge.Detail) (forge.ChangedFile, int) {
	for i, file := range detail.Files {
		if file.Path == a.changeRequests.expandedFile {
			return file, i
		}
	}
	return detail.Files[0], 0
}

// changeRequestFiles is the Changes tab as History shows a commit: the files on
// the left, the chosen file's diff beside them in the shared diff viewer, a
// divider between them to drag, and a button to fold the file list away.
// requestFileMenu is the right-click menu of a changed file: its path, its
// address on the hosting site, and the site itself.
func (a *app) requestFileMenu(m *ui.Menu, services uiServices, item forge.ChangeRequest, file forge.ChangedFile) {
	address := requestFileURL(item, file.Path)
	m.Item(tr("Open in browser")).Disabled(address == "" || a.openExternalURL == nil).OnClick(handler(func() {
		a.openExternalURL(address)
	}))
	m.Item(tr("Open in editor")).Disabled(a.snapshot.Root == "" || a.location.IsRemote()).OnClick(handler(func() {
		path := a.repositoryPath(file.Path)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			a.notify("error", tr("Could not open the file"),
				trf("%s is not in the checked out repository. Switch to the request's branch first.", file.Path))
		} else {
			a.launchEditor(path, 0)
		}
	}))
	m.Separator()
	m.Item(tr("Copy path")).OnClick(handler(func() {
		a.notifyCopied(services, "path", file.Path)
	}))
	m.Item(tr("Copy absolute path")).Disabled(a.snapshot.Root == "").OnClick(handler(func() {
		a.notifyCopied(services, "absolute path", a.repositoryPath(file.Path))
	}))
	m.Item(tr("Copy file name")).OnClick(handler(func() {
		a.notifyCopied(services, "file name", filepath.Base(file.Path))
	}))
	m.Item(tr("Copy URL")).Disabled(address == "").OnClick(handler(func() {
		a.notifyCopied(services, "URL", address)
	}))
}

func (a *app) changeRequestFiles(detail forge.Detail, maximized bool) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	item, _ := a.selectedChangeRequest()
	if len(detail.Files) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 0)).Children(func() {
			ui.Text(tr("No changed files reported")).Style(muted, s.Grow(1))
			a.browserLink(tr("All changes in browser"), requestSectionURL(item, "changes"))
		})
		return
	}
	if cr.filesWidth <= 0 {
		cr.filesWidth = 290
	}
	// A plain split: no drawn divider and no rail, only an invisible edge to
	// drag between the files and the diff.
	host := ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8, 0, 0, 0), s.Align(s.Stretch))
	// The folded list leaves a rail just wide enough for its button.
	const railWidth = 26
	const railGap = 6
	// The list's own width: its column, the padding beside it and the edge.
	openWidth := func() float32 { return cr.filesWidth + 4 + 10 }
	animation := ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut}
	// width follows the list's size as it folds or opens; it only holds the
	// clip while that runs, so dragging the edge resizes without a delay.
	width := ui.NewAnimated(openWidth(), animation)
	sliding := ui.NewSignal(false)
	// railShown is what is drawn: the folded list keeps showing until it has
	// slid away.
	railShown := ui.NewSignal(cr.filesCollapsed)
	window := ui.Current()
	var cancel func()
	ui.OnCleanup(safeEvent0(func() {
		if cancel != nil {
			cancel()
		}
	}))
	last := cr.filesCollapsed
	ui.Watch(func() bool { trackUI(); return cr.filesCollapsed }, func(now, _ bool) {
		if now == last {
			return
		}
		last = now
		if cancel != nil {
			cancel()
		}
		from, to := openWidth(), float32(railWidth+railGap)
		if !now {
			from, to = to, openWidth()
			railShown.Set(false)
		}
		if paneCollapseDuration <= 0 {
			railShown.Set(now)
			return
		}
		if sliding.Peek() {
			from = width.Get()
		}
		width.Jump(from)
		sliding.Set(true)
		width.Animate(to, animation)
		cancel = window.After(paneCollapseDuration, safeEvent0(func() {
			sliding.Set(false)
			railShown.Set(cr.filesCollapsed)
		}))
	})
	host.Children(func() {
		wrap := ui.Row().Style(s.NoShrink(true), s.Align(s.Stretch), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				trackUI()
				if sliding.Get() {
					return s.Width(width.Get())
				}
				return s.Attr{}
			}))
		wrap.Children(func() {
			ui.DynamicOn(railShown.Get, func(collapsed bool) {
				if collapsed {
					// The folded file list leaves a slim rail with the way back.
					ui.Column().Style(s.Width(railWidth), s.NoShrink(true), s.Align(s.Center), s.Padding(6, 0), s.Overflow(s.Clip),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) })).Children(func() {
						flatIconButton("Expand changed files", "Expand changed files", paneCollapsedIcon, 15, 3, nil,
							func() { cr.filesCollapsed = false })
					})
					ui.Box().Style(s.Width(railGap), s.NoShrink(true))
					return
				}
				a.changeRequestFileList(detail, item, maximized)
				a.changeRequestFilesEdge()
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 0, 4)).Children(func() {
			a.requestDiffPane(detail, maximized)
		})
	})
}

// changeRequestFilesEdge is a thin line, drawn in the middle of a wider edge
// that takes the drag.
func (a *app) changeRequestFilesEdge() {
	hovered := ui.NewSignal(false)
	edge := ui.Column().Label(tr("Drag to resize")).
		Style(s.Width(10), s.NoShrink(true), s.Align(s.Center), s.Cursor(s.CursorResizeEW))
	edge.OnHover(safeEvent(hovered.Set))
	var from, start float32
	dragging := false
	edge.OnPointer(safeEvent(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button == 0 {
				dragging, from, start = true, a.changeRequests.filesWidth, event.Window.X
			}
		case ui.PointerMove:
			if dragging && event.Window.X != start {
				a.changeRequests.filesWidth = min(max(from+event.Window.X-start, 180), 560)
				redraw()
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	}))
	edge.Children(func() {
		ui.Box().Style(s.Width(1), s.Grow(1), s.Dynamic(func() s.Attr {
			if hovered.Get() {
				return s.Background(s.Palette.Accent)
			}
			return s.Background(s.Palette.Border)
		}))
	})
}

// changeRequestFileList is the changed files with their search.
func (a *app) changeRequestFileList(detail forge.Detail, item forge.ChangeRequest, maximized bool) {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	// The tab and the drawer each keep their own scroll and search field.
	searchRef, fileList := &cr.fileSearch, &cr.fileList
	if maximized {
		searchRef, fileList = &cr.drawerSearch, &cr.drawerFileList
	}
	shown := func() []int {
		query := strings.ToLower(strings.TrimSpace(cr.fileQuery))
		indices := make([]int, 0, len(detail.Files))
		for i, entry := range detail.Files {
			if query == "" || strings.Contains(strings.ToLower(entry.Path+"\n"+entry.PreviousPath), query) {
				indices = append(indices, i)
			}
		}
		return indices
	}
	width := restyled(func(*ui.Theme) s.Attr { return s.Width(cr.filesWidth) })
	ui.Column().Style(width, s.NoShrink(true), s.Gap(6), s.Padding(0, 4, 0, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(folderIcon).Style(s.FontSize(14), muted)
			ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			ui.Badge(strconv.Itoa(len(detail.Files)))
			open := func() bool { return cr.fileSearchOpen }
			words := func(on, off string) func() string {
				return live(func() string {
					if open() {
						return tr(on)
					}
					return tr(off)
				})
			}
			finder := compactIconButton(navButton("")).
				Label(words("Close file finder", "Find a file")).
				Tooltip(words("Close the file search and show every file", "Search the changed files by path")).
				Checked(liveBool(open))
			finder.Style(restyled(func(*ui.Theme) s.Attr {
				if open() {
					return s.Background(s.Palette.Accent.Alpha(0.14))
				}
				return s.Attr{}
			}))
			finder.OnClick(handler(func() {
				cr.fileSearchOpen = !cr.fileSearchOpen
				if !cr.fileSearchOpen {
					cr.fileQuery = ""
				}
			}))
			finder.Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(14), restyled(func(*ui.Theme) s.Attr {
					if open() {
						return s.TextColor(s.Palette.Accent)
					}
					return s.TextColor(s.Palette.Text)
				}))
			})
			flatIconButton("Collapse changed files", "Collapse changed files", paneExpandedIcon, 15, 3, nil,
				func() { cr.filesCollapsed = true })
		})
		ui.Show(liveBool(func() bool { return cr.fileSearchOpen }), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
				input := ui.SearchField(bind(&cr.fileQuery)).Placeholder(tr("Find a file"))
				edit := recordedField(input.Element).Ref(searchRef).AutoFocus().Label(tr("Find a file")).
					Style(s.Grow(1), s.MinWidth(0))
				edit.OnKey(safeEventBool(func(key ui.KeyEvent) bool {
					if key.Key != ui.KeyEscape || key.Mods != 0 {
						return false
					}
					cr.fileSearchOpen, cr.fileQuery = false, ""
					redraw()
					return true
				}))
				ui.Show(liveBool(func() bool { return strings.TrimSpace(cr.fileQuery) != "" }), func() {
					ui.Text(live(func() string { return fmt.Sprintf("%d / %d", len(shown()), len(detail.Files)) })).
						Style(muted, smallText(1))
				})
			})
		})
		ui.Show(liveBool(func() bool { return len(shown()) == 0 }), func() {
			listSearchEmpty("No files match this filter")
		}, func() {
			// Only the rows in view are built: a change of hundreds of files
			// would otherwise lay out all of them.
			services := currentServices()
			appList(fileList, shown, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				entry := detail.Files[i]
				// The room around a row keeps the highlights of neighbors apart.
				ui.Column().Style(s.Width(s.Fill), s.Padding(2, 0)).Children(func() {
					button := navButtonBase().Style(s.Width(s.Fill), s.Gap(7), s.Padding(5, 8), s.Align(s.Center),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
						restyled(func(*ui.Theme) s.Attr {
							if _, chosen := a.requestChosenFile(detail); chosen == i {
								return s.Background(s.Palette.Accent.Alpha(0.16))
							}
							return s.Attr{}
						}))
					button.OnClick(handler(func() { cr.expandedFile = entry.Path }))
					button.PopoverMenu(func(m *ui.Menu) { a.requestFileMenu(m, services, item, entry) })
					button.Children(func() {
						pill(fileStatusInitial(entry.Status), requestFileStatusColor(entry.Status), nil)
						ui.Text(entry.Path).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(entry.Path)
						ui.Text(fmt.Sprintf("+%d", entry.Additions)).Style(s.TextColor(s.Palette.Success), smallText(2))
						ui.Text(fmt.Sprintf("−%d", entry.Deletions)).Style(s.TextColor(s.Palette.Danger), smallText(2))
					})
				})
			}).Label(tr("Changed files")).Style(s.Grow(1), s.MinHeight(0))
		})
	})
}

// requestFileStatusColor is fileStatusColor as a colour of the palette.
func requestFileStatusColor(status string) s.Color {
	switch strings.ToLower(status) {
	case "added":
		return s.Palette.Success
	case "deleted", "removed":
		return s.Palette.Danger
	case "renamed":
		return s.Palette.Accent
	}
	return s.Palette.Warning
}

// requestDiffPane is the chosen file's header and diff, shared by the Changes
// tab and its whole-window view.
func (a *app) requestDiffPane(detail forge.Detail, maximized bool) {
	item, _ := a.selectedChangeRequest()
	ui.DynamicOn(live(func() int { _, chosen := a.requestChosenFile(detail); return chosen }), func(chosen int) {
		file := detail.Files[chosen]
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(file.Path).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(file.Path)
			if file.Status != "" {
				pill(file.Status, requestFileStatusColor(file.Status), nil)
			}
			if file.Patch != "" && !file.Truncated {
				toggleIconButton("Show whole file", func() string { return requestWholeFileTooltip },
					func() bool { return a.diffWholeFile }, a.toggleWholeFile).Children(func() {
					ui.Icon(wholeFileIcon).Style(s.FontSize(14))
				})
			}
			a.diffLayoutButton()
			a.diffWrapButton()
			if !maximized {
				iconButton("Expand diff", "Open the changes in a drawer", expandIcon, nil,
					func() { a.changeRequests.diffMax = true })
			}
		})
		if file.Patch == "" || file.Truncated {
			note := tr("The diff is too large or not provided here.")
			if file.Patch == "" && !file.Truncated {
				note = tr("No text diff here (binary, renamed or empty).")
			}
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Text(note).Style(muted, s.TextAlign(s.Center))
				a.browserLink(tr("View in browser"), requestFileURL(item, file.Path))
			})
			if file.Patch == "" {
				return
			}
		}
		// The usual diff stays until the whole file has been read.
		type reading struct{ whole, ready bool }
		ui.DynamicOn(live(func() reading {
			whole := a.diffWholeFile && !file.Truncated && !requestPatchIsWhole(file)
			return reading{whole, whole && a.changeRequests.wholeFiles[requestWholeFileKey(item, detail, file)] != ""}
		}), func(read reading) {
			shown, contextLines := file, 3
			if read.whole {
				if patch, ok := a.requestWholePatch(item, detail, file); ok {
					shown.Patch, contextLines = patch, wholeFileContextLines
				}
			}
			if state := a.requestDiffState(item, shown, contextLines); state != nil {
				if file.Truncated {
					ui.Text(tr("This diff is shortened.")).Style(s.TextColor(s.Palette.Warning), smallText(1))
				}
				view := editor.DiffView(state).Style(s.Grow(1), s.MinHeight(0))
				ui.AfterFrame(safeEvent0(func() {
					a.restoreReadingPlace(state, view)
					revealChange(state, view)
				}))
			} else if a.changeRequests.diffErr != "" {
				ui.Text(a.changeRequests.diffErr).Style(s.TextColor(s.Palette.Danger))
			}
		})
	})
}

// requestDiffFullscreen is the drawer for a request's changes, as the file
// history has one: files and diff side by side, an outward edge to drag, and a
// click on the dimmed page, Escape or the buttons to close it.
func (a *app) requestDiffFullscreen(overlayTopInset s.Attr) {
	cr := &a.changeRequests
	available := func() bool {
		_, hasItem := a.selectedChangeRequest()
		return cr.detail != nil && len(cr.detail.Files) > 0 && hasItem && a.workspaceTab == sectionPullRequests
	}
	// A drawer with nothing left to show is closed, so it does not come back by
	// itself when another request has loaded.
	ui.Watch(func() bool { trackUI(); return cr.diffMax && !available() }, func(stale, _ bool) {
		if stale {
			cr.diffMax = false
			redraw()
		}
	})
	closeDrawer := func() { cr.diffMax = false }
	modalOverlay(func() bool { return cr.diffMax && available() }, func() {
		back := ui.Row().Modal().Style(s.Position(s.Absolute), s.Left(0), overlayTopInset, s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(0, 0, 0, 0.3)))
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeDrawer))
		if cr.drawerWidth < 30 {
			cr.drawerWidth = 88
		}
		cr.drawerWidth = min(cr.drawerWidth, 98)
		widthOf := func(attr func(width float32) s.Attr) s.Attr {
			return restyled(func(*ui.Theme) s.Attr { return attr(cr.drawerWidth) })
		}
		back.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0),
				widthOf(func(w float32) s.Attr { return s.Width(s.Percent(100 - w)) })).
				Tooltip(tr("Close the changes")).OnClick(handler(closeDrawer))
			ui.Column().Role(ui.RoleDialog).Label(tr("Changed files")).
				Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Padding(islandGap/2),
					widthOf(func(w float32) s.Attr { return s.Width(s.Percent(w)) }),
					themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
				type drawn struct {
					key    string
					detail *forge.Detail
				}
				ui.DynamicOn(live(func() drawn {
					item, _ := a.selectedChangeRequest()
					return drawn{changeRequestKey(item), cr.detail}
				}), func(shown drawn) {
					item, ok := a.selectedChangeRequest()
					if !ok || shown.detail == nil || len(shown.detail.Files) == 0 {
						return
					}
					islandCard(ui.Column().Style(s.Gap(5), s.Padding(10, 12))).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							iconButton("Close the changes", "Escape", chevronLeftIcon, nil, closeDrawer)
							ui.Icon(diffSplitIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
							ui.Text(fmt.Sprintf("%s #%d", changeRequestKind(item.Provider), item.Number)).
								Style(s.FontSize(16), s.FontWeight(s.Bold))
							a.requestTitle(item.Title).Tooltip(item.Title).
								Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
							ui.Badge(fmt.Sprintf("%d %s", len(shown.detail.Files), tr("Changed files")))
							iconButton("Close the changes", "Escape", closeIcon, nil, closeDrawer)
						})
					})
					islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
						a.changeRequestFiles(*shown.detail, true)
					})
				})
			})
			handle := ui.Box().Label(tr("Drag to resize")).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(10),
				s.Translate(-5, 0), s.Cursor(s.CursorResizeEW),
				widthOf(func(w float32) s.Attr { return s.Left(s.Percent(100 - w)) }))
			var from, start float32
			dragging := false
			handle.OnPointer(safeEvent(func(event ui.PointerEvent) {
				switch event.Kind {
				case ui.PointerPress:
					if event.Button == 0 {
						dragging, from, start = true, cr.drawerWidth, event.Window.X
					}
				case ui.PointerMove:
					if total := back.Bounds().W; dragging && total > 0 && event.Window.X != start {
						cr.drawerWidth = min(max(from-(event.Window.X-start)*100/total, 30), 98)
						redraw()
					}
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
			}))
		})
	})
}
