package app

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// settingsImportItem is one thing an import changes, as the preview shows it.
type settingsImportItem struct {
	title string
	// detail says what is there now and what comes.
	detail string
	// commands are the programs it runs, whole.
	commands []string
	// weaker is set for a change that takes a safeguard away.
	weaker bool
}

// transferPart is a part of the settings the user can import by itself.
type transferPart struct {
	id, title string
	// runs is set for what runs programs: it is code, and is never ticked for
	// the user.
	runs bool
	// merge puts the file's values into next and says what that changes. It must
	// not write into the lists and maps next has. nil takes over every value.
	merge func(next *appSettings, in *settingsImport, effects map[string]string) []settingsImportItem
}

// settingsSectionList has the sections in the order they are merged and shown:
// the themes and effects come before the choice of one.
var settingsSectionList []transferPart

func init() {
	settingsSectionList = []transferPart{
		{id: transferThemes, title: "Custom themes", merge: mergeThemes},
		{id: transferAppearance, title: "Appearance", merge: mergeAppearance},
		{id: transferLayout, title: "Lists, diffs and sidebar", merge: mergeLayout},
		{id: transferBehavior, title: "Behavior"},
		{id: transferEditor, title: "Editor"},
		{id: transferKeys, title: "Keyboard shortcuts", merge: mergeShortcuts},
		{id: transferSnippets, title: "Code snippets", merge: mergeSnippets},
		{id: transferHosting, title: "Git hosting and issue trackers", merge: mergeHosting},
		{id: transferSSH, title: "SSH profiles", merge: mergeSSHProfiles},
		{id: transferSafety, title: "Safety and confirmations", merge: mergeSafety},
		{id: transferEffects, title: "Custom background effects", runs: true, merge: previewEffects},
		{id: transferHooks, title: "Hooks", runs: true, merge: mergeHooks},
		{id: transferCommands, title: "Custom commands", runs: true, merge: mergeCustomCommands},
		{id: transferFormatters, title: "Formatters", runs: true, merge: mergeFormatters},
		{id: transferServers, title: "Language servers", runs: true, merge: mergeLanguageServers},
		{id: transferEditors, title: "External editors", runs: true, merge: mergeEditors},
	}
}

// settingsImportSection is a section of the file in the preview.
type settingsImportSection struct {
	transferPart
	items  []settingsImportItem
	weaker bool
	// on is the tick.
	on bool
}

// settingsImportPreview is what the whole file would change, by section. A
// section that runs programs or takes a safeguard away waits for the user's tick.
func settingsImportPreview(current appSettings, in *settingsImport) ([]settingsImportSection, error) {
	next, err := cloneSettings(current)
	if err != nil {
		return nil, err
	}
	effects := knownEffects(in.effects)
	for _, effect := range in.effects {
		if effects[effect.ID] == "" {
			// It is new, and gets its name in the settings as it is added.
			effects[effect.ID] = customBackdropPrefix + effect.ID
		}
	}
	var sections []settingsImportSection
	for _, section := range settingsSectionList {
		if !in.holds(section.id) {
			continue
		}
		shown := settingsImportSection{transferPart: section, items: section.apply(&next, in, effects)}
		shown.weaker = slices.ContainsFunc(shown.items, func(item settingsImportItem) bool { return item.weaker })
		shown.on = len(shown.items) > 0 && !shown.runs && !shown.weaker
		sections = append(sections, shown)
	}
	return sections, nil
}

// holds reports whether the file has anything of a section.
func (in *settingsImport) holds(section string) bool {
	if section == transferEffects {
		return len(in.effects) > 0
	}
	return slices.ContainsFunc(settingFields(), func(f settingField) bool { return f.section == section && in.has(f.name) })
}

func (section transferPart) apply(next *appSettings, in *settingsImport, effects map[string]string) []settingsImportItem {
	if section.merge != nil {
		return section.merge(next, in, effects)
	}
	return takeValues(next, in, section.id)
}

// mergeSettingsImport is current with the chosen sections of the file. effects
// are the settings that name the file's effects here.
func mergeSettingsImport(current appSettings, in *settingsImport, chosen map[string]bool, effects map[string]string) (appSettings, error) {
	next, err := cloneSettings(current)
	if err != nil {
		return current, err
	}
	for _, section := range settingsSectionList {
		if chosen[section.id] && in.holds(section.id) {
			section.apply(&next, in, effects)
		}
	}
	return normalizeSettings(next), nil
}

