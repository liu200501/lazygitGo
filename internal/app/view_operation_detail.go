package app

import (
	"path"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// operationView is what the window keeps of one jj operation read as parts:
// the page shown, and the commit and the file whose changes the diff shows.
type operationView struct {
	entry   repository.Commit
	changes repository.OperationChanges
	pages   []operationPage
	page    int
	commit  int
	file    int
	diff    *editor.DiffState

	// fileFilter narrows the files to those in fileRows, by index; fileRow is
	// the chosen file's row there, -1 while the filter hides it.
	fileFilter string
	fileRows   []int
	fileRow    int

	commitList, fileList listState
	tabs                 *ui.ScrollState
}

// operationPage is one tab of an operation's details. An operation has only the
// pages it has something for.
type operationPage struct {
	kind  operationPageKind
	count int
	refs  []operationRefRow
	rest  []repository.OperationSection
}

type operationPageKind int

const (
	operationCommitsPage operationPageKind = iota
	operationBookmarksPage
	operationTagsPage
	operationOtherPage
)

func (p operationPage) label() string {
	switch p.kind {
	case operationCommitsPage:
		return tr("Commits") + " " + strconv.Itoa(p.count)
	case operationBookmarksPage:
		return tr("Bookmarks") + " " + strconv.Itoa(p.count)
	case operationTagsPage:
		return tr("Tags") + " " + strconv.Itoa(p.count)
	}
	return tr("Other")
}

// operationRefRow is one row of the bookmarks or the tags: a title over a group,
// or a name with what became of it.
type operationRefRow struct {
	title string
	count int
	ref   repository.OperationRef
	// remotes are the remotes whose tag of this name moved along with it.
	remotes []string
	index   int
}

// operationPages sorts what an operation did into pages.
func operationPages(changes repository.OperationChanges) []operationPage {
	var pages []operationPage
	if n := len(changes.Commits); n > 0 {
		pages = append(pages, operationPage{kind: operationCommitsPage, count: n + changes.MoreCommits})
	}
	var bookmarks, tags []repository.OperationRef
	var rest []repository.OperationSection
	for _, section := range changes.Sections {
		// The working copy's move repeats the commits.
		if strings.HasPrefix(section.Title, "Changed working copy") && len(changes.Commits) > 0 {
			continue
		}
		refs, ok := section.Refs()
		switch {
		case !ok:
			rest = append(rest, section)
		case strings.HasSuffix(section.Title, "tags"):
			tags = append(tags, refs...)
		default:
			bookmarks = append(bookmarks, refs...)
		}
	}
	if len(bookmarks) > 0 {
		rows := operationRefRows(bookmarks, false)
		pages = append(pages, operationPage{kind: operationBookmarksPage, count: operationRefCount(rows), refs: rows})
	}
	if len(tags) > 0 {
		rows := operationRefRows(tags, true)
		pages = append(pages, operationPage{kind: operationTagsPage, count: operationRefCount(rows), refs: rows})
	}
	if len(rest) > 0 {
		pages = append(pages, operationPage{kind: operationOtherPage, rest: rest})
	}
	return pages
}

// operationRefRows groups names into local and remote ones. With merge, a remote
// name that did what the local one did is a note on that one's row: a fetch
// brings every tag twice.
func operationRefRows(refs []repository.OperationRef, merge bool) []operationRefRow {
	var local, remote []operationRefRow
	at := map[string]int{}
	for _, ref := range refs {
		if ref.Remote == "" {
			at[ref.Name] = len(local)
			local = append(local, operationRefRow{ref: ref})
		}
	}
	for _, ref := range refs {
		if ref.Remote == "" {
			continue
		}
		if i, ok := at[ref.Name]; merge && ok && sameOperationTargets(local[i].ref.Before, ref.Before) &&
			sameOperationTargets(local[i].ref.After, ref.After) {
			local[i].remotes = append(local[i].remotes, ref.Remote)
			continue
		}
		remote = append(remote, operationRefRow{ref: ref})
	}
	var rows []operationRefRow
	add := func(title string, group []operationRefRow) {
		if len(group) == 0 {
			return
		}
		rows = append(rows, operationRefRow{title: title, count: len(group)})
		rows = append(rows, group...)
	}
	add("Local", local)
	add("Remote", remote)
	for i := range rows {
		rows[i].index = i
	}
	return rows
}

func operationRefCount(rows []operationRefRow) int {
	n := 0
	for _, row := range rows {
		if row.title == "" {
			n++
		}
	}
	return n
}

func sameOperationTargets(a, b []repository.OperationTarget) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].CommitID != b[i].CommitID {
			return false
		}
	}
	return true
}

