package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The settings travel to another computer as one JSON file, in sections the
// user picks from when importing it. Every field of appSettings is classified
// below: what is a preference goes into the file, what belongs to this computer
// stays, and a secret never leaves. Nothing in a file is trusted: see
// parseSettingsTransfer and mergeSettingsImport.
const (
	settingsTransferFormat  = "lazygitgo.settings"
	settingsTransferVersion = 1
	// settingsTransferLimit bounds what an import reads.
	settingsTransferLimit = 8 << 20
	// settingsTransferMaxEntries bounds one list or map of a file.
	settingsTransferMaxEntries = 1000
	settingsTransferMaxEffects = 50
)

// settingClass is what becomes of a field in an export.
type settingClass int

const (
	// settingPortable is a preference, which is exported in its section.
	settingPortable settingClass = iota + 1
	// settingMachine is of this computer: a path, a program's place, something
	// kept by repository, a history, or a note the app keeps for itself.
	settingMachine
	// settingSecret is a credential. The app keeps those in the system keychain,
	// so no field is one today; a new one that is has its class ready.
	settingSecret
)

type settingRule struct {
	class   settingClass
	section string
}

// The sections of a file.
const (
	transferThemes     = "themes"
	transferEffects    = "effects"
	transferAppearance = "appearance"
	transferLayout     = "layout"
	transferBehavior   = "behavior"
	transferEditor     = "editor"
	transferKeys       = "shortcuts"
	transferSnippets   = "snippets"
	transferHosting    = "hosting"
	transferSSH        = "ssh"
	transferSafety     = "safety"
	transferHooks      = "hooks"
	transferCommands   = "commands"
	transferFormatters = "formatters"
	transferServers    = "language-servers"
	transferEditors    = "external-editors"
)

// transferEffectsKey holds the custom background effects, which are files of
// their own beside the settings.
const transferEffectsKey = "customEffects"

