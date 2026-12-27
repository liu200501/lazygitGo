package app

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/flit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *app) codeView() {
	ui.Watch(uiRevision().Get, func(_, _ int) { a.syncCodePage() })
	a.collapsibleContentPaneSplit(a.codeListWidth(), &a.workspacePaneCollapsed[sectionCode],
		"Expand file explorer", a.codeSidebar, a.codeEditorPane)
}

// syncCodePage runs what the page waits on after any change: recovery, queued
// file actions, the file index and the tree built from it.
func (a *app) syncCodePage() {
	a.code.searchIndexWanted = true
	if d := a.activeCodeDocument(); d != nil && d.state != nil && d.state.Buffer != nil {
		v := d.state.Buffer.Version()
		if codeDocumentModified(d) && v != d.editVersion {
			a.code.lastEdit = a.currentCodeNavigationLocation()
		}
		d.editVersion = v
	}
	a.followBookmarkRenames()
	a.syncCodeRecovery()
	a.syncCodeAutoSave()
	a.applyPendingCodeActions()
	a.ensureCodeFiles()
	a.restoreLastCodeFile()
	a.ensureCodeSearchIndex()
	a.syncGoLanguageServer()
	a.syncExplorerScope()
	if a.code.filter != a.code.appliedFilter || a.code.treeDirty {
		a.syncCodeTree()
	}
}

func (a *app) codeSidebar() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(4), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			a.codeWorkspaceFolderButton()
			ui.Show(live(func() bool { return a.code.searchFolder != "" }), func() {
				flatIconButton("Open entire repository", "Clear the workspace folder scope", arrowUpIcon, 14, 4, nil, func() {
					a.openCodeWorkspaceFolderInExplorer("")
				})
			})
			a.repositoryExternalEditorButton()
			a.codeSearchIndexButton()
			flatIconButton("Refresh files", "Reload the repository file list", refreshIcon, 14, 4,
				live(func() bool { return a.code.filesLoading || a.code.fileOperationBusy }), func() {
					a.code.filesLoaded = false
					a.requestCodeFiles()
				})
			paneCollapseButton(&a.workspacePaneCollapsed[sectionCode], "Collapse file explorer")
		})
		recordedChoice(ui.Segmented(bind(&a.code.sidebar), tr("Files"), tr("Search")).Element, &a.code.sidebar, 2).Label(tr("Code sidebar"))
		ui.DynamicOn(live(func() bool { return a.code.sidebar == codeSidebarSearch }), func(search bool) {
			if search {
				a.codeSearchSidebar()
				return
			}
			a.codeFileExplorer()
		})
	})
}

func (a *app) codeFileExplorer() {
	a.editorScopeSelector(true)
	// The filter keeps its own breathing room below, as small as the sidebar's
	// gaps; the root row and the tree rows are consecutive list rows.
	explorer := ui.Column().Style(s.Grow(1), s.MinHeight(0))
	explorer.Children(func() {
		field := searchField(bind(&a.code.filter))
		field.Placeholder(tr("Filter files"))
		field.OnChange(handler(func() {
			if a.code.treeDirty || a.code.appliedFilter != a.code.filter {
				a.syncCodeTree()
			}
		}))
		field.OnSubmit(handler(a.openSelectedCodeFile))
		a.sectionSearch[sectionCode] = recordedField(field.Element).Label(tr("Quick open")).Style(s.Margin(0, 0, 4, 0))
		unfiltered := live(func() bool { return strings.TrimSpace(a.code.filter) == "" })
		ui.Show(unfiltered, a.codeRepositoryRootRow)
		// A listing by folder needs no word, but for what the filter covers.
		ui.Show(live(func() bool { return a.code.lazy && strings.TrimSpace(a.code.filter) != "" && a.nameSearchNote() != "" }), func() {
			ui.Text(live(a.nameSearchNote)).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(live(func() bool { return a.code.filesTruncated && !a.code.lazy }), func() {
			ui.Text(live(func() string {
				return trf("Too many files; showing the first %d in this folder", plainFileLimit)
			})).Style(smallText(1), s.TextColor(s.Palette.Warning))
		})
		type explorerState struct {
			folded, loading, filtered, plain bool
			failed                           string
			empty                            bool
		}
		ui.DynamicOn(live(func() explorerState {
			filtered := strings.TrimSpace(a.code.filter) != ""
			return explorerState{
				folded: !filtered && a.code.rootCollapsed,
				// Reading the list again, as after a file was added or staged,
				// keeps the tree on screen where the reader left it.
				loading: a.code.explorer.loading || a.code.filesLoading && len(a.code.rows) == 0,
				failed:  a.code.filesError, empty: len(a.code.rows) == 0,
				filtered: filtered, plain: a.editorOnlyWorkspace(),
			}
		}), func(state explorerState) {
			// Below whatever the explorer shows, the blank area offers the
			// workspace menu: New File and New Folder stay reachable when the
			// root is folded, while files load, and when the list failed.
			blank := func(build func()) {
				services := currentServices()
				area := ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Workspace folder"))
				area.PopoverMenu(safeEvent(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) }))
				area.Children(build)
			}
			switch {
			case state.folded:
				blank(func() {})
			case state.loading:
				blank(func() { loadingPane("Loading files", "Loading files…") })
			case state.failed != "":
				blank(func() {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(8)).Children(func() {
						ui.Text(tr("The file list could not be read.")).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
						ui.Text(state.failed).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
						navButton(tr("Try again")).OnClick(handler(a.requestCodeFiles))
					})
				})
			case state.empty:
				message := "This repository has no files"
				if state.plain {
					message = "This folder has no files"
				}
				if state.filtered || a.code.explorer.scope != scopeWorkspace {
					message = "No files match this filter"
				}
				// An empty folder is all blank area: it offers the same menu.
				services := currentServices()
				empty := ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Workspace folder"))
				empty.PopoverMenu(safeEvent(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) }))
				empty.Children(func() { listSearchEmpty(message) })
			default:
				a.codeFileTree(state.filtered)
			}
		})
	})
	// Files and folders dropped between rows belong to the visible workspace
	// root. More specific folder rows still receive their own drops first.
	a.codeTransferDrop(explorer, func() string { return a.code.searchFolder })
}

// codeTransferDrop takes native files dropped on element into the directory
// the explorer is showing.
func (a *app) codeTransferDrop(element ui.Element, directory func() string) {
	a.workspaceTransferDropTarget(element, ui.Untrack(directory), ui.Untrack(ui.Current().Theme).Accent.Alpha(0.16))
}

// codeExplorerDragSlop is how far, in DIPs, the pointer must travel from a
// press on a file tree row before it is a drag. Wavering of a hand within it is
// still a click, so a click does not move an entry by accident.
const codeExplorerDragSlop = 10

// codeMoveIsNoop says dropping source into the directory destination changes
// nothing: it is already there, or the drop is on itself or inside itself.
func codeMoveIsNoop(source, destination string) bool {
	return destination == source || destination == codeParentDirectory(source) || strings.HasPrefix(destination, source+"/")
}

// codeMoveDrop lets an explorer entry be dragged onto element, which moves it
// into the directory target names.
func (a *app) codeMoveDrop(element ui.Element, target func() string) {
	element.OnDrop(safeEvent2(func(dragged codeExplorerDrag, _ ui.Point) {
		if a.code.fileOperationBusy {
			return
		}
		// Letting go where the entry already is, or inside itself, moves
		// nothing: a click that wavered must not end as an error.
		if codeMoveIsNoop(dragged.path, target()) {
			return
		}
		a.moveDraggedCodeItem(dragged.path, target())
		a.changed()
	}))
	over := ui.NewSignal(false)
	element.OnDragOver(safeEvent2(func(_ codeExplorerDrag, inside bool) { over.Set(inside) }))
	element.Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Background(s.Palette.Accent.Alpha(0.16))
		}
		return s.Attr{}
	}))
}

// rowMuted is a list row's secondary text color, which the chosen row's
// accent fill replaces.
func rowMuted(row ui.ListRow) s.Attr {
	return s.Dynamic(func() s.Attr {
		if row.Selected() {
			return s.TextColor(s.Palette.AccentText)
		}
		return s.TextColor(s.Palette.TextMuted)
	})
}

// codeTreeItem is an explorer row with what it shows besides its path, so the
// row is rebuilt when any of it changes.
type codeTreeItem struct {
	row     fileTreeRow
	status  string
	tint    s.Color
	tinted  bool
	folded  bool
	indexed int
}

func (a *app) codeTreeItems(theme *ui.Theme) []codeTreeItem {
	marks := a.codeChangeMarks()
	highlight := !a.settings.NoHighlightChanges
	items := make([]codeTreeItem, len(a.code.rows))
	ignoredFiles := a.code.ignoredFileSet()
	ignored := func(p string) bool {
		if ignoredFiles[p] {
			return true
		}
		for directory := p; directory != "." && directory != "/" && directory != ""; directory = path.Dir(directory) {
			if _, ok := a.code.ignoredDirs[directory]; ok {
				return true
			}
		}
		return false
	}
	for index, row := range a.code.rows {
		item := codeTreeItem{row: row, indexed: index}
		if !a.code.lazy && len(ignoredFiles)+len(a.code.ignoredDirs) > 0 && ignored(row.path) {
			// Ignored entries are dimmed, as in VS Code.
			item.tint, item.tinted = theme.TextMuted, true
		}
		if row.isDirectory() {
			item.folded = a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, row.path)]
			if color, changed := marks.folderColor(theme, row.path); highlight && changed {
				item.tint, item.tinted = color, true
			}
		} else if file, changed := marks.files[row.path]; changed {
			item.status = strings.TrimSpace(file.Status)
			item.tint = theme.Warning
			if highlight {
				item.tint, item.tinted = statusColor(theme, file), true
			}
		}
		items[index] = item
	}
	return items
}