// --- values ---

// invertedSettings are the switches whose label says the opposite of the field.
var invertedSettings = map[string]bool{
	"HideDiffTabs": true, "NoFoldSingleFolders": true, "DisableShortcuts": true, "QuitOnClose": true, "SimplePushConfirm": true,
	"PullWithoutAsking": true, "PushWithoutAsking": true, "HideCommitTypeTags": true, "HideCommitLines": true, "HideCommitTree": true, "NoHighlightChanges": true, "HideUserBanner": true,
	"HideUserBannerEmail": true, "HideHomeEmail": true, "DisableShortcutToasts": true, "HooksOff": true, "EditorWordCompletionOff": true,
	"EditorLinkedEditingOff": true, "HomeRecentHidden": true, "HomeBackgroundDisabled": true, "EditorErrorLensHideInExplorer": true,
	"SafetyJournalOff": true, "DesktopNotificationsOff": true, "NotifyOperationsOff": true, "NotifyReviewsOff": true,
	"ResumeAgentsOff": true, "OpenSpaceOnly": true, "AgentSoundsOff": true, "CopyToastsOff": true, "NotifyAgentWaitingOff": true, "NotifyAgentDoneOff": true, "NotifyTerminalCommandsOff": true, "NotifyTerminalProgramsOff": true,
	"NotifyChecksOff": true, "KeepAwakeOff": true, "MarkdownWebMediaOff": true,
}

var camelWord = regexp.MustCompile(`[a-z][A-Z]`)

// transferLabel is what the settings pages call a field, or else its name in
// the file.
func transferLabel(field settingField) string {
	switch field.name {
	case "SafetyJournalOff":
		return tr("Safety journal")
	case "EnableSafetyJournal":
		return tr("Full safety journal")
	}
	label := ""
	for candidate, fields := range settingsChangedFields {
		if slices.Contains(fields, field.name) && (label == "" || candidate < label) {
			label = candidate
		}
	}
	if label == "" {
		// openRepositoriesOnOverview reads as words.
		words := camelWord.ReplaceAllStringFunc(field.key, func(edge string) string { return edge[:1] + " " + strings.ToLower(edge[1:]) })
		return strings.ToUpper(words[:1]) + words[1:]
	}
	return tr(label)
}

// transferValue is a value in the preview.
func transferValue(value reflect.Value, inverted bool) string {
	switch value.Kind() {
	case reflect.Bool:
		if value.Bool() != inverted {
			return tr("On")
		}
		return tr("Off")
	case reflect.String:
		if value.String() == "" {
			return "–"
		}
		return visibleText(shorten(value.String(), 80))
	case reflect.Slice, reflect.Map, reflect.Pointer:
		if value.IsNil() || value.Kind() != reflect.Pointer && value.Len() == 0 {
			return "–"
		}
	}
	data, _ := json.Marshal(value.Interface())
	return visibleText(shorten(string(data), 80))
}

func fromTo(now, then string) string { return now + " → " + then }

// takeValues puts the file's values of a section's fields in place of the
// current ones, except for those the caller merges itself.
func takeValues(next *appSettings, in *settingsImport, section string, except ...string) (items []settingsImportItem) {
	now, incoming := reflect.ValueOf(next).Elem(), reflect.ValueOf(in.settings)
	for _, field := range settingFields() {
		if field.section != section || !in.has(field.name) || slices.Contains(except, field.name) {
			continue
		}
		old, value := now.Field(field.index), incoming.Field(field.index)
		if sameSetting(old, value) {
			continue
		}
		inverted := invertedSettings[field.name]
		items = append(items, settingsImportItem{title: transferLabel(field),
			detail: fromTo(transferValue(old, inverted), transferValue(value, inverted))})
		old.Set(value)
	}
	return items
}

// sameSetting compares two values as the file has them: no list and an empty
// one are the same.
func sameSetting(a, b reflect.Value) bool {
	if a.Kind() == reflect.Slice || a.Kind() == reflect.Map {
		if a.Len() == 0 && b.Len() == 0 {
			return true
		}
	}
	return reflect.DeepEqual(a.Interface(), b.Interface())
}

