package app

import (
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"
	"github.com/jesseduffield/lazygit/pkg/commands/patch"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// customPatchEntry is one immutable commit/file selection. Whole entries keep
// Git's canonical file patch. Partial entries keep that same source plus
// content-based line identities, so viewer layout and display options never
// become patch coordinates.
type customPatchEntry struct {
	commit      repository.Commit
	file        repository.CommitFile
	sourcePatch string
	whole       bool
	lines       []patch.LineIdentity
	order       uint64
}

type customPatchState struct {
	open         bool
	entries      []customPatchEntry
	nextOrder    uint64
	revision     uint64
	pending      int
	addToken     uint64
	previewOpen  bool
	previewLoad  bool
	preview      *repository.PatchPreview
	previewError string
	previewToken uint64
	// target, reverse and threeWay are the next direct Apply proposal. Their
	// zero values deliberately preserve the traditional unstaged worktree apply.
	target   repository.PatchTarget
	reverse  bool
	threeWay bool
	history  customPatchHistoryState
}

func (a *app) customPatchActive() bool {
	return a.session != nil && isCommitSection(a.workspaceTab)
}

func customPatchEntryKey(entry customPatchEntry) string {
	return entry.commit.Hash + "\x00" + entry.file.Path
}

func customPatchPaths(file repository.CommitFile) []string {
	paths := []string{file.Path}
	if file.PreviousPath != "" && file.PreviousPath != file.Path {
		paths = append(paths, file.PreviousPath)
	}
	return paths
}

func customPatchesCollide(left, right customPatchEntry) bool {
	if left.commit.Hash == right.commit.Hash {
		return false
	}
	for _, a := range customPatchPaths(left.file) {
		for _, b := range customPatchPaths(right.file) {
			if a == b {
				return true
			}
		}
	}
	return false
}

func mergeCustomPatchIdentities(existing, added []patch.LineIdentity) []patch.LineIdentity {
	seen := make(map[patch.LineIdentity]bool, len(existing)+len(added))
	merged := make([]patch.LineIdentity, 0, len(existing)+len(added))
	for _, group := range [][]patch.LineIdentity{existing, added} {
		for _, line := range group {
			if seen[line] {
				continue
			}
			seen[line] = true
			merged = append(merged, line)
		}
	}
	return merged
}

// mergeCustomPatchEntries validates a whole batch before changing the basket.
// Historical patches to one path from different commits have different bases
// and cannot safely be concatenated, so such collections are rejected whole.
func mergeCustomPatchEntries(existing, added []customPatchEntry, nextOrder uint64) ([]customPatchEntry, uint64, error) {
	merged := make([]customPatchEntry, len(existing))
	copy(merged, existing)
	for i := range merged {
		merged[i].lines = append([]patch.LineIdentity(nil), existing[i].lines...)
	}
	indices := make(map[string]int, len(merged))
	for i := range merged {
		indices[customPatchEntryKey(merged[i])] = i
	}
	for _, candidate := range added {
		if candidate.sourcePatch == "" {
			return nil, nextOrder, fmt.Errorf("%s has no textual patch to add", candidate.file.Path)
		}
		for _, other := range merged {
			if customPatchesCollide(candidate, other) {
				return nil, nextOrder, fmt.Errorf("cannot combine changes to %s from different commits; apply or clear the existing selection first", candidate.file.Path)
			}
		}
		key := customPatchEntryKey(candidate)
		if index, ok := indices[key]; ok {
			entry := &merged[index]
			entry.whole = entry.whole || candidate.whole
			entry.lines = mergeCustomPatchIdentities(entry.lines, candidate.lines)
			if entry.whole {
				entry.lines = nil
			}
			continue
		}
		candidate.order = nextOrder
		nextOrder++
		indices[key] = len(merged)
		merged = append(merged, candidate)
	}
	return merged, nextOrder, nil
}

// patchTextForIdentities keeps exactly the selected changes in one canonical
// file patch. Covering every change promotes it to the complete file patch,
// which is required for whole-file additions and deletions.
func patchTextForIdentities(sourcePatch, path string, lines []patch.LineIdentity) (string, error) {
	if !customPatchSourceSupportsPartial(sourcePatch) {
		return "", fmt.Errorf("%s contains mode or type changes and must be sent as a whole file", path)
	}
	filePatch := patch.Parse(pairChangedLines(sourcePatch))
	indices := patch.ChangeLineIndicesForLines(filePatch, lines)
	sort.Ints(indices)
	unique := indices[:0]
	for _, index := range indices {
		if len(unique) == 0 || unique[len(unique)-1] != index {
			unique = append(unique, index)
		}
	}
	if len(unique) == 0 {
		return "", fmt.Errorf("the selection for %s contains no changed lines", path)
	}
	if len(unique) >= changeLineCount(filePatch) {
		return sourcePatch, nil
	}
	return filePatch.Transform(patch.TransformOpts{IncludedLineIndices: unique}).FormatPlain(), nil
}

// customPatchText assembles an immutable copy in insertion order. A partial
// selection that covers every change is promoted to the complete file patch,
// which is required for whole-file additions and deletions.
func customPatchText(entries []customPatchEntry) (string, error) {
	ordered := append([]customPatchEntry(nil), entries...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })
	parts := make([]string, 0, len(ordered))
	for _, entry := range ordered {
		text := entry.sourcePatch
		if !entry.whole {
			partial, err := patchTextForIdentities(entry.sourcePatch, entry.file.Path, entry.lines)
			if err != nil {
				return "", err
			}
			text = partial
		}
		text = strings.TrimSuffix(text, "\n")
		if text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("add at least one changed file, hunk, or line first")
	}
	return strings.Join(parts, "\n") + "\n", nil
}

