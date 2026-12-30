package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editorShortcutColumnWidth leaves room for the icon, spacing and the full
// recording prompt at the default theme size without wrapping it.
const editorShortcutColumnWidth = 168

func editorShortcutRecordLabel(action editorShortcutAction, slot int) string {
	if slot == 0 {
		return trf("Record primary shortcut for %s", tr(action.label))
	}
	return trf("Record secondary shortcut for %s", tr(action.label))
}

func (a *app) beginEditorShortcutRecording(action editorShortcutAction, slot int) {
	a.code.shortcutRecording = action.id
	a.code.shortcutSlot = slot
	a.code.shortcutFirst = editor.Binding{}
	a.code.shortcutError = ""
}

func (a *app) stopEditorShortcutRecording() {
	a.code.shortcutRecording = ""
	a.code.shortcutError = ""
}

func (a *app) setEditorShortcutBinding(action editorShortcutAction, slot int, binding *editor.Binding) {
	draft := cloneEditorShortcutOverrides(a.settings.EditorKeyBindings)
	if draft == nil {
		draft = make(map[string][]string)
	}
	_, customized := draft[action.id]
	raw := append([]string{}, draft[action.id]...)
	if !customized {
		raw = nil
		for _, fallback := range editorShortcutDefaults(action) {
			if text := editorShortcutChord(fallback); text != "" {
				raw = append(raw, text)
			}
		}
	}
	for len(raw) <= slot {
		raw = append(raw, "")
	}
	if binding == nil {
		raw = append(raw[:slot], raw[slot+1:]...)
	} else {
		text := editorShortcutChord(*binding)
		if text == "" {
			a.code.shortcutError = tr("This key cannot be used as a shortcut")
			return
		}
		previous := raw[slot]
		raw[slot] = text
		// Assigning an existing alternative to the other slot swaps the
		// bindings instead of duplicating or losing either alternative.
		for other := range raw {
			if other != slot && raw[other] == text && previous != "" {
				raw[other] = previous
				break
			}
		}
	}
	draft[action.id] = raw
	resolution := resolveEditorShortcutOverrides(draft)
	if resolution.issue != nil {
		a.code.shortcutError = resolution.issue.Error()
		return
	}
	a.code.shortcutRecording = ""
	a.code.shortcutError = ""
	a.settings.EditorKeyBindings = draft
	a.settingsChanged()
}

func (a *app) resetEditorShortcut(action editorShortcutAction) {
	draft := cloneEditorShortcutOverrides(a.settings.EditorKeyBindings)
	delete(draft, action.id)
	if resolution := resolveEditorShortcutOverrides(draft); resolution.issue != nil {
		a.code.shortcutError = resolution.issue.Error()
		return
	}
	a.settings.EditorKeyBindings = draft
	a.stopEditorShortcutRecording()
	a.settingsChanged()
}

func (a *app) restoreEditorShortcutDefaults() {
	a.settings.EditorKeyBindings = nil
	a.stopEditorShortcutRecording()
	a.settingsChanged()
}

func (a *app) editorShortcutCaptureEvent(action editorShortcutAction, slot int, event ui.InputEvent) bool {
	if a.code.shortcutRecording != action.id || a.code.shortcutSlot != slot {
		return false
	}
	if event.Kind == ui.InputText || event.Kind == ui.InputCompose || event.Kind == ui.InputCommand {
		return true
	}
	if event.Kind != ui.InputKeyDown {
		return false
	}
	if event.Repeat {
		return true
	}
	key := event.Key
	if key == ui.KeyUnknown {
		key = event.Physical
	}
	if key == ui.KeyUnknown {
		return true
	}
	if key == ui.KeyEscape && event.Mods == 0 {
		a.stopEditorShortcutRecording()
		return true
	}
	if key == ui.KeyTab && event.Mods == 0 {
		a.stopEditorShortcutRecording()
		return false
	}
	if key == ui.KeyBackspace && event.Mods == 0 {
		a.setEditorShortcutBinding(action, slot, nil)
		return true
	}
	if key == ui.KeyEnter && event.Mods == 0 {
		return true
	}
	if first := a.code.shortcutFirst; first.Key != 0 {
		// The second key of a shortcut of two.
		a.code.shortcutFirst = editor.Binding{}
		first.ThenMods, first.ThenKey = event.Mods, key
		a.setEditorShortcutBinding(action, slot, &first)
		return true
	}
	binding, err := parseEditorShortcut(editorShortcutChord(editor.Binding{Mods: event.Mods, Key: key}))
	if err == nil && action.command != editor.NoCommand && editorShortcutBeginsChord(binding) {
		a.code.shortcutFirst, a.code.shortcutError = binding, ""
		return true
	}
	if err != nil {
		a.code.shortcutError = err.Error()
		return true
	}
	a.setEditorShortcutBinding(action, slot, &binding)
	return true
}

// editorShortcutBeginsChord reports whether the editor waits for a second key
// after this one, as after Ctrl+K.
func editorShortcutBeginsChord(binding editor.Binding) bool {
	return slices.ContainsFunc(editor.DefaultBindings(), func(b editor.Binding) bool {
		return b.ThenKey != 0 && b.Mods == binding.Mods && b.Key == binding.Key
	})
}

