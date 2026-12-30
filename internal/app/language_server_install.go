package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type languageServerInstallation struct {
	// Handshake, when set, is how long the server may take to answer the
	// protocol's first request, which then stands in for asking its version.
	Handshake      time.Duration
	Path           string
	Arguments      []string
	ProbeArguments []string
	// OwnedRoot is the staging directory returned by a real managed installer;
	// ManagedRoot is its final per-server destination. Both are empty for
	// configuration-only test installers.
	OwnedRoot     string
	ManagedRoot   string
	ProbeRequired bool
}

var performLanguageServerInstall = installLanguageServerTool

// Serialize managed publication and removal, including their probes.
var languageServerInstallMu sync.Mutex

var runLanguageServerInstallCommand = func(ctx context.Context, program string, arguments, environment []string) ([]byte, error) {
	command := exec.CommandContext(ctx, program, arguments...)
	repository.ConfigureBackgroundCommand(command)
	command.Env = languageServerCommandEnvironment(command.Environ(), program, environment)
	return command.CombinedOutput()
}

// managedLanguageServerInstallable reports that lazygitGo can download the
// server for this system. The others are never offered for download; one the
// user installed themself is still found, enabled and configured.
func managedLanguageServerInstallable(id, goos, goarch string) bool {
	switch id {
	case "swift", "dart": // part of their SDKs on every system
		return false
	case "java": // its launcher is Unix only
		return goos != "windows"
	case "clangd", "lua": // no Windows release but x64
		return goos != "windows" || goarch == "amd64"
	}
	return true
}

func languageServerInstallable(id string) bool {
	return managedLanguageServerInstallable(id, runtime.GOOS, runtime.GOARCH)
}

func (a *app) offerLanguageServerInstall(path string) {
	if a.settingsUI.open || a.location.IsRemote() && a.remoteLanguageHostReady() == nil {
		// The host is still being asked; the offer comes with its answer.
		return
	}
	recommended, _ := a.recommendedLanguageServerProfile(path)
	for _, profile := range languageServerProfiles {
		_, matches := languageServerProfileForPath(profile, path)
		if !matches || a.lsp.installPrompted[a.languageServerPromptKey(profile.ID)] || a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
			continue
		}
		server, configured := a.settings.LanguageServers[profile.ID]
		if server.Disabled || (!configured && profile.ID != recommended.ID) {
			continue
		}
		fileType := filepath.Ext(path)
		if _, named := profile.Filenames[strings.ToLower(filepath.Base(path))]; named {
			fileType = filepath.Base(path)
		}
		toast := appToast{
			kind: "info", title: trf("Install %s?", profile.Name),
			description: trf("Download and configure code intelligence for %s files.", fileType),
			action:      tr("Download"), onAction: func() { a.installLanguageServer(profile.ID) },
			timeout: 12 * time.Second, keepTimeout: true,
		}
		if a.location.IsRemote() {
			toast.description = trf("Download it to the remote host, for code intelligence in %s files.", fileType)
		}
		available, installable := a.languageServerExecutableAvailable(profile), a.canInstallLanguageServer(profile.ID)
		if !available && !installable {
			continue
		}
		if available {
			if languageServerProfileEnabled(a.settings.LanguageServers, profile) {
				continue
			}
			toast.title = trf("Enable %s?", profile.Name)
			toast.description = tr("Use the installed language server for code intelligence.")
			toast.action = tr("Enable")
			if installable {
				toast.moreActions = []appToastAction{{label: tr("Download"), onAction: toast.onAction}}
			}
			toast.onAction = func() {
				if a.settings.LanguageServers[profile.ID].Disabled || a.settingsUI.open {
					return
				}
				a.enableInstalledLanguageServer(profile)
			}
		}
		if a.lsp.installPrompted == nil {
			a.lsp.installPrompted = make(map[string]bool)
		}
		a.lsp.installPrompted[a.languageServerPromptKey(profile.ID)] = true
		a.pendingToasts = append(a.pendingToasts, toast)
	}
}

// languageServerPromptKey tells an offer for this computer from one for a
// remote host, which has its own servers.
func (a *app) languageServerPromptKey(id string) string {
	if a.location.IsRemote() {
		return id + "\x00" + a.location.ProfileID
	}
	return id
}