// operationRefState says in a word what became of a name, and its colour.
func operationRefState(ref repository.OperationRef) (string, s.Color) {
	switch {
	case len(ref.After) > 1:
		return "Conflict", s.Palette.Warning
	case len(ref.After) == 0:
		return "Deleted", s.Palette.Danger
	case len(ref.Before) == 0:
		return "Added", s.Palette.Success
	case !sameOperationTargets(ref.Before, ref.After):
		return "Moved", s.Palette.Accent
	case ref.Remote != "" && ref.Untracked && ref.WasTracked:
		return "No longer tracked", s.Palette.Warning
	case ref.Remote != "" && !ref.Untracked && !ref.WasTracked:
		return "Now tracked", s.Palette.Success
	}
	return "Updated", s.Palette.Accent
}

// startOperationView picks the commit to show first: the newest version the
// operation made that has changes of its own.
func (a *app) startOperationView(entry repository.Commit, changes repository.OperationChanges) *operationView {
	view := &operationView{entry: entry, changes: changes, pages: operationPages(changes), commit: -1}
	for i, commit := range changes.Commits {
		if commit.Added && len(commit.Files) > 0 {
			view.commit = i
			break
		}
	}
	if view.commit < 0 {
		for i, commit := range changes.Commits {
			if len(commit.Files) > 0 {
				view.commit = i
				break
			}
		}
	}
	if view.commit < 0 && len(changes.Commits) > 0 {
		view.commit = 0
	}
	view.commitList = listState{Selected: &view.commit, Chosen: func(int) { a.operationCommitChosen(view) }}
	view.fileList = listState{Selected: &view.fileRow, Chosen: func(row int) {
		if row >= 0 && row < len(view.fileRows) {
			view.file = view.fileRows[row]
			a.buildOperationDiff(view)
		}
	}}
	a.operationCommitChosen(view)
	return view
}

func operationTime(entry repository.Commit) time.Time { return time.Unix(entry.UnixTimestamp, 0) }

func (a *app) operationCommitChosen(view *operationView) {
	view.file, view.fileFilter = 0, ""
	view.filterFiles()
	a.buildOperationDiff(view)
}

// files are the files of the chosen commit.
func (v *operationView) files() []repository.OperationFile {
	if v.commit < 0 || v.commit >= len(v.changes.Commits) {
		return nil
	}
	return v.changes.Commits[v.commit].Files
}

// filterFiles lists the files whose path has the text searched for. The diff on
// screen stays, also when its file is not among them.
func (v *operationView) filterFiles() {
	v.fileRows, v.fileRow = nil, -1
	query := strings.ToLower(strings.TrimSpace(v.fileFilter))
	for i, file := range v.files() {
		name := file.Path
		if name == repository.OperationDescriptionFile {
			name = tr("Description")
		}
		if !strings.Contains(strings.ToLower(name), query) {
			continue
		}
		if i == v.file {
			v.fileRow = len(v.fileRows)
		}
		v.fileRows = append(v.fileRows, i)
	}
}

