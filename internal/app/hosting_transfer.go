package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// A hosting configuration travels as a small JSON file with every field the
// editor has, the access token and the repository's web addresses included, so
// importing it on another computer restores the configuration whole. Because the
// token is in it, the app asks before a file or the clipboard gets it.
const (
	hostingTransferFormat  = "lazygitgo.git-hosting"
	hostingTransferVersion = 1
	// hostingTransferLimit bounds what an import reads; a configuration is a few
	// hundred bytes, so anything larger is not one.
	hostingTransferLimit = 256 << 10
	// hostingTransferMaxItems bounds how many configurations one file adds.
	hostingTransferMaxItems = 50
)

// hostingTransferItem is one configuration in a file.
type hostingTransferItem struct {
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	URL      string   `json:"url"`
	Username string   `json:"username,omitempty"`
	Project  string   `json:"project"`
	Aliases  []string `json:"aliases"`
	// The issue tracker's page and its link, and for one other than the host's
	// own its name and project keys.
	IssuesURL string   `json:"issuesURL"`
	IssueLink string   `json:"issueLink"`
	IssueName string   `json:"issueName,omitempty"`
	IssueKeys []string `json:"issueKeys,omitempty"`
	// WebAddresses are the web addresses of the repository's remotes, by
	// remote name, as the editor's Web address fields hold them.
	WebAddresses map[string]string `json:"webAddresses"`
	// Token is the access token, in plain text.
	Token string `json:"token"`
}

// hostingImport is one checked configuration with what goes beside it.
type hostingImport struct {
	account      hostingAccount
	tracker      issueTracker
	token        string
	webAddresses map[string]string
}

// hostingTransferFile is the file: a single configuration's fields at the top
// level, or several under "configurations".
type hostingTransferFile struct {
	Format         string                `json:"format,omitempty"`
	Version        int                   `json:"version,omitempty"`
	Configurations []hostingTransferItem `json:"configurations,omitempty"`
	hostingTransferItem
}

// encodeHostingTransfer is the file for one configuration.
func encodeHostingTransfer(item hostingTransferItem) ([]byte, error) {
	if item.Aliases == nil {
		item.Aliases = []string{}
	}
	if item.WebAddresses == nil {
		item.WebAddresses = map[string]string{}
	}
	file := hostingTransferFile{Format: hostingTransferFormat, Version: hostingTransferVersion, hostingTransferItem: item}
	return json.MarshalIndent(file, "", "  ")
}

