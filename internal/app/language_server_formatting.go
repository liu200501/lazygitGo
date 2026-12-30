package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type languageServerFormattingOptions struct {
	TabSize      int  `json:"tabSize"`
	InsertSpaces bool `json:"insertSpaces"`
}

type languageServerFormattingParams struct {
	TextDocument languageServerTextDocument      `json:"textDocument"`
	Options      languageServerFormattingOptions `json:"options"`
}

type languageServerRangeFormattingParams struct {
	TextDocument languageServerTextDocument      `json:"textDocument"`
	Range        languageServerRange             `json:"range"`
	Options      languageServerFormattingOptions `json:"options"`
}

type languageServerTextEdit struct {
	Range   languageServerRange `json:"range"`
	NewText string              `json:"newText"`
}

type languageServerFormattingTarget struct {
	name       string
	connection languageServerConnection
	sync       func()
	valid      func() bool
}

func (a *app) codeDocumentContextMenu(menu *ui.Menu, document *codeDocument) {
	disabled := document == nil || document.state == nil || document.state.Buffer == nil ||
		document.readOnly || document.state.ReadOnly || document.formatting
	withKeys := func(item *ui.MenuItem, id string) *ui.MenuItem {
		if binding, ok := a.editorShortcutHint(id); ok {
			item.Shortcut(binding.Mods, binding.Key)
		}
		return item
	}
	withKeys(menu.Item(tr("Quick Fix")), editor.CodeActions.String()).Disabled(disabled).OnClick(a.on(func() {
		a.requestLanguageCodeActions(document)
	}))
	withKeys(menu.Item(tr("Rename Symbol")), editor.Rename.String()).Disabled(disabled).OnClick(a.on(func() {
		a.openLanguageRename(document)
	}))
	navigate := func(label, id, method string, run func()) {
		item := withKeys(menu.Item(tr(label)), id)
		supported := document != nil && document.state != nil
		if supported && method != "" {
			_, _, supported = a.documentLanguageServerFor(document, method)
		}
		item.Disabled(!supported).OnClick(a.on(run))
	}
	navigate("Go to Implementation", editorShortcutImplementationID, languageImplementationJump.method, func() {
		a.requestLanguageServerJump(document, languageImplementationJump)
	})
	navigate("Go to Type Definition", editorShortcutTypeDefinitionID, languageTypeDefinitionJump.method, func() {
		a.requestLanguageServerJump(document, languageTypeDefinitionJump)
	})
	navigate("Find References", editorShortcutReferencesID, "", func() { a.requestLanguageReferences(document) })
	navigate("Show Call Hierarchy", editorShortcutCallHierarchyID, languageCallsMethod, func() { a.openLanguageCalls(document) })
	withKeys(menu.Item(tr("Peek Definition")), editorShortcutPeekDefinitionID).Disabled(document == nil || document.state == nil).OnClick(a.on(func() {
		a.requestLanguagePeekDefinition(document)
	}))
	menu.Separator()
	withKeys(menu.Item(tr("Format Document")), editorShortcutFormatID).Disabled(disabled).OnClick(a.on(func() {
		a.formatCodeDocument(document)
	}))
	menu.Submenu(tr("Format Document With"), func(m *ui.Menu) {
		for _, choice := range a.codeFormatterChoices(document, false) {
			if choice.able() {
				m.Item(choice.name).Disabled(disabled).OnClick(a.on(func() {
					if request, ok := a.prepareCodeFormatting(document, false); ok {
						a.formatCodeRangeWith(request, choice)
					}
				}))
			}
		}
		m.Separator()
		m.Item(tr("Configure Formatters…")).OnClick(a.on(func() { a.openEditorFormatterSettings() }))
	})
	selectionDisabled := disabled
	if !disabled {
		selections := document.state.Selections()
		selectionDisabled = len(selections) != 1 || selections[0].Empty()
	}
	menu.Item(tr("Format Selection")).Disabled(selectionDisabled).OnClick(a.on(func() {
		a.formatCodeSelection(document)
	}))
	a.codeDocumentRepositoryMenu(menu, document)
}

