package app

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const editorShortcutOutlineID = "editor.outline"

const (
	editorShortcutBookmarkToggleID   = "editor.bookmark.toggle"
	editorShortcutBookmarkNextID     = "editor.bookmark.next"
	editorShortcutBookmarkPreviousID = "editor.bookmark.previous"

	editorShortcutWorkspaceSymbolsID = "editor.workspaceSymbols"
	editorShortcutReferencesID       = "editor.references"
	editorShortcutImplementationID   = "editor.implementation"
	editorShortcutTypeDefinitionID   = "editor.typeDefinition"
	editorShortcutCallHierarchyID    = "editor.callHierarchy"
	editorShortcutPeekDefinitionID   = "editor.peekDefinition"
	editorShortcutFormatID           = "editor.formatDocument"
	editorShortcutReopenTabID        = "editor.reopenClosedTab"
	editorShortcutCompareSavedID     = "editor.compareSaved"
)

// editorShortcutAction is intentionally application data, not an arbitrary
// command string from a settings file. command is zero only for an app-owned
// editor action such as Outline; its bindings live on the editor pane.
type editorShortcutAction struct {
	id      string
	label   string
	command editor.Command
}

// editorCommonShortcutActions are the ones the shortcut help always lists.
func editorCommonShortcutActions() []editorShortcutAction {
	return []editorShortcutAction{
		{id: editor.MoveLinesUp.String(), label: "Move line up", command: editor.MoveLinesUp},
		{id: editor.MoveLinesDown.String(), label: "Move line down", command: editor.MoveLinesDown},
		{id: editor.DuplicateLinesUp.String(), label: "Duplicate line up", command: editor.DuplicateLinesUp},
		{id: editor.DuplicateLinesDown.String(), label: "Duplicate line down", command: editor.DuplicateLinesDown},
		{id: editor.ToggleComment.String(), label: "Toggle line comment", command: editor.ToggleComment},
		{id: editorShortcutOutlineID, label: "Open Outline"},
		{id: editorShortcutWorkspaceSymbolsID, label: "Go to symbol in the workspace"},
		{id: editorShortcutReferencesID, label: "Find References"},
		{id: editorShortcutImplementationID, label: "Go to Implementation"},
		{id: editorShortcutTypeDefinitionID, label: "Go to Type Definition"},
		{id: editorShortcutCallHierarchyID, label: "Show Call Hierarchy"},
		{id: editorShortcutPeekDefinitionID, label: "Peek Definition"},
		{id: editorShortcutFormatID, label: "Format Document"},
		{id: editorShortcutReopenTabID, label: "Reopen Closed Tab"},
		{id: editorShortcutCompareSavedID, label: "Compare with Saved File"},
		{id: editorShortcutBookmarkToggleID, label: "Toggle bookmark"},
		{id: editorShortcutBookmarkNextID, label: "Next bookmark"},
		{id: editorShortcutBookmarkPreviousID, label: "Previous bookmark"},
	}
}

func editorShortcutActionForID(id string) (editorShortcutAction, bool) {
	for _, action := range editorShortcutActions() {
		if action.id == id {
			return action, true
		}
	}
	return editorShortcutAction{}, false
}

