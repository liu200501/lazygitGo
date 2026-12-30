package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	settingsBackupDir = "settings-backups"
	// settingsBackupsKept is how many of the copies made before an import stay.
	settingsBackupsKept = 5
)

// settingsTransferState is the import dialog.
type settingsTransferState struct {
	open bool
	// seq tells the file asked for last from one that arrives late.
	seq      int
	file     string
	in       *settingsImport
	sections []settingsImportSection
	// folded are the sections whose list of changes is shut.
	folded map[string]bool
	err    string
}

// settingsUndo is what takes an import back.
type settingsUndo struct {
	before, after appSettings
	// effects are the settings of the background effects it added.
	effects []string
}

// lastSettingsImport can be taken back until the app closes, from any tab. It is
// used on the window's goroutine only.
var lastSettingsImport *settingsUndo

// --- export ---

// confirmExportSettings says what the file will hold before it asks where to
// put it.
func (a *app) confirmExportSettings() {
	a.askConfirm(confirmRequest{
		title:   "Export settings",
		message: tr("Save the lazygitGo settings to a file, to use them on another computer?"),
		detail: tr("Passwords, tokens and passphrases stay in this computer's keychain and are never exported. Commands and other entries that seem to hold one are left out.") + "\n\n" +
			tr("What belongs to this computer stays here too: paths, places of programs, settings of single repositories, recent repositories, history and the window's layout. Git identities are in Git's own configuration.") + "\n\n" +
			tr("The file does name your servers, hooks and commands. Read it before you share it."),
		confirmLabel: "Export",
		run:          a.exportSettings,
	})
}

func (a *app) exportSettings() {
	data, leftOut, err := encodeSettingsTransfer(a.settings, exportedEffects(), currentAppVersion(), time.Now())
	if err != nil {
		a.notify("error", "Could not export the settings", safeError(err))
		return
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export settings"),
		DefaultPath: "lazygitgo-settings.json",
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("JSON files"), Extensions: []string{"json"}}},
	}
	go func() {
		defer a.recoverBackground()
		path, err := chooseSavePath(opts)
		if err == nil && path != "" {
			err = writePrivateFile(path, data)
		}
		a.update(func() {
			switch {
			case err != nil:
				a.notify("error", "Could not export the settings", safeError(err))
			case path != "":
				a.notifySaved("Settings exported", path)
				if len(leftOut) > 0 {
					a.notifyToast(appToast{kind: "warning", title: "Some settings were left out",
						description: trf("They seem to hold a password or a token, or need a program at a path of this computer: %s", noteNames(leftOut)),
						timeout:     20 * time.Second})
				}
			}
		})
	}()
}

// writePrivateFile replaces a file as a whole, and lets only the user read it.
func writePrivateFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".settings-*") // 0600
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}

// --- import ---

// chooseSettingsImportPath is the native file picker; tests answer it instead.
var chooseSettingsImportPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// importSettings asks for a file, checks it and shows what it would change.
func (a *app) importSettings() {
	state := &a.settingsUI.transfer
	state.seq++
	seq := state.seq
	opts := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Import settings"),
		ButtonLabel: tr("Open"),
		Filters:     []mygo.FileFilter{{Name: tr("JSON files"), Extensions: []string{"json"}}},
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseSettingsImportPath(opts)
		if err == nil && len(paths) == 0 {
			return
		}
		var in *settingsImport
		if err == nil {
			var data []byte
			if data, err = readLimitedFile(paths[0], settingsTransferLimit); err == nil {
				in, err = parseSettingsTransfer(data)
			}
		}
		a.update(func() {
			if seq != a.settingsUI.transfer.seq {
				return
			}
			var sections []settingsImportSection
			if err == nil {
				sections, err = settingsImportPreview(a.settings, in)
			}
			if err != nil {
				a.notify("error", "Could not import the settings", safeError(err))
				return
			}
			a.settingsUI.transfer = settingsTransferState{open: true, seq: seq, file: filepath.Base(paths[0]), in: in,
				sections: sections, folded: map[string]bool{}}
			for _, section := range sections {
				// What needs a decision is never shut.
				a.settingsUI.transfer.folded[section.id] = !section.runs && !section.weaker && len(section.items) > 6
			}
		})
	}()
}

func (a *app) closeSettingsImport() {
	a.settingsUI.transfer = settingsTransferState{seq: a.settingsUI.transfer.seq + 1}
}

