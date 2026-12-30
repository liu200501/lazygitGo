package app

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// keyBinding is one line of the shortcut reference: the keys to press and
// what they do. keys is display text, so a combination and a pair of
// alternatives both fit in the single key chip beside the description.
type keyBinding struct {
	keys  string
	label string
	// id names a customizable action (see keyCommandRefs); it is empty for
	// the keys the window keeps for itself.
	id string
}

// keyBindingGroup keeps the reference readable by naming the part of the
// window each shortcut acts on: the same letter does different things in
// different sections.
type keyBindingGroup struct {
	title    string
	icon     *ui.SVG
	bindings []keyBinding
}

// keyBindingGroups is the shortcut reference in the order the app presents
// its parts: the gestures that work everywhere, the window-wide navigation,
// then each workspace section, and finally the forms.
func keyBindingGroups(customCommands ...customCommandSetting) []keyBindingGroup {
	return keyBindingGroupsFor(defaultKeyResolution(), customCommands)
}

// keyBindingGroupsFor is keyBindingGroups with the keys the user chose.
func keyBindingGroupsFor(keys keyResolution, customCommands []customCommandSetting) []keyBindingGroup {
	groups := []keyBindingGroup{
		{
			title: "Everywhere",
			icon:  keyboardIcon,
			bindings: []keyBinding{
				{keys: "Cmd/Ctrl+Shift+P", label: "Open Command Palette"},
				{keys: "Cmd/Ctrl+Shift+A", label: "Open Activity Center"},
				{keys: "Ctrl+` / Ctrl+~", label: "Toggle the terminal"},
				{keys: terminalSearchChord(), label: "Search the active terminal"},
				{keys: "Tab / Shift+Tab", label: "Move between panels"},
				{keys: "j / k", label: "Move through a list"},
				{keys: "Shift+F10", label: "Open the selected item’s context menu"},
				{keys: "Escape", label: "Close a dialog or cancel the current step"},
			},
		},
		{
			title: "Tabs",
			icon:  newWindowIcon,
			bindings: []keyBinding{
				{keys: "Cmd/Ctrl+T", label: "Open a new tab or the picker"},
				{keys: "Cmd/Ctrl+W", label: "Close the active tab"},
				{keys: "Cmd/Ctrl+\\", label: "Split the editor right"},
				{keys: "Cmd/Ctrl+Alt+\\", label: "Split the editor down"},
				{keys: "Ctrl+Tab", label: "Switch to the next tab"},
				{keys: "Ctrl+Shift+Tab", label: "Switch to the previous tab"},
			},
		},
		{
			title: "Home",
			icon:  homeIcon,
			bindings: []keyBinding{
				{keys: "C", label: "Clone a remote repository"},
				{keys: "Escape", label: "Cancel cloning or close the clone form"},
			},
		},
		{
			title: "Workspace",
			icon:  workspaceIcon,
			bindings: []keyBinding{
				{keys: "1 – 9", label: "Switch to a workspace section"},
				{keys: "0", label: "Switch to the last section"},
				{keys: "Up / Down", label: "Move through a list"},
				{keys: "Home / End", label: "Jump to the first or last item"},
				{keys: "PageUp / PageDown", label: "Move a page at a time"},
				{keys: "Enter", label: "Open the chosen item"},
			},
		},
		{title: "Changes", icon: changesIcon, bindings: []keyBinding{
			{keys: "F7 / Shift+F7", label: "Move to the next / previous conflict"},
			{keys: "Alt+1 / Alt+2", label: "Keep the current / ancestor conflict hunk"},
			{keys: "Alt+3 / Alt+4", label: "Keep the incoming conflict hunk / both hunks"},
			{keys: "Alt+Z", label: "Undo the last conflict resolution"},
		}},
		{title: "History and graph", icon: historyIcon},
		{title: "Branches", icon: branchesIcon},
		{title: "Remotes", icon: remotesIcon},
		{title: "Stash", icon: stashIcon},
		{title: "Tags", icon: tagsIcon},
		{title: "Worktrees", icon: worktreesIcon},
		{title: "Submodules", icon: submodulesIcon},
		{title: keyTerminalScope, icon: terminalIcon},

		{
			title: "Forms",
			icon:  commitIcon,
			bindings: []keyBinding{
				{keys: "Tab / Shift+Tab", label: "Move focus between controls"},
				{keys: "Enter", label: "Submit the form"},
				{keys: "Escape", label: "Cancel the form"},
			},
		},
	}
	// Operation keys come from the same definitions that dispatch them.
	replacements := map[string][]keyBinding{}
	refs := keyCommandRefs()
	for i, command := range keyboardCommands() {
		replacements[command.group] = append(replacements[command.group],
			keyBinding{keys: keys.keys(refs[i]), label: command.label, id: refs[i].id})
	}
	// Window-wide actions come from their own table, in the Everywhere group, and
	// those of the terminals in theirs.
	for _, ref := range refs[keyRefsGit+len(diffKeyboardCommands()):] {
		title := "Everywhere"
		if isTerminalKey(ref.id) {
			title = keyTerminalScope
		}
		replacements[title] = append(replacements[title],
			keyBinding{keys: keys.keys(ref), label: ref.label, id: ref.id})
	}
	for i := range groups {
		if bindings, ok := replacements[groups[i].title]; ok {
			if groups[i].title == "Everywhere" {
				groups[i].bindings = append(groups[i].bindings, bindings...)
			} else {
				if groups[i].title == "Changes" {
					bindings = append(bindings, groups[i].bindings...)
				}
				groups[i].bindings = bindings
			}
			delete(replacements, groups[i].title)
		}
	}
	// Diff selection has its own focused-pane scope. Current-page help changes
	// Space's label for Custom Patch and hides its commands elsewhere.
	diffBindings := make([]keyBinding, 0, len(diffKeyboardCommands())+2)
	for i, command := range diffKeyboardCommands() {
		ref := refs[keyRefsGit+i]
		diffBindings = append(diffBindings, keyBinding{keys: keys.keys(ref), label: command.label, id: ref.id})
	}
	diffBindings = append(diffBindings, keyBinding{keys: "A", label: "Add hunk"}, keyBinding{keys: "B", label: "Review Custom Patch"})
	// Remote branches have their own scope rather than acting on the selected remote.
	groups = append(groups,
		keyBindingGroup{title: "Remote branches", icon: remotesIcon, bindings: replacements["Remote branches"]},
		keyBindingGroup{title: "Historical files", icon: historyIcon, bindings: replacements["Historical files"]},
		keyBindingGroup{title: "Diff review", icon: selectLinesIcon, bindings: diffBindings},
	)
	if len(customCommands) > 0 {
		bindings := make([]keyBinding, 0, len(customCommands))
		for _, command := range customCommands {
			keys := customCommandDisplayKey(command.Key)
			if keys == "" {
				keys = "menu"
			}
			bindings = append(bindings, keyBinding{keys: keys, label: command.Name})
		}
		groups = append(groups, keyBindingGroup{title: "Custom commands", icon: commandIcon, bindings: bindings})
	}
	return groups

}

