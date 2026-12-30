package app

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// journalView is the Safety Journal's list and the preview of the chosen
// entry beside it.
type journalView struct {
	list listState
	row  int
	rows []journalRow
	// built is what rows was made from.
	built journalBuilt
	// entries is everything the journal has, before the filter and the search.
	entries   []journalRow
	entriesOf journalStamp
	filter    journalKind
	search    string

	id   string
	side repository.OperationSide
	// asked is what the preview on screen, or the one on its way, was read for.
	asked  journalAsk
	cancel context.CancelFunc
	// preview stays on screen while the next one is read, so moving through
	// the list does not blink.
	preview   *repository.OperationPreview
	previewOf journalMoment
	loading   bool
	failure   string

	// picking shows a box before each file, to take several back at once.
	// Without it the open file is the one to take back.
	picking bool
	ticked  map[string]bool
	journalFileView
	diff journalDiff
}

// journalMoment is one side of one entry.
type journalMoment struct {
	id   string
	side repository.OperationSide
}

// journalStamp tells one reading of the repository from another. A reading
// makes its lists anew, so the first element's address is enough.
type journalStamp struct {
	operation                  *repository.OperationRecord
	snapshot                   *repository.WorkSnapshot
	conflict                   *repository.FileRecoveryRecord
	file                       *repository.File
	count, points, conflictsOf int
	head, day                  string
}

type journalBuilt struct {
	stamp  journalStamp
	filter journalKind
	search string
}

type journalAsk struct {
	moment journalMoment
	stamp  journalStamp
}

// journalKind is what an entry of the timeline is, and what the list's filter
// shows.
type journalKind int

const (
	journalAll journalKind = iota
	journalOperation
	journalCheckpoint
	// journalSavedFile is a conflict kept as it was before it was resolved, or a
	// recovery point that no operation refers to any more.
	journalSavedFile
)

var journalFilters = []string{"All", "Operations", "Checkpoints", "Files"}

// journalRow is a day's heading, which has no id, or one entry of the list.
type journalRow struct {
	day    string
	count  int    // of the entries under a heading
	id     string // as OperationPreviewSession knows it
	at     int64
	title  string
	kind   journalKind
	status string
	moved  bool

	record   repository.OperationRecord
	snapshot repository.WorkSnapshot
	conflict repository.FileRecoveryRecord
}

// journalRowKey is what a row shows, so a row is drawn again when that changes.
type journalRowKey struct {
	day, id, status string
	count           int
	moved           bool
}

func (r journalRow) key() journalRowKey {
	return journalRowKey{day: r.day, count: r.count, id: r.id, status: r.status, moved: r.moved}
}

// journalReadDelay is how long the arrow keys may move through the list before
// a preview is read: each step would start a read that the next one drops.
const journalReadDelay = 60 * time.Millisecond

func (a *app) journalStampNow() journalStamp {
	stamp := journalStamp{count: len(a.snapshot.Operations), points: len(a.snapshot.WorkSnapshots),
		conflictsOf: len(a.snapshot.FileRecoveries), head: a.snapshot.HeadHash, day: time.Now().Format(time.DateOnly)}
	if len(a.snapshot.Operations) > 0 {
		stamp.operation = &a.snapshot.Operations[0]
	}
	if stamp.points > 0 {
		stamp.snapshot = &a.snapshot.WorkSnapshots[0]
	}
	if stamp.conflictsOf > 0 {
		stamp.conflict = &a.snapshot.FileRecoveries[0]
	}
	if len(a.snapshot.Files) > 0 {
		stamp.file = &a.snapshot.Files[0]
	}
	return stamp
}

// journalMoved says HEAD has moved since the entry, so it can no longer be
// undone as a whole although what it kept is still there.
func (a *app) journalMoved(record repository.OperationRecord) bool {
	return record.CanUndo() && record.Snapshot != nil && record.HeadAfter != "" &&
		a.snapshot.HeadHash != "" && record.HeadAfter != a.snapshot.HeadHash
}

// journalEntries are the operations, checkpoints and saved files together,
// newest first.
func (a *app) journalEntries() []journalRow {
	v, stamp := &a.journal, a.journalStampNow()
	if v.entries != nil && v.entriesOf == stamp {
		return v.entries
	}
	entries := make([]journalRow, 0, stamp.count+stamp.points+stamp.conflictsOf)
	owned := make(map[string]bool)
	for _, record := range a.snapshot.Operations {
		for _, point := range []*repository.WorkSnapshot{record.Snapshot, record.AfterSnapshot} {
			if point != nil {
				owned[point.ID] = true
			}
		}
		entries = append(entries, journalRow{id: record.ID, at: record.CreatedAt, title: record.Summary, kind: journalOperation,
			record: record, status: operationStatusLabel(record), moved: a.journalMoved(record)})
	}
	for _, snapshot := range a.snapshot.WorkSnapshots {
		row := journalRow{id: snapshot.PreviewID(), at: snapshot.CreatedAt, title: snapshot.Name, kind: journalCheckpoint,
			snapshot: snapshot, status: tr("Checkpoint")}
		if snapshot.Kind != repository.CheckpointSnapshotKind {
			// The points of an operation are its own Before and After.
			if owned[snapshot.ID] {
				continue
			}
			row.kind, row.status = journalSavedFile, tr("Recovery point")
		}
		entries = append(entries, row)
	}
	for _, record := range a.snapshot.FileRecoveries {
		status, _ := fileRecoveryStatus(record)
		entries = append(entries, journalRow{id: record.PreviewID(), at: record.CreatedAt, title: record.Path, kind: journalSavedFile,
			conflict: record, status: status})
	}
	slices.SortStableFunc(entries, func(x, y journalRow) int { return cmp.Compare(y.at, x.at) })
	v.entries, v.entriesOf = entries, stamp
	return entries
}

