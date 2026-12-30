package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type editorComparison struct {
	title                        string
	state                        *editor.DiffState
	restore, stage, older, newer func()
}

func (a *app) editorComparisonView(c *editorComparison) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(6)).Children(func() {
		ui.Text(c.title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Tooltip(c.title)
		for _, dir := range []int{-1, 1} {
			label := "↑"
			if dir > 0 {
				label = "↓"
			}
			ui.Button(label).OnClick(handler(func() { navigateDiffHunk(c.state, dir) }))
		}
		if c.newer != nil {
			ui.Button(tr("Newer")).OnClick(handler(c.newer))
		}
		if c.older != nil {
			ui.Button(tr("Older")).OnClick(handler(c.older))
		}
		if c.restore != nil {
			ui.Button(tr("Restore to editor")).OnClick(handler(c.restore))
		}
		if c.stage != nil {
			ui.Button(tr("Stage selected hunk")).OnClick(handler(c.stage))
		}
		ui.Button(tr("Close")).OnClick(handler(func() { a.code.comparison = nil }))
	})
	a.followPanelTheme(&c.state.Theme, c.state.Refresh)
	editor.DiffView(c.state).Style(s.Grow(1), s.MinHeight(0))
}

func (a *app) compareEditorText(title, old, current string) {
	a.code.comparison = &editorComparison{title: title, state: &editor.DiffState{Old: editor.NewBuffer(old), New: editor.NewBuffer(current), Layout: editor.DiffSplit, Inline: editor.DiffInlineWordAlt}}
}

func aiSnippet(path, text string, first, last int) string {
	longest, run := 2, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return "### " + lineReference(path, first, last) + "\n\n" + fence + strings.TrimPrefix(filepath.Ext(path), ".") + "\n" + text + fence
}

func (a *app) editorToolsMenu(menu *ui.Menu, d *codeDocument, services uiServices) {
	st := d.state
	menu.Submenu(tr("Copy for AI"), func(m *ui.Menu) {
		copyText := func(text string, first, last int) {
			a.copyEditorContext(services, d.path, aiSnippet(d.path, text, first, last))
		}
		m.Item(tr("Selection with location")).Disabled(st.Selection().Empty()).OnClick(a.on(func() { first, last := codeSelectedLines(d); copyText(st.SelectedText(), first, last) }))
		m.Item(tr("Entire file")).OnClick(a.on(func() { copyText(st.Buffer.String(), 0, 0) }))
		a.aiFilesMenu(m, services)
		line := st.CursorPos().Line
		var best *languageServerDocumentSymbol
		for i := range d.symbols {
			sym := &d.symbols[i]
			if (sym.Kind == 6 || sym.Kind == 12 || sym.Kind == 9) && sym.Range.Start.Line <= line && line <= sym.Range.End.Line && (best == nil || sym.Range.Start.Line >= best.Range.Start.Line) {
				best = sym
			}
		}
		if best != nil && d.symbolVersion == st.Buffer.Version() {
			m.Item(tr("Current function")).OnClick(a.on(func() {
				first, last := best.Range.Start.Line, best.Range.End.Line
				if best.Range.End.Character == 0 && last > first {
					last--
				}
				if first < 0 || last >= st.Buffer.LineCount() {
					return
				}
				var lines []string
				for i := first; i <= last; i++ {
					lines = append(lines, st.Buffer.Line(i))
				}
				copyText(strings.Join(lines, "\n"), first+1, last+1)
			}))
		}
		if st.DiffBase != nil {
			m.Item(tr("File changes")).OnClick(a.on(func() {
				patch := editor.DiffPatch(d.path, d.path, st.DiffBase.String(), st.Buffer.String())
				a.copyEditorContext(services, d.path, editor.FormatPatch([]editor.FilePatch{patch}))
			}))
		}
	})
	menu.Submenu(tr("Compare with"), func(m *ui.Menu) {
		m.Item(tr("Clipboard")).OnClick(a.on(func() {
			text := services.context.Clipboard().Text()
			current := st.Buffer.String()
			if !st.Selection().Empty() {
				current = st.SelectedText()
			}
			a.compareEditorText(tr("Clipboard")+" → "+d.path, text, current)
		}))
		m.Item(tr("Saved file")).Disabled(!codeSavedComparable(d)).OnClick(a.on(func() { a.compareWithSaved(d) }))
		if st.DiffBase != nil {
			m.Item(tr("Index")).OnClick(a.on(func() { a.compareEditorText(tr("Index")+" → "+d.path, st.DiffBase.String(), st.Buffer.String()) }))
		}
		for _, path := range a.code.allTabs() {
			other := a.code.documents[path]
			if other == nil || other == d || other.binary || !other.loaded || other.state == nil {
				continue
			}
			m.Item(path).OnClick(a.on(func() { a.compareEditorText(path+" → "+d.path, other.state.Buffer.String(), st.Buffer.String()) }))
		}
	})
	if pos := a.code.lastEdit; pos.path != "" && validCodeRelativePath(pos.path) && !isScratchCodePath(pos.path) {
		menu.Item(tr("Go to last edit")).OnClick(a.on(func() { a.openCodeLocation(pos.path, pos.line, pos.column) }))
	}
	if st.DiffBase != nil {
		menu.Submenu(tr("File changes"), func(m *ui.Menu) {
			for _, entry := range []struct {
				name string
				cmd  editor.Command
			}{{"Previous change", editor.PreviousHunk}, {"Next change", editor.NextHunk}, {"Revert change", editor.RevertHunk}} {
				m.Item(tr(entry.name)).OnClick(a.on(func() { st.Run(entry.cmd) }))
			}
			if !a.jjMode() && !a.location.IsRemote() {
				m.Item(tr("Review and stage hunk")).Disabled(codeDocumentModified(d) || !a.canMutateGitWorkspace()).OnClick(a.on(func() { a.editorStagePreview(d) }))
			}
		})
	}
	a.editorHistoryMenu(menu, d)
}