func (a *app) installLanguageServer(id string) {
	profile, ok := languageServerProfileByID(id)
	if !ok || profile.Custom || a.lsp.installing[id] || a.lsp.uninstalling[id] {
		return
	}
	profile.Version = a.settings.LanguageServers[id].Version
	if a.location.IsRemote() {
		a.installRemoteLanguageServer(profile)
		return
	}
	dataDir := a.dataDir()
	if dataDir == "" {
		a.notifyTranslated("error", trf("Could not install %s", profile.Name), "lazygitGo's user data directory is unavailable.")
		return
	}
	if a.lsp.installing == nil {
		a.lsp.installing = make(map[string]bool)
	}
	a.lsp.installing[id] = true
	connection := a.stopLanguageServerForLifecycle(id)
	a.notifyTranslated("info", trf("Installing %s", profile.Name), "Downloading to lazygitGo's managed tools directory…")
	go func() {
		defer a.recoverBackground()
		waitForLanguageServerClose(connection)
		var installation languageServerInstallation
		var version string
		var err error
		func() {
			languageServerInstallMu.Lock()
			defer languageServerInstallMu.Unlock()
			installation, err = performLanguageServerInstall(profile, dataDir)
			if err == nil {
				installation, version, err = prepareLanguageServerInstallation(profile, dataDir, installation)
			}
		}()
		a.update(func() {
			delete(a.lsp.installing, id)
			if err != nil {
				// The previous executable settings were never changed. Resume them
				// so a failed replacement does not disable working user software.
				a.syncGoLanguageServer()
				a.notify("error", trf("Could not install %s", profile.Name), safeError(err))
				return
			}
			if a.settings.LanguageServers == nil {
				a.settings.LanguageServers = make(map[string]languageServerSettings)
			}
			server := a.settings.LanguageServers[id]
			server.Disabled = false
			server.Path = installation.Path
			server.Arguments = append([]string(nil), installation.Arguments...)
			server.ProbeArguments = append([]string(nil), installation.ProbeArguments...)
			server.Managed = nil
			if installation.ManagedRoot != "" {
				server.Managed = &managedLanguageServerSettings{Root: installation.ManagedRoot, Version: version}
			}
			a.settings.LanguageServers[id] = server
			delete(a.lsp.stopped, id)
			a.saveSettings()
			a.loadGoLanguageServerDraft()
			a.notifyTranslated("success", trf("%s installed", profile.Name), "Code intelligence is now enabled for matching files.")
			a.syncGoLanguageServer()
		})
	}()
}