func (s *settingsTransferState) chosen() map[string]bool {
	chosen := map[string]bool{}
	for _, section := range s.sections {
		if section.on && len(section.items) > 0 {
			chosen[section.id] = true
		}
	}
	return chosen
}

// applySettingsImport puts the ticked sections in force. Until the new settings
// are in their file, everything is as it was.
func (a *app) applySettingsImport() {
	state := &a.settingsUI.transfer
	chosen := state.chosen()
	if state.in == nil || len(chosen) == 0 {
		return
	}
	if a.languageServerLifecycleBusy() {
		state.err = tr("A language server is being installed or removed. Try again when that is done.")
		return
	}
	undo, backup, err := a.takeSettingsImport(state.in, chosen)
	if err != nil {
		state.err = trf("Nothing was changed: %s", safeError(err))
		return
	}
	lastSettingsImport = undo
	a.closeSettingsImport()
	a.settingsReplaced(undo.before)
	a.notifyToast(appToast{kind: "success", title: "Settings imported",
		description: trf("The settings from before are kept in %s", backup),
		action:      "Undo", onAction: func() { a.undoSettingsImport(undo) },
		timeout: 20 * time.Second, keepTimeout: true})
}

// takeSettingsImport saves a backup, then the settings with the import.
func (a *app) takeSettingsImport(in *settingsImport, chosen map[string]bool) (undo *settingsUndo, backup string, err error) {
	dir := a.dataDir()
	if dir == "" {
		return nil, "", errors.New(tr("The folder of the app's data is not available."))
	}
	before, err := cloneSettings(a.settings)
	if err != nil {
		return nil, "", err
	}
	if backup, err = saveSettingsBackup(dir, before, time.Now()); err != nil {
		return nil, "", err
	}
	effects := knownEffects(in.effects)
	var added []string
	if chosen[transferEffects] {
		if effects, added, err = addTransferredEffects(in.effects); err != nil {
			return nil, "", err
		}
	}
	next, err := mergeSettingsImport(before, in, chosen, effects)
	if err == nil {
		err = saveAppSettings(dir, next)
	}
	var after appSettings
	if err == nil {
		after, err = cloneSettings(next)
	}
	if err != nil {
		for _, setting := range added {
			err = errors.Join(err, deleteCustomEffect(setting))
		}
		return nil, "", err
	}
	a.settings = next
	return &settingsUndo{before: before, after: after, effects: added}, backup, nil
}

// undoSettingsImport puts back every setting the import changed. What was
// changed elsewhere since then stays.
func (a *app) undoSettingsImport(undo *settingsUndo) {
	if undo == nil || lastSettingsImport != undo {
		return
	}
	if a.languageServerLifecycleBusy() {
		a.notify("error", "Could not undo the import", tr("A language server is being installed or removed. Try again when that is done."))
		return
	}
	if a.latestSettings != nil {
		// The notification may be of a tab left since then.
		a.settings = a.latestSettings()
	}
	now, err := cloneSettings(a.settings)
	var next, before appSettings
	if err == nil {
		next, err = cloneSettings(a.settings)
	}
	if err == nil {
		before, err = cloneSettings(undo.before)
	}
	if err == nil {
		into, old, imported := reflect.ValueOf(&next).Elem(), reflect.ValueOf(before), reflect.ValueOf(undo.after)
		for _, field := range settingFields() {
			if !sameSetting(old.Field(field.index), imported.Field(field.index)) {
				into.Field(field.index).Set(old.Field(field.index))
			}
		}
		err = saveAppSettings(a.dataDir(), next)
	}
	if err != nil {
		a.notify("error", "Could not undo the import", safeError(err))
		return
	}
	lastSettingsImport = nil
	a.settings = next
	a.settingsReplaced(now)
	for _, setting := range undo.effects {
		// One the user chose since then is in use.
		if a.settings.BackdropEffect != setting {
			_ = deleteCustomEffect(setting)
		}
	}
	a.notify("success", "Import undone", tr("The settings are as they were before the import."))
}

// saveSettingsBackup writes the settings beside the app's data and keeps the
// last few such files.
func saveSettingsBackup(dir string, settings appSettings, now time.Time) (string, error) {
	folder := filepath.Join(dir, settingsBackupDir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, "settings-"+now.Format("20060102-150405.000")+".json")
	if err := writePrivateFile(path, data); err != nil {
		return "", err
	}
	// The names sort by time.
	names, _ := filepath.Glob(filepath.Join(folder, "settings-*.json"))
	slices.Sort(names)
	for len(names) > settingsBackupsKept {
		_ = os.Remove(names[0])
		names = names[1:]
	}
	return path, nil
}

