package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// hookFormState is the Hooks page's add and edit form, and the other panels
// it opens above the list.
type hookFormState struct {
	open, gallery, importing, confirmReset, test, prompt bool
	// promptFold shows the AI prompt under the JSON field and the import box.
	promptFold bool
	// galleryEvent is the stage the gallery lists presets for.
	galleryEvent hooks.Event
	// edit is the index of the hook being edited, -1 for a new one.
	edit     int
	id       string
	name     string
	severity hooks.Severity
	enabled  bool
	// stages say, by the order of hooks.Events, where the hook runs.
	stages   [3]bool
	branches string
	remotes  string
	rules    []*hookRuleDraft

	// jsonMode shows the hook as JSON in place of the fields.
	jsonMode bool
	jsonText string

	importText string
	err        string
}

// The ways a rule can test what it reads.
const (
	matchNone    = "none"
	matchRegex   = "regex"
	matchGlob    = "glob"
	matchWords   = "words"
	matchExpr    = "expr"
	matchCommand = "command"
)

var hookMatchers = []string{matchNone, matchRegex, matchGlob, matchWords, matchExpr, matchCommand}

// hookRuleDraft is a rule in the form: text the fields hold.
type hookRuleDraft struct {
	name, message, targets, ifExpr, hint string
	matcher, value, timeout              string
	not                                  bool
	severity                             hooks.Severity
}

func hookMatcherName(m string) string {
	switch m {
	case matchRegex:
		return tr("Regex")
	case matchGlob:
		return tr("Glob")
	case matchWords:
		return tr("Words")
	case matchExpr:
		return tr("Expression")
	case matchCommand:
		return tr("Command")
	}
	return tr("Everything")
}

func draftFromRule(r hooks.Rule) *hookRuleDraft {
	d := &hookRuleDraft{name: r.Name, message: r.Message, targets: strings.Join(r.Targets, ", "), ifExpr: r.If,
		hint: strings.Join(r.Hint, ", "), not: r.Not, severity: r.Severity, matcher: matchNone}
	switch {
	case r.Regex != "":
		d.matcher, d.value = matchRegex, r.Regex
	case len(r.Glob) > 0:
		d.matcher, d.value = matchGlob, strings.Join(r.Glob, ", ")
	case len(r.Words) > 0:
		d.matcher, d.value = matchWords, strings.Join(r.Words, ", ")
	case r.Expr != "":
		d.matcher, d.value = matchExpr, r.Expr
	case r.Command != "":
		d.matcher, d.value = matchCommand, r.Command
	}
	if r.Timeout > 0 {
		d.timeout = strconv.Itoa(r.Timeout)
	}
	return d
}

func (d *hookRuleDraft) rule() (hooks.Rule, error) {
	r := hooks.Rule{Name: strings.TrimSpace(d.name), Message: strings.TrimSpace(d.message), Targets: hooks.List(d.targets),
		If: strings.TrimSpace(d.ifExpr), Hint: hooks.List(d.hint), Not: d.not, Severity: d.severity}
	value := strings.TrimSpace(d.value)
	switch d.matcher {
	case matchRegex:
		r.Regex = value
	case matchGlob:
		r.Glob = hooks.List(value)
	case matchWords:
		r.Words = hooks.List(value)
	case matchExpr:
		r.Expr = value
	case matchCommand:
		r.Command = value
		if text := strings.TrimSpace(d.timeout); text != "" {
			n, err := strconv.Atoi(text)
			if err != nil || n < 1 || n > hooks.MaxCommandTime {
				return r, errors.New(trf("Enter the seconds the command may take, from 1 to %d.", hooks.MaxCommandTime))
			}
			r.Timeout = n
		}
	}
	if d.matcher != matchNone && value == "" {
		return r, fmt.Errorf("%s", tr("A rule needs something to test with: fill in its field, or choose Everything."))
	}
	return r, nil
}

func hookKindName(kind hooks.Kind) string {
	if name := hooks.Template(kind).Name; name != "" {
		return tr(name)
	}
	return string(kind)
}

func hookKindHintFor(_ hooks.Event, kind hooks.Kind) string {
	return tr(hooks.PresetHint(kind))
}

func hookSeverityName(severity hooks.Severity) string {
	switch severity {
	case hooks.Info:
		return tr("Notify")
	case hooks.Block:
		return tr("Block")
	}
	return tr("Ask first")
}

func hookSeverityHint(severity hooks.Severity) string {
	switch severity {
	case hooks.Info:
		return tr("Show what was found and push without asking.")
	case hooks.Block:
		return tr("Stop the push until the hook is turned off or the cause is gone.")
	}
	return tr("Hold the push and ask before it goes on.")
}

func hookOutcomeName(outcome string) string {
	switch outcome {
	case "Passed":
		return tr("Passed")
	case "Noted":
		return tr("Noted")
	case "Asked":
		return tr("Asked")
	case "Blocked":
		return tr("Blocked")
	case "Could not run":
		return tr("Could not run")
	case "Pushed after asking":
		return tr("Pushed after asking")
	case "Committed after asking":
		return tr("Committed after asking")
	case "Continued after asking":
		return tr("Continued after asking")
	}
	return outcome
}

// editableHooks is a copy of the hooks to change, the defaults made the user's
// own at the first change.
func (a *app) editableHooks() []hooks.Hook {
	list := slices.Clone(a.hookList())
	if list == nil {
		list = []hooks.Hook{}
	}
	return list
}

// setHooks keeps a changed list.
func (a *app) setHooks(list []hooks.Hook) {
	a.settings.Hooks = hooks.Normalize(list)
	a.settingsChanged()
}