func installLanguageServerTool(profile languageServerProfile, dataDir string) (installation languageServerInstallation, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	ownedRoot, managedRoot, err := newManagedLanguageServerStaging(dataDir, profile.ID)
	if err != nil {
		return languageServerInstallation{}, err
	}
	defer func() {
		if err != nil {
			cleanupManagedLanguageServerStaging(profile.ID, ownedRoot)
			installation = languageServerInstallation{}
			return
		}
		installation.OwnedRoot = ownedRoot
		installation.ManagedRoot = managedRoot
		installation.ProbeRequired = true
	}()
	toolsDir := ownedRoot
	switch profile.ID {
	case goLanguageServerID:
		goTool, err := languageServerLookPath("go")
		if err != nil {
			return languageServerInstallation{}, errors.New("Go is required to download gopls")
		}
		binDir := filepath.Join(toolsDir, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			return languageServerInstallation{}, err
		}
		if err := runLanguageServerInstaller(ctx, goTool, []string{"install", versionedLanguageServerPackage("golang.org/x/tools/gopls", "@", profile.Version, "@latest")}, []string{"GOBIN=" + binDir}); err != nil {
			return languageServerInstallation{}, err
		}
		return languageServerInstallation{Path: filepath.Join(binDir, executableName("gopls")), ProbeArguments: append([]string(nil), profile.VersionArguments...)}, nil
	case "typescript":
		return installNodeLanguageServer(ctx, toolsDir, profile, "typescript")
	case "html", "css", "json", "eslint":
		return installNodeLanguageServer(ctx, toolsDir, profile, "@t1ckbase/vscode-langservers-extracted")
	case "tailwind":
		return installNodeLanguageServer(ctx, toolsDir, profile, "@tailwindcss/language-server")
	case "oxlint":
		return installNodeLanguageServer(ctx, toolsDir, profile, "oxlint")
	case "basedpyright":
		return installNodeLanguageServer(ctx, toolsDir, profile, "basedpyright")
	case "yaml":
		return installNodeLanguageServer(ctx, toolsDir, profile, "yaml-language-server")
	case "vue":
		return installNodeLanguageServer(ctx, toolsDir, profile, vueLanguageServerPackage, "typescript")
	case "svelte":
		return installNodeLanguageServer(ctx, toolsDir, profile, "svelte-language-server")
	case "astro":
		return installNodeLanguageServer(ctx, toolsDir, profile, "@astrojs/language-server", "typescript")
	case "bash":
		return installNodeLanguageServer(ctx, toolsDir, profile, "bash-language-server")
	case "docker":
		return installNodeLanguageServer(ctx, toolsDir, profile, "dockerfile-language-server-nodejs")
	case "ty", "ruff":
		return installPythonLanguageServer(ctx, toolsDir, profile, profile.ID)
	case "marksman":
		return installMarksmanFor(ctx, toolsDir, currentLanguageServerPlatform(), profile.Version)
	case "rust", "clangd", "lua", "zls", "tombi", "neocmake", "terraform":
		return installCatalogLanguageServerRelease(ctx, toolsDir, profile)
	case "intelephense":
		return installNodeLanguageServer(ctx, toolsDir, profile, "intelephense")
	case "prisma":
		return installNodeLanguageServer(ctx, toolsDir, profile, "@prisma/language-server")
	case "ruby":
		return installRubyLanguageServer(ctx, toolsDir, profile)
	case "csharp":
		return installCSharpLanguageServer(ctx, toolsDir, profile)
	case "java":
		return installJavaLanguageServer(ctx, toolsDir, profile)
	case "kotlin":
		return installKotlinLanguageServer(ctx, toolsDir, profile)
	case "swift":
		return installSwiftLanguageServer(profile)
	case "dart":
		return installDartLanguageServer(profile)
	default:
		return languageServerInstallation{}, fmt.Errorf("no managed installer for %s", profile.Name)
	}
}

func installPythonLanguageServer(ctx context.Context, toolsDir string, profile languageServerProfile, packageName string) (languageServerInstallation, error) {
	python, err := findFirstExecutable("python3", "python")
	if err != nil {
		return languageServerInstallation{}, errors.New("Python is required to download " + profile.Name)
	}
	venv := filepath.Join(toolsDir, "python")
	venvPython := filepath.Join(venv, "bin", "python")
	venvProgram := filepath.Join(venv, "bin", profile.Program)
	if runtime.GOOS == "windows" {
		venvPython = filepath.Join(venv, "Scripts", "python.exe")
		venvProgram = filepath.Join(venv, "Scripts", profile.Program+".exe")
	}
	if _, err := os.Stat(venvPython); err != nil {
		if err := runLanguageServerInstaller(ctx, python, []string{"-m", "venv", venv}, nil); err != nil {
			return languageServerInstallation{}, err
		}
	}
	if err := runLanguageServerInstaller(ctx, venvPython, []string{"-m", "pip", "install", "--upgrade", versionedLanguageServerPackage(packageName, "==", profile.Version, "")}, nil); err != nil {
		return languageServerInstallation{}, err
	}
	if _, err := os.Stat(venvProgram); err != nil {
		return languageServerInstallation{}, fmt.Errorf("find installed %s executable: %w", packageName, err)
	}
	// ty and Ruff are native programs that pip only places in the environment.
	// They carry no Python entry point, and no staging path, so run them as
	// they are.
	if !pythonScriptHasShebang(venvProgram) {
		return languageServerInstallation{
			Path: venvProgram, Arguments: append([]string(nil), profile.Arguments...),
			ProbeArguments: append([]string(nil), profile.VersionArguments...),
		}, nil
	}
	// pip's console scripts embed the staging interpreter in their shebang.
	// Resolve the same entry point through the interpreter instead, so staging
	// can be renamed without leaving a launcher that names the deleted path.
	launcher := filepath.Join(toolsDir, "launch.py")
	source := fmt.Sprintf(`import importlib.metadata
import sys

entry = next(
    point for point in importlib.metadata.distribution(%s).entry_points
    if point.group == "console_scripts" and point.name == %s
)
sys.argv[0] = entry.name
raise SystemExit(entry.load()())
`, strconv.Quote(packageName), strconv.Quote(profile.Program))
	if err := os.WriteFile(launcher, []byte(source), 0o644); err != nil {
		return languageServerInstallation{}, err
	}
	return languageServerInstallation{
		Path: venvPython, Arguments: append([]string{launcher}, profile.Arguments...),
		ProbeArguments: append([]string{launcher}, profile.VersionArguments...),
	}, nil
}