func (a *app) openKeybindings() {
	a.keybindingsReveal = ""
	a.keybindingsCurrentOnly = false
	a.keybindingsOpen = true
}

func (a *app) openCurrentKeybindings() {
	a.keybindingFilter = ""
	a.keybindingsCurrentOnly = true
	a.keybindingsScope = ""
	if a.state == stateReady {
		a.keybindingsScope = a.keyboardCurrentGroup
	}
	a.keybindingsReveal = a.helpGroupTitle()
	a.keybindingsOpen = true
}

// toggleCurrentKeybindings is ? inside the open list: it closes it again.
func (a *app) toggleCurrentKeybindings() {
	if a.keybindingsOpen && a.keybindingsCurrentOnly {
		a.closeKeybindings()
		return
	}
	a.openCurrentKeybindings()
}

func (a *app) closeKeybindings() {
	a.keybindingsReveal = ""
	a.stopKeyRecording()
	a.keyEdit.editing = false
	a.keyEdit.searchByKey, a.keyEdit.searchChord, a.keyEdit.searchLabel = false, "", ""
	a.keybindingsOpen = false
	a.keybindingsCurrentOnly = false
	a.keybindingFilter = ""
}

// keybindingsModal is the shortcut reference: the gestures the app answers
// to, grouped by where they act, a field to narrow them, and the switch that
// turns every shortcut off for users who would rather click.
func (a *app) keybindingsModal() {
	modalOverlay(func() bool { return a.keybindingsOpen }, func() {
		window := ui.Current()
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		closeModal := func() {
			if a.keyEdit.idle() {
				a.closeKeybindings()
			}
		}
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("keybindings/modal-close", "Escape", tr("Close a dialog or cancel the current step")), closeModal)
		register := func(id, label string, run func()) {
			for _, chord := range a.keysOf(id) {
				a.onOverlayShortcut(back, chord.mods, chord.key, shortcut(id, boundKeyLabel(chord), tr(label)), func() {
					if !a.settings.DisableShortcuts && !window.FocusTakesText() && a.keyEdit.idle() {
						run()
					}
				})
			}
		}
		register("global/shortcuts-page", "Show shortcuts for the current page", a.toggleCurrentKeybindings)
		register("global/shortcuts-all", "Open the complete shortcut list", a.openKeybindings)
		back.Children(func() {
			ui.Column().Role(ui.RoleDialog).Label(tr("Keyboard shortcuts")).Style(s.Width(760), s.MaxWidth(s.Percent(94)),
				s.MaxHeight(s.Percent(96)), s.Padding(22), s.Gap(14), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4)).OnPressOutside(handler(closeModal)).OnHover(safeEvent(func(bool) {})).TabStop(false).AutoFocus(ui.FocusOptions{Silent: true}).Children(func() {
				a.keybindingsHeader()
				ui.Divider()
				a.keybindingsFilterField()
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(a.keybindingsBody)
				ui.Divider()
				a.keybindingsFooter()
			})
		})
	})
}

