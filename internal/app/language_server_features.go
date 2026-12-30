package app

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type languageServerPosition struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type languageServerRange struct {
	Start languageServerPosition `json:"start"`
	End   languageServerPosition `json:"end"`
}

type languageServerLocation struct {
	URI                  string              `json:"uri"`
	Range                languageServerRange `json:"range"`
	TargetURI            string              `json:"targetUri"`
	TargetRange          languageServerRange `json:"targetRange"`
	TargetSelectionRange languageServerRange `json:"targetSelectionRange"`
}

type languageServerTextDocument struct {
	URI string `json:"uri"`
}

type languageServerTextPosition struct {
	TextDocument languageServerTextDocument `json:"textDocument"`
	Position     languageServerPosition     `json:"position"`
}

func (a *app) configureGoLanguageDocument(document *codeDocument) {
	if document != nil && isScratchCodePath(document.path) {
		return
	}
	if document != nil && document.state != nil && a.workspaceTab == sectionCode {
		// A server that is not enabled yet takes no part below, but its file
		// still earns the offer to install it. Only a file opened in the Editor
		// does: reading a blame beside a diff is not editing code.
		a.offerLanguageServerInstall(document.path)
	}
	if document == nil || document.state == nil {
		return
	}
	document.state.OnCompletion = safeEvent(func(request editor.CompletionRequest) {
		a.requestLanguageCompletions(document, request, nil)
	})
	document.state.RenderCompletions = func(panel ui.Element, menu *editor.CompletionMenu) {
		a.renderLanguageCompletions(panel, menu, document)
	}
	if !strings.EqualFold(filepath.Ext(document.path), ".go") && !a.isAdditionalLanguageServerPath(document.path) {
		// No language server reads this file, but its lines still have a
		// history in the repository.
		document.state.ContextMenu = safeEvent(func(menu *ui.Menu) {
			menu.Separator()
			a.codeDocumentRepositoryMenu(menu, document)
		})
		return
	}
	// Force the first rendered frame to request document-wide features even
	// when a new Buffer's version is zero.
	document.symbolVersion = ^uint64(0)
	document.inlayVersion = ^uint64(0)
	document.semanticVersion = ^uint64(0)
	document.state.OnHover = safeEvent(func(request editor.HoverRequest) {
		if strings.EqualFold(filepath.Ext(document.path), ".go") {
			a.requestGoLanguageHover(document, request)
		} else {
			a.requestAdditionalLanguageHover(document, request)
		}
	})
	document.state.RenderHover = func(panel ui.Element, hover *editor.HoverCard) {
		a.renderLanguageHover(panel, hover, document)
	}
	document.state.OnDefinition = safeEvent(func(offset int) {
		if strings.EqualFold(filepath.Ext(document.path), ".go") {
			a.requestGoLanguageDefinition(document, offset)
		} else {
			a.requestAdditionalLanguageDefinition(document, offset)
		}
	})
	document.state.OnSignatureHelp = safeEvent(func(editor.SignatureHelpRequest) { a.requestLanguageSignature(document) })
	document.state.RenderSignature = func(panel ui.Element, card *editor.SignatureCard) {
		renderLanguageSignature(panel, card, document)
	}
	document.state.OnRename = safeEvent(func(editor.RenameRequest) { a.openLanguageRename(document) })
	document.state.OnCodeActions = safeEvent(func(editor.CodeActionRequest) { a.requestLanguageCodeActions(document) })
	document.state.ContextMenu = safeEvent(func(menu *ui.Menu) {
		a.codeDocumentContextMenu(menu, document)
	})
	document.state.OnInput = safeEventBool(func(event editor.InputEvent) bool {
		a.followLanguageCompletions(document)
		if event.Kind != editor.InputKeyDown {
			return false
		}
		if event.Key == ui.KeyEscape && event.Mods == 0 {
			// The editor closes the card itself.
			document.signature, document.signatureWanted = languageSignatureCard{}, false
			// Nor may a slower server's answer bring the list back.
			document.completionSeq++
		}
		return false
	})
}

func languageServerPositionAt(text string, offset int) languageServerPosition {
	offset = max(0, min(len(text), offset))
	lineStart := strings.LastIndexByte(text[:offset], '\n') + 1
	return languageServerPosition{
		Line:      strings.Count(text[:lineStart], "\n"),
		Character: len(utf16.Encode([]rune(text[lineStart:offset]))),
	}
}