// parseHostingTransfer checks a file and returns the configurations it holds,
// each normalised as the editor would have saved it. A file with anything wrong
// adds nothing: the error names the field, so it can be fixed and tried again.
// IDs are left empty; the importer gives each a new one.
func parseHostingTransfer(data []byte) ([]hostingImport, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New(tr("The file is empty."))
	}
	if len(data) > hostingTransferLimit {
		return nil, errors.New(tr("The file is too large to be a Git hosting configuration."))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var file hostingTransferFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s %s", tr("This is not valid JSON for a Git hosting configuration:"), safeError(err))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New(tr("The file has extra content after the configuration."))
	}
	if file.Format != "" && file.Format != hostingTransferFormat {
		return nil, errors.New(tr("This file is not a Git hosting configuration."))
	}
	if file.Version > hostingTransferVersion {
		return nil, errors.New(tr("This file was made by a newer version of the app."))
	}
	items := file.Configurations
	if len(items) == 0 {
		items = []hostingTransferItem{file.hostingTransferItem}
	} else if file.hostingTransferItem.URL != "" || file.hostingTransferItem.Provider != "" || file.hostingTransferItem.Name != "" {
		return nil, errors.New(tr("Use either one configuration or a list, not both."))
	}
	if len(items) > hostingTransferMaxItems {
		return nil, errors.New(tr("The file holds too many configurations."))
	}
	accounts := make([]hostingImport, 0, len(items))
	for index, item := range items {
		account, err := item.parsed()
		if err != nil {
			if len(items) > 1 {
				return nil, fmt.Errorf("#%d: %w", index+1, err)
			}
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

func (item hostingTransferItem) parsed() (hostingImport, error) {
	provider := strings.ToLower(strings.TrimSpace(item.Provider))
	switch provider {
	case hostingProviderGitHub, hostingProviderGitLab, hostingProviderBitbucket, hostingProviderGitea, hostingProviderGerrit:
	default:
		return hostingImport{}, errors.New(tr(`"provider" must be github, gitlab, bitbucket, gitea or gerrit.`))
	}
	serverURL, ok := normalizeHostingAccountURL(provider, item.URL)
	if !ok {
		return hostingImport{}, errors.New(tr(`"url" must be a server address such as https://gitlab.example.com.`))
	}
	project, ok := normalizeHostingProject(item.Project)
	if !ok {
		return hostingImport{}, errors.New(tr(`"project" cannot contain spaces.`))
	}
	issuesURL, issueLink := strings.TrimSpace(item.IssuesURL), strings.TrimSpace(item.IssueLink)
	if strings.IndexFunc(issuesURL+issueLink+item.IssueName, func(r rune) bool { return r < ' ' }) >= 0 {
		return hostingImport{}, errors.New(tr(`"issuesURL" and "issueLink" cannot contain control characters.`))
	}
	username := strings.TrimSpace(item.Username)
	if provider != hostingProviderGerrit {
		username = ""
	}
	if strings.IndexFunc(username, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0 {
		return hostingImport{}, errors.New(tr(`"username" cannot contain control characters.`))
	}
	token := strings.TrimSpace(item.Token)
	if strings.IndexFunc(token, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0 {
		return hostingImport{}, errors.New(tr(`"token" cannot contain control characters.`))
	}
	web := make(map[string]string, len(item.WebAddresses))
	for remote, address := range item.WebAddresses {
		remote, address = strings.TrimSpace(remote), strings.TrimSpace(address)
		if address == "" {
			continue
		}
		normalized, ok := normalizeRemoteWebURL(address)
		if !ok || remote == "" {
			return hostingImport{}, errors.New(tr(`"webAddresses" must map a remote name to an HTTP(S) web URL without credentials.`))
		}
		web[remote] = normalized
	}
	return hostingImport{
		account: hostingAccount{
			Name: normalizeHostingProfileName(item.Name), Provider: provider, URL: serverURL, Username: username, Project: project,
			Aliases: normalizeHostingAliases(item.Aliases),
		},
		tracker: issueTracker{Name: item.IssueName, Link: issueLink, ListURL: issuesURL, Keys: item.IssueKeys},
		token:   token, webAddresses: web,
	}, nil
}

// hostingTransferFileName is the name a configuration's file starts as.
func hostingTransferFileName(account hostingAccount) string {
	var name strings.Builder
	for _, r := range strings.ToLower(account.Name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			name.WriteRune(r)
		case r == ' ', r == '·':
			name.WriteRune('-')
		}
	}
	base := strings.Trim(name.String(), "-.")
	if base == "" {
		base = "git-hosting"
	}
	return base + ".json"
}

// chooseHostingImportPath is the native file picker; tests answer it instead.
var chooseHostingImportPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// hostingTransferFor is everything the editor holds for a configuration: the
// repository's project and issue settings when it is the one applied to it, its
// web addresses, and the saved token.
func (a *app) hostingTransferFor(account hostingAccount) hostingTransferItem {
	item := hostingTransferItem{
		Name: account.Name, Provider: account.Provider, URL: account.URL, Username: account.Username, Project: account.Project,
		Aliases: account.Aliases,
	}
	var sources []string
	if account.Issues != nil {
		sources = account.Issues.Sources
	}
	if key := a.hostingAccess.repoKey; key != "" {
		if binding, ok := a.hostingBindingForRepository(key); ok && binding.ProfileID == account.ID {
			item.Project, sources = binding.Project, a.issueSourcesOf(key)
			item.WebAddresses = maps.Clone(a.settings.RemoteWebURLs[key])
		}
	}
	for _, id := range sources {
		if at := issueTrackerIndex(a.settings.IssueTrackers, id); at >= 0 {
			tracker := a.settings.IssueTrackers[at]
			item.IssueName, item.IssueLink, item.IssuesURL, item.IssueKeys = tracker.Name, tracker.Link, tracker.ListURL, tracker.Keys
			break
		}
	}
	if token, found, _ := a.hostingToken(account); found {
		item.Token = token
	}
	return item
}

// confirmHostingShare asks before a configuration leaves the app, as a file or
// on the clipboard. It holds the access token in plain text, so whoever gets it
// can act as the user on that server.
func (a *app) confirmHostingShare(account hostingAccount, title, label string, run func(hostingTransferItem)) {
	a.askConfirm(confirmRequest{
		title:        title,
		message:      trf("Share the configuration “%s”?", account.Name),
		detail:       tr("It holds every field of the configuration, including the access token in plain text. Anyone who gets the file or the copied text can use the token. Share it only with people you trust, and keep it private."),
		confirmLabel: label,
		destructive:  true,
		run:          func() { run(a.hostingTransferFor(account)) },
	})
}

// exportHostingProfile asks, then saves one configuration to a file the user
// picks.
func (a *app) exportHostingProfile(account hostingAccount) {
	a.confirmHostingShare(account, "Export configuration", "Export", a.saveHostingProfileFile)
}

// copyHostingProfile asks, then puts one configuration's JSON on the clipboard.
func (a *app) copyHostingProfile(account hostingAccount, services uiServices) {
	a.confirmHostingShare(account, "Copy configuration", "Copy", func(item hostingTransferItem) {
		data, err := encodeHostingTransfer(item)
		if err != nil {
			a.hostingAccess.err = safeError(err)
			return
		}
		services.WriteClipboard(string(data) + "\n")
		a.hostingAccess.err = ""
		a.hostingAccess.notice = tr("Copied with the token. Paste it only where you trust.")
		a.notifyCopy(tr("Copied configuration"), account.Name)
	})
}

func (a *app) saveHostingProfileFile(item hostingTransferItem) {
	account := hostingAccount{Name: item.Name}
	data, err := encodeHostingTransfer(item)
	if err != nil {
		a.hostingAccess.err = safeError(err)
		return
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export configuration"),
		DefaultPath: a.patchDialogDefaultPath(hostingTransferFileName(account)),
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("JSON files"), Extensions: []string{"json"}}},
	}
	go func() {
		defer a.recoverBackground()
		path, err := chooseSavePath(opts)
		if err == nil && path != "" {
			err = os.WriteFile(path, append(data, '\n'), 0o600)
		}
		a.update(func() {
			switch {
			case err != nil:
				a.hostingAccess.err, a.hostingAccess.notice = safeError(err), ""
			case path != "":
				a.hostingAccess.err = ""
				a.hostingAccess.notice = tr("Exported with the token. Keep the file private.")
				a.notifySaved("Exported the configuration", path)
			}
		})
	}()
}

// importHostingProfile opens a JSON file, checks it, and adds each
// configuration it holds as a new one, applying the first to the repository the
// dialog was opened from.
func (a *app) importHostingProfile() {
	if a.hostingAccess.busy {
		return
	}
	opts := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Import configuration"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Import"),
		Filters:     []mygo.FileFilter{{Name: tr("JSON files"), Extensions: []string{"json"}}},
	}
	seq := a.hostingAccess.seq
	go func() {
		defer a.recoverBackground()
		paths, err := chooseHostingImportPath(opts)
		if err == nil && len(paths) == 0 {
			return
		}
		var accounts []hostingImport
		if err == nil {
			var data []byte
			data, err = readLimitedFile(paths[0], hostingTransferLimit)
			if err == nil {
				accounts, err = parseHostingTransfer(data)
			}
		}
		a.update(func() {
			if seq != a.hostingAccess.seq {
				return
			}
			if err != nil {
				a.hostingAccess.err, a.hostingAccess.notice = safeError(err), ""
				return
			}
			a.addImportedHostingProfiles(accounts)
		})
	}()
}