func (a *app) setHookEnabled(id string, on bool) {
	list := a.editableHooks()
	for i := range list {
		if list[i].ID == id && list[i].Enabled != on {
			list[i].Enabled = on
			a.setHooks(list)
			return
		}
	}
}

func (a *app) removeHook(id string) {
	list := slices.DeleteFunc(a.editableHooks(), func(h hooks.Hook) bool { return h.ID == id })
	a.closeHookForm()
	a.setHooks(list)
}

func (a *app) closeHookForm() {
	a.settingsUI.hookForm = hookFormState{edit: -1}
}

// openHookForm starts the form on the hook at index, or on a new one made from
// the preset of kind for the stage the gallery shows.
func (a *app) openHookForm(index int, kind hooks.Kind) {
	event := a.settingsUI.hookForm.galleryEvent
	if event == "" {
		event = hooks.EventPrePush
	}
	h := hooks.TemplateFor(event, kind)
	list := a.hookList()
	edit := -1
	if index >= 0 && index < len(list) {
		h, edit = list[index], index
	}
	a.settingsUI.hookForm = hookFormFrom(h, edit)
}

// openBlankHook starts the form on a hook with one empty rule, for the stage
// the gallery shows.
func (a *app) openBlankHook() {
	event := a.settingsUI.hookForm.galleryEvent
	if event == "" {
		event = hooks.EventPrePush
	}
	h := hooks.Hook{Name: "My hook", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{event},
		Rules: []hooks.Rule{{Name: "My rule", Targets: []string{hooks.TargetSubject}, Regex: ""}}}
	a.settingsUI.hookForm = hookFormFrom(h, -1)
}

// hookFormFrom is the form holding hook h, which is the one at edit in the list
// or, with -1, a new one.
func hookFormFrom(h hooks.Hook, edit int) hookFormState {
	form := hookFormState{open: true, edit: edit, enabled: h.Enabled, id: h.ID, name: h.Name, severity: h.Severity,
		branches: strings.Join(h.Branches, ", "), remotes: strings.Join(h.Remotes, ", ")}
	for _, e := range h.Stages() {
		if i := slices.Index(hooks.Events, e); i >= 0 {
			form.stages[i] = true
		}
	}
	for _, r := range h.Rules {
		form.rules = append(form.rules, draftFromRule(r))
	}
	return form
}

// hookFromForm is the hook the form describes, and the list it joins. With
// check, a form that does not hold a valid hook says why and gives none.
func (a *app) hookFromForm(check bool) (hooks.Hook, []hooks.Hook, bool) {
	form := &a.settingsUI.hookForm
	list := a.editableHooks()
	h := hooks.Hook{ID: form.id, Name: strings.TrimSpace(form.name), Enabled: form.enabled, Severity: form.severity,
		Branches: hooks.List(form.branches), Remotes: hooks.List(form.remotes)}
	if h.Name == "" {
		h.Name = "My hook"
	}
	h.Name = hooks.UniqueName(list, h.Name, form.edit)
	for i, on := range form.stages {
		if on {
			h.Events = append(h.Events, hooks.Events[i])
		}
	}
	for _, d := range form.rules {
		r, err := d.rule()
		if err != nil && check {
			form.err = err.Error()
			return h, list, false
		}
		h.Rules = append(h.Rules, r)
	}
	if check {
		switch {
		case len(h.Events) == 0:
			form.err = tr("Turn on at least one stage for the hook to run at.")
			return h, list, false
		case len(h.Rules) == 0:
			form.err = tr("A hook needs at least one rule.")
			return h, list, false
		}
		if err := hooks.Validate(h); err != nil {
			form.err = err.Error()
			return h, list, false
		}
	}
	form.err = ""
	return h, list, true
}

func (a *app) submitHookForm() {
	h, list, ok := a.hookFromForm(true)
	if !ok {
		return
	}
	a.saveHook(h, list)
}

// saveHook keeps h in place of the hook being edited, or as a new one.
func (a *app) saveHook(h hooks.Hook, list []hooks.Hook) {
	form := &a.settingsUI.hookForm
	if normal := hooks.Normalize([]hooks.Hook{h}); len(normal) == 1 {
		h = normal[0]
	}
	if form.edit >= 0 && form.edit < len(list) {
		h.ID = list[form.edit].ID
		list[form.edit] = h
	} else {
		taken := map[string]bool{}
		for _, other := range list {
			taken[other.ID] = true
		}
		h.ID = hooks.NewID(taken)
		list = append(list, h)
	}
	a.closeHookForm()
	a.setHooks(list)
}

// parseHooksJSON reads hooks from text: a list, one hook, or an object holding
// a list as hooks. A code fence around it, as an AI often adds, is dropped.
func parseHooksJSON(text string) ([]hooks.Hook, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimPrefix(text, "json")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	text = strings.TrimSpace(text)
	decode := func(into any) error {
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(into); err != nil {
			return err
		}
		if decoder.More() {
			return fmt.Errorf("more than one JSON value")
		}
		return nil
	}
	var list []hooks.Hook
	err := decode(&list)
	if err == nil {
		return list, nil
	}
	var wrapped struct{ Hooks []hooks.Hook }
	if err2 := decode(&wrapped); err2 == nil && wrapped.Hooks != nil {
		return wrapped.Hooks, nil
	}
	var one hooks.Hook
	if err3 := decode(&one); err3 == nil {
		return []hooks.Hook{one}, nil
	}
	return nil, err
}