func languageServerOffsetAt(text string, position languageServerPosition) int {
	if position.Line < 0 || position.Character < 0 {
		return 0
	}
	start := 0
	for range position.Line {
		next := strings.IndexByte(text[start:], '\n')
		if next < 0 {
			return len(text)
		}
		start += next + 1
	}
	lineEnd := strings.IndexByte(text[start:], '\n')
	if lineEnd < 0 {
		lineEnd = len(text) - start
	}
	line := text[start : start+lineEnd]
	return start + languageServerUTF16ColumnToByte(line, position.Character)
}

func languageServerUTF16ColumnToByte(line string, character int) int {
	if character <= 0 {
		return 0
	}
	units, offset := 0, 0
	for offset < len(line) {
		r, size := utf8.DecodeRuneInString(line[offset:])
		width := 1
		if r > 0xffff {
			width = 2
		}
		if units+width > character {
			break
		}
		units += width
		offset += size
	}
	return offset
}

func languageServerWordRange(text string, offset int) (int, int) {
	offset = max(0, min(len(text), offset))
	start, end := offset, offset
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			break
		}
		start -= size
	}
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			break
		}
		end += size
	}
	return start, end
}

func (a *app) goLanguageRequest(document *codeDocument, requestSequence *uint64, offset int, method string,
	result func(json.RawMessage, error, string, uint64) bool) {
	connection := a.lsp.goServer
	if connection == nil || document == nil || document.state == nil || document.state.Buffer == nil ||
		a.code.documents[document.path] != document {
		return
	}
	a.syncGoLanguageServerDocument(document.path, document)
	text := document.state.Buffer.String()
	version := document.state.Buffer.Version()
	sequence, request := document.beginLanguageRequest(requestSequence)
	params := languageServerTextPosition{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(text, offset),
	}
	request.send(connection, method, params, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			if a.lsp.goServer != connection || a.code.documents[document.path] != document ||
				document.state == nil || document.state.Buffer == nil ||
				*requestSequence != sequence || document.state.Buffer.Version() != version {
				return false
			}
			changed := false
			if err != nil && !isLanguageServerContentModified(err) && !isLanguageServerRequestTimeout(err) {
				previous := a.lsp.goError
				a.reportGoLanguageServerError(err.Error())
				changed = previous != a.lsp.goError
			}
			resultChanged := result(raw, err, text, version)
			return changed || resultChanged
		})
	})
}

func (a *app) requestGoLanguageHover(document *codeDocument, request editor.HoverRequest) {
	if document != nil {
		// Only the newest hover request may occupy the native editor card.
		document.hoverSeq++
	}
	a.goLanguageRequest(document, &document.hoverSeq, request.Offset, "textDocument/hover", func(raw json.RawMessage, err error, text string, _ uint64) bool {
		// Never replace a newer blame card with a late LSP response.
		if a.codeBlameHover.open && a.codeBlameHover.source == document {
			return false
		}
		if err != nil || a.workspaceTab != sectionCode || !a.codeInColumn(document) {
			return false
		}
		content, hoverRange, ok := parseLanguageServerHover(raw)
		if !ok || strings.TrimSpace(content) == "" {
			return false
		}
		start, end := languageServerWordRange(text, request.Offset)
		if hoverRange != nil {
			start = languageServerOffsetAt(text, hoverRange.Start)
			end = languageServerOffsetAt(text, hoverRange.End)
		}
		showLanguageServerHover(document, start, end, content, a.syntaxTheme())
		return true
	})
}

func languageServerHoverCodeBlock(content string) (string, *editor.Language, bool) {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) < 2 {
		return "", nil, false
	}
	opening := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(opening, "```") || strings.TrimSpace(lines[len(lines)-1]) != "```" {
		return "", nil, false
	}
	for _, line := range lines[1 : len(lines)-1] {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return "", nil, false
		}
	}
	info := strings.Fields(strings.TrimSpace(strings.TrimPrefix(opening, "```")))
	if len(info) == 0 {
		return "", nil, false
	}
	language := editor.LanguageNamed(info[0])
	if language == nil {
		return "", nil, false
	}
	return strings.Join(lines[1:len(lines)-1], "\n"), language, true
}

