package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	s "github.com/egoist/mygo/style"
)

// The language mode of a temporary file, on the status bar, and the list it is
// chosen from, as in VS Code. A file with a suffix is read as its name says.

type codeLanguagePickerState struct {
	open     bool
	document *codeDocument
	query    string
	selected int
	list     listState
}

// codeLanguageChoice is a row of the list: what it is read as, and what
// setCodeDocumentLanguage takes.
type codeLanguageChoice struct{ label, value string }

func (a *app) codeLanguageModeShown() bool {
	if a.workspaceTab != sectionCode {
		return false
	}
	document := a.activeCodeDocument()
	return document != nil && document.loaded && !document.binary && document.state != nil && document.state.Buffer != nil &&
		isScratchCodePath(document.path) && filepath.Ext(codePathLabel(document.path)) == ""
}

func codeLanguageModeName(document *codeDocument) string {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return ""
	}
	if language := document.state.Buffer.Language(); language != nil {
		return language.Name
	}
	return tr(plainTextLanguage)
}

func (a *app) codeLanguageModeButton() {
	name := live(func() string { return codeLanguageModeName(a.activeCodeDocument()) })
	button := navButtonBase().Style(s.Padding(2, 7), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("Select Language Mode")).Tooltip(tr("Select Language Mode")).
		OnClick(handler(a.openCodeLanguagePicker))
	button.Children(func() {
		ui.Text(name).Style(s.SingleLine(true), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
	})
}

func (a *app) openCodeLanguagePicker() {
	document := a.activeCodeDocument()
	if document == nil {
		return
	}
	a.code.languagePicker = codeLanguagePickerState{open: true, document: document}
	a.code.languagePicker.list.Selected = &a.code.languagePicker.selected
	// It opens on the language the file has, as VS Code does.
	current := codeLanguageModeName(document)
	if index := slices.IndexFunc(codeLanguageChoices(""), func(c codeLanguageChoice) bool { return c.label == current }); index >= 0 {
		a.code.languagePicker.selected = index
		a.code.languagePicker.list.ScrollTo(index, s.Center)
	}
	redraw()
}

func (a *app) closeCodeLanguagePicker() {
	a.code.languagePicker = codeLanguagePickerState{}
	redraw()
}

// codeLanguageChoices are the languages the query leaves: going by the file's
// name first, then plain text and the rest by name.
func codeLanguageChoices(query string) []codeLanguageChoice {
	choices := []codeLanguageChoice{{label: tr("Auto Detect")}}
	languages := []codeLanguageChoice{{tr(plainTextLanguage), plainTextLanguage}}
	for _, language := range editor.Languages() {
		languages = append(languages, codeLanguageChoice{language.Name, language.Name})
	}
	slices.SortFunc(languages, func(a, b codeLanguageChoice) int {
		return strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label))
	})
	choices = append(choices, languages...)
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return choices
	}
	return slices.DeleteFunc(choices, func(choice codeLanguageChoice) bool {
		return !strings.Contains(strings.ToLower(choice.label), query)
	})
}

func (a *app) chooseCodeLanguage(value string) {
	document := a.code.languagePicker.document
	a.closeCodeLanguagePicker()
	if document != nil && a.code.documents[document.path] == document {
		a.setCodeDocumentLanguage(document, value)
		a.focusPane("code-editor")
	}
}

func (a *app) codeLanguagePickerView() {
	modalOverlay(func() bool { return a.code.languagePicker.open }, func() {
		picker := &a.code.languagePicker
		choices := func() []codeLanguageChoice { return codeLanguageChoices(picker.query) }
		dismiss := handler(a.closeCodeLanguagePicker)
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Select Language Mode")).Style(s.Width(440), s.MaxWidth(s.Percent(92)),
				s.Height(460), s.MaxHeight(s.Percent(82)), s.Padding(12), s.Gap(8), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(safeEvent0(dismiss))
			panel.Children(func() {
				input := searchField(bind(&picker.query))
				input.Placeholder(tr("Select Language Mode"))
				input.OnTextKey(safeEventBool(func(key ui.TextKey) bool {
					rows := choices()
					if len(rows) == 0 || key.Mods != 0 {
						return false
					}
					selected := max(0, min(picker.selected, len(rows)-1))
					switch key.Key {
					case ui.KeyDown:
						selected = min(selected+1, len(rows)-1)
					case ui.KeyUp:
						selected = max(selected-1, 0)
					case ui.KeyEnter:
						a.chooseCodeLanguage(rows[selected].value)
						return true
					default:
						return false
					}
					picker.selected = selected
					picker.list.ScrollIntoView(selected)
					redraw()
					return true
				}))
				recordedField(input.Element).Label(tr("Search languages")).AutoFocus().Style(s.Width(s.Fill))
				// A new search starts at its first match.
				ui.Watch(func() string { trackUI(); return picker.query }, func(query, previous string) {
					if query != previous {
						picker.selected = 0
						picker.list.Choose(0)
					}
				})
				list := appList(&picker.list, choices, func(choice codeLanguageChoice) string { return choice.label },
					func(choice codeLanguageChoice, _ ui.ListRow) {
						// The row takes the click itself: the chosen row is not
						// chosen anew by one.
						line := ui.Row().Style(s.Width(s.Fill), s.Padding(5, 10), s.Align(s.Center)).
							Label(tr("Language") + " " + choice.label).
							OnClick(handler(func() { a.chooseCodeLanguage(choice.value) }))
						line.Children(func() { ui.Text(choice.label).Style(s.SingleLine(true)) })
					})
				list.Style(s.Grow(1), s.MinHeight(0))
			})
		})
	})
}