// editorShortcutDefaults relies on MyGo's platform keymap, so future macOS
// and PC conventions come along automatically. Only app actions need their
// own fallback here. The returned slice is safe to change during resolution.
func editorShortcutBaseDefaults(action editorShortcutAction) []editor.Binding {
	if action.id == editorShortcutOutlineID {
		// Outline yields Ctrl+Shift+O to the editor's own go to symbol.
		return []editor.Binding{{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyE}}
	}
	switch action.id {
	case editorShortcutWorkspaceSymbolsID:
		return []editor.Binding{{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyT}}
	case editorShortcutReferencesID:
		return []editor.Binding{{Mods: ui.Shift, Key: ui.KeyF12}}
	case editorShortcutImplementationID:
		return []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyF12}}
	case editorShortcutTypeDefinitionID, editorShortcutFormatID, editorShortcutCompareSavedID:
		return nil // free for the user to choose
	case editorShortcutReopenTabID:
		return []editor.Binding{{Mods: ui.Cmd | ui.Shift, Key: ui.KeyW}}
	case editorShortcutPeekDefinitionID:
		return []editor.Binding{{Mods: ui.Alt, Key: ui.KeyF12}}
	case editorShortcutCallHierarchyID:
		return []editor.Binding{{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyH}}
	case editorShortcutBookmarkToggleID:
		return []editor.Binding{{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyK}}
	case editorShortcutBookmarkNextID:
		return []editor.Binding{{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyBracketRight}}
	case editorShortcutBookmarkPreviousID:
		return []editor.Binding{{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyBracketLeft}}
	}
	var bindings []editor.Binding
	for _, binding := range editor.DefaultBindings() {
		if binding.Command == action.command {
			bindings = append(bindings, binding)
		}
	}
	return bindings
}

func editorShortcutDefaults(action editorShortcutAction) []editor.Binding {
	return append(editorShortcutBaseDefaults(action), editorShortcutPreferredDefault(action, nil)...)
}

func editorShortcutResolvedDefaults(action editorShortcutAction, assigned map[string][]editor.Binding) []editor.Binding {
	return append(editorShortcutBaseDefaults(action), editorShortcutPreferredDefault(action, assigned)...)
}

// editorShortcutPreferredDefault adds familiar alternatives without taking a
// shortcut away from an existing editor command. Custom overrides still
// replace both these alternatives and the native defaults for that action.
func editorShortcutPreferredDefault(action editorShortcutAction, assigned map[string][]editor.Binding) []editor.Binding {
	preferred := editor.Binding{}
	switch action.command {
	case editor.MoveLinesUp:
		preferred = editor.Binding{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyUp, Command: action.command}
	case editor.MoveLinesDown:
		preferred = editor.Binding{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyDown, Command: action.command}
	case editor.DuplicateLinesDown:
		preferred = editor.Binding{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyD, Command: action.command}
	default:
		return nil
	}
	for _, existing := range editor.DefaultBindings() {
		if existing.Mods == preferred.Mods && existing.Key == preferred.Key {
			return nil
		}
	}
	for id, choices := range assigned {
		if id == action.id {
			continue
		}
		for _, choice := range choices {
			if choice.Mods == preferred.Mods && choice.Key == preferred.Key {
				return nil
			}
		}
	}
	return []editor.Binding{preferred}
}

// editorShortcutChord writes a shortcut as the settings store it. One of two
// keys pressed in turn is written with a space, as "ctrl+k ctrl+0".
func editorShortcutChord(binding editor.Binding) string {
	first := editorShortcutKey(binding)
	if binding.ThenKey == 0 || first == "" {
		return first
	}
	second := editorShortcutKey(editor.Binding{Mods: binding.ThenMods, Key: binding.ThenKey})
	if second == "" {
		return ""
	}
	return first + " " + second
}

func editorShortcutKey(binding editor.Binding) string {
	name, ok := keyDisplayNames[binding.Key]
	if !ok {
		return ""
	}
	parts := make([]string, 0, 5)
	if binding.Mods&ui.Ctrl != 0 {
		parts = append(parts, "ctrl")
	}
	if binding.Mods&ui.Alt != 0 {
		parts = append(parts, "alt")
	}
	if binding.Mods&ui.Shift != 0 {
		parts = append(parts, "shift")
	}
	if binding.Mods&ui.Super != 0 {
		parts = append(parts, "super")
	}
	return strings.ToLower(strings.Join(append(parts, name), "+"))
}

