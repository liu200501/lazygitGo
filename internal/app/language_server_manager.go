package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type managedLanguageServer struct {
	profile        languageServerProfile
	connection     languageServerConnection
	starting       bool
	analyzing      bool
	missing        bool
	sequence       uint64
	error          string
	requestError   bool
	statusBusy     bool
	statusError    bool
	progress       map[string]string
	statusDetail   string
	restartPending bool
	restartUsed    bool
	documents      map[string]uint64
	workspaceKey   string
	// workspaceInputs is what workspaceKey was worked out from.
	workspaceInputs string
}

func (a *app) syncAdditionalLanguageServers() {
	if a.location.IsRemote() {
		a.stopAdditionalLanguageServers()
		return
	}
	if a.settingsUI.open || a.snapshot.Root == "" {
		a.stopAdditionalLanguageServers()
		return
	}
	if a.lsp.additional == nil {
		a.lsp.additional = make(map[string]*managedLanguageServer)
	}
	wanted := make(map[string]map[string]*codeDocument)
	for path, document := range a.code.documents {
		if document == nil {
			continue
		}
		// A replacement preview belongs to the workspace while its contents
		// load. Stopping its server during that gap would restart TypeScript
		// and discard the project every time the user opens another file.
		for _, profile := range configuredLanguageServerProfiles(a.settings.LanguageServers, path) {
			if profile.ID == goLanguageServerID {
				continue
			}
			if wanted[profile.ID] == nil {
				wanted[profile.ID] = make(map[string]*codeDocument)
			}
			wanted[profile.ID][path] = document
		}
	}
	for id, server := range a.lsp.additional {
		if len(wanted[id]) == 0 {
			a.stopManagedLanguageServer(server)
			delete(a.lsp.additional, id)
			delete(a.lsp.stopped, id)
		}
	}
	for id, documents := range wanted {
		if a.lsp.installing[id] || a.lsp.uninstalling[id] {
			continue
		}
		server := a.lsp.additional[id]
		if server == nil {
			profile, _ := a.customLanguageServerProfileByID(id)
			server = &managedLanguageServer{profile: profile}
			a.lsp.additional[id] = server
		}
		if id == "rust" {
			var inputs []string
			for path := range documents {
				inputs = append(inputs, path)
			}
			for _, path := range a.code.files {
				if filepath.Base(path) == "Cargo.toml" || filepath.Base(path) == "rust-project.json" {
					inputs = append(inputs, path)
				}
			}
			sort.Strings(inputs)
			key := strings.Join(inputs, "\x00")
			if key != server.workspaceKey {
				if server.workspaceKey != "" {
					a.stopManagedLanguageServer(server)
				}
				server.workspaceKey = key
			}
		}
		if id == oxlintLanguageServerID {
			a.followOxlintProject(server, documents)
		}
		if a.lsp.stopped[id] {
			continue
		}
		if server.connection == nil {
			// A managed install or PATH change can make an executable available
			// after this state was recorded. Clear it only after availability is
			// validated again, then use the normal guarded startup path.
			if server.missing && (server.profile.Custom || a.languageServerExecutableAvailable(server.profile)) {
				server.missing = false
			}
			if !server.starting && !server.missing && (server.error == "" || server.restartPending) {
				a.startManagedLanguageServer(server)
			}
			continue
		}
		ready := false
		for _, document := range documents {
			if document != nil && document.loaded && document.state != nil && document.state.Buffer != nil {
				ready = true
				break
			}
		}
		if !ready && len(server.documents) > 0 {
			// The replacement is still loading. Keep the old document open
			// until its successor can be opened in the same synchronization.
			continue
		}
		// Open the replacement before closing the old preview. TypeScript
		// disposes an inferred project when its last open document closes;
		// keeping one open throughout the switch retains the analyzed project.
		for path, document := range documents {
			a.syncManagedLanguageServerDocument(server, path, document)
		}
		for path := range server.documents {
			if documents[path] == nil {
				server.connection.DidClose(languageServerFileURI(a.workingFilePath(path)))
				delete(server.documents, path)
			}
		}
	}
}

