package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/editor"
)

type codeLanguageDialog uint8

const (
	codeLanguageDialogNone codeLanguageDialog = iota
	codeLanguageDialogRename
	codeLanguageDialogActions
	codeLanguageDialogReferences
	codeLanguageDialogSymbols
	codeLanguageDialogPeek
	codeLanguageDialogWorkspaceSymbols
	codeLanguageDialogCalls
)

type languageServerCodeAction struct {
	Title    string          `json:"title"`
	Kind     string          `json:"kind"`
	Edit     json.RawMessage `json:"edit"`
	Command  json.RawMessage `json:"command"`
	Data     json.RawMessage `json:"data"`
	Disabled *struct {
		Reason string `json:"reason"`
	} `json:"disabled"`
	raw    json.RawMessage        // as the server sent it, to resolve it with
	server documentLanguageServer // the one that offered it
}

type languageServerCodeActionParams struct {
	TextDocument languageServerTextDocument `json:"textDocument"`
	Range        languageServerRange        `json:"range"`
	Context      struct {
		Diagnostics []json.RawMessage `json:"diagnostics"`
		Only        []string          `json:"only,omitempty"`
	} `json:"context"`
}

type languageServerRenameParams struct {
	TextDocument languageServerTextDocument `json:"textDocument"`
	Position     languageServerPosition     `json:"position"`
	NewName      string                     `json:"newName"`
}

type languageServerReferenceParams struct {
	TextDocument languageServerTextDocument `json:"textDocument"`
	Position     languageServerPosition     `json:"position"`
	Context      struct {
		IncludeDeclaration bool `json:"includeDeclaration"`
	} `json:"context"`
}

func codeLanguageOffset(document *codeDocument) (int, bool) {
	if document == nil {
		return 0, false
	}
	return codeViewOffset(document.state)
}

// codeViewOffset is where the caret of a view is.
func codeViewOffset(view *editor.State) (int, bool) {
	if view == nil || view.Buffer == nil {
		return 0, false
	}
	selections := view.Selections()
	if len(selections) == 0 {
		return 0, false
	}
	return selections[len(selections)-1].Head, true
}

func languageServerCodeActionDiagnostics(document *codeDocument, serverID, text string, start, end int) []json.RawMessage {
	diagnostics := make([]json.RawMessage, 0)
	if document == nil || document.state == nil {
		return diagnostics
	}
	for _, diagnostic := range document.state.Diagnostics() {
		if diagnostic.End < start || diagnostic.Start > end {
			continue
		}
		where := languageServerRange{
			Start: languageServerPositionAt(text, diagnostic.Start),
			End:   languageServerPositionAt(text, diagnostic.End),
		}
		if sent := sentLanguageServerDiagnostics(document, serverID, diagnostic.Message, diagnostic.Start); len(sent) > 0 {
			for _, raw := range sent {
				if raw, ok := languageServerDiagnosticJSON(raw, where); ok {
					diagnostics = append(diagnostics, raw)
				}
			}
			continue
		}
		raw, err := json.Marshal(struct {
			Range    languageServerRange `json:"range"`
			Severity int                 `json:"severity"`
			Message  string              `json:"message"`
			Source   string              `json:"source,omitempty"`
		}{
			Range:    where,
			Severity: int(diagnostic.Severity) + 1,
			Message:  diagnostic.Message,
			Source:   diagnostic.Source,
		})
		if err == nil {
			diagnostics = append(diagnostics, raw)
		}
	}
	return diagnostics
}

// languageServerActionRequest sends an editor command to the first server of the
// document that takes it, and drops replies for stale buffer versions.
func (a *app) languageServerActionRequest(document *codeDocument, sequence *uint64, method string,
	params any, result func(json.RawMessage, error) bool) {
	if document == nil || document.state == nil || document.state.Buffer == nil ||
		a.code.documents[document.path] != document {
		return
	}
	version := document.state.Buffer.Version()
	want, request := document.beginLanguageRequest(sequence)
	server, running, supported := a.documentLanguageServerFor(document, method)
	if !supported {
		switch {
		case running:
			result(nil, errLanguageServerUnsupported)
		case codeDocumentIsGo(document):
			result(nil, errors.New("Go language server is not running"))
		default:
			result(nil, errLanguageServerNotRunning)
		}
		return
	}
	server.sync()
	request.send(server.connection, method, params, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			if !server.valid() || a.code.documents[document.path] != document || document.state == nil ||
				document.state.Buffer == nil || document.state.Buffer.Version() != version || *sequence != want {
				if method == "textDocument/definition" && *sequence == want && a.code.languageDialog == codeLanguageDialogPeek &&
					a.code.languageDocument == document {
					a.code.languagePeekLoading = false
					a.code.languageError = tr("No definition found")
				}
				return false
			}
			return result(raw, err)
		})
	})
}