// importHooks adds the hooks of pasted JSON. Every hook is checked; one that
// cannot run is named with the reason, and none is added until all are fine.
func (a *app) importHooks() {
	form := &a.settingsUI.hookForm
	incoming, err := parseHooksJSON(form.importText)
	if err != nil {
		form.err = trf("That is not hooks in JSON: %s", err.Error())
		return
	}
	for i := range incoming {
		incoming[i].ID = ""
	}
	normal := hooks.UpgradePresets(hooks.Normalize(incoming))
	if len(normal) == 0 {
		form.err = tr("No hook was found in that text.")
		return
	}
	if len(normal) != len(incoming) {
		form.err = tr("Some hooks have no rules, or only stages this version does not have.")
		return
	}
	for i, h := range normal {
		if err := hooks.Validate(h); err != nil {
			form.err = trf("Hook %d (%s): %s", i+1, h.Name, err.Error())
			return
		}
	}
	list := a.editableHooks()
	for _, h := range normal {
		h.Name = hooks.UniqueName(list, h.Name, -1)
		taken := map[string]bool{}
		for _, other := range list {
			taken[other.ID] = true
		}
		h.ID = hooks.NewID(taken)
		list = append(list, h)
	}
	a.closeHookForm()
	a.setHooks(list)
	a.notify("success", "Hooks imported", trf("Added %d hooks.", len(normal)))
}

func (a *app) copyHooks() {
	currentServices().WriteClipboard(string(hookJSONList(a.hookList())) + "\n")
	a.notifyCopy(tr("Hooks copied"), tr("The hooks are on the clipboard as JSON."))
}

// copyHookPrompt puts on the clipboard the text to give an AI so that it writes
// hooks this app takes as they are.
func (a *app) copyHookPrompt() {
	currentServices().WriteClipboard(hooks.Prompt())
	a.notifyCopy(tr("Prompt copied"), tr("Give it to an AI with what you want the hooks to do, then import what it writes."))
}

// openHookPrompt shows the prompt for an AI in a dialog.
func (a *app) openHookPrompt() {
	a.closeHookForm()
	a.settingsUI.hookForm.prompt = true
}

// promptView is the prompt as read-only text: it can be selected and copied,
// not changed.
func promptView(text, label string, box ...s.Attr) ui.Element {
	buffer := editor.NewBuffer(text)
	buffer.SetLanguage(editor.LanguageFor("prompt.md"))
	state := &editor.State{Buffer: buffer, SoftWrap: true, LineNumbers: editor.LineNumbersOn, ReadOnly: true, Label: label}
	style := append([]s.Attr{s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.Surface.Alpha(0.55)),
		cornerRadius(8), s.Padding(4)}, box...)
	return ui.Column().Label(label).Style(style...).Children(func() {
		editor.View(state).Label(label).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	})
}

// hookPromptFold is a bar that unfolds the prompt for an AI in place, with the
// way to copy it and to open it larger.
func (a *app) hookPromptFold() {
	open := bindFunc(func() bool { trackUI(); return a.settingsUI.hookForm.promptFold }, func(v bool) { a.settingsUI.hookForm.promptFold = v })
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 4), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			toggle := navButtonBase().Label(tr("AI prompt")).Role(ui.RoleButton).Expanded(open).
				Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Padding(4, 6), s.Justify(s.Start)).
				OnClick(handler(func() { open.Set(!open.Peek()) }))
			toggle.Children(func() {
				ui.Icon(live(func() *ui.SVG {
					if open.Get() {
						return chevronDownIcon
					}
					return chevronRightIcon
				})).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
				ui.Icon(sparkIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
				ui.Text(tr("AI prompt")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Teaches an AI to write hooks for this app")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
			})
			iconButton("Copy AI prompt", "Copy a prompt that teaches an AI to write hooks for this app", copyIcon, nil, a.copyHookPrompt)
			iconButton("Open AI prompt", "Show the prompt larger", expandIcon, nil, a.openHookPrompt)
		})
		ui.Show(live(open.Get), func() {
			promptView(hooks.Prompt(), tr("AI prompt"), s.Height(220))
		})
	})
}

// hookPromptDialog shows the whole prompt, to read and to copy.
func (a *app) hookPromptDialog() {
	a.hookPanelSized(s.Of(s.Width(760), s.Height(640)), func() {
		ui.Text(tr("AI prompt")).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		ui.Text(tr("Give it to an AI with what you want the hooks to do, then import what it writes. It cannot be edited here.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		promptView(hooks.Prompt(), tr("AI prompt"), s.Grow(1))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Close")).OnClick(handler(a.closeHookForm))
			navPrimaryButton(tr("Copy")).Label(tr("Copy AI prompt")).OnClick(handler(a.copyHookPrompt))
		})
	})
}

func (a *app) hooksSettings() {
	muted := s.TextColor(s.Palette.TextMuted)
	settingsSection(func() {
		settingsGroup(hookIcon, "Hooks", "Checks the app runs before it pushes or commits", func() {
			iconButton("Add hook", "Choose a preset or start from nothing", plusIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.gallery = true
			})
		}, func() {
			iconButton("Import hooks", "Add hooks from JSON that you paste", importIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.importing = true
			})
		}, func() {
			iconButton("AI prompt", "Show the prompt that teaches an AI to write hooks for this app", sparkIcon, nil, a.openHookPrompt)
		}, func() {
			iconButton("Copy hooks", "Copy every hook to the clipboard as JSON", copyIcon, nil, a.copyHooks)
		}, func() {
			iconButton("Test hooks", "Run the enabled hooks on the branch that is checked out", playIcon,
				func() bool { trackUI(); return !a.hooksAvailable() }, func() {
					a.openHookTest(nil)
				})
		}, func() {
			iconButton("Reset hooks", "Go back to the built-in hooks", refreshIcon, nil, func() {
				a.closeHookForm()
				a.settingsUI.hookForm.confirmReset = true
			})
		})
		settingsSwitch("Run hooks", "Turn every hook off without losing them", bindFunc(
			func() bool { return !a.settings.HooksOff },
			func(on bool) { a.settings.HooksOff = !on; a.settingsChanged() }))
		settingsNote(tr("Hooks check the pushes and commits made in this app. Install them as Git hooks to check the ones made on the command line too."), 1)
		a.gitHooksPanel()

		ui.Show(live(func() bool { return len(a.hookList()) == 0 }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(28), s.Align(s.Center), settingsCard(0.4, 4)).Children(func() {
				ui.Icon(hookIcon).Style(s.FontSize(24), muted)
				ui.Text(tr("No hooks yet")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Add a check to look over every push, commit or branch deletion.")).
					Style(muted, smallText(1), s.TextAlign(s.Center), s.MaxWidth(380))
				iconTextButton("Add hook", "Choose a preset or start from nothing", plusIcon, false, func() { a.settingsUI.hookForm.gallery = true })
			})
		})
		ui.DynamicOn(live(func() string {
			data, _ := json.Marshal(a.hookList())
			return string(data)
		}), func(string) { a.hookRows() })
	})
}

