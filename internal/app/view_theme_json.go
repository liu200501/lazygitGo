package app

import (
	"encoding/json"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"io"
	"maps"
	"slices"
	"strings"
)

const (
	themeEditorVisual = iota
	themeEditorJSONMode
)

type themeJSONDraft struct {
	text    string
	source  string
	problem string
	preview *namedCustomTheme
}

// seedThemeJSON follows visual edits while the JSON is untouched. Pasted
// changes survive switching modes until the user saves or discards them.
func (a *app) seedThemeJSON() {
	draft := &a.settingsUI.themeEditorJSON
	if draft.text != draft.source {
		return
	}
	data, _ := json.MarshalIndent(a.editedTheme(), "", "  ")
	source := string(data)
	if source != draft.source {
		*draft = themeJSONDraft{text: source, source: source}
	}
}

func (a *app) validateThemeJSON(text string) (namedCustomTheme, string) {
	var theme namedCustomTheme
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&theme); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return namedCustomTheme{}, tr("Enter valid theme JSON with name, base, and colors.")
	}
	theme.Name = strings.TrimSpace(theme.Name)
	if problem := a.themeNameProblem(theme.Name, a.settingsUI.themeEditorIndex); problem != "" {
		return namedCustomTheme{}, problem
	}
	if theme.Base != "light" && theme.Base != "dark" {
		return namedCustomTheme{}, tr("Base must be “light” or “dark”.")
	}
	if len(theme.Colors) == 0 {
		return namedCustomTheme{}, tr("Provide at least one theme color.")
	}
	for _, key := range slices.Sorted(maps.Keys(theme.Colors)) {
		if themeColorFieldIndex(key) < 0 {
			return namedCustomTheme{}, trf("Unknown theme color %q.", key)
		}
		color, ok := parseCustomAccent(strings.TrimSpace(theme.Colors[key]))
		if !ok {
			return namedCustomTheme{}, trf("Color %q must use #RRGGBB.", key)
		}
		theme.Colors[key] = formatCustomAccent(color)
	}
	for _, key := range slices.Sorted(maps.Keys(theme.Syntax)) {
		if syntaxFieldIndex(key) < 0 {
			return namedCustomTheme{}, trf("Unknown code color %q.", key)
		}
		color, ok := parseCustomAccent(strings.TrimSpace(theme.Syntax[key]))
		if !ok {
			return namedCustomTheme{}, trf("Color %q must use #RRGGBB.", key)
		}
		theme.Syntax[key] = formatCustomAccent(color)
	}
	for _, key := range slices.Sorted(maps.Keys(theme.Terminal)) {
		if terminalColorFieldIndex(key) < 0 {
			return namedCustomTheme{}, trf("Unknown terminal color %q.", key)
		}
		color, ok := parseCustomAccent(strings.TrimSpace(theme.Terminal[key]))
		if !ok {
			return namedCustomTheme{}, trf("Color %q must use #RRGGBB.", key)
		}
		theme.Terminal[key] = formatCustomAccent(color)
	}
	return theme, ""
}

func (a *app) applyThemeJSON(save bool) {
	draft := &a.settingsUI.themeEditorJSON
	theme, problem := a.validateThemeJSON(draft.text)
	draft.problem = problem
	if problem != "" {
		return
	}
	if !save {
		draft.preview = &theme
		return
	}
	*a.editedTheme() = theme
	a.settingsUI.themeEditorName = theme.Name
	a.settingsUI.themeEditorNameErr = ""
	a.useCustomTheme()
	*draft = themeJSONDraft{}
	a.seedThemeJSON()
}

func (a *app) themeEditorJSONView() {
	draft := &a.settingsUI.themeEditorJSON
	if draft.source == "" {
		a.seedThemeJSON()
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill), s.Gap(8)).Children(func() {
		a.themeEditorNamePicker()
		a.jsonEditor(&draft.text, tr("Theme JSON"), func() { draft.problem = "" }, s.Grow(1), s.MinHeight(0))
		ui.Show(live(func() bool { return draft.problem != "" }), func() {
			ui.Text(live(func() string { return draft.problem })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			a.jsonFormatButton(&draft.text)
			navButton(tr("Apply")).OnClick(handler(func() { a.applyThemeJSON(false) }))
			navPrimaryButton(tr("Save")).Label(tr("Save theme")).OnClick(handler(func() { a.applyThemeJSON(true) }))
			navButton(tr("Discard")).Disabled(live(func() bool { return draft.text == draft.source && draft.preview == nil })).
				OnClick(handler(func() {
					*draft = themeJSONDraft{}
					a.seedThemeJSON()
				}))
		})
	})
}