func (a *app) addCustomPatchEntries(entries []customPatchEntry) {
	merged, next, err := mergeCustomPatchEntries(a.customPatch.entries, entries, a.customPatch.nextOrder)
	if err != nil {
		a.notifyError(err)
		return
	}
	a.customPatch.entries = merged
	a.customPatch.nextOrder = next
	a.customPatch.revision++
	a.customPatch.previewToken++
	a.notify("success", tr("Added to Custom Patch"), trf("%d files selected", len(merged)))
}

func (a *app) beginAddCustomPatchFile(commit repository.Commit, file repository.CommitFile, lines []patch.LineIdentity) {
	if a.session == nil || a.actionBusy {
		return
	}
	if len(lines) > 0 && !customPatchSupportsPartial(file) {
		a.notify("", tr("Whole file required"), tr("Additions, deletions, renames, binary files, and mode-only changes must be added as a whole file."))
		return
	}
	session := a.session
	generation := a.generation
	addToken := a.customPatch.addToken
	ctx := a.repositoryWork.Context()
	a.customPatch.pending++
	go func() {
		defer a.recoverBackground()
		text, err := requireHistorySession(session).CommitFilePatch(ctx, commit, file)
		a.update(func() {
			if generation != a.generation || addToken != a.customPatch.addToken {
				return
			}
			a.customPatch.pending--
			if err != nil {
				a.notifyError(err)
				return
			}
			if len(lines) > 0 && !customPatchSourceSupportsPartial(text) {
				a.notify("", tr("Whole file required"), tr("Additions, deletions, renames, binary files, and mode-only changes must be added as a whole file."))
				return
			}
			a.addCustomPatchEntries([]customPatchEntry{{
				commit: commit, file: file, sourcePatch: text,
				whole: len(lines) == 0, lines: append([]patch.LineIdentity(nil), lines...),
			}})
		})
	}()
}

func customPatchSupportsPartial(file repository.CommitFile) bool {
	status := strings.ToUpper(strings.TrimSpace(file.Status))
	return status == "" || status == "M" || status == "T"
}

// A diff can combine content edits with chmod or a file-type transition. Its
// textual line selection cannot exclude the extended mode headers, so only a
// whole-file entry preserves exactly what the user selected.
func customPatchSourceSupportsPartial(source string) bool {
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(line, "old mode ") || strings.HasPrefix(line, "new mode ") {
			return false
		}
	}
	return true
}

func (a *app) beginAddCustomPatchCommit(commit repository.Commit) {
	if a.session == nil || a.actionBusy {
		return
	}
	session := a.session
	generation := a.generation
	addToken := a.customPatch.addToken
	ctx := a.repositoryWork.Context()
	a.customPatch.pending++
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		entries := make([]customPatchEntry, 0, len(files))
		if err == nil {
			for _, file := range files {
				var text string
				text, err = requireHistorySession(session).CommitFilePatch(ctx, commit, file)
				if err != nil {
					break
				}
				entries = append(entries, customPatchEntry{commit: commit, file: file, sourcePatch: text, whole: true})
			}
		}
		a.update(func() {
			if generation != a.generation || addToken != a.customPatch.addToken {
				return
			}
			a.customPatch.pending--
			if err != nil {
				a.notifyError(err)
				return
			}
			if len(entries) == 0 {
				a.notify("", tr("Nothing to add"), tr("This commit has no changed files."))
				return
			}
			a.addCustomPatchEntries(entries)
		})
	}()
}