func (a *app) keybindingsHeader() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Keyboard shortcuts")).Style(s.FontSize(19), s.FontWeight(s.Bold))
			ui.Text(live(func() string {
				if a.keybindingsCurrentOnly {
					return trf("Jumped to %s. Scroll for the other pages.", tr(a.helpGroupTitle()))
				}
				return tr("Every action has a key. Type below to find the one you want.")
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		a.keyEditToggle()
		iconButton("Close keyboard shortcuts", "Escape", closeIcon, nil, a.closeKeybindings)
	})
}

func (a *app) keybindingsFilterField() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		byKey := live(func() bool { return a.keyEdit.searchByKey })
		ui.Show(byKey, a.keySearchRecorder, func() {
			input := searchField(bind(&a.keybindingFilter)).Placeholder(tr("Type to filter shortcuts"))
			recordedField(input.Element).Label(tr("Filter shortcuts")).Style(s.Grow(1), s.MinWidth(0))
		})
		flatToggleIconButton("Find a shortcut by pressing it", "Find a shortcut by pressing it", keyboardIcon, 16, 6,
			byKey, func() {
				a.keyEdit.searchByKey = !a.keyEdit.searchByKey
				a.keyEdit.searchChord = ""
			})
	})
	ui.Show(live(func() bool { return a.keyEdit.editing }), func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Click a key to change it; the new key works at once. Backspace clears it, Escape cancels, and a key already in use is refused.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		a.keybindingsBulkBar()
	})
	ui.DynamicOn(live(func() string {
		if issue := a.keyResolution().issue; issue != nil {
			return issue.Error()
		}
		return ""
	}), func(issue string) {
		if issue != "" {
			ui.Text(trf("Some stored shortcuts were ignored: %s", issue)).Style(s.TextColor(s.Palette.Warning), smallText(1))
		}
	})
}

// helpGroupTitle is the section of the shortcut list the page the user is on
// belongs to: ? opens the whole list scrolled to it.
func (a *app) helpGroupTitle() string {
	if a.state != stateReady {
		return "Home"
	}
	if a.keybindingsScope != "" {
		return a.keybindingsScope
	}
	if a.workspaceTab < 0 || a.workspaceTab >= len(workspaceSections) {
		return "Workspace"
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph:
		return "History and graph"
	case sectionReflog:
		return "Reflog"
	}
	return workspaceSections[a.workspaceTab]
}