func (a *app) openLanguageRename(document *codeDocument) {
	offset, ok := codeLanguageOffset(document)
	if !ok || document.readOnly {
		return
	}
	text := document.state.Buffer.String()
	start, end := languageServerWordRange(text, offset)
	a.closeCodeLanguageDialog()
	a.code.languageDialog = codeLanguageDialogRename
	a.code.languageDocument = document
	a.code.languageOffset = offset
	a.code.languageRename = text[start:end]
	a.code.languageError = ""
}

func (a *app) submitLanguageRename() {
	document := a.code.languageDocument
	name := strings.TrimSpace(a.code.languageRename)
	if name == "" || document == nil || document.state == nil || document.state.Buffer == nil {
		a.code.languageError = tr("Enter a new symbol name")
		return
	}
	text := document.state.Buffer.String()
	params := languageServerRenameParams{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(text, a.code.languageOffset), NewName: name,
	}
	a.code.languageError = ""
	a.languageServerActionRequest(document, &document.languageRenameSeq, "textDocument/rename", params,
		func(raw json.RawMessage, err error) bool {
			if err != nil {
				a.code.languageError = safeError(err)
				return true
			}
			a.closeCodeLanguageDialog()
			a.applyLanguageServerWorkspaceEdit(raw, tr("Symbol renamed"), nil)
			return true
		})
}

func (a *app) requestLanguageCodeActions(document *codeDocument) {
	offset, ok := codeLanguageOffset(document)
	if !ok || document.readOnly {
		return
	}
	start, end := offset, offset
	if selections := document.state.Selections(); len(selections) > 0 {
		selection := selections[len(selections)-1]
		start, end = min(selection.Anchor, selection.Head), max(selection.Anchor, selection.Head)
	}
	a.closeCodeLanguageDialog()
	a.code.languageDialog = codeLanguageDialogActions
	a.code.languageDocument = document
	a.code.languageActions = nil
	a.code.languageError = ""
	document.languageActionSeq++
	sequence := document.languageActionSeq
	servers := slices.DeleteFunc(a.documentLanguageServers(document), func(server documentLanguageServer) bool {
		return !languageServerAbilitiesOf(server.connection).codeActions
	})
	if len(servers) == 0 {
		a.code.languageError = safeError(errors.New("language server is not running"))
		return
	}
	// Every server of the file is asked: a linter fixes what it reports, and
	// the language's own server the rest.
	for _, server := range servers {
		a.requestLanguageServerCodeActions(document, server, start, end, "", func(actions []languageServerCodeAction, err error, current bool) {
			if !current || document.languageActionSeq != sequence {
				return
			}
			if err != nil {
				if len(a.code.languageActions) == 0 && !isLanguageServerMethodNotFound(err) {
					a.code.languageError = safeError(err)
				}
				return
			}
			if len(actions) > 0 {
				a.code.languageError = ""
				a.code.languageActions = append(slices.Clone(a.code.languageActions), actions...)
			}
		})
	}
}

func (a *app) requestLanguageReferences(document *codeDocument) {
	offset, ok := codeLanguageOffset(document)
	if !ok {
		return
	}
	text := document.state.Buffer.String()
	params := languageServerReferenceParams{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(text, offset),
	}
	params.Context.IncludeDeclaration = true
	a.closeCodeLanguageDialog()
	a.code.languageDialog = codeLanguageDialogReferences
	a.code.languageDocument = document
	a.code.languageReferences = nil
	a.code.languagePeekPath = ""
	a.code.languagePeekState = nil
	a.code.languagePeekLoading = false
	a.code.languageError = ""
	a.languageServerActionRequest(document, &document.languageReferenceSeq, "textDocument/references", params,
		func(raw json.RawMessage, err error) bool {
			if err != nil {
				a.code.languageError = safeError(err)
				return true
			}
			var locations []languageServerLocation
			if len(raw) != 0 && string(raw) != "null" && json.Unmarshal(raw, &locations) != nil {
				a.code.languageError = tr("Language server returned invalid references")
				return true
			}
			a.code.languageReferences = locations
			return true
		})
}