// hookDialogOpen reports whether a dialog of the Hooks page is up.
func (a *app) hookDialogOpen() bool {
	trackUI()
	f := a.settingsUI.hookForm
	return f.gallery || f.importing || f.open || f.confirmReset || f.test || f.prompt
}

// hookDialog shows the dialog the Hooks page asked for, over Settings.
func (a *app) hookDialog() {
	type kind int
	which := func() kind {
		trackUI()
		f := a.settingsUI.hookForm
		switch {
		case f.prompt:
			return 5
		case f.test:
			return 4
		case f.open:
			return 3
		case f.importing:
			return 2
		case f.gallery:
			return 1
		}
		return 0
	}
	ui.DynamicOn(live(which), func(k kind) {
		switch k {
		case 1:
			a.hookGallery()
		case 2:
			a.hookImport()
		case 3:
			a.hookForm()
		case 4:
			a.hookTestDialog()
		case 5:
			a.hookPromptDialog()
		default:
			a.hookReset()
		}
	})
}

func (a *app) hookReset() {
	a.hookPanel(func() {
		ui.Text(tr("Replace your hooks with the built-in ones? Hooks you added are removed.")).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			dangerButton(tr("Reset")).OnClick(handler(func() {
				a.closeHookForm()
				a.settings.Hooks = nil
				a.settingsChanged()
			}))
		})
	})
}

// hookPanel is the dialog the Hooks page opens for what it adds, edits or
// asks: Escape or a press outside closes it, and only it.
func (a *app) hookPanel(build func()) {
	a.hookPanelSized(s.Attr{}, func() {
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 6, 0, 0)).Children(build)
		})
	})
}

// hookPanelSized is hookPanel with a size of its own, whose content lays
// itself out: what stays in place and what scrolls.
func (a *app) hookPanelSized(size s.Attr, content func()) {
	{
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeHookForm))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Hooks"))
			panel.Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }), size)
			panel.OnPressOutside(handler(a.closeHookForm))
			panel.Children(func() {
				content()
				// Last, so the first focus is the dialog's own, not its corner.
				iconButton("Close", "Escape", closeIcon, nil, a.closeHookForm).
					Style(s.Position(s.Absolute), s.Top(14), s.Right(14))
			})
		})
	}
}

// hookGalleryHeight keeps the preset dialog one size on every tab.
const hookGalleryHeight = 600

func (a *app) hookGallery() {
	a.hookPanelSized(s.Height(hookGalleryHeight), func() {
		ui.Text(tr("Add a hook")).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		recordedInput(ui.Tabs(bindFunc(func() int {
			trackUI()
			if i := slices.Index(hooks.Events, a.settingsUI.hookForm.galleryEvent); i > 0 {
				return i
			}
			return 0
		}, func(tab int) {
			a.settingsUI.hookForm.galleryEvent = hooks.Events[tab]
		}), tr("Before a push"), tr("Before a commit"), tr("Before deleting a branch")).Element)
		ui.DynamicOn(live(func() hooks.Event { return a.settingsUI.hookForm.galleryEvent }), func(event hooks.Event) {
			if event == "" {
				event = hooks.EventPrePush
			}
			// A scroll area of its own for each tab, so a tab starts at its top.
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12), s.Padding(0, 10, 0, 0)).Children(func() {
				row := func(name, hint string, add func()) {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(8, 10), s.NoShrink(true),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
						ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							ui.Text(hint).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						})
						iconTextButton("Add", "Add this check and set it up", plusIcon, false, add)
					})
				}
				row(tr("Your own rules"), tr("Start from nothing: write the rules yourself, with a regex, globs, words, an expression or a command."), a.openBlankHook)
				for _, kind := range hooks.KindsFor(event) {
					row(hookKindName(kind), hookKindHintFor(event, kind), func() { a.openHookForm(-1, kind) })
				}
			})
		})
	})
}