func (a *app) startManagedLanguageServer(server *managedLanguageServer) {
	if !server.profile.Custom && !a.languageServerExecutableAvailable(server.profile) {
		server.starting = false
		server.analyzing = false
		server.missing = true
		server.error = ""
		return
	}
	server.missing = false
	_, arguments := languageServerProgram(a.settings.LanguageServers, server.profile)
	programs := a.languageServerCandidates(server.profile)
	program := programs[0]
	id, dataDir := server.profile.ID, a.dataDir()
	workspaceFiles := append([]string(nil), a.code.files...)
	var openFiles []string
	for path := range a.code.documents {
		if _, matches := languageServerProfileForPath(server.profile, path); matches {
			openFiles = append(openFiles, path)
		}
	}
	server.sequence++
	sequence := server.sequence
	server.starting = true
	server.restartPending = false
	server.error = ""
	repositoryRoot := a.snapshot.Root
	root := repositoryRoot
	if id == oxlintLanguageServerID && server.workspaceKey != "" {
		root = server.workspaceKey
	}
	launch := languageServerLaunch{
		Program: program, Arguments: arguments, Root: root, Env: a.languageServerEnvironmentFor(server.profile),
		Notify: func(method string, params json.RawMessage) {
			a.handleManagedLanguageServerNotification(server, sequence, method, params)
		},
	}
	go func() {
		defer a.recoverBackground()
		launch.InitializationOptions = languageServerInitializationOptions(id, dataDir, launch.Root)
		launch.Settings = languageServerConfiguration(id)
		if id == "rust" {
			launch.InitializationOptions = rustLanguageServerInitializationOptions(launch.Root, workspaceFiles, openFiles)
		}
		connection, err := connectLanguageServerCandidates(launch, programs)
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence || a.snapshot.Root != repositoryRoot {
				if connection != nil {
					go closeLanguageServerConnection(connection)
				}
				return false
			}
			before := a.codeLanguageServerStatuses()
			server.starting = false
			if err != nil {
				server.error = safeError(err)
				return a.codeLanguageServerPresentationChanged(before)
			}
			server.connection = connection
			server.documents = make(map[string]uint64)
			a.invalidateLanguageServerInlays(server.profile)
			a.watchManagedLanguageServer(server, connection, sequence)
			return a.codeLanguageServerPresentationChanged(before)
		})
	}()
}

// languageServerStat is a test seam for proving that remote synchronization
// returns before Rust manifest discovery touches the local filesystem.
var languageServerStat = os.Stat

// A repository can contain independent Cargo workspaces even when it has a
// root manifest. Link the nearest project for each open document.
func rustLanguageServerInitializationOptions(root string, files, openFiles []string) map[string]any {
	projects := make(map[string]bool)
	rootProject := rustProjectIn(root)
	if rootProject == "" {
		for _, file := range files {
			if !validCodeRelativePath(file) || (filepath.Base(file) != "Cargo.toml" && filepath.Base(file) != "rust-project.json") {
				continue
			}
			full := filepath.Join(root, filepath.FromSlash(file))
			if info, err := languageServerStat(full); err == nil && info.Mode().IsRegular() {
				projects[full] = true
			}
		}
	}
	for _, file := range openFiles {
		if !validCodeRelativePath(file) {
			continue
		}
		project := rootProject
		for directory := filepath.Dir(filepath.FromSlash(file)); directory != "."; directory = filepath.Dir(directory) {
			if nested := rustProjectIn(filepath.Join(root, directory)); nested != "" {
				project = nested
				break
			}
		}
		if project == "" {
			project = filepath.Join(root, filepath.FromSlash(file))
		}
		projects[project] = true
	}
	if len(projects) == 0 && rootProject != "" {
		projects[rootProject] = true
	}
	if rootProject != "" && len(projects) > 1 {
		projects = resolveRustCargoWorkspaces(projects)
	}
	onlyStandalone := true
	linked := make([]string, 0, len(projects))
	for project := range projects {
		onlyStandalone = onlyStandalone && filepath.Ext(project) == ".rs"
		linked = append(linked, project)
	}
	sort.Strings(linked)
	options := map[string]any{
		"linkedProjects": linked,
		"inlayHints": map[string]any{
			"closingBraceHints":      map[string]any{"minLines": 3},
			"closureReturnTypeHints": map[string]any{"enable": "always"},
			"lifetimeElisionHints":   map[string]any{"enable": "always"},
		},
	}
	// Cargo's single-file check requires nightly; keep ordinary loose files
	// usable on stable Rust while retaining semantic editor features.
	if onlyStandalone {
		options["checkOnSave"] = false
	}
	return options
}