// codeRemoteRowHeight is the least height of a remote workspace's rows,
// which hold the buttons of a transfer.
const codeRemoteRowHeight float32 = 32

// codeRowHeight is the height of a row of the explorer.
func (a *app) codeRowHeight() float32 {
	height := a.listRowHeight()
	if a.remoteTransfersAvailable() {
		height = max(height, codeRemoteRowHeight)
	}
	return height
}

// codeRowStyle gives an explorer row the chosen height, its content
// starting indent from the left.
func (a *app) codeRowStyle(indent float32) s.Attr {
	return s.Of(s.Padding(1, 8, 1, indent), s.Dynamic(func() s.Attr {
		trackUI()
		return s.MinHeight(a.codeRowHeight())
	}))
}

// Keep the context target visible when focus and hover move into the menu.
// Mark it on menu creation, which also covers keyboard and Control-click.
func codeTreeMenu(row ui.Element, build func(*ui.Menu)) {
	window := ui.Current()
	active := false
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		active = true
		build(m)
	}))
	row.Style(s.Dynamic(func() s.Attr {
		if !window.PopoverMenuOpen() {
			active = false
		}
		if active {
			return themed(func(t *ui.Theme) s.Attr { return s.Background(t.Accent.Mix(t.AccentText, 0.14)) })
		}
		return s.Attr{}
	}))
}

func (a *app) codeFileTree(filtered bool) {
	services := currentServices()
	a.code.list.Selected = &a.code.selectedRow
	a.code.list.Chosen = func(index int) { a.selectCodeRow(index) }
	guides := treeGuidesOf(func() []fileTreeRow { return a.code.rows })
	theme := ui.Untrack(ui.Current().Theme)
	list := a.keyboardList(&a.code.list, func() []codeTreeItem { return a.codeTreeItems(theme) },
		func(item codeTreeItem) codeTreeItem {
			item.indexed = 0
			return item
		},
		func(entry codeTreeItem, row ui.ListRow) {
			item := entry.row
			choose := func() { a.selectCodeRow(row.Index()) }
			menu := func(m *ui.Menu) {
				a.codeExplorerMenu(m, item, services)
				a.remoteTransferExplorerMenu(m, item)
			}
			if item.isDirectory() {
				var tint *s.Color
				if entry.tinted {
					tint = &entry.tint
				}
				directory := a.tintedDirectoryRow(codeFileTreeScope, item, row.Selected, tint, func() {
					choose()
					// The row folds its directory after this; the tree is rebuilt
					// once, on the change that follows.
					a.code.treeDirty = true
				})
				directory.Style(a.codeRowStyle(float32(8 + treeIndentStep*item.depth)))
				dragging := false
				guides.decorateUnless(directory, item, row, &dragging).Drag(codeExplorerDrag{path: item.path}).DragStartDistance(codeExplorerDragSlop).
					OnDragging(safeEvent(func(on bool) { dragging = on; directory.Repaint() }))
				dragCard(directory, row.Selected)
				directory.ObserveInput(a.rightClickChooses(choose))
				codeTreeMenu(directory, menu)
				a.codeMoveDrop(directory, func() string { return item.path })
				a.codeTransferDrop(directory, func() string { return item.path })
				return
			}
			button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center),
				a.codeRowStyle(float32(8+16*item.depth))).
				Label(tr("Open") + " " + item.path)
			dragCard(button.Drag(codeExplorerDrag{path: item.path}).DragStartDistance(codeExplorerDragSlop), row.Selected)
			observe := a.rightClickChooses(choose)
			pin := handler(func() {
				choose()
				a.openPinnedCodeFile(item.path, 0)
			})
			button.ObserveInput(safeEvent(func(event ui.InputEvent) {
				observe(event)
				if event.Kind == ui.InputPointerDown && event.Clicks == 2 {
					pin()
				}
			}))
			codeTreeMenu(button, menu)
			button.OnClick(handler(func() {
				choose()
				a.openCodeFile(item.path, 0)
			}))
			dragging := false
			button.OnDragging(safeEvent(func(on bool) { dragging = on; button.Repaint() }))
			// Dropped on a file, an entry joins that file's folder.
			a.codeMoveDrop(button, func() string { return codeParentDirectory(item.path) })
			guides.decorateUnless(button, item, row, &dragging).Children(func() {
				fileTypeMark(item.path, 13, row.Selected)
				tint := s.Dynamic(func() s.Attr {
					if row.Selected() {
						return s.Attr{}
					}
					// Like VS Code: a file with problems is named in their color.
					if errors, warnings := a.codeProblemCounts(item.path); errors+warnings > 0 {
						if errors > 0 {
							return s.TextColor(s.Palette.Danger)
						}
						return s.TextColor(s.Palette.Warning)
					}
					if !entry.tinted {
						return s.Attr{}
					}
					return s.TextColor(entry.tint)
				})
				if !filtered {
					ui.Text(item.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), tint)
				} else {
					// A search lists whole paths. In a narrow pane the start
					// gives way before the folders next to the file.
					button.Tooltip(item.path)
					foundPathLabel(item.path, tint)
				}
				ui.Show(live(func() bool {
					errors, warnings := a.codeProblemCounts(item.path)
					return errors+warnings > 0
				}), func() {
					ui.Text(live(func() string {
						errors, warnings := a.codeProblemCounts(item.path)
						return strconv.Itoa(errors + warnings)
					})).Style(smallText(4), s.FontWeight(s.Bold), s.LineHeight(1), s.NoShrink(true), s.Padding(1, 3), cornerRadius(999), s.Dynamic(func() s.Attr {
						// A filled pill, so it stays red on a selected row too.
						if errors, _ := a.codeProblemCounts(item.path); errors > 0 {
							return s.Of(s.Background(s.Palette.Danger), s.TextColor(s.RGB(255, 255, 255)))
						}
						return s.Of(s.Background(s.Palette.Warning), s.TextColor(s.RGB(30, 30, 30)))
					}))
				})
				// The bookmarked-files list says how many each file has.
				ui.Show(live(func() bool {
					return a.code.explorer.scope == scopeBookmarked && a.bookmarkCount(item.path) > 0
				}), func() {
					pillBadge(live(func() string { return strconv.Itoa(a.bookmarkCount(item.path)) })).
						Tooltip(live(func() string { return trf("%d bookmarks in this file", a.bookmarkCount(item.path)) }))
				})
				if entry.status != "" {
					ui.Text(entry.status).Style(smallText(1), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
						if row.Selected() {
							return s.TextColor(s.Palette.AccentText)
						}
						return s.TextColor(entry.tint)
					}))
				}
			})
		})
	// Under the root row the tree sits one step in, so it reads as the root's
	// children instead of a sibling list.
	indent := float32(0)
	if !filtered {
		indent = treeIndentStep
	}
	list.Element.Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, 0, indent))
	// Rows carry their own menus, so this one opens on the blank area below
	// them, as a file explorer's does: it acts on the workspace.
	list.Element.PopoverMenu(safeEvent(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) }))
	// Let go on the blank area below the rows, an entry moves to the workspace
	// root, as on the root row.
	a.codeMoveDrop(list.Element, func() string { return a.code.searchFolder })
}

// codeParentDirectory is the folder holding file, "" for the top level.
func codeParentDirectory(file string) string {
	if dir := path.Dir(file); dir != "." && dir != "/" {
		return dir
	}
	return ""
}

