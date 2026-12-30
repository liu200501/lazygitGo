package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// TestFakeLanguageServerProcess is no test: it is a language server when run by
// the tests below. A hover answers with all it was told.
func TestFakeLanguageServerProcess(t *testing.T) {
	outside := os.Getenv("LZG_FAKE_LSP")
	if outside == "" {
		return
	}
	input := bufio.NewReader(os.Stdin)
	send := func(message map[string]any) {
		message["jsonrpc"] = "2.0"
		data, _ := json.Marshal(message)
		fmt.Printf("Content-Length: %d\r\n\r\n%s", len(data), data)
	}
	texts := map[string]string{}
	saved := 0
	var watched []string
	for {
		raw, err := readLanguageServerMessage(input)
		if err != nil {
			os.Exit(0)
		}
		var message struct {
			ID     json.RawMessage
			Method string
			Params struct {
				ProcessID    any
				RootURI      string
				NewName      string
				TextDocument struct{ URI, Text string }
				Changes      []languageServerFileChange
				Content      []struct {
					Range *languageServerRange
					Text  string
				} `json:"contentChanges"`
			}
		}
		_ = json.Unmarshal(raw, &message)
		uri := message.Params.TextDocument.URI
		var result any
		switch message.Method {
		case "initialize":
			if message.Params.ProcessID != nil {
				fmt.Fprintln(os.Stderr, "told the process id of another machine")
				os.Exit(1)
			}
			result = map[string]any{"capabilities": map[string]any{
				"textDocumentSync": map[string]any{"openClose": true, "change": 2, "save": true},
				"hoverProvider":    true, "definitionProvider": true, "renameProvider": true,
			}}
		case "initialized":
			send(map[string]any{"id": "watch", "method": languageServerRegister, "params": map[string]any{"registrations": []any{map[string]any{
				"id": "1", "method": languageServerWatchFiles, "registerOptions": map[string]any{"watchers": []any{map[string]any{"globPattern": "**/*.txt"}}},
			}}}})
		case "textDocument/didOpen":
			texts[uri] = message.Params.TextDocument.Text
		case "textDocument/didChange":
			for _, change := range message.Params.Content {
				if change.Range == nil {
					texts[uri] = change.Text
					continue
				}
				start, _ := languageServerExactOffsetAt(texts[uri], change.Range.Start)
				end, _ := languageServerExactOffsetAt(texts[uri], change.Range.End)
				texts[uri] = texts[uri][:start] + change.Text + texts[uri][end:]
			}
		case "textDocument/didSave":
			saved++
		case languageServerWatchFiles:
			for _, change := range message.Params.Changes {
				watched = append(watched, fmt.Sprint(filepath.Base(change.URI), " ", change.Type))
			}
		case "textDocument/hover":
			result = map[string]any{"text": texts[uri], "saved": saved, "watched": watched, "pid": os.Getpid()}
		case "textDocument/definition":
			result = map[string]any{"uri": languageServerFileURI(outside), "range": languageServerRange{Start: languageServerPosition{Line: 2}}}
		case "textDocument/rename":
			edit := []any{map[string]any{"range": languageServerRange{Start: languageServerPosition{Line: 2, Character: 5}, End: languageServerPosition{Line: 2, Character: 9}}, "newText": message.Params.NewName}}
			result = map[string]any{"changes": map[string]any{uri: edit, uri[:strings.LastIndex(uri, "/")] + "/other.go": edit}}
		case "exit":
			os.Exit(0)
		}
		if len(message.ID) > 0 && message.Method != "" {
			send(map[string]any{"id": message.ID, "result": result})
		}
	}
}