func (a *app) hookImport() {
	a.hookPanel(func() {
		form := &a.settingsUI.hookForm
		ui.Text(tr("Import hooks")).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		ui.Text(tr("Paste hooks as JSON: copied from another computer, or written by an AI from the prompt. They are checked first, then added to your list.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		a.hookPromptFold()
		a.jsonEditor(&form.importText, tr("Hooks JSON"), nil, s.Height(240))
		ui.Show(live(func() bool { return a.settingsUI.hookForm.err != "" }), func() {
			ui.Text(live(func() string { return a.settingsUI.hookForm.err })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			a.jsonFormatButton(&form.importText)
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			navPrimaryButton(tr("Import")).OnClick(handler(a.importHooks))
		})
	})
}

func (a *app) hookForm() {
	editing := func() bool { trackUI(); return a.settingsUI.hookForm.edit >= 0 }
	a.hookPanel(func() {
		ui.Text(live(func() string {
			if editing() {
				return trf("Edit hook: %s", a.settingsUI.hookForm.name)
			}
			return trf("Add hook: %s", a.settingsUI.hookForm.name)
		})).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		recordedInput(ui.Tabs(bindFunc(func() int {
			trackUI()
			if a.settingsUI.hookForm.jsonMode {
				return 1
			}
			return 0
		}, a.showHookFormTab), tr("Form"), tr("JSON")).Element)
		ui.DynamicOn(live(func() bool { return a.settingsUI.hookForm.jsonMode }), func(asJSON bool) {
			if asJSON {
				a.hookJSONFields()
			} else {
				a.hookFormFields()
			}
		})
		ui.Show(live(func() bool { return a.settingsUI.hookForm.err != "" }), func() {
			ui.Text(live(func() string { return a.settingsUI.hookForm.err })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(live(func() bool { trackUI(); return a.settingsUI.hookForm.jsonMode }), func() {
				a.jsonFormatButton(&a.settingsUI.hookForm.jsonText)
			})
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHookForm))
			ui.DynamicOn(live(editing), func(editing bool) {
				label := "Add hook"
				if editing {
					label = "Save hook"
				}
				navPrimaryButton(tr(label)).OnClick(handler(func() {
					if a.settingsUI.hookForm.jsonMode {
						a.submitHookJSON()
						return
					}
					a.submitHookForm()
				}))
			})
		})
	})
}

// showHookFormTab moves between the fields and the JSON of the hook. The JSON
// is only taken up while it is valid: a text with an error is left behind and
// the fields stay as they were.
func (a *app) showHookFormTab(tab int) {
	form := &a.settingsUI.hookForm
	switch {
	case tab == 1 && !form.jsonMode:
		h, _, _ := a.hookFromForm(false)
		form.jsonText, form.jsonMode, form.err = string(hookJSONList([]hooks.Hook{h}, true)), true, ""
	case tab == 0 && form.jsonMode:
		if h, err := parseHookJSON(form.jsonText); err == nil {
			edit := form.edit
			*form = hookFormFrom(h, edit)
			return
		}
		form.jsonMode, form.err = false, ""
	}
}

// parseHookJSON reads one hook from text.
func parseHookJSON(text string) (hooks.Hook, error) {
	list, err := parseHooksJSON(text)
	if err != nil {
		return hooks.Hook{}, err
	}
	if len(list) != 1 {
		return hooks.Hook{}, fmt.Errorf("%s", tr("Write one hook here."))
	}
	return list[0], nil
}

// submitHookJSON saves the hook the JSON holds, when it is a valid one.
// Nothing is applied otherwise.
func (a *app) submitHookJSON() {
	form := &a.settingsUI.hookForm
	h, err := parseHookJSON(form.jsonText)
	if err != nil {
		form.err = trf("That is not one hook in JSON: %s", err.Error())
		return
	}
	normal := hooks.Normalize([]hooks.Hook{h})
	if len(normal) != 1 {
		form.err = tr("A hook needs at least one rule at a stage this version has.")
		return
	}
	h = normal[0]
	if err := hooks.Validate(h); err != nil {
		form.err = err.Error()
		return
	}
	list := a.editableHooks()
	h.Name = hooks.UniqueName(list, h.Name, form.edit)
	form.err = ""
	a.saveHook(h, list)
}

func (a *app) hookJSONFields() {
	form := &a.settingsUI.hookForm
	ui.Text(tr("Everything the hook does is here. Edit it, or have an AI write it from the prompt. It is applied when you save, and only if it is valid; back on Form, nothing has changed.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	a.hookPromptFold()
	a.jsonEditor(&form.jsonText, tr("Hook JSON"), nil, s.Height(380))
}

func (a *app) hookFormFields() {
	form := &a.settingsUI.hookForm
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		field := func(row, hint, placeholder string, value *string) {
			settingRowInfo(row, tr(hint), func() {
				input := textInput(bind(value)).Placeholder(placeholder)
				recordedField(input.Element).Label(tr(row)).Style(s.Grow(1))
			})
		}
		field("Name", "Shown in the list and in what the hook reports", tr("My hook"), &form.name)
		settingRowInfo("When it finds something", "What happens to the push, the commit or the deletion", func() {
			for _, severity := range []hooks.Severity{hooks.Info, hooks.Warn, hooks.Block} {
				severity := severity
				shown := func() bool { trackUI(); return a.settingsUI.hookForm.severity == severity }
				tone := func(t *ui.Theme) s.Color {
					switch severity {
					case hooks.Block:
						return t.Danger
					case hooks.Info:
						return t.Accent
					}
					return t.Warning
				}
				chip := settingsToneChip(hookSeverityName(severity), hookSeverityHint(severity), tone, shown)
				chip.OnClick(handler(func() { a.settingsUI.hookForm.severity = severity }))
				chip.Children(func() { ui.Text(hookSeverityName(severity)).Style(s.SingleLine(true)) })
			}
		})
		for i, event := range hooks.Events {
			settingsSwitch(hookStageName(event), hookStageHint(event), bind(&form.stages[i]))
		}
		field("Only on branches", "Optional. Patterns such as main or release/*; empty means every branch", example("main, release/*"), &form.branches)
		field("Only to remotes", "Optional. Remote names; empty means every remote", example("origin"), &form.remotes)
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(tr("Rules")).Style(s.FontWeight(s.Bold))
			cacheInfoBadge("Rules", "The hook reports what any of its rules finds. A rule reads parts of the push, the commit or the branch and tests each with a regex, globs, words, an expression or a command.")
		})
		ui.DynamicOn(live(func() int { trackUI(); return len(a.settingsUI.hookForm.rules) }), func(int) {
			for i := range a.settingsUI.hookForm.rules {
				a.hookRuleCard(i)
			}
		})
		iconTextButton("Add rule", "Add another rule to this hook", plusIcon, false, func() {
			a.settingsUI.hookForm.rules = append(a.settingsUI.hookForm.rules,
				&hookRuleDraft{name: "My rule", targets: hooks.TargetSubject, matcher: matchRegex})
		})
	})
}