func editorShortcutDisplay(binding editor.Binding) string {
	if binding.ThenKey != 0 {
		return editorShortcutDisplay(editor.Binding{Mods: binding.Mods, Key: binding.Key}) + " " +
			editorShortcutDisplay(editor.Binding{Mods: binding.ThenMods, Key: binding.ThenKey})
	}
	label := customCommandDisplayKey(editorShortcutKey(binding))
	if ui.Cmd == ui.Super && binding.Mods&ui.Super != 0 {
		label = strings.ReplaceAll(label, "Super", "Cmd")
	}
	switch binding.Key {
	case ui.KeyUp:
		label = strings.TrimSuffix(label, "Up") + "↑"
	case ui.KeyDown:
		label = strings.TrimSuffix(label, "Down") + "↓"
	case ui.KeyLeft:
		label = strings.TrimSuffix(label, "Left") + "←"
	case ui.KeyRight:
		label = strings.TrimSuffix(label, "Right") + "→"
	}
	return label
}

func editorShortcutDisplayList(bindings []editor.Binding) []string {
	labels := make([]string, len(bindings))
	for i, binding := range bindings {
		labels[i] = editorShortcutDisplay(binding)
	}
	return labels
}

func parseEditorShortcut(text string) (editor.Binding, error) {
	// "ctrl + d" is one key, "ctrl+k ctrl+0" two.
	keys := strings.Fields(strings.NewReplacer(" +", "+", "+ ", "+").Replace(strings.TrimSpace(text)))
	if len(keys) == 2 {
		binding, err := parseEditorShortcut(keys[0])
		if err != nil {
			return editor.Binding{}, err
		}
		mods, key, ok := parseCustomCommandKey(keys[1])
		if !ok || editorShortcutKey(editor.Binding{Mods: mods, Key: key}) == "" {
			return editor.Binding{}, errors.New(tr("the key cannot be used as a shortcut"))
		}
		binding.ThenMods, binding.ThenKey = mods, key
		return binding, nil
	}
	mods, key, ok := parseCustomCommandKey(text)
	if !ok {
		return editor.Binding{}, errors.New(tr("shortcuts must be like ctrl+shift+d or alt+up"))
	}
	if mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && (key < ui.KeyF1 || key > ui.KeyF12) {
		return editor.Binding{}, errors.New(tr("typing keys need Ctrl, Alt, or Command as a modifier; Shift+letter types text"))
	}
	binding := editor.Binding{Mods: mods, Key: key}
	if editorShortcutChord(binding) == "" {
		return editor.Binding{}, errors.New(tr("the key cannot be used as a shortcut"))
	}
	return binding, nil
}

type editorShortcutIssue struct {
	actionID string
	text     string
}

func (i *editorShortcutIssue) Error() string { return i.text }

func editorShortcutProblem(actionID, text string) *editorShortcutIssue {
	label := "Editor"
	if action, ok := editorShortcutActionForID(actionID); ok {
		label = tr(action.label)
	}
	return &editorShortcutIssue{actionID: actionID, text: trf("%s: %s", label, text)}
}

type editorShortcutResolution struct {
	byID   map[string][]editor.Binding
	native []editor.Binding
	issue  *editorShortcutIssue
}

type editorShortcutCandidate struct {
	id      string
	binding editor.Binding
}

func editorShortcutSignature(mods ui.Modifiers, key ui.Key, thenMods ui.Modifiers, thenKey ui.Key) string {
	return fmt.Sprintf("%d/%d:%d/%d", mods, key, thenMods, thenKey)
}

// editorShortcutMemo is the last overrides resolved: it is asked for on every
// key and every move of the caret to another line.
var editorShortcutMemo struct {
	sync.Mutex
	valid      bool
	overrides  map[string][]string
	resolution editorShortcutResolution
}

// resolveEditorShortcutOverrides is computeEditorShortcuts, remembered. The
// result is shared: callers do not change it.
func resolveEditorShortcutOverrides(overrides map[string][]string) editorShortcutResolution {
	memo := &editorShortcutMemo
	memo.Lock()
	defer memo.Unlock()
	if memo.valid && maps.EqualFunc(memo.overrides, overrides, slices.Equal) {
		return memo.resolution
	}
	resolution := computeEditorShortcuts(overrides)
	// A problem is told in the language of the moment, so it is not kept.
	memo.valid = resolution.issue == nil
	memo.overrides, memo.resolution = cloneEditorShortcutOverrides(overrides), resolution
	return resolution
}

