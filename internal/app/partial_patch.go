package app

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"github.com/jesseduffield/lazygit/pkg/commands/patch"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// diffSupportsLineStaging reports whether the pane may offer to stage or
// unstage a selection of this diff. A staged, unstaged or untracked diff of a
// file is a patch the index can take lines out of; a merge conflict has a
// combined diff neither side of which a partial patch can address.
func diffSupportsLineStaging(file repository.File, kind string) bool {
	if file.HasMergeConflicts {
		return false
	}
	switch kind {
	case "Unstaged", "Untracked":
		return true
	case "Working copy":
		// jj's working copy. A conflicted file is resolved whole, and a patch
		// of a renamed one cannot be applied to the parent's side.
		return !file.JJConflict && file.PreviousPath == ""
	case "Staged":
		// A file deleted in the index has no entry there to take lines back
		// into, so a partial unstage can only fail; undoing a deletion is
		// whole-file work.
		return !file.Deleted
	}
	return false
}

// partialPatch builds the diff holding only the lines the user selected,
// so the index can take just those. reverse builds it for taking the lines
// back out of the index; it is how the staged side is addressed.
//
// The second result says the selection covers every change of the file, in
// which case the file is staged or unstaged as a whole instead: the diff of a
// file that is wholly added or deleted describes the file itself, and applying
// it line by line would leave an empty file in the index rather than an entry
// missing or an entry added.
//
// The selection numbers the lines of the pane's side as the viewer lays them
// out, which is the patch's hunk lines without the hunks' headers and without
// the contexts the pane folds away. A line is named to the patch by the line
// it has in the file — an addition by its line in the new file, a deletion by
// its line in the old one — which tells the two halves of a changed line
// apart. Context lines are not changes, so selecting them alone builds
// nothing.
func partialPatch(patchText string, file repository.File, selection editor.DiffLineRange, reverse bool) (string, bool, error) {
	return partialPatchSelections(patchText, file, []editor.DiffLineRange{selection}, reverse)
}

// partialPatchSelections builds one patch from independent viewer ranges. The
// ranges may cross hunks; unchanged lines between them are never included.
func partialPatchSelections(patchText string, file repository.File, selections []editor.DiffLineRange, reverse bool) (string, bool, error) {
	return partialPatchFromView(patchText, patchText, file, selections, reverse)
}

// viewerPatch is the patch whose lines are counted as the viewer counts them:
// the whole-file reading when the viewer has one, else the patch itself.
func viewerPatch(patchText, whole string) string {
	if whole != "" {
		return whole
	}
	return patchText
}

// partialPatchFromView builds the patch from patchText for ranges picked in a
// viewer showing view's lines.
func partialPatchFromView(patchText, view string, file repository.File, selections []editor.DiffLineRange, reverse bool) (string, bool, error) {
	parsed, err := editor.ParsePatch(view)
	if err != nil {
		return "", false, fmt.Errorf("read the file diff: %w", err)
	}
	if len(parsed) != 1 {
		return "", false, fmt.Errorf("the file diff covers %d files, not one", len(parsed))
	}
	lines := selectedLineIdentities(parsed[0], selections...)
	return partialPatchForIdentities(patchText, file, lines, reverse)
}

// partialPatchForIdentities is the shared second half of selected-line and
// current-hunk construction. Both callers use the existing identity mapping;
// this function alone decides which canonical change indices belong in the
// apply-ready patch.
func partialPatchForIdentities(patchText string, file repository.File, lines []patch.LineIdentity, reverse bool) (string, bool, error) {
	if len(lines) == 0 {
		return "", false, nil
	}
	filePatch := patch.Parse(pairChangedLines(patchText))
	indices := patch.ChangeLineIndicesForLines(filePatch, lines)
	sort.Ints(indices)
	unique := indices[:0]
	for _, index := range indices {
		if len(unique) == 0 || unique[len(unique)-1] != index {
			unique = append(unique, index)
		}
	}
	if len(unique) == 0 {
		return "", false, nil
	}
	if len(unique) >= changeLineCount(filePatch) {
		return "", true, nil
	}
	if splitsFinalNewlineChange(filePatch, unique, reverse) {
		return "", false, errors.New(tr("This change touches the end of a file that has no final newline, so only part of it cannot be moved safely. Select the whole change, or the whole file."))
	}
	text := filePatch.Transform(patch.TransformOpts{
		Reverse:             reverse,
		IncludedLineIndices: unique,
		FileNameOverride:    file.Path,
	}).FormatPlain()
	return quotePatchNames(text, file.Path), false, nil
}

// quotePatchNames quotes a name with a tab or a line break in the patch's
// header as Git does: git apply reads a bare name only up to it.
func quotePatchNames(text, path string) string {
	if !strings.ContainsAny(path, "\t\n\r") {
		return text
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`, "\r", `\r`).Replace(path)
	return strings.Replace(text, "--- a/"+path+"\n+++ b/"+path+"\n",
		`--- "a/`+escaped+"\"\n+++ \"b/"+escaped+"\"\n", 1)
}