// journalRows are the entries the filter and the search leave, under the days
// they are from.
func (a *app) journalRows() []journalRow {
	v := &a.journal
	built := journalBuilt{a.journalStampNow(), v.filter, strings.ToLower(strings.TrimSpace(v.search))}
	if v.rows != nil && v.built == built {
		return v.rows
	}
	entries := a.journalEntries()
	rows := make([]journalRow, 0, len(entries)+8)
	now, last, heading := time.Now(), "", 0
	for _, entry := range entries {
		if v.filter != journalAll && entry.kind != v.filter ||
			!strings.Contains(strings.ToLower(entry.title+"\n"+entry.record.Branch), built.search) {
			continue
		}
		if day := overviewDayLabel(time.Unix(entry.at, 0), now); day != last {
			last, heading = day, len(rows)
			rows = append(rows, journalRow{day: day})
		}
		rows[heading].count++
		rows = append(rows, entry)
	}
	v.rows, v.built = rows, built
	return rows
}

// journalShown is how many entries the list has, its headings not counted.
func (a *app) journalShown() int {
	n := 0
	for _, row := range a.journalRows() {
		if row.id != "" {
			n++
		}
	}
	return n
}

func (a *app) journalEntry() (journalRow, bool) {
	if id := a.journal.id; id != "" {
		for _, entry := range a.journalEntries() {
			if entry.id == id {
				return entry, true
			}
		}
	}
	return journalRow{}, false
}

func (a *app) setJournalFilter(filter journalKind) {
	a.journal.filter = filter
	a.syncJournal()
}

// navigateJournalSearch goes to the next entry found.
func (a *app) navigateJournalSearch(direction int) {
	v, rows := &a.journal, a.journalRows()
	if strings.TrimSpace(v.search) == "" || len(rows) == 0 {
		return
	}
	row := v.row
	for range rows {
		if row = (row + direction + len(rows)) % len(rows); rows[row].id != "" {
			break
		}
	}
	a.chooseJournalRow(row)
	v.list.ScrollIntoView(v.row)
}

// chooseJournalRow follows the list's choice. A heading cannot be chosen: the
// choice passes over it, the way it was going.
func (a *app) chooseJournalRow(row int) {
	v, rows := &a.journal, a.journalRows()
	if row < 0 || row >= len(rows) {
		return
	}
	if rows[row].id == "" {
		before := slices.IndexFunc(rows, func(r journalRow) bool { return r.id != "" && r.id == v.id })
		if before > row && row > 0 {
			row--
		} else {
			row++
		}
		v.row = row
	}
	if id := rows[min(row, len(rows)-1)].id; id != v.id {
		v.id, v.side, v.selected = id, repository.OperationBefore, -1
	}
	a.syncJournal()
}

// syncJournal keeps an entry chosen and its preview up to date with the
// repository. It runs after every change, and does nothing when none matters.
func (a *app) syncJournal() {
	v := &a.journal
	rows := a.journalRows()
	at := slices.IndexFunc(rows, func(r journalRow) bool { return v.id != "" && r.id == v.id })
	if at < 0 {
		if at = slices.IndexFunc(rows, func(r journalRow) bool { return r.id != "" }); at < 0 {
			v.id, v.row, v.preview, v.asked, v.failure, v.loading = "", -1, nil, journalAsk{}, "", false
			a.listJournalFiles("")
			return
		}
		v.id, v.side, v.selected = rows[at].id, repository.OperationBefore, -1
	}
	v.row = at
	a.requestJournalPreview()
}

func (a *app) setJournalSide(side repository.OperationSide) {
	if a.journal.side != side {
		a.journal.side = side
		a.syncJournal()
	}
}

// requestJournalPreview reads the chosen moment unless it was read for the
// state the repository is in.
func (a *app) requestJournalPreview() {
	v := &a.journal
	ask := journalAsk{moment: journalMoment{v.id, v.side}, stamp: a.journalStampNow()}
	if v.asked == ask || a.actionBusy {
		return
	}
	session, ok := a.session.(repository.OperationPreviewSession)
	if !ok {
		v.asked, v.preview = ask, nil
		return
	}
	if v.cancel != nil {
		v.cancel()
	}
	same := v.asked.moment == ask.moment
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	v.asked, v.cancel, v.failure = ask, cancel, ""
	v.loading = !same || v.preview == nil
	changed := make([]string, 0, min(len(a.snapshot.Files), repository.MaxPreviewFiles))
	for _, file := range a.snapshot.Files[:cap(changed)] {
		changed = append(changed, file.Path)
	}
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		defer cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(journalReadDelay):
		}
		preview, err := session.OperationPreview(ctx, ask.moment.id, ask.moment.side, changed)
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if a.generation != generation || v.asked != ask {
				return false
			}
			v.loading = false
			if err != nil {
				v.failure, v.preview = safeError(err), nil
				return true
			}
			a.showJournalPreview(ask.moment, preview)
			return true
		})
	}()
}