// visibleKeyBindingGroups lists every section, for ? as for F1. Only the
// sections that belong to the page the user is on are adjusted to what is
// possible there now; ? then scrolls to that page's section.
func (a *app) visibleKeyBindingGroups() []keyBindingGroup {
	groups := append(keyBindingGroupsFor(a.keyResolution(), a.settings.CustomCommands), a.editorShortcutHelpGroup())
	if !a.keybindingsCurrentOnly {
		return groups
	}
	active := a.helpGroupTitle()
	visible := make([]keyBindingGroup, 0, 4)
	for i, group := range groups {
		if group.title == "Custom commands" {
			visible = append(visible, group)
			continue
		}
		editorActive := group.title == "Code editor" && a.state == stateReady &&
			a.workspaceTab == sectionCode
		if i < 2 || (a.state != stateReady && group.title == "Home") ||
			(a.state == stateReady && (group.title == "Workspace" || group.title == active)) || editorActive {
			if group.title == "Everywhere" && a.inlineConflictResultActive() {
				bindings := group.bindings[:0]
				for _, binding := range group.bindings {
					switch {
					case binding.id == "global/undo":
						binding.label = "Undo unsaved Result text, or the last hunk resolution when Result has no unsaved edits"
					case binding.id == "global/redo", binding.id == "git/Everywhere/Pull from the upstream branch",
						binding.id == "git/Everywhere/Push to the remote",
						binding.id == "git/Everywhere/Undo the latest eligible Git operation",
						binding.id == "git/Everywhere/Redo the latest undone Git operation":
						// Result owns its text/hunk history here; Git Operation Redo
						// and the Git actions on their own keys are not registered.
						continue
					}
					bindings = append(bindings, binding)
				}
				group.bindings = bindings
			}
			if group.title == "Changes" {
				group.bindings = a.contextualChangesBindings(group.bindings)
				group.bindings = append(group.bindings, a.changesActionHelp()...)
			}
			if group.title == "Diff review" {
				custom := a.customPatchActive()
				group.bindings = nil
				keys := a.keyResolution()
				for i, command := range diffKeyboardCommands() {
					if command.selection && !a.keyboardDiffCanSelect || command.changesHunk && !a.keyboardDiffCanMutateHunks ||
						command.key == ui.KeyT && a.otherChangesDiffRow() < 0 {
						continue
					}
					label := command.label
					if custom && command.key == ui.KeySpace {
						label = "Add selected lines"
					}
					ref := keyCommandRefs()[keyRefsGit+i]
					group.bindings = append(group.bindings, keyBinding{keys: keys.keys(ref), label: label, id: ref.id})
				}
				if a.workspaceTab == sectionChanges && a.keyboardDiffCanMutateHunks && !a.diffFullscreen {
					for i, command := range keyboardCommands() {
						if command.opensChangesCommitForm() {
							ref := keyCommandRefs()[i]
							group.bindings = append(group.bindings, keyBinding{keys: keys.keys(ref), label: command.label, id: ref.id})
						}
					}
				}
				if custom {
					group.bindings = append(group.bindings, keyBinding{keys: "A", label: "Add hunk"}, keyBinding{keys: "B", label: "Review Custom Patch"})
				}
			}
		}
		visible = append(visible, group)
	}
	return visible
}

// keybindingsBody draws the groups that still have a matching shortcut, and a
// quiet line when the filter matches nothing.
func (a *app) keybindingsBody() {
	groups := ui.NewMemoFunc(live(func() []keyBindingGroup {
		filter := strings.ToLower(strings.TrimSpace(a.keybindingFilter))
		var groups []keyBindingGroup
		for _, group := range a.visibleKeyBindingGroups() {
			matches := matchingKeyBindings(group, filter)
			if a.keyEdit.searchByKey && a.keyEdit.searchChord != "" {
				pressed := make([]keyBinding, 0, len(matches))
				for _, binding := range matches {
					if bindingHasChord(binding.keys, a.keyEdit.searchChord) {
						pressed = append(pressed, binding)
					}
				}
				matches = pressed
			}
			if len(matches) > 0 {
				group.bindings = matches
				groups = append(groups, group)
			}
		}
		return groups
	}), func(a, b []keyBindingGroup) bool {
		return slices.EqualFunc(a, b, func(a, b keyBindingGroup) bool {
			return a.title == b.title && a.icon == b.icon && slices.Equal(a.bindings, b.bindings)
		})
	})
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(14)).Children(func() {
		ui.Show(func() bool { return len(groups.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
				ui.Text(live(func() string {
					return tr("No shortcut matches ") + strings.TrimSpace(a.keybindingFilter)
				})).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.For(groups.Get, func(group keyBindingGroup) string { return group.title }, func(group keyBindingGroup) {
			section := ui.Column().Style(s.Width(s.Fill), s.Gap(5))
			if a.keybindingsReveal == group.title {
				// ? opens the whole list at the section of the page the user
				// came from.
				a.keybindingsReveal = ""
				section.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
			}
			section.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					ui.Icon(group.icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(tr(group.title)).Style(s.FontWeight(s.Bold))
					pillBadge(strconv.Itoa(len(group.bindings)))
					ui.Spacer()
				})
				for _, binding := range group.bindings {
					a.keyBindingRow(binding)
				}
			})
		})
	})
}