func (a *app) editorShortcutSettings() {
	muted := s.TextColor(s.Palette.TextMuted)
	title := ui.Text(tr("Keyboard shortcuts")).Style(s.FontWeight(s.Bold), smallText(-1))
	revealSetting(title, "Keyboard shortcuts")
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if a.settingsUI.revealShortcuts {
			title.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
			a.settingsUI.revealShortcuts = false
		}
	})
	if a.settingsUI.revealShortcuts {
		title.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
		a.settingsUI.revealShortcuts = false
	}
	mutedNote(tr("Customize shortcuts for the focused code editor. Click a key, then press a new combination."))
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Surface.Alpha(0.55)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 5)) })).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(keyboardIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(tr("Editor key bindings")).Style(s.FontWeight(s.Bold))
				mutedNote(tr("Up to two shortcuts per action"))
			})
			compactTextButton(navButton(tr("Restore defaults"))).
				Label(tr("Restore default editor shortcuts")).Tooltip(tr("Remove all customized editor shortcuts")).
				Disabled(live(func() bool { return len(a.settings.EditorKeyBindings) == 0 })).
				OnClick(handler(a.restoreEditorShortcutDefaults))
		})
		filter := searchField(bind(&a.code.shortcutQuery))
		filter.Placeholder(tr("Filter editor shortcuts"))
		filter.OnChange(handler(func() {
			a.code.shortcutRecording = ""
			a.code.shortcutError = ""
		}))
		recordedField(filter.Element).Label(tr("Filter editor shortcuts")).Style(s.Grow(1))
		ui.DynamicOn(live(func() string {
			if issue := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings).issue; issue != nil {
				return issue.Error()
			}
			return ""
		}), func(issue string) {
			if issue != "" {
				ui.Text(trf("Some stored shortcuts were ignored: %s", issue)).Style(s.TextColor(s.Palette.Warning), smallText(1))
			}
		})
		fieldProblem(func() string { return a.code.shortcutError })
		a.editorShortcutHeader()
		// What the rows show: the filter, the bindings and the slot recording.
		type shown struct {
			query, bindings, recording string
			slot                       int
			first                      editor.Binding
		}
		ui.DynamicOn(live(func() shown {
			return shown{strings.ToLower(strings.TrimSpace(a.code.shortcutQuery)),
				fmt.Sprint(a.settings.EditorKeyBindings), a.code.shortcutRecording, a.code.shortcutSlot, a.code.shortcutFirst}
		}), func(current shown) {
			resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
			visible := 0
			for _, group := range editorShortcutGroups() {
				titled := false
				for _, action := range group.actions {
					if current.query != "" && !strings.Contains(strings.ToLower(tr(action.label)), current.query) {
						continue
					}
					if !titled {
						titled = true
						ui.Text(tr(group.title)).Style(s.FontWeight(s.Bold), smallText(1), muted, s.Padding(8, 2, 2))
					}
					visible++
					a.editorShortcutSettingRow(action, resolution.byID[action.id])
				}
			}
			if visible == 0 {
				ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(22)).Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(20), muted)
					ui.Text(tr("No editor shortcuts match this filter")).Style(muted, s.TextAlign(s.Center))
				})
			}
		})
	})
}

func (a *app) editorShortcutHeader() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 2, 3)).Children(func() {
		muted := []s.Attr{s.TextColor(s.Palette.TextMuted), smallText(2)}
		ui.Text(tr("Action")).Style(muted...).Style(s.Grow(1))
		ui.Text(tr("Primary")).Style(muted...).Style(s.Width(editorShortcutColumnWidth))
		ui.Text(tr("Secondary")).Style(muted...).Style(s.Width(editorShortcutColumnWidth))
		ui.Box().Style(s.Width(24))
	})
}

func (a *app) editorShortcutSettingRow(action editorShortcutAction, bindings []editor.Binding) {
	cell := s.Of(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(3, 2)).Children(func() {
		ui.Text(tr(action.label)).Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		for slot := range 2 {
			bindingText := tr("Not set")
			if slot < len(bindings) {
				bindingText = editorShortcutDisplay(bindings[slot])
			}
			if slot == 1 && len(bindings) == 0 {
				ui.Box().Style(cell)
				continue
			}
			if a.code.shortcutRecording == action.id && a.code.shortcutSlot == slot {
				a.editorShortcutRecorder(action, slot)
				continue
			}
			button := navButtonBase().Style(cell, s.Gap(5), s.Align(s.Center), s.Padding(3, 7), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
				s.Hover(s.Background(s.Palette.SurfaceHover))).
				Label(editorShortcutRecordLabel(action, slot)).Tooltip(tr("Click, then press a shortcut"))
			button.Children(func() {
				ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Text(bindingText).Style(smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.TextAlign(s.End))
			})
			button.OnClick(handler(func() { a.beginEditorShortcutRecording(action, slot) }))
		}
		if _, customized := a.settings.EditorKeyBindings[action.id]; customized {
			flatIconButton(trf("Reset %s shortcuts", tr(action.label)), "Restore this action's default shortcuts", revertIcon, 13, 4, nil, func() {
				a.resetEditorShortcut(action)
			})
		} else {
			ui.Box().Style(s.Width(24), s.Height(24))
		}
	})
}

func (a *app) editorShortcutRecorder(action editorShortcutAction, slot int) {
	input := navButtonBase().Style(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30),
		s.Gap(5), s.Align(s.Center), s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Background(s.Palette.Accent.Alpha(0.09))).
		AutoFocus().Label(editorShortcutRecordLabel(action, slot)).Tooltip(tr("Escape cancels; Backspace clears this shortcut"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		prompt := tr("Press a shortcut")
		if first := a.code.shortcutFirst; first.Key != 0 {
			prompt = trf("%s, then…", editorShortcutDisplay(first))
		}
		ui.Text(prompt).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Grow(1),
			s.SingleLine(true), s.Ellipsis("…"), s.TextAlign(s.End))
	})
	input.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		taken := a.editorShortcutCaptureEvent(action, slot, ui.InputEvent{
			Kind: ui.InputKeyDown, Key: event.Key, Code: event.Code, Physical: event.Physical, Mods: event.Mods, Repeat: event.Repeat,
		})
		redraw()
		return taken
	}))
}
