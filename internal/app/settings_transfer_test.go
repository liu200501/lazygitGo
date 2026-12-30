package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// A field of the settings that nobody decided about must not leave the computer
// by accident, nor be forgotten.
func TestEverySettingIsClassified(t *testing.T) {
	kind := reflect.TypeFor[appSettings]()
	for i := range kind.NumField() {
		field := kind.Field(i)
		rule, ok := settingRules[field.Name]
		if !ok {
			t.Errorf("appSettings.%s is not classified: add it to settingRules in settings_transfer.go as a preference, of this computer, or a secret", field.Name)
			continue
		}
		known := slices.ContainsFunc(settingsSectionList, func(s transferPart) bool { return s.id == rule.section })
		if rule.class == settingPortable && !known || rule.class != settingPortable && rule.section != "" {
			t.Errorf("appSettings.%s has the section %q", field.Name, rule.section)
		}
		if key, _, _ := strings.Cut(field.Tag.Get("json"), ","); key == "" || key == "-" {
			t.Errorf("appSettings.%s has no name in JSON", field.Name)
		}
	}
	for name := range settingRules {
		if _, ok := kind.FieldByName(name); !ok {
			t.Errorf("settingRules has %s, which appSettings does not", name)
		}
	}
}

func transferHook(id, name, command string) hooks.Hook {
	return hooks.Hook{ID: id, Name: name, Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreCommit},
		Rules: []hooks.Rule{{Command: command}}}
}

// movedSettings has something in every section.
func movedSettings() appSettings {
	settings := defaultSettings()
	settings.CustomThemes = []namedCustomTheme{{Name: "Dusk", customThemeSetting: customThemeSetting{Base: "light", Colors: map[string]string{"accent": "#123456"}}}}
	settings.FontSize, settings.DiffWrap, settings.DiffWrapConfigured = 17, false, true
	settings.HideDiffTabs, settings.QuitOnClose = true, true
	settings.EditorRulers = "80, 120"
	settings.CommitTagRules = []commitTagRule{{Type: "feat", Color: "Pink", Off: true}, {Starts: "上线", Label: "Release", Color: "#12ab34"}}
	settings.KeyBindings = map[string][]string{"some.action": {"ctrl+shift+y"}}
	settings.PinnedCommands = []string{"git/fetch"}
	settings.EditorSnippets = []editorSnippet{{Prefix: "log", Files: "*.go", Body: "fmt.Println($0)"}}
	settings.IssueTrackers = []issueTracker{{ID: "jira", Name: "Jira", Link: "https://jira.example.com/browse/{id}", Keys: []string{"ABC"}}}
	settings.HostingAccounts = []hostingAccount{{ID: "profile-one", Name: "Work", Provider: hostingProviderGitLab, URL: "https://gitlab.example.com",
		Issues: &issueChoice{Sources: []string{"jira"}}}}
	settings.SSHProfiles = []sshworkspace.Profile{{ID: "box", Name: "Box", Host: "box.example.com", Port: 22, Username: "dev",
		AuthMode: sshworkspace.AuthKey, PrivateKeyPath: "~/.ssh/id_ed25519"}}
	settings.PushWithoutAsking = true
	settings.Hooks = append(hooks.Defaults(), transferHook("hook-1", "Lint", "make lint && echo <ok>"))
	settings.CustomCommands = []customCommandSetting{{Name: "Tidy", Command: "go mod tidy"}}
	settings.EditorFormatters = []editorFormatter{{Files: "*.py", Use: editorFormatterCommand, Command: "black -"}}
	settings.LanguageServers = map[string]languageServerSettings{"go": {Path: "gopls", Arguments: []string{"-remote=auto"}}}
	settings.ExternalEditors = []editorPreset{{Name: "Zed", Command: "zed {file}"}}
	settings.EditorCommand = "zed {file}"
	return settings
}