// showJournalPreview puts a preview on screen. No file is ticked until the user
// ticks it; one of the moment already there keeps its ticks and the open file.
func (a *app) showJournalPreview(moment journalMoment, preview repository.OperationPreview) {
	v := &a.journal
	ticked, open := map[string]bool{}, ""
	if v.preview != nil && v.previewOf == moment {
		for _, file := range v.preview.Files {
			if v.ticked[file.Path] {
				ticked[file.Path] = file.State == repository.PreviewNewer
			}
		}
		open = v.chosenFile()
	} else {
		v.show, v.picking = journalEveryFile, false
	}
	v.preview, v.previewOf, v.ticked = &preview, moment, map[string]bool{}
	for _, file := range preview.Files {
		// A file written again since it was ticked is asked about anew.
		newer, on := ticked[file.Path]
		if on && file.State != repository.PreviewSame && newer == (file.State == repository.PreviewNewer) {
			v.ticked[file.Path] = true
		}
	}
	a.listJournalFiles(open)
}

func (a *app) journalTicked() []string {
	v := &a.journal
	if v.preview == nil {
		return nil
	}
	var paths []string
	for _, file := range v.preview.Files {
		if v.ticked[file.Path] {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

// journalToTakeBack are the ticked files, or the open one while none can be
// ticked.
func (a *app) journalToTakeBack() []string {
	v := &a.journal
	if v.picking {
		return a.journalTicked()
	}
	if open := v.chosenFile(); a.journalCanTick(open) {
		return []string{open}
	}
	return nil
}

// takeBackWords name what bringing files back does to them.
type takeBackWords struct {
	button, title, one, many, confirm, doneOne, doneMany string
}

// journalWordsFor finds the words for the files. An entry that kept only the
// index either stages a file again or, where it was not staged then, unstages
// it.
func (a *app) journalWordsFor(paths []string) takeBackWords {
	preview := a.journal.preview
	if preview == nil || preview.Scope != repository.PreviewIndex {
		return takeBackWords{"Take back files (%d)", "Take back files", "Take back %s?", "Take back %d files?", "Take back", "Took back %s", "Took back %d files"}
	}
	stage, unstage := false, false
	for _, file := range preview.Files {
		// With nothing chosen, the words are for what could be.
		if len(paths) == 0 && file.State == repository.PreviewSame || len(paths) > 0 && !slices.Contains(paths, file.Path) {
			continue
		}
		if file.Group == repository.PreviewUnstagedThen {
			unstage = true
		} else {
			stage = true
		}
	}
	switch {
	case stage && unstage:
		return takeBackWords{"Restore staging (%d)", "Restore staging", "Restore the staging of %s?", "Restore the staging of %d files?", "Restore", "Restored the staging of %s", "Restored the staging of %d files"}
	case unstage:
		return takeBackWords{"Unstage (%d)", "Unstage files", "Unstage %s?", "Unstage %d files?", "Unstage", "Unstaged %s", "Unstaged %d files"}
	}
	return takeBackWords{"Stage again (%d)", "Stage again", "Stage %s again?", "Stage %d files again?", "Stage again", "Staged %s", "Staged %d files again"}
}

// confirmTakeBack asks before the chosen files are written over.
func (a *app) confirmTakeBack() { a.confirmTakeBackOf(a.journalToTakeBack()) }

func (a *app) confirmTakeBackOf(paths []string) {
	v := &a.journal
	session, ok := a.session.(repository.OperationPreviewSession)
	if a.actionBusy || !ok || len(paths) == 0 || v.preview == nil {
		return
	}
	moment, words := v.previewOf, a.journalWordsFor(paths)
	newer := 0
	for _, file := range v.preview.Files {
		if file.State == repository.PreviewNewer && slices.Contains(paths, file.Path) {
			newer++
		}
	}
	detail := tr("The files become what they were then. Your branch and what is staged do not change.")
	if v.preview.Scope == repository.PreviewIndex {
		detail = tr("Only what is staged changes. Your files on disk do not.")
	}
	if newer > 0 && len(paths) == 1 {
		detail += "\n" + tr("It was changed after this operation.")
	} else if newer > 0 {
		detail += "\n" + oneOr(newer, tr("1 of them was changed after this operation."), trf("%d of them were changed after this operation.", newer))
	}
	if a.safetyJournalLevel() == repository.SafetyOff {
		detail += "\n" + tr("The safety journal is off, so what they hold now is lost.")
	} else {
		detail += "\n" + tr("What they hold now is saved first, so this can be undone.")
	}
	a.askConfirm(confirmRequest{
		title:        words.title,
		message:      oneOr(len(paths), trf(words.one, paths[0]), trf(words.many, len(paths))),
		detail:       detail,
		confirmLabel: words.confirm,
		run: func() {
			a.beginRepositoryActionMessage(oneOr(len(paths), trf(words.doneOne, paths[0]), trf(words.doneMany, len(paths))), "",
				func(ctx context.Context, _ repository.Session) error {
					return session.TakeBackOperationFiles(ctx, moment.id, moment.side, paths)
				}, nil)
		},
	})
}

// journalPage is the Safety Journal: everything that can be brought back in one
// timeline and, beside it, what the chosen entry kept.
func (a *app) journalPage() {
	if a.journalReveal != "" {
		a.revealJournalEntry()
	}
	a.syncJournal()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if a.journalReveal != "" {
			a.revealJournalEntry()
			a.journal.list.ScrollIntoView(a.journal.row)
			redraw()
			return
		}
		a.syncJournal()
	})
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionJournal],
			"Expand list pane", a.journalListPane, a.journalDetailPane)
	})
}