// codeRepositoryRootRow makes the opened workspace root a real creation and
// drop target. A nested workspace has no ancestor rows outside that root.
func (a *app) codeRepositoryRootRow() {
	label := func() string {
		if a.code.searchFolder != "" {
			return tr("Workspace root") + " " + a.code.searchFolder
		}
		if !a.editorOnlyWorkspace() {
			return tr("Repository root")
		}
		// A plain folder is named by its own name; the full path waits in the tooltip.
		name := filepath.Base(filepath.Clean(a.snapshot.Root))
		if name == "." || name == string(filepath.Separator) || name == "" {
			return a.snapshot.Root
		}
		return name
	}
	// The root row is laid out like a directory row (arrow, icon, name at the
	// same left edge) so the tree reads as one column, and it folds the lot.
	services := currentServices()
	root := navButtonBase().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), a.codeRowStyle(8),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Hover(s.Background(s.Palette.SurfaceHover)))
	root.Label(live(func() string {
		action := "Collapse directory"
		if a.code.rootCollapsed {
			action = "Expand directory"
		}
		return tr(action) + " " + label()
	})).Tooltip(live(func() string {
		if a.code.searchFolder != "" {
			return a.repositoryPath(a.code.searchFolder)
		}
		return a.snapshot.Root
	}))
	root.Children(func() {
		ui.DynamicOn(live(func() bool { return a.code.rootCollapsed }), func(folded bool) {
			treeDisclosure(folded, ui.Untrack(ui.Current().Theme).TextMuted)
		})
		ui.Icon(folderOpenIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Text(live(label)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
	root.OnClick(handler(func() { a.code.rootCollapsed = !a.code.rootCollapsed }))
	codeTreeMenu(root, func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) })
	folder := func() string { return a.code.searchFolder }
	a.codeMoveDrop(root, folder)
	a.codeTransferDrop(root, folder)
}

// codeWorkspaceFolderButton keeps the current workspace in the compact header.
// Editing lives in a dialog so navigation cannot change the path accidentally.
func (a *app) codeWorkspaceFolderButton() {
	workspace := func() string {
		if folder, ok := normalizedCodeSearchFolder(a.code.searchFolder); ok && folder != "" {
			return filepath.Join(a.snapshot.Root, filepath.FromSlash(folder))
		}
		return a.snapshot.Root
	}
	button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Padding(4),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("Change workspace folder")).Tooltip(live(workspace))
	button.Children(func() {
		ui.Icon(folderOpenIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		ui.Text(live(func() string { return filepath.Base(filepath.Clean(workspace())) })).
			Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
	button.OnClick(handler(a.openCodeWorkspaceFolderForm))
}

func (a *app) codeSearchSidebar() {
	a.editorScopeSelector(false)
	a.codeTagMenu()
	submit := handler(a.beginCodeSearch)
	ui.Show(live(a.codeSearchIndexStoppedBannerShown), a.codeSearchIndexStoppedBanner)
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		input := searchField(bind(&a.code.searchQuery))
		input.Placeholder(tr("Search in files"))
		input.OnChange(handler(a.codeSearchQueryChanged))
		input.OnSubmit(safeEvent0(submit))
		a.code.searchFocus = recordedField(input.Element).Label(tr("Search in files")).Style(s.Grow(1))
		focusOnRequest(a.code.searchFocus, &a.code.searchFocusWanted)
	})
	// Match options stay left-aligned; disclosure and filters form a quiet
	// toolbar on the right, following the familiar editor-search layout.
	ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
		a.codeSearchOptionButton("Aa", "Match case", &a.code.searchCaseSensitive)
		a.codeSearchOptionButton("ab", "Match whole word", &a.code.searchWholeWord)
		a.codeSearchOptionButton(".*", "Use regular expression", &a.code.searchRegularExpr)
		ui.Spacer()
		a.codeSearchSortButton()
		filterButton("File filters", "Show or hide include and exclude globs", 12, 12, 3,
			func() bool {
				return a.code.searchFiltersOpen || strings.TrimSpace(a.code.searchInclude) != "" ||
					strings.TrimSpace(a.code.searchExclude) != ""
			}, func() { a.code.searchFiltersOpen = !a.code.searchFiltersOpen })
		flatToggleIconButton("Toggle replace", "Show or hide replace", chevronDownIcon, 12, 3,
			func() bool { return a.code.searchReplaceOpen }, func() {
				if a.code.scope.readOnlySearch() {
					a.notify("warning", tr("Diff search is read-only"), "")
					return
				}
				a.code.searchReplaceOpen = !a.code.searchReplaceOpen
				a.code.searchReplaceError = ""
				a.code.searchReplaceStatus = ""
			})
	})
	ui.Show(live(func() bool { return a.code.searchFiltersOpen }), func() {
		include := textInput(bind(&a.code.searchInclude))
		include.Placeholder(tr("files to include"))
		include.OnSubmit(safeEvent0(submit))
		recordedField(include.Element).Label(tr("Files to include"))
		exclude := textInput(bind(&a.code.searchExclude))
		exclude.Placeholder(tr("files to exclude"))
		exclude.OnSubmit(safeEvent0(submit))
		recordedField(exclude.Element).Label(tr("Files to exclude"))
	})
	// Replacement is the final input row, below both optional file filters.
	ui.Show(live(func() bool { return a.code.searchReplaceOpen }), a.codeSearchReplaceRow)
	ui.DynamicOn(live(func() string { return a.code.searchReplaceError }), func(failed string) {
		if failed != "" {
			ui.Text(failed).Style(s.TextColor(s.Palette.Danger), smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(failed)
		}
	})
	type replaced struct {
		status string
		undo   bool
	}
	ui.DynamicOn(live(func() replaced {
		return replaced{a.code.searchReplaceStatus, len(a.code.searchReplaceUndo.files) > 0 && !a.code.searchReplaceRunning}
	}), func(state replaced) {
		if state.status == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(state.status).Style(s.TextColor(s.Palette.TextMuted), smallText(1),
				s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).Tooltip(state.status)
			if state.undo {
				navButton(tr("Undo")).Label(tr("Undo Replace All")).
					Tooltip(tr("Put back the original text in the files this replacement changed on disk")).
					OnClick(handler(a.undoCodeSearchReplace))
			}
		})
	})
	a.codeSearchIndexingAlert()
	ui.DynamicOn(live(func() string {
		if index := a.code.searchIndex; a.code.searchNotice != "" && a.code.searchBuffersOnly && len(a.code.searchResults) == 0 && index.busy {
			if index.opening {
				return "" // the alert above says it
			}
			// A check may have turned into a build since the search was asked for.
			return a.codeSearchIndexNotice()
		}
		return a.code.searchNotice
	}), func(notice string) {
		if notice != "" {
			ui.Text(notice).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		}
	})
	ui.DynamicOn(live(func() string { return a.code.searchError }), func(failed string) {
		if failed != "" {
			ui.Text(failed).Style(s.TextColor(s.Palette.Danger), smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(failed)
		}
	})
	type results struct {
		busy                             string
		idle, none, loadingMore, noticed bool
	}
	ui.DynamicOn(live(func() results {
		state := results{idle: a.code.searchSubmitted == "", none: len(a.code.searchResults) == 0, loadingMore: a.code.searchLoadingMore,
			noticed: a.code.searchNotice != ""}
		if a.code.filesLoading {
			state.busy = "Loading files"
		} else if a.code.searchRunning && !a.code.searchLoadingMore {
			state.busy = "Searching files"
		}
		return state
	}), func(state results) {
		switch {
		case state.busy != "":
			loadingPane(state.busy, state.busy+"…")
		case state.idle:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("Search your workspace")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Type to find text across files. Use the options above to refine your search.")).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.TextAlign(s.Center), s.MaxWidth(300))
			})
		case state.noticed && state.none:
			// The notice above says why there are no results yet.
		case state.none:
			listSearchEmpty("No matches found")
		default:
			a.codeSearchResultList(state.loadingMore)
		}
	})
}

func (a *app) codeSearchReplaceRow() {
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border), s.Margin(2, 0))
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		ui.Icon(replaceAllIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		// The field is a frame holding the bare input and, at its end, the
		// preserve-case toggle, as the match options sit in editors' fields.
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Padding(0, 3, 0, 8),
			s.Height(30), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius)) }),
			s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
			input := ui.TextInputBase(bind(&a.code.searchReplaceQuery))
			input.Placeholder(tr("Replace with"))
			input.OnSubmit(handler(a.requestCodeSearchReplaceAll))
			a.code.searchReplaceFocus = recordedField(input.Element).Label(tr("Replace in files")).
				Style(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.Height(26))
			focusOnRequest(a.code.searchReplaceFocus, &a.code.searchReplaceFocusWanted)
			ui.Show(live(func() bool { return a.code.searchReplaceRunning }), func() {
				ui.Spinner().Label(tr("Replacing matches"))
			})
			a.codeSearchToggleButton("AB", "Preserve case", &a.code.searchPreserveCase, false)
		})
		tooltip := tr("Replace all matches in the selected files")
		// A disabled anchor suppresses its own tooltip. The enabled,
		// non-interactive wrapper preserves the explanation without
		// making the replacement action itself clickable. Clicking asks for
		// confirmation before any file is written.
		ui.Row().Tooltip(tooltip).Children(func() {
			disabled := live(func() bool {
				return a.code.searchReplaceRunning || a.code.searchRunning || a.code.filesLoading ||
					a.code.searchSubmitted == "" || !a.hasWritableSearchResults() || a.code.searchError != "" || a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery)
			})
			button := compactIconButton(navButtonBase())
			button.Label(tr("Replace All")).Tooltip(tooltip).Disabled(liveBool(disabled)).OnClick(handler(a.requestCodeSearchReplaceAll))
			button.Children(func() {
				ui.Icon(replaceAllIcon).Style(s.FontSize(14))
			})
		})
	})
}

// codeSearchItem is a result row with what it shows, so it is rebuilt when a
// file folds or a new search gives the row another match.
type codeSearchItem struct {
	row       codeSearchRow
	match     flit.Match
	collapsed bool
	// previewing is true while the replace field is open: a match then shows
	// what its text becomes. It is part of the item so that typing a new
	// replacement rebuilds the rows.
	previewing  bool
	replacement string
	preserve    bool
}

func (a *app) codeSearchItems() []codeSearchItem {
	items := make([]codeSearchItem, 0, len(a.code.searchRows))
	for _, row := range a.code.searchRows {
		item := codeSearchItem{row: row}
		if row.isFile() {
			item.collapsed = a.code.searchCollapsed[row.path]
		} else if row.match >= 0 && row.match < len(a.code.searchResults) {
			item.match = a.code.searchResults[row.match]
			if a.code.searchReplaceOpen && !a.code.scope.readOnlySearch() && searchMatchDiff(item.match) == nil && !item.match.InLargeFile() {
				item.previewing, item.replacement, item.preserve = true, a.code.searchReplaceQuery, a.code.searchPreserveCase
			}
		}
		items = append(items, item)
	}
	return items
}