func sameJSON(a, b any) bool {
	one, _ := json.Marshal(a)
	two, _ := json.Marshal(b)
	return string(one) == string(two)
}

// mergeList puts the entries of the file into list: each in the place of the
// one that is the same thing, or at the end. An entry of list is replaced once,
// as names need not be unique. list itself stays as it is.
func mergeList[T any](list, incoming []T, find func(list []T, entry T) int, describe func(entry T, old *T) settingsImportItem) ([]T, []settingsImportItem) {
	merged := slices.Clone(list)
	// left are the entries not matched yet, and place where they are.
	left, place := slices.Clone(list), make([]int, len(list))
	for i := range place {
		place[i] = i
	}
	var items []settingsImportItem
	for _, entry := range incoming {
		at := slices.IndexFunc(left, func(other T) bool { return sameJSON(other, entry) })
		same := at >= 0
		if !same {
			at = find(left, entry)
		}
		if at < 0 {
			merged = append(merged, entry)
			item := describe(entry, nil)
			item.detail = strings.TrimPrefix(item.detail+" · "+tr("New"), " · ")
			items = append(items, item)
			continue
		}
		if !same {
			merged[place[at]] = entry
			item := describe(entry, &left[at])
			item.detail = strings.TrimPrefix(item.detail+" · "+tr("Replaces yours"), " · ")
			items = append(items, item)
		}
		left, place = slices.Delete(slices.Clone(left), at, at+1), slices.Delete(place, at, at+1)
	}
	return merged, items
}

func mergeThemes(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	next.CustomThemes, items = mergeList(next.CustomThemes, in.settings.CustomThemes,
		func(list []namedCustomTheme, theme namedCustomTheme) int {
			return slices.IndexFunc(list, func(other namedCustomTheme) bool { return other.Name == theme.Name })
		},
		func(theme namedCustomTheme, _ *namedCustomTheme) settingsImportItem {
			return settingsImportItem{title: visibleText(theme.Name)}
		})
	return items
}

// mergeAppearance keeps the current theme and background when the one of the
// file is a custom one that is not here.
func mergeAppearance(next *appSettings, in *settingsImport, effects map[string]string) []settingsImportItem {
	source := *in
	source.present = maps.Clone(in.present)
	if theme := in.settings.Theme; isCustomThemeValue(theme) && customThemeIndex(next.CustomThemes, theme) < 0 {
		delete(source.present, "Theme")
	}
	if id, custom := strings.CutPrefix(in.settings.BackdropEffect, customBackdropPrefix); custom {
		if source.settings.BackdropEffect = effects[id]; source.settings.BackdropEffect == "" {
			delete(source.present, "BackdropEffect")
		}
	}
	items := takeValues(next, &source, transferAppearance)
	for i := range items {
		// The preview names an effect as the user knows it.
		for _, effect := range in.effects {
			items[i].detail = strings.ReplaceAll(items[i].detail, customBackdropPrefix+effect.ID, visibleText(shorten(effect.Name, 60)))
		}
	}
	return items
}

func previewEffects(_ *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	known := knownEffects(in.effects)
	for _, effect := range in.effects {
		if known[effect.ID] == "" {
			items = append(items, settingsImportItem{title: visibleText(shorten(effect.Name, 80)),
				detail: trf("%d lines of shader code, checked before it shows", strings.Count(effect.Source, "\n")+1) + " · " + tr("New")})
		}
	}
	return items
}