// revealJournalEntry chooses the entry asked for, whatever the list is
// narrowed to.
func (a *app) revealJournalEntry() {
	v := &a.journal
	v.id, v.side, v.selected = a.journalReveal, repository.OperationBefore, -1
	v.filter, v.search = journalAll, ""
	a.journalReveal = ""
	a.syncJournal()
}

func (a *app) journalListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).
		Role(ui.RoleRegion).Label(tr("Safety Journal")).Children(func() {
		busy := func() bool { return a.actionBusy }
		paneHeader(softResetIcon, "Safety Journal", []headerAction{
			refreshAction(a.repositoryRefresh("Refresh the journal", "Read the journal again (F5)"), 2),
			buttonAction("Create checkpoint", "Save all current work without changing it", plusIcon, 15, 4, 1, busy, a.openCheckpointForm),
		}, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionJournal], "Collapse list pane") })
		a.safetyJournalNotice()
		ui.DynamicOn(live(func() string { return a.journalNotice }), func(notice string) {
			if notice != "" {
				ui.Text(notice).Selectable().Style(s.TextColor(s.Palette.Warning))
			}
		})
		ui.Show(live(func() bool { return len(a.journalEntries()) == 0 }), func() {
			a.emptyList(sectionJournal, a.journalEmpty)
		}, func() {
			listSearchField(&a.sectionSearch[sectionJournal], &a.journal.search, "Search the journal", "Filter by name or branch",
				func() (int, int) { return a.journalShown(), len(a.journalEntries()) }, a.syncJournal)
			segmentedChoice("Show in the journal", journalFilters, func() int { return int(a.journal.filter) },
				func(choice int) { a.setJournalFilter(journalKind(choice)) })
			ui.Show(live(func() bool { return a.journalShown() == 0 }), func() {
				listSearchEmpty("Nothing in the journal matches")
			}, a.journalList)
		})
		ui.Divider()
		a.safetyJournalToggle()
	})
}

// journalEmpty says what will be listed at the journal's level.
func (a *app) journalEmpty() {
	ui.DynamicOn(live(a.safetyJournalLevel), func(level repository.SafetyLevel) {
		hint := "Discards, resets, rebases, branch deletions, dropped stashes and patch applications appear here. Safe recovery is revalidated before every Undo."
		switch level {
		case repository.SafetyEssential:
			hint = "Staging, discarded lines, hard reset, Continue, Skip and Abort appear here."
		case repository.SafetyOff:
			hint = "Nothing is recorded while the safety journal is off."
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			emptyJournalState("Nothing recorded yet", hint)
			navButton(tr("Create checkpoint…")).Tooltip(tr("Save all current work without changing it")).
				Disabled(liveBool(func() bool { return a.actionBusy })).OnClick(handler(a.openCheckpointForm))
		})
	})
}

func (a *app) journalDetailPane() {
	window := ui.Current()
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip))).Children(func() {
		// A small window puts the files above their changes and lets the whole
		// preview scroll.
		ui.DynamicOn(func() bool {
			size := window.Size().Get()
			return size.Width < 1250 || size.Height < 700
		}, a.journalPreviewPane)
	})
}

func (a *app) journalList() {
	v := &a.journal
	v.list.Selected, v.list.KeepOffset = &v.row, true
	v.list.Chosen = a.chooseJournalRow
	v.list.Label = func(row int) string {
		if rows := a.journalRows(); row >= 0 && row < len(rows) {
			return rows[row].day + rows[row].title
		}
		return ""
	}
	a.keyboardList(&v.list, a.journalRows, journalRow.key, func(item journalRow, r ui.ListRow) {
		if item.id == "" {
			journalDayHeading(item)
			return
		}
		a.journalListRow(item, r)
	}).Style(s.Grow(1), s.MinHeight(0))
}

// journalDayHeading parts the days: the day, how much it has, and a line to
// the list's edge.
func journalDayHeading(item journalRow) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 10, 6, 10)).Children(func() {
		ui.Text(item.day).Style(s.FontWeight(s.Bold), smallText(2), s.SingleLine(true), s.NoShrink(true))
		ui.Text(strconv.Itoa(item.count)).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.NoShrink(true))
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(s.Palette.Border.Alpha(0.6)))
	})
}

// journalOrigin is where an entry is from: the branch of an operation, or the
// kind of what was saved.
func (a *app) journalOrigin(item journalRow) string {
	switch {
	case item.kind == journalOperation:
		return a.journalScopeDetail(item.record)
	case item.conflict.OperationID != "":
		return tr("Conflict recovery")
	}
	return item.status
}

// journalDetail is when and where an entry is from.
func (a *app) journalDetail(item journalRow, layout string) string {
	detail := time.Unix(item.at, 0).Format(layout)
	if origin := a.journalOrigin(item); origin != "" {
		detail += " · " + origin
	}
	return detail
}