func (a *app) inlineConflictResultActive() bool {
	return a.state == stateReady && a.workspaceTab == sectionChanges && a.conflictSides == nil &&
		a.conflictState != nil && (a.conflictStageTab == 3 || a.conflictResolverActive())
}

// contextualChangesBindings lists only shortcuts registered by the active
// editor scope. Ordinary Changes commands do not leak into Result's modified
// conflict shortcuts, and ordinary files do not advertise unavailable Alt+1…4.
func (a *app) contextualChangesBindings(bindings []keyBinding) []keyBinding {
	conflictKeys := map[string]bool{
		"F7 / Shift+F7": true, "Alt+1 / Alt+2": true, "Alt+3 / Alt+4": true, "Alt+Z": true,
	}
	active := a.inlineConflictResultActive()
	kept := make([]keyBinding, 0, len(bindings))
	for _, binding := range bindings {
		if conflictKeys[binding.keys] == active {
			kept = append(kept, binding)
		}
	}
	return kept
}

// changesActionHelp explains action scope without inventing keyboard
// shortcuts. Empty keys render as explanatory rows, not as key chips.
func (a *app) changesActionHelp() []keyBinding {
	if a.conflictSides != nil {
		return []keyBinding{
			{label: "Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead."},
		}
	}
	if a.conflictState != nil {
		return []keyBinding{
			{label: "Undo resolution restores Result to before the last hunk pick. It does not change the index or Git operation history; Undo can also reverse Restore initial conflict."},
			{label: "Restore initial conflict resets Result to the conflict first opened, including markers removed by earlier picks. It does not reset a branch, index, or commit."},
			{label: "Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead."},
		}
	}
	return []keyBinding{
		{label: "Stage hunk applies only the current hunk to the index. Unstage hunk reverses only that index hunk and leaves its content in the working tree."},
		{label: "Discard hunk asks for confirmation, removes only the current working-tree hunk, leaves the index untouched, and can be undone with Ctrl+Z."},
	}
}

func matchingKeyBindings(group keyBindingGroup, filter string) []keyBinding {
	if filter == "" {
		return group.bindings
	}
	matches := make([]keyBinding, 0, len(group.bindings))
	for _, binding := range group.bindings {
		haystack := strings.ToLower(tr(group.title) + " " + binding.keys + " " + tr(binding.label))
		if strings.Contains(haystack, filter) {
			matches = append(matches, binding)
		}
	}
	return matches
}

// keyBindingRow is one shortcut: its keys in a chip, then what they do.
func (a *app) keyBindingRow(binding keyBinding) {
	type rowState struct {
		editing, recording, customized bool
		err                            string
	}
	ref, customizable := keyCommandRefByID(binding.id)
	ui.DynamicOn(live(func() rowState {
		state := rowState{editing: a.keyEdit.editing}
		if state.editing && customizable {
			state.recording = a.keyEdit.recording == ref.id
			_, state.customized = a.settings.KeyBindings[ref.id]
			if a.keyEdit.errID == ref.id {
				state.err = a.keyEdit.err
			}
		}
		return state
	}), func(state rowState) {
		if state.editing && customizable {
			a.keyBindingEditRow(ref, binding, state.recording, state.customized, state.err, true)
		} else {
			keyBindingDisplayRow(binding, state.editing)
		}
	})
}

func keyBindingDisplayRow(binding keyBinding, editing bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(4, 6)).Children(func() {
		// A row that cannot change shows the same controls, disabled. A note
		// without a key has none.
		if editing && binding.keys != "" {
			keyFixedControls(binding)
		}
		if binding.keys == "" {
			ui.Icon(questionIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			return
		}
		fixed := editing && binding.id == ""
		chip := ui.Box().Style(s.Width(150), s.Padding(3, 8), cockpitRadius(-1), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		if fixed {
			chip.Tooltip(tr("This key is built in and cannot be changed yet"))
		}
		chip.Children(func() {
			if fixed {
				keyChipTextColor(binding.keys, s.Palette.TextMuted)
			} else {
				keyChipText(binding.keys)
			}
		})
		if editing {
			keyActionCell(func() {})
			keyActionCell(func() {})
		}
		ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
	})
}

func (a *app) keybindingsFooter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		a.hotkeysSwitch()
		ui.Spacer()
		ui.Show(live(func() bool { return a.keyEdit.editing }), func() {
			navButton("").Style(s.Gap(6)).Label(tr("Restore all defaults")).
				Tooltip(tr("Remove every customized key and use the defaults again")).
				Disabled(live(func() bool { return len(a.settings.KeyBindings) == 0 })).OnClick(handler(a.restoreCommandKeys)).
				Children(func() {
					ui.Icon(revertIcon).Style(s.FontSize(14))
					ui.Text(tr("Restore defaults"))
				})
		})
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeKeybindings))
	})
}