// codeDocumentRepositoryMenu adds what the repository knows about the lines of
// a file: a reference to them, their history and a search of the code changes.
// Every file in the Editor has these, whether or not a language server reads it.
func (a *app) codeDocumentRepositoryMenu(menu *ui.Menu, document *codeDocument) {
	a.codeBookmarkMenu(menu, document)
	if document != nil && !document.readOnly && !isScratchCodePath(document.path) {
		line := 0
		if document.state != nil && document.state.Buffer != nil {
			line = document.state.CursorPos().Line + 1
		}
		a.openInExternalEditorMenu(menu, document.path, line)
	}
	if document != nil && document.state != nil && document.state.Buffer != nil && !document.readOnly {
		services := currentServices()
		a.editorToolsMenu(menu, document, services)
		menu.Item(tr(copyLineReferenceLabel)).Shortcut(ui.Cmd|ui.Alt, ui.KeyC).OnClick(a.on(func() {
			a.copyDocumentLineReference(services, document)
		}))
	}
	if a.lineHistoryAvailable(document) {
		menu.Item(tr(lineHistoryLabel)).OnClick(a.on(func() {
			a.openLineHistory(document)
		}))
		menu.Item(tr(functionHistoryLabel)).OnClick(a.on(func() {
			a.openFunctionHistory(document)
		}))
	}
	if a.historyChangesAvailable() && document != nil && document.state != nil && document.state.Buffer != nil {
		selection := document.state.Selection()
		menu.Item(tr(historyChangesLabel)).Disabled(selection.Empty()).OnClick(a.on(func() {
			selected := document.state.SelectedText()
			a.openHistoryChanges(&repository.HistoryChangeQuery{
				Text: selected, Path: document.path, Occurrences: strings.Contains(selected, "\n"),
				IgnoreSpace: true,
			})
		}))
	}
}

type codeFormattingRequest struct {
	document  *codeDocument
	selection bool
	start     int
	end       int
	text      string
	filename  string
	root      string
	version   uint64
	sequence  uint64
	// onSave is set for the formatting that follows a save, which says nothing
	// when it fails, and runs once the text is formatted or stays as it was.
	onSave func()
	// rule says a formatter rule of the user's is at work.
	rule bool
}

func (a *app) prepareCodeFormatting(document *codeDocument, selection bool) (codeFormattingRequest, bool) {
	if document == nil || document.state == nil || document.state.Buffer == nil || document.formatting ||
		document.readOnly || document.state.ReadOnly || isScratchCodePath(document.path) || a.code.documents[document.path] != document {
		return codeFormattingRequest{}, false
	}
	request := codeFormattingRequest{
		document: document, selection: selection, text: document.state.Buffer.String(),
		filename: a.workingFilePath(document.path), root: a.snapshot.Root,
		version: document.state.Buffer.Version(), end: document.state.Buffer.Len(),
	}
	if selection {
		selections := document.state.Selections()
		if len(selections) != 1 || selections[0].Empty() {
			return codeFormattingRequest{}, false
		}
		request.start, request.end = selections[0].Start(), selections[0].End()
	}
	return request, true
}

func (a *app) formatCodeDocument(document *codeDocument) {
	request, ok := a.prepareCodeFormatting(document, false)
	if ok {
		a.formatCodeRange(request)
	}
}

func (a *app) formatCodeSelection(document *codeDocument) {
	request, ok := a.prepareCodeFormatting(document, true)
	if ok {
		a.formatCodeRange(request)
	}
}

// formatCodeRange formats with the way the user chose for the file: a rule of
// theirs, the command set with its language server, or one server advertising
// the required capability. Unlike hover and completion, formatting must never
// fan out to every server: combining independently produced edits would corrupt
// the buffer.
func (a *app) formatCodeRange(request codeFormattingRequest) {
	var choice codeFormatterChoice
	if choices := a.codeFormatterChoices(request.document, request.selection); len(choices) > 0 {
		choice = choices[0]
	}
	a.formatCodeRangeWith(request, choice)
}

func (a *app) formatCodeRangeWith(request codeFormattingRequest, choice codeFormatterChoice) {
	document := request.document
	request.rule = choice.rule
	if choice.off {
		if request.onSave != nil {
			request.onSave()
			return
		}
		a.notify("info", tr("Formatting is turned off for this file"), tr("A rule in Settings → Editor → Formatters says so."))
		return
	}
	if choice.run != nil {
		document.formatSeq++
		request.sequence = document.formatSeq
		document.formatting = true
		go func() {
			defer a.recoverBackground()
			input := request.text[request.start:request.end]
			output, err := choice.run(request.filename, request.root, input)
			// The text of a buffer has LF line ends, whatever its file's are.
			output = strings.ReplaceAll(output, "\r\n", "\n")
			var edits []editor.Edit
			if err == nil && input != "" && output == "" {
				err = errCodeFormatterEmptyOutput
			}
			if err == nil {
				edits = replaceTextEdits(input, request.start, output)
			}
			a.completeCodeFormatting(request, choice.name, nil, edits, err)
		}()
		return
	}
	if choice.server == nil {
		if request.onSave != nil {
			request.onSave()
			return
		}
		if request.selection {
			a.notify("info", tr("No formatter available"),
				trf("Configure a formatter or enable a language server with range formatting support for %s in Settings.", filepath.Base(document.path)))
		} else {
			a.notify("info", tr("No formatter available"),
				trf("Enable a language server with formatting support for %s in Settings.", filepath.Base(document.path)))
		}
		return
	}
	target := *choice.server
	target.sync()
	document.formatSeq++
	request.sequence = document.formatSeq
	document.formatting = true
	method := "textDocument/formatting"
	var params any = languageServerFormattingParams{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Options:      languageServerDocumentFormattingOptions(document),
	}
	if request.selection {
		method = "textDocument/rangeFormatting"
		params = languageServerRangeFormattingParams{
			TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
			Range: languageServerRange{
				Start: languageServerPositionAt(request.text, request.start),
				End:   languageServerPositionAt(request.text, request.end),
			},
			Options: languageServerDocumentFormattingOptions(document),
		}
	}
	target.connection.Request(method, params, func(raw json.RawMessage, err error) {
		var edits []editor.Edit
		if err == nil {
			edits, err = parseLanguageServerFormattingEdits(raw, request.text)
		}
		a.completeCodeFormatting(request, target.name, target.valid, edits, err)
	})
}