// journalIcon tells the kinds of entry apart at a glance.
func journalIcon(item journalRow) *ui.SVG {
	switch {
	case item.conflict.OperationID != "":
		return conflictIcon
	case item.kind == journalCheckpoint:
		return pinIcon
	case item.kind == journalSavedFile:
		return diskIcon
	}
	switch item.record.Kind {
	case repository.OperationStage:
		return stagedIcon
	case repository.OperationUnstage:
		return unstagedIcon
	case repository.OperationDiscard, repository.OperationDiscardLines:
		return trashIcon
	case repository.OperationReset:
		return hardResetIcon
	case repository.OperationRebase, repository.OperationAbsorb, repository.OperationHistoryPatch:
		return rebaseIcon
	case repository.OperationCommit:
		return commitNodeIcon
	case repository.OperationMerge:
		return mergeIcon
	case repository.OperationCherryPick:
		return cherryPickIcon
	case repository.OperationRevert:
		return revertIcon
	case repository.OperationPatchApply:
		return applyFileIcon
	case repository.OperationStashApply, repository.OperationStashSave, repository.OperationStashDrop, repository.OperationStashRewrite:
		return stashIcon
	case repository.OperationCheckout, repository.OperationBranchCreate, repository.OperationBranchRename, repository.OperationBranchDelete:
		return branchIcon
	case repository.OperationTagCreate, repository.OperationTagDelete:
		return tagsIcon
	case repository.OperationFileRestore, repository.OperationTakeBack:
		return undoIcon
	case repository.OperationTransition:
		return continueIcon
	case repository.OperationIgnore, repository.OperationExclude:
		return eyeOffIcon
	}
	return historyIcon
}

// journalRowColor is how an entry stands.
func journalRowColor(t *ui.Theme, item journalRow) s.Color {
	switch {
	case item.moved, item.conflict.Status == repository.FileRecoveryInterrupted:
		return t.Warning
	case item.kind == journalOperation:
		return journalStatusColor(t, item.record)
	case item.conflict.Status == repository.FileRecoveryRestored:
		return t.TextMuted
	}
	return t.Accent
}

// journalMarkSize is the round mark of an entry, the same as the reflog's.
const journalMarkSize = 24

// journalListRow is an entry: a round mark with what was done, in the color of how
// it stands, then its title and time over where it is from and its state.
func (a *app) journalListRow(item journalRow, r ui.ListRow) {
	window := ui.Current()
	status := item.status
	switch {
	case item.moved:
		status = tr("Files only")
	case item.conflict.Status == repository.FileRecoveryInterrupted:
		status = tr("Interrupted")
	}
	standing := s.Dynamic(func() s.Attr {
		if t := window.Theme(); !r.Selected() {
			return s.TextColor(journalRowColor(t, item))
		}
		return s.TextColor(s.Palette.AccentText)
	})
	line := s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))
	ui.Row().Style(line, s.Padding(8, 10)).Children(func() {
		ui.Box().Tooltip(status).Style(s.Width(journalMarkSize), s.Height(journalMarkSize), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			cornerRadius(journalMarkSize/2), s.Dynamic(func() s.Attr {
				t := window.Theme()
				if r.Selected() {
					return s.Background(t.AccentText.Alpha(0.16))
				}
				return s.Background(journalRowColor(t, item).Alpha(0.15))
			})).Children(func() {
			ui.Icon(journalIcon(item)).Style(s.FontSize(14), standing)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(line).Children(func() {
				title := ui.Text(item.title).Tooltip(item.title).
					Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				if item.record.UndoneAt != 0 {
					// Undone, it no longer stands.
					title.Style(rowMuted(r))
				}
				made := time.Unix(item.at, 0)
				ui.Text(live(func() string { return relTime(item.at) })).Tooltip(requestTime(made)).
					Style(rowMuted(r), smallText(2), s.SingleLine(true), s.NoShrink(true))
			})
			ui.Row().Style(line).Children(func() {
				ui.Text(a.journalOrigin(item)).Style(rowMuted(r), smallText(2), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				// Most entries can be brought back; only the others need saying.
				if item.moved || !item.record.CanUndo() && item.snapshot.ID == "" {
					ui.Text(status).Style(standing, smallText(2), s.SingleLine(true), s.NoShrink(true))
				}
			})
		})
	})
	services := currentServices()
	r.Element().PopoverMenu(safeEvent(func(m *ui.Menu) { a.journalRowMenu(m, item, services) }))
}