func mergeShortcuts(next *appSettings, in *settingsImport, _ map[string]string) []settingsImportItem {
	keys := func(list []string, set bool) string {
		switch {
		case !set:
			return tr("Default")
		case len(list) == 0:
			return "–"
		}
		return visibleText(shorten(strings.Join(list, ", "), 80))
	}
	merge := func(current, incoming map[string][]string, allowed func(map[string][]string) bool) (map[string][]string, []settingsImportItem) {
		whole := maps.Clone(current)
		if whole == nil {
			whole = map[string][]string{}
		}
		maps.Copy(whole, incoming)
		// The keys of both may clash: then those that do are left as they are.
		oneByOne := !allowed(whole)
		merged := maps.Clone(current)
		if merged == nil {
			merged = map[string][]string{}
		}
		var items []settingsImportItem
		for _, id := range slices.Sorted(maps.Keys(incoming)) {
			old, had := current[id]
			if had && slices.Equal(old, incoming[id]) {
				continue
			}
			item := settingsImportItem{title: visibleText(shorten(id, 80)), detail: fromTo(keys(old, had), keys(incoming[id], true))}
			merged[id] = incoming[id]
			if oneByOne && !allowed(merged) {
				delete(merged, id)
				if had {
					merged[id] = old
				}
				item.detail = tr("Not taken over: it clashes with another shortcut")
			}
			items = append(items, item)
		}
		if len(merged) == 0 {
			merged = nil
		}
		return merged, items
	}
	items := takeValues(next, in, transferKeys, "KeyBindings", "EditorKeyBindings")
	var more []settingsImportItem
	next.KeyBindings, more = merge(next.KeyBindings, in.settings.KeyBindings, func(map[string][]string) bool { return true })
	items = append(items, more...)
	next.EditorKeyBindings, more = merge(next.EditorKeyBindings, in.settings.EditorKeyBindings, func(all map[string][]string) bool {
		return resolveEditorShortcutOverrides(all).issue == nil
	})
	return append(items, more...)
}

// mergeLayout takes over the values, and adds the file's commit tags to those
// that are here.
func mergeLayout(next *appSettings, in *settingsImport, _ map[string]string) []settingsImportItem {
	items := takeValues(next, in, transferLayout, "CommitTagRules")
	rules, more := mergeList(next.CommitTagRules, in.settings.CommitTagRules, commitTagRuleIndex,
		func(rule commitTagRule, _ *commitTagRule) settingsImportItem {
			return settingsImportItem{title: tr("Custom commit tags"), detail: fromTo(visibleText(shorten(strings.Join(rule.starts(), ", "), 80)), visibleText(rule.name()))}
		})
	next.CommitTagRules = rules
	return append(items, more...)
}

func mergeSnippets(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	next.EditorSnippets, items = mergeList(next.EditorSnippets, in.settings.EditorSnippets,
		func(list []editorSnippet, snippet editorSnippet) int {
			return slices.IndexFunc(list, func(other editorSnippet) bool {
				return other.Prefix == snippet.Prefix && strings.EqualFold(other.Files, snippet.Files)
			})
		},
		func(snippet editorSnippet, _ *editorSnippet) settingsImportItem {
			return settingsImportItem{title: visibleText(shorten(snippet.Prefix, 80)),
				detail: visibleText(shorten(cmp.Or(snippet.Description, snippet.Files), 80))}
		})
	return items
}

// --- connections ---