func languageServerHoverWithoutFences(content string) string {
	lines := strings.Split(content, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func showLanguageServerHover(document *codeDocument, start, end int, content string, theme *editor.Theme) {
	raw := content
	language := editor.LanguageNamed("markdown")
	if code, codeLanguage, ok := languageServerHoverCodeBlock(content); ok {
		content, language = code, codeLanguage
	} else {
		// Mixed Markdown hovers are rendered as one buffer. Remove their fence
		// delimiters instead of exposing Markdown source such as ```xml while
		// retaining the code and prose inside the blocks.
		content = languageServerHoverWithoutFences(content)
	}
	document.hoverState = newHoverState(content, language, theme)
	document.hoverBlocks = hoverBlocksFor(raw, theme)
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	scrollToTop(document.hoverScroll)
	document.state.ShowHover(start, end, content, nil)
}

func (a *app) renderLanguageHover(panel ui.Element, hover *editor.HoverCard, document *codeDocument) {
	theme := ui.Untrack(ui.Current().Theme)
	codeTheme := hover.Theme()
	panel.Style(s.Padding(theme.Space(2)), s.MaxWidth(theme.Space(120))).Selectable()
	panel.Children(func() {
		scroll := ui.ScrollView().Style(s.MaxHeight(theme.Space(100)))
		scroll.TrackScroll(lazyScroll(&document.hoverScroll))
		scroll.Children(func() {
			ui.Column().Style(s.Gap(theme.Space(1.5))).Children(func() {
				for _, diagnostic := range hover.Diagnostics() {
					for _, detail := range document.languageDiagnosticDetailsOf(diagnostic) {
						a.languageDiagnosticCard(document, detail, codeTheme, hover.Font().Family)
						ui.Divider()
					}
				}
				if state := document.hoverState; state != nil && state.Buffer != nil && state.Buffer.String() == hover.Text() {
					if len(document.hoverBlocks) > 0 {
						for _, block := range document.hoverBlocks {
							if block.divider {
								ui.Divider()
							} else {
								editor.View(block.state).Style(s.Width(theme.Space(110)))
							}
						}
					} else {
						editor.View(state).Style(s.Width(theme.Space(110)))
					}
				} else if text := hover.Text(); text != "" {
					ui.Text(text).Style(s.Font(hover.Font().Family), s.FontSize(hover.Font().Size), s.TextColor(codeTheme.Text))
				}
				hover.Content()
			})
		})
	})
}

func parseLanguageServerHover(raw json.RawMessage) (string, *languageServerRange, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil, false
	}
	var hover struct {
		Contents json.RawMessage      `json:"contents"`
		Range    *languageServerRange `json:"range"`
	}
	if json.Unmarshal(raw, &hover) != nil {
		return "", nil, false
	}
	return languageServerMarkupText(hover.Contents), hover.Range, true
}

func languageServerMarkupText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var marked struct {
		Kind     string `json:"kind"`
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	if json.Unmarshal(raw, &marked) == nil && marked.Value != "" {
		if marked.Language != "" {
			return "```" + marked.Language + "\n" + marked.Value + "\n```"
		}
		return marked.Value
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) == nil {
		texts := make([]string, 0, len(parts))
		for _, part := range parts {
			if value := languageServerMarkupText(part); value != "" {
				texts = append(texts, value)
			}
		}
		return strings.Join(texts, "\n\n")
	}
	return ""
}

func (a *app) requestGoLanguageDefinition(document *codeDocument, offset int) {
	source := a.currentCodeNavigationLocation()
	a.goLanguageRequest(document, &document.definitionSeq, offset, "textDocument/definition", func(raw json.RawMessage, err error, _ string, _ uint64) bool {
		if err != nil {
			return false
		}
		location, ok := firstLanguageServerLocation(raw)
		if !ok {
			return false
		}
		return a.openLanguageServerDefinition(source, location)
	})
}

func (a *app) openLanguageServerDefinition(source codeNavigationLocation, location languageServerLocation) bool {
	name, ok := languageServerFilePath(location.URI)
	if !ok {
		return false
	}
	a.recordEditorJump(source)
	a.code.navigating = true
	defer func() { a.code.navigating = false }()
	if path, inside := languageServerPathWithinRepository(a.snapshot.Root, name); inside {
		a.openCodeLanguageServerLocation(path, location.Range.Start)
	} else {
		a.openExternalCodeLanguageServerLocation(name, location.Range.Start)
	}
	return true
}

func firstLanguageServerLocation(raw json.RawMessage) (languageServerLocation, bool) {
	locations := languageServerLocations(raw)
	if len(locations) == 0 {
		return languageServerLocation{}, false
	}
	return locations[0], true
}

func languageServerRepositoryPath(root, uri string) (string, bool) {
	name, ok := languageServerFilePath(uri)
	if !ok {
		return "", false
	}
	return languageServerPathWithinRepository(root, name)
}

func languageServerFilePath(uri string) (string, bool) {
	if name, ok := languageServerClassFilePath(uri); ok {
		return name, true
	}
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return "", false
	}
	name := filepath.FromSlash(parsed.Path)
	if runtime.GOOS == "windows" && len(name) >= 3 && (name[0] == '\\' || name[0] == '/') && name[2] == ':' {
		name = name[1:]
	}
	return filepath.Clean(name), filepath.IsAbs(name) || strings.HasPrefix(parsed.Path, "/")
}