func (a *app) codeSearchResultList(loadingMore bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(live(func() string {
			matches, files := len(a.code.searchResults), codeSearchResultFileCount(a.code.searchResults)
			// Counts are only a lower bound while the single completing scan
			// collects matches beyond the initial page.
			if a.code.searchLoadingMore {
				return trf("%d+ matches in %d+ files", matches, files)
			}
			return trf("%d matches in %d files", matches, files)
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		if loadingMore {
			ui.Spinner().Label(tr("Completing search"))
		}
	})
	// Selection alone does not open results while navigating. Enter opens the
	// chosen match through keyboardEnter; a pointer click opens it directly.
	a.code.searchList.Selected = &a.code.searchSelectedRow
	a.code.searchList.Chosen = func(index int) { a.selectCodeSearchRow(index) }
	list := a.keyboardList(&a.code.searchList, a.codeSearchItems,
		func(item codeSearchItem) codeSearchItem { return item },
		func(item codeSearchItem, row ui.ListRow) {
			if item.row.isFile() {
				a.codeSearchFileRow(row, item.row, item.collapsed)
				return
			}
			a.codeSearchMatchRow(row, item.match, item)
		})
	list.Element.Style(s.Grow(1), s.MinHeight(0))
}

func (a *app) codeSearchOptionButton(text, label string, active *bool) {
	a.codeSearchToggleButton(text, label, active, true)
}

func (a *app) codeSearchToggleButton(text, label string, active *bool, rerun bool) {
	on := live(func() bool { return *active })
	button := compactIconButton(navButtonBase()).Style(s.Width(24), s.Height(24)).
		Label(tr(label)).Tooltip(tr(label)).Checked(on)
	button.Style(selectedButtonLook(on), s.Dynamic(func() s.Attr {
		if on() {
			return s.Attr{}
		}
		return s.Hover(s.Background(s.Palette.SurfaceHover))
	}))
	button.Children(func() {
		ui.Text(text).Style(smallText(1), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(s.Palette.AccentText)
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
	})
	button.OnClick(handler(func() {
		*active = !*active
		if rerun && a.code.searchSubmitted != "" {
			a.beginCodeSearch()
		}
	}))
}

func codeSearchResultFileCount(matches []flit.Match) int {
	files := make(map[string]struct{})
	for _, match := range matches {
		files[match.Path] = struct{}{}
	}
	return len(files)
}

func (a *app) codeSearchFileRow(row ui.ListRow, item codeSearchRow, collapsed bool) {
	arrow, action := chevronDownIcon, "Collapse file results"
	if collapsed {
		arrow, action = chevronRightIcon, "Expand file results"
	}
	muted := rowMuted(row)
	label := codePathLabel(item.path)
	button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Padding(5, 7)).
		Label(tr(action) + " " + label).Tooltip(label)
	button.Children(func() {
		ui.Icon(arrow).Style(muted, s.FontSize(14), s.NoShrink(true))
		fileTypeMark(label, 12, row.Selected)
		ui.Show(live(func() bool { return codeDocumentModified(a.code.documents[item.path]) }), func() {
			ui.Text("●").Style(s.FontSize(10), muted).Label(tr("Unsaved changes"))
		})
		ui.Text(filepath.Base(label)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(label)
		ui.Textf("%d", item.matches).Style(muted, smallText(1))
	})
	button.OnClick(handler(func() {
		a.code.searchSelectedRow = row.Index()
		a.toggleCodeSearchFile(item.path)
	}))
}

func (a *app) codeSearchMatchRow(row ui.ListRow, match flit.Match, item codeSearchItem) {
	text := strings.TrimSpace(match.Text)
	column := match.Column - 1
	column -= len(match.Text) - len(strings.TrimLeft(match.Text, " \t\r\n"))
	label := fmt.Sprintf("%s:%d:%d: %s", codePathLabel(match.Path), match.Line, match.Column, text)
	button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Padding(4, 7, 4, 26)).
		Label(tr("Open") + " " + label)
	button.Children(func() {
		number := fmt.Sprint(match.Line)
		if hit := searchMatchDiff(match); hit != nil {
			number = hit.sign + number
			if hit.kind == "Staged" {
				number = "S" + number
			}
		}
		ui.Text(number).Style(s.Width(48), s.TextAlign(s.End), smallText(1), rowMuted(row))
		theme := ui.Untrack(ui.Current().Theme)
		ui.RichText(func() {
			spans := codeSearchMatchHighlightSpansAt(text, a.code.searchSubmittedOptions, theme, column)
			if item.previewing {
				spans = codeSearchReplacePreviewSpansAt(text, a.code.searchSubmittedOptions, item.replacement, item.preserve, theme, column)
			}
			for _, span := range spans {
				ui.Text(span.Text).Style(span.Style)
			}
		}).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
	button.OnClick(handler(func() {
		a.selectCodeSearchRow(row.Index())
		a.openCodeSearchMatch(match)
	}))
	pin := handler(func() {
		a.selectCodeSearchRow(row.Index())
		a.openCodeSearchMatchMode(match, true)
	})
	button.ObserveInput(safeEvent(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown && event.Clicks == 2 {
			pin()
		}
	}))
}

func codeSearchHighlightSpans(text, query string, caseSensitive bool, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpans(text, flit.Options{Query: query, CaseSensitive: caseSensitive}, theme)
}

func codeSearchMatchHighlightSpans(text string, options flit.Options, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpansAt(text, options, theme, -1)
}

// codeSearchMatchHighlightSpansAt distinguishes repeated matches on one line.
// The fallback retains highlighting for synthetic rows and truncated snippets
// whose original source column cannot be mapped directly into the display text.
func codeSearchMatchHighlightSpansAt(text string, options flit.Options, theme *ui.Theme, column int) []ui.Span {
	start, end := -1, -1
	if column >= 0 && column <= len(text) {
		start, end = flit.FirstRange(text[column:], options)
		if start >= 0 {
			start += column
			end += column
		}
	}
	if start < 0 {
		start, end = flit.FirstRange(text, options)
	}
	if start < 0 {
		return []ui.Span{{Text: text}}
	}
	spans := make([]ui.Span, 0, 3)
	if start > 0 {
		spans = append(spans, ui.Span{Text: text[:start]})
	}
	spans = append(spans, ui.Span{Text: text[start:end], Style: s.Background(theme.Warning.Alpha(0.38))})
	if end < len(text) {
		spans = append(spans, ui.Span{Text: text[end:]})
	}
	return spans
}

// codeSearchReplacePreviewSpansAt is the line as Replace All would leave it:
// the matched text struck through in red, the text that replaces it in green.
// It uses the planner Replace All itself uses, so the preview cannot differ
// from the result.
func codeSearchReplacePreviewSpansAt(text string, options flit.Options, replacement string, preserveCase bool, theme *ui.Theme, column int) []ui.Span {
	spans := codeSearchMatchHighlightSpansAt(text, options, theme, column)
	start, end := -1, -1
	if column >= 0 && column <= len(text) {
		if a, b := flit.FirstRange(text[column:], options); a >= 0 {
			start, end = a+column, b+column
		}
	}
	if start < 0 {
		start, end = flit.FirstRange(text, options)
	}
	if start < 0 {
		return spans
	}
	value := replacement
	if expression, err := options.RegularExpression(); err != nil {
		return spans
	} else if options.RegularExpr && expression != nil {
		for _, match := range flit.LineRanges(text, options, expression) {
			if match[0] == start && match[1] == end {
				value = string(expression.ExpandString(nil, replacement, text, match))
				break
			}
		}
	}
	if preserveCase && !options.CaseSensitive {
		value = flit.PreserveCase(text[start:end], value)
	}
	out := make([]ui.Span, 0, 4)
	if start > 0 {
		out = append(out, ui.Span{Text: text[:start]})
	}
	out = append(out, ui.Span{Text: text[start:end], Style: s.Of(s.Background(theme.Danger.Alpha(0.3)), s.Strikethrough(true))})
	if value != "" {
		out = append(out, ui.Span{Text: value, Style: s.Background(theme.Success.Alpha(0.3))})
	}
	if end < len(text) {
		out = append(out, ui.Span{Text: text[end:]})
	}
	return out
}

type codeLanguageServerStatus struct {
	id         string
	name       string
	custom     bool
	running    bool
	starting   bool
	analyzing  bool
	missing    bool
	installing bool
	removing   bool
	canEnable  bool
	failed     bool
	stopped    bool
	detail     string
}

// codeLanguageServerStatuses includes every live workspace server, not just
// the one associated with the active extension. Profile order keeps the hover
// panel stable as documents open and close.
func (a *app) codeLanguageServerStatuses() []codeLanguageServerStatus {
	statuses := make([]codeLanguageServerStatus, 0, len(a.lsp.additional)+1)
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		status := codeLanguageServerStatus{id: profile.ID, name: profile.Name, custom: profile.Custom,
			installing: a.lsp.installing[profile.ID]}
		if profile.ID == goLanguageServerID {
			status.running = a.lsp.goServer != nil
			status.starting = a.lsp.goStarting
			status.missing = a.lsp.goMissing
			status.failed = a.lsp.goError != ""
			status.detail = a.lsp.goError
		} else if server := a.lsp.additional[profile.ID]; server != nil {
			status.running = server.connection != nil
			status.starting = server.starting
			status.analyzing = server.analyzing
			status.missing = server.missing
			status.failed = server.error != ""
			status.detail = server.error
			if status.detail == "" {
				status.detail = server.statusDetail
			}
		} else {
			continue
		}
		status.stopped = a.lsp.stopped[profile.ID] && !status.running
		if status.running || status.starting || status.installing || status.missing || status.failed || status.stopped {
			statuses = append(statuses, status)
		}
	}
	return statuses
}

// codeLanguageServerRows keeps workspace statuses and offers setup for the
// current file even before its primary server has been enabled.
func (a *app) codeLanguageServerRows() []codeLanguageServerStatus {
	statuses := a.codeLanguageServerStatuses()
	document := a.activeCodeDocument()
	if document == nil || !document.loaded || document.binary {
		return statuses
	}
	// Download shortcuts follow the open file, while running servers for
	// other files stay visible in the workspace status list.
	statuses = slices.DeleteFunc(statuses, func(status codeLanguageServerStatus) bool {
		if !status.missing {
			return false
		}
		profile, ok := languageServerProfileByID(status.id)
		_, matches := languageServerProfileForPath(profile, document.path)
		return ok && !matches
	})
	profile, ok := a.recommendedLanguageServerProfile(document.path)
	if !ok || slices.ContainsFunc(statuses, func(status codeLanguageServerStatus) bool { return status.id == profile.ID }) {
		return statuses
	}
	if a.location.IsRemote() && a.remoteLanguageHostReady() == nil {
		// What the host has is not known yet, or could not be asked.
		if host := a.lsp.remote; host != nil && host.err != "" && languageServerProfileEnabled(a.settings.LanguageServers, profile) {
			return slices.Insert(statuses, 0, codeLanguageServerStatus{id: profile.ID, name: profile.Name, failed: true, detail: host.err})
		}
		return statuses
	}
	status := codeLanguageServerStatus{
		id: profile.ID, name: profile.Name,
		installing: a.lsp.installing[profile.ID], removing: a.lsp.uninstalling[profile.ID],
	}
	if !status.installing && !status.removing {
		status.missing = !a.languageServerExecutableAvailable(profile)
		status.canEnable = !status.missing && !languageServerProfileEnabled(a.settings.LanguageServers, profile)
		// A server that is neither here nor downloadable has nothing to offer.
		if !status.missing && !status.canEnable || status.missing && !a.canInstallLanguageServer(profile.ID) {
			return statuses
		}
	}
	return slices.Insert(statuses, 0, status)
}

// codeLanguageServerPresentationChanged compares the status data used by the
// Code toolbar and its popover. Internal progress details that leave that
// presentation unchanged do not need a whole-window frame.
func (a *app) codeLanguageServerPresentationChanged(before []codeLanguageServerStatus) bool {
	return a.workspaceTab == sectionCode && !slices.Equal(before, a.codeLanguageServerStatuses())
}

// codeLanguageServersButton keeps the document path readable. The persistent
// control is just an online-style status icon; names and errors belong to its
// hover panel rather than consuming the editor toolbar on every frame.
// codeLanguageServersShown says the button belongs beside the page: a file is
// open in the Editor.
func (a *app) codeLanguageServersShown() bool {
	return a.statusActionVisible("language-servers") && a.workspaceTab == sectionCode && a.activeCodeDocument() != nil
}

func (a *app) codeLanguageServersButton() {
	type summary struct {
		any, failed, running, starting, analyzing, changing, stopped bool
	}
	rows := ui.NewMemoFunc(live(a.codeLanguageServerRows), slices.Equal[[]codeLanguageServerStatus])
	current := func() summary {
		statuses := rows.Get()
		out := summary{any: len(statuses) > 0, stopped: true}
		for _, status := range statuses {
			out.running = out.running || status.running
			out.starting = out.starting || status.starting
			out.analyzing = out.analyzing || (status.analyzing && !status.failed)
			out.changing = out.changing || status.installing || status.removing || status.missing && status.custom
			out.failed = out.failed || status.failed
			out.stopped = out.stopped && status.stopped
		}
		return out
	}
	ui.DynamicOn(current, func(state summary) {
		if !state.any {
			// None is installed or running: the icon stays, and opens the
			// language server settings to set one up.
			a.code.languageServersOpen = false
			button := compactIconButton(navButtonBase())
			button.Label(tr("Configure language servers")).Tooltip(tr("Configure language servers"))
			button.Children(func() {
				ui.Icon(languageServerOnlineIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			})
			button.OnClick(handler(func() { a.openSettingsSection(settingsPageLSP) }))
			return
		}
		// The color is read from the window's theme as it is drawn, so a change
		// of theme repaints the icon at once, not at the next change of status.
		color := func(theme *ui.Theme) s.Color {
			// A server that could be downloaded or enabled is an offer, not a
			// fault: with nothing else to tell, the icon is as when there is none.
			c, soften := theme.TextMuted, false
			switch {
			case state.failed:
				c = theme.Danger
			case state.changing || state.analyzing:
				c, soften = theme.Warning, true
			case state.stopped:
				// Nothing is running: the icon says so instead of the online green.
			case state.running:
				c, soften = theme.Success, true
			case state.starting:
				c, soften = theme.Warning, true
			}
			if soften && !theme.Dark {
				// On a light page the full green and amber shout; paler, they
				// read as a status light, not a call to act.
				c = c.Alpha(0.7)
			}
			return c
		}
		button := navButtonBase()
		if state.analyzing {
			button = compactTextButton(button)
		} else {
			button = compactIconButton(button)
		}
		button.Label(tr("Language servers")).Tooltip(tr("Show language servers"))
		button.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Icon(languageServerOnlineIcon).Style(s.FontSize(16),
					themed(func(theme *ui.Theme) s.Attr { return s.TextColor(color(theme)) }))
				if state.analyzing {
					ui.Text(tr("Analyzing…")).Style(smallText(1), s.TextColor(s.Palette.Warning))
				}
			})
		})
		open := bindFunc(func() bool { return a.code.languageServersOpen }, func(v bool) {
			// Escape takes precedence over a pointer still over the icon. The
			// next genuine hover can open the panel again.
			if !v {
				a.code.languageServersHoverBlocked = true
			}
			a.code.languageServersOpen = v
		})
		button.OnHover(safeEvent(func(hovered bool) {
			if !hovered {
				a.code.languageServersHoverBlocked = false
			} else if !a.code.languageServersHoverBlocked {
				a.code.languageServersOpen = true
				a.changed()
			}
		}))
		button.OnClick(handler(func() {
			a.code.languageServersHoverBlocked = false
			a.code.languageServersOpen = !a.code.languageServersOpen
		}))
		ui.Popover(button, open, func(ui.Element) {
			ui.Column().Style(s.Gap(5), s.Padding(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Language servers")).Style(s.FontWeight(s.Bold), s.Padding(3, 5), s.Grow(1))
					configure := smallIconButton(navButtonBase()).Label(tr("Configure language servers")).
						Tooltip(tr("Configure language servers"))
					configure.Children(func() { ui.Icon(settingsIcon).Style(s.FontSize(15)) })
					configure.OnClick(handler(func() {
						a.code.languageServersOpen = false
						a.openSettingsSection(settingsPageLSP)
					}))
				})
				ui.For(rows.Get,
					func(status codeLanguageServerStatus) codeLanguageServerStatus { return status },
					a.codeLanguageServerRow)
			})
		})
	})
}