// pythonScriptHasShebang reports that the file is a script ("#!"), which names
// the interpreter that pip used, rather than a native executable.
func pythonScriptHasShebang(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return true
	}
	defer file.Close()
	head := make([]byte, 2)
	n, _ := io.ReadFull(file, head)
	return n == 2 && head[0] == '#' && head[1] == '!'
}

func findFirstExecutable(names ...string) (string, error) {
	for _, name := range names {
		if path, err := languageServerLookPath(name); err == nil {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

// marksmanAssetName is the release file for a system. The Windows one is named
// by its extension alone, and is x64 only.
func marksmanAssetName(goos, goarch string) string {
	switch {
	case goos == "windows":
		return "marksman.exe"
	case goos == "darwin":
		return "marksman-macos"
	case goarch == "arm64":
		return "marksman-linux-arm64"
	}
	return "marksman-linux-x64"
}

func installMarksmanFor(ctx context.Context, toolsDir string, platform languageServerPlatform, version string) (languageServerInstallation, error) {
	release, err := languageServerReleaseOf(ctx, releaseLanguageServerRepositories["marksman"], version)
	if err != nil {
		return languageServerInstallation{}, err
	}
	want := marksmanAssetName(platform.goos, platform.goarch)
	assetURL := ""
	for _, asset := range release.Assets {
		if asset.Name == want {
			assetURL = asset.URL
			break
		}
	}
	if assetURL == "" {
		return languageServerInstallation{}, fmt.Errorf("the Marksman release has no %s binary", want)
	}
	binDir := filepath.Join(toolsDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return languageServerInstallation{}, err
	}
	target := filepath.Join(binDir, platform.executable("marksman"))
	if err := downloadLanguageServerBinary(ctx, assetURL, target); err != nil {
		return languageServerInstallation{}, err
	}
	return languageServerInstallation{Path: target, ProbeArguments: []string{"--version"}}, nil
}

func downloadLanguageServerBinary(ctx context.Context, url, target string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "lazygitGo language-server installer")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download language server: %s", response.Status)
	}
	if response.ContentLength > 100<<20 {
		return errors.New("language-server download is larger than 100 MB")
	}
	temporary := target + ".download"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, io.LimitReader(response.Body, 100<<20+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(temporary)
		return errors.Join(copyErr, closeErr)
	}
	info, err := os.Stat(temporary)
	if err != nil || info.Size() > 100<<20 {
		_ = os.Remove(temporary)
		return errors.New("language-server download is larger than 100 MB")
	}
	if err := os.Chmod(temporary, 0o755); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, target); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

// The Vue server is the last that reads scripts and templates by itself. From
// version 3 it leaves the scripts, and the types in the templates, to a
// TypeScript server with its plugin, which the native one of TypeScript 7 does
// not take.
const (
	vueLanguageServerPackage = "@vue/language-server"
	vueLanguageServerVersion = "2.2.12"
)

func installNodeLanguageServer(ctx context.Context, toolsDir string, profile languageServerProfile, packages ...string) (languageServerInstallation, error) {
	npm, err := languageServerLookPath("npm")
	if err != nil {
		return languageServerInstallation{}, errors.New("Node.js and npm are required to download this language server")
	}
	node, err := languageServerLookPath("node")
	if err != nil {
		return languageServerInstallation{}, errors.New("Node.js is required to run this language server")
	}
	minimumNode := 0
	for _, packageName := range packages {
		switch packageName {
		case "@prisma/language-server":
			minimumNode = max(minimumNode, 20)
		case "@t1ckbase/vscode-langservers-extracted":
			minimumNode = max(minimumNode, 22)
		}
	}
	if minimumNode > 0 {
		output, err := runLanguageServerVersionArguments(node, nil, []string{"--version"})
		version := strings.TrimSpace(output)
		majorText := strings.SplitN(strings.TrimPrefix(version, "v"), ".", 2)[0]
		major, parseErr := strconv.Atoi(majorText)
		if err != nil || parseErr != nil {
			return languageServerInstallation{}, errors.New("could not verify the Node.js version required by this language server")
		}
		if major < minimumNode {
			return languageServerInstallation{}, fmt.Errorf("Node.js %d or newer is required; found %s", minimumNode, strings.TrimSpace(output))
		}
	}
	prefix := filepath.Join(toolsDir, "node")
	arguments := []string{"install", "--no-audit", "--no-fund", "--prefix", prefix}
	arguments = append(arguments, nodeLanguageServerPackageSpecs(profile, packages)...)
	if err := runLanguageServerInstaller(ctx, npm, arguments, nil); err != nil {
		return languageServerInstallation{}, err
	}
	binPath, err := nodePackageExecutable(prefix, packages[0], profile.Program)
	if err != nil {
		return languageServerInstallation{}, err
	}
	probeArguments := append([]string{binPath}, profile.VersionArguments...)
	if profile.ProtocolProbe {
		// These servers require a transport even when given --version. Read
		// their package version and check the entry point instead. Keep both
		// paths as separate arguments so publication can relocate them.
		manifestPath := filepath.Join(prefix, "node_modules", filepath.FromSlash(packages[0]), "package.json")
		const script = "const fs=require('fs');const [bin,manifest]=process.argv.slice(1);" +
			"if(!fs.statSync(bin).isFile())throw new Error('missing language-server entry point');" +
			"process.stdout.write(require(manifest).version);"
		probeArguments = []string{"-e", script, binPath, manifestPath}
	}
	return languageServerInstallation{
		Path: node, Arguments: append([]string{binPath}, profile.Arguments...),
		ProbeArguments: probeArguments,
	}, nil
}

func nodePackageExecutable(prefix, packageName, preferred string) (string, error) {
	packageDir := filepath.Join(prefix, "node_modules", filepath.FromSlash(packageName))
	data, err := os.ReadFile(filepath.Join(packageDir, "package.json"))
	if err != nil {
		return "", fmt.Errorf("read installed %s package: %w", packageName, err)
	}
	var manifest struct {
		Bin json.RawMessage `json:"bin"`
	}
	if json.Unmarshal(data, &manifest) != nil {
		return "", fmt.Errorf("read installed %s package metadata", packageName)
	}
	var relative string
	if json.Unmarshal(manifest.Bin, &relative) != nil {
		var binaries map[string]string
		if json.Unmarshal(manifest.Bin, &binaries) != nil {
			return "", fmt.Errorf("installed %s package has no executable", packageName)
		}
		relative = binaries[preferred]
		if relative == "" && len(binaries) == 1 {
			for _, candidate := range binaries {
				relative = candidate
			}
		}
	}
	if strings.TrimSpace(relative) == "" {
		return "", fmt.Errorf("installed %s package has no %s executable", packageName, preferred)
	}
	path := filepath.Clean(filepath.Join(packageDir, filepath.FromSlash(relative)))
	inside, err := filepath.Rel(packageDir, path)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("installed %s package has an invalid executable path", packageName)
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("find installed %s executable: %w", packageName, err)
	}
	return path, nil
}

func runLanguageServerInstaller(ctx context.Context, program string, arguments, environment []string) error {
	output, err := runLanguageServerInstallCommand(ctx, program, arguments, environment)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("language-server download timed out after 5 minutes")
	}
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 600 {
			detail = detail[len(detail)-600:]
		}
		if detail != "" {
			return fmt.Errorf("%s: %w", detail, err)
		}
		return err
	}
	return nil
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (a *app) enableInstalledLanguageServer(profile languageServerProfile) {
	a.loadGoLanguageServerDraft()
	a.toggleLanguageServerProfile(profile, true)
	a.syncGoLanguageServer()
}
