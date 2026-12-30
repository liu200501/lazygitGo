package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A server is downloaded in its latest version, or the one the user chose in
// the catalog. The versions there are come from where the server does, and are
// asked for when its configuration is opened.

// maxLanguageServerVersions is how many versions are offered, newest first.
const maxLanguageServerVersions = 40

var (
	// A version goes into the arguments of package managers and into addresses.
	languageServerVersionPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$`)
	stableVersionPattern         = regexp.MustCompile(`^v?\d+(\.\d+)*$`)
	shownVersionPattern          = regexp.MustCompile(`\d+([.-]\d+)+[0-9A-Za-z.+_-]*`)
)

// nodeLanguageServerPackages are the npm packages of the servers that are
// some; the first is the server's own.
var nodeLanguageServerPackages = map[string][]string{
	"typescript": {"typescript"}, "tailwind": {"@tailwindcss/language-server"}, "oxlint": {"oxlint"},
	"html": {"@t1ckbase/vscode-langservers-extracted"}, "css": {"@t1ckbase/vscode-langservers-extracted"},
	"json": {"@t1ckbase/vscode-langservers-extracted"}, "eslint": {"@t1ckbase/vscode-langservers-extracted"},
	"basedpyright": {"basedpyright"}, "yaml": {"yaml-language-server"}, "vue": {vueLanguageServerPackage, "typescript"},
	"svelte": {"svelte-language-server"}, "astro": {"@astrojs/language-server", "typescript"},
	"bash": {"bash-language-server"}, "docker": {"dockerfile-language-server-nodejs"},
	"intelephense": {"intelephense"}, "prisma": {"@prisma/language-server"},
}

// releaseLanguageServerRepositories are where GitHub releases are downloaded.
var releaseLanguageServerRepositories = map[string]string{
	"rust": "rust-lang/rust-analyzer", "clangd": "clangd/clangd", "lua": "LuaLS/lua-language-server", "zls": "zigtools/zls",
	"tombi": "tombi-toml/tombi", "neocmake": "neocmakelsp/neocmakelsp", "kotlin": "fwcd/kotlin-language-server",
	"marksman": "artempyanykh/marksman",
}

// recommendedLanguageServerVersion is the version a server is downloaded in
// when the user chose none, where that is not the latest.
func recommendedLanguageServerVersion(id string) string {
	if id == "vue" {
		return vueLanguageServerVersion
	}
	return ""
}

// nodeLanguageServerPackageSpecs are a server's npm packages with the versions
// to install.
func nodeLanguageServerPackageSpecs(profile languageServerProfile, packages []string) []string {
	specs := make([]string, 0, len(packages))
	for i, name := range packages {
		version := "latest"
		if name == "typescript" {
			// Astro and Vue still use the JavaScript SDK. The TypeScript profile
			// uses the native server instead.
			version = "6"
			if profile.ID == "typescript" {
				version = "7"
			}
		}
		if i == 0 {
			version = cmp.Or(profile.Version, recommendedLanguageServerVersion(profile.ID), version)
		}
		specs = append(specs, name+"@"+version)
	}
	return specs
}

// versionedLanguageServerPackage joins a package and the chosen version as its
// manager writes them; without one, latest is what the manager needs then.
func versionedLanguageServerPackage(name, separator, version, latest string) string {
	if version == "" {
		return name + latest
	}
	return name + separator + version
}

// languageServerVersioned reports that a server's version can be chosen. The
// Java server is a rolling build, and SDKs bring theirs.
func languageServerVersioned(id string) bool {
	switch id {
	case goLanguageServerID, "ty", "ruff", "terraform", "ruby", "csharp":
		return true
	}
	return nodeLanguageServerPackages[id] != nil || releaseLanguageServerRepositories[id] != ""
}

// languageServerVersionList is what is known of a server's versions.
type languageServerVersionList struct {
	loading  bool
	err      string
	latest   string
	versions []string // newest first
}

var fetchLanguageServerVersions = listLanguageServerVersions

// loadLanguageServerVersions asks for a server's versions, once.
func (a *app) loadLanguageServerVersions(id string) {
	if !languageServerVersioned(id) {
		return
	}
	if known := a.lsp.versions[id]; known != nil && known.err == "" {
		return
	}
	if a.lsp.versions == nil {
		a.lsp.versions = make(map[string]*languageServerVersionList)
	}
	a.lsp.versions[id] = &languageServerVersionList{loading: true}
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		latest, versions, err := fetchLanguageServerVersions(ctx, id)
		a.update(func() {
			list := &languageServerVersionList{latest: latest, versions: versions}
			if err != nil {
				list.err = safeError(err)
			}
			a.lsp.versions[id] = list
		})
	}()
}

func listLanguageServerVersions(ctx context.Context, id string) (latest string, versions []string, err error) {
	var read func(any) error
	get := func(address, accept string) {
		data, fetchErr := fetchLanguageServerIndex(ctx, address, accept)
		err = fetchErr
		read = func(value any) error {
			if err := json.Unmarshal(data, value); err != nil {
				return fmt.Errorf("read language-server versions: %w", err)
			}
			return nil
		}
	}
	if packages := nodeLanguageServerPackages[id]; packages != nil {
		get("https://registry.npmjs.org/"+url.PathEscape(packages[0]), "application/vnd.npm.install-v1+json")
		if err != nil {
			return "", nil, err
		}
		var index struct {
			Tags     map[string]string `json:"dist-tags"`
			Versions map[string]struct {
				Deprecated any `json:"deprecated"`
			} `json:"versions"`
		}
		if err := read(&index); err != nil {
			return "", nil, err
		}
		for version, about := range index.Versions {
			if about.Deprecated != nil && about.Deprecated != "" && about.Deprecated != false {
				continue
			}
			// The language server is part of TypeScript from version 7.
			if id == "typescript" && compareLanguageServerVersions(version, "7") < 0 {
				continue
			}
			versions = append(versions, version)
		}
		latest = index.Tags["latest"]
		return finishLanguageServerVersions(latest, versions)
	}
	if repository := releaseLanguageServerRepositories[id]; repository != "" {
		get("https://api.github.com/repos/"+repository+"/releases?per_page=40", "application/vnd.github+json")
		if err != nil {
			return "", nil, err
		}
		var releases []struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		if err := read(&releases); err != nil {
			return "", nil, err
		}
		for _, release := range releases {
			if !release.Draft && !release.Prerelease && languageServerVersionPattern.MatchString(release.Tag) {
				versions = append(versions, release.Tag)
			}
		}
		if len(versions) == 0 {
			return "", nil, errors.New("no language-server versions were found")
		}
		return versions[0], versions, nil
	}
	switch id {
	case goLanguageServerID:
		data, err := fetchLanguageServerIndex(ctx, "https://proxy.golang.org/golang.org/x/tools/gopls/@v/list", "")
		if err != nil {
			return "", nil, err
		}
		for lines := bufio.NewScanner(bytes.NewReader(data)); lines.Scan(); {
			versions = append(versions, strings.TrimSpace(lines.Text()))
		}
	case "ty", "ruff":
		get("https://pypi.org/pypi/"+id+"/json", "")
		if err != nil {
			return "", nil, err
		}
		var index struct {
			Releases map[string][]struct {
				Yanked bool `json:"yanked"`
			} `json:"releases"`
		}
		if err := read(&index); err != nil {
			return "", nil, err
		}
		for version, files := range index.Releases {
			if len(files) > 0 && !files[0].Yanked {
				versions = append(versions, version)
			}
		}
	case "terraform":
		get("https://api.releases.hashicorp.com/v1/releases/terraform-ls?limit=20", "")
		if err != nil {
			return "", nil, err
		}
		var releases []struct {
			Version string `json:"version"`
		}
		if err := read(&releases); err != nil {
			return "", nil, err
		}
		for _, release := range releases {
			versions = append(versions, release.Version)
		}
	case "ruby":
		get("https://rubygems.org/api/v1/versions/ruby-lsp.json", "")
		if err != nil {
			return "", nil, err
		}
		var releases []struct {
			Number string `json:"number"`
		}
		if err := read(&releases); err != nil {
			return "", nil, err
		}
		for _, release := range releases {
			versions = append(versions, release.Number)
		}
	case "csharp":
		get("https://api.nuget.org/v3-flatcontainer/csharp-ls/index.json", "")
		if err != nil {
			return "", nil, err
		}
		var index struct {
			Versions []string `json:"versions"`
		}
		if err := read(&index); err != nil {
			return "", nil, err
		}
		versions = index.Versions
	}
	return finishLanguageServerVersions("", versions)
}

// finishLanguageServerVersions keeps the finished versions, newest first.
func finishLanguageServerVersions(latest string, versions []string) (string, []string, error) {
	versions = slices.DeleteFunc(versions, func(version string) bool { return !stableVersionPattern.MatchString(version) })
	slices.SortFunc(versions, func(x, y string) int { return compareLanguageServerVersions(y, x) })
	if versions = slices.Compact(versions); len(versions) == 0 {
		return "", nil, errors.New("no language-server versions were found")
	}
	if !slices.Contains(versions, latest) {
		latest = versions[0]
	}
	return latest, versions[:min(len(versions), maxLanguageServerVersions)], nil
}

func compareLanguageServerVersions(x, y string) int {
	left, right := strings.Split(strings.TrimPrefix(x, "v"), "."), strings.Split(strings.TrimPrefix(y, "v"), ".")
	for i := range max(len(left), len(right)) {
		var numbers [2]int
		for side, parts := range [][]string{left, right} {
			if i < len(parts) {
				numbers[side], _ = strconv.Atoi(parts[i])
			}
		}
		if order := cmp.Compare(numbers[0], numbers[1]); order != 0 {
			return order
		}
	}
	return 0
}

func fetchLanguageServerIndex(ctx context.Context, address, accept string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	request.Header.Set("User-Agent", "lazygitGo language-server installer")
	response, err := languageServerReleaseHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("find language-server versions: %s", response.Status)
	}
	return io.ReadAll(io.LimitReader(response.Body, 64<<20))
}

// chooseLanguageServerVersion keeps the version to download a server in; empty
// is the usual one.
func (a *app) chooseLanguageServerVersion(profile languageServerProfile, version string) {
	server, configured := a.settings.LanguageServers[profile.ID]
	if server.Version == version || version != "" && !languageServerVersionPattern.MatchString(version) {
		return
	}
	if !configured {
		// An entry alone would switch the server on.
		server.Disabled = !profile.EnabledByDefault
	}
	server.Version = version
	if a.settings.LanguageServers == nil {
		a.settings.LanguageServers = make(map[string]languageServerSettings)
	}
	a.settings.LanguageServers[profile.ID] = server
	a.saveSettings()
}

// installedLanguageServerVersion is the version of the copy lazygitGo
// downloaded to this computer, without what else the server says with it.
func (a *app) installedLanguageServerVersion(id string) string {
	if a.location.IsRemote() || !a.ownedManagedLanguageServer(id) {
		return ""
	}
	return shownVersionPattern.FindString(a.settings.LanguageServers[id].Managed.Version)
}

// languageServerVersionField chooses the version a server is downloaded in.
func (a *app) languageServerVersionField(profile languageServerProfile) {
	if profile.Custom || !languageServerVersioned(profile.ID) || !a.canInstallLanguageServer(profile.ID) {
		return
	}
	type state struct {
		list   *languageServerVersionList
		chosen string
	}
	ui.DynamicOn(live(func() state {
		return state{a.lsp.versions[profile.ID], a.settings.LanguageServers[profile.ID].Version}
	}), func(now state) {
		list := now.list
		if list == nil {
			list = &languageServerVersionList{}
		}
		usual := tr("Latest")
		if recommended := recommendedLanguageServerVersion(profile.ID); recommended != "" {
			usual = trf("Recommended (%s)", recommended)
		} else if list.latest != "" {
			usual = trf("Latest (%s)", list.latest)
		}
		names := append([]string{usual}, list.versions...)
		if now.chosen != "" && !slices.Contains(names, now.chosen) {
			names = append(names, now.chosen)
		}
		choice := bindFunc(func() string { return cmp.Or(now.chosen, usual) }, func(name string) {
			if name == usual {
				name = ""
			}
			a.chooseLanguageServerVersion(profile, name)
		})
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(tr("Version"))
			recordedButton(selectField(choice, names)).Label(trf("%s version", profile.Name)).Style(s.Width(220))
			iconTextButtonState("Install this version", "Install this version", downloadIcon, false, nil,
				func() { a.installLanguageServer(profile.ID) })
			if list.loading {
				ui.Spinner().Label(tr("Looking for versions…"))
			}
		})
		if installed := a.installedLanguageServerVersion(profile.ID); installed != "" {
			ui.Text(trf("Installed: %s", installed)).Style(muted, smallText(1))
		}
		if list.err != "" {
			ui.Text(trf("Could not list the versions: %s", list.err)).Style(s.TextColor(s.Palette.Warning), smallText(1))
		}
		if profile.ID == "vue" {
			ui.Text(tr("From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.")).
				Style(muted, smallText(1))
		}
	})
}