// settingRules classifies every field of appSettings, by its name.
// TestEverySettingIsClassified fails for one that is missing.
var settingRules = func() map[string]settingRule {
	rules := map[string]settingRule{}
	portable := func(section string, fields ...string) {
		for _, field := range fields {
			rules[field] = settingRule{settingPortable, section}
		}
	}
	portable(transferThemes, "CustomThemes")
	portable(transferAppearance, "Theme", "Accent", "WorkingColor", "FontSize", "Font", "TerminalFont", "TerminalFontSize", "TerminalFontWeight", "TerminalLineHeight", "BufferFont", "BufferFontSize", "DiffFontSize", "DiffFont",
		"BufferFontWeight", "DiffFontWeight", "DiffLineHeight", "BufferLineHeight", "ListRowHeight", "AvatarSize", "Spacing", "Radius",
		"SquareCorners", "Bevel", "ButtonBorders", "Shadows", "IslandGap", "Language", "TerminalFollowTheme",
		"HomeBackgroundDisabled", "HomeBackgroundInTabs", "HomeBackgroundOpacity", "HomePanelOpacity", "HomeRecentHidden",
		"BackdropEffect", "BackdropRests", "BackdropInLight", "BackdropTunes", "RainLightning", "RainSpeed", "RainAmount",
		"RainBounce", "RainAngle", "RippleSize", "RippleHeight", "RippleBrightness", "RippleDepth", "RippleRings", "StarSpeed", "StarDirection", "StarFlight")
	portable(transferLayout, "DiffSplit", "DiffConnectorsOff", "BranchSort", "ShowMovedLines", "DiffFoldFunctions", "DiffWrap", "CommitDetailsLayout",
		"ConflictActionStyle", "HunkButtonWording", "ConflictResolverOff", "NoFoldSingleFolders", "NoHighlightChanges", "HideDiffTabs",
		"GraphRowsCompact", "HistoryRowsCompact", "AuthorHighlights", "CommitsStacked", "HideCommitTree", "HideCommitTypeTags", "HideCommitLines", "CommitTagRules", "GraphAllBranches", "GraphTopological", "ContributorsList",
		"GroupBranches", "BranchConflictMarks", "HideUserBanner", "HideUserBannerEmail", "HideHomeEmail", "VisibleSections", "CountSections", "SectionOrder",
		"OpenRepositoriesOnOverview", "StartSection", "TerminalDock", "HiddenHeaderActions", "HiddenStatusActions", "ResourceRefresh",
		"HiddenRequestParts")
	portable(transferBehavior, "IgnoreUntracked", "CommitTypeLanguage", "CloneOverSSH", "QuitOnClose", "KeepTerminals", "RestoreTerminals", "OpenSpaceOnly", "ResumeAgentsOff", "TerminalHistory", "TerminalPrefix", "AgentPrograms", "AgentSoundsOff", "AgentSoundsWatched", "AgentWaitingSound", "AgentDoneSound", "CopyToastsOff", "CardUsageHidden", "CardStaysOpen", "CardTabOrder", "CardTabsHidden", "TerminalTransparency", "TerminalCopyOnSelect", "TerminalRightClickPaste", "TerminalFadeSplits", "TerminalOptionKey", "RestoreWorkspace", "RepositoryLimit", "RecentLimit", "RecentVisible",
		"DisableShortcutToasts", "AutoFetchInterval", "FetchPrune", "DisableJJ", "GitInitOfferHidden", "SearchExcludedDirectories",
		"SmartSearchSkipDisabled", "CodeSearchIndexLimitGiB", "FlitLargeFileGiB",
		"DesktopNotificationsOff", "NotifyOperationsOff", "NotifyReviewsOff", "NotifyChecksOff", "KeepAwakeOff",
		"NotifyAgentWaitingOff", "NotifyAgentDoneOff", "NotifyTerminalCommandsOff", "NotifyTerminalProgramsOff")
	portable(transferEditor, "ShowLineEndings", "EditorWordWrap", "EditorLineNumbers", "EditorWhitespace", "EditorAutoClose",
		"EditorInlayHints", "EditorSemanticHighlighting", "EditorMinimap", "EditorStickyScroll", "EditorErrorLens",
		"EditorErrorLensSeverities", "EditorErrorLensStatusBar", "EditorErrorLensHideInExplorer", "AutoSaveDelay", "EditorFormatOnSave",
		"EditorOrganizeImportsOnSave", "EditorWordCompletionOff", "EditorLinkedEditingOff", "EditorRulers", "MarkdownPreview",
		"MarkdownEditing", "MarkdownImages", "MarkdownLineHeight", "MarkdownFontSize", "MarkdownContentWidth",
		"MarkdownSpelling", "MarkdownWebMediaOff")
	portable(transferKeys, "DisableShortcuts", "GlobalShortcut", "EditorKeyBindings", "KeyBindings", "DisabledKeys", "PinnedCommands")
	portable(transferSnippets, "EditorSnippets")
	portable(transferHosting, "HostingAccounts", "IssueTrackers")
	portable(transferSSH, "SSHProfiles")
	portable(transferSafety, "HooksOff", "EnableSafetyJournal", "SafetyJournalOff", "SimplePushConfirm", "PullWithoutAsking", "PushWithoutAsking")
	portable(transferHooks, "Hooks", "HooksSeed")
	portable(transferCommands, "CustomCommands")
	portable(transferFormatters, "EditorFormatters")
	portable(transferServers, "LanguageServers")
	portable(transferEditors, "EditorCommand", "ExternalEditors", "RemovedEditorPresets")
	for _, field := range []string{
		// Paths and places of programs.
		"HomeBackgroundPath", "HomeBackgroundPaths", "TerminalShell", "TerminalStartFolder", "AgentWaitingSoundFile", "AgentDoneSoundFile", "DockerPath", "PodmanPath", "JJPath", "HostingToolPaths", "GitPath", "SSHKeyPaths", "GitLFSPath",
		// Kept by the folder of a repository, or by a container of this computer.
		// WorktreeSetups holds commands too.
		"PinnedBranches", "RecentCompareRefs", "JJGitRepositories", "CommitPatterns", "WorktreeSetups", "FlitDisabledRepositories", "FlitStoppedRepositories",
		"RemoteWebURLs", "HiddenContainers", "HostingBindings", "HostingRoutes", "IssueChoices", "HiddenIssuePages", "RequestSearches",
		// How the window was left, and what was used.
		"HostingSource", "CommitsAsHistory", "CommitInfoCollapsed", "RecentCommands", "ShellHistory", "CommandUses", "NewsSeen",
		"GitLFSNoticeHidden", "WSLNoticeHidden", "GitSetupHidden",
		// Marks of a settings file that was brought up to date.
		"DiffWrapConfigured", "ResumeOnByDefault", "PullAtOnceByDefault", "ShortcutToastsConfigured", "AutoFetchConfigured", "EditorPreferencesConfigured",
		"AutoSaveConfigured", "FlitIndexingDefaultOn", "HomePanelOpacityConfigured", "OverviewStartConfigured", "OverviewPlacementMigrated",
		"PullRequestsPlacementMigrated", "TerminalPageMigrated", "TerminalTextMigrated", "IssuesPageMigrated", "IssuesPlacementMigrated", "JournalPageMigrated",
		"ResourceUsageHiddenOnce",
	} {
		rules[field] = settingRule{class: settingMachine}
	}
	return rules
}()