func hookStageName(e hooks.Event) string {
	switch e {
	case hooks.EventPreCommit:
		return tr("Before a commit")
	case hooks.EventPreDeleteBranch:
		return tr("Before deleting a branch")
	}
	return tr("Before a push")
}

func hookStageHint(e hooks.Event) string {
	switch e {
	case hooks.EventPreCommit:
		return tr("Runs over the staged changes and the message when you commit.")
	case hooks.EventPreDeleteBranch:
		return tr("Runs when you delete a local branch.")
	}
	return tr("Runs over the commits about to be pushed.")
}

// hookRuleCard is one rule of the form, with every field of it.
func (a *app) hookRuleCard(i int) {
	form := &a.settingsUI.hookForm
	if i >= len(form.rules) {
		return
	}
	d := form.rules[i]
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(10), settingsCard(0.4, 4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(trf("Rule %d", i+1)).Style(s.FontWeight(s.Bold), s.Grow(1))
			flatIconButton("Remove rule", "Remove this rule", trashIcon, 14, 5, nil, func() {
				a.settingsUI.hookForm.rules = slices.Delete(a.settingsUI.hookForm.rules, i, i+1)
			})
		})
		field := func(row, hint, placeholder string, value *string) {
			settingRowInfo(row, tr(hint), func() {
				recordedField(textInput(bind(value)).Placeholder(placeholder).Element).Label(tr(row)).Style(s.Grow(1))
			})
		}
		field("Rule name", "Shown when the rule reports a problem", tr("My rule"), &d.name)
		settingRowInfo("Reads", "What the rule looks at. Each one it reads is tested on its own", func() {
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, target := range hooks.TargetDocs {
					name := target.Name
					shown := func() bool { trackUI(); return slices.Contains(hooks.List(d.targets), name) }
					chip := settingsChoiceChip(name, tr(target.Doc), shown)
					chip.OnClick(handler(func() {
						list := hooks.List(d.targets)
						if i := slices.Index(list, name); i >= 0 {
							list = slices.Delete(list, i, i+1)
						} else {
							list = append(list, name)
						}
						d.targets = strings.Join(list, ", ")
					}))
					chip.Children(func() { ui.Text(name).Style(s.SingleLine(true), smallText(1)) })
				}
			})
		})
		settingRowInfo("Tests with", "How each thing it reads is tested", func() {
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, m := range hookMatchers {
					m := m
					shown := func() bool { trackUI(); return d.matcher == m }
					chip := settingsChoiceChip(hookMatcherName(m), hookMatcherName(m), shown)
					chip.OnClick(handler(func() { d.matcher = m }))
					chip.Children(func() { ui.Text(hookMatcherName(m)).Style(s.SingleLine(true)) })
				}
			})
		})
		ui.DynamicOn(live(func() string { trackUI(); return d.matcher }), func(matcher string) {
			switch matcher {
			case matchRegex:
				field("Regex", "A regular expression (Go syntax) that matches anywhere in the text", example(`\b[A-Z]+-\d+\b`), &d.value)
			case matchGlob:
				field("Globs", "Separated by commas. * crosses folders; on paths a glob is tried on the file name too", example(".env, *.pem, secrets/*"), &d.value)
			case matchWords:
				field("Words", "Separated by commas, any case", example("FIXME, XXX"), &d.value)
			case matchExpr:
				field("Expression", "True when the thing is a problem. It sees item, size, the facts and helpers such as glob(); sizes: size > 5 * MB", example("len(item) > 72"), &d.value)
			case matchCommand:
				field("Command", "Run with your shell in the repository root. Exit 0 passes, any other code uses the level above", example("./scripts/check.sh"), &d.value)
				field("Time limit", "Seconds before it is stopped", strconv.Itoa(hooks.DefaultCommandTime), &d.timeout)
			}
		})
		settingsSwitch("Report what does not match", "Turn on for a rule that says what everything must look like", bind(&d.not))
		field("Only when", "Optional expression; the rule runs only when it is true", example(`event == "pre-commit"`), &d.ifExpr)
		field("Quick check", "Optional. For added lines: only lines with one of these texts are tested, which keeps big pushes fast", example("AKIA, ghp_"), &d.hint)
		field("Message", "What is said when it finds something. {count} is how many", tr("Found: {count}"), &d.message)
	})
}