// operationList names the pane of a list of the operation's details.
func (a *app) operationList(list *listState) string {
	switch view := a.operationDetail.view; {
	case view == nil:
	case list == &view.commitList:
		return "operation-commits"
	case list == &view.fileList:
		return "operation-files"
	}
	return ""
}

// buildOperationDiff makes the diff of the chosen file with the diff viewer
// that History uses.
func (a *app) buildOperationDiff(view *operationView) {
	view.diff = nil
	files := view.files()
	if view.file < 0 || view.file >= len(files) {
		return
	}
	file := files[view.file]
	state, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: file.Path},
		repository.Diff{Patch: file.Patch}, repository.DiffOptions{})
	if err == nil {
		view.diff = state
	}
}

// operationDetailBody draws an operation as parts: what it was, and a page for
// each kind of thing it changed. The header and the tabs stay in sight; the
// lists and the diff scroll on their own.
func (a *app) operationDetailBody(view *operationView) {
	host := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(10))
	size := host.Size()
	// A small window leaves room for less: names get a line of their own, and
	// the commits page scrolls as a whole.
	room := func() operationRoom {
		at := size.Get()
		return operationRoom{narrow: at.Width > 0 && at.Width < 340, low: at.Height > 0 && at.Height < 430,
			wide: at.Width >= operationMinSideBySide}
	}
	host.Children(func() {
		narrow := live(func() bool { return room().narrow })
		ui.DynamicOn(narrow, func(narrow bool) { a.operationHeader(view, narrow) })
		if len(view.pages) == 0 {
			operationEmptyPane(reflogIcon, "No commits, bookmarks or tags changed")
			return
		}
		labels := make([]string, len(view.pages))
		for i, page := range view.pages {
			labels[i] = page.label()
		}
		current := func() int { return min(view.page, len(view.pages)-1) }
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(32), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
			tabScroller(&view.tabs).Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0)).Children(func() {
				recordedInput(ui.Tabs(bind(&view.page), labels...).Element).Label(tr("What the operation changed")).Style(s.NoShrink(true))
			})
			// Without the room for two columns there is nothing to choose.
			ui.Show(live(func() bool { return room().wide && view.pages[current()].kind == operationCommitsPage }), func() {
				paneLayoutControl(func() int {
					if a.operationCommitsAbove {
						return commitDetailsTopBottom
					}
					return commitDetailsLeftRight
				}, func(layout int) { a.operationCommitsAbove = layout == commitDetailsTopBottom })
			})
		})
		type shown struct {
			page   int
			room   operationRoom
			beside bool
		}
		ui.DynamicOn(live(func() shown { return shown{current(), room(), room().wide && !a.operationCommitsAbove} }), func(now shown) {
			switch page := view.pages[now.page]; page.kind {
			case operationCommitsPage:
				a.operationCommits(view, now.room, now.beside)
			case operationOtherPage:
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Gap(10)).Children(func() {
						for _, section := range page.rest {
							if section.Title != "" {
								ui.Text(section.Title).Style(s.FontWeight(s.Bold), smallText(1))
							}
							a.operationSectionLines(section.Lines)
						}
					})
				})
			default:
				a.operationRefs(page.refs, now.room.narrow)
			}
		})
	})
}

// operationRoom is what the details have to make do with.
type operationRoom struct{ narrow, low, wide bool }

