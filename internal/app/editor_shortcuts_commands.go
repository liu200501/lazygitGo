package app

import "github.com/egoist/mygo/ui/editor"

// editorShortcutGroup is a part of the shortcut settings.
type editorShortcutGroup struct {
	title   string
	actions []editorShortcutAction
}

// editorShortcutGroups are the actions of the editor whose keys can be changed.
// Moving the caret, typing and the clipboard are left out: their keys are what
// every text field of the system has.
func editorShortcutGroups() []editorShortcutGroup {
	return append([]editorShortcutGroup{{title: "Common actions", actions: editorCommonShortcutActions()}}, editorCommandShortcutGroups...)
}

var editorCommandShortcutGroups = []editorShortcutGroup{
	{title: "Editing", actions: []editorShortcutAction{
		{id: editor.Undo.String(), label: "Undo", command: editor.Undo},
		{id: editor.Redo.String(), label: "Redo", command: editor.Redo},
		{id: editor.DeleteLine.String(), label: "Delete line", command: editor.DeleteLine},
		{id: editor.JoinLines.String(), label: "Join lines", command: editor.JoinLines},
		{id: editor.NewlineAbove.String(), label: "Insert line above", command: editor.NewlineAbove},
		{id: editor.NewlineBelow.String(), label: "Insert line below", command: editor.NewlineBelow},
		{id: editor.DuplicateSelection.String(), label: "Duplicate selection", command: editor.DuplicateSelection},
		{id: editor.ToggleBlockComment.String(), label: "Toggle block comment", command: editor.ToggleBlockComment},
		{id: editor.Indent.String(), label: "Indent lines", command: editor.Indent},
		{id: editor.Outdent.String(), label: "Outdent lines", command: editor.Outdent},
		{id: editor.Reindent.String(), label: "Reindent lines", command: editor.Reindent},
		{id: editor.Transpose.String(), label: "Transpose characters", command: editor.Transpose},
		{id: editor.DeleteWordLeft.String(), label: "Delete word to the left", command: editor.DeleteWordLeft},
		{id: editor.DeleteWordRight.String(), label: "Delete word to the right", command: editor.DeleteWordRight},
		{id: editor.DeleteToLineStart.String(), label: "Delete to line start", command: editor.DeleteToLineStart},
		{id: editor.DeleteToLineEnd.String(), label: "Delete to line end", command: editor.DeleteToLineEnd},
	}},
	{title: "Text transforms", actions: []editorShortcutAction{
		{id: editor.SortLines.String(), label: "Sort lines", command: editor.SortLines},
		{id: editor.SortLinesCaseInsensitive.String(), label: "Sort lines ignoring case", command: editor.SortLinesCaseInsensitive},
		{id: editor.ReverseLines.String(), label: "Reverse lines", command: editor.ReverseLines},
		{id: editor.UniqueLines.String(), label: "Remove duplicate lines", command: editor.UniqueLines},
		{id: editor.TrimTrailingWhitespace.String(), label: "Trim trailing whitespace", command: editor.TrimTrailingWhitespace},
		{id: editor.Uppercase.String(), label: "Convert to UPPERCASE", command: editor.Uppercase},
		{id: editor.Lowercase.String(), label: "Convert to lowercase", command: editor.Lowercase},
		{id: editor.TitleCase.String(), label: "Convert to Title Case", command: editor.TitleCase},
		{id: editor.SnakeCase.String(), label: "Convert to snake_case", command: editor.SnakeCase},
		{id: editor.KebabCase.String(), label: "Convert to kebab-case", command: editor.KebabCase},
		{id: editor.CamelCase.String(), label: "Convert to camelCase", command: editor.CamelCase},
		{id: editor.PascalCase.String(), label: "Convert to PascalCase", command: editor.PascalCase},
	}},
	{title: "Selections and cursors", actions: []editorShortcutAction{
		{id: editor.SelectLine.String(), label: "Select line", command: editor.SelectLine},
		{id: editor.SelectNext.String(), label: "Select next occurrence", command: editor.SelectNext},
		{id: editor.SelectPrevious.String(), label: "Select previous occurrence", command: editor.SelectPrevious},
		{id: editor.SelectAllMatches.String(), label: "Select all occurrences", command: editor.SelectAllMatches},
		{id: editor.AddCursorAbove.String(), label: "Add cursor above", command: editor.AddCursorAbove},
		{id: editor.AddCursorBelow.String(), label: "Add cursor below", command: editor.AddCursorBelow},
		{id: editor.SplitSelectionIntoLines.String(), label: "Split selection into lines", command: editor.SplitSelectionIntoLines},
		{id: editor.SelectLarger.String(), label: "Expand selection", command: editor.SelectLarger},
		{id: editor.SelectSmaller.String(), label: "Shrink selection", command: editor.SelectSmaller},
		{id: editor.UndoSelection.String(), label: "Undo selection change", command: editor.UndoSelection},
		{id: editor.RedoSelection.String(), label: "Redo selection change", command: editor.RedoSelection},
		{id: editor.MoveToBracket.String(), label: "Go to matching bracket", command: editor.MoveToBracket},
		{id: editor.SelectToBracket.String(), label: "Select to matching bracket", command: editor.SelectToBracket},
	}},
	{title: "Find and navigate", actions: []editorShortcutAction{
		{id: editor.Find.String(), label: "Find in file", command: editor.Find},
		{id: editor.FindReplace.String(), label: "Find and replace", command: editor.FindReplace},
		{id: editor.FindNext.String(), label: "Find next", command: editor.FindNext},
		{id: editor.FindPrevious.String(), label: "Find previous", command: editor.FindPrevious},
		{id: editor.UseSelectionForFind.String(), label: "Find selected text", command: editor.UseSelectionForFind},
		{id: editor.FindInSelection.String(), label: "Find in selection", command: editor.FindInSelection},
		{id: editor.GoToLine.String(), label: "Go to line", command: editor.GoToLine},
		{id: editor.GoToSymbol.String(), label: "Go to symbol in the file", command: editor.GoToSymbol},
		{id: editor.GoToDefinition.String(), label: "Go to Definition", command: editor.GoToDefinition},
		{id: editor.ShowCompletions.String(), label: "Show completions", command: editor.ShowCompletions},
		{id: editor.ShowHover.String(), label: "Show hover details", command: editor.ShowHover},
		{id: editor.Rename.String(), label: "Rename Symbol", command: editor.Rename},
		{id: editor.CodeActions.String(), label: "Quick Fix", command: editor.CodeActions},
		{id: editor.NextDiagnostic.String(), label: "Next problem", command: editor.NextDiagnostic},
		{id: editor.PreviousDiagnostic.String(), label: "Previous problem", command: editor.PreviousDiagnostic},
		{id: editor.NextHunk.String(), label: "Next change in the file", command: editor.NextHunk},
		{id: editor.PreviousHunk.String(), label: "Previous change in the file", command: editor.PreviousHunk},
		{id: editor.RevertHunk.String(), label: "Revert change at the cursor", command: editor.RevertHunk},
		{id: editor.ScrollCursorCenter.String(), label: "Center the cursor in the view", command: editor.ScrollCursorCenter},
	}},
	{title: "Folding and view", actions: []editorShortcutAction{
		{id: editor.Fold.String(), label: "Fold block", command: editor.Fold},
		{id: editor.Unfold.String(), label: "Unfold block", command: editor.Unfold},
		{id: editor.ToggleFold.String(), label: "Toggle fold", command: editor.ToggleFold},
		{id: editor.FoldAll.String(), label: "Fold everything", command: editor.FoldAll},
		{id: editor.UnfoldAll.String(), label: "Unfold everything", command: editor.UnfoldAll},
		{id: editor.FoldRecursive.String(), label: "Fold block and its contents", command: editor.FoldRecursive},
		{id: editor.UnfoldRecursive.String(), label: "Unfold block and its contents", command: editor.UnfoldRecursive},
		{id: editor.FoldSelection.String(), label: "Fold selection", command: editor.FoldSelection},
		{id: editor.ToggleSoftWrap.String(), label: "Toggle word wrap", command: editor.ToggleSoftWrap},
		{id: editor.ToggleLineNumbers.String(), label: "Toggle line numbers", command: editor.ToggleLineNumbers},
	}},
}

func editorShortcutActions() []editorShortcutAction {
	var actions []editorShortcutAction
	for _, group := range editorShortcutGroups() {
		actions = append(actions, group.actions...)
	}
	return actions
}