func (a *app) selectedCustomPatchFile() (repository.Commit, repository.CommitFile, bool) {
	if !a.customPatchActive() {
		return repository.Commit{}, repository.CommitFile{}, false
	}
	return a.selectedHistoricalFile()
}

func (a *app) addSelectedCustomPatchFile() {
	if commit, file, ok := a.selectedCustomPatchFile(); ok {
		a.beginAddCustomPatchFile(commit, file, nil)
	}
}

func (a *app) addSelectedCustomPatchCommit() {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.beginAddCustomPatchCommit(commit)
	}
}

func (a *app) customPatchLineSelectionAvailable() bool {
	return a.customPatchActive() && a.commitDiffState != nil && a.commitDiffState.OnLineSelection != nil && a.commitDiffPatch != ""
}

func (a *app) currentCustomPatchSelections() []editor.DiffLineRange {
	if a.lineSelectMode && len(a.lineSelectRanges) > 0 {
		return append([]editor.DiffLineRange(nil), a.lineSelectRanges...)
	}
	if a.commitDiffState == nil {
		return nil
	}
	selection, ok := a.commitDiffState.SelectedLines()
	if !ok || selection.End < selection.Start {
		return nil
	}
	return []editor.DiffLineRange{selection}
}

func (a *app) addCustomPatchSelectedLines() {
	commit, file, ok := a.selectedCustomPatchFile()
	if !ok || !a.customPatchLineSelectionAvailable() {
		return
	}
	parsed, err := editor.ParsePatch(viewerPatch(a.commitDiffPatch, a.commitDiffWhole))
	if err != nil || len(parsed) != 1 {
		if err == nil {
			err = fmt.Errorf("the diff covers %d files, not one", len(parsed))
		}
		a.notify("", tr("Could not read the selected lines"), safeError(err))
		return
	}
	lines := selectedLineIdentities(parsed[0], a.currentCustomPatchSelections()...)
	if len(lines) == 0 {
		a.notify("", tr("Nothing to add"), tr("Select changed lines, not unchanged ones."))
		return
	}
	a.beginAddCustomPatchFile(commit, file, lines)
}

// customPatchHunkIdentities names every change in one original @@ hunk.
// customPatchHunkRunIdentities uses the same traversal for the editor's
// CurrentHunk target: its contiguous change runs may subdivide one @@ block.
// Keeping both on this single walker avoids a second screen-line algorithm.
func customPatchHunkIdentities(file editor.FilePatch, wantedHunk int) []patch.LineIdentity {
	return customPatchIdentities(file, wantedHunk, -1)
}

func customPatchHunkRunIdentities(file editor.FilePatch, wantedRun int) []patch.LineIdentity {
	return customPatchIdentities(file, -1, wantedRun)
}

func customPatchIdentities(file editor.FilePatch, wantedHunk, wantedRun int) []patch.LineIdentity {
	if wantedHunk < -1 || wantedHunk >= len(file.Hunks) || wantedRun < -1 || wantedHunk >= 0 && wantedRun >= 0 {
		return nil
	}
	var lines []patch.LineIdentity
	run := -1
	inRun := false
	for hunkIndex, hunk := range file.Hunks {
		oldLine, newLine := hunk.OldStart, hunk.NewStart
		inRun = false
		for _, text := range hunk.Lines {
			if text == "" || text[0] == '\\' {
				continue
			}
			switch text[0] {
			case ' ':
				inRun = false
				oldLine++
				newLine++
			case '-', '+':
				if !inRun {
					run++
					inRun = true
				}
				selected := wantedHunk == hunkIndex || wantedRun == run
				if selected && text[0] == '-' {
					lines = append(lines, patch.LineIdentity{LineNumber: oldLine, IsDeletion: true})
				}
				if selected && text[0] == '+' {
					lines = append(lines, patch.LineIdentity{LineNumber: newLine})
				}
				if text[0] == '-' {
					oldLine++
				} else {
					newLine++
				}
			}
		}
	}
	return lines
}