// settingsReplaced puts settings in force that were changed as a whole, in this
// tab and in the others.
func (a *app) settingsReplaced(before appSettings) {
	changed := func(name string) bool {
		return !sameSetting(reflect.ValueOf(before).FieldByName(name), reflect.ValueOf(a.settings).FieldByName(name))
	}
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.hunkWordingChoice = hunkWordingChoice(a.settings.HunkButtonWording)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	a.settingsUI.indexLimitChoice = ""
	a.loadGoLanguageServerDraft()
	setCodeSearchIndexLimitGiB(a.settings.CodeSearchIndexLimitGiB)
	diffConnectors.Store(!a.settings.DiffConnectorsOff)
	a.applySettingsChange()
	applyResourceReadout(a.settings)
	a.syncWindowPicture()
	if changed("LanguageServers") {
		a.languageServersReplaced()
	}
	if changed("GraphTopological") && a.graphFilter.narrows() {
		a.reloadGraphOrder()
	}
	if a.onSettingsReplaced != nil {
		a.onSettingsReplaced(changed("LanguageServers"))
	}
	if changed("HostingAccounts") || changed("IssueTrackers") {
		a.notifyHostingAccessChanged()
		a.reloadChangeRequestsAfterAccessChange()
		a.reloadIssuesAfterAccessChange()
	}
	a.changed()
}

// languageServersReplaced ends the running servers, which start again as they
// are now configured when their files are next on screen.
func (a *app) languageServersReplaced() {
	a.stopAdditionalLanguageServers()
	a.stopGoLanguageServer()
	for _, document := range a.code.documents {
		// A custom server may be for files no other is.
		a.configureGoLanguageDocument(document)
		a.configureCodeBlame(document)
	}
}

// spreadSettings hands settings changed as a whole to every tab. Each has a copy
// of its own, and one left with the old would write it back over the file.
func (s *shell) spreadSettings(source *app, languageServers bool) {
	s.settings, s.settingsLoaded = source.settings, source.settingsLoaded
	for _, t := range s.tabs {
		if t == nil || t.app == nil || t.app == source {
			continue
		}
		s.pushSettings(t.app)
		if languageServers {
			t.app.languageServersReplaced()
		}
	}
	s.loadPaletteState()
}

// --- custom background effects ---

// exportedEffects are the user's background effects. What was found or accepted
// about their flashing stays behind: the other computer checks them again.
func exportedEffects() []transferEffect {
	customEffects.Lock()
	defer customEffects.Unlock()
	var effects []transferEffect
	for _, effect := range readCustomEffects() {
		effects = append(effects, transferEffect{ID: effect.id, Name: effect.name, Source: effect.source})
	}
	return effects
}

// knownEffects are the settings that name the effects of a file which are here
// already, by their ID in the file.
func knownEffects(effects []transferEffect) map[string]string {
	customEffects.Lock()
	defer customEffects.Unlock()
	known := map[string]string{}
	for _, effect := range effects {
		for _, here := range readCustomEffects() {
			if strings.TrimSpace(here.source) == strings.TrimSpace(effect.Source) {
				known[effect.ID] = customBackdropPrefix + here.id
			}
		}
	}
	return known
}

// addTransferredEffects adds the effects that are not here yet, beside those that
// are, and returns the settings that name all of them and those it added. They
// are compiled and checked for flashing when one is first shown. Nothing is
// added when one cannot be.
func addTransferredEffects(effects []transferEffect) (settings map[string]string, added []string, err error) {
	settings = knownEffects(effects)
	c := &customEffects
	for _, effect := range effects {
		if settings[effect.ID] != "" {
			continue
		}
		c.Lock()
		if err = os.ErrNotExist; c.dir != "" {
			err = os.MkdirAll(c.dir, 0o755)
		}
		if err == nil {
			id := strings.TrimPrefix(newTransferID("e"), "e-")[:12]
			entry := &customEffect{id: id, name: freeEffectName(id, effect.Name, readCustomEffects()), source: plainEffectSource(effect.Source)}
			if err = writeCustomEffect(entry); err == nil {
				c.list = append(c.list, entry)
				settings[effect.ID] = customBackdropPrefix + id
				added = append(added, settings[effect.ID])
			}
		}
		c.Unlock()
		if err != nil {
			for _, setting := range added {
				err = errors.Join(err, deleteCustomEffect(setting))
			}
			return nil, nil, err
		}
	}
	return settings, added, nil
}