func connectTestSSH(t *testing.T) *sshworkspace.Client {
	t.Helper()
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"),
		func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	client, err := connector.Connect(t.Context(), server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// openRemoteFolderForTest shows a folder of a remote host in the Editor, and
// fails the test should a language server's program be looked for here.
func openRemoteFolderForTest(t *testing.T, client *sshworkspace.Client, root string, files int) (*harness, func(string, func() bool)) {
	t.Helper()
	previous := languageServerLookPath
	var local atomic.Int32
	languageServerLookPath = func(program string) (string, error) {
		local.Add(1)
		return "", errors.New("looked for " + program + " on this computer")
	}
	h := menuTestApp(t)
	a := h.app
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "server", Root: root}
	a.session, a.snapshot = nil, repository.Snapshot{Root: root}
	a.plainRemote = &plainRemoteFolder{client: client, ssh: client, root: root}
	a.settings.AutoSaveDelay = 0
	t.Cleanup(func() {
		connections := a.languageServerConnections()
		a.lsp.resetRepository()
		for _, connection := range connections {
			waitForLanguageServerClose(connection)
		}
		languageServerLookPath = previous
		if n := local.Load(); n > 0 {
			t.Errorf("%d programs were looked for on this computer", n)
		}
	})
	openCodePageForTest(t, h, files)
	return h, func(what string, done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			h.settle(t)
			if done() {
				return
			}
		}
		host := a.lsp.remote
		if host == nil {
			host = &remoteLanguageHost{}
		}
		t.Fatalf("timed out waiting for %s; host error %q, programs %v, servers %+v", what, host.err, host.tools.programs, a.codeLanguageServerStatuses())
	}
}

func writeTestFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		name = filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLanguageServerOverSSH(t *testing.T) {
	client := connectTestSSH(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	outside := filepath.Join(tools, "library.go")
	program := filepath.Join(tools, "it's a server")
	const source = "package main\n\nfunc name() {}\n"
	writeTestFiles(t, root, map[string]string{"main.go": source, "other.go": source, "notes.txt": "one"})
	writeTestFiles(t, tools, map[string]string{"library.go": "package library\n\nfunc Outside() {}\n",
		"it's a server": "#!/bin/sh\nLZG_FAKE_LSP='" + outside + "' exec '" + os.Args[0] + "' '-test.run=^TestFakeLanguageServerProcess$'\n"})
	if err := os.Chmod(program, 0o755); err != nil {
		t.Fatal(err)
	}
	h, wait := openRemoteFolderForTest(t, client, root, 3)
	a := h.app
	a.settings.LanguageServers = map[string]languageServerSettings{"go": {Path: program}}
	a.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	wait("the server", func() bool { return a.lsp.goServer != nil && len(a.lsp.goDocs) == 1 })

	type told struct {
		Text    string
		Saved   int
		Watched []string
		PID     int
	}
	ask := func() (answer told) {
		t.Helper()
		done := make(chan error, 1)
		a.lsp.goServer.Request("textDocument/hover", map[string]any{"textDocument": languageServerTextDocument{URI: languageServerFileURI(filepath.Join(root, "main.go"))}},
			func(raw json.RawMessage, err error) { done <- errors.Join(err, json.Unmarshal(raw, &answer)) })
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		return answer
	}
	for _, edit := range []editor.Edit{{Start: 13, End: 13, Text: "\n// 名字 😀\n"}, {Start: 17, End: 20, Text: "é"}, {Start: 0, End: 0, Text: "// top\n"}} {
		document.state.Buffer.Edit(edit)
		a.syncGoLanguageServerDocument("main.go", document)
	}
	if got, want := ask().Text, document.state.Buffer.String(); got != want {
		t.Fatalf("the server has %q, want %q", got, want)
	}
	document.state.Buffer.Reset(source)
	document.state.Buffer.Edit(editor.Edit{Start: len(source), End: len(source), Text: "// end\n"})

	a.saveCodeDocumentByUser(document)
	wait("the save", func() bool { return !codeDocumentModified(document) })
	if data, _ := os.ReadFile(filepath.Join(root, "main.go")); string(data) != source+"// end\n" {
		t.Fatalf("saved %q", data)
	}
	if n := ask().Saved; n != 1 {
		t.Fatalf("the server heard of %d saves", n)
	}

	wait("a first look at the files", func() bool {
		watch := a.lsp.watches[a.lsp.goServer]
		return watch != nil && watch.ready && !watch.running
	})
	writeTestFiles(t, root, map[string]string{"notes.txt": "two two"})
	a.checkLanguageServerFiles()
	wait("the changed file", func() bool { return slices.Equal(ask().Watched, []string{"notes.txt 2"}) })

	document.state.Select(19, 19)
	a.openLanguageRename(document)
	a.code.languageRename = "renamed"
	a.submitLanguageRename()
	const renamed = "package main\n\nfunc renamed() {}\n"
	wait("the rename", func() bool {
		return document.state.Buffer.String() == renamed+"// end\n" && !a.code.languageEditRunning
	})
	if data, _ := os.ReadFile(filepath.Join(root, "other.go")); string(data) != renamed {
		t.Fatalf("other.go is %q", data)
	}

	a.requestLanguagePeekDefinition(document)
	wait("the peek", func() bool { return a.code.languagePeekState != nil })
	a.closeCodeLanguageDialog()
	a.requestGoLanguageDefinition(document, 19)
	wait("the definition outside the workspace", func() bool {
		to := a.activeCodeDocument()
		return to != nil && to.path == outside && to.loaded && to.readOnly && strings.Contains(to.state.Buffer.String(), "Outside")
	})

	pid := ask().PID
	catalog := ui.NewTester(func() { a.languageServerCatalog() }, 700, 600)
	if !catalog.HasText("The open workspace is on another machine: its language servers run there and are downloaded to it.") {
		t.Fatal("the settings do not say where the servers run")
	}
	_ = client.Close()
	for deadline := time.Now().Add(5 * time.Second); processRuns(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the server outlives the connection")
		}
	}
}