func (a *app) addCustomPatchCurrentHunk() {
	commit, file, ok := a.selectedCustomPatchFile()
	if !ok || a.commitDiffState == nil || a.commitDiffPatch == "" {
		return
	}
	if a.diffWholeFile {
		// The whole file is one hunk to Git: it would add every change.
		a.notify("warning", tr("Hunk action unavailable"), tr("Turn off Show whole file to add a hunk to the patch."))
		return
	}
	hunk, _ := a.commitDiffState.CurrentHunk()
	parsed, err := editor.ParsePatch(a.commitDiffPatch)
	if err != nil || len(parsed) != 1 {
		if err == nil {
			err = fmt.Errorf("the diff covers %d files, not one", len(parsed))
		}
		a.notifyError(fmt.Errorf("read the current hunk: %w", err))
		return
	}
	lines := customPatchHunkIdentities(parsed[0], hunk)
	if len(lines) == 0 {
		a.notify("", tr("Nothing to add"), tr("Move the caret into a diff hunk first."))
		return
	}
	a.beginAddCustomPatchFile(commit, file, lines)
}

func (a *app) openCustomPatchBuilder() {
	if !a.customPatchActive() || a.actionBusy || a.customPatch.pending > 0 {
		return
	}
	if len(a.customPatch.entries) == 0 {
		a.notify("", tr("Custom Patch is empty"), tr("Add files, hunks, or changed lines from a commit first."))
		return
	}
	a.customPatch.open = true
}

func (a *app) closeCustomPatchBuilder() {
	if a.actionBusy {
		return
	}
	a.customPatch.open = false
	a.customPatch.history.open = false
	a.customPatch.previewOpen = false
	a.customPatch.previewLoad = false
	a.customPatch.preview = nil
	a.customPatch.previewError = ""
	a.customPatch.previewToken++
}

func (a *app) backToCustomPatchBuilder() {
	a.customPatch.previewOpen = false
	a.customPatch.previewLoad = false
	a.customPatch.preview = nil
	a.customPatch.previewError = ""
	a.customPatch.previewToken++
}

func (a *app) clearCustomPatch() {
	if a.actionBusy {
		return
	}
	a.customPatch.addToken++
	a.customPatch.pending = 0
	a.customPatch.entries = nil
	a.customPatch.revision++
	a.closeCustomPatchBuilder()
}

func (a *app) removeCustomPatchEntry(index int) {
	if a.actionBusy || index < 0 || index >= len(a.customPatch.entries) {
		return
	}
	a.customPatch.entries = append(a.customPatch.entries[:index], a.customPatch.entries[index+1:]...)
	a.customPatch.revision++
	if len(a.customPatch.entries) == 0 {
		a.closeCustomPatchBuilder()
	}
}

func (a *app) resetCustomPatch() {
	a.customPatch.addToken++
	a.customPatch.open = false
	a.customPatch.entries = nil
	a.customPatch.nextOrder = 0
	a.customPatch.revision++
	a.customPatch.pending = 0
	a.customPatch.previewOpen = false
	a.customPatch.previewLoad = false
	a.customPatch.preview = nil
	a.customPatch.previewError = ""
	a.customPatch.previewToken++
	a.customPatch.history = customPatchHistoryState{}
}

func (a *app) beginCustomPatchPreview() {
	if a.session == nil || a.actionBusy || a.customPatch.pending > 0 || len(a.customPatch.entries) == 0 {
		return
	}
	request := repository.PatchRequest{
		Target: a.customPatch.target, Reverse: a.customPatch.reverse, ThreeWay: a.customPatch.threeWay,
	}
	text, err := customPatchText(a.customPatch.entries)
	if err != nil {
		a.customPatch.previewToken++
		a.customPatch.previewOpen = true
		a.customPatch.previewLoad = false
		a.customPatch.preview = nil
		a.customPatch.previewError = safeError(err)
		return
	}
	request.Text = text
	session := a.session
	generation := a.generation
	a.customPatch.previewToken++
	token := a.customPatch.previewToken
	a.customPatch.previewOpen = true
	a.customPatch.previewLoad = true
	a.customPatch.preview = nil
	a.customPatch.previewError = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		preview, err := requireChangesSession(session).PreviewPatchRequest(ctx, request)
		a.update(func() {
			if generation != a.generation || token != a.customPatch.previewToken || !a.customPatch.previewOpen {
				return
			}
			a.customPatch.previewLoad = false
			if err != nil {
				a.customPatch.previewError = safeError(err)
				return
			}
			a.customPatch.preview = &preview
		})
	}()
}

