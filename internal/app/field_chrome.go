package app

import (
	"github.com/egoist/mygo/ui"
)

// Text fields of the app are made through these, so every one takes the
// theme's sunken edge (drawn by the classic themes only) without each site
// asking. A bare input that sits inside a frame of its own is made with
// ui.TextInputBase and is left alone, or it would be framed twice.

func searchField(query *ui.Signal[string]) *ui.TextInputElement {
	field := ui.SearchField(query)
	field.Style(classicBevel(false))
	return field
}

func textInput(value *ui.Signal[string]) *ui.TextInputElement {
	field := ui.TextInput(value)
	field.Style(classicBevel(false))
	return field
}

func textArea(value *ui.Signal[string]) *ui.TextAreaElement {
	field := ui.TextArea(value)
	field.Style(classicBevel(false))
	return field
}

// sunken gives a framed field the theme's sunken edge. It is for the input of a
// combobox, whose element is the frame itself.
func sunken(field ui.Element) ui.Element {
	field.Style(classicBevel(false))
	return field
}

// selectField is a drop-down made through here, so it takes the sunken edge of
// the theme as the text fields do.
func selectField[V ui.ListValue[string]](selected *ui.Signal[string], options V) ui.Element {
	field := ui.Select(selected, options)
	field.Style(classicBevel(false))
	return field
}