// operationHeader says what the operation was, who ran it and when.
func (a *app) operationHeader(view *operationView, narrow bool) {
	entry := view.entry
	muted := s.TextColor(s.Palette.TextMuted)
	mono := s.Font(a.settings.BufferFont)
	title := jjOperationText(entry)
	ui.Column().Style(s.NoShrink(true), s.Gap(4), s.MinWidth(0)).Children(func() {
		ui.Text(title).Selectable().Style(s.FontWeight(s.Bold), s.FontSize(15)).Tooltip(entry.Subject)
		if entry.OperationRoot() {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(entry.ShortHash).Selectable().Style(mono, smallText(1))
				flatIconButton("Copy operation ID", "Copy operation ID", copyIcon, 13, 3, nil, func() {
					a.notifyCopied(currentServices(), "operation ID", entry.ReflogID())
				})
			})
			ui.Text(live(func() string {
				facts := []string{relTime(entry.UnixTimestamp)}
				if took := entry.OperationTook(); took >= 100*time.Millisecond {
					facts = append(facts, trf("Took %s", commandLogDuration(took)))
				}
				if narrow {
					return strings.Join(facts, " · ")
				}
				if entry.AuthorName != "" {
					facts = append(facts, entry.AuthorName)
				}
				if name := strings.TrimSuffix(entry.JJWorkspace(), "@"); name != "" {
					facts = append(facts, trf("Workspace %s", name))
				}
				return strings.Join(facts, " · ")
			})).Style(muted, smallText(1), s.MinWidth(0)).
				Tooltip(i18n.FullDateTimeLabel(operationTime(entry), currentLanguage))
		})
		if view.changes.Args != "" && !narrow {
			ui.Text(view.changes.Args).Selectable().Style(mono, muted, smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(view.changes.Args)
		}
	})
}

const (
	operationCommitRowHeight = 30
	// operationCommitTallRow is a row of the commits beside their files, which
	// has a second line for what does not fit the first.
	operationCommitTallRow = 48
	// operationMinSideBySide is the narrowest pane with room for the commits
	// beside their files.
	operationMinSideBySide float32 = 620
	// operationCommitRows is how many commits show before their list scrolls.
	operationCommitRows = 5
)

// operationCommits is the page of the commits: the list, and beside or under it
// the files of the chosen one with their diff.
func (a *app) operationCommits(view *operationView, room operationRoom, beside bool) {
	changes := view.changes
	type item struct {
		index  int
		commit *repository.OperationChange
	}
	items := make([]item, len(changes.Commits))
	for i := range changes.Commits {
		items[i] = item{i, &changes.Commits[i]}
	}
	commits := func(height float32, size s.Attr) {
		list := a.keyboardList(&view.commitList, func() []item { return items }, func(i item) int { return i.index },
			func(i item, row ui.ListRow) { a.operationCommitRow(*i.commit, row, room.narrow, beside) })
		list.RowHeight(height)
		list.Style(size, s.Gap(0))
		var more []string
		if changes.MoreCommits > 0 {
			more = append(more, trf("%d more commits are not shown", changes.MoreCommits))
		}
		if changes.ElidedAdded != "" {
			more = append(more, trf("jj left out %s added commits", changes.ElidedAdded))
		}
		if changes.ElidedRemoved != "" {
			more = append(more, trf("jj left out %s hidden commits", changes.ElidedRemoved))
		}
		if len(more) > 0 {
			ui.Text(strings.Join(more, " · ")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 8), s.NoShrink(true)).
				Tooltip(tr("jj lists the newest commits and counts the rest"))
		}
	}
	if beside {
		pane := func(padding s.Attr, content func()) func() {
			return func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(6), padding).Children(content)
			}
		}
		const inset = commitDetailsPaneGap / 2
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			paneSplit(&a.operationCommitsWidth,
				pane(s.Padding(0, inset, 0, 0), func() { commits(operationCommitTallRow, s.Of(s.Grow(1), s.MinHeight(0))) }),
				pane(s.Padding(0, 0, 0, inset), func() { a.operationFiles(view) }))
		})
		return
	}
	page := func(files s.Attr) {
		commits(operationCommitRowHeight, s.Of(s.Height(float32(min(len(items), operationCommitRows)*operationCommitRowHeight)), s.NoShrink(true)))
		ui.Divider()
		ui.Column().Style(files, s.MinWidth(0)).Children(func() { a.operationFiles(view) })
	}
	if room.low {
		ui.ScrollView().KeepScrollbars(true).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() { page(s.Of(s.Height(320), s.NoShrink(true))) })
		})
		return
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(6)).Children(func() { page(s.Of(s.Grow(1), s.MinHeight(0))) })
}