// readLimitedFile reads a file but never more than limit bytes plus one, so an
// oversized or endless file is refused without being loaded.
func readLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit+1))
}

// addImportedHostingProfiles saves checked configurations as new ones, each
// with its own ID and a name no other configuration has, keeps their tokens in
// the keychain, and applies the first to the open repository at once.
func (a *app) addImportedHostingProfiles(imports []hostingImport) {
	state := &a.hostingAccess
	if len(imports) == 0 {
		return
	}
	var firstID string
	missingToken := false
	persistent := true
	for _, imported := range imports {
		account := imported.account
		id, err := newHostingProfileID()
		if err != nil {
			state.err, state.notice = safeError(err), ""
			return
		}
		account.ID = id
		if account.Name == "" {
			account.Name = defaultHostingProfileName(account)
		}
		account.Name = uniqueHostingProfileName(a.settings.HostingAccounts, account.Name, "")
		project := account.Project
		choice, elsewhere := issueChoiceForAddresses(&a.settings.IssueTrackers, account, project, imported.tracker)
		if state.repoKey != "" {
			// As when one is created from a repository: the project and the issues
			// are that repository's, not every repository's.
			account.Project = ""
		} else if elsewhere {
			account.Issues = &choice
		}
		a.settings.HostingAccounts = append(a.settings.HostingAccounts, account)
		if imported.token != "" {
			if a.sshSecrets().Set(hostingSecretRef(account), imported.token) != nil {
				persistent = false
			}
		} else {
			missingToken = true
		}
		if firstID == "" {
			firstID = id
			if state.repoKey != "" {
				if a.settings.HostingBindings == nil {
					a.settings.HostingBindings = map[string]hostingBinding{}
				}
				a.settings.HostingBindings[state.repoKey] = hostingBinding{ProfileID: id, Project: project}
				if elsewhere {
					a.settings.setIssueChoice(state.repoKey, choice)
				}
				a.applyHostingWebAddresses(imported.webAddresses)
			}
		}
	}
	a.saveSettings()
	state.profileID = firstID
	notice := tr("Imported and applied.")
	if len(imports) > 1 {
		notice = trf("Imported %d configurations. The first is applied.", len(imports))
	}
	if missingToken {
		notice += " " + tr("The file had no token; open Edit and add it to finish.")
	}
	a.showHostingAccessList(notice)
	a.notifyHostingAccessChanged()
	a.reloadChangeRequestsAfterAccessChange()
	if !persistent {
		a.notify("warning", "Token saved for this session only", tr("The system keychain is unavailable, so the token will be forgotten when the app closes."))
	}
}

// hostingImportButton sits beside "Add".
func (a *app) hostingImportButton() {
	iconTextButton("Import", "Add a configuration from a JSON file", folderOpenIcon, false, a.importHostingProfile)
}