// hookRows is the list of hooks, one row each.
func (a *app) hookRows() {
	muted := s.TextColor(s.Palette.TextMuted)
	list := a.hookList()
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i, h := range list {
			i, h := i, h
			hovered := ui.NewSignal(false)
			row := ui.Row()
			row.Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(9, 12),
				s.Background(s.Palette.Surface.Alpha(0.5)), s.Hover(s.Background(s.Palette.SurfaceHover)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }))
			row.OnHover(safeEvent(hovered.Set))
			row.Children(func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
					enabled := bindFunc(func() bool {
						for _, current := range a.hookList() {
							if current.ID == h.ID {
								return current.Enabled
							}
						}
						return false
					}, func(on bool) { a.setHookEnabled(h.ID, on) })
					revealSetting(recordedInput(ui.Switch(enabled, "")).Label(trf("Turn on %s", tr(h.Name))).Tooltip(tr("Turn this hook on or off")), tr(h.Name))
					ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
							ui.Text(tr(h.Name)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
							hookChip(hookSeverityName(h.Severity), hookSeverityColor(h.Severity))
							hookStagesChip(h.Stages())
							a.hookGitChip(h)
						})
						ui.Text(hookScopeText(h)).Style(muted, smallText(1), s.SingleLine(true)).TooltipTruncated()
					})
				})
				// The actions appear under the pointer, and take no room until
				// then, so that the hook's text has the whole row.
				ui.Show(hovered.Get, func() {
					ui.Row().Style(s.NoShrink(true), s.Gap(4)).Children(func() {
						flatIconButton("Install in Git", "Run this hook in this repository's Git hooks too, so the command line and agents are checked", gitInitIcon, 14, 5,
							func() bool { return !a.gitCanInstall(h) }, func() { a.confirmInstallHookInGit(h) })
						flatIconButton("Remove from Git", "Take this hook out of this repository's Git hooks. It keeps working in lazygitGo.", abortIcon, 14, 5,
							func() bool { return !a.gitCanRemove(h) }, func() { a.confirmRemoveHookFromGit(h) })
						flatIconButton("Test hook", "Run only this hook on the current branch and see what it says", playIcon, 14, 5,
							func() bool { trackUI(); return !a.hooksAvailable() }, func() { a.openHookTest(&h) })
						flatIconButton("Download hook", "Save this hook as a JSON file", exportIcon, 14, 5, nil, func() { a.downloadHook(h) })
						flatIconButton("Edit hook", "Change this hook", editIcon, 14, 5, nil, func() { a.openHookForm(i, "") })
						flatIconButton("Remove hook", "Remove this hook", trashIcon, 14, 5, nil, func() { a.removeHook(h.ID) })
					})
				})
			})
		}
	})
}

func hookSeverityColor(severity hooks.Severity) s.Color {
	switch severity {
	case hooks.Block:
		return s.Palette.Danger
	case hooks.Info:
		return s.Palette.TextMuted
	}
	return s.Palette.Warning
}

func hookChip(text string, color s.Color) {
	ui.Text(text).Style(smallText(2), s.TextColor(color), s.SingleLine(true), s.Padding(0, 7), cornerRadius(999),
		s.Background(color.Alpha(0.14)), s.NoShrink(true))
}

// hookStagesChip says when a hook runs. Several stages take one chip, which
// lists them in a menu.
func hookStagesChip(stages []hooks.Event) {
	color := func(event hooks.Event) s.Color {
		switch event {
		case hooks.EventPreCommit:
			return s.Palette.Success
		case hooks.EventPreDeleteBranch:
			return s.Palette.Warning
		}
		return s.Palette.Accent
	}
	if len(stages) == 1 {
		hookChip(string(stages[0]), color(stages[0]))
		return
	}
	button := navButtonBase().Label(trf("%d steps", len(stages))).Tooltip(tr("Show the steps this hook runs at"))
	button.Style(s.Gap(3), s.Align(s.Center), s.Padding(0, 7), cornerRadius(999), s.NoShrink(true),
		s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.14)), s.Hover(s.Background(s.Palette.Accent.Alpha(0.26))))
	button.Children(func() {
		ui.Text(trf("%d steps", len(stages))).Style(smallText(2), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(10))
	})
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for _, event := range stages {
			m.Item(string(event))
		}
	}))
}

// hookScopeText says what a hook does and where it runs.
func hookScopeText(h hooks.Hook) string {
	var names []string
	for _, r := range h.Rules {
		switch {
		case r.Name != "":
			names = append(names, tr(r.Name))
		case r.Command != "":
			names = append(names, r.Command)
		}
	}
	parts := []string{strings.Join(names, ", ")}
	if len(h.Branches) > 0 {
		parts = append(parts, trf("on %s", strings.Join(h.Branches, ", ")))
	}
	if len(h.Remotes) > 0 {
		parts = append(parts, trf("to %s", strings.Join(h.Remotes, ", ")))
	}
	return strings.Join(parts, " · ")
}

func hookOutcomeColor(outcome string) s.Color {
	switch outcome {
	case "Blocked", "Could not run":
		return s.Palette.Danger
	case "Asked", "Pushed after asking", "Committed after asking", "Continued after asking":
		return s.Palette.Warning
	}
	return s.Palette.TextMuted
}

// ruleJSON is a rule with every field written out, the empty ones too, so
// that the JSON shows what can be filled in.
type ruleJSON struct {
	Name     string   `json:"name"`
	Message  string   `json:"message"`
	Targets  []string `json:"targets"`
	If       string   `json:"if"`
	Not      bool     `json:"not"`
	Hint     []string `json:"hint"`
	Regex    string   `json:"regex"`
	Glob     []string `json:"glob"`
	Words    []string `json:"words"`
	Expr     string   `json:"expr"`
	Command  string   `json:"command"`
	Timeout  int      `json:"timeout"`
	Severity string   `json:"severity"`
}