func (a *app) codeLanguageServerRow(status codeLanguageServerStatus) {
	theme := ui.Untrack(ui.Current().Theme)
	label, color := tr("Running"), theme.Success
	switch {
	case status.stopped:
		label, color = tr("Stopped"), theme.TextMuted
	case status.failed:
		label, color = tr("Error"), theme.Danger
	case status.installing:
		label, color = tr("Installing…"), theme.Warning
	case status.removing:
		label, color = tr("Removing…"), theme.Warning
	case status.canEnable:
		label, color = tr("Disabled"), theme.TextMuted
	case status.missing:
		// The Download button says it, where there is one.
		label, color = "", theme.TextMuted
		if status.custom || !a.canInstallLanguageServer(status.id) {
			label = tr("Not installed")
		}
		if status.custom {
			// The user set this one up, and it cannot run.
			color = theme.Warning
		}
	case status.analyzing:
		label, color = tr("Analyzing…"), theme.Warning
	case status.starting:
		label, color = tr("Starting"), theme.Warning
	}
	row := ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 5)).
		Label(tr("Language servers") + ": " + status.name).Tooltip(status.detail)
	row.Children(func() {
		ui.Text("●").Style(s.TextColor(color), smallText(2))
		ui.Text(status.name).Style(s.Grow(1), s.SingleLine(true))
		if label != "" {
			ui.Text(label).Style(s.TextColor(color), smallText(1))
		}
		if status.stopped {
			compactTextButton(navButton(tr("Start"))).Label(tr("Start") + " " + status.name).
				OnClick(handler(func() { a.startLanguageServerByUser(status.id) }))
		} else if status.running || status.starting || status.analyzing {
			compactTextButton(navButton(tr("Stop"))).Label(tr("Stop") + " " + status.name).
				OnClick(handler(func() { a.stopLanguageServerByUser(status.id) }))
		}
		if status.canEnable {
			compactTextButton(navButton(tr("Enable"))).Label(tr("Enable") + " " + status.name).
				OnClick(handler(func() {
					profile, _ := languageServerProfileByID(status.id)
					a.enableInstalledLanguageServer(profile)
				}))
		}
		if !status.stopped && !status.custom && !status.installing && !status.removing &&
			(status.missing || status.failed || status.canEnable) && a.canInstallLanguageServer(status.id) &&
			!a.wslDistroLanguageServer(status.id) {
			action := tr("Install managed")
			if status.missing || status.canEnable {
				action = tr("Download")
			}
			compactTextButton(navButton(action)).Label(action + " " + status.name).
				OnClick(handler(func() { a.installLanguageServer(status.id) }))
		}
	})
}