// splitsFinalNewlineChange reports a selection that Git's partial patches
// cannot carry out next to a "\\ No newline at end of file" marker, where
// they write patches that git rejects or applies wrongly, gluing the last line
// to the next one. A block of changes touching a marker must be taken whole.
// Left alone it is fine when staging; when taking changes back (reverse) it
// is only fine if no change in its hunk is taken either. A marker on an added
// line alone only matters when taking changes back.
func splitsFinalNewlineChange(filePatch *patch.Patch, selected []int, reverse bool) bool {
	chosen := map[int]bool{}
	for _, index := range selected {
		chosen[index] = true
	}
	lines := filePatch.Lines()
	hunkOf := make([]int, len(lines))
	hunk := -1
	hunkTouched := map[int]bool{}
	for index, line := range lines {
		if line.Kind == patch.HUNK_HEADER {
			hunk = index
		}
		hunkOf[index] = hunk
		if chosen[index] {
			hunkTouched[hunk] = true
		}
	}
	for start := 0; start < len(lines); {
		if !lines[start].IsAddition() && !lines[start].IsDeletion() {
			start++
			continue
		}
		end, marker, oldMarker, deletions, taken, total := start, false, false, 0, 0, 0
		for end < len(lines) {
			line := lines[end]
			if line.IsAddition() || line.IsDeletion() {
				total++
				if line.IsDeletion() {
					deletions++
				}
				if chosen[end] {
					taken++
				}
			} else if strings.HasPrefix(line.Content, "\\") {
				marker = true
				// The newline missing from a deleted line is the old file's.
				oldMarker = oldMarker || (end > 0 && lines[end-1].IsDeletion())
			} else {
				break
			}
			end++
		}
		if !marker {
			start = end
			continue
		}
		split := taken > 0 && taken < total
		// A block of additions alone is safe even when its last line has no
		// newline: the lines left out are simply not added. With deletions in
		// the block, the kept old lines end up after or before the new last
		// line and one of them loses or gains a newline.
		risky := oldMarker || deletions > 0
		if (split && risky) || (reverse && risky && taken == 0 && hunkTouched[hunkOf[start]]) {
			return true
		}
		start = end
	}
	return false
}

// changeLineCount is how many of a patch's lines change the file, rather than
// being context or header.
func changeLineCount(filePatch *patch.Patch) int {
	count := 0
	for _, line := range filePatch.Lines() {
		if line.IsAddition() || line.IsDeletion() {
			count++
		}
	}
	return count
}

// selectedLineIdentities names the change lines a selection covers, by where
// they sit in the file. The pane shows the patch's hunk lines in order, on
// each side only those the side has, so walking the hunks the same way maps a
// selected line back to the line of the file it is.
//
// A selected addition brings the deleted line it replaces with it: the pane
// draws a changed line as the old line deleted and the new one added, and
// staging only the addition would leave the old line beside it. The other
// deletions of the block belong to other lines, so they stay. Selecting only
// deletions stages those alone, which is how lines are taken away.
func selectedLineIdentities(filePatch editor.FilePatch, selections ...editor.DiffLineRange) []patch.LineIdentity {
	// changeLine is one line of a run of changes: where the patch names it,
	// and where the pane shows it on its side.
	type changeLine struct {
		identity patch.LineIdentity
		partial  int
		side     editor.DiffSide
	}
	isSelected := func(change changeLine) bool {
		return slices.ContainsFunc(selections, func(selection editor.DiffLineRange) bool {
			return change.side == selection.Side && change.partial >= selection.Start && change.partial <= selection.End
		})
	}
	var lines []patch.LineIdentity
	oldPartial, newPartial := 0, 0 // each side's line in the pane, from 0
	for _, hunk := range filePatch.Hunks {
		oldLine, newLine := hunk.OldStart, hunk.NewStart
		i := 0
		for i < len(hunk.Lines) {
			line := hunk.Lines[i]
			if line == "" || line[0] == '\\' {
				i++
				continue
			}
			if line[0] == ' ' {
				oldPartial++
				newPartial++
				oldLine++
				newLine++
				i++
				continue
			}
			// A run of changes, which git writes as its deletions then its
			// additions.
			var deleted, added []changeLine
			var deletedText, addedText []string
			for i < len(hunk.Lines) {
				l := hunk.Lines[i]
				if l == "" || l[0] == '\\' {
					i++
					continue
				}
				if l[0] != '-' && l[0] != '+' {
					break
				}
				if l[0] == '-' {
					deletedText = append(deletedText, l[1:])
					deleted = append(deleted, changeLine{
						identity: patch.LineIdentity{LineNumber: oldLine, IsDeletion: true},
						partial:  oldPartial,
						side:     editor.DiffOld,
					})
					oldPartial++
					oldLine++
				} else {
					addedText = append(addedText, l[1:])
					added = append(added, changeLine{
						identity: patch.LineIdentity{LineNumber: newLine},
						partial:  newPartial,
						side:     editor.DiffNew,
					})
					newPartial++
					newLine++
				}
				i++
			}
			replaced := make(map[int]bool)
			for old, new := range pairedLines(deletedText, addedText) {
				if new >= 0 && isSelected(added[new]) {
					replaced[old] = true
				}
			}
			for old, change := range deleted {
				if replaced[old] || isSelected(change) {
					lines = append(lines, change.identity)
				}
			}
			for _, change := range added {
				if isSelected(change) {
					lines = append(lines, change.identity)
				}
			}
		}
	}
	return lines
}