func processRuns(pid int) bool {
	process, err := os.FindProcess(pid)
	return err == nil && process.Signal(syscall.Signal(0)) == nil
}

func TestLanguageServerContentChangeRebuildsTheText(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"a", "é", "名", "😀", "\n", "aa", "😁", ""}
	text := func() (out string) {
		for range random.IntN(8) {
			out += pieces[random.IntN(len(pieces))]
		}
		return out
	}
	for range 20000 {
		before, after := text(), text()
		change, ok := languageServerContentChange(before, after)
		if !ok {
			t.Fatalf("no change from %q to %q", before, after)
		}
		at := change["range"].(languageServerRange)
		start, startOK := languageServerExactOffsetAt(before, at.Start)
		end, endOK := languageServerExactOffsetAt(before, at.End)
		if !startOK || !endOK || before[:start]+change["text"].(string)+before[end:] != after {
			t.Fatalf("%q to %q: %v", before, after, change)
		}
	}
	if _, ok := languageServerContentChange("a\rb", "a\rc"); ok {
		t.Fatal("a lone carriage return was counted as part of a line")
	}
}

func TestRemoteLanguageServerIgnoresLocalCopies(t *testing.T) {
	a := remoteLanguageServerTestApp("main.go")
	profile, _ := languageServerProfileByID("typescript")
	a.settings.LanguageServers["typescript"] = languageServerSettings{Path: "/usr/local/bin/node", Arguments: []string{"/data/tsc", "--lsp"},
		Managed: &managedLanguageServerSettings{Root: "/data"}}
	if got := a.remoteLanguageServerCandidates(profile); !slices.Equal(got, []string{"tsc"}) {
		t.Fatalf("looks for %q", got)
	}
	if got := a.remoteLanguageServerArguments(profile); !slices.Equal(got, profile.Arguments) {
		t.Fatalf("starts it with %q", got)
	}
	a.settings.LanguageServers["go"] = languageServerSettings{Path: "/Users/me/go/bin/gopls", Arguments: []string{"-remote=auto"}}
	profile, _ = languageServerProfileByID("go")
	if got := a.remoteLanguageServerCandidates(profile); !slices.Equal(got, []string{"/Users/me/go/bin/gopls", "gopls"}) {
		t.Fatalf("looks for %q", got)
	}
	if got := a.remoteLanguageServerArguments(profile); !slices.Equal(got, []string{"-remote=auto"}) {
		t.Fatalf("starts it with %q", got)
	}
}