// keyBindingEditRow is one customizable action while the dialog is in its
// customizing mode. The key to record sits where the chip does, so the
// descriptions stay in one column; the small buttons follow the description.
// picks has a box to select it for a change of several at once.
func (a *app) keyBindingEditRow(ref keyCommandRef, binding keyBinding, recording, customized bool, refusedReason string, picks bool) {
	bound := a.keysOf(ref.id)
	refused := refusedReason != ""
	ui.Column().Key("key-edit:"+ref.id).Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(2, 6)).Children(func() {
			selected := bindFunc(func() bool { return a.keyEdit.selected[ref.id] }, func(on bool) {
				if on {
					if a.keyEdit.selected == nil {
						a.keyEdit.selected = map[string]bool{}
					}
					a.keyEdit.selected[ref.id] = true
				} else {
					delete(a.keyEdit.selected, ref.id)
				}
			})
			if picks {
				recordedInput(ui.Checkbox(selected, "")).Label(trf("Select %s", tr(ref.label))).Tooltip(tr("Select for a bulk change"))
			}
			enabled := bindFunc(func() bool { return !a.shortcutDisabled(ref.id) }, func(on bool) {
				a.setShortcutsDisabled([]string{ref.id}, !on)
			})
			recordedInput(ui.Switch(enabled, "")).Label(trf("Enable %s", tr(ref.label))).Tooltip(tr("Turn this shortcut on or off"))
			if recording {
				a.keySlotRecorder(ref, 0, refused)
			} else {
				text := tr("Not set")
				if len(bound) > 0 {
					text = keyDefinitionChord(ref, bound[0])
				}
				border := s.Palette.Border
				if refused {
					border = s.Palette.Danger
				}
				navButtonBase().Label(trf("Record shortcut for %s", tr(ref.label))).Tooltip(tr("Click, then press a shortcut")).
					Style(s.Width(keySlotWidth), s.MinWidth(keySlotWidth), s.Height(30), s.Gap(6), s.Padding(3, 8),
						cockpitRadius(-1), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(border),
						s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(handler(func() {
					a.beginKeyRecording(ref, 0)
				})).Children(func() {
					ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					keyChipText(text).Style(s.Ellipsis("…"), s.Grow(1))
				})
			}
			keyActionCell(func() {
				flatIconButton(trf("Clear %s shortcut", tr(ref.label)), "Remove this key so the action has none", trashIcon, 13, 4,
					func() bool { return len(bound) == 0 }, func() { a.setCommandKey(ref, 0, nil) })
			})
			keyActionCell(func() {
				if customized {
					flatIconButton(trf("Reset %s shortcuts", tr(ref.label)), "Restore this action's default shortcuts", revertIcon, 13, 4,
						nil, func() { a.resetCommandKey(ref) })
				}
			})
			ui.Text(tr(binding.label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		})
		if refused {
			ui.Text(refusedReason).Style(s.TextColor(s.Palette.Danger), smallText(1), s.Padding(0, 6, 4))
		}
	})
}

// keyFixedControls are the select box and on/off switch of a built-in key:
// shown so the row reads like the others, and disabled. The tooltip is on a
// wrapper, as a disabled control takes no pointer of its own.
func keyFixedControls(binding keyBinding) {
	why := tr("This key is built in and cannot be changed yet")
	ui.Row().Style(s.Cursor(s.CursorNotAllowed)).Tooltip(why).Children(func() {
		ui.Checkbox(ui.NewSignal(false), "").Disabled(true).Label(trf("Select %s", tr(binding.label)))
	})
	ui.Row().Style(s.Cursor(s.CursorNotAllowed)).Tooltip(why).Children(func() {
		ui.Switch(ui.NewSignal(true), "").Disabled(true).Label(trf("Enable %s", tr(binding.label)))
	})
}

// keySlotWidth fits the longest chord and the recording prompt.
const keySlotWidth = 150