func (a *app) requestLanguagePeekDefinition(document *codeDocument) {
	offset, ok := codeLanguageOffset(document)
	if !ok {
		return
	}
	text := document.state.Buffer.String()
	params := languageServerTextPosition{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(text, offset),
	}
	a.closeCodeLanguageDialog()
	a.code.languageDialog = codeLanguageDialogPeek
	a.code.languageDocument = document
	a.code.languagePeekPath = ""
	a.code.languagePeekLoading = true
	a.code.languagePeekState = nil
	a.code.languageError = ""
	a.languageServerActionRequest(document, &document.definitionSeq, "textDocument/definition", params,
		func(raw json.RawMessage, err error) bool {
			a.code.languagePeekLoading = false
			if err != nil {
				a.code.languageError = safeError(err)
				return true
			}
			location, found := firstLanguageServerLocation(raw)
			if !found {
				a.code.languageError = tr("No definition found")
				return true
			}
			uri, position := location.URI, location.Range.Start
			if location.TargetURI != "" {
				uri, position = location.TargetURI, location.TargetSelectionRange.Start
			}
			filename, valid := languageServerFilePath(uri)
			if !valid {
				a.code.languageError = tr("Definition is not a local file")
				return true
			}
			a.code.languageDialog = codeLanguageDialogPeek
			a.code.languagePeekPath = filename
			a.code.languagePeekLine = position.Line
			a.code.languagePeekLoading = true
			a.code.languagePeekState = nil
			a.code.languageError = ""
			definitionSequence := document.definitionSeq
			read := a.readLanguageServerFile()
			go func() {
				defer a.recoverBackground()
				content, readErr := read(filename)
				a.updateChanged(func() bool {
					if a.code.languageDialog != codeLanguageDialogPeek || a.code.languageDocument != document ||
						a.code.languagePeekPath != filename || document.definitionSeq != definitionSequence {
						return false
					}
					a.code.languagePeekLoading = false
					if readErr != nil {
						a.code.languageError = safeError(readErr)
						return true
					}
					buffer := editor.NewBuffer(string(content))
					buffer.SetLanguage(editor.LanguageFor(filename))
					state := &editor.State{BracketColors: true, Buffer: buffer, ReadOnly: true, SoftWrap: true, LineNumbers: editor.LineNumbersOn, Label: filename}
					state.ScrollTo(position.Line)
					a.code.languagePeekState = state
					return true
				})
			}()
			return true
		})
}

func (a *app) openLanguageReference(location languageServerLocation) {
	uri, position := location.URI, location.Range.Start
	if location.TargetURI != "" {
		uri, position = location.TargetURI, location.TargetSelectionRange.Start
	}
	name, ok := languageServerFilePath(uri)
	if !ok {
		return
	}
	a.closeCodeLanguageDialog()
	if path, inside := languageServerPathWithinRepository(a.snapshot.Root, name); inside {
		a.openCodeLanguageServerLocation(path, position)
	} else {
		a.openExternalCodeLanguageServerLocation(name, position)
	}
}

func languageServerLocationLabel(root string, location languageServerLocation) string {
	uri, position := location.URI, location.Range.Start
	if location.TargetURI != "" {
		uri, position = location.TargetURI, location.TargetSelectionRange.Start
	}
	name, ok := languageServerFilePath(uri)
	if !ok {
		return fmt.Sprintf("%s:%d:%d", uri, position.Line+1, position.Character+1)
	}
	if path, inside := languageServerPathWithinRepository(root, name); inside {
		name = path
	}
	return fmt.Sprintf("%s:%d:%d", name, position.Line+1, position.Character+1)
}

func (a *app) closeCodeLanguageDialog() {
	if document := a.code.languageDocument; document != nil {
		document.languageRenameSeq++
		document.languageActionSeq++
		document.languageReferenceSeq++
		document.definitionSeq++
		document.symbolSeq++
		document.symbolsRequested = false
		document.symbolsLoading = false
		document.symbols = nil
	}
	a.code.languageDialog = codeLanguageDialogNone
	a.code.languageDocument = nil
	a.code.languageRename = ""
	a.code.languageError = ""
	// A symbol row closes this dialog while its owning list still has input
	// to finish. Keep that list's frame alive; openLanguageSymbols resets all
	// transient view state when the whole modal can safely be built again.
	a.code.languageActions = nil
	a.code.languageReferences = nil
	a.code.languageReferencesTitle = ""
	// Late answers find another sequence; the lists stay for the click that
	// closes the dialog, as above.
	a.code.workspaceSymbols.sequence++
	a.code.languageCalls.sequence++
	a.code.languagePeekPath = ""
	a.code.languagePeekState = nil
	a.code.languagePeekLoading = false
}

func (a *app) openLanguageSymbols(document *codeDocument) {
	if document == nil || document.state == nil {
		return
	}
	a.closeCodeLanguageDialog()
	a.code.languageDialog = codeLanguageDialogSymbols
	a.code.languageDocument = document
	a.code.languageError = ""
	a.code.languageSymbols = languageSymbolsViewState{selected: -1, reveal: true}
	version := document.state.Buffer.Version()
	if !document.symbolsRequested || document.symbolVersion != version {
		document.symbolVersion = version
		document.symbolsRequested = true
		document.symbolsLoading = true
		uri := languageServerFileURI(a.workingFilePath(document.path))
		a.languageServerActionRequest(document, &document.symbolSeq, "textDocument/documentSymbol",
			map[string]any{"textDocument": languageServerTextDocument{URI: uri}}, func(raw json.RawMessage, err error) bool {
				document.symbolsLoading = false
				if err != nil {
					document.symbolsRequested = false
					a.code.languageError = safeError(err)
					return true
				}
				document.symbols = parseLanguageServerDocumentSymbols(raw)
				return true
			})
	}
}