// computeEditorShortcuts turns command-ID overrides into the small,
// high-priority keymap expected by editor.State. Every overriding command's
// old defaults are explicitly suppressed, while unrelated native defaults
// remain the engine's responsibility. Any issue rejects the whole draft.
func computeEditorShortcuts(overrides map[string][]string) editorShortcutResolution {
	resolution := editorShortcutResolution{byID: make(map[string][]editor.Binding)}
	failed := func(issue *editorShortcutIssue) editorShortcutResolution {
		resolution := editorShortcutResolution{issue: issue, byID: make(map[string][]editor.Binding)}
		for _, action := range editorShortcutActions() {
			resolution.byID[action.id] = editorShortcutDefaults(action)
		}
		return resolution
	}
	overridden := make(map[string][]editor.Binding)
	orderedActions := editorShortcutActions()
	for _, action := range orderedActions {
		raw, changed := overrides[action.id]
		if !changed {
			continue
		}
		if len(raw) > 2 {
			return failed(editorShortcutProblem(action.id, tr("choose at most two shortcuts")))
		}
		chords := make([]editor.Binding, 0, len(raw))
		for _, text := range raw {
			binding, err := parseEditorShortcut(text)
			if err != nil {
				return failed(editorShortcutProblem(action.id, err.Error()))
			}
			if binding.ThenKey != 0 && action.command == editor.NoCommand {
				return failed(editorShortcutProblem(action.id, tr("this action takes a single key combination")))
			}
			chords = append(chords, binding)
		}
		overridden[action.id] = chords
	}

	candidates := make([]editorShortcutCandidate, 0, len(editor.DefaultBindings())+len(overridden)*2)
	for _, binding := range editor.DefaultBindings() {
		id := binding.Command.String()
		if _, replaced := overridden[id]; !replaced {
			candidates = append(candidates, editorShortcutCandidate{id: id, binding: binding})
		}
	}
	for _, action := range orderedActions {
		chords, custom := overridden[action.id]
		if !custom {
			chords = editorShortcutResolvedDefaults(action, overridden)
		}
		for _, binding := range chords {
			binding.Command = action.command
			candidates = append(candidates, editorShortcutCandidate{id: action.id, binding: binding})
		}
	}
	claims := make(map[string]string, len(candidates))
	// prefixes are who begins a chord with a key, and singles who has it alone.
	prefixes, singles := make(map[string][]string), make(map[string]string)
	for _, candidate := range candidates {
		binding := candidate.binding
		prefix := editorShortcutSignature(binding.Mods, binding.Key, 0, 0)
		signature := editorShortcutSignature(binding.Mods, binding.Key, binding.ThenMods, binding.ThenKey)
		if previous, exists := claims[signature]; exists {
			if previous == candidate.id {
				if _, customized := overridden[candidate.id]; customized {
					return failed(editorShortcutProblem(candidate.id, trf("%s is assigned twice", editorShortcutDisplay(binding))))
				}
			} else {
				return failed(editorShortcutProblem(candidate.id, trf("%s is already assigned to %s",
					editorShortcutDisplay(binding), editorShortcutOwner(previous))))
			}
		}
		claims[signature] = candidate.id
		if binding.ThenKey == 0 {
			for _, previous := range prefixes[prefix] {
				if previous != candidate.id {
					return failed(editorShortcutProblem(candidate.id, trf("%s begins a chord already used by %s",
						editorShortcutDisplay(binding), editorShortcutOwner(previous))))
				}
			}
			singles[prefix] = candidate.id
			continue
		}
		if previous, exists := singles[prefix]; exists && previous != candidate.id {
			return failed(editorShortcutProblem(candidate.id, trf("%s is already assigned to %s",
				editorShortcutDisplay(editor.Binding{Mods: binding.Mods, Key: binding.Key}), editorShortcutOwner(previous))))
		}
		prefixes[prefix] = append(prefixes[prefix], candidate.id)
	}

	for _, action := range orderedActions {
		chords, custom := overridden[action.id]
		if !custom {
			chords = editorShortcutResolvedDefaults(action, overridden)
		}
		resolution.byID[action.id] = append([]editor.Binding(nil), chords...)
		for index := range resolution.byID[action.id] {
			resolution.byID[action.id][index].Command = action.command
		}
		if !custom {
			resolution.native = append(resolution.native, editorShortcutPreferredDefault(action, overridden)...)
		}
		if !custom || action.command == editor.NoCommand {
			continue
		}
		for _, binding := range chords {
			binding.Command = action.command
			resolution.native = append(resolution.native, binding)
		}
		for _, binding := range editorShortcutDefaults(action) {
			binding.Command = editor.NoCommand
			resolution.native = append(resolution.native, binding)
		}
	}
	return resolution
}