func (a *app) keySlotRecorder(ref keyCommandRef, slot int, refused bool) {
	border := s.Palette.Accent
	if refused {
		border = s.Palette.Danger
	}
	input := navButtonBase().Style(s.Width(keySlotWidth), s.MinWidth(keySlotWidth), s.Height(30), s.Gap(5),
		s.Padding(2, 7), s.BorderWidth(1), s.BorderColor(border), cockpitRadius(0), s.Background(border.Alpha(0.09))).
		AutoFocus().Label(trf("Record shortcut for %s", tr(ref.label))).Tooltip(tr("Escape cancels; Backspace clears this shortcut"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(tr("Press a shortcut")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
	})
	input.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		taken := a.keyCaptureEvent(ref, slot, ui.InputEvent{
			Kind: ui.InputKeyDown, Key: event.Key, Code: event.Code, Physical: event.Physical, Mods: event.Mods, Repeat: event.Repeat,
		})
		redraw()
		return taken
	}))
}

// keyChipText draws a key in its chip. A single letter is easy to misread at
// the usual size, so it is drawn larger, and a capital (Shift and the letter)
// in bold, so p and P cannot be mistaken for each other.
func keyChipText(text string) ui.Element {
	return keyChipTextColor(text, s.Palette.Accent)
}

func keyChipTextColor(text string, color s.Color) ui.Element {
	letter := len(text) == 1 && (text[0] >= 'a' && text[0] <= 'z' || text[0] >= 'A' && text[0] <= 'Z')
	element := ui.Text(text).Style(s.SingleLine(true), s.TextColor(color), smallText(1))
	if letter {
		element.Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 1) }))
		if text[0] <= 'Z' {
			element.Style(s.FontWeight(s.Bold))
		}
	}
	return element
}

// keyActionCell gives a row's small buttons a fixed width, so the key boxes of
// rows with and without them line up.
func keyActionCell(content func()) {
	ui.Row().Style(s.Width(28), s.MinWidth(28), s.Height(28), s.Justify(s.Center), s.Align(s.Center)).Children(content)
}

// keyEditToggle is the header button that turns customizing on and off, so a
// key is never changed by an accidental click while reading the list.
func (a *app) keyEditToggle() {
	editing := live(func() bool { return a.keyEdit.editing })
	label := func() string {
		if editing() {
			return tr("Finish customizing")
		}
		return tr("Customize keys")
	}
	navButtonBase().Label(label).Tooltip(label).Checked(editing).Style(s.Padding(6), cockpitRadius(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.Accent.Alpha(0.18)))).
		OnClick(handler(func() {
			a.keyEdit.editing = !a.keyEdit.editing
			a.stopKeyRecording()
		})).Children(func() {
		ui.Icon(editIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
	})
}

// keySearchRecorder is the filter while it waits for a key press: the keys
// pressed become the filter, so a shortcut can be found by its keys and not
// only by its words.
func (a *app) keySearchRecorder() {
	input := navButtonBase().Style(s.Height(32), s.Gap(6), s.Padding(3, 10), s.Grow(1), s.MinWidth(0),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent), cockpitRadius(0), s.Background(s.Palette.Accent.Alpha(0.09))).
		AutoFocus().Label(tr("Find a shortcut by pressing it")).Tooltip(tr("Escape stops searching by key; Backspace clears the keys"))
	input.Children(func() {
		ui.Icon(keyboardIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
		ui.Text(live(func() string {
			if a.keyEdit.searchLabel == "" {
				return tr("Press the shortcut you are looking for")
			}
			return a.keyEdit.searchLabel
		})).Style(s.TextColor(func() s.Color {
			trackUI()
			if a.keyEdit.searchLabel != "" {
				return s.Palette.Accent
			}
			return s.Palette.TextMuted
		}), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
	})
	input.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		key := event.Key
		if key == ui.KeyUnknown {
			key = event.Physical
		}
		switch {
		case event.Repeat || key == ui.KeyUnknown:
			return true
		case key == ui.KeyEscape && event.Mods == 0:
			a.keyEdit.searchByKey, a.keyEdit.searchChord, a.keyEdit.searchLabel = false, "", ""
		case key == ui.KeyBackspace && event.Mods == 0:
			a.keyEdit.searchChord, a.keyEdit.searchLabel = "", ""
		case key == ui.KeyTab && event.Mods == 0:
			return false
		default:
			label := boundKeyLabel(boundKey{event.Mods, key})
			a.keyEdit.searchChord, a.keyEdit.searchLabel = normalizeChord(label), label
		}
		redraw()
		return true
	}))
}