func (a *app) codeEditorPane() {
	pane := islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))).Style(s.Overflow(s.Clip))
	save := handler(func() { a.saveCodeDocumentByUser(a.activeCodeDocument()) })
	pane.OnShortcut(ui.Cmd, ui.KeyS, safeEvent0(save))
	if ui.Cmd != ui.Ctrl {
		pane.OnShortcut(ui.Ctrl, ui.KeyS, safeEvent0(save))
	}
	pane.OnShortcut(ui.Cmd|ui.Shift, ui.KeyS, handler(a.saveCodeEdits))
	pane.OnShortcut(ui.Alt, ui.KeyLeft, handler(func() { a.navigateCodeHistory(true) }))
	pane.OnShortcut(ui.Alt, ui.KeyRight, handler(func() { a.navigateCodeHistory(false) }))
	pane.OnShortcut(ui.Ctrl, ui.KeyMinus, handler(func() { a.navigateCodeHistory(true) }))
	pane.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyMinus, handler(func() { a.navigateCodeHistory(false) }))
	a.codeEditorOutlineShortcuts(pane)
	a.codeEditorActionShortcuts(pane)
	pane.Children(func() {
		ui.Watch(uiRevision().Get, func(_, _ int) { a.keepActiveCodeTab() })
		ui.DynamicOn(live(func() *editorComparison { return a.code.comparison }), func(c *editorComparison) {
			if c != nil {
				a.editorComparisonView(c)
				return
			}
			ui.DynamicOn(live(a.codeColumnsKey), func(string) { a.codeColumnsView() })
		})
	})
}

// keepActiveCodeTab holds the chosen tab inside the open ones, and the open
// document to the one it names.
func (a *app) keepActiveCodeTab() {
	defer a.adoptFocusedCodeView()
	for i := range a.code.columnCount() {
		column := a.code.columnAt(i)
		if len(column.tabs) == 0 {
			continue
		}
		column.activeTab = max(0, min(len(column.tabs)-1, column.activeTab))
		if column.tabs[column.activeTab] != column.active {
			column.active = column.tabs[column.activeTab]
		}
	}
}

// editorFollowEvery is how often what is read off an editor's caret and
// scroll is read again: neither says when it moves.
const editorFollowEvery = 200 * time.Millisecond

// followEditor holds what read returns, read again after every change of the
// app's and every editorFollowEvery while the view that asked is mounted.
func followEditor(read func() string) *ui.Signal[string] {
	value := ui.NewSignal(ui.Untrack(read))
	again := func() { value.Set(ui.Untrack(read)) }
	ui.Watch(uiRevision().Get, func(_, _ int) { again() })
	window := ui.Current()
	var cancel func()
	var tick func()
	tick = func() {
		again()
		cancel = window.After(editorFollowEvery, safeEvent0(tick))
	}
	cancel = window.After(editorFollowEvery, safeEvent0(tick))
	ui.OnCleanup(safeEvent0(func() { cancel() }))
	return value
}