// journalRowMenu is the right-click menu of an entry: the ways back it has,
// each of which asks and checks the repository again, then the way out.
func (a *app) journalRowMenu(m *ui.Menu, item journalRow, services uiServices) {
	if item.id == "" {
		return
	}
	busy, start := a.actionBusy, ""
	switch {
	case item.kind == journalOperation:
		start = item.record.HeadBefore
		m.Item(tr("Undo it all")).Disabled(busy || item.moved || !item.record.CanUndo()).
			OnClick(handler(func() { a.confirmUndoOperation(item.record) }))
	case item.snapshot.ID != "":
		// Only its preview knows the commit a recovery point stands on.
		if v := &a.journal; v.preview != nil && v.previewOf.id == item.id {
			start = v.preview.Point
		}
		m.Item(tr("Restore it all")).Disabled(busy).OnClick(handler(func() { a.confirmRestoreWorkSnapshot(item.snapshot) }))
	default:
		label := tr("Restore unresolved")
		if item.conflict.Status == repository.FileRecoveryInterrupted {
			label = tr("Retry")
		}
		m.Item(label).Disabled(busy || !fileRecoveryCanRestore(item.conflict)).
			OnClick(handler(func() { a.confirmRestoreFileRecovery(item.conflict) }))
		m.Separator()
		a.copyPathItems(m, services, item.conflict.Path)
		return
	}
	m.Item(tr("New branch here…")).Disabled(busy || start == "").OnClick(handler(func() { a.openCreateBranchHereForm(start) }))
	m.Separator()
	m.Item(tr("Copy title")).OnClick(handler(func() { a.notifyCopied(services, "title", item.title) }))
	m.Item(tr("Copy commit hash")).Disabled(start == "").OnClick(handler(func() { a.notifyCopied(services, "commit hash", start) }))
	m.Separator()
	remove := func() { a.confirmDeleteOperation(item.record) }
	if item.kind != journalOperation {
		remove = func() { a.confirmDeleteWorkSnapshot(item.snapshot) }
	}
	m.Item(tr("Delete")).Danger().Disabled(busy || item.kind == journalOperation && !item.record.CanDelete()).OnClick(handler(remove))
}

// journalPreviewPane is the chosen entry: what it was, what coming back would
// change, its files, and the ways to bring them back.
func (a *app) journalPreviewPane(narrow bool) {
	type shown struct {
		id      string
		side    repository.OperationSide
		preview *repository.OperationPreview
		failure string
		busy    bool
		status  string
	}
	ui.DynamicOn(live(func() shown {
		v := &a.journal
		entry, _ := a.journalEntry()
		now := shown{id: v.id, side: v.side, preview: v.preview, failure: v.failure, status: entry.record.Status + entry.status + entry.conflict.Error}
		// The preview before stays while the next is read, until that proves
		// slow; it never stands under another entry's name.
		now.busy = a.loadingVisible("journal-preview", v.loading)
		return now
	}), func(now shown) {
		entry, ok := a.journalEntry()
		if !ok {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
				ui.Text(tr("See what will change before you bring anything back")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		}
		a.journalPreviewHead(entry)
		stale := now.preview != nil && a.journal.previewOf != journalMoment{now.id, now.side}
		switch {
		case now.busy:
			loadingPaneNow("Reading the recovery point", "Reading the recovery point…")
		case stale || now.preview == nil && a.journal.loading:
			ui.Column().Style(s.Grow(1))
		case now.preview == nil:
			ui.Column().Style(s.Grow(1), s.Padding(4, 16)).Children(func() {
				if now.failure != "" {
					ui.Text(now.failure).Selectable().Style(s.TextColor(s.Palette.Danger))
				}
			})
			a.journalActions(entry, nil)
		default:
			a.journalPreviewBody(entry, now.preview, narrow)
		}
	})
}

func (a *app) journalPreviewHead(entry journalRow) {
	record := entry.record
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(14, 16, 10, 16), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(entry.title).Selectable().Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…")).Tooltip(entry.title)
			detail := a.journalDetail(entry, "2006-01-02 15:04")
			problem := record.Error
			switch {
			case entry.kind == journalOperation:
				if heads := operationHeadDetail(record); heads != "" {
					detail += " · " + heads
				}
			case entry.conflict.OperationID != "":
				detail += " · " + fileRecoveryStageSummary(entry.conflict)
				if entry.conflict.Status == repository.FileRecoveryInterrupted {
					problem = entry.conflict.Error
				}
			}
			ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(detail)
			if problem != "" {
				ui.Text(problem).Selectable().Style(s.TextColor(s.Palette.Danger), smallText(1))
			}
		})
		switch {
		case entry.kind == journalOperation:
			if record.AfterSnapshot != nil || record.IndexAfter != "" {
				segmentedChoice("Moment shown", []string{"Before", "After"}, func() int { return int(a.journal.side) },
					func(side int) { a.setJournalSide(repository.OperationSide(side)) })
			}
			iconButton(tr("Delete")+" "+record.ID, "Delete this safety journal entry", trashIcon,
				func() bool { return a.actionBusy || !record.CanDelete() }, func() { a.confirmDeleteOperation(record) })
		case entry.snapshot.ID != "":
			iconButton(tr("Delete")+" "+entry.snapshot.ID, "Delete this recovery entry", trashIcon,
				func() bool { return a.actionBusy }, func() { a.confirmDeleteWorkSnapshot(entry.snapshot) })
		default:
			status, tip := fileRecoveryStatus(entry.conflict)
			pillBadge(status).Style(s.NoShrink(true)).Tooltip(tip)
		}
	})
}

// segmentedChoice is a few choices side by side, one of them on.
func segmentedChoice(label string, names []string, chosen func() int, choose func(int)) {
	ui.Row().Role(ui.RoleRadioGroup).Label(tr(label)).Style(s.Padding(3), s.Gap(2), s.NoShrink(true), s.AlignSelf(s.Start),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface.Alpha(0.6)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
		for i, name := range names {
			on := func() bool { trackUI(); return chosen() == i }
			segment := navButtonBase().Role(ui.RoleRadio).Checked(liveBool(on)).Label(tr(name))
			segment.Style(s.Padding(4, 12), s.Align(s.Center), restyled(func(t *ui.Theme) s.Attr {
				radius := s.Radius(chromeRadius(t.Radius + 1))
				if !on() {
					return s.Of(radius, s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
				}
				return s.Of(radius, s.Background(t.Accent), s.TextColor(t.AccentText), s.FontWeight(s.Bold))
			}))
			segment.OnClick(handler(func() { choose(i) }))
			segment.Children(func() { ui.Text(tr(name)).Style(s.SingleLine(true)) })
		}
	})
}