func rustProjectIn(directory string) string {
	for _, name := range []string{"Cargo.toml", "rust-project.json"} {
		path := filepath.Join(directory, name)
		if info, err := languageServerStat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// Cargo resolves workspace members to the same manifest and keeps independent
// nested workspaces separate. locate-project reads manifests without building
// the project or writing Cargo.lock.
func resolveRustCargoWorkspaces(projects map[string]bool) map[string]bool {
	cargo, err := languageServerLookPath("cargo")
	if err != nil {
		return projects
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	results := make(chan string, len(projects))
	resolved := make(map[string]bool, len(projects))
	pending := 0
	for project := range projects {
		if filepath.Base(project) != "Cargo.toml" {
			resolved[project] = true
			continue
		}
		pending++
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					reportBackgroundPanic(recovered)
					select {
					case results <- project:
					default:
					}
				}
			}()
			workspace := project
			command := exec.CommandContext(ctx, cargo, "locate-project", "--workspace", "--manifest-path", project, "--message-format", "plain")
			command.Dir = filepath.Dir(project)
			command.Env = languageServerCommandEnvironment(command.Environ(), cargo, nil)
			repository.ConfigureBackgroundCommand(command)
			if output, err := command.Output(); err == nil {
				if path := strings.TrimSpace(string(output)); filepath.IsAbs(path) {
					workspace = filepath.Clean(path)
				}
			}
			results <- workspace
		}()
	}
	for range pending {
		resolved[<-results] = true
	}
	return resolved
}

func languageServerInitializationOptions(id, dataDir, workspaceRoot string) map[string]any {
	switch id {
	case "go":
		// gopls takes its settings here as well as from workspace/configuration.
		return map[string]any{"hints": goInlayHints()}
	case "ruby":
		return map[string]any{"featuresConfiguration": map[string]any{
			"inlayHint": map[string]any{"enableAll": true},
		}}
	case "neocmake":
		return map[string]any{"lint": map[string]any{"enable": true}}
	case "astro":
		// Astro's Volar backend requires the TypeScript JavaScript SDK. Use
		// the project's SDK when present, with the managed dependency as a fallback.
		var roots []string
		if workspaceRoot != "" {
			roots = append(roots, workspaceRoot)
		}
		if dataDir != "" {
			roots = append(roots, filepath.Join(managedLanguageServerRoot(dataDir, id), "node"),
				filepath.Join(dataDir, "tools", "node"))
		}
		for _, root := range roots {
			sdk := filepath.Join(root, "node_modules", "typescript", "lib")
			if regularLanguageServerFile(filepath.Join(sdk, "typescript.js")) ||
				regularLanguageServerFile(filepath.Join(sdk, "tsserverlibrary.js")) {
				return map[string]any{"typescript": map[string]any{"tsdk": sdk}}
			}
		}
	}
	return nil
}

func (a *app) watchManagedLanguageServer(server *managedLanguageServer, connection languageServerConnection, sequence uint64) {
	go func() {
		defer a.recoverBackground()
		err, ok := <-connection.Done()
		if !ok {
			err = nil
		}
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence || server.connection != connection {
				return false
			}
			before := a.codeLanguageServerStatuses()
			server.connection = nil
			server.documents = nil
			server.analyzing = false
			server.statusBusy = false
			server.statusError = false
			server.progress = nil
			server.statusDetail = ""
			if err != nil {
				server.error = safeError(err)
			} else {
				server.error = "language server stopped unexpectedly"
			}
			if !server.restartUsed {
				server.restartUsed = true
				server.restartPending = true
			}
			return a.codeLanguageServerPresentationChanged(before)
		})
	}()
}

func (a *app) stopManagedLanguageServer(server *managedLanguageServer) {
	stopManagedLanguageServerConnection(server)
}

func (a *app) stopAdditionalLanguageServers() {
	a.lsp.stopAdditional()
}

func (a *app) syncManagedLanguageServerDocument(server *managedLanguageServer, path string, document *codeDocument) {
	if server == nil || server.connection == nil || document == nil || !document.loaded || document.state == nil || document.state.Buffer == nil {
		return
	}
	language, matches := languageServerProfileForPath(server.profile, path)
	if !matches {
		return
	}
	version := document.state.Buffer.Version()
	previous, opened := server.documents[path]
	uri := languageServerFileURI(a.workingFilePath(path))
	changed := false
	if !opened {
		server.connection.DidOpen(uri, language, document.state.Buffer.String(), version)
		server.documents[path] = version
		changed = true
	} else if previous != version {
		server.connection.DidChange(uri, document.state.Buffer.String(), version)
		server.documents[path] = version
		changed = true
	}
	if changed && server.profile.PullDiagnostics {
		a.requestManagedLanguageServerDiagnostics(server, path, document)
	}
}