func (a *app) operationCommitRow(commit repository.OperationChange, row ui.ListRow, narrow, tall bool) {
	mono := s.Font(a.settings.BufferFont)
	quiet := func() s.Attr { return commitMetaStyle(row) }
	marker, color := "−", s.Palette.Danger
	if commit.Added {
		marker, color = "+", s.Palette.Success
	}
	subject := commit.Subject
	if subject == "" || subject == "(no description set)" {
		subject = tr("(no description set)")
	}
	height := float32(operationCommitRowHeight)
	if tall {
		height = operationCommitTallRow
	}
	mark := func() {
		ui.Text(marker).Style(s.FontWeight(s.Bold), rowStatusColor(row, color), s.NoShrink(true), s.Width(10))
	}
	title := func() {
		ui.Text(subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(subject)
	}
	badges := func() {
		if commit.Hidden {
			pillBadge(tr("Hidden")).Style(s.NoShrink(true))
		}
		if commit.Empty {
			pillBadge(tr("Empty")).Style(s.NoShrink(true))
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(height), s.Align(s.Center), s.Gap(8), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(0, 8+scrollbarGutter(t), 0, 8)
	})).Children(func() {
		mark()
		if tall {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
					title()
					badges()
				})
				ui.Row().Style(s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(commit.ChangeID).Style(mono, quiet(), s.NoShrink(true)).Tooltip(commit.CommitID)
					if commit.Refs != "" {
						ui.Text(commit.Refs).Style(quiet(), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(commit.Refs)
					}
				})
			})
			return
		}
		ui.Text(commit.ChangeID).Style(mono, smallText(1), s.NoShrink(true)).Tooltip(commit.CommitID)
		title()
		if commit.Refs != "" && !narrow {
			ui.Text(commit.Refs).Style(quiet(), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(s.Percent(35)), s.MinWidth(0)).Tooltip(commit.Refs)
		}
		badges()
	})
	services := currentServices()
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		m.Item(tr("Copy commit hash")).OnClick(handler(func() { a.notifyCopied(services, "commit hash", commit.CommitID) }))
	}))
}

// operationEmptyPane fills a pane with nothing to show. Its background marks out
// the pane, which would otherwise be lost in the card.
func operationEmptyPane(icon *ui.SVG, words string) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16),
		themed(func(t *ui.Theme) s.Attr { return s.Of(s.Radius(t.Radius), s.Background(t.SurfaceHover.Alpha(0.4))) })).
		Children(func() { emptyMark(icon, words) })
}