type hookJSON struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Enabled  bool           `json:"enabled"`
	Severity hooks.Severity `json:"severity"`
	Events   []hooks.Event  `json:"events"`
	Branches []string       `json:"branches"`
	Remotes  []string       `json:"remotes"`
	Rules    []ruleJSON     `json:"rules"`
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// hookJSONList writes hooks as JSON with every field shown. With one, the
// hook alone is written; otherwise a list.
func hookJSONList(list []hooks.Hook, single ...bool) []byte {
	views := make([]hookJSON, 0, len(list))
	for _, h := range list {
		v := hookJSON{ID: h.ID, Name: h.Name, Enabled: h.Enabled, Severity: h.Severity, Events: h.Stages(),
			Branches: orEmpty(h.Branches), Remotes: orEmpty(h.Remotes), Rules: []ruleJSON{}}
		for _, r := range h.Rules {
			v.Rules = append(v.Rules, ruleJSON{Name: r.Name, Message: r.Message, Targets: orEmpty(r.Targets), If: r.If, Not: r.Not,
				Hint: orEmpty(r.Hint), Regex: r.Regex, Glob: orEmpty(r.Glob), Words: orEmpty(r.Words), Expr: r.Expr,
				Command: r.Command, Timeout: r.Timeout, Severity: string(r.Severity)})
		}
		views = append(views, v)
	}
	var data []byte
	if len(single) > 0 && len(views) == 1 {
		data, _ = json.MarshalIndent(views[0], "", "  ")
	} else {
		data, _ = json.MarshalIndent(views, "", "  ")
	}
	return data
}

// downloadHook saves the hook as JSON, in a list, which is what Import hooks
// takes back.
func (a *app) downloadHook(h hooks.Hook) {
	data := hookJSONList([]hooks.Hook{h})
	name := sanitizeOverviewFileName(h.Name)
	if name == "" {
		name = "hook"
	}
	a.saveFile(tr("Save hook"), name+".json", tr("JSON files"), []string{"json"}, "Saved the hook", func(w io.Writer) error {
		_, err := w.Write(append(data, '\n'))
		return err
	})
}

// openHookTest opens the test dialog and runs it: the hook given, on the
// branch that is checked out, or with nil every hook that is on for it. A hook
// tested by name runs whether or not it is on and wherever it is scoped, as
// the point is to see what it says.
func (a *app) openHookTest(only *hooks.Hook) {
	a.closeHookForm()
	a.settingsUI.hookForm.test = true
	if only != nil {
		one := *only
		one.Enabled, one.Branches, one.Remotes = true, nil, nil
		a.runHookTest([]hooks.Hook{one}, only.Name)
		a.hooksRun.test.again = func() { a.openHookTest(only) }
		return
	}
	all := append(a.activePushHooks(a.snapshot.Branch), a.activeCommitHooks(a.snapshot.Branch)...)
	a.runHookTest(all, tr("Enabled hooks"))
	a.hooksRun.test.again = func() { a.openHookTest(nil) }
}

// hookTestDialog shows the result of testing a hook.
func (a *app) hookTestDialog() {
	a.hookPanel(func() {
		run := func() *hookTestRun { trackUI(); return &a.hooksRun.test }
		ui.Text(live(func() string { return trf("Test: %s", run().title) })).Style(s.FontWeight(s.Bold), s.Padding(0, 34, 0, 0))
		ui.Text(live(func() string {
			switch run().stage {
			case hooks.EventPreCommit:
				return trf("Checks the staged changes on %s the way a commit would. Nothing is committed.", run().branch)
			case hooks.EventPreDeleteBranch:
				return trf("Checks the branch %s the way a deletion would. Nothing is deleted.", run().branch)
			}
			return trf("Checks %s the way a push would. Nothing is pushed.", run().branch)
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.DynamicOn(live(func() string {
			r := run()
			return fmt.Sprintf("%v|%v|%s|%s|%q", r.running, r.done, r.outcome, r.err, r.lines)
		}), func(string) {
			r := run()
			if r.running {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(14, 0)).Children(func() {
					ui.Spinner().Label(tr("Running the hooks"))
					ui.Text(tr("Running the hooks")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if !r.done {
				return
			}
			outcome, color, icon, summary := r.outcome, hookTestColor(r.outcome), hookIcon, ""
			noun := hookStageNoun(r.stage)
			switch outcome {
			case "Passed":
				summary = trf("A %s on %s would go through.", noun, r.branch)
			case "Noted":
				summary = trf("A %s would go through, and this note would be shown.", noun)
			case "Asked":
				summary, icon = trf("A %s would stop and ask first.", noun), conflictIcon
			case "Blocked":
				summary, icon = trf("A %s would be stopped.", noun), conflictIcon
			default:
				outcome, summary, icon = "Could not run", r.err, conflictIcon
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Background(color.Alpha(0.1)),
				s.BorderWidth(1), s.BorderColor(color.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(18), s.TextColor(color))
					ui.Text(hookOutcomeName(outcome)).Style(s.FontWeight(s.Bold), s.TextColor(color))
				})
				ui.Text(summary).Style(s.Width(s.Fill))
				for _, line := range r.lines {
					ui.Text(line).Style(smallText(1), s.Width(s.Fill)).Selectable()
				}
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			iconTextButtonState("Run again", "Run the test once more", playIcon, false,
				func() bool { return run().running }, func() {
					if again := a.hooksRun.test.again; again != nil {
						again()
					}
				})
			navPrimaryButton(tr("Close")).OnClick(handler(a.closeHookForm))
		})
	})
}

func hookTestColor(outcome string) s.Color {
	switch outcome {
	case "Passed":
		return s.Palette.Success
	case "Noted":
		return s.Palette.Accent
	case "Asked":
		return s.Palette.Warning
	}
	return s.Palette.Danger
}

// hookStageNoun names what is tested, for the sentence of a test's result.
func hookStageNoun(e hooks.Event) string {
	switch e {
	case hooks.EventPreCommit:
		return tr("commit")
	case hooks.EventPreDeleteBranch:
		return tr("deletion")
	}
	return tr("push")
}

// example is text written as it would be typed, a pattern or a command: it is
// the same in every language, so it is not translated.
func example(text string) string { return strings.Clone(text) }