type languageServerDiagnosticParams struct {
	TextDocument languageServerTextDocument `json:"textDocument"`
}

func (a *app) requestManagedLanguageServerDiagnostics(server *managedLanguageServer, path string, document *codeDocument) {
	connection := server.connection
	sequence := server.sequence
	version := document.state.Buffer.Version()
	uri := languageServerFileURI(a.workingFilePath(path))
	connection.Request("textDocument/diagnostic", languageServerDiagnosticParams{TextDocument: languageServerTextDocument{URI: uri}}, func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		var report struct {
			Kind  string          `json:"kind"`
			Items json.RawMessage `json:"items"`
		}
		if json.Unmarshal(raw, &report) != nil || report.Kind != "full" {
			return
		}
		params, marshalErr := json.Marshal(struct {
			URI         string          `json:"uri"`
			Version     uint64          `json:"version"`
			Diagnostics json.RawMessage `json:"diagnostics"`
		}{URI: uri, Version: version, Diagnostics: report.Items})
		if marshalErr != nil {
			return
		}
		a.handleLanguageServerDiagnostics(server.profile.ID, params, func() bool {
			return a.lsp.additional[server.profile.ID] == server && server.sequence == sequence &&
				server.connection == connection && a.code.documents[path] == document &&
				document.state != nil && document.state.Buffer != nil && document.state.Buffer.Version() == version &&
				server.documents[path] == version
		})
	})
}

func (a *app) additionalLanguageServersForDocument(document *codeDocument) []*managedLanguageServer {
	servers := make([]*managedLanguageServer, 0, 2)
	if document == nil {
		return servers
	}
	for _, profile := range configuredLanguageServerProfiles(a.settings.LanguageServers, document.path) {
		if profile.ID == goLanguageServerID {
			continue
		}
		server := a.lsp.additional[profile.ID]
		if server != nil && server.connection != nil {
			servers = append(servers, server)
		}
	}
	return servers
}

func (a *app) additionalLanguageRequest(document *codeDocument, requestSequence *uint64, offset int, method string,
	result func(json.RawMessage, string) bool) {
	servers := a.additionalLanguageServersForDocument(document)
	// A server that did not say it answers this request (a linter, for hover)
	// is not asked: it would only reply "method not found".
	asked := servers[:0:0]
	for _, server := range servers {
		if support, ok := server.connection.(languageServerDocumentFeatureSupport); ok && !support.SupportsLanguageFeature(method) {
			continue
		}
		asked = append(asked, server)
	}
	servers = asked
	if len(servers) == 0 || document == nil || document.state == nil || document.state.Buffer == nil ||
		a.code.documents[document.path] != document {
		return
	}
	text := document.state.Buffer.String()
	version := document.state.Buffer.Version()
	*requestSequence++
	sequence := *requestSequence
	params := languageServerTextPosition{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(text, offset),
	}
	delivered := false
	for _, server := range servers {
		a.syncManagedLanguageServerDocument(server, document.path, document)
		connection := server.connection
		connection.Request(method, params, func(raw json.RawMessage, err error) {
			a.updateChanged(func() bool {
				if delivered || server.connection != connection || a.code.documents[document.path] != document ||
					document.state == nil || document.state.Buffer == nil || *requestSequence != sequence ||
					document.state.Buffer.Version() != version {
					return false
				}
				if err != nil {
					if isLanguageServerContentModified(err) || isLanguageServerRequestTimeout(err) || isLanguageServerMethodNotFound(err) {
						return false
					}
					if server.error == "" {
						server.error = safeError(err)
						server.requestError = true
						a.notify("error", trf("%s request failed", server.profile.Name), server.error)
						return true
					}
					return false
				}
				changed := false
				if server.requestError {
					server.error = ""
					server.requestError = false
					changed = true
				}
				delivered = result(raw, text)
				return changed || delivered
			})
		})
	}
}

func (a *app) requestAdditionalLanguageHover(document *codeDocument, request editor.HoverRequest) {
	a.additionalLanguageRequest(document, &document.hoverSeq, request.Offset, "textDocument/hover", func(raw json.RawMessage, text string) bool {
		if a.workspaceTab != sectionCode || !a.codeInColumn(document) {
			return false
		}
		content, hoverRange, ok := parseLanguageServerHover(raw)
		if !ok || strings.TrimSpace(content) == "" {
			return false
		}
		start, end := languageServerWordRange(text, request.Offset)
		if hoverRange != nil {
			start = languageServerOffsetAt(text, hoverRange.Start)
			end = languageServerOffsetAt(text, hoverRange.End)
		}
		showLanguageServerHover(document, start, end, content, a.syntaxTheme())
		return true
	})
}