// settingField is a field of appSettings by the name it has in JSON.
type settingField struct {
	index int
	name  string
	key   string
	settingRule
}

// settingFields lists the fields in the order they are declared.
var settingFields = sync.OnceValue(func() []settingField {
	kind := reflect.TypeFor[appSettings]()
	fields := make([]settingField, 0, kind.NumField())
	for i := range kind.NumField() {
		field := kind.Field(i)
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		fields = append(fields, settingField{index: i, name: field.Name, key: key, settingRule: settingRules[field.Name]})
	}
	return fields
})

func settingFieldByKey(key string) (settingField, bool) {
	fields := settingFields()
	at := slices.IndexFunc(fields, func(f settingField) bool { return f.key == key })
	if at < 0 {
		return settingField{}, false
	}
	return fields[at], true
}

// cloneSettings copies the settings with their lists and maps, some of which
// the app changes in place.
func cloneSettings(settings appSettings) (appSettings, error) {
	var clone appSettings
	data, err := json.Marshal(settings)
	if err == nil {
		err = json.Unmarshal(data, &clone)
	}
	return clone, err
}

// transferEffect is a custom background effect in a file.
type transferEffect struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

// settingsTransferFile is the file.
type settingsTransferFile struct {
	Format   string                     `json:"format"`
	Version  int                        `json:"version"`
	App      string                     `json:"app,omitempty"`
	Exported string                     `json:"exported,omitempty"`
	Sections map[string]json.RawMessage `json:"sections"`
}

// encodeSettingsTransfer is the file of the settings, and the names of the
// entries it leaves out because they hold a secret or a path of this computer.
func encodeSettingsTransfer(current appSettings, effects []transferEffect, version string, now time.Time) ([]byte, []string, error) {
	settings, err := cloneSettings(current)
	if err != nil {
		return nil, nil, err
	}
	settings = normalizeSettings(settings)
	leftOut := keepPortable(&settings)
	sections := map[string]map[string]any{}
	put := func(section, key string, value any) {
		if sections[section] == nil {
			sections[section] = map[string]any{}
		}
		sections[section][key] = value
	}
	values := reflect.ValueOf(settings)
	for _, field := range settingFields() {
		if field.class != settingPortable {
			continue
		}
		value, dropped, ok := withoutSecrets(values.Field(field.index), field.key)
		leftOut = append(leftOut, dropped...)
		if ok {
			put(field.section, field.key, value.Interface())
		}
	}
	var kept []transferEffect
	for _, effect := range effects {
		if looksSecret(effect.Name) || looksSecret(effect.Source) {
			leftOut = append(leftOut, effect.Name)
			continue
		}
		kept = append(kept, effect)
	}
	if len(kept) > 0 {
		put(transferEffects, transferEffectsKey, kept)
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	// Commands stay readable: && is not \u0026\u0026.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(struct {
		Format   string                    `json:"format"`
		Version  int                       `json:"version"`
		App      string                    `json:"app"`
		Exported string                    `json:"exported"`
		Sections map[string]map[string]any `json:"sections"`
	}{settingsTransferFormat, settingsTransferVersion, version, now.UTC().Format(time.RFC3339), sections})
	return out.Bytes(), leftOut, err
}