// codeDocumentHeader is the line above the editor: where the reader is, the
// document's buttons, and what is wrong with it.
func (a *app) codeDocumentHeader(document *codeDocument, column int) {
	location := live(func() string {
		view := a.codeViewState(document, column)
		if view != nil {
			view.CursorPos() // follows the caret and the edits
		}
		out := codePathLabel(currentCodeBlamePath(document))
		if document.blameRevision != "" {
			out += " @ " + shortBlameHash(document.blameRevision)
		}
		if view != nil && view.Buffer != nil {
			if offset, ok := codeViewOffset(view); ok {
				if crumb := document.breadcrumbMemo.cachedSymbolBreadcrumb(view.Buffer, document.symbols, offset); crumb != "" {
					out += "  ›  " + crumb
				}
			}
		}
		return out
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(3, 14)).Children(func() {
		ui.Text(location).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(location)
		ui.Show(live(func() bool { return len(a.code.back) > 0 || len(a.code.forward) > 0 }), func() {
			a.codeHistoryButton("Navigate back", "←", "Alt+Left", true)
			a.codeHistoryButton("Navigate forward", "→", "Alt+Right", false)
		})
		a.codeBlameNavigation(document)
		ui.Show(live(func() bool { return a.settings.ShowLineEndings }), func() { a.codeLineEndingButton(document) })
		ui.Show(live(func() bool { return !isScratchCodePath(document.path) }), func() {
			flatIconButton("Outline", "Symbols in the current document", fileBracesIcon, 14, 4, nil, func() {
				a.openLanguageSymbols(document)
			})
			a.codeBlameButton(document, column)
		})
		if isMarkdownDocument(document.path) {
			// The column's switch, so it stays on as its files change.
			shown := live(func() bool { return a.codeMarkdownShown(column) })
			ui.DynamicOn(shown, func(on bool) {
				tooltip := "Show Markdown preview"
				if on {
					tooltip = "Hide Markdown preview"
				}
				flatToggleIconButton("Toggle Markdown preview", tooltip, markdownPreviewIcon, 15, 4, shown, func() {
					a.toggleCodeMarkdown(column)
				})
			})
		}
		type notice struct {
			text    string
			problem int
		}
		ui.DynamicOn(live(func() notice {
			switch {
			case document.saveError != "":
				return notice{tr("Could not save") + ": " + document.saveError, 2}
			case document.blameNavigationError != "":
				return notice{document.blameNavigationError, 1}
			case document.blameNavigationLoading:
				return notice{tr("Loading earlier Git blame…"), 0}
			case document.branchNotice != "":
				return notice{document.branchNotice, 1}
			case document.readOnly:
				return notice{tr("Read only"), 0}
			}
			return notice{}
		}), func(state notice) {
			if state.text == "" {
				return
			}
			color := []func() s.Attr{
				func() s.Attr { return s.TextColor(s.Palette.TextMuted) },
				func() s.Attr { return s.TextColor(s.Palette.Warning) },
				func() s.Attr { return s.TextColor(s.Palette.Danger) },
			}[state.problem]()
			ui.Text(state.text).Style(color, smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(state.text)
		})
		// Last, as in VS Code, with its icon.
		// Option-click splits downwards, as in VS Code.
		down := false
		split := flatIconButton("Split the editor right", "Split the editor right", splitIcon, 15, 4,
			func() bool { return a.code.columnCount() >= maxCodeColumns }, func() {
				side := codeSideRight
				if down {
					side = codeSideDown
				}
				a.splitCode(side)
				a.focusPane("code-editor")
			}).Tooltip(tr("Split the editor right (Alt-click: down)"))
		split.ObserveInput(safeEvent(func(event ui.InputEvent) {
			if event.Kind == ui.InputPointerDown || event.Kind == ui.InputKeyDown {
				down = event.Mods&ui.Alt != 0
			}
		}))
	})
}

func (a *app) codeHistoryButton(label, arrow, keys string, back bool) {
	button := compactIconButton(navButton("")).Label(tr(label)).Disabled(live(func() bool {
		if back {
			return len(a.code.back) == 0
		}
		return len(a.code.forward) == 0
	}))
	button.Children(func() { ui.Text(arrow).Style(smallText(-1)) })
	richTooltip(button, richTip{Title: tr(label), Shortcut: keys})
	button.OnClick(handler(func() { a.navigateCodeHistory(back) }))
}

// blameSpinnerDelay is how long a blame is read before its button says so.
const blameSpinnerDelay = 500 * time.Millisecond

// codeBlameButton switches between the selected-line annotation and a full
// file blame gutter. The selected-line annotation stays visible in both modes.
// Once turned on, its icon is a spinner while the blame takes long, as that of a file
// with lines from the start of a long history does.
func (a *app) codeBlameButton(document *codeDocument, column int) {
	full := func() bool {
		view := a.codeViewState(document, column)
		return view != nil && document.viewBlameFull(view)
	}
	type state struct {
		available, loading bool
		tooltip            string
	}
	ui.DynamicOn(live(func() state {
		if !codeBlameAvailable(document) {
			return state{}
		}
		tooltip := tr("Show full-file Git blame; keep the selected-line annotation")
		// The note beside the caret's line is read quietly: only a blame that
		// was turned on is waited for.
		loading := full() && document.blameLoading && !document.state.Buffer.Modified() && document.blameError == ""
		switch {
		case document.state.Buffer.Modified():
			tooltip = tr("Save changes to refresh Git blame")
		case document.blameError != "":
			tooltip = trf("Git blame failed: %s. Click to retry.", document.blameError)
		case loading:
			tooltip = tr("Loading Git blame…")
		case full():
			tooltip = tr("Hide full-file Git blame; keep the selected-line annotation")
		}
		return state{true, loading, tooltip}
	}), func(current state) {
		if current.available {
			flatToggleButton("Git Blame", current.tooltip, 4, full, func() {
				a.toggleCodeBlame(document)
				a.code.keepBlame = document.blameFull
			}, func(look s.Attr) {
				icon := func() { ui.Icon(blameIcon).Style(s.FontSize(15), look) }
				if !current.loading {
					icon()
					return
				}
				afterDelayOf(blameSpinnerDelay, func() {
					ui.Spinner().Style(s.FontSize(15), look).Label(tr("Loading Git blame…"))
				}, icon)
			})
		}
	})
}

func (a *app) codeTabs(id int) {
	services := currentServices()
	column := func() *codeColumn { return a.code.columnByID(id) }
	scroll := column().tabScroll
	strip := tabScroller(&scroll)
	column().tabScroll = scroll
	paintTabStrip(strip)
	// A double click right of the tabs starts a new file. The strip scrolls
	// sideways, so nothing in it can stretch over that room: the strip itself
	// listens.
	var made []ui.Element
	strip.ObserveInput(safeEvent(func(event ui.InputEvent) {
		if len(made) > 0 {
			last := made[len(made)-1].Bounds()
			if strip.Bounds().X+event.X < last.X+last.W {
				return
			}
		}
		a.newFileOnDoubleClick(event, id)
	}))
	strip.Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		// Tabs take their numbers from the order they are made in, so the strip
		// is made again whole when a file opens, closes or is pinned.
		type shown struct{ paths, preview string }
		ui.DynamicOn(live(func() shown { return shown{strings.Join(column().tabs, "\x00"), column().preview} }), func(shown) {
			selected := bindFunc(func() int { return column().activeTab }, func(index int) {
				if a.code.id != id || a.code.activeTab != index {
					a.recordEditorJump(a.currentCodeNavigationLocation())
				}
				a.focusCodeColumn(id)
				a.code.activeTab = index
				a.keepActiveCodeTab()
			})
			tabs := ui.TabsBase(selected)
			barTab(tabs.List)
			tabs.List.Style(s.Direction(s.Horizontal), s.Gap(0), s.Padding(0, tabFoot, 0, 0))
			made = nil
			tabs.List.Children(func() {
				for index, path := range column().tabs {
					document := func() *codeDocument { return a.code.documents[path] }
					idle := func() bool { return !a.code.fileOperationBusy }
					closeFile := handler(func() {
						a.focusCodeColumn(id)
						a.closeCodeFile(path)
					})
					chosen := func() bool { return column().activeTab == index }
					tab := tabs.Tab().Style(s.Gap(6), s.Align(s.Center), tabPadding(index == 0, 4, 4, 5, 10),
						s.Dynamic(func() s.Attr {
							trackUI()
							return stripTabFace(chosen())
						})).
						Label(tr("Editor tab") + " " + codePathLabel(path))
					drawShapedTab(tab, index == 0, chosen, func() bool { return a.code.columnAt(0).id == id })
					overTab := ui.NewSignal(false)
					tab.OnHover(safeEvent(overTab.Set))
					made = append(made, tab)
					tab.PopoverMenu(safeEvent(func(m *ui.Menu) { a.codeTabMenu(m, id, path, index, services) }))
					tab.Drag(codeTabDrag{path: path, column: id})
					// Dropped on a tab, a tab goes before it.
					tab.OnDrop(safeEvent2(func(dragged codeTabDrag, _ ui.Point) { a.moveCodeTab(dragged.path, dragged.column, id, path) }))
					toggle := handler(func() { a.toggleCodeTabPreview(path) })
					tab.ObserveInput(safeEvent(func(event ui.InputEvent) {
						if event.Kind == ui.InputPointerDown && event.Button == 0 && event.Clicks == 2 {
							toggle()
						}
					}))
					var closeButton ui.Element
					tab.Children(func() {
						fileTypeMark(path, 12, nil)
						title := ui.Text(filepath.Base(path)).Style(s.SingleLine(true), s.MaxWidth(180)).Tooltip(codePathLabel(path))
						// The columns without the focus show their file quieter.
						title.Style(s.Dynamic(func() s.Attr {
							trackUI()
							if !chosen() || a.code.columnCount() > 1 && a.code.id != id {
								return s.TextColor(s.Palette.TextMuted)
							}
							return s.Attr{}
						}))
						if column().preview == path {
							title.Style(s.Italic(true))
						}
						ui.Show(live(func() bool { d := document(); return d != nil && d.saveError != "" }), func() {
							ui.Icon(conflictIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						})
						closeButton = tabCloseButton().Label(tr("Close") + " " + codePathLabel(path)).
							Tooltip(tr("Close tab")).Disabled(live(func() bool { return !idle() })).Style(tabCloseFace())
						hovered := ui.NewSignal(false)
						closeButton.OnHover(safeEvent(hovered.Set))
						closeButton.OnClick(safeEvent0(closeFile))
						// Only the chosen tab and the one under the pointer offer to
						// close; the others keep the room, and show unsaved changes.
						closeButton.Style(s.Dynamic(func() s.Attr {
							trackUI()
							if chosen() || overTab.Get() || hovered.Get() || codeDocumentModified(document()) {
								return s.Opacity(1)
							}
							return s.Opacity(0)
						}))
						closeButton.Children(func() {
							ui.DynamicOn(live(func() bool { return codeDocumentModified(document()) && !hovered.Get() }), func(dirty bool) {
								if dirty {
									ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Text)).Label(tr("Unsaved changes"))
								} else {
									ui.Icon(closeIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								}
							})
						})
					})
					onMiddleClick(idle, closeFile, tab, closeButton)
				}
			})
			revealChosenTab(selected, made)
		})
		// Tabs that fill the strip still leave room to double click.
		ui.Box().Style(s.NoShrink(true), s.Width(36), s.MinHeight(24)).Label(tr("Empty tab bar"))
	})
}

// newFileOnDoubleClick opens a new file in the column of id, as VS Code does
// from the blank part of a tab bar or of an empty editor.
func (a *app) newFileOnDoubleClick(event ui.InputEvent, id int) {
	if event.Kind == ui.InputPointerDown && event.Button == 0 && event.Clicks == 2 {
		a.focusCodeColumn(id)
		a.newUntitledCodeFile()
		redraw()
	}
}

func (a *app) codeEmptyEditor(id int) {
	blank := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).
		Label(tr("Empty editor"))
	blank.ObserveInput(safeEvent(func(event ui.InputEvent) { a.newFileOnDoubleClick(event, id) }))
	blank.Children(func() {
		ui.Icon(fileCodeIcon).Style(s.FontSize(30), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr("Open a file from the explorer")).Style(s.FontWeight(s.Bold))
		ui.Text(tr("Use Quick open to filter paths, then press Enter")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	})
}

func (a *app) codeDocumentView(document *codeDocument) { a.codeDocumentViewMode(document, false) }

// codeDocumentViewMode is codeDocumentView, optionally as a view that only
// reads: the Blame tab of Changes shows the file without letting it be typed in.
func (a *app) codeDocumentViewMode(document *codeDocument, viewOnly bool) {
	a.codeDocumentShape(document, viewOnly, -1)
}

// codeDocumentViewIn is the view of a document in the Editor's column of id.
func (a *app) codeDocumentViewIn(document *codeDocument, column int) {
	a.codeDocumentShape(document, false, column)
}

func (a *app) codeDocumentShape(document *codeDocument, viewOnly bool, column int) {
	type shape struct {
		binary, loading, minimap, sticky, markdown bool
		tooLarge                                   int64
		longLine                                   bool
		failed                                     string
		state                                      *editor.State
	}
	ui.DynamicOn(live(func() shape {
		settings := effectiveBuiltInEditorPreferences(a.settings)
		return shape{
			binary: document.binary, tooLarge: document.tooLarge, longLine: document.longLine, failed: document.loadError, state: a.codeViewState(document, column),
			loading: document.loading && document.state == nil,
			minimap: settings.EditorMinimap, sticky: settings.EditorStickyScroll,
			// While the file's blame shows, the source is all there is: neither
			// preview layout has a blame column.
			markdown: a.codeMarkdownShown(column) && isMarkdownDocument(document.path) && !codeBlameShown(document, a.codeViewState(document, column)),
		}
	}), func(current shape) {
		switch {
		case current.tooLarge > 0:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16)).Children(func() {
				ui.Text(tr("This file is too large to open here.")).Style(s.FontWeight(s.Bold))
				ui.Text(trf("It is %s; the editor opens text up to %s and images up to %s.", formatBytes(current.tooLarge),
					formatBytes(maxEditorTextBytes), formatBytes(maxEditorImageBytes))).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		case current.longLine:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16)).Children(func() {
				ui.Text(tr("This file is too large to open here.")).Style(s.FontWeight(s.Bold))
				ui.Text(trf("It has a line over %s, which the editor cannot lay out without using a great deal of memory.",
					formatBytes(maxEditorLineBytes))).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		case current.binary:
			binaryFileView(document.path, document.imagePreview, nil)
		case current.failed != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("The file could not be read.")).Style(s.FontWeight(s.Bold))
				ui.Text(current.failed).Style(s.TextColor(s.Palette.Danger))
				navButton(tr("Try again")).OnClick(handler(func() { a.requestCodeDocument(document) }))
			})
		case current.state == nil:
			if current.loading {
				loadingPane("Loading file", "Loading file…")
			}
		default:
			a.codeDocumentEditor(document, current.state, current.minimap, current.sticky, current.markdown, viewOnly, column)
		}
	})
}

