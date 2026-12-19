package app

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *app) codeView() {
	ui.Watch(uiRevision().Get, func(_, _ int) { a.syncCodePage() })
	a.collapsibleContentPaneSplit(&a.code.paneWidth, &a.workspacePaneCollapsed[sectionCode],
		"Expand file explorer", a.codeSidebar, a.codeEditorPane)
}

// syncCodePage runs what the page waits on after any change: recovery, queued
// file actions, the file index and the tree built from it.
func (a *app) syncCodePage() {
	a.code.searchIndexWanted = true
	a.syncCodeRecovery()
	a.applyPendingCodeActions()
	a.ensureCodeFiles()
	a.restoreLastCodeFile()
	a.ensureCodeSearchIndex()
	a.syncGoLanguageServer()
	if a.code.filter != a.code.appliedFilter || a.code.treeDirty {
		a.syncCodeTree()
	}
}

func (a *app) codeSidebar() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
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
	// The filter keeps its own breathing room below; the root row and the
	// tree rows are consecutive list rows, not another 8-pixel column gap.
	explorer := ui.Column().Style(s.Grow(1), s.MinHeight(0))
	explorer.Children(func() {
		field := ui.SearchField(bind(&a.code.filter))
		field.Placeholder(tr("Filter files"))
		field.OnChange(handler(func() {
			if a.code.treeDirty || a.code.appliedFilter != a.code.filter {
				a.syncCodeTree()
			}
		}))
		field.OnSubmit(handler(a.openSelectedCodeFile))
		a.sectionSearch[sectionCode] = recordedField(field.Element).Label(tr("Quick open")).Style(s.Margin(0, 0, 8, 0))
		unfiltered := live(func() bool { return strings.TrimSpace(a.code.filter) == "" })
		ui.Show(unfiltered, a.codeRepositoryRootRow)
		ui.Show(live(func() bool { return a.code.filesTruncated }), func() {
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
				loading: a.code.filesLoading && len(a.code.rows) == 0,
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
				area.PopoverMenu(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) })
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
				if state.filtered {
					message = "No files match this filter"
				}
				// An empty folder is all blank area: it offers the same menu.
				services := currentServices()
				empty := ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Label(tr("Workspace folder"))
				empty.PopoverMenu(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) })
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
		a.code.pendingMoveSource = dragged.path
		a.code.pendingMoveTarget = target()
		a.applyPendingCodeActions()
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
		if len(ignoredFiles)+len(a.code.ignoredDirs) > 0 && ignored(row.path) {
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
				dragging := false
				guides.decorateUnless(directory, item, row, &dragging).Drag(codeExplorerDrag{path: item.path}).DragSlop(codeExplorerDragSlop).
					OnDragging(safeEvent(func(on bool) { dragging = on; directory.Repaint() }))
				if a.remoteTransfersAvailable() {
					directory.Style(s.MinHeight(38))
				}
				directory.ObserveInput(a.rightClickChooses(choose)).PopoverMenu(menu)
				directory.Children(func() { a.remoteTransferExplorerHover(directory, item) })
				a.codeMoveDrop(directory, func() string { return item.path })
				a.codeTransferDrop(directory, func() string { return item.path })
				return
			}
			button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center),
				s.Padding(6, 8, 6, float32(8+16*item.depth))).
				Label(tr("Open") + " " + item.path)
			button.Drag(codeExplorerDrag{path: item.path}).DragSlop(codeExplorerDragSlop)
			observe := a.rightClickChooses(choose)
			pin := handler(func() {
				choose()
				a.openPinnedCodeFile(item.path, 0)
			})
			button.ObserveInput(func(event ui.InputEvent) {
				observe(event)
				if event.Kind == ui.InputPointerDown && event.Clicks == 2 {
					pin()
				}
			}).PopoverMenu(menu)
			button.OnClick(handler(func() {
				choose()
				a.openCodeFile(item.path, 0)
			}))
			if a.remoteTransfersAvailable() {
				button.Style(s.MinHeight(38))
			}
			dragging := false
			button.OnDragging(safeEvent(func(on bool) { dragging = on; button.Repaint() }))
			// Dropped on a file, an entry joins that file's folder.
			a.codeMoveDrop(button, func() string { return codeParentDirectory(item.path) })
			guides.decorateUnless(button, item, row, &dragging).Children(func() {
				fileTypeMark(item.path, 13, row.Selected)
				tint := s.Dynamic(func() s.Attr {
					if !entry.tinted || row.Selected() {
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
				if entry.status != "" {
					ui.Text(entry.status).Style(smallText(1), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
						if row.Selected() {
							return s.TextColor(s.Palette.AccentText)
						}
						return s.TextColor(entry.tint)
					}))
				}
				a.remoteTransferExplorerHover(button, item)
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
	list.Element.PopoverMenu(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) })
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
	root := navButtonBase().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Padding(6, 8),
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
	root.PopoverMenu(func(m *ui.Menu) { a.codeWorkspaceMenu(m, services) })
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
	submit := handler(a.beginCodeSearch)
	ui.Show(live(a.codeSearchIndexStoppedBannerShown), a.codeSearchIndexStoppedBanner)
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		input := ui.SearchField(bind(&a.code.searchQuery))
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
		flatToggleIconButton("File filters", "Show or hide include and exclude globs", filterIcon, 12, 3,
			func() bool {
				return a.code.searchFiltersOpen || strings.TrimSpace(a.code.searchInclude) != "" ||
					strings.TrimSpace(a.code.searchExclude) != ""
			}, func() { a.code.searchFiltersOpen = !a.code.searchFiltersOpen })
		flatToggleIconButton("Toggle replace", "Show or hide replace", chevronDownIcon, 12, 3,
			func() bool { return a.code.searchReplaceOpen }, func() {
				a.code.searchReplaceOpen = !a.code.searchReplaceOpen
				a.code.searchReplaceError = ""
				a.code.searchReplaceStatus = ""
			})
	})
	ui.Show(live(func() bool { return a.code.searchFiltersOpen }), func() {
		include := ui.TextInput(bind(&a.code.searchInclude))
		include.Placeholder(tr("files to include"))
		include.OnSubmit(safeEvent0(submit))
		recordedField(include.Element).Label(tr("Files to include"))
		exclude := ui.TextInput(bind(&a.code.searchExclude))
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
	ui.DynamicOn(live(func() string { return a.code.searchError }), func(failed string) {
		if failed != "" {
			ui.Text(failed).Style(s.TextColor(s.Palette.Danger), smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(failed)
		}
	})
	type results struct {
		busy                    string
		idle, none, loadingMore bool
	}
	ui.DynamicOn(live(func() results {
		state := results{idle: a.code.searchSubmitted == "", none: len(a.code.searchResults) == 0, loadingMore: a.code.searchLoadingMore}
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
		input := ui.TextInput(bind(&a.code.searchReplaceQuery))
		input.Placeholder(tr("Replace with"))
		input.OnSubmit(handler(a.requestCodeSearchReplaceAll))
		a.code.searchReplaceFocus = recordedField(input.Element).Label(tr("Replace in files")).Style(s.Grow(1))
		focusOnRequest(a.code.searchReplaceFocus, &a.code.searchReplaceFocusWanted)
		ui.Show(live(func() bool { return a.code.searchReplaceRunning }), func() {
			ui.Spinner().Label(tr("Replacing matches"))
		})
		a.codeSearchToggleButton("AB", "Preserve case", &a.code.searchPreserveCase, false)
		tooltip := tr("Replace all matches in the selected files")
		// A disabled anchor suppresses its own tooltip. The enabled,
		// non-interactive wrapper preserves the explanation without
		// making the replacement action itself clickable.
		ui.Row().Tooltip(tooltip).Children(func() {
			primaryIconButton("Replace All", "Replace all matches in the selected files", replaceAllIcon,
				live(func() bool {
					return a.code.searchReplaceRunning || a.code.searchRunning || a.code.filesLoading ||
						a.code.searchSubmitted == "" || a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery)
				}), a.requestCodeSearchReplaceAll)
		})
	})
}

// codeSearchItem is a result row with what it shows, so it is rebuilt when a
// file folds or a new search gives the row another match.
type codeSearchItem struct {
	row       codeSearchRow
	match     workspaceSearchMatch
	collapsed bool
}

func (a *app) codeSearchItems() []codeSearchItem {
	items := make([]codeSearchItem, 0, len(a.code.searchRows))
	for _, row := range a.code.searchRows {
		item := codeSearchItem{row: row}
		if row.isFile() {
			item.collapsed = a.code.searchCollapsed[row.path]
		} else if row.match >= 0 && row.match < len(a.code.searchResults) {
			item.match = a.code.searchResults[row.match]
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
			a.codeSearchMatchRow(row, item.match)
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
	button.Style(s.Dynamic(func() s.Attr {
		if on() {
			return s.Background(s.Palette.Accent.Alpha(0.16))
		}
		return s.Hover(s.Background(s.Palette.SurfaceHover))
	}))
	button.Children(func() {
		ui.Text(text).Style(smallText(1), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(s.Palette.Accent)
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

func codeSearchResultFileCount(matches []workspaceSearchMatch) int {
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
	button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Padding(5, 7)).
		Label(tr(action) + " " + item.path).Tooltip(item.path)
	button.Children(func() {
		ui.Icon(arrow).Style(muted, s.FontSize(14), s.NoShrink(true))
		fileTypeMark(item.path, 12, row.Selected)
		ui.Text(filepath.Base(item.path)).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(item.path)
		ui.Textf("%d", item.matches).Style(muted, smallText(1))
	})
	button.OnClick(handler(func() {
		a.code.searchSelectedRow = row.Index()
		a.toggleCodeSearchFile(item.path)
	}))
}

func (a *app) codeSearchMatchRow(row ui.ListRow, match workspaceSearchMatch) {
	text := strings.TrimSpace(match.Text)
	column := match.Column - 1
	column -= len(match.Text) - len(strings.TrimLeft(match.Text, " \t\r\n"))
	label := fmt.Sprintf("%s:%d:%d: %s", match.Path, match.Line, match.Column, text)
	button := ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Padding(4, 7, 4, 26)).
		Label(tr("Open") + " " + label)
	button.Children(func() {
		ui.Textf("%d", match.Line).Style(s.Width(30), s.TextAlign(s.End), smallText(1), rowMuted(row))
		theme := ui.Untrack(ui.Current().Theme)
		ui.RichText(func() {
			for _, span := range codeSearchMatchHighlightSpansAt(text, a.code.searchSubmittedOptions, theme, column) {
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
	button.ObserveInput(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown && event.Clicks == 2 {
			pin()
		}
	})
}

func codeSearchHighlightSpans(text, query string, caseSensitive bool, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpans(text, workspaceSearchOptions{Query: query, CaseSensitive: caseSensitive}, theme)
}

func codeSearchMatchHighlightSpans(text string, options workspaceSearchOptions, theme *ui.Theme) []ui.Span {
	return codeSearchMatchHighlightSpansAt(text, options, theme, -1)
}

// codeSearchMatchHighlightSpansAt distinguishes repeated matches on one line.
// The fallback retains highlighting for synthetic rows and truncated snippets
// whose original source column cannot be mapped directly into the display text.
func codeSearchMatchHighlightSpansAt(text string, options workspaceSearchOptions, theme *ui.Theme, column int) []ui.Span {
	start, end := -1, -1
	if column >= 0 && column <= len(text) {
		start, end = workspaceSearchRangeWithOptions(text[column:], options)
		if start >= 0 {
			start += column
			end += column
		}
	}
	if start < 0 {
		start, end = workspaceSearchRangeWithOptions(text, options)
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
	if a.location.IsRemote() {
		return nil
	}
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
	status := codeLanguageServerStatus{
		id: profile.ID, name: profile.Name,
		installing: a.lsp.installing[profile.ID], removing: a.lsp.uninstalling[profile.ID],
	}
	if !status.installing && !status.removing {
		status.missing = !a.languageServerExecutableAvailable(profile)
		status.canEnable = !status.missing && !languageServerProfileEnabled(a.settings.LanguageServers, profile)
		if !status.missing && !status.canEnable {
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
func (a *app) codeLanguageServersButton() {
	type summary struct {
		any, failed, running, starting, analyzing, missing, stopped bool
	}
	rows := ui.NewMemoFunc(live(a.codeLanguageServerRows), slices.Equal[[]codeLanguageServerStatus])
	current := func() summary {
		statuses := rows.Get()
		out := summary{any: len(statuses) > 0, stopped: true}
		for _, status := range statuses {
			out.running = out.running || status.running
			out.starting = out.starting || status.starting
			out.analyzing = out.analyzing || (status.analyzing && !status.failed)
			out.missing = out.missing || status.missing || status.installing || status.removing || status.canEnable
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
			c := theme.Success
			soften := true
			switch {
			case state.failed:
				c, soften = theme.Danger, false
			case state.missing || state.analyzing:
				c = theme.Warning
			case state.stopped:
				// Nothing is running: the icon says so instead of the online green.
				c, soften = theme.TextMuted, false
			case !state.running && state.starting:
				c = theme.Warning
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
		// The Download button says it.
		label, color = "", theme.Warning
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
			(status.missing || status.failed || status.canEnable) {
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
	save := handler(func() { a.saveCodeDocument(a.activeCodeDocument()) })
	pane.OnShortcut(ui.Cmd, ui.KeyS, safeEvent0(save))
	if ui.Cmd != ui.Ctrl {
		pane.OnShortcut(ui.Ctrl, ui.KeyS, safeEvent0(save))
	}
	pane.OnShortcut(ui.Cmd|ui.Shift, ui.KeyS, handler(a.saveCodeEdits))
	pane.OnShortcut(ui.Alt, ui.KeyLeft, handler(func() { a.navigateCodeHistory(true) }))
	pane.OnShortcut(ui.Alt, ui.KeyRight, handler(func() { a.navigateCodeHistory(false) }))
	a.codeEditorOutlineShortcuts(pane)
	pane.Children(func() {
		ui.Watch(uiRevision().Get, func(_, _ int) { a.keepActiveCodeTab() })
		ui.DynamicOn(live(a.codeColumnsKey), func(string) { a.codeColumnsView() })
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
		split.ObserveInput(func(event ui.InputEvent) {
			if event.Kind == ui.InputPointerDown || event.Kind == ui.InputKeyDown {
				down = event.Mods&ui.Alt != 0
			}
		})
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

// codeBlameButton switches between the selected-line annotation and a full
// file blame gutter. The selected-line annotation stays visible in both modes.
func (a *app) codeBlameButton(document *codeDocument, column int) {
	full := func() bool {
		view := a.codeViewState(document, column)
		return view != nil && document.viewBlameFull(view)
	}
	type state struct {
		available bool
		tooltip   string
	}
	ui.DynamicOn(live(func() state {
		if !codeBlameAvailable(document) {
			return state{}
		}
		tooltip := tr("Show full-file Git blame; keep the selected-line annotation")
		switch {
		case document.state.Buffer.Modified():
			tooltip = tr("Save changes to refresh Git blame")
		case document.blameError != "":
			tooltip = trf("Git blame failed: %s. Click to retry.", document.blameError)
		case document.blameLoading:
			tooltip = tr("Loading Git blame…")
		case full():
			tooltip = tr("Hide full-file Git blame; keep the selected-line annotation")
		}
		return state{true, tooltip}
	}), func(current state) {
		if current.available {
			flatToggleIconButton("Git Blame", current.tooltip, blameIcon, 15, 4,
				full, func() {
					a.toggleCodeBlame(document)
					a.code.keepBlame = document.blameFull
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
	strip.ObserveInput(func(event ui.InputEvent) {
		if len(made) > 0 {
			last := made[len(made)-1].Bounds()
			if strip.Bounds().X+event.X < last.X+last.W {
				return
			}
		}
		a.newFileOnDoubleClick(event, id)
	})
	strip.Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		// Tabs take their numbers from the order they are made in, so the strip
		// is made again whole when a file opens, closes or is pinned.
		type shown struct{ paths, preview string }
		ui.DynamicOn(live(func() shown { return shown{strings.Join(column().tabs, "\x00"), column().preview} }), func(shown) {
			selected := bindFunc(func() int { return column().activeTab }, func(index int) {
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
					tab.PopoverMenu(func(m *ui.Menu) { a.codeTabMenu(m, id, path, index, services) })
					tab.Drag(codeTabDrag{path: path, column: id})
					// Dropped on a tab, a tab goes before it.
					tab.OnDrop(safeEvent2(func(dragged codeTabDrag, _ ui.Point) { a.moveCodeTab(dragged.path, dragged.column, id, path) }))
					toggle := handler(func() { a.toggleCodeTabPreview(path) })
					tab.ObserveInput(func(event ui.InputEvent) {
						if event.Kind == ui.InputPointerDown && event.Button == 0 && event.Clicks == 2 {
							toggle()
						}
					})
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
						closeButton = compactIconButton(navButtonBase()).Label(tr("Close") + " " + codePathLabel(path)).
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
	blank.ObserveInput(func(event ui.InputEvent) { a.newFileOnDoubleClick(event, id) })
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
			paneSplitPercent(&a.code.markdownPreviewPercent, content, func() {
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