func (a *app) editorStagePreview(d *codeDocument) {
	reader, ok := a.session.(repository.ChangesSession)
	if !ok || codeDocumentModified(d) {
		return
	}
	for _, file := range a.snapshot.Files {
		if file.Path != d.path || !file.Unstaged || !file.Tracked || file.HasMergeConflicts || file.PreviousPath != "" {
			continue
		}
		ctx := a.repositoryWork.Context()
		st := d.state
		version, gen, line := d.state.Buffer.Version(), a.generation, d.state.CursorPos().Line+1
		valid := func() bool {
			return gen == a.generation && a.activeCodeDocument() == d && d.state == st && d.path == file.Path && d.state.Buffer.Version() == version
		}
		go func() {
			defer a.recoverBackground()
			diff, err := reader.Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
			parsed, parseErr := editor.ParsePatch(diff.Patch)
			a.update(func() {
				if !valid() {
					return
				}
				if err != nil {
					a.notifyError(err)
					return
				}
				if parseErr != nil || len(parsed) != 1 || len(parsed[0].Hunks) == 0 {
					a.notify("warning", tr("No changes to stage"), d.path)
					return
				}
				state := &editor.DiffState{}
				state.SetPatch(parsed[0])
				state.GoToHunk(editorRunForLine(parsed[0], line))
				a.code.comparison = &editorComparison{title: d.path, state: state, stage: func() {
					if !valid() || a.actionBusy || !a.canMutateGitWorkspace() {
						return
					}
					i, inside := state.CurrentHunk()
					if !inside || i < 0 || i >= len(state.Hunks()) {
						a.notify("warning", tr("No current hunk"), "")
						return
					}
					patch, whole, err := partialPatchForIdentities(diff.Patch, file, customPatchHunkRunIdentities(parsed[0], i), false)
					if err != nil {
						a.notifyError(err)
						return
					}
					if whole {
						patch = diff.Patch
					}
					if patch == "" {
						a.notifyError(fmt.Errorf("empty patch"))
						return
					}
					a.beginRepositoryActionMessage("Change kept", file.Path, func(ctx context.Context, session repository.Session) error {
						return previewAndApplyPatch(ctx, session, repository.PatchRequest{Text: patch, Target: repository.PatchIndex})
					}, func() { a.code.comparison = nil; a.requestCodeDiffBase(d) })
				}}
			})
		}()
		return
	}
	a.notify("warning", tr("No changes to stage"), d.path)
}

// Git can group several independent changes in one context hunk.
// DiffState numbers contiguous runs of +/- lines instead.
func editorRunForLine(p editor.FilePatch, line int) int {
	run := -1
	for _, h := range p.Hunks {
		n := h.NewStart
		active := false
		for _, raw := range h.Lines {
			if raw == "" || raw[0] == '\\' {
				continue
			}
			if raw[0] == ' ' {
				active = false
				n++
				continue
			}
			if !active {
				run++
				active = true
			}
			if n >= line {
				return run
			}
			if raw[0] == '+' {
				n++
			}
		}
	}
	return run
}

func (a *app) aiFilesMenu(m *ui.Menu, services uiServices) {
	var docs []*codeDocument
	seen := map[string]bool{}
	for _, path := range a.code.allTabs() {
		d := a.code.documents[path]
		if seen[path] || d == nil || !d.loaded || d.binary || d.state == nil || d.state.Buffer == nil {
			continue
		}
		seen[path] = true
		docs = append(docs, d)
	}
	if len(docs) < 2 {
		return
	}
	m.Submenu(tr("Selected files"), func(sub *ui.Menu) {
		var selected []*codeDocument
		for _, d := range docs {
			if a.code.aiFiles[d.path] {
				selected = append(selected, d)
			}
			sub.Item(d.path).Checked(a.code.aiFiles[d.path]).OnClick(a.on(func() {
				if a.code.aiFiles == nil {
					a.code.aiFiles = map[string]bool{}
				}
				a.code.aiFiles[d.path] = !a.code.aiFiles[d.path]
			}))
		}
		sub.Separator()
		sub.Item(trf("Copy selected files (%d)", len(selected))).Disabled(len(selected) == 0).OnClick(a.on(func() {
			var blocks []string
			for _, d := range selected {
				blocks = append(blocks, aiSnippet(d.path, d.state.Buffer.String(), 0, 0))
			}
			a.copyEditorContext(services, trf("Copy selected files (%d)", len(selected)), strings.Join(blocks, "\n\n"))
			a.code.aiFiles = nil
		}))
	})
}

// The notification log must never retain the copied source text.
func (a *app) copyEditorContext(services uiServices, label, text string) {
	services.WriteClipboard(text)
	a.notifyCopy(tr("Copied ")+tr("code"), label)
}