// normalizeChord puts a key's spelling in one form, so the keys pressed can be
// compared with the ones the list shows: a letter keeps its case (p and P are
// different keys), Shift and a letter is the capital, and the rest ignores case.
func normalizeChord(text string) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, "Cmd/Ctrl", "Ctrl")
	text = strings.ReplaceAll(text, "Cmd", "Ctrl")
	if len(text) == 1 {
		return text
	}
	if rest, ok := strings.CutPrefix(text, "Shift+"); ok && len(rest) == 1 && rest[0] >= 'A' && rest[0] <= 'Z' {
		return rest
	}
	lower := strings.ToLower(text)
	if lower == "esc" {
		return "escape"
	}
	return lower
}

// bindingHasChord reports whether one of the keys a binding is shown with is
// the chord pressed; a binding lists alternatives separated by " / ".
func bindingHasChord(keys, chord string) bool {
	for _, alternative := range strings.Split(keys, " / ") {
		if normalizeChord(alternative) == chord {
			return true
		}
	}
	return false
}

// visibleShortcutIDs are the actions the dialog lists now, after the filter.
func (a *app) visibleShortcutIDs() []string {
	filter := strings.ToLower(strings.TrimSpace(a.keybindingFilter))
	seen := map[string]bool{}
	var ids []string
	for _, group := range a.visibleKeyBindingGroups() {
		for _, binding := range matchingKeyBindings(group, filter) {
			if _, ok := keyCommandRefByID(binding.id); ok && !seen[binding.id] {
				seen[binding.id] = true
				ids = append(ids, binding.id)
			}
		}
	}
	return ids
}

// keybindingsBulkBar switches several shortcuts on or off at once: tick rows
// (or take every row the filter leaves), then enable or disable the ticked.
func (a *app) keybindingsBulkBar() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		count := live(func() int { return len(a.keyEdit.selected) })
		ui.Text(func() string { return trf("%d selected", count()) }).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		allShown := func(shown []string) bool {
			if len(shown) == 0 {
				return false
			}
			for _, id := range shown {
				if !a.keyEdit.selected[id] {
					return false
				}
			}
			return true
		}
		shown := live(a.visibleShortcutIDs)
		navButtonBase().Disabled(func() bool { return len(shown()) == 0 }).
			Tooltip(func() string {
				if allShown(shown()) {
					return tr("Untick every shortcut the filter shows")
				}
				return tr("Tick every shortcut the filter shows")
			}).OnClick(handler(func() {
			ids := a.visibleShortcutIDs()
			if allShown(ids) {
				for _, id := range ids {
					delete(a.keyEdit.selected, id)
				}
				return
			}
			if a.keyEdit.selected == nil {
				a.keyEdit.selected = map[string]bool{}
			}
			for _, id := range ids {
				a.keyEdit.selected[id] = true
			}
		})).Children(func() {
			ui.Text(func() string {
				if allShown(shown()) {
					return tr("Deselect all")
				}
				return tr("Select all shown")
			})
		})
		empty := func() bool { return count() == 0 }
		navButton(tr("Clear selection")).Disabled(empty).OnClick(handler(func() { a.keyEdit.selected = nil }))
		for _, label := range []string{"Enable selected", "Disable selected"} {
			navButton(tr(label)).Disabled(empty).OnClick(handler(func() {
				chosen := make([]string, 0, len(a.keyEdit.selected))
				for id := range a.keyEdit.selected {
					chosen = append(chosen, id)
				}
				a.setShortcutsDisabled(chosen, label == "Disable selected")
			}))
		}
		ui.Show(live(func() bool { return len(a.settings.DisabledKeys) > 0 }), func() {
			ui.Text(live(func() string { return trf("%d shortcuts are off", len(a.settings.DisabledKeys)) })).
				Style(s.TextColor(s.Palette.Warning), smallText(1))
		})
	})
}

// registerHelpOverlayKeys keeps F1 and "?" opening the shortcut lists over an
// overlay, which takes the window's own shortcuts while it is open. "?" stays
// text in a field that takes it.
func (a *app) registerHelpOverlayKeys(back ui.Element) {
	window := ui.Current()
	back.OverlayShortcut(0, ui.KeyF1, handler(a.openKeybindings))
	back.OverlayShortcut(ui.Shift, ui.KeySlash, handler(func() {
		if !window.FocusTakesText() {
			a.openCurrentKeybindings()
		}
	}))
}