// mergeHosting never lets an entry of the file take the place of another
// server: its token in the keychain goes by the ID, and would be sent there. An
// account that is not the same server, by the same address, gets a new ID.
func mergeHosting(next *appSettings, in *settingsImport, _ map[string]string) []settingsImportItem {
	// The trackers first, as accounts name them.
	trackerIDs := map[string]string{issueHostSource: issueHostSource}
	trackers, items := slices.Clone(next.IssueTrackers), []settingsImportItem(nil)
	if in.has("IssueTrackers") {
		incoming := slices.Clone(in.settings.IssueTrackers)
		find := func(list []issueTracker, tracker issueTracker) int {
			return slices.IndexFunc(list, func(other issueTracker) bool { return strings.EqualFold(other.Name, tracker.Name) })
		}
		for i, tracker := range incoming {
			id := tracker.ID
			if at := find(trackers, tracker); at >= 0 {
				incoming[i].ID = trackers[at].ID
			} else if issueTrackerIndex(trackers, id) >= 0 {
				incoming[i].ID = newTransferID("tracker")
			}
			trackerIDs[id] = incoming[i].ID
		}
		trackers, items = mergeList(trackers, incoming, find, func(tracker issueTracker, _ *issueTracker) settingsImportItem {
			return settingsImportItem{title: visibleText(tracker.Name), detail: visibleText(cmp.Or(tracker.Link, tracker.ListURL))}
		})
	}
	next.IssueTrackers = trackers
	if !in.has("HostingAccounts") {
		return items
	}
	accounts := slices.Clone(in.settings.HostingAccounts)
	sameServer := func(a, b hostingAccount) bool {
		return a.Provider == b.Provider && a.URL == b.URL && a.Username == b.Username
	}
	find := func(list []hostingAccount, account hostingAccount) int {
		return slices.IndexFunc(list, func(other hostingAccount) bool { return other.ID == account.ID })
	}
	used := map[string]bool{}
	for i := range accounts {
		account := &accounts[i]
		at := slices.IndexFunc(next.HostingAccounts, func(other hostingAccount) bool {
			return sameServer(other, *account) && other.ID == account.ID && !used[other.ID]
		})
		if at < 0 {
			at = slices.IndexFunc(next.HostingAccounts, func(other hostingAccount) bool {
				return sameServer(other, *account) && strings.EqualFold(other.Name, account.Name) && !used[other.ID]
			})
		}
		if at >= 0 {
			account.ID = next.HostingAccounts[at].ID
		} else {
			account.ID = newTransferID("profile")
		}
		used[account.ID] = true
		if account.Issues != nil {
			issues := *account.Issues
			issues.Sources = nil
			for _, source := range account.Issues.Sources {
				if id := trackerIDs[source]; id != "" {
					issues.Sources = append(issues.Sources, id)
				}
			}
			if account.Issues = &issues; len(issues.Sources) == 0 && !issues.Off {
				account.Issues = nil
			}
		}
	}
	merged, more := mergeList(next.HostingAccounts, accounts, find, func(account hostingAccount, old *hostingAccount) settingsImportItem {
		detail := account.URL
		if len(account.Aliases) > 0 {
			detail += " (" + strings.Join(account.Aliases, ", ") + ")"
		}
		if old == nil {
			detail += " · " + tr("add its token after the import")
		}
		return settingsImportItem{title: visibleText(account.Name), detail: visibleText(detail)}
	})
	next.HostingAccounts = merged
	return append(items, more...)
}

// newTransferID is an ID no keychain entry has.
func newTransferID(kind string) string {
	var id [16]byte
	_, _ = rand.Read(id[:]) // it never fails (crypto/rand)
	return kind + "-" + hex.EncodeToString(id[:])
}

// mergeSSHProfiles keeps to the rule of mergeHosting: a saved password belongs
// to the account on the host it was saved for.
func mergeSSHProfiles(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	profiles := slices.Clone(in.settings.SSHProfiles)
	used := map[string]bool{}
	for i := range profiles {
		profile := &profiles[i]
		same := func(other sshworkspace.Profile) bool {
			return !used[other.ID] && other.Host == profile.Host && other.Port == profile.Port && other.Username == profile.Username
		}
		at := slices.IndexFunc(next.SSHProfiles, func(other sshworkspace.Profile) bool { return same(other) && other.ID == profile.ID })
		if at < 0 {
			at = slices.IndexFunc(next.SSHProfiles, func(other sshworkspace.Profile) bool {
				return same(other) && strings.EqualFold(other.Name, profile.Name)
			})
		}
		if at < 0 {
			profile.ID = newTransferID("ssh")
			continue
		}
		profile.ID = next.SSHProfiles[at].ID
		used[profile.ID] = true
		if profile.PrivateKeyPath == "" && profile.AuthMode == sshworkspace.AuthKey {
			profile.PrivateKeyPath = next.SSHProfiles[at].PrivateKeyPath
		}
	}
	next.SSHProfiles, items = mergeList(next.SSHProfiles, profiles,
		func(list []sshworkspace.Profile, profile sshworkspace.Profile) int {
			return slices.IndexFunc(list, func(other sshworkspace.Profile) bool { return other.ID == profile.ID })
		},
		func(profile sshworkspace.Profile, _ *sshworkspace.Profile) settingsImportItem {
			detail := profile.Username + "@" + profile.Address()
			if profile.AuthMode == sshworkspace.AuthKey && profile.PrivateKeyPath == "" {
				detail += " · " + tr("choose its private key after the import")
			}
			return settingsImportItem{title: visibleText(cmp.Or(profile.Name, profile.Host)), detail: visibleText(detail)}
		})
	return items
}

// --- safety and what runs programs ---

// saferSettings are the values that keep a safeguard, by field.
var saferSettings = map[string]bool{
	"HooksOff": false, "EnableSafetyJournal": true, "SafetyJournalOff": false,
	"SimplePushConfirm": false, "PullWithoutAsking": false, "PushWithoutAsking": false,
}