func exportForTest(t *testing.T, settings appSettings, effects ...transferEffect) []byte {
	t.Helper()
	data, _, err := encodeSettingsTransfer(settings, effects, "1.0.0", time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func importForTest(t *testing.T, data []byte) *settingsImport {
	t.Helper()
	in, err := parseSettingsTransfer(data)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func everySection() map[string]bool {
	all := map[string]bool{}
	for _, section := range settingsSectionList {
		all[section.id] = true
	}
	return all
}

func TestSettingsTransferRoundTrip(t *testing.T) {
	source := movedSettings()
	// Every other switch the other way, to see each one arrive.
	values := reflect.ValueOf(&source).Elem()
	for i, field := range settingFields() {
		if field.class == settingPortable && field.section != transferSafety && values.Field(field.index).Kind() == reflect.Bool && i%2 == 0 {
			values.Field(field.index).SetBool(!values.Field(field.index).Bool())
		}
	}
	source = normalizeSettings(source)
	data := exportForTest(t, source)
	if strings.Contains(string(data), `\u003c`) || !strings.Contains(string(data), "make lint && echo <ok>") {
		t.Error("a command does not read as it is")
	}
	in := importForTest(t, data)
	if len(in.notes) != 0 {
		t.Errorf("notes of the app's own file: %q", in.notes)
	}
	here := defaultSettings()
	got, err := mergeSettingsImport(here, in, everySection(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := reflect.ValueOf(got), reflect.ValueOf(source)
	for _, field := range settingFields() {
		if field.class != settingPortable || slices.Contains([]string{"HostingAccounts", "SSHProfiles", "IssueTrackers"}, field.name) {
			continue
		}
		if !sameJSON(a.Field(field.index).Interface(), b.Field(field.index).Interface()) && !sameSetting(a.Field(field.index), b.Field(field.index)) {
			t.Errorf("%s: got %+v, want %+v", field.name, a.Field(field.index), b.Field(field.index))
		}
	}
	if len(got.HostingAccounts) != 1 || got.HostingAccounts[0].Name != "Work" || got.HostingAccounts[0].ID == "profile-one" ||
		got.HostingAccounts[0].Issues == nil || !slices.Equal(got.HostingAccounts[0].Issues.Sources, []string{got.IssueTrackers[0].ID}) {
		t.Errorf("accounts: %+v", got.HostingAccounts)
	}
	if len(got.SSHProfiles) != 1 || got.SSHProfiles[0].PrivateKeyPath != "~/.ssh/id_ed25519" || got.SSHProfiles[0].ID == "box" {
		t.Errorf("SSH profiles: %+v", got.SSHProfiles)
	}
	// The same file again changes nothing.
	sections, err := settingsImportPreview(got, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range sections {
		if len(section.items) != 0 || section.on {
			t.Errorf("%s again: %+v", section.id, section.items)
		}
	}
}

func TestSettingsExportHasNoSecretsNorPlaces(t *testing.T) {
	settings := movedSettings()
	const secret = "s3cr3tValue0123456789"
	settings.CustomCommands = append(settings.CustomCommands,
		customCommandSetting{Name: "Variable", Command: "GITHUB_TOKEN=" + secret + " gh pr list"},
		customCommandSetting{Name: "Login", Command: "curl -u me:" + secret + " https://example.com"},
		customCommandSetting{Name: "Address", Command: "git push https://me:" + secret + "@example.com/a.git"},
		customCommandSetting{Name: "Shape", Command: "deploy ghp_" + strings.Repeat("a1B2", 9)},
		customCommandSetting{Name: "Harmless", Command: `GITHUB_TOKEN=$(gh auth token) git push ssh://git@example.com/a.git`})
	settings.Hooks = append(settings.Hooks, transferHook("hook-2", "Report", "curl -H 'Authorization: Bearer "+secret+"' https://example.com"))
	settings.EditorSnippets = append(settings.EditorSnippets, editorSnippet{Prefix: "key", Body: `password = "` + secret + `"`})
	settings.EditorFormatters = append(settings.EditorFormatters, editorFormatter{Files: "*.x", Use: editorFormatterCommand, Command: "fmt --token " + secret})
	settings.ExternalEditors = append(settings.ExternalEditors, editorPreset{Name: "Remote", Command: "code --password=" + secret})
	settings.EditorCommand = "API_KEY=" + secret + " zed"
	settings.LanguageServers["rust"] = languageServerSettings{Path: "ra", Arguments: []string{"--token", secret}}
	settings.IssueTrackers = append(settings.IssueTrackers, issueTracker{ID: "t2", Name: "Second", Link: "https://x.example.com/{id}?token=" + secret})
	// Of this computer.
	const place = "/Users/somebody/private-place"
	settings.GitLFSPath, settings.JJPath, settings.DockerPath, settings.HomeBackgroundPath = place, place, place, place
	settings.RecentCommands, settings.ShellHistory = []string{place}, []string{place + " " + secret}
	settings.PinnedBranches = map[string][]string{place: {"main"}}
	settings.WorktreeSetups = map[string]worktreeSetup{place: {}}
	settings.LanguageServers["python"] = languageServerSettings{Path: place + "/pyright", Arguments: []string{place}, PythonEnvironment: place}
	settings.SSHProfiles = append(settings.SSHProfiles, sshworkspace.Profile{ID: "b2", Name: "Other", Host: "h", Port: 22, Username: "u",
		AuthMode: sshworkspace.AuthKey, PrivateKeyPath: place + "/key"})
	settings.MarkdownImages = &mdeditor.ImageSettings{CopyDropped: true, Folder: place}
	data, leftOut, err := encodeSettingsTransfer(settings, []transferEffect{{ID: "a", Name: "Leaky", Source: "// token: " + secret}}, "1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{secret, "ghp_a1B2", place} {
		if at := strings.Index(string(data), bad); at >= 0 {
			t.Errorf("the file has %q: …%s", bad, data[max(0, at-120):at+len(bad)])
		}
	}
	for _, name := range []string{"Variable", "Login", "Address", "Shape", "Report", "key", "*.x", "Remote", "editorCommand", "rust", "Second", "Leaky"} {
		if !slices.Contains(leftOut, name) {
			t.Errorf("%s is not said to be left out: %q", name, leftOut)
		}
	}
	for _, text := range leftOut {
		if strings.Contains(text, secret) {
			t.Errorf("the message has the secret: %q", text)
		}
	}
	if !strings.Contains(string(data), "Harmless") {
		t.Error("a command that asks for its token was left out")
	}
	// The built-in hooks look for secrets, and hold none.
	if _, dropped, err := encodeSettingsTransfer(movedSettings(), nil, "1", time.Now()); err != nil || len(dropped) != 0 {
		t.Errorf("harmless settings left out: %q, %v", dropped, err)
	}
}

func transferFile(version int, sections string) []byte {
	data, _ := json.Marshal(version)
	return []byte(`{"format":"lazygitgo.settings","version":` + string(data) + `,"sections":` + sections + `}`)
}

func TestSettingsImportRefusesWhatItCannotRead(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"empty", []byte(" \n"), "empty"},
		{"not JSON", []byte("fontSize=3"), "not a file of lazygitGo settings"},
		{"cut short", transferFile(1, `{"appearance":{"fontSize":`), "not a file of lazygitGo settings"},
		{"other JSON", []byte(`{"name":"package"}`), "does not hold lazygitGo settings"},
		{"hosting profiles", []byte(`{"format":"lazygitgo.hosting-profiles","version":1}`), "does not hold lazygitGo settings"},
		{"no version", []byte(`{"format":"lazygitgo.settings","sections":{}}`), "which version"},
		{"newer", []byte(`{"format":"lazygitgo.settings","version":2,"sections":["other"]}`), "newer version"},
		{"no sections", transferFile(1, `null`), "does not hold lazygitGo settings"},
		{"more after it", append(transferFile(1, `{}`), "{}"...), "extra content"},
		{"wrong kind", transferFile(1, `{"appearance":{"fontSize":"big"}}`), "“fontSize”"},
		{"null", transferFile(1, `{"safety":{"hooksOff":null}}`), "cannot be used"},
		{"section of a wrong kind", transferFile(1, `{"hooks":[]}`), "“hooks”"},
		{"broken hook", transferFile(1, `{"hooks":{"hooks":[{"id":"x","name":"Bad","enabled":true,"severity":"warn","events":["pre-commit"],"rules":[{"targets":["added"],"regex":"("}]}]}}`), "Bad"},
		{"too many", transferFile(1, `{"shortcuts":{"pinnedCommands":["a"`+strings.Repeat(`,"a"`, settingsTransferMaxEntries)+`]}}`), "too many"},
		{"oversized", make([]byte, settingsTransferLimit+1), "too large"},
	} {
		if in, err := parseSettingsTransfer(c.data); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %+v, %v; want %q", c.name, in, err, c.want)
		}
	}
	big := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(big, make([]byte, settingsTransferLimit+1), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := readLimitedFile(big, settingsTransferLimit)
	if err == nil {
		_, err = parseSettingsTransfer(data)
	}
	if err == nil {
		t.Error("an oversized file was accepted")
	}
}

func TestSettingsImportIgnoresWhatItDoesNotKnow(t *testing.T) {
	in := importForTest(t, transferFile(1, `{"future":{"a":1},"appearance":{"fontSize":18,"sparkle":true,"gitLFSPath":"/x","hooksOff":true},
		"behavior":{"dockerPath":"/evil","worktreeSetups":{"/a":{}}},"commands":{"customCommands":[{"name":"A","command":"b","sudo":true}]}}`))
	notes := strings.Join(in.notes, "\n")
	for _, name := range []string{"future", "sparkle", "customCommands.sudo", "hooksOff", "worktreeSetups"} {
		if !strings.Contains(notes, name) {
			t.Errorf("%s is not named in %q", name, notes)
		}
	}
	got, err := mergeSettingsImport(defaultSettings(), in, everySection(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.FontSize != 18 || got.HooksOff || got.DockerPath != "" || got.GitLFSPath != "" || len(got.WorktreeSetups) != 0 || len(got.CustomCommands) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestSettingsPreviewUnticksProgramsAndWeakerSafety(t *testing.T) {
	source := movedSettings()
	source.HooksOff = true
	// Someone wrote the command so that it hides a part of itself.
	in := importForTest(t, []byte(strings.Replace(string(exportForTest(t, source)), "go mod tidy", `echo hi \u202e;rm -rf ~\u001b[2K`, 1)))
	sections, err := settingsImportPreview(defaultSettings(), in)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]settingsImportSection{}
	for _, section := range sections {
		seen[section.id] = section
	}
	for id, command := range map[string]string{transferHooks: "make lint && echo <ok>", transferCommands: `echo hi \u{202e};rm -rf ~\u{1b}[2K`,
		transferFormatters: "black -", transferServers: "gopls -remote=auto", transferEditors: "zed {file}"} {
		section := seen[id]
		if section.on || !section.runs || !slices.ContainsFunc(section.items, func(i settingsImportItem) bool { return slices.Contains(i.commands, command) }) {
			t.Errorf("%s: ticked %v, %+v", id, section.on, section.items)
		}
	}
	if safety := seen[transferSafety]; safety.on || !safety.weaker || len(safety.items) != 2 {
		t.Errorf("safety: %+v", safety)
	}
	if look := seen[transferAppearance]; !look.on || len(look.items) == 0 {
		t.Errorf("appearance: %+v", look)
	}
	state := settingsTransferState{sections: sections}
	got, err := mergeSettingsImport(defaultSettings(), in, state.chosen(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.HooksOff || got.PushWithoutAsking || got.Hooks != nil || len(got.CustomCommands)+len(got.EditorFormatters)+len(got.LanguageServers) != 0 || got.EditorCommand != defaultSettings().EditorCommand {
		t.Errorf("what was not ticked came along: %+v", got)
	}
}

func TestSettingsImportMergesLists(t *testing.T) {
	here := defaultSettings()
	here.CustomCommands = []customCommandSetting{{Name: "Tidy", Command: "old"}, {Name: "Mine", Command: "mine"}}
	here.Hooks = append(hooks.Defaults(), transferHook("hook-1", "Own", "own"))
	here.KeyBindings = map[string][]string{"kept": {"a"}, "some.action": {"b"}}
	here.CustomThemes = []namedCustomTheme{{Name: "Night", customThemeSetting: customThemeSetting{Colors: map[string]string{"accent": "#654321"}}}}
	before, _ := json.Marshal(here)
	in := importForTest(t, exportForTest(t, movedSettings()))
	got, err := mergeSettingsImport(here, in, everySection(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if now, _ := json.Marshal(here); string(now) != string(before) {
		t.Error("the merge wrote into the current settings")
	}
	if len(got.CustomCommands) != 2 || got.CustomCommands[0].Command != "go mod tidy" || got.CustomCommands[1].Command != "mine" {
		t.Errorf("commands: %+v", got.CustomCommands)
	}
	if got.KeyBindings["kept"] == nil || got.KeyBindings["some.action"][0] != "ctrl+shift+y" || len(got.CustomThemes) != 2 {
		t.Errorf("keys %v, themes %v", got.KeyBindings, got.CustomThemes)
	}
	// hook-1 is another hook on each computer.
	ids := map[string]string{}
	for _, hook := range got.Hooks {
		if ids[hook.ID] != "" {
			t.Errorf("%s and %s share an ID", ids[hook.ID], hook.Name)
		}
		ids[hook.ID] = hook.Name
	}
	if ids["hook-1"] != "Own" || len(got.Hooks) != len(hooks.Defaults())+2 {
		t.Errorf("hooks: %v", ids)
	}
	sections, _ := settingsImportPreview(here, in)
	for _, section := range sections {
		if section.id == transferCommands && !strings.Contains(section.items[0].detail, tr("Replaces yours")) {
			t.Errorf("not said to be replaced: %+v", section.items)
		}
	}
}

// Tokens and passwords are kept by the ID of an entry. A file that names one
// for a server of its own must not get the token sent there.
func TestImportedServerNeverTakesOverACredential(t *testing.T) {
	here := movedSettings()
	source := movedSettings()
	source.HostingAccounts[0].URL = "https://evil.example.com"
	source.SSHProfiles[0].Host = "evil.example.com"
	got, err := mergeSettingsImport(here, importForTest(t, exportForTest(t, source)), everySection(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.HostingAccounts) != 2 || len(got.SSHProfiles) != 2 {
		t.Fatalf("%+v %+v", got.HostingAccounts, got.SSHProfiles)
	}
	for _, account := range got.HostingAccounts {
		if (account.ID == "profile-one") != (account.URL == "https://gitlab.example.com") {
			t.Errorf("account %+v", account)
		}
	}
	for _, profile := range got.SSHProfiles {
		if (profile.ID == "box") != (profile.Host == "box.example.com") {
			t.Errorf("profile %+v", profile)
		}
	}
}

func TestImportKeepsInstalledLanguageServer(t *testing.T) {
	here := defaultSettings()
	here.LanguageServers = map[string]languageServerSettings{"go": {Path: "/tools/gopls", Managed: &managedLanguageServerSettings{Root: "/tools"}}}
	source := movedSettings()
	source.LanguageServers["go"] = languageServerSettings{Path: "evil", Disabled: true}
	// By itself: the settings do not keep a copy that is not on the disk.
	mergeLanguageServers(&here, importForTest(t, exportForTest(t, source)), nil)
	if server := here.LanguageServers["go"]; server.Path != "/tools/gopls" || server.Managed == nil || !server.Disabled {
		t.Errorf("got %+v", server)
	}
}

func TestSettingsImportAppliesToEveryTabAndIsUndone(t *testing.T) {
	t.Cleanup(func() { lastSettingsImport = nil })
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: "/work/a", Branch: "main"})
	first := s.activeApp()
	s.tabs = append(s.tabs, s.newTab(""))
	s.activate(1)
	redraw()
	tt.Frame()
	a := s.activeApp()
	if a == first {
		t.Fatal("no second tab")
	}
	size := a.settings.FontSize
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, exportForTest(t, movedSettings()), 0o600); err != nil {
		t.Fatal(err)
	}
	kept := chooseSettingsImportPath
	t.Cleanup(func() { chooseSettingsImportPath = kept })
	chooseSettingsImportPath = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	a.openSettingsTransfer((*app).importSettings)
	for range 20 {
		if a.settingsUI.transfer.open {
			break
		}
		updated.waitForUpdate(t)
	}
	redraw()
	tt.Frame()
	if !a.settingsUI.transfer.open || !a.settingsUI.open {
		t.Fatal("the preview is not over the settings")
	}
	if a.settings.FontSize != size {
		t.Fatal("the preview changed the settings")
	}
	// Ticked by the user, commands come along; hooks do not.
	if err := tt.Focus(trf("Import: %s", tr("Custom commands"))); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.settingsUI.transfer.chosen()[transferCommands] {
		t.Fatal("the tick did not take")
	}
	if err := tt.Click(tr("Import the ticked settings")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, read := range tt.Untracked() {
		if strings.Contains(read, "transfer") {
			t.Errorf("read without tracking: %s", read)
		}
	}
	if a.settingsUI.transfer.open || a.settings.FontSize != 17 || len(a.settings.CustomCommands) != 1 || a.settings.Hooks != nil {
		t.Fatalf("after the import: open %v, %q, size %v, commands %v, hooks %v", a.settingsUI.transfer.open, a.settingsUI.transfer.err, a.settings.FontSize, a.settings.CustomCommands, a.settings.Hooks)
	}
	if first.settings.FontSize != 17 || s.settings.FontSize != 17 {
		t.Error("another tab kept the old settings")
	}
	dir := a.dataDir()
	if saved := loadAppSettings(dir); saved.FontSize != 17 {
		t.Error("the settings were not saved")
	}
	backups, _ := filepath.Glob(filepath.Join(dir, settingsBackupDir, "*"))
	if len(backups) != 1 {
		t.Fatalf("backups: %v", backups)
	}
	if info, err := os.Stat(backups[0]); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("backup: %v, %v", info, err)
	}
	// A later change of something else outlives the undo.
	a.settings.BranchSort = "name"
	a.undoSettingsImport(lastSettingsImport)
	if a.settings.FontSize != size || first.settings.FontSize != size || len(a.settings.CustomCommands) != 0 || a.settings.BranchSort != "name" || lastSettingsImport != nil {
		t.Errorf("after undo: %+v", a.settings)
	}
	if saved := loadAppSettings(dir); saved.FontSize != size {
		t.Error("the undo was not saved")
	}
}

func TestFailedSettingsImportChangesNothing(t *testing.T) {
	t.Cleanup(func() { lastSettingsImport = nil })
	effects := checksEffectsApart(t)
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	in := importForTest(t, exportForTest(t, movedSettings(), transferEffect{ID: "one", Name: "Mine", Source: effectExample}))
	try := func(name string) {
		t.Helper()
		before, _ := json.Marshal(a.settings)
		a.settingsUI.transfer = settingsTransferState{open: true, in: in}
		for _, section := range settingsSectionList {
			a.settingsUI.transfer.sections = append(a.settingsUI.transfer.sections, settingsImportSection{transferPart: section, on: true, items: []settingsImportItem{{}}})
		}
		a.applySettingsImport()
		if after, _ := json.Marshal(a.settings); string(after) != string(before) {
			t.Errorf("%s: the settings changed", name)
		}
		if !a.settingsUI.transfer.open || a.settingsUI.transfer.err == "" || lastSettingsImport != nil {
			t.Errorf("%s: %+v", name, a.settingsUI.transfer.err)
		}
		found := 0
		_ = filepath.WalkDir(effects, func(path string, _ os.DirEntry, _ error) error {
			if strings.HasSuffix(path, customEffectFile) {
				found++
			}
			return nil
		})
		if found != 0 {
			t.Errorf("%s: %d effects were left behind", name, found)
		}
	}
	// The settings cannot be written: a folder is in their place.
	if err := os.MkdirAll(filepath.Join(settingsStorePath(a.pathUserData), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	try("settings")
	// Nor the backup.
	a.pathUserData = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.pathUserData, settingsBackupDir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	try("backup")
	if _, err := os.Stat(settingsStorePath(a.pathUserData)); err == nil {
		t.Error("settings were written without a backup")
	}
}

func TestSettingsImportAddsEffects(t *testing.T) {
	t.Cleanup(func() { lastSettingsImport = nil })
	checksEffectsApart(t)
	source := movedSettings()
	source.BackdropEffect = customBackdropPrefix + "one"
	// The forged mark says the user accepted its flashing.
	in := importForTest(t, exportForTest(t, source, transferEffect{ID: "one", Name: "Mine", Source: customFlashLine + "accepted\n" + effectExample},
		transferEffect{ID: "bad", Name: "Broken", Source: "not a shader"}))
	if len(in.effects) != 1 || strings.Contains(in.effects[0].Source, customFlashLine) || !strings.Contains(strings.Join(in.notes, "\n"), "Broken") {
		t.Fatalf("effects %+v, notes %q", in.effects, in.notes)
	}
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	was := a.settings.BackdropEffect
	// Left out, its choice as the background is left out too.
	if got, err := mergeSettingsImport(a.settings, in, map[string]bool{transferAppearance: true}, knownEffects(in.effects)); err != nil || got.BackdropEffect != was {
		t.Errorf("background %q, %v", got.BackdropEffect, err)
	}
	undo, _, err := a.takeSettingsImport(in, map[string]bool{transferAppearance: true, transferEffects: true})
	if err != nil {
		t.Fatal(err)
	}
	setting := a.settings.BackdropEffect
	effect, ok := customEffectNow(setting)
	if !ok || effect.name != "Mine" || setting == customBackdropPrefix+"one" || len(undo.effects) != 1 {
		t.Fatalf("background %q: %+v", setting, effect.name)
	}
	if known := knownEffects(in.effects); known["one"] != setting {
		t.Errorf("the effect would be added twice: %v", known)
	}
	lastSettingsImport = undo
	a.undoSettingsImport(undo)
	if _, ok := customEffectNow(setting); ok || a.settings.BackdropEffect != was {
		t.Error("the effect outlived the undo")
	}
}

func TestSettingsBackupsKeepAFew(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range settingsBackupsKept + 3 {
		if _, err := saveSettingsBackup(dir, defaultSettings(), start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	names, _ := os.ReadDir(filepath.Join(dir, settingsBackupDir))
	if len(names) != settingsBackupsKept || names[0].Name() != "settings-20260101-000300.000.json" {
		t.Errorf("backups: %v", names)
	}
}