func languageServerPathWithinRepository(root, name string) (string, bool) {
	rootSlash := strings.TrimRight(filepath.ToSlash(filepath.Clean(root)), "/")
	nameSlash := filepath.ToSlash(filepath.Clean(name))
	compareRoot, compareName := rootSlash, nameSlash
	if runtime.GOOS == "windows" {
		compareRoot, compareName = strings.ToLower(compareRoot), strings.ToLower(compareName)
	}
	if strings.HasPrefix(compareName, compareRoot+"/") {
		relative := strings.TrimPrefix(nameSlash[len(rootSlash):], "/")
		return relative, validCodeRelativePath(relative)
	}
	relative, err := filepath.Rel(root, name)
	if err != nil {
		return "", false
	}
	relative = filepath.ToSlash(relative)
	return relative, validCodeRelativePath(relative)
}

func (a *app) openCodeLanguageServerLocation(path string, position languageServerPosition) {
	a.openCodeLocation(path, 0, 0)
	document := a.code.documents[path]
	if document == nil {
		return
	}
	document.pendingLine = position.Line + 1
	document.pendingColumn = position.Character
	document.pendingUTF16 = true
	a.revealCodeLine(document)
}

func (a *app) openExternalCodeLanguageServerLocation(name string, position languageServerPosition) {
	name = filepath.Clean(name)
	if a.location.IsRemote() {
		name = filepath.ToSlash(name)
	}
	if !a.absoluteCodePath(name) || editor.LanguageFor(name) == nil {
		return
	}
	a.openCodeDocumentLocation(name, name, true, 0, 0, false)
	document := a.code.documents[name]
	if document == nil {
		return
	}
	document.pendingLine = position.Line + 1
	document.pendingColumn = position.Character
	document.pendingUTF16 = true
	a.revealCodeLine(document)
}

func (a *app) currentCodeNavigationLocation() codeNavigationLocation {
	document := a.activeCodeDocument()
	if document == nil || document.state == nil {
		return codeNavigationLocation{}
	}
	position := document.state.CursorPos()
	return codeNavigationLocation{path: document.path, line: position.Line + 1, column: position.Col, columnID: a.code.id, scroll: document.state.ScrollY()}
}

func (a *app) recordEditorJump(source codeNavigationLocation) {
	if source.path == "" {
		return
	}
	stack := a.code.back
	if len(stack) == 0 || stack[len(stack)-1] != source {
		stack = append(stack, source)
	}
	a.code.back = stack[max(0, len(stack)-200):]
	a.code.forward = nil
}