func mergeSafety(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	// One at a time, for each to say whether it takes a safeguard away.
	for _, field := range settingFields() {
		if field.section != transferSafety || !in.has(field.name) {
			continue
		}
		one := *in
		one.present = map[string]bool{field.name: true}
		for _, item := range takeValues(next, &one, transferSafety) {
			item.weaker = reflect.ValueOf(in.settings).Field(field.index).Bool() != saferSettings[field.name]
			items = append(items, item)
		}
	}
	return items
}

func mergeHooks(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	if in.settings.Hooks == nil {
		return nil // the built-in ones, never changed
	}
	builtin := hooks.Defaults()
	isBuiltin := func(id string) bool {
		return slices.ContainsFunc(builtin, func(h hooks.Hook) bool { return h.ID == id })
	}
	current := next.Hooks
	if current == nil {
		current = builtin
	}
	incoming := slices.Clone(in.settings.Hooks)
	// An ID tells the built-in ones apart. Those of the user's own are numbers
	// that another computer gives to other hooks, so a name tells them.
	find := func(list []hooks.Hook, hook hooks.Hook) int {
		if isBuiltin(hook.ID) {
			if at := slices.IndexFunc(list, func(other hooks.Hook) bool { return other.ID == hook.ID }); at >= 0 {
				return at
			}
		}
		return slices.IndexFunc(list, func(other hooks.Hook) bool { return strings.EqualFold(other.Name, hook.Name) })
	}
	taken := map[string]bool{}
	for _, hook := range current {
		taken[hook.ID] = true
	}
	for i := range incoming {
		if at := find(current, incoming[i]); at >= 0 {
			incoming[i].ID = current[at].ID
			continue
		}
		if taken[incoming[i].ID] {
			incoming[i].ID = hooks.NewID(taken)
		}
		taken[incoming[i].ID] = true
	}
	merged, items := mergeList(current, incoming, find, func(hook hooks.Hook, old *hooks.Hook) settingsImportItem {
		state := func(h hooks.Hook) string {
			stages := make([]string, len(h.Events))
			for i, event := range h.Events {
				stages[i] = string(event)
			}
			return transferValue(reflect.ValueOf(h.Enabled), false) + ", " + tr(hookSeverityName(h.Severity)) + ", " + strings.Join(stages, " + ")
		}
		item := settingsImportItem{title: visibleText(hook.Name), detail: state(hook)}
		if old != nil {
			if was := state(*old); was != item.detail {
				item.detail = fromTo(was, item.detail)
			}
			item.weaker = old.Enabled && (!hook.Enabled || hookRank(hook.Severity) < hookRank(old.Severity))
		}
		for _, rule := range hook.Rules {
			if rule.Command != "" {
				item.commands = append(item.commands, visibleText(rule.Command))
			}
		}
		return item
	})
	if len(items) > 0 {
		next.Hooks = merged
		next.HooksSeed = max(next.HooksSeed, in.settings.HooksSeed)
	}
	return items
}

func hookRank(severity hooks.Severity) int {
	return slices.Index([]hooks.Severity{hooks.Info, hooks.Warn, hooks.Block}, severity)
}

func mergeCustomCommands(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	next.CustomCommands, items = mergeList(next.CustomCommands, in.settings.CustomCommands,
		func(list []customCommandSetting, command customCommandSetting) int {
			return slices.IndexFunc(list, func(other customCommandSetting) bool { return strings.EqualFold(other.Name, command.Name) })
		},
		func(command customCommandSetting, old *customCommandSetting) settingsImportItem {
			return settingsImportItem{title: visibleText(command.Name), detail: visibleText(command.Key), commands: []string{visibleText(command.Command)}}
		})
	return items
}

func mergeFormatters(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	next.EditorFormatters, items = mergeList(next.EditorFormatters, in.settings.EditorFormatters,
		func(list []editorFormatter, formatter editorFormatter) int {
			return slices.IndexFunc(list, func(other editorFormatter) bool {
				return strings.EqualFold(other.Files, formatter.Files) && other.Requires == formatter.Requires
			})
		},
		func(formatter editorFormatter, _ *editorFormatter) settingsImportItem {
			item := settingsImportItem{title: visibleText(formatter.Files), detail: visibleText(formatter.Requires)}
			if formatter.Use == editorFormatterCommand {
				item.commands = []string{visibleText(formatter.Command)}
			}
			return item
		})
	return items
}