// codeDocumentEditor is a read document's editor, with the minimap, the sticky
// symbol line and the Markdown preview beside it as they are turned on.
func (a *app) codeDocumentEditor(document *codeDocument, state *editor.State, minimap, sticky, markdown, viewOnly bool, column int) {
	services := currentServices()
	document.blameAvatarInvalidate = func() { services.Post(redraw) }
	follow := func() {
		if document.state == nil {
			return
		}
		a.applyCodeEditorPreferences(document.state)
		document.state.Theme = a.panelTheme(document.state.Theme)
		a.syncErrorLens(document)
		a.syncCodeBookmarks(document)
		a.applyEditorConfig(document)
		a.applyEditorSnippets(document)
		document.state.ReadOnly = viewOnly || document.readOnly || document.loading || document.blameRevision != ""
		a.syncLanguageDocumentFeatures(document)
		a.syncCodeBlame(document)
		document.state.Refresh()
		followCodeMirror(document, state)
	}
	follow()
	ui.Watch(uiRevision().Get, func(_, _ int) { follow() })
	// The caret's line is the editor's own signal: the blame note beside the
	// current line follows it without any other change asking the app to look.
	ui.Watch(func() int {
		return state.CursorPos().Line
	}, func(_, _ int) { follow() })
	a.followCodeEdits(document, state)
	a.followLanguageEdits(document, state)
	a.followLanguageMarks(document, state)
	ui.Watch(func() int { return state.Selection().Head }, func(_, _ int) {
		if state == document.state {
			a.followLanguageSignature(document)
		}
	})
	view := func() {
		element := a.keyboardPane("code-editor", editor.View(state)).Label(tr("Code editor")).
			Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
		if column >= 0 {
			if a.code.editors == nil {
				a.code.editors = map[int]ui.Element{}
			}
			a.code.editors[column] = element
		}
		if document.path == a.resume.Code {
			// The first layout replaces estimated line heights. Apply the
			// saved offset once the editor has measured its viewport.
			ui.AfterFrame(safeEvent0(func() {
				if document.path == a.resume.Code && document.loaded && state.ViewportHeight() > 0 {
					state.SetScrollY(max(0, a.resume.CodeY))
					a.resume.Code = ""
					element.Repaint()
				}
			}))
		}
	}
	source := view
	if minimap {
		source = func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				view()
				codeMinimap(state)
			})
		}
	}
	content := source
	if sticky {
		content = func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				codeStickySymbolHeader(document, state)
				source()
			})
		}
	}
	if !markdown {
		content()
		return
	}
	// Editing in the preview gives it the whole width.
	ui.DynamicOn(live(func() bool {
		return a.codeMarkdownEditing(column) && !document.readOnly && !document.loading && document.blameRevision == ""
	}), func(editing bool) {
		if !editing {
			paneSplitCore(&a.code.markdownPreviewPercent, false, true, 0, content, func() {
				a.codeMarkdownPreview(document, column)
			}).Style(s.Grow(1), s.MinHeight(0))
			return
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			a.codeMarkdownPreview(document, column)
		})
	})
}

// codeRecoveryIdle is how long typing rests before recovery takes the text.
const codeRecoveryIdle = time.Second

// followCodeEdits repaints as the file gains or loses unsaved changes, which
// its tab's dot shows, and hands recovery the text once typing rests. Typing
// repaints the editor alone, so neither would hear of it otherwise.
func (a *app) followCodeEdits(document *codeDocument, state *editor.State) {
	// Reading the caret is what follows the editor's edits.
	ui.Watch(func() bool {
		state.CursorPos()
		return codeDocumentModified(document)
	}, func(modified, was bool) {
		if modified != was {
			redraw()
		}
	})
	window := ui.Current()
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
		}
	}
	ui.Watch(func() uint64 {
		state.CursorPos()
		return state.Buffer.Version()
	}, func(version, was uint64) {
		if version == was {
			return
		}
		stop()
		cancel = window.After(codeRecoveryIdle, safeEvent0(a.syncCodeRecovery))
	})
	ui.OnCleanup(safeEvent0(stop))
}

func codeStickySymbolHeader(document *codeDocument, state *editor.State) {
	if document == nil || state == nil {
		return
	}
	crumb := func() string {
		buffer := state.Buffer
		if buffer == nil || buffer.LineCount() == 0 {
			return ""
		}
		first, _ := state.VisibleLines()
		if first <= 0 {
			return ""
		}
		offset := buffer.Offset(editor.Pos{Line: min(first, buffer.LineCount()-1)})
		return document.stickyMemo.cachedSymbolBreadcrumb(buffer, document.symbols, offset)
	}
	text := followEditor(crumb)
	ui.Show(func() bool { return text.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 12), s.Background(s.Palette.Surface.Alpha(0.92))).Children(func() {
			ui.Text(text.Get).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	})
}

func codeMinimap(state *editor.State) {
	if state == nil {
		return
	}
	editor.Minimap(state).Style(s.Width(86), s.Height(s.Fill), s.Background(s.Palette.Surface.Alpha(0.55))).Label(tr("Minimap"))
}

func isMDXDocument(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".mdx")
}

func isMarkdownDocument(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdx":
		return true
	default:
		return false
	}
}

func (a *app) focusCodeQuickOpen() {
	a.code.sidebar = codeSidebarFiles
	a.workspacePaneCollapsed[sectionCode] = false
	a.sectionSearch[sectionCode].Focus()
}

func (a *app) focusCodeSearch() {
	a.code.sidebar = codeSidebarSearch
	a.workspacePaneCollapsed[sectionCode] = false
	a.code.searchFocusWanted.request()
	a.changed()
}

func (a *app) focusCodeReplace() {
	if a.code.scope.readOnlySearch() {
		a.focusCodeSearch()
		a.notify("warning", tr("Diff search is read-only"), "")
		return
	}
	a.code.sidebar = codeSidebarSearch
	a.workspacePaneCollapsed[sectionCode] = false
	a.code.searchReplaceOpen = true
	a.code.searchReplaceFocusWanted.request()
	a.changed()
}

// focusRequest asks a field for the keyboard when it may not be built yet.
type focusRequest struct{ asked, taken int }

func (r *focusRequest) request() { r.asked++ }

// focusOnRequest gives e the keyboard for each request, including one made
// before e was built.
func focusOnRequest(e ui.Element, r *focusRequest) {
	if r.asked != r.taken {
		r.taken = r.asked
		e.AutoFocus()
	}
	ui.Watch(live(func() int { return r.asked }), func(asked, _ int) {
		if asked != r.taken {
			r.taken = asked
			e.Focus()
		}
	})
}

// Share the branch sort control's appearance in both classic and flat themes.
func (a *app) codeSearchSortButton() {
	active := func() bool { return a.code.searchOrder != flit.ByRelevance }
	button := navButtonBase().Label(tr("Sort search results")).Tooltip(tr("Sort search results")).Checked(liveBool(active))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Hover(s.Background(t.SurfaceHover)))
	}))
	button.Children(func() {
		ui.Icon(sortDescendingIcon).Style(s.FontSize(14), restyled(func(t *ui.Theme) s.Attr {
			if active() {
				return s.TextColor(t.Accent)
			}
			return s.TextColor(t.Text)
		}))
	})
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for i, label := range []string{"Relevance", "File name", "Path", "Match count", "Recently modified"} {
			order := flit.Order(i)
			if order == flit.ByModified && a.code.searchIndex.live == nil {
				continue
			}
			m.Item(tr(label)).Checked(a.code.searchOrder == order).OnClick(handler(func() {
				a.setSearchOrder(order)
			}))
		}
	}))
	keepStopArrows(button)
}

// codeSearchIndexingAlert says on the Search tab that the index is still being
// built or checked, which the index button's animation alone does not.
func (a *app) codeSearchIndexingAlert() {
	alert := func(color s.Color, title, detail string) {
		ui.Row().Role(ui.RoleStatus).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(9), s.Padding(9, 11),
			s.Background(color.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.5)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius)) })).Children(func() {
			ui.Spinner().Label(title)
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Bold), smallText(1))
				ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		})
	}
	ui.DynamicOn(live(func() bool { return a.code.searchIndex.opening }), func(opening bool) {
		if !opening {
			return
		}
		title := a.codeSearchOpeningLabel()
		afterDelay(func() {
			alert(s.Palette.Success, title, tr("Ready in a moment. You can type now: your search runs as soon as the index is ready."))
		})
	})
	ui.DynamicOn(live(func() bool {
		index := a.code.searchIndex
		return !index.opening && ((index.busy && index.status != flit.StatusReady) || index.status == flit.StatusChecking)
	}), func(building bool) {
		if !building {
			return
		}
		alert(s.Palette.Warning, tr("The search index is not ready yet"),
			tr("Indexing usually takes a few seconds, longer for a large repository.")+" "+tr("Search is available once it is ready."))
	})
}