func (a *app) journalPreviewBody(entry journalRow, preview *repository.OperationPreview, narrow bool) {
	if narrow {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() { a.journalPreviewContent(entry, preview, true) })
		})
	} else {
		a.journalPreviewContent(entry, preview, false)
	}
	ui.Divider()
	a.journalActions(entry, preview)
}

func (a *app) journalPreviewContent(entry journalRow, preview *repository.OperationPreview, narrow bool) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(10), s.Padding(0, 16, 12, 16)).Children(func() {
		a.journalNoteBox(entry, preview)
		if preview.Scope != repository.PreviewConflict {
			a.journalFacts(entry, preview)
		}
	})
	ui.Divider()
	if len(preview.Files) == 0 {
		text := "This moment had no changes to files."
		switch {
		case preview.Missing:
			text = "What this moment held is no longer kept."
		case preview.Scope == repository.PreviewRefs:
			text = "This entry kept no files, only where the branch was."
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
			ui.Text(tr(text)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		})
	} else {
		pane := ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(8, 16))
		if narrow {
			pane.Style(s.Height(560), s.NoShrink(true))
		} else {
			pane.Style(s.Grow(1), s.MinHeight(0))
		}
		pane.Children(func() { a.journalFilesAndDiff(preview) })
	}
}

// journalNoteBox says what the entry cannot do, where there is such a thing.
func (a *app) journalNoteBox(entry journalRow, preview *repository.OperationPreview) {
	color, text := s.Palette.Accent, ""
	switch {
	case preview.Scope == repository.PreviewConflict:
		switch {
		case !fileRecoveryCanRestore(entry.conflict):
			text = tr("Original unresolved state restored")
		case preview.UndoBlocked != "":
			color, text = s.Palette.Warning, tr("The file was changed after the conflict was resolved, so it cannot be restored.")
		default:
			text = tr("The file and its place in Git go back to the unresolved conflict. Other files do not change.")
		}
	case entry.snapshot.ID != "":
		if preview.UndoBlocked != "" && journalDiffers(preview) {
			color, text = s.Palette.Warning, tr("Some of these files have changes now, so it cannot all be restored.")+" "+tr("You can still take back files.")
		}
	case entry.record.CanUndo() && preview.UndoBlocked != "":
		color = s.Palette.Warning
		switch preview.UndoBlocked {
		case repository.UndoBlockedMoved:
			text = tr("There are newer commits, or another branch is checked out, so it cannot all be undone.")
		case repository.UndoBlockedNewer:
			text = tr("Files were changed after this operation, and undoing it all would overwrite them.")
		default:
			text = tr(preview.UndoBlocked)
		}
		if len(preview.Files) > 0 {
			text += " " + tr("You can still take back files.")
		}
	case preview.Scope == repository.PreviewIndex:
		text = tr("Only what was staged is kept here, not the files on disk.")
	}
	if text == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9), s.Padding(8, 12), s.Background(color.Alpha(0.12)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(15), s.TextColor(color), s.NoShrink(true))
		ui.Text(text).Style(smallText(1), s.Grow(1), s.MinWidth(0))
	})
}

// journalDiffers says taking the moment's files back would change something.
func journalDiffers(preview *repository.OperationPreview) bool {
	return preview.MoreFiles > 0 || slices.ContainsFunc(preview.Files, func(file repository.PreviewFile) bool { return file.State != repository.PreviewSame })
}

// journalFacts are the three things a moment is made of, each with what it is
// now.
func (a *app) journalFacts(entry journalRow, preview *repository.OperationPreview) {
	differ, stagedThen := 0, 0
	for _, file := range preview.Files {
		if file.State != repository.PreviewSame {
			differ++
		}
		if file.Group == repository.PreviewStaged {
			stagedThen++
		}
	}
	stagedNow := 0
	for _, file := range a.snapshot.Files {
		if file.Staged {
			stagedNow++
		}
	}
	files := func(n int) string { return oneOr(n, tr("1 file"), trf("%d files", n)) }

	branch := tr("Detached HEAD")
	if preview.Branch != "" {
		branch = trf("Branch %s", preview.Branch)
	} else if entry.snapshot.ID != "" {
		branch = tr("Commit")
	}
	head, note := tr("No commit yet"), tr("Same as now")
	if preview.Point != "" {
		head = shortHash(preview.Point)
		if preview.HeadNow != "" && preview.HeadNow != preview.Point {
			head = shortHash(preview.HeadNow) + " → " + head
		}
	} else if preview.Head != "" {
		head, note = shortHash(preview.Head), tr("This commit is gone")
	}
	var parts []string
	if n := preview.Regained; n > 0 {
		parts = append(parts, oneOr(n, tr("1 commit to regain"), trf("%d commits to regain", n)))
	}
	if n := preview.Beyond; n > 0 {
		parts = append(parts, oneOr(n, tr("1 newer commit now"), trf("%d newer commits now", n)))
	}
	if len(parts) > 0 {
		note = strings.Join(parts, " · ")
	}
	more := ""
	if preview.MoreFiles > 0 {
		more = "+"
	}
	staging, stagingNote := files(stagedThen), trf("Now: %s", files(stagedNow))
	tree, treeNote := files(len(preview.Files))+more, trf("%s differ from now", files(differ))
	if differ == 0 {
		treeNote = tr("Same as now")
	}
	switch {
	case preview.Missing || preview.Scope == repository.PreviewRefs:
		staging, stagingNote, tree, treeNote = tr("Not kept"), "", tr("Not kept"), ""
	case preview.Scope == repository.PreviewIndex:
		tree, treeNote = tr("Not kept"), tr("Your files on disk will not change")
	case preview.Scope == repository.PreviewSingleFile:
		staging, stagingNote = tr("Not kept"), tr("What is staged will not change")
	}

	ui.Row().Style(s.Width(s.Fill), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		fact := func(name, value, note, tooltip string, mono bool) {
			cell := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2), s.Padding(9, 14))
			if tooltip != "" {
				cell.Tooltip(tooltip)
			}
			cell.Children(func() {
				muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(name).Style(muted)
				text := ui.Text(value).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
				if mono {
					text.Style(s.Font(a.settings.BufferFont))
				}
				ui.Text(note).Style(muted)
			})
		}
		fact(branch, head, note, strings.Join(preview.Commits, "\n"), true)
		ui.Divider()
		fact(tr("Staging area"), staging, stagingNote, "", false)
		ui.Divider()
		fact(tr("Working tree"), tree, treeNote, "", false)
	})
}