// operationFiles lists the files of the chosen commit beside the diff of the
// chosen file, or says there is none.
func (a *app) operationFiles(view *operationView) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() int { return view.commit }), func(at int) {
		if at < 0 || at >= len(view.changes.Commits) || len(view.changes.Commits[at].Files) == 0 {
			operationEmptyPane(fileIcon, "This version has no changes of its own to show.")
			return
		}
		commit := view.changes.Commits[at]
		type item struct {
			index int
			file  *repository.OperationFile
		}
		items := live(func() []item {
			if view.commit != at {
				return nil
			}
			rows := make([]item, len(view.fileRows))
			for i, index := range view.fileRows {
				rows[i] = item{index, &commit.Files[index]}
			}
			return rows
		})
		a.commitDetailsSplitWith(&a.operationFilesWidth, &a.operationFilesHeight, &a.operationFilesCollapsed, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(6)).Children(func() {
				// Above the diff the files have little height, so the search goes
				// into the line of the title.
				above := live(func() bool {
					return a.commitDetailsLayout == commitDetailsTopBottom || a.commitDetailsNarrow[&a.operationFilesWidth]
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true), s.MinWidth(0)).Children(func() {
					ui.Text(tr("Files")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
					pillBadge(strconv.Itoa(len(commit.Files) + commit.MoreFiles)).Style(s.NoShrink(true))
					ui.Show(above, func() { a.operationFileSearch(view).Style(s.Grow(1), s.MinWidth(0)) }, func() { ui.Spacer() })
					paneCollapseButton(&a.operationFilesCollapsed, "Collapse changed files")
				})
				ui.Show(live(func() bool { return !above() }), func() {
					a.operationFileSearch(view).Style(s.Width(s.Fill), s.NoShrink(true))
				})
				ui.Show(live(func() bool { return len(view.fileRows) > 0 }), func() {
					a.keyboardList(&view.fileList, items, func(i item) int { return i.index },
						func(i item, row ui.ListRow) { operationFileRow(*i.file, row) }).Style(s.Grow(1), s.MinHeight(0))
				}, func() {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(tr("No files match this filter")).Style(muted, s.TextAlign(s.Center))
					})
				})
				if commit.MoreFiles > 0 {
					ui.Text(trf("%d more files are not shown", commit.MoreFiles)).Style(muted, smallText(1), s.NoShrink(true))
				}
			})
		}, func() {
			ui.DynamicOn(live(func() *editor.DiffState { return view.diff }), func(state *editor.DiffState) {
				if state == nil {
					operationEmptyPane(fileIcon, "No textual diff")
					return
				}
				a.keyboardDiffViewer(state)
			})
		})
	})
}

// operationFileSearch filters the files by path. Enter opens the first match,
// and Down goes on into the list.
func (a *app) operationFileSearch(view *operationView) ui.Element {
	field := searchField(bind(&view.fileFilter)).Placeholder(tr("Search files"))
	field.OnChange(handler(view.filterFiles))
	first := func() {
		if len(view.fileRows) > 0 {
			view.fileList.chooseRow(0)
		}
	}
	field.OnSubmit(handler(first))
	field.OnShortcut(0, ui.KeyDown, handler(func() {
		if len(view.fileRows) > 0 {
			if view.fileRow < 0 {
				first()
			}
			view.fileList.Focus()
		}
	}))
	return recordedField(field.Element).Label(tr("Search files"))
}

func operationFileRow(file repository.OperationFile, row ui.ListRow) {
	description := file.Path == repository.OperationDescriptionFile
	name, tip := path.Base(file.Path), file.Path
	if description {
		name = tr("Description")
		tip = name
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 8), s.MinWidth(0)).Children(func() {
		if description {
			ui.Icon(editIcon).Style(s.FontSize(13), s.NoShrink(true))
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			return
		}
		fileTypeMark(file.Path, 13, row.Selected)
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(tip)
		letter := operationFileLetter(file.Patch)
		color := s.Palette.Warning
		switch letter {
		case "A":
			color = s.Palette.Success
		case "D":
			color = s.Palette.Danger
		}
		statusSlot(letter, s.Dynamic(func() s.Attr {
			if row.Selected() {
				return statusLetterOnHighlight(letter)
			}
			return s.TextColor(color)
		}))
	})
}

// operationFileLetter reads from the head of a file's patch what became of it.
func operationFileLetter(patch string) string {
	for line := range strings.Lines(patch) {
		switch {
		case strings.HasPrefix(line, "@@"):
			return "M"
		case strings.HasPrefix(line, "new file mode"):
			return "A"
		case strings.HasPrefix(line, "deleted file mode"):
			return "D"
		case strings.HasPrefix(line, "rename from"):
			return "R"
		case strings.HasPrefix(line, "copy from"):
			return "C"
		}
	}
	return "M"
}