// TestRemoteLanguageServerInstall runs the package managers' part with stand-ins
// for them, so nothing is downloaded.
func TestRemoteLanguageServerInstall(t *testing.T) {
	client := connectTestSSH(t)
	home := t.TempDir()
	const server = "#!/bin/sh\necho Version 7.1.0\n"
	writeTestFiles(t, home, map[string]string{
		"bin/node": "#!/bin/sh\n",
		"bin/npm": "#!/bin/sh\nwhile [ \"$1\" != --prefix ]; do shift; done\nmkdir -p \"$2/node_modules/.bin\"\n" +
			"[ -f '" + home + "/broken' ] && echo 'no network' >&2 && exit 1\n" +
			"printf '" + strings.ReplaceAll(server, "\n", `\n`) + "' >\"$2/node_modules/.bin/tsc\"\nchmod 755 \"$2/node_modules/.bin/tsc\"\n",
	})
	for _, name := range []string{"node", "npm"} {
		_ = os.Chmod(filepath.Join(home, "bin", name), 0o755)
	}
	tools := remoteLanguageTools{managed: filepath.Join(home, "my servers"), environment: []string{"PATH=" + filepath.Join(home, "bin") + ":/usr/bin:/bin"}}
	profile, _ := languageServerProfileByID("typescript")
	versions := func() []string {
		found, _ := filepath.Glob(filepath.Join(tools.managed, "typescript", "*", "bin", "tsc"))
		return found
	}
	if err := installLanguageServerOnHost(client, tools, profile); err != nil {
		t.Fatal(err)
	}
	first := versions()
	if err := installLanguageServerOnHost(client, tools, profile); err != nil {
		t.Fatal(err)
	}
	second := versions()
	if len(first) != 1 || len(second) != 1 || first[0] == second[0] {
		t.Fatalf("versions were %q, then %q", first, second)
	}
	writeTestFiles(t, home, map[string]string{"broken": ""})
	if err := installLanguageServerOnHost(client, tools, profile); err == nil || !strings.Contains(err.Error(), "no network") {
		t.Fatalf("a failed download said %v", err)
	}
	if left := versions(); !slices.Equal(left, second) {
		t.Fatalf("a failed download left %q", left)
	}

	// The probe finds it, ahead of others of its name.
	t.Setenv("XDG_DATA_HOME", "")
	script := strings.Replace(remoteLanguageProbe, "managed=${data:-${HOME%/}/.local/share}/lazygitGo/language-servers", "managed='"+tools.managed+"'", 1)
	output, err := runRemoteLanguageScript(context.Background(), client, nil, "", script, "interactive", home, "", "typescript:tsc", "rust:no-such-program")
	if err != nil {
		t.Fatal(err)
	}
	found, err := parseRemoteLanguageTools(output)
	if err != nil {
		t.Fatal(err)
	}
	if found.programs["typescript"] != second[0] || found.programs["rust"] != "" || found.system == "" || found.machine == "" {
		t.Fatalf("found %+v, want %s", found, second[0])
	}
	if !(&remoteLanguageHost{tools: found}).owns("typescript") {
		t.Fatal("does not know its own copy")
	}
	if _, err := parseRemoteLanguageTools(output[:len(output)/2]); err == nil {
		t.Fatal("took half an answer for all of it")
	}
}