func patchTargetLabel(target repository.PatchTarget) string {
	switch target {
	case repository.PatchIndex:
		return tr("Index only")
	case repository.PatchBoth:
		return tr("Index and working tree")
	default:
		return tr("Working tree only")
	}
}

func customPatchApplyMessage(preview repository.PatchPreview) string {
	action := tr("Applied custom patch")
	if preview.Reverse {
		action = tr("Applied custom patch in reverse")
	}
	return action + " · " + patchTargetLabel(preview.Target)
}

func (a *app) beginCustomPatchApply() {
	if a.actionBusy || a.session == nil || a.customPatch.preview == nil || !a.customPatch.preview.Clean {
		return
	}
	preview := *a.customPatch.preview
	a.beginRepositoryActionMessage(customPatchApplyMessage(preview), "",
		func(ctx context.Context, session repository.Session) error {
			return requireChangesSession(session).ApplyPatch(ctx, preview)
		}, a.clearCustomPatch)
}

func (a *app) exportCustomPatch() {
	if a.customPatch.preview == nil || a.customPatch.previewLoad {
		return
	}
	preview := *a.customPatch.preview
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export Custom Patch"),
		DefaultPath: a.patchDialogDefaultPath("custom.patch"),
		ButtonLabel: tr("Export"),
		Filters:     []mygo.FileFilter{{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}}},
	}
	go func() {
		defer a.recoverBackground()
		data, err := preview.Bytes()
		if err != nil {
			a.update(func() { a.notify("error", tr("Could not save the diff"), safeError(err)) })
			return
		}
		a.writePatchBytes(opts, data)
	}()
}

func (a *app) customPatchBar() {
	ui.Show(live(func() bool { return len(a.customPatch.entries) > 0 && a.customPatchActive() }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(7, 9),
			s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.3)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Icon(selectLinesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(live(func() string { return a.customPatchTitle() })).Style(s.Grow(1))
			ui.Show(live(func() bool { return a.customPatch.pending > 0 }), func() {
				ui.Spinner().Label(tr("Adding to Custom Patch"))
			})
			navButton(tr("Review")).Tooltip(tr("Review Custom Patch (B)")).
				Disabled(liveBool(func() bool { return a.customPatch.pending > 0 })).
				OnClick(handler(a.openCustomPatchBuilder))
			navButton(tr("Clear")).Tooltip(tr("Clear every Custom Patch selection without changing the repository")).
				OnClick(handler(a.clearCustomPatch))
		})
	})
}

func (a *app) customPatchSelectionControls() {
	ui.Show(live(a.customPatchLineSelectionAvailable), func() {
		type controls struct{ selecting, chosen bool }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
			ui.DynamicOn(live(func() controls {
				return controls{a.lineSelectMode, len(a.currentCustomPatchSelections()) > 0}
			}), func(now controls) {
				if now.selecting {
					ui.Icon(selectLinesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Selecting Custom Patch lines")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
				} else {
					iconButton("Select lines for Custom Patch", "Click line numbers to choose changed lines for Custom Patch",
						selectLinesIcon, nil, a.startLineSelection)
				}
				if now.chosen {
					navPrimaryButton(tr("Add")).Label(tr("Add selected lines")).Tooltip(tr("Add the selected changed lines to Custom Patch (Space)")).
						OnClick(handler(a.addCustomPatchSelectedLines))
				} else if now.selecting {
					ui.Text(tr("Click changed line numbers to select them")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.Grow(1))
				}
				navButton(tr("Add hunk")).Tooltip(tr("Add the current diff hunk to Custom Patch (A)")).
					OnClick(handler(a.addCustomPatchCurrentHunk))
				if now.selecting {
					navButton(tr("Cancel")).OnClick(handler(a.stopLineSelection))
				}
			})
		})
	})
}

