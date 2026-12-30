package app

import (
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	maxEditorSnippetPrefix = 64 // the longest the editor expands
	maxEditorRulers        = 8
	maxEditorRulerColumn   = 1000
	// editorSnippetPart names the user's snippets among the answers a list of
	// completions is made of. No server has this id.
	editorSnippetPart = "\x00snippets"
)

// editorSnippet is a snippet of the user's.
type editorSnippet struct {
	Prefix      string `json:"prefix"`
	Description string `json:"description,omitempty"`
	// Files says which files it is for, as ".go, .ts" or "Dockerfile"; empty,
	// every file.
	Files string `json:"files,omitempty"`
	Body  string `json:"body"`
}

func (e editorSnippet) normalized() editorSnippet {
	e.Prefix, e.Description = strings.TrimSpace(e.Prefix), strings.TrimSpace(e.Description)
	e.Files = strings.Join(editorSnippetFiles(e.Files), ", ")
	e.Body = strings.ReplaceAll(e.Body, "\r\n", "\n")
	return e
}

func editorSnippetFiles(files string) []string {
	return strings.FieldsFunc(files, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

func (e editorSnippet) matches(name string) bool {
	files := editorSnippetFiles(e.Files)
	base := strings.ToLower(path.Base(name))
	return len(files) == 0 || slices.ContainsFunc(files, func(file string) bool {
		file = strings.TrimPrefix(strings.ToLower(file), "*")
		return base == file || strings.HasPrefix(file, ".") && strings.HasSuffix(base, file)
	})
}

// parse checks the snippet and reads its text.
func (e editorSnippet) parse() (*editor.Snippet, error) {
	switch {
	case e.Prefix == "":
		return nil, errors.New(tr("Enter the prefix that is typed to insert the snippet."))
	case strings.ContainsFunc(e.Prefix, unicode.IsSpace):
		return nil, errors.New(tr("A prefix has no spaces."))
	case len(e.Prefix) > maxEditorSnippetPrefix:
		return nil, errors.New(trf("A prefix has at most %d characters.", maxEditorSnippetPrefix))
	case strings.TrimSpace(e.Body) == "":
		return nil, errors.New(tr("Enter the text the snippet inserts."))
	}
	snippet, err := editor.ParseSnippet(e.Body)
	if err != nil {
		return nil, errors.New(tr("The text cannot be read as a snippet. Use $1, ${2:default} and $0, and write a dollar sign before a letter as \\$."))
	}
	return snippet.Indented(), nil
}

func normalizeEditorSnippets(snippets []editorSnippet) []editorSnippet {
	var kept []editorSnippet
	for _, snippet := range snippets {
		if snippet = snippet.normalized(); snippet.Prefix != "" && snippet.Body != "" {
			kept = append(kept, snippet)
		}
	}
	return kept
}

// parsedEditorSnippet reads a snippet once. Those that cannot be read, as one
// written into the settings file, are nil.
func (a *app) parsedEditorSnippet(snippet editorSnippet) *editor.Snippet {
	parsed, known := a.code.snippets[snippet]
	if !known {
		parsed, _ = snippet.parse()
		if a.code.snippets == nil {
			a.code.snippets = make(map[editorSnippet]*editor.Snippet)
		}
		a.code.snippets[snippet] = parsed
	}
	return parsed
}

// applyEditorSnippets has Tab expand the snippets of the document's files. The
// first of two with one prefix is taken.
func (a *app) applyEditorSnippets(document *codeDocument) {
	var byPrefix map[string]*editor.Snippet
	for _, snippet := range a.settings.EditorSnippets {
		parsed := a.parsedEditorSnippet(snippet)
		if parsed == nil || byPrefix[snippet.Prefix] != nil || !snippet.matches(document.path) {
			continue
		}
		if byPrefix == nil {
			byPrefix = make(map[string]*editor.Snippet)
		}
		byPrefix[snippet.Prefix] = parsed
	}
	document.state.Snippets = byPrefix
}

// editorSnippetCompletions are the snippets that begin with the word typed.
func (a *app) editorSnippetCompletions(document *codeDocument, request editor.CompletionRequest) languageCompletionPart {
	part := languageCompletionPart{id: editorSnippetPart}
	if !request.Explicit && (request.Prefix == "" || codeDocumentIsProse(document)) {
		return part
	}
	for _, snippet := range a.settings.EditorSnippets {
		parsed := a.parsedEditorSnippet(snippet)
		if parsed == nil || !snippet.matches(document.path) ||
			!strings.HasPrefix(strings.ToLower(snippet.Prefix), strings.ToLower(request.Prefix)) {
			continue
		}
		part.items = append(part.items, editor.Completion{
			Label: snippet.Prefix, Detail: snippet.Description, Kind: editor.CompletionSnippet,
			Snippet: parsed, Documentation: parsed.Text(),
		})
		part.entries = append(part.entries, &languageCompletion{insert: snippet.Prefix, resolved: true})
	}
	return part
}

// parseEditorRulers reads the columns of "80, 120". What is no column is left
// out: it may still be being typed.
func parseEditorRulers(text string) []int {
	var columns []int
	for _, field := range editorSnippetFiles(text) {
		column, err := strconv.Atoi(field)
		if err == nil && column > 0 && column <= maxEditorRulerColumn && !slices.Contains(columns, column) && len(columns) < maxEditorRulers {
			columns = append(columns, column)
		}
	}
	slices.Sort(columns)
	return columns
}

// editorSnippetForm is the snippet being written in Settings.
type editorSnippetForm struct {
	open  bool
	index int // of the one edited, or -1 for a new one
	value editorSnippet
	err   string
}

func (a *app) openEditorSnippetForm(index int) {
	form := editorSnippetForm{open: true, index: index}
	if index >= 0 && index < len(a.settings.EditorSnippets) {
		form.value = a.settings.EditorSnippets[index]
	} else {
		form.index = -1
	}
	a.settingsUI.snippetForm = form
}

func (a *app) closeEditorSnippetForm() { a.settingsUI.snippetForm = editorSnippetForm{} }

func (a *app) saveEditorSnippet() {
	form := &a.settingsUI.snippetForm
	snippet := form.value.normalized()
	if _, err := snippet.parse(); err != nil {
		form.err = err.Error()
		return
	}
	snippets := slices.Clone(a.settings.EditorSnippets)
	if form.index >= 0 && form.index < len(snippets) {
		snippets[form.index] = snippet
	} else {
		snippets = append(snippets, snippet)
	}
	a.settings.EditorSnippets = snippets
	a.closeEditorSnippetForm()
	a.settingsChanged()
}

func (a *app) deleteEditorSnippet(index int) {
	if index < 0 || index >= len(a.settings.EditorSnippets) {
		return
	}
	a.settings.EditorSnippets = slices.Delete(slices.Clone(a.settings.EditorSnippets), index, index+1)
	// The form's index would be of another snippet now.
	a.closeEditorSnippetForm()
	a.settingsChanged()
}

func (a *app) editorSnippetSettings() {
	settingsChoiceCard("Code snippets", "Type a prefix and press Tab, or choose it in the completion list, to insert its text", func() {
		ui.DynamicOn(live(func() string {
			var key strings.Builder
			for _, snippet := range a.settings.EditorSnippets {
				key.WriteString(snippet.Prefix + "\x00" + snippet.Description + "\x00" + snippet.Files + "\x00" + snippet.Body + "\x01")
			}
			return key.String()
		}), func(string) {
			snippets := a.settings.EditorSnippets
			settingsEntries(len(snippets), "No snippets yet. Add as many as you like.", func(index int) {
				a.editorSnippetRow(index, snippets[index])
			})
		})
		ui.Row().Children(func() {
			iconTextButton("Add snippet", "", plusIcon, false, func() { a.openEditorSnippetForm(-1) })
		})
	})
}

// editorSnippetModal is the dialog that adds or edits one.
func (a *app) editorSnippetModal() {
	form := &a.settingsUI.snippetForm
	a.settingsFormModal(func() bool { return form.open }, func() string {
		if form.index >= 0 {
			return "Edit snippet"
		}
		return "Add snippet"
	}, a.closeEditorSnippetForm, a.editorSnippetEditor)
}

func (a *app) editorSnippetRow(index int, snippet editorSnippet) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(snippet.Prefix).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.Width(130), s.NoShrink(true))
		description := snippet.Description
		if description == "" {
			description, _, _ = strings.Cut(strings.TrimSpace(snippet.Body), "\n")
		}
		ui.Text(description).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		files := snippet.Files
		if files == "" {
			files = tr("All files")
		}
		ui.Text(files).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(150))
		flatIconButton(trf("Edit snippet %s", snippet.Prefix), "Edit", editIcon, 13, 4, nil, func() { a.openEditorSnippetForm(index) })
		flatIconButton(trf("Delete snippet %s", snippet.Prefix), "Delete", trashIcon, 13, 4, nil, func() { a.deleteEditorSnippet(index) })
	})
}