// journalActions are the ways back, the safest one for the entry filled in.
func (a *app) journalActions(entry journalRow, preview *repository.OperationPreview) {
	record := entry.record
	point, conflict := entry.snapshot.ID != "", entry.conflict.OperationID != "" && fileRecoveryCanRestore(entry.conflict)
	whole := (record.CanUndo() || point || conflict) && (preview == nil || preview.UndoBlocked == "")
	if point && preview != nil && !journalDiffers(preview) {
		whole = false
	}
	files := preview != nil && len(preview.Files) > 0 && preview.Scope != repository.PreviewConflict
	// How many files everything at once changes: undoing goes to the moment
	// before, so the files of the one after do not count it.
	count := 0
	if preview != nil && a.journal.side == repository.OperationBefore {
		count = a.journal.countFiles(journalDifferentFiles) + preview.MoreFiles
	}
	// Where only one file or its staging was changed, undoing it all is the
	// same as taking that file back.
	if count == 1 && whole && record.CanUndo() && (preview.Scope == repository.PreviewIndex || preview.Scope == repository.PreviewSingleFile) {
		files = false
	}
	all := func(name string) string {
		if count == 0 {
			return tr(name)
		}
		return trf(name+" (%d)", count)
	}
	branch := preview != nil && preview.Point != "" && preview.Point != preview.HeadNow
	if !record.CanUndo() && !point && !conflict && !files && !branch {
		return
	}
	busy := func() bool { return a.actionBusy }
	button := func(label string, primary bool) ui.Element {
		if primary {
			return navPrimaryButton(label)
		}
		return navButton(label)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(9), s.Wrap(true), s.Padding(11, 14), s.NoShrink(true)).Children(func() {
		note := ""
		switch {
		case whole && point:
			note = "Your branch does not move, and this entry is kept"
		case whole && conflict:
			note = "The file is checked again before it is replaced"
		case whole:
			note = "The repository is checked again before anything is undone"
		case files && a.safetyJournalLevel() != repository.SafetyOff:
			note = "What the files hold now is saved first"
		}
		ui.Text(tr(note)).Style(s.Grow(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"))
		if branch {
			navButton(tr("New branch here…")).Tooltip(trf("Start a branch at %s. Your files do not change.", shortHash(preview.Point))).
				Disabled(liveBool(busy)).OnClick(handler(func() { a.openCreateBranchHereForm(preview.Point) }))
		}
		if files {
			label := live(func() string {
				paths := a.journalToTakeBack()
				return trf(a.journalWordsFor(paths).button, len(paths))
			})
			ui.DynamicOn(label, func(label string) {
				button(label, !whole).Disabled(liveBool(func() bool { return a.actionBusy || len(a.journalToTakeBack()) == 0 })).
					OnClick(handler(a.confirmTakeBack))
			})
		}
		off := liveBool(func() bool { return a.actionBusy || !whole })
		switch {
		case point:
			button(all("Restore it all"), whole).Label(tr("Restore") + " " + entry.snapshot.ID).Disabled(off).
				OnClick(handler(func() { a.confirmRestoreWorkSnapshot(entry.snapshot) }))
		case conflict:
			label := tr("Restore unresolved")
			if entry.conflict.Status == repository.FileRecoveryInterrupted {
				label = tr("Retry")
			}
			// An interrupted restore is retried whatever the file looks like now:
			// it checks the file itself.
			button(label, true).Disabled(liveBool(func() bool {
				return a.actionBusy || !whole && entry.conflict.Status != repository.FileRecoveryInterrupted
			})).OnClick(handler(func() { a.confirmRestoreFileRecovery(entry.conflict) }))
		case record.CanUndo():
			button(all("Undo it all"), whole).Label(tr("Undo") + " " + record.ID).
				Disabled(off).
				OnClick(handler(func() { a.confirmUndoOperation(record) }))
		}
	})
}