func (a *app) codeLanguageDialogView() {
	kind := live(func() int { return int(a.code.languageDialog) })
	modalOverlay(func() bool {
		switch a.code.languageDialog {
		case codeLanguageDialogNone, codeLanguageDialogSymbols, codeLanguageDialogWorkspaceSymbols, codeLanguageDialogCalls:
			return false
		}
		return true
	}, func() {
		ui.DynamicOn(kind, func(int) { a.codeLanguageActionDialog() })
	})
	modalOverlay(func() bool { return a.code.languageDialog == codeLanguageDialogSymbols }, a.languageSymbolDialogView)
	modalOverlay(func() bool { return a.code.languageDialog == codeLanguageDialogWorkspaceSymbols }, a.workspaceSymbolDialogView)
	modalOverlay(func() bool { return a.code.languageDialog == codeLanguageDialogCalls }, a.languageCallsDialogView)
}

func (a *app) codeLanguageActionDialog() {
	title, subtitle := "Rename Symbol", "Rename across the workspace"
	switch a.code.languageDialog {
	case codeLanguageDialogActions:
		title, subtitle = "Quick Fix", "Actions offered by the language server"
	case codeLanguageDialogReferences:
		title, subtitle = "References", "Locations reported by the language server"
		if a.code.languageReferencesTitle != "" {
			title = a.code.languageReferencesTitle
		}
	case codeLanguageDialogPeek:
		title, subtitle = "Peek Definition", a.code.languagePeekPath
	}
	dismiss := handler(a.closeCodeLanguageDialog)
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, dismiss)
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr(title)).Style(s.Width(560), s.MaxWidth(s.Percent(92)),
			s.MaxHeight(s.Percent(82)), s.Padding(22), s.Gap(14), s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
		panel.OnPressOutside(safeEvent0(dismiss))
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text(tr(subtitle)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
				iconButton("Close language action", "Escape", closeIcon, nil, a.closeCodeLanguageDialog)
			})
			a.codeLanguageDialogBody()
			ui.DynamicOn(live(func() string { return a.code.languageError }), func(failed string) {
				if failed != "" {
					ui.Text(failed).Style(s.TextColor(s.Palette.Danger))
				}
			})
		})
	})
}

func (a *app) codeLanguageDialogBody() {
	empty := func(count func() int, message string) {
		ui.Show(live(func() bool { return count() == 0 && a.code.languageError == "" }), func() {
			ui.Text(tr(message)).Style(s.TextColor(s.Palette.TextMuted))
		})
	}
	list := func(count func() int, rows func()) {
		ui.ScrollView().Style(s.MaxHeight(420)).Children(func() {
			ui.DynamicOn(live(count), func(int) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(rows)
			})
		})
	}
	switch a.code.languageDialog {
	case codeLanguageDialogRename:
		input := textInput(bind(&a.code.languageRename))
		input.OnSubmit(handler(a.submitLanguageRename))
		recordedField(input.Element).Label(tr("New symbol name")).AutoFocus()
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCodeLanguageDialog))
			navPrimaryButton(tr("Rename")).OnClick(handler(a.submitLanguageRename))
		})
	case codeLanguageDialogActions:
		count := func() int { return len(a.code.languageActions) }
		empty(count, "No code actions available")
		list(count, func() {
			for _, action := range a.code.languageActions {
				button := navButton(action.Title).Style(s.Width(s.Fill))
				if action.Disabled != nil {
					button.Disabled(true).Tooltip(action.Disabled.Reason)
				}
				button.OnClick(handler(func() { a.applyLanguageCodeAction(action) }))
			}
		})
	case codeLanguageDialogReferences:
		count := func() int { return len(a.code.languageReferences) }
		empty(count, "No references found")
		list(count, func() {
			for _, location := range a.code.languageReferences {
				navButton(languageServerLocationLabel(a.snapshot.Root, location)).Style(s.Width(s.Fill)).
					OnClick(handler(func() { a.openLanguageReference(location) }))
			}
		})
	case codeLanguageDialogPeek:
		type peek struct {
			loading bool
			state   *editor.State
		}
		ui.DynamicOn(live(func() peek { return peek{a.code.languagePeekLoading, a.code.languagePeekState} }), func(current peek) {
			if current.loading {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text(tr("Loading definition…"))
				})
			} else if current.state != nil {
				a.applyCodeEditorPreferences(current.state)
				current.state.ReadOnly = true
				editor.View(current.state).Style(s.Width(s.Fill), s.Height(420))
			}
		})
	}
}
