package app

import (
	"bytes"
	"encoding/json"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// jsonEditorState is the editor behind one field of JSON or other code: the field's text stays
// in its own string, and the editor and the string follow each other.
type jsonEditorState struct {
	state *editor.State
}

// jsonEditor is the editor every JSON box uses, so that its text is coloured
// as JSON and can be formatted. text is the field it edits; onChange runs
// after the person changes it.
func (a *app) jsonEditor(text *string, label string, onChange func(), box ...s.Attr) ui.Element {
	return a.codeField(text, "data.json", label, onChange, box...)
}

// codeField is jsonEditor for text of the language that a file of that name has.
func (a *app) codeField(text *string, file, label string, onChange func(), box ...s.Attr) ui.Element {
	if a.jsonEditors == nil {
		a.jsonEditors = map[*string]*jsonEditorState{}
	}
	field := a.jsonEditors[text]
	if field == nil {
		buffer := editor.NewBuffer(*text)
		buffer.SetLanguage(editor.LanguageFor(file))
		field = &jsonEditorState{state: &editor.State{BracketColors: true, Buffer: buffer, SoftWrap: true, LineNumbers: editor.LineNumbersOn, Label: label}}
		a.jsonEditors[text] = field
	}
	state := field.state
	// A text set from outside (a reset, a seed) replaces what the editor shows.
	pull := func() {
		if state.Buffer.String() != *text {
			state.Buffer.Set(*text)
		}
	}
	pull()
	ui.Watch(uiRevision().Get, func(_, _ int) { pull() })
	ui.Watch(func() uint64 {
		state.CursorPos()
		return state.Buffer.Version()
	}, func(version, was uint64) {
		if version == was {
			return
		}
		if now := state.Buffer.String(); now != *text {
			*text = now
			if onChange != nil {
				onChange()
			}
			// Buttons and hints that follow the text read it only on a redraw.
			redraw()
		}
	})
	style := append([]s.Attr{s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.Surface.Alpha(0.55)),
		cornerRadius(8), s.Padding(4)}, box...)
	return ui.Column().Label(label).Style(style...).Children(func() {
		editor.View(state).Label(label).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	})
}

// formatJSONText lays out valid JSON with two-space indents; text that is not
// valid JSON is left as it is, so a half-written box is never rewritten.
func formatJSONText(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return text, false
	}
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(trimmed), "", "  "); err != nil {
		return text, false
	}
	return out.String(), out.String() != text
}

// jsonFormatButton formats the field's text in place: an icon button for the
// left end of the dialog's footer.
func (a *app) jsonFormatButton(text *string) {
	iconButton("Format JSON", "Lay the JSON out with indents; text that is not valid JSON stays as it is", formatIcon, nil, func() {
		if formatted, ok := formatJSONText(*text); ok {
			*text = formatted
			if field := a.jsonEditors[text]; field != nil {
				field.state.Buffer.Set(formatted)
			}
		}
	})
}