func (a *app) customPatchModal() {
	dismiss := func() {
		if a.customPatch.previewOpen {
			a.backToCustomPatchBuilder()
		} else {
			a.closeCustomPatchBuilder()
		}
	}
	shown := func() bool { return a.confirm == nil && a.customPatch.open && !a.customPatch.history.open }
	a.actionDialog(shown, 900, "Custom Patch Builder", dismiss, func(panel, back ui.Element) {
		panel.Style(s.Height(690))
		back.OverlayShortcut(0, ui.KeyF1, handler(func() {
			if !a.settings.DisableShortcuts {
				a.openKeybindings()
			}
		}))
		window := ui.Current()
		back.OverlayShortcut(ui.Shift, ui.KeySlash, handler(func() {
			if !a.settings.DisableShortcuts && !window.FocusTakesText() {
				a.openCurrentKeybindings()
			}
		}))
		a.dialogHeader(selectLinesIcon, tr("Custom Patch Builder"), func() string {
			return tr("Collect changes from commits, then apply or export one patch.")
		}, "Close Custom Patch Builder", a.closeCustomPatchBuilder)
		ui.Divider()
		preview := live(func() bool { return a.customPatch.previewOpen })
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Show(preview, a.customPatchPreviewBody, a.customPatchEntriesBody)
		})
		ui.Divider()
		ui.Show(preview, a.customPatchPreviewFooter, a.customPatchEntriesFooter)
	})
}

func (a *app) customPatchEntriesBody() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		mutedNote(tr("Selections keep their original commit patches. The same path cannot be collected from different commits."))
		entry := func(key string) (int, customPatchEntry, bool) {
			for i, e := range a.customPatch.entries {
				if customPatchEntryKey(e) == key {
					return i, e, true
				}
			}
			return -1, customPatchEntry{}, false
		}
		ui.For(live(func() []string {
			keys := make([]string, len(a.customPatch.entries))
			for i, e := range a.customPatch.entries {
				keys[i] = customPatchEntryKey(e)
			}
			return keys
		}), func(key string) string { return key }, func(key string) {
			_, shown, _ := entry(key)
			detail := shown.commit.ShortHash + " " + shown.commit.Subject
			if shown.file.PreviousPath != "" && shown.file.PreviousPath != shown.file.Path {
				detail = shown.file.PreviousPath + " → " + shown.file.Path + " · " + detail
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(9), s.Background(s.Palette.Surface),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(shown.file.Path).Style(s.FontWeight(s.Bold)).Tooltip(shown.file.Path)
					ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(detail)
				})
				pillBadge(live(func() string {
					if _, e, ok := entry(key); ok && !e.whole {
						return tr("Partial")
					}
					return tr("Whole file")
				}))
				iconButton("Remove from Custom Patch", "Remove this file selection", trashIcon,
					func() bool { return a.actionBusy }, func() {
						if index, _, ok := entry(key); ok {
							a.removeCustomPatchEntry(index)
						}
					})
			})
		})
	})
}

func (a *app) customPatchEntriesFooter() {
	busy := func() bool { return a.actionBusy }
	empty := func() bool { return a.actionBusy || len(a.customPatch.entries) == 0 }
	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		// Direct application and history rewriting are deliberately separate
		// groups: target/reverse/three-way never alter a history request.
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
			ui.Text(tr("Direct Apply")).Style(s.FontWeight(s.Bold))
			navButtonBase().Style(s.Padding(5, 10)).
				Tooltip(tr("Choose the working tree, index, or both for the next checked Apply")).
				Disabled(liveBool(busy)).OnClick(handler(func() {
				a.customPatch.target = (a.customPatch.target + 1) % 3
				if a.customPatch.target != repository.PatchBoth {
					a.customPatch.threeWay = false
				}
			})).Children(func() {
				ui.Text(live(func() string { return tr("Target") + ": " + patchTargetLabel(a.customPatch.target) }))
			})
			navButtonBase().Style(s.Padding(5, 10)).Tooltip(tr("Apply the approved patch forward or in reverse")).
				Disabled(liveBool(busy)).OnClick(handler(func() { a.customPatch.reverse = !a.customPatch.reverse })).
				Children(func() {
					ui.Text(live(func() string {
						if a.customPatch.reverse {
							return tr("Direction") + ": " + tr("Reverse")
						}
						return tr("Direction") + ": " + tr("Forward")
					}))
				})
			recordedInput(ui.Checkbox(bind(&a.customPatch.threeWay), tr("Three-way"))).
				Tooltip(tr("Use Git's three-way merge; requires index and working tree")).
				Disabled(liveBool(func() bool { return a.actionBusy || a.customPatch.target != repository.PatchBoth }))
			ui.Text(tr("The next Preview binds these exact options; changing them requires a new Preview.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(2))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(tr("History commits")).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Text(tr("Single-source changes only; preview the patch and destination before rewriting.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(2))
			button := navButton(tr("History actions"))
			button.PopoverMenuButton(safeEvent(a.customPatchHistoryMenu))
			keepStopArrows(button)
			button.Disabled(liveBool(empty))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			navButton(tr("Clear Builder")).Disabled(liveBool(busy)).OnClick(handler(a.clearCustomPatch))
			navButton(tr("Send to worktree")).Disabled(liveBool(func() bool {
				return empty() || len(courierDestinations(a.snapshot)) == 0
			})).OnClick(handler(a.beginCustomPatchCourier))
			navPrimaryButton(tr("Preview")).Label(tr("Preview Custom Patch")).Disabled(liveBool(empty)).OnClick(handler(a.beginCustomPatchPreview))
		})
	})
}