// mergeLanguageServers takes over what is not of one computer. A server that is
// installed here, or found at a path chosen here, stays the one that runs.
func mergeLanguageServers(next *appSettings, in *settingsImport, _ map[string]string) (items []settingsImportItem) {
	servers := maps.Clone(next.LanguageServers)
	if servers == nil {
		servers = map[string]languageServerSettings{}
	}
	for _, id := range slices.Sorted(maps.Keys(in.settings.LanguageServers)) {
		incoming, old := in.settings.LanguageServers[id], servers[id]
		_, had := servers[id]
		server := old
		server.Disabled, server.Formatter, server.Version = incoming.Disabled, incoming.Formatter, incoming.Version
		if incoming.PythonEnvironment != "" {
			server.PythonEnvironment = incoming.PythonEnvironment
		}
		if old.Managed == nil && (incoming.Path != "" || old.Path == "") {
			server.Path, server.Arguments, server.ProbeArguments, server.Custom = incoming.Path, incoming.Arguments, incoming.ProbeArguments, incoming.Custom
		}
		if had && sameJSON(old, server) {
			continue
		}
		servers[id] = server
		profile, known := languageServerProfileByID(id)
		name := id
		switch {
		case server.Custom != nil:
			name = server.Custom.Name
		case known:
			name = profile.Name
		}
		on := func(enabled bool) string { return transferValue(reflect.ValueOf(enabled), false) }
		wasOn := had && !old.Disabled || !had && known && profile.EnabledByDefault
		item := settingsImportItem{title: visibleText(name), detail: on(!server.Disabled)}
		if wasOn != !server.Disabled {
			item.detail = fromTo(on(wasOn), item.detail)
		}
		if server.Version != "" {
			item.detail += " · " + server.Version
		}
		if server.Path != "" || len(server.Arguments) > 0 {
			item.commands = append(item.commands, commandLine(cmp.Or(server.Path, id), server.Arguments))
		}
		if len(server.ProbeArguments) > 0 {
			item.commands = append(item.commands, commandLine(cmp.Or(server.Path, id), server.ProbeArguments))
		}
		if server.Formatter != "" {
			item.commands = append(item.commands, visibleText(server.Formatter))
		}
		if server.PythonEnvironment != "" {
			item.commands = append(item.commands, visibleText(server.PythonEnvironment))
		}
		items = append(items, item)
	}
	next.LanguageServers = servers
	return items
}

// commandLine shows a program with its arguments, each told from the next.
func commandLine(program string, arguments []string) string {
	words := []string{visibleText(program)}
	for _, argument := range arguments {
		if argument == "" || strings.ContainsAny(argument, " \t\n\"'") {
			argument = strconv.Quote(argument)
		}
		words = append(words, visibleText(argument))
	}
	return strings.Join(words, " ")
}

func mergeEditors(next *appSettings, in *settingsImport, _ map[string]string) []settingsImportItem {
	items := takeValues(next, in, transferEditors, "ExternalEditors", "EditorCommand")
	if in.has("EditorCommand") && next.EditorCommand != in.settings.EditorCommand {
		items = append(items, settingsImportItem{title: tr("Editor command"),
			detail:   fromTo(visibleText(shorten(next.EditorCommand, 80)), visibleText(shorten(in.settings.EditorCommand, 80))),
			commands: []string{visibleText(in.settings.EditorCommand)}})
		next.EditorCommand = in.settings.EditorCommand
	}
	editors, more := mergeList(next.ExternalEditors, in.settings.ExternalEditors,
		func(list []editorPreset, editor editorPreset) int {
			return slices.IndexFunc(list, func(other editorPreset) bool { return strings.EqualFold(other.Name, editor.Name) })
		},
		func(editor editorPreset, _ *editorPreset) settingsImportItem {
			return settingsImportItem{title: visibleText(editor.Name), commands: []string{visibleText(editor.Command)}}
		})
	next.ExternalEditors = editors
	return append(items, more...)
}