func (a *app) navigateCodeHistory(back bool) {
	a.code.navigating = true
	defer func() { a.code.navigating = false }()
	from, to := &a.code.forward, &a.code.back
	if back {
		from, to = &a.code.back, &a.code.forward
	}
	if len(*from) == 0 {
		return
	}
	current := a.currentCodeNavigationLocation()
	target := (*from)[len(*from)-1]
	if i := a.code.columnIndex(target.columnID); i >= 0 && slices.Contains(a.code.columnAt(i).tabs, target.path) {
		a.code.setFocus(i)
		a.adoptFocusedCodeView()
	}
	defer func() {
		if d := a.code.documents[target.path]; d != nil && d.state != nil {
			if d.loaded {
				d.state.SetScrollY(target.scroll)
			} else {
				d.pendingScroll = &target.scroll
			}
		}
	}()
	*from = (*from)[:len(*from)-1]
	if current.path != "" {
		*to = append(*to, current)
	}
	if isScratchCodePath(target.path) {
		// A new file that was closed since is gone for good.
		if document := a.code.documents[target.path]; document != nil {
			a.openCodeDocumentLocation(target.path, document.diskPath, false, target.line, target.column, false)
		}
	} else if a.absoluteCodePath(target.path) {
		a.openCodeDocumentLocation(target.path, target.path, true, target.line, target.column, false)
	} else {
		a.openCodeLocation(target.path, target.line, target.column)
	}
}

func (a *app) requestGoLanguageCompletions(document *codeDocument, request editor.CompletionRequest) {
	connection := a.lsp.goServer
	a.goLanguageRequest(document, &document.completionSeq, request.Offset, "textDocument/completion", func(raw json.RawMessage, err error, text string, _ uint64) bool {
		return err == nil && a.showLanguageCompletions(document, connection, request, raw, text)
	})
}

func parseLanguageServerCompletions(raw json.RawMessage) []editor.Completion {
	var values []struct {
		Label            string          `json:"label"`
		Detail           string          `json:"detail"`
		Kind             int             `json:"kind"`
		InsertText       string          `json:"insertText"`
		InsertTextFormat int             `json:"insertTextFormat"`
		InsertTextMode   int             `json:"insertTextMode"`
		FilterText       string          `json:"filterText"`
		Documentation    json.RawMessage `json:"documentation"`
		TextEdit         *struct {
			NewText string `json:"newText"`
		} `json:"textEdit"`
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '{' {
		var list struct {
			Items json.RawMessage `json:"items"`
		}
		if json.Unmarshal(raw, &list) != nil {
			return nil
		}
		raw = list.Items
	}
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	items := make([]editor.Completion, 0, len(values))
	for _, value := range values {
		item := editor.Completion{
			Label: value.Label, Detail: value.Detail, Insert: value.InsertText,
			FilterText: value.FilterText, Documentation: languageServerMarkupText(value.Documentation),
			Kind: languageServerCompletionKind(value.Kind),
		}
		if value.TextEdit != nil {
			item.Insert = value.TextEdit.NewText
		}
		if value.InsertTextFormat == 2 {
			if snippet, err := editor.ParseSnippet(item.Insert); err == nil {
				// Mode 1 is text to insert as it is.
				if item.Snippet = snippet; value.InsertTextMode != 1 {
					item.Snippet = snippet.Indented()
				}
				item.Kind = editor.CompletionSnippet
			}
		}
		items = append(items, item)
	}
	return items
}

func languageServerCompletionKind(kind int) editor.CompletionKind {
	switch kind {
	case 2:
		return editor.CompletionMethod
	case 3, 4:
		return editor.CompletionFunction
	case 5, 10:
		return editor.CompletionField
	case 7, 8, 13, 22:
		return editor.CompletionType
	case 9:
		return editor.CompletionModule
	case 21:
		return editor.CompletionConstant
	case 14:
		return editor.CompletionKeyword
	case 15:
		return editor.CompletionSnippet
	default:
		return editor.CompletionVariable
	}
}

func (a *app) handleGoLanguageServerNotification(sequence uint64, method string, raw json.RawMessage) {
	if method == languageServerRegister || method == languageServerUnregister {
		a.updateChanged(func() bool {
			if sequence == a.lsp.goSeq {
				a.languageServerPatternsChanged(a.lsp.goServer)
			}
			return false
		})
		return
	}
	if method == languageServerInlayHintRefresh {
		a.updateChanged(func() bool {
			if sequence != a.lsp.goSeq {
				return false
			}
			profile, _ := languageServerProfileByID(goLanguageServerID)
			return a.invalidateLanguageServerInlays(profile)
		})
		return
	}
	if method == "window/showMessage" {
		var message struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &message) != nil || !languageServerWorkspaceError(message.Type, message.Message) {
			return
		}
		a.updateChanged(func() bool {
			if sequence != a.lsp.goSeq {
				return false
			}
			detail := strings.TrimSpace(message.Message)
			if strings.Contains(strings.ToLower(detail), "invalid go version") {
				detail += ". Update gopls or select a newer gopls executable in Settings."
			}
			previous := a.lsp.goError
			a.reportGoLanguageServerError(detail)
			return previous != a.lsp.goError
		})
		return
	}
	if method != "textDocument/publishDiagnostics" {
		return
	}
	a.handleLanguageServerDiagnostics(goLanguageServerID, raw, func() bool { return sequence == a.lsp.goSeq })
}