func (a *app) completeCodeFormatting(request codeFormattingRequest, name string, valid func() bool, edits []editor.Edit, err error) {
	document := request.document
	a.updateChanged(func() bool {
		if a.code.documents[document.path] != document || document.formatSeq != request.sequence {
			return false
		}
		document.formatting = false
		if document.state == nil || document.state.Buffer == nil || valid != nil && !valid() {
			return true
		}
		// Typing while a formatter works retires its result. Applying output
		// calculated for the old buffer could overwrite the user's new text.
		if document.state.Buffer.Version() != request.version {
			return true
		}
		if request.onSave != nil {
			defer request.onSave()
		}
		if err != nil {
			// A save says so once, for a formatter the user set up: a text that
			// does not parse yet fails at every save.
			if request.onSave == nil || request.rule && !document.formatFailed {
				a.notify("error", trf("%s formatting failed", name), safeError(err))
			}
			document.formatFailed = request.onSave != nil
			return true
		}
		document.formatFailed = false
		if len(edits) > 0 {
			document.state.Buffer.Edit(edits...)
			a.keepCodeTab(document.path)
		}
		return true
	})
}

func (a *app) languageServerFormattingTarget(document *codeDocument, selection bool) (languageServerFormattingTarget, bool) {
	supported := func(connection languageServerConnection) bool {
		if selection {
			return connection.DocumentRangeFormatting()
		}
		return connection.DocumentFormatting()
	}
	if strings.EqualFold(filepath.Ext(document.path), ".go") {
		connection := a.lsp.goServer
		if connection == nil || !supported(connection) {
			return languageServerFormattingTarget{}, false
		}
		return languageServerFormattingTarget{
			name: "gopls", connection: connection,
			sync:  func() { a.syncGoLanguageServerDocument(document.path, document) },
			valid: func() bool { return a.lsp.goServer == connection },
		}, true
	}
	for _, server := range a.additionalLanguageServersForDocument(document) {
		connection := server.connection
		if connection == nil || !supported(connection) {
			continue
		}
		return languageServerFormattingTarget{
			name: server.profile.Name, connection: connection,
			sync: func() { a.syncManagedLanguageServerDocument(server, document.path, document) },
			valid: func() bool {
				return a.lsp.additional[server.profile.ID] == server && server.connection == connection
			},
		}, true
	}
	return languageServerFormattingTarget{}, false
}

func languageServerDocumentFormattingOptions(document *codeDocument) languageServerFormattingOptions {
	options := languageServerFormattingOptions{TabSize: document.state.TabSize}
	language := document.state.Buffer.Language()
	if options.TabSize <= 0 {
		options.TabSize = 4
		if language != nil && language.TabSize > 0 {
			options.TabSize = language.TabSize
		}
	}
	switch document.state.Indent {
	case editor.IndentTabs:
		options.InsertSpaces = false
	case editor.IndentSpaces:
		options.InsertSpaces = true
	default:
		options.InsertSpaces = language == nil || !language.HardTabs
	}
	return options
}

func parseLanguageServerFormattingEdits(raw json.RawMessage, text string) ([]editor.Edit, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var replacements []languageServerTextEdit
	if err := json.Unmarshal(raw, &replacements); err != nil {
		return nil, fmt.Errorf("invalid formatting response: %w", err)
	}
	edits := make([]editor.Edit, 0, len(replacements))
	for _, replacement := range replacements {
		start := languageServerOffsetAt(text, replacement.Range.Start)
		end := languageServerOffsetAt(text, replacement.Range.End)
		if end < start {
			return nil, errors.New("invalid formatting response: edit range is reversed")
		}
		edits = append(edits, editor.Edit{Start: start, End: end, Text: replacement.NewText})
	}
	slices.SortStableFunc(edits, func(left, right editor.Edit) int { return left.Start - right.Start })
	previousEnd := -1
	for _, edit := range edits {
		if edit.Start < previousEnd {
			return nil, errors.New("invalid formatting response: edits overlap")
		}
		previousEnd = edit.End
	}
	return edits, nil
}