func (a *app) requestAdditionalLanguageDefinition(document *codeDocument, offset int) {
	source := a.currentCodeNavigationLocation()
	a.additionalLanguageRequest(document, &document.definitionSeq, offset, "textDocument/definition", func(raw json.RawMessage, _ string) bool {
		location, ok := firstLanguageServerLocation(raw)
		if !ok {
			return false
		}
		return a.openLanguageServerDefinition(source, location)
	})
}

func (a *app) requestAdditionalLanguageCompletions(document *codeDocument, request editor.CompletionRequest) {
	a.additionalLanguageRequest(document, &document.completionSeq, request.Offset, "textDocument/completion", func(raw json.RawMessage, _ string) bool {
		if a.workspaceTab != sectionCode || !a.codeInColumn(document) {
			return false
		}
		items := parseLanguageServerCompletions(raw)
		if len(items) == 0 {
			return false
		}
		document.state.ShowCompletions(max(0, request.Offset-len(request.Prefix)), items)
		return true
	})
}

func (a *app) handleManagedLanguageServerNotification(server *managedLanguageServer, sequence uint64, method string, raw json.RawMessage) {
	if method == languageServerInlayHintRefresh {
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
				return false
			}
			return a.invalidateLanguageServerInlays(server.profile)
		})
		return
	}
	if method == "$/progress" {
		var progress struct {
			Token json.RawMessage `json:"token"`
			Value struct {
				Kind    string `json:"kind"`
				Title   string `json:"title"`
				Message string `json:"message"`
			} `json:"value"`
		}
		if json.Unmarshal(raw, &progress) != nil || len(progress.Token) == 0 || progress.Value.Kind == "" {
			return
		}
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
				return false
			}
			before := a.codeLanguageServerStatuses()
			key := string(progress.Token)
			if progress.Value.Kind == "end" {
				if _, exists := server.progress[key]; !exists {
					return false
				}
				delete(server.progress, key)
			} else {
				detail := strings.TrimSpace(progress.Value.Message)
				if detail == "" {
					detail = strings.TrimSpace(progress.Value.Title)
				}
				if previous, exists := server.progress[key]; exists && previous == detail {
					return false
				}
				if server.progress == nil {
					server.progress = make(map[string]string)
				}
				server.progress[key] = detail
			}
			server.updateAnalysisStatus()
			return a.codeLanguageServerPresentationChanged(before)
		})
		return
	}
	if method == "experimental/serverStatus" {
		var status struct {
			Health    string `json:"health"`
			Quiescent bool   `json:"quiescent"`
			Message   string `json:"message"`
		}
		if json.Unmarshal(raw, &status) != nil {
			return
		}
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
				return false
			}
			before := a.codeLanguageServerStatuses()
			server.statusBusy = !status.Quiescent
			server.statusDetail = strings.TrimSpace(status.Message)
			if status.Health == "warning" || status.Health == "error" {
				if server.error == "" || server.statusError {
					server.error = server.statusDetail
					if server.error == "" {
						server.error = status.Health
					}
					server.statusError = true
				}
			} else if server.statusError {
				server.error = ""
				server.statusError = false
			}
			server.updateAnalysisStatus()
			return a.codeLanguageServerPresentationChanged(before)
		})
		return
	}
	if method == "window/showMessage" {
		var message struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &message) != nil || !languageServerWorkspaceError(message.Type, message.Message) {
			return
		}
		a.updateChanged(func() bool {
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
				return false
			}
			detail := strings.TrimSpace(message.Message)
			if detail == server.error {
				return false
			}
			server.error = detail
			a.notify("error", trf("%s cannot analyze this workspace", server.profile.Name), server.error)
			return true
		})
		return
	}
	if method != "textDocument/publishDiagnostics" {
		return
	}
	a.handleLanguageServerDiagnostics(server.profile.ID, raw, func() bool {
		return a.lsp.additional[server.profile.ID] == server && server.sequence == sequence
	})
}

func (server *managedLanguageServer) updateAnalysisStatus() {
	server.analyzing = server.statusBusy || len(server.progress) > 0
}

func (a *app) isAdditionalLanguageServerPath(path string) bool {
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		if profile.ID == goLanguageServerID {
			continue
		}
		if _, ok := languageServerProfileForPath(profile, path); ok {
			return true
		}
	}
	return false
}