// operationRefs is a page of names, one to a line.
func (a *app) operationRefs(rows []operationRefRow, narrow bool) {
	mono := s.Font(a.settings.BufferFont)
	muted := s.TextColor(s.Palette.TextMuted)
	height := float32(operationCommitRowHeight)
	if narrow {
		height = 48
	}
	list := ui.List(func() []operationRefRow { return rows }, func(r operationRefRow) int { return r.index }, func(item operationRefRow, _ ui.ListRow) {
		line := ui.Row().Style(s.Width(s.Fill), s.Height(height), s.Align(s.Center), s.Gap(8), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
			return s.Padding(0, 8+scrollbarGutter(t), 0, 8)
		}))
		if item.title != "" {
			line.Children(func() {
				ui.Text(tr(item.title)).Style(s.FontWeight(s.Bold))
				pillBadge(strconv.Itoa(item.count))
			})
			return
		}
		ref := item.ref
		name := ref.Name
		if ref.Remote != "" {
			name += "@" + ref.Remote
		}
		state, color := operationRefState(ref)
		title := func() {
			ui.Text(name).Selectable().Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(name)
		}
		facts := func() {
			for _, remote := range item.remotes {
				if narrow {
					break
				}
				ui.Text("@"+remote).Style(muted, smallText(1), s.NoShrink(true)).Tooltip(tr("The same on this remote"))
			}
			if !narrow && ref.Remote != "" && ref.Untracked && state != "No longer tracked" && len(ref.After) > 0 {
				ui.Text(tr("Untracked")).Style(muted, smallText(1), s.NoShrink(true))
			}
			pillBadge(tr(state)).Style(s.NoShrink(true), s.TextColor(color), s.Background(color.Alpha(.14)))
			targets := func(targets []repository.OperationTarget) {
				var ids, tips []string
				for _, target := range targets {
					ids = append(ids, target.CommitID)
					tips = append(tips, strings.TrimSpace(target.ChangeID+" "+target.CommitID+" "+target.Subject))
				}
				ui.Text(strings.Join(ids, ", ")).Selectable().Style(mono, muted, smallText(1), s.NoShrink(true)).Tooltip(strings.Join(tips, "\n"))
			}
			moved := !sameOperationTargets(ref.Before, ref.After)
			if len(ref.Before) > 0 && moved {
				targets(ref.Before)
			}
			if len(ref.After) > 0 {
				if moved {
					ui.Text("→").Style(muted, s.NoShrink(true))
				}
				targets(ref.After)
			}
		}
		line.Children(func() {
			if !narrow {
				title()
				facts()
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.MinWidth(0)).Children(title)
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(facts)
			})
		})
	})
	list.RowHeight(height)
	list.Label(tr("What the operation changed")).Style(s.Grow(1), s.MinHeight(0))
}

// operationSectionLines draws the lines of a report section such as the
// bookmarks an operation moved: a name, then what it pointed at before (-)
// and after (+), each with a coloured marker.
func (a *app) operationSectionLines(lines []string) {
	mono := s.Font(a.settings.BufferFont)
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Gap(2)).Children(func() {
		for _, line := range lines {
			switch {
			case strings.HasPrefix(line, "+ ") || strings.HasPrefix(line, "- "):
				color := s.Palette.Success
				if line[0] == '-' {
					color = s.Palette.Danger
				}
				text := line[2:]
				if text == "(absent)" {
					text = tr("(none)")
				}
				ui.Row().Style(s.Gap(8), s.Padding(0, 0, 0, 12)).Children(func() {
					ui.Text(string(line[0])).Style(s.FontWeight(s.Bold), s.TextColor(color), s.NoShrink(true), s.Width(10))
					ui.Text(text).Selectable().Style(mono, smallText(1), s.Grow(1), s.MinWidth(0))
				})
			case strings.HasSuffix(line, ":"):
				ui.Text(strings.TrimSuffix(line, ":")).Selectable().Style(mono, s.FontWeight(s.Bold), smallText(1))
			default:
				ui.Text(line).Selectable().Style(mono, muted, smallText(1))
			}
		}
	})
}