func editorShortcutOwner(id string) string {
	if action, ok := editorShortcutActionForID(id); ok {
		return tr(action.label)
	}
	command, ok := editor.CommandNamed(id)
	if !ok {
		return tr("another editor command")
	}
	return humanizeEditorCommand(command.String())
}

// Names remain compact for conflicts without requiring every native editor
// command to become a separate settings row in this first customization pass.
func humanizeEditorCommand(name string) string {
	words := make([]string, 0, len(name)/2)
	start := 0
	for i, r := range name {
		if i > start && r >= 'A' && r <= 'Z' {
			words = append(words, strings.ToLower(name[start:i]))
			start = i
		}
	}
	if start < len(name) {
		words = append(words, strings.ToLower(name[start:]))
	}
	return strings.Join(words, " ")
}

func cloneEditorShortcutOverrides(overrides map[string][]string) map[string][]string {
	if len(overrides) == 0 {
		return nil
	}
	cloned := make(map[string][]string, len(overrides))
	for id, chords := range overrides {
		cloned[id] = append([]string{}, chords...)
	}
	return cloned
}

func (a *app) applyCodeEditorShortcuts(state *editor.State) {
	if state == nil {
		return
	}
	resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
	state.Bindings = resolution.native
}

func (a *app) outlineShortcutBindings() []editor.Binding {
	resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
	if a.settings.DisableShortcuts {
		return nil
	}
	return resolution.byID[editorShortcutOutlineID]
}

func (a *app) codeEditorOutlineShortcuts(pane ui.Element) {
	// The bindings are read as the key arrives, so one changed in Settings
	// takes effect on the pane that is already showing.
	open := handler(func() { a.openLanguageSymbols(a.activeCodeDocument()) })
	pane.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		for _, binding := range a.outlineShortcutBindings() {
			if event.Mods == binding.Mods && event.Key == binding.Key {
				open()
				return true
			}
		}
		return false
	}))
}

func (a *app) editorShortcutHelpGroup() keyBindingGroup {
	resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
	group := keyBindingGroup{title: "Code editor", icon: fileBracesIcon}
	common := len(editorCommonShortcutActions())
	for i, action := range editorShortcutActions() {
		// The rest is long, and in Settings: only what was changed is told.
		if _, customized := a.settings.EditorKeyBindings[action.id]; i >= common && !customized {
			continue
		}
		bindings := resolution.byID[action.id]
		if action.command == editor.NoCommand && a.settings.DisableShortcuts {
			bindings = nil
		}
		labels := editorShortcutDisplayList(bindings)
		if len(labels) == 0 && a.settings.DisableShortcuts && action.command != editor.NoCommand {
			continue
		}
		keys := strings.Join(labels, " / ")
		if keys == "" {
			keys = tr("Unassigned")
		}
		group.bindings = append(group.bindings, keyBinding{keys: keys, label: action.label})
	}
	return group
}