func (a *app) handleLanguageServerDiagnostics(serverID string, raw json.RawMessage, valid func() bool) {
	var params struct {
		URI         string            `json:"uri"`
		Version     *int64            `json:"version"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return
	}
	a.updateChanged(func() bool {
		if !valid() {
			return false
		}
		path, ok := languageServerDocumentPath(a.snapshot.Root, params.URI)
		document := a.code.documents[path]
		if !ok || document == nil || document.state == nil || document.state.Buffer == nil {
			return false
		}
		version := document.state.Buffer.Version()
		if params.Version != nil && uint64(*params.Version) != version {
			return false
		}
		text := document.state.Buffer.String()
		diagnostics := make([]editor.Diagnostic, 0, len(params.Diagnostics))
		sent := make([]json.RawMessage, 0, len(params.Diagnostics))
		details := make([]languageDiagnosticDetail, 0, len(params.Diagnostics))
		for _, raw := range params.Diagnostics {
			var diagnostic struct {
				Range    languageServerRange `json:"range"`
				Severity int                 `json:"severity"`
				Message  string              `json:"message"`
				Source   string              `json:"source"`
			}
			if json.Unmarshal(raw, &diagnostic) != nil {
				continue
			}
			sent = append(sent, raw)
			diagnostics = append(diagnostics, editor.Diagnostic{
				Start:    languageServerOffsetAt(text, diagnostic.Range.Start),
				End:      languageServerOffsetAt(text, diagnostic.Range.End),
				Severity: languageServerDiagnosticSeverity(diagnostic.Severity),
				Message:  diagnostic.Message, Source: diagnostic.Source,
			})
			details = append(details, parseLanguageDiagnosticDetail(raw, diagnostics[len(diagnostics)-1]))
		}
		// What a server says beyond the message, its code above all, goes back
		// to it with a request for code actions.
		if document.languageDiagnosticsSent == nil {
			document.languageDiagnosticsSent = make(map[string][]json.RawMessage)
		}
		document.languageDiagnosticsSent[serverID] = sent
		if document.languageDiagnosticDetails == nil {
			document.languageDiagnosticDetails = make(map[string][]languageDiagnosticDetail)
		}
		document.languageDiagnosticDetails[serverID] = details
		if slices.Equal(document.languageDiagnostics[serverID], diagnostics) {
			return false
		}
		if document.languageDiagnostics == nil {
			document.languageDiagnostics = make(map[string][]editor.Diagnostic)
		}
		document.languageDiagnostics[serverID] = diagnostics
		a.code.problemsRev++
		merged := mergeLanguageServerDiagnostics(document.languageDiagnostics)
		document.eachView(func(view *editor.State) { view.SetDiagnostics(version, merged) })
		a.syncErrorLens(document)
		return a.codeDocumentShown(document)
	})
}

func languageServerWorkspaceError(messageType int, message string) bool {
	lower := strings.ToLower(message)
	return messageType == 1 || strings.Contains(lower, "invalid go version") ||
		strings.Contains(lower, "errors loading workspace") || strings.Contains(lower, "failed to load workspace")
}

func languageServerDocumentPath(root, uri string) (string, bool) {
	name, ok := languageServerFilePath(uri)
	if !ok {
		return "", false
	}
	if path, inside := languageServerPathWithinRepository(root, name); inside {
		return path, true
	}
	return filepath.Clean(name), filepath.IsAbs(name)
}

func languageServerDiagnosticSeverity(severity int) editor.Severity {
	switch severity {
	case 2:
		return editor.SeverityWarning
	case 3:
		return editor.SeverityInfo
	case 4:
		return editor.SeverityHint
	default:
		return editor.SeverityError
	}
}