// keepPortable takes what belongs to one computer out of portable fields. An
// import does the same, so that a file cannot bring it in either. It returns
// the names of the entries that are of no use without it.
func keepPortable(settings *appSettings) (dropped []string) {
	for id, server := range settings.LanguageServers {
		// An installed copy, and the right to delete it, are this computer's.
		if server.Managed != nil || strings.ContainsAny(server.Path, `/\`) {
			server.Path, server.Arguments, server.ProbeArguments = "", nil, nil
		}
		server.Managed = nil
		if localPath(server.PythonEnvironment) {
			server.PythonEnvironment = ""
		}
		if server.Custom != nil && server.Path == "" {
			dropped = append(dropped, server.Custom.Name)
			delete(settings.LanguageServers, id)
			continue
		}
		settings.LanguageServers[id] = server
	}
	settings.LanguageServers = normalizeLanguageServerSettings(settings.LanguageServers)
	slices.Sort(dropped)
	home, _ := os.UserHomeDir()
	for i := range settings.SSHProfiles {
		settings.SSHProfiles[i].PrivateKeyPath = homeRelativePath(settings.SSHProfiles[i].PrivateKeyPath, home)
	}
	if images := settings.MarkdownImages; images != nil && localPath(images.Folder) {
		images.Folder = ""
	}
	return dropped
}

var windowsDrive = regexp.MustCompile(`^[A-Za-z]:`)

// localPath reports whether path names a place on one computer, whichever
// system it runs.
func localPath(path string) bool {
	path = strings.TrimSpace(path)
	return strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) || strings.HasPrefix(path, "~") || windowsDrive.MatchString(path)
}

// homeRelativePath writes a path in the home folder with ~, which any computer
// reads as its own, and is empty for another absolute one.
func homeRelativePath(path, home string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		return path
	}
	if home != "" && filepath.IsAbs(path) {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) && rel != "." {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return ""
}

// --- secrets ---

var (
	// namedSecret is a value given to something called a secret. A variable or a
	// placeholder is not the secret.
	namedSecret = regexp.MustCompile(`(?i)(token|password|passwd|passphrase|secret|credential|api[_-]?key|access[_-]?key|private[_-]?key)s?["']?\s*[=:]\s*["']?[^\s"'$<{%(\[]`)
	// curlUser is a name and a password handed to curl.
	curlUser = regexp.MustCompile(`(?i)\s(-u|--user)[\s=]*["']?[^\s"'$:]+:[^\s"'$]`)
	// loginOnly is the account of an SSH address, which is no secret.
	loginOnly = regexp.MustCompile(`(?i)\b((?:git\+)?ssh://)[\w.-]+@`)
	// secretShapes are the shapes of known keys and tokens, from the hook that
	// looks for them.
	secretShapes = sync.OnceValue(func() []*regexp.Regexp {
		var shapes []*regexp.Regexp
		for _, rule := range hooks.Template(hooks.KindSecrets).Rules {
			if rule.Regex == "" {
				continue
			}
			if shape, err := regexp.Compile(rule.Regex); err == nil {
				shapes = append(shapes, shape)
			}
		}
		return shapes
	})
	// builtinTexts are what the built-in hooks are made of: the patterns that
	// find a secret look like one.
	builtinTexts = sync.OnceValue(func() map[string]bool {
		texts := map[string]bool{}
		for _, hook := range append(hooks.Defaults(), hooks.Template(hooks.KindSecrets)) {
			for _, rule := range hook.Rules {
				for _, list := range [][]string{{rule.Name, rule.Message, rule.If, rule.Regex, rule.Expr}, rule.Hint, rule.Glob, rule.Words} {
					for _, text := range list {
						texts[text] = true
					}
				}
			}
		}
		return texts
	})
)

// looksSecret reports whether text seems to hold a credential. It would rather
// be wrong about a harmless one than let one out.
func looksSecret(text string) bool {
	if builtinTexts()[text] {
		return false
	}
	text = loginOnly.ReplaceAllString(text, "$1")
	return repository.RedactSecrets(text) != text || namedSecret.MatchString(text) || curlUser.MatchString(text) ||
		slices.ContainsFunc(secretShapes(), func(shape *regexp.Regexp) bool { return shape.MatchString(text) })
}

// holdsSecret looks through every text in value.
func holdsSecret(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.String:
		return looksSecret(value.String())
	case reflect.Pointer, reflect.Interface:
		return !value.IsNil() && holdsSecret(value.Elem())
	case reflect.Struct:
		for i := range value.NumField() {
			if holdsSecret(value.Field(i)) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		// Arguments make sense together: --token and its value.
		var words []string
		for i := range value.Len() {
			if holdsSecret(value.Index(i)) {
				return true
			}
			if value.Index(i).Kind() == reflect.String && !builtinTexts()[value.Index(i).String()] {
				words = append(words, value.Index(i).String())
			}
		}
		return len(words) > 1 && looksSecret(strings.Join(words, " "))
	case reflect.Map:
		for entries := value.MapRange(); entries.Next(); {
			if holdsSecret(entries.Key()) || holdsSecret(entries.Value()) {
				return true
			}
		}
	}
	return false
}

// withoutSecrets is a field's value without the entries that hold a secret,
// and their names. ok is false when nothing of it can be kept.
func withoutSecrets(value reflect.Value, key string) (kept reflect.Value, dropped []string, ok bool) {
	if !holdsSecret(value) {
		return value, nil, true
	}
	switch value.Kind() {
	case reflect.Slice:
		kept = reflect.MakeSlice(value.Type(), 0, value.Len())
		for i := range value.Len() {
			if entry := value.Index(i); holdsSecret(entry) {
				dropped = append(dropped, entryName(entry, key))
			} else {
				kept = reflect.Append(kept, entry)
			}
		}
		if len(dropped) > 0 {
			return kept, dropped, true
		}
	case reflect.Map:
		kept = reflect.MakeMap(value.Type())
		for entries := value.MapRange(); entries.Next(); {
			if holdsSecret(entries.Key()) || holdsSecret(entries.Value()) {
				dropped = append(dropped, entries.Key().String())
			} else {
				kept.SetMapIndex(entries.Key(), entries.Value())
			}
		}
		slices.Sort(dropped)
		return kept, dropped, true
	}
	return value, []string{key}, false
}

// entryName is what an entry of a list is called, without showing a secret.
func entryName(entry reflect.Value, fallback string) string {
	if entry.Kind() == reflect.Struct {
		for _, name := range []string{"Name", "Prefix", "Files"} {
			if field := entry.FieldByName(name); field.IsValid() && field.Kind() == reflect.String && field.String() != "" && !looksSecret(field.String()) {
				return field.String()
			}
		}
	}
	return fallback
}

// --- reading a file ---

// settingsImport is a file that was read and checked.
type settingsImport struct {
	app      string
	exported time.Time
	// settings holds the values of the fields in present, brought to the form
	// the app keeps them in. The rest of it means nothing.
	settings appSettings
	present  map[string]bool
	effects  []transferEffect
	// notes say what of the file is not used.
	notes []string
}

func (in *settingsImport) has(field string) bool { return in.present[field] }

// parseSettingsTransfer reads a file. One with anything wrong is refused whole,
// and the error names the place; what this version does not know, or a file
// must not bring, is left out and told in the notes. It takes a moment, as the
// code of effects is checked, and runs away from the window's goroutine.
func parseSettingsTransfer(data []byte) (*settingsImport, error) {
	if len(data) > settingsTransferLimit {
		return nil, errors.New(tr("The file is too large to hold lazygitGo settings."))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New(tr("The file is empty."))
	}
	var top map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&top); err != nil {
		return nil, errors.New(trf("This is not a file of lazygitGo settings: %s", transferError(err)))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New(tr("The file has extra content after the settings."))
	}
	var format string
	if json.Unmarshal(top["format"], &format) != nil || format != settingsTransferFormat {
		return nil, errors.New(tr("This file does not hold lazygitGo settings."))
	}
	// The version comes first: a newer file may differ in anything else.
	var version int
	if json.Unmarshal(top["version"], &version) != nil || version < 1 {
		return nil, errors.New(tr("The file does not say which version of the format it has."))
	}
	if version > settingsTransferVersion {
		return nil, errors.New(tr("This file was made by a newer version of the app."))
	}
	var file settingsTransferFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, errors.New(trf("This is not a file of lazygitGo settings: %s", transferError(err)))
	}
	if file.Sections == nil {
		return nil, errors.New(tr("This file does not hold lazygitGo settings."))
	}
	in := &settingsImport{app: file.App, settings: defaultSettings(), present: map[string]bool{}}
	in.exported, _ = time.Parse(time.RFC3339, file.Exported)
	var unknown, foreign []string
	for key := range top {
		if !slices.Contains([]string{"format", "version", "app", "exported", "sections"}, key) {
			unknown = append(unknown, key)
		}
	}
	values := reflect.ValueOf(&in.settings).Elem()
	for section, raw := range file.Sections {
		if !slices.ContainsFunc(settingsSectionList, func(known transferPart) bool { return known.id == section }) {
			unknown = append(unknown, section)
			continue
		}
		var entries map[string]json.RawMessage
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, transferValueError(section, err)
		}
		for key, raw := range entries {
			if section == transferEffects && key == transferEffectsKey {
				if err := decodeTransferValue(raw, &in.effects, key, &unknown); err != nil {
					return nil, err
				}
				continue
			}
			field, known := settingFieldByKey(key)
			switch {
			case !known:
				unknown = append(unknown, key)
				continue
			case field.class != settingPortable || field.section != section:
				foreign = append(foreign, key)
				continue
			}
			target := values.Field(field.index)
			null := string(bytes.TrimSpace(raw)) == "null"
			switch target.Kind() {
			case reflect.Slice, reflect.Map, reflect.Pointer:
				// What the defaults hold must not shine through.
				target.SetZero()
			default:
				if null {
					return nil, transferValueError(key, errors.New("null"))
				}
			}
			if err := decodeTransferValue(raw, target.Addr().Interface(), key, &unknown); err != nil {
				return nil, err
			}
			if (target.Kind() == reflect.Slice || target.Kind() == reflect.Map) && target.Len() > settingsTransferMaxEntries {
				return nil, errors.New(trf("“%s” holds too many entries.", key))
			}
			in.present[field.name] = true
		}
	}
	if err := in.normalize(); err != nil {
		return nil, err
	}
	if len(unknown) > 0 {
		in.notes = append(in.notes, trf("This version does not know these, and ignores them: %s", noteNames(unknown)))
	}
	if len(foreign) > 0 {
		in.notes = append(in.notes, trf("These belong to one computer or to another section, and are ignored: %s", noteNames(foreign)))
	}
	return in, nil
}

// decodeTransferValue reads one value, and notes a field inside it that this
// version does not know.
func decodeTransferValue(raw json.RawMessage, into any, key string, unknown *[]string) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return transferValueError(key, err)
	}
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(reflect.New(reflect.TypeOf(into).Elem()).Interface()); err != nil {
		if _, name, ok := strings.Cut(err.Error(), "unknown field "); ok {
			*unknown = append(*unknown, key+"."+strings.Trim(name, `"`))
		}
	}
	return nil
}

func transferValueError(key string, err error) error {
	return errors.New(trf("“%s” has a value that cannot be used: %s", visibleText(shorten(key, 60)), transferError(err)))
}

// transferError is a JSON error for people: what a file says must not reach the
// screen as it is.
func transferError(err error) string { return visibleText(shorten(safeError(err), 200)) }

func noteNames(names []string) string {
	slices.Sort(names)
	names = slices.Compact(names)
	more := ""
	if len(names) > 8 {
		names, more = names[:8], "…"
	}
	shown := make([]string, len(names))
	for i, name := range names {
		shown[i] = visibleText(shorten(name, 60))
	}
	return strings.Join(shown, ", ") + more
}

// normalize brings the values to the form the app keeps them in, and refuses
// what cannot run.
func (in *settingsImport) normalize() error {
	count := func(name string) int { return reflect.ValueOf(in.settings).FieldByName(name).Len() }
	if !in.has("HooksSeed") {
		in.settings.HooksSeed = 0
	}
	lists := []string{"CustomThemes", "CommitTagRules", "EditorSnippets", "HostingAccounts", "IssueTrackers", "SSHProfiles", "Hooks", "CustomCommands",
		"EditorFormatters", "LanguageServers", "ExternalEditors"}
	before := map[string]int{}
	for _, name := range lists {
		before[name] = count(name)
	}
	in.settings = normalizeSettings(in.settings)
	keepPortable(&in.settings)
	in.settings.SSHProfiles = slices.DeleteFunc(in.settings.SSHProfiles, func(profile sshworkspace.Profile) bool {
		if profile.AuthMode == sshworkspace.AuthKey && profile.PrivateKeyPath == "" {
			// The key is chosen on this computer.
			profile.PrivateKeyPath = "~/key"
		}
		return profile.Validate() != nil
	})
	for i, hook := range in.settings.Hooks {
		if err := hooks.Validate(hook); err != nil {
			return errors.New(trf("Hook %d (%s): %s", i+1, visibleText(hook.Name), transferError(err)))
		}
	}
	for _, name := range lists {
		if lost := before[name] - count(name); in.has(name) && lost > 0 {
			at := slices.IndexFunc(settingFields(), func(f settingField) bool { return f.name == name })
			in.notes = append(in.notes, trf("%d entries of “%s” cannot be used here and are left out.", lost, settingFields()[at].key))
		}
	}
	if len(in.effects) > settingsTransferMaxEffects {
		return errors.New(trf("“%s” holds too many entries.", transferEffectsKey))
	}
	var effects []transferEffect
	for _, effect := range in.effects {
		effect.Name = strings.Join(strings.Fields(effect.Name), " ")
		effect.Source = plainEffectSource(effect.Source)
		if effect.Name == "" {
			effect.Name = effect.ID
		}
		if _, _, err := readEffect(effect.Source); err != nil {
			in.notes = append(in.notes, trf("The background effect “%s” is left out: %s", visibleText(shorten(effect.Name, 60)), transferError(err)))
			continue
		}
		effects = append(effects, effect)
	}
	in.effects = effects
	return nil
}

// plainEffectSource takes off the lines the app itself writes over an effect's
// code: one of them says that the user accepted its flashing.
func plainEffectSource(source string) string {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	for strings.HasPrefix(source, customNameLine) || strings.HasPrefix(source, customFlashLine) {
		_, source, _ = strings.Cut(source, "\n")
	}
	return source
}

// visibleText shows what would hide or reorder text, so that a command in a
// file reads as what it runs. Line breaks and tabs stay.
func visibleText(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co) || r == unicode.ReplacementChar) {
			fmt.Fprintf(&out, `\u{%x}`, r)
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}