func (a *app) editorSnippetEditor() {
	form := &a.settingsUI.snippetForm
	field := func(value *string, label, hint, placeholder string) ui.Element {
		var element ui.Element
		settingRow(label, hint, func() {
			input := textInput(bind(value))
			input.Placeholder(placeholder)
			element = recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
		})
		return element
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		field(&form.value.Prefix, "Snippet prefix", "What is typed before Tab", "iferr").AutoFocus()
		field(&form.value.Description, "Snippet description", "", "")
		field(&form.value.Files, "Snippet file types", "The extensions or names of the files it is for; empty for every file", ".go, .ts, Dockerfile")
		settingRow("Snippet text", "Tab goes through $1, $2 and on to $0. ${1:name} holds a default.", func() {
			input := textArea(bind(&form.value.Body))
			input.Placeholder("if err != nil {\n\treturn ${1:err}\n}$0")
			input.Lines(4, 12).Style(s.MinHeight(0), s.Grow(1), s.Font(a.settings.BufferFont))
			recordedField(input.Element).Label(tr("Snippet text"))
		})
		fieldProblem(func() string { return a.settingsUI.snippetForm.err })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeEditorSnippetForm))
			navPrimaryButton(tr("Save")).Label(tr("Save snippet")).OnClick(handler(a.saveEditorSnippet))
		})
	})
}

// editorRulerSettings asks for the columns lines are drawn at.
func (a *app) editorRulerSettings() {
	settingRow("Column rulers", "Columns to draw a line at, as 80, 120. Empty for none.", func() {
		input := textInput(bindFunc(func() string { return a.settings.EditorRulers }, func(text string) {
			a.settings.EditorRulers = text
			a.settingsChanged()
		}))
		input.Placeholder("80, 120")
		recordedField(input.Element).Label(tr("Column rulers")).Style(s.Width(160))
	})
}
