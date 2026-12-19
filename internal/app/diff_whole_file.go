package app

import (
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/jesseduffield/lazygit/pkg/commands/patch"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	// wholeFileContextLines is more unchanged lines than any file shown here
	// has, so Git prints all of it.
	wholeFileContextLines = 1_000_000
	// wholeFileMaxPatch bounds the whole-file reading: a larger one falls back
	// to the usual lines around each change.
	wholeFileMaxPatch = 4 << 20
)

// readWholeDiff reads a file's diff with options, with the whole file around the
// changes when asked and small enough. used is what the diff was read with, and
// tooLarge says the whole file was asked for and not given.
func readWholeDiff(options repository.DiffOptions, whole bool,
	read func(repository.DiffOptions) (repository.Diff, error)) (diff repository.Diff, used repository.DiffOptions, tooLarge bool, err error) {
	if whole {
		used = options
		used.ContextLines = wholeFileContextLines
		diff, err = read(used)
		if err != nil || len(diff.Patch) <= wholeFileMaxPatch {
			return diff, used, false, err
		}
		tooLarge = true
	}
	diff, err = read(options)
	if err == nil && !tooLarge {
		diff.Whole = expandableDiff(diff, options, read)
	}
	return diff, options, tooLarge, err
}

// expandableDiff reads diff again with the whole file around its changes, so
// that the viewer can expand the unchanged lines between them. It returns ""
// when the two readings do not describe the same changes, as when whitespace is
// ignored or the file changed between them, and when the file is too large: the
// pane then shows the patch alone.
func expandableDiff(diff repository.Diff, options repository.DiffOptions,
	read func(repository.DiffOptions) (repository.Diff, error)) string {
	usual, ok := singleFilePatch(diff.Patch)
	if !ok || diff.Kind == "Untracked" {
		return ""
	}
	options.ContextLines = wholeFileContextLines
	whole, err := read(options)
	if err != nil || len(whole.Patch) > wholeFileMaxPatch {
		return ""
	}
	full, ok := singleFilePatch(whole.Patch)
	if !ok || !slices.Equal(allLineIdentities(usual), allLineIdentities(full)) {
		return ""
	}
	oldText, newText := patchTexts(full)
	if applied, err := usual.Apply(oldText); err != nil || applied != newText {
		return ""
	}
	return whole.Patch
}

func singleFilePatch(text string) (editor.FilePatch, bool) {
	parsed, err := editor.ParsePatch(text)
	if err != nil || len(parsed) != 1 || parsed[0].Binary || len(parsed[0].Hunks) == 0 {
		return editor.FilePatch{}, false
	}
	return parsed[0], true
}

func allLineIdentities(file editor.FilePatch) []patch.LineIdentity {
	return selectedLineIdentities(file,
		editor.DiffLineRange{Side: editor.DiffOld, End: math.MaxInt},
		editor.DiffLineRange{Side: editor.DiffNew, End: math.MaxInt})
}

// patchTexts returns the old and new file of a patch that holds all their lines.
func patchTexts(file editor.FilePatch) (oldText, newText string) {
	var before, after strings.Builder
	for _, hunk := range file.Hunks {
		previous := byte(0)
		for _, line := range hunk.Lines {
			if line == "" {
				continue
			}
			if line[0] == '\\' {
				// The line above ends its file without a newline.
				if previous != '+' {
					trimLastNewline(&before)
				}
				if previous != '-' {
					trimLastNewline(&after)
				}
				continue
			}
			previous = line[0]
			if line[0] != '+' {
				before.WriteString(line[1:] + "\n")
			}
			if line[0] != '-' {
				after.WriteString(line[1:] + "\n")
			}
		}
	}
	return before.String(), after.String()
}

func trimLastNewline(b *strings.Builder) {
	text := strings.TrimSuffix(b.String(), "\n")
	b.Reset()
	b.WriteString(text)
}

// showWholeFileResult finishes a read on the UI thread: it says when the file
// was too large, and brings the first change of a whole file into view.
func (a *app) showWholeFileResult(state *editor.DiffState, used repository.DiffOptions, tooLarge bool) {
	if tooLarge {
		a.diffWholeFile = false
		a.notify("warning", tr("Too large to show whole"), tr("The usual lines around each change are shown instead."))
	}
	if used.ContextLines == wholeFileContextLines && state != nil && len(state.Hunks()) > 0 {
		state.GoToHunk(0)
	}
}

// wholeFileAvailable says the diff on screen can be read whole. A file in
// conflict has its own pane, which already shows all of it, and an agent's
// review reads with options of its own.
func (a *app) wholeFileAvailable() bool {
	if a.agents.review.open {
		return false
	}
	if a.workspaceTab != sectionChanges || a.fileHistoryOpen {
		return true
	}
	change, ok := a.selectedChange()
	return ok && !change.file.HasMergeConflicts
}

const wholeFileTooltip = "Show the whole file with its changes. Picking changes by hunk or line is off while it shows."

// toggleWholeFile switches every diff between the changes alone and the whole
// file. The Changes diff stays at the change being read. The saved context
// lines are left as they are.
func (a *app) toggleWholeFile() {
	hunk := 0
	if a.diffState != nil {
		current, _ := a.diffState.CurrentHunk()
		hunk = max(current, 0)
	}
	// The diff read again comes back to the lines being read.
	if a.workspaceTab == sectionPullRequests {
		a.diffPlace = readingPlace(a.changeRequests.diffState)
	} else if shown, ok := a.activeDiff(); ok {
		a.diffPlace = readingPlace(shown.state)
	}
	if a.diffPlace != nil {
		a.diffPlace.file = a.diffFileShown()
	}
	a.diffWholeFile = !a.diffWholeFile
	a.stopLineSelection()
	a.hunkMode = false
	a.reloadOrdinaryDiffs()
	// Compare's file diff alone is read again: the comparison and the file
	// chosen in it stay.
	if a.compare.diffKey != "" {
		a.compare.diffKey = ""
		a.requestCompareFileDiff()
	}
	a.diffResumeHunk = &hunk
}

func (a *app) wholeFileButton() {
	ui.Show(live(a.wholeFileAvailable), func() {
		button := toggleIconButton("Show whole file", func() string { return wholeFileTooltip },
			func() bool { return a.diffWholeFile }, a.toggleWholeFile)
		button.Children(func() {
			ui.Icon(wholeFileIcon).Style(s.FontSize(14))
		})
	})
}

// wholeFileMenuItem is the toolbar's toggle in a file's menu. Opening the menu
// has chosen the file, so the whole file shown is the one asked about.
func (a *app) wholeFileMenuItem(m *ui.Menu) {
	if a.agents.review.open {
		return
	}
	m.Item(tr("Show whole file")).Checked(a.diffWholeFile).OnClick(handler(a.toggleWholeFile))
}