func (a *app) customPatchPreviewBody() {
	ui.DynamicOn(live(func() int {
		switch {
		case a.customPatch.previewLoad:
			return 1
		case a.customPatch.previewError != "":
			return 2
		case a.customPatch.preview != nil:
			return 3
		}
		return 0
	}), func(state int) {
		switch state {
		case 1:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
				ui.Spinner().Label(tr("Checking Custom Patch"))
				ui.Text(tr("Checking Custom Patch without changing the repository…")).Style(s.FontWeight(s.Bold))
			})
		case 2:
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text(tr("Could not preview Custom Patch")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				ui.Text(a.customPatch.previewError).Selectable()
			})
		case 3:
			a.customPatchPreviewResult(*a.customPatch.preview)
		}
	})
}

func (a *app) customPatchPreviewResult(preview repository.PatchPreview) {
	statusColor, status := s.Palette.Success, tr("Custom Patch applies cleanly")
	if !preview.Clean {
		statusColor, status = s.Palette.Danger, tr("Custom Patch cannot be applied")
	}
	direction := tr("Forward")
	if preview.Reverse {
		direction = tr("Reverse")
	}
	options := tr("Target") + ": " + patchTargetLabel(preview.Target) + " · " + tr("Direction") + ": " + direction
	if preview.ThreeWay {
		options += " · " + tr("Three-way")
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(statusColor.Alpha(0.1)), s.BorderWidth(1),
			s.BorderColor(statusColor.Alpha(0.45)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Text(status).Style(s.FontWeight(s.Bold), s.TextColor(statusColor))
			ui.Text(options).Style(s.FontWeight(s.Bold))
			mutedNote(trf("%d files · +%d · −%d", len(preview.Files), preview.Additions, preview.Deletions))
		})
		if preview.Diagnostic != "" {
			ui.Text(preview.Diagnostic).Selectable().Style(s.TextColor(s.Palette.Danger))
		}
		ui.Text(tr("Patch text")).Style(s.FontWeight(s.Bold))
		ui.Text(preview.Text).Selectable().Style(smallText(1))
		if preview.TextTruncated {
			ui.Text(tr("Patch text is truncated here; Apply and Export still use the complete patch.")).
				Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (a *app) customPatchPreviewFooter() {
	waiting := func() bool { return a.actionBusy || a.customPatch.previewLoad || a.customPatch.preview == nil }
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Back to Builder")).Disabled(liveBool(func() bool { return a.actionBusy })).
			OnClick(handler(a.backToCustomPatchBuilder))
		navButton(tr("Send to worktree")).Disabled(liveBool(func() bool {
			return waiting() || len(courierDestinations(a.snapshot)) == 0
		})).OnClick(handler(a.beginCustomPatchPreviewCourier))
		navButton(tr("Export .patch")).Disabled(liveBool(waiting)).OnClick(handler(a.exportCustomPatch))
		ui.Show(live(func() bool { return a.customPatch.preview != nil && a.customPatch.preview.Clean }), func() {
			navPrimaryButton(tr("Apply")).Label(tr("Apply Custom Patch")).Disabled(liveBool(waiting)).OnClick(handler(a.beginCustomPatchApply))
		})
	})
}

func (a *app) customPatchTitle() string {
	if count := len(a.customPatch.entries); count != 1 {
		return trf("Custom Patch · %d files", count)
	}
	return tr("Custom Patch · 1 file")
}