// A release is downloaded for the host's system, not this one, and sent there.
func TestRemoteLanguageServerReleaseIsUploaded(t *testing.T) {
	client := connectTestSSH(t)
	script := "#!/bin/sh\n[ -f \"$(dirname \"$0\")/../lib/data\" ] && echo clangd version 1\n"
	archive := languageServerZip(t, map[string]string{"clangd/bin/clangd": script, "clangd/lib/data": "x"}, 0o755)
	release, err := json.Marshal(languageServerExpansionClangdRelease())
	if err != nil {
		t.Fatal(err)
	}
	original := languageServerReleaseHTTPClient
	t.Cleanup(func() { languageServerReleaseHTTPClient = original })
	var asked []string
	languageServerReleaseHTTPClient = &http.Client{Transport: languageServerExpansionRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		asked = append(asked, path.Base(request.URL.Path))
		if strings.HasSuffix(request.URL.Path, ".zip") {
			return languageServerExpansionResponse(http.StatusOK, archive), nil
		}
		return languageServerExpansionResponse(http.StatusOK, release), nil
	})}
	tools := remoteLanguageTools{managed: filepath.Join(t.TempDir(), "servers"), system: "linux", machine: "amd64"}
	profile, _ := languageServerProfileByID("clangd")
	if err := installLanguageServerOnHost(client, tools, profile); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || !strings.Contains(asked[1], "linux") {
		t.Fatalf("downloaded %q", asked)
	}
	if found, _ := filepath.Glob(filepath.Join(tools.managed, "clangd", "*", "bin", "clangd")); len(found) != 1 {
		t.Fatalf("installed %q", found)
	}
}

// TestRealRemoteLanguageServers uses the servers of a host as they are: this
// computer over SSH, or a container named by LAZYGITGO_TEST_CONTAINER.
func TestRealRemoteLanguageServers(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n",
		"main.go": "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(name())\n}\n", "name.go": "package main\n\nfunc name() int { return 1 }\n"}
	var client *sshworkspace.Client
	root := ""
	if engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_TEST_CONTAINER"), ":"); ok {
		connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"), nil)
		if err != nil {
			t.Fatal(err)
		}
		if client, err = connector.Connect(t.Context(), sshworkspace.ContainerProfile(engine, name)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		root = "/tmp/lazygitgo-lsp-" + fmt.Sprint(time.Now().UnixNano())
		if err := client.MkdirAll(root); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.RemoveAll(root) })
		for name, content := range files {
			if err := client.WriteFileAtomic(root+"/"+name, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	} else if os.Getenv("LAZYGITGO_REAL_LSP_PATH") != "" {
		client, root = connectTestSSH(t), t.TempDir()
		root, _ = filepath.EvalSymlinks(root)
		writeTestFiles(t, root, files)
	} else {
		t.Skip("set LAZYGITGO_REAL_LSP_PATH or LAZYGITGO_TEST_CONTAINER")
	}
	h, wait := openRemoteFolderForTest(t, client, root, len(files))
	a := h.app
	if folder, _, _ := strings.Cut(os.Getenv("LAZYGITGO_REAL_LSP_PATH"), string(os.PathListSeparator)); folder != "" {
		a.settings.LanguageServers = map[string]languageServerSettings{"go": {Path: folder + "/gopls"}}
	}
	a.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	started := time.Now()
	wait("gopls", func() bool { return a.lsp.goServer != nil && len(a.lsp.goDocs) == 1 })
	t.Logf("%s runs after %v", a.lsp.remote.tools.programs["go"], time.Since(started).Round(time.Millisecond))
	at := strings.Index(document.state.Buffer.String(), "name()")
	document.state.Buffer.Edit(editor.Edit{Start: at, End: at + 6, Text: "nme()"})
	wait("the problem", func() bool { return len(document.languageDiagnostics["go"]) > 0 })
	document.state.Buffer.Edit(editor.Edit{Start: at, End: at + 5, Text: "name()"})
	wait("no problem", func() bool { return len(document.languageDiagnostics["go"]) == 0 })
	a.requestGoLanguageDefinition(document, at+1)
	wait("the definition", func() bool { to := a.activeCodeDocument(); return to != nil && to.path == "name.go" && to.loaded })
	a.openCodeFile("main.go", 0)
	a.requestGoLanguageDefinition(document, strings.Index(document.state.Buffer.String(), "Println")+1)
	wait("the standard library", func() bool {
		to := a.activeCodeDocument()
		return to != nil && strings.HasSuffix(to.path, "/fmt/print.go") && to.loaded && to.loadError == "" && to.readOnly
	})
}
