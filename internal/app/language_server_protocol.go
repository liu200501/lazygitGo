package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxLanguageServerMessage       = 16 << 20
	languageServerInlayHintRefresh = "workspace/inlayHint/refresh"
)

var (
	errLanguageServerRequestTimedOut  = errors.New("language server request timed out")
	errLanguageServerRequestCancelled = errors.New("language server request given up")
	errLanguageServerInputBlocked     = errors.New("language server is not reading input")
)

type languageServerConnection interface {
	DidOpen(uri, language, text string, version uint64)
	DidChange(uri, text string, version uint64)
	DidSave(uri string)
	DidClose(uri string)
	Request(method string, params any, result func(json.RawMessage, error))
	DocumentFormatting() bool
	DocumentRangeFormatting() bool
	Done() <-chan error
	Close()
}

type languageServerLaunch struct {
	Program   string
	Arguments []string
	Root      string
	// Remote is set when the server runs on the host of a remote workspace.
	// Program is then a path there.
	Remote                *remoteLanguageServerLaunch
	Env                   []string
	InitializationOptions map[string]any
	// Settings answers the server's workspace/configuration requests, by the
	// section it asks for ("gopls", "Lua", "python.analysis").
	Settings map[string]any
	Notify   func(method string, params json.RawMessage)
	// ApplyEdit makes an edit the server asks for (workspace/applyEdit) and
	// calls reply, once, with whether it did. Without it edits are refused.
	ApplyEdit func(params json.RawMessage, reply func(applied bool, reason string))
	// ShowDocument opens the page or file a server asks for, likewise.
	ShowDocument func(params json.RawMessage, reply func(shown bool))
	// InitializeTimeout bounds the initialize request. Zero is eight seconds,
	// which suits servers that start at once; the Java and Kotlin servers
	// start a JVM and load a project model first and are given longer.
	InitializeTimeout time.Duration
}

var connectLanguageServer = connectStdioLanguageServer

// connectLanguageServerCandidates tries each configured executable until one
// completes initialization. A failed candidate never prevents a later local
// installation (for example one managed by Zed) from serving the workspace.
func connectLanguageServerCandidates(launch languageServerLaunch, programs []string) (languageServerConnection, error) {
	var failures []error
	for _, program := range programs {
		launch.Program = program
		connection, err := connectLanguageServer(launch)
		if err == nil {
			return connection, nil
		}
		if connection != nil {
			connection.Close()
		}
		failures = append(failures, fmt.Errorf("%s: %w", program, err))
	}
	if len(failures) == 0 {
		return nil, errors.New("no language server executable configured")
	}
	return nil, errors.Join(failures...)
}

type languageServerRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *languageServerRPCError) Error() string {
	return fmt.Sprintf("language server error %d: %s", e.Code, e.Message)
}

// ContentModified invalidates one request when the server's analysis changes.
// It does not indicate a broken server and should not be shown as a UI error.
// isLanguageServerMethodNotFound is a server saying it has no such request, as
// a linter-only server does for hover. That is no failure of the server.
func isLanguageServerMethodNotFound(err error) bool {
	var rpcError *languageServerRPCError
	return errors.As(err, &rpcError) && rpcError.Code == -32601
}

func isLanguageServerContentModified(err error) bool {
	var rpcError *languageServerRPCError
	return errors.As(err, &rpcError) && rpcError.Code == -32801
}

// A feature request can time out while a server is still indexing a large
// workspace. The missing hover or completion is transient; the running server
// itself has not failed and must not be left in the error state.
func isLanguageServerRequestTimeout(err error) bool {
	return errors.Is(err, errLanguageServerRequestTimedOut)
}

type languageServerEnvelope struct {
	JSONRPC string                  `json:"jsonrpc"`
	ID      json.RawMessage         `json:"id,omitempty"`
	Method  string                  `json:"method,omitempty"`
	Params  json.RawMessage         `json:"params,omitempty"`
	Result  json.RawMessage         `json:"result,omitempty"`
	Error   *languageServerRPCError `json:"error,omitempty"`
}

type languageServerResponse struct {
	result json.RawMessage
	err    error
}

type languageServerWrite struct {
	data    []byte
	flushed chan error
}

type stdioLanguageServer struct {
	process languageServerProcess
	stdin   io.WriteCloser
	reader  *bufio.Reader

	writeMu                 sync.Mutex
	mu                      sync.Mutex
	nextID                  int64
	pending                 map[int64]chan languageServerResponse
	outgoing                chan languageServerWrite
	done                    chan error
	closed                  chan struct{}
	once                    sync.Once
	documentFormatting      bool
	documentRangeFormatting bool
	languageFeatures        map[string]bool
	semanticTokenTypes      []string
	onNotify                func(method string, params json.RawMessage)
	applyEdit               func(params json.RawMessage, reply func(applied bool, reason string))
	showDocument            func(params json.RawMessage, reply func(shown bool))
	settings                map[string]any
	uris                    *wslURIs // set for a server inside WSL
	fileOperations          languageServerFileOperations
	abilities               languageServerAbilities
	// watched is the file changes the server registered for, by registration.
	// mu guards it.
	watched map[string][]languageServerWatchPattern
	// texts is what the server has of each open document, when changes to it
	// are sent alone. mu guards it.
	texts map[string]string
}

func connectStdioLanguageServer(launch languageServerLaunch) (languageServerConnection, error) {
	started, err := startLanguageServerProcess(launch)
	if err != nil {
		return nil, err
	}
	stderr := started.stderr
	server := &stdioLanguageServer{
		process:   started.process,
		uris:      started.uris,
		stdin:     started.stdin,
		reader:    bufio.NewReader(started.stdout),
		pending:   make(map[int64]chan languageServerResponse),
		outgoing:  make(chan languageServerWrite, 256),
		done:      make(chan error, 1),
		closed:    make(chan struct{}),
		onNotify:  launch.Notify,
		applyEdit: launch.ApplyEdit, showDocument: launch.ShowDocument,
		settings: launch.Settings,
	}
	initializeTimeout := launch.InitializeTimeout
	if initializeTimeout <= 0 {
		initializeTimeout = 8 * time.Second
	}
	go server.writeLoop()
	go server.readLoop()

	rootURI := languageServerFileURI(launch.Root)
	params := map[string]any{
		"processId": started.processID,
		"rootUri":   rootURI,
		"capabilities": map[string]any{
			"workspace": map[string]any{
				"workspaceFolders": true,
				"configuration":    true,
				"inlayHint":        map[string]any{"refreshSupport": launch.Notify != nil},
				// A file renamed in the Explorer asks the server which
				// references to update first (workspace/willRenameFiles).
				"fileOperations":        map[string]any{"willRename": true, "didRename": true},
				"applyEdit":             launch.ApplyEdit != nil,
				"executeCommand":        map[string]any{},
				"symbol":                map[string]any{},
				"didChangeWatchedFiles": map[string]any{"dynamicRegistration": launch.Notify != nil, "relativePatternSupport": true},
			},
			"window": map[string]any{"workDoneProgress": true, "showDocument": map[string]any{"support": launch.ShowDocument != nil}},
			"experimental": map[string]any{
				"serverStatusNotification": true,
			},
			"textDocument": map[string]any{
				"synchronization":    map[string]any{"didSave": true},
				"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
				"definition":         map[string]any{"linkSupport": true},
				"implementation":     map[string]any{"linkSupport": true},
				"typeDefinition":     map[string]any{"linkSupport": true},
				"callHierarchy":      map[string]any{},
				"references":         map[string]any{},
				"documentHighlight":  map[string]any{},
				"linkedEditingRange": map[string]any{},
				"rename":             map[string]any{"prepareSupport": false},
				"codeAction": map[string]any{
					"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{
						"", "quickfix", "refactor", "refactor.extract", "refactor.inline", "refactor.rewrite", "source", organizeImportsKind, "source.fixAll",
					}}},
					"disabledSupport": true, "dataSupport": true,
					"resolveSupport": map[string]any{"properties": []string{"edit"}},
				},
				"signatureHelp": map[string]any{"signatureInformation": map[string]any{
					"documentationFormat": []string{"markdown", "plaintext"}, "activeParameterSupport": true,
					"parameterInformation": map[string]any{"labelOffsetSupport": true},
				}},
				"documentSymbol": map[string]any{"hierarchicalDocumentSymbolSupport": true},
				"inlayHint":      map[string]any{},
				"semanticTokens": map[string]any{
					"requests": map[string]any{"full": true}, "tokenTypes": languageServerSemanticTokenTypes,
					"tokenModifiers": []string{"declaration", "definition", "readonly", "static", "deprecated", "abstract", "async", "modification", "documentation", "defaultLibrary"},
					"formats":        []string{"relative"},
				},
				"formatting":         map[string]any{},
				"rangeFormatting":    map[string]any{},
				"publishDiagnostics": map[string]any{"relatedInformation": true, "dataSupport": true, "codeDescriptionSupport": true},
				"completion": map[string]any{"completionItem": map[string]any{
					"snippetSupport": true, "documentationFormat": []string{"markdown", "plaintext"},
					// The import a completion adds, and what it is, may come
					// once it is chosen.
					"resolveSupport": map[string]any{"properties": []string{"additionalTextEdits", "documentation", "detail"}},
				}},
			},
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
		},
		"workspaceFolders": []map[string]string{{"uri": rootURI, "name": filepathBase(launch.Root)}},
	}
	if launch.InitializationOptions != nil {
		params["initializationOptions"] = launch.InitializationOptions
	}
	initialized, err := server.request("initialize", params, initializeTimeout)
	if err != nil {
		server.Close()
		// All of stderr has arrived once the process has been waited for.
		select {
		case <-server.done:
		case <-time.After(2 * time.Second):
		}
		if said := stderr.lastLines(); said != "" {
			return nil, fmt.Errorf("initialize language server: %w\n%s", err, said)
		}
		return nil, fmt.Errorf("initialize language server: %w", err)
	}
	server.documentFormatting = languageServerDocumentFormattingSupported(initialized)
	server.documentRangeFormatting = languageServerRangeFormattingSupported(initialized)
	server.languageFeatures = languageServerSupportedFeatures(initialized)
	server.semanticTokenTypes = languageServerSemanticTokenLegend(initialized)
	server.fileOperations = languageServerFileOperationsFrom(initialized)
	server.abilities = languageServerAbilitiesFrom(initialized)
	if launch.Remote != nil && languageServerTakesChanges(initialized) {
		server.texts = make(map[string]string)
	}
	server.notify("initialized", map[string]any{})
	return server, nil
}

func filepathBase(path string) string {
	path = strings.TrimRight(strings.ReplaceAll(path, "\\", "/"), "/")
	if index := strings.LastIndexByte(path, '/'); index >= 0 {
		return path[index+1:]
	}
	return path
}

func languageServerDocumentFormattingSupported(raw json.RawMessage) bool {
	var initialized struct {
		Capabilities struct {
			Provider json.RawMessage `json:"documentFormattingProvider"`
		} `json:"capabilities"`
	}
	return json.Unmarshal(raw, &initialized) == nil && languageServerFormattingProviderSupported(initialized.Capabilities.Provider)
}

func languageServerRangeFormattingSupported(raw json.RawMessage) bool {
	var initialized struct {
		Capabilities struct {
			Provider json.RawMessage `json:"documentRangeFormattingProvider"`
		} `json:"capabilities"`
	}
	return json.Unmarshal(raw, &initialized) == nil && languageServerFormattingProviderSupported(initialized.Capabilities.Provider)
}

func languageServerFormattingProviderSupported(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var supported bool
	if json.Unmarshal(raw, &supported) == nil {
		return supported
	}
	var options map[string]any
	return json.Unmarshal(raw, &options) == nil && options != nil
}

func languageServerSupportedFeatures(raw json.RawMessage) map[string]bool {
	var initialized struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	if json.Unmarshal(raw, &initialized) != nil {
		return nil
	}
	providers := map[string]string{
		"textDocument/hover":               "hoverProvider",
		"textDocument/definition":          "definitionProvider",
		"textDocument/implementation":      "implementationProvider",
		"textDocument/typeDefinition":      "typeDefinitionProvider",
		languageCallsMethod:                "callHierarchyProvider",
		workspaceSymbolMethod:              "workspaceSymbolProvider",
		"textDocument/completion":          "completionProvider",
		"textDocument/signatureHelp":       "signatureHelpProvider",
		"textDocument/documentSymbol":      "documentSymbolProvider",
		"textDocument/inlayHint":           "inlayHintProvider",
		"textDocument/semanticTokens/full": "semanticTokensProvider",
		"textDocument/rename":              "renameProvider",
		"textDocument/references":          "referencesProvider",
		languageHighlightMethod:            "documentHighlightProvider",
		languageLinkedMethod:               "linkedEditingRangeProvider",
	}
	features := make(map[string]bool, len(providers))
	for method, provider := range providers {
		features[method] = languageServerFormattingProviderSupported(initialized.Capabilities[provider])
	}
	return features
}

// languageServerTakesChanges reports that a server accepts the changed part of
// a document in place of all of it.
func languageServerTakesChanges(initialized json.RawMessage) bool {
	var value struct {
		Capabilities struct {
			Sync json.RawMessage `json:"textDocumentSync"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(initialized, &value) != nil {
		return false
	}
	var kind int
	if json.Unmarshal(value.Capabilities.Sync, &kind) != nil {
		var options struct {
			Change int `json:"change"`
		}
		_ = json.Unmarshal(value.Capabilities.Sync, &options)
		kind = options.Change
	}
	return kind == 2
}

func (s *stdioLanguageServer) SupportsLanguageFeature(method string) bool {
	return s.languageFeatures[method]
}

func (s *stdioLanguageServer) SemanticTokenTypes() []string {
	return s.semanticTokenTypes
}

func (s *stdioLanguageServer) Done() <-chan error { return s.done }

func (s *stdioLanguageServer) DocumentFormatting() bool      { return s.documentFormatting }
func (s *stdioLanguageServer) DocumentRangeFormatting() bool { return s.documentRangeFormatting }

func (s *stdioLanguageServer) DidOpen(uri, language, text string, version uint64) {
	s.mu.Lock()
	if s.texts != nil {
		s.texts[uri] = text
	}
	s.mu.Unlock()
	s.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": language, "version": version, "text": text,
	}})
}

func (s *stdioLanguageServer) DidChange(uri, text string, version uint64) {
	change := map[string]any{"text": text}
	s.mu.Lock()
	if before, ok := s.texts[uri]; ok {
		if part, ok := languageServerContentChange(before, text); ok {
			change = part
		}
		s.texts[uri] = text
	}
	s.mu.Unlock()
	s.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": version},
		"contentChanges": []map[string]any{change},
	})
}

func (s *stdioLanguageServer) DidSave(uri string) {
	s.notify("textDocument/didSave", map[string]any{"textDocument": map[string]string{"uri": uri}})
}

func (s *stdioLanguageServer) DidClose(uri string) {
	s.mu.Lock()
	delete(s.texts, uri)
	s.mu.Unlock()
	s.notify("textDocument/didClose", map[string]any{"textDocument": map[string]string{"uri": uri}})
}

func (s *stdioLanguageServer) Request(method string, params any, result func(json.RawMessage, error)) {
	s.RequestWithin(8*time.Second, method, params, result)
}

// RequestWithin is Request with another time to wait for the answer.
func (s *stdioLanguageServer) RequestWithin(timeout time.Duration, method string, params any, result func(json.RawMessage, error)) {
	s.requestAsync(timeout, method, params, nil, result)
}

// RequestCancelable is Request with a way to give it up: the server is told to
// stop working on it, and result gets errLanguageServerRequestCancelled.
func (s *stdioLanguageServer) RequestCancelable(method string, params any, result func(json.RawMessage, error)) func() {
	cancelled := make(chan struct{})
	s.requestAsync(8*time.Second, method, params, cancelled, result)
	return sync.OnceFunc(func() { close(cancelled) })
}

func (s *stdioLanguageServer) requestAsync(timeout time.Duration, method string, params any, cancelled <-chan struct{}, result func(json.RawMessage, error)) {
	go func() {
		delivered := false
		deliver := func(response json.RawMessage, err error) {
			if result == nil || delivered {
				return
			}
			delivered = true
			defer func() { _ = recover() }()
			result(response, err)
		}
		defer func() {
			if recovered := recover(); recovered != nil {
				reportBackgroundPanic(recovered)
				deliver(nil, fmt.Errorf("language server request panic: %v", recovered))
			}
		}()
		response, err := s.requestUntil(method, params, timeout, cancelled)
		deliver(response, err)
	}()
}

func (s *stdioLanguageServer) request(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	return s.requestUntil(method, params, timeout, nil)
}

func (s *stdioLanguageServer) requestUntil(method string, params any, timeout time.Duration, cancelled <-chan struct{}) (json.RawMessage, error) {
	select {
	case <-cancelled:
		// Given up before it was sent.
		return nil, errLanguageServerRequestCancelled
	default:
	}
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	answer := make(chan languageServerResponse, 1)
	s.pending[id] = answer
	s.mu.Unlock()
	if err := s.queue(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}, false); err != nil {
		s.removePending(id)
		return nil, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case response := <-answer:
		return response.result, response.err
	case <-cancelled:
		s.removePending(id)
		s.notify("$/cancelRequest", map[string]any{"id": id})
		return nil, errLanguageServerRequestCancelled
	case <-timer.C:
		s.removePending(id)
		if cancelled != nil {
			s.notify("$/cancelRequest", map[string]any{"id": id})
		}
		return nil, errLanguageServerRequestTimedOut
	case <-s.closed:
		return nil, errors.New("language server stopped")
	}
}

func (s *stdioLanguageServer) removePending(id int64) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *stdioLanguageServer) notify(method string, params any) {
	_ = s.queue(map[string]any{"jsonrpc": "2.0", "method": method, "params": params}, false)
}

func (s *stdioLanguageServer) queue(message any, wait bool) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	select {
	case <-s.closed:
		return errors.New("language server stopped")
	default:
	}
	item := languageServerWrite{data: data}
	if wait {
		item.flushed = make(chan error, 1)
	}
	select {
	case s.outgoing <- item:
	case <-s.closed:
		return errors.New("language server stopped")
	default:
		// DidChange runs on the UI thread. Waiting for a server that stopped
		// reading stdin would eventually fill this queue and freeze all editing.
		// Treat a full queue as a broken connection and force the pipes closed;
		// readLoop will publish the failure and release pending requests.
		s.interruptWrites()
		return errLanguageServerInputBlocked
	}
	if item.flushed != nil {
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case err := <-item.flushed:
			return err
		case <-s.closed:
			return errors.New("language server stopped")
		case <-timer.C:
			s.interruptWrites()
			return errLanguageServerInputBlocked
		}
	}
	return nil
}

func (s *stdioLanguageServer) interruptWrites() {
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.process != nil {
		s.process.Kill()
	}
}

func (s *stdioLanguageServer) writeLoop() {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
			if s.process != nil {
				s.process.Kill()
			}
		}
	}()
	for {
		select {
		case item := <-s.outgoing:
			err := s.writeData(item.data)
			if item.flushed != nil {
				item.flushed <- err
			}
			if err != nil {
				s.process.Kill()
				return
			}
		case <-s.closed:
			return
		}
	}
}

func (s *stdioLanguageServer) writeData(data []byte) error {
	if s.uris != nil {
		data = s.uris.toLinux(data)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := fmt.Fprintf(s.stdin, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err := s.stdin.Write(data)
	return err
}

func (s *stdioLanguageServer) readLoop() {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
			func() {
				defer func() { _ = recover() }()
				s.finish(fmt.Errorf("language server read panic: %v", recovered))
			}()
		}
	}()
	for {
		message, err := readLanguageServerMessage(s.reader)
		if err != nil {
			s.finish(err)
			return
		}
		if s.uris != nil {
			message = s.uris.toHost(message)
		}
		var envelope languageServerEnvelope
		if err := json.Unmarshal(message, &envelope); err != nil {
			continue
		}
		if len(envelope.ID) > 0 && envelope.Method == "" {
			var id int64
			if err := json.Unmarshal(envelope.ID, &id); err != nil {
				continue
			}
			s.mu.Lock()
			answer := s.pending[id]
			delete(s.pending, id)
			s.mu.Unlock()
			if answer != nil {
				response := languageServerResponse{result: envelope.Result}
				if envelope.Error != nil {
					response.err = envelope.Error
				}
				answer <- response
			}
			continue
		}
		if len(envelope.ID) > 0 && envelope.Method != "" {
			if envelope.Method == "workspace/applyEdit" && s.applyEdit != nil {
				s.applyServerEdit(envelope)
				continue
			}
			if envelope.Method == "window/showDocument" && s.showDocument != nil {
				var once sync.Once
				s.showDocument(envelope.Params, func(shown bool) {
					once.Do(func() { s.reply(envelope.ID, map[string]any{"success": shown}) })
				})
				continue
			}
			if envelope.Method == languageServerRegister || envelope.Method == languageServerUnregister {
				s.registerCapabilities(envelope.Method, envelope.Params)
			}
			s.replyToServerRequest(envelope)
			switch envelope.Method {
			case languageServerInlayHintRefresh, languageServerRegister, languageServerUnregister:
			default:
				continue
			}
		}
		if envelope.Method == "tsserver/request" {
			s.declineTypeScriptRequest(envelope.Params)
			continue
		}
		if envelope.Method != "" && s.onNotify != nil {
			s.onNotify(envelope.Method, envelope.Params)
		}
	}
}

// applyServerEdit has the app make the edit a server asks for, and answers with
// whether it did, which the server's command waits for.
func (s *stdioLanguageServer) applyServerEdit(request languageServerEnvelope) {
	var once sync.Once
	s.applyEdit(request.Params, func(applied bool, reason string) {
		once.Do(func() {
			result := map[string]any{"applied": applied}
			if reason != "" {
				result["failureReason"] = reason
			}
			s.reply(request.ID, result)
		})
	})
}

// declineTypeScriptRequest answers a Vue server of version 3 or later that asks
// for the TypeScript server beside it. There is none, and it would wait for the
// answer with every hover and completion, those it can give itself too.
func (s *stdioLanguageServer) declineTypeScriptRequest(raw json.RawMessage) {
	var requests [][]json.RawMessage
	if json.Unmarshal(raw, &requests) != nil {
		return
	}
	answers := make([]any, 0, len(requests))
	for _, request := range requests {
		if len(request) > 0 {
			answers = append(answers, []any{request[0], nil})
		}
	}
	s.notify("tsserver/response", answers)
}

func (s *stdioLanguageServer) replyToServerRequest(request languageServerEnvelope) {
	result := any(nil)
	if request.Method == "workspace/configuration" {
		var params struct {
			Items []json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(request.Params, &params)
		answers := make([]any, len(params.Items))
		for i, raw := range params.Items {
			var item struct {
				Section string `json:"section"`
			}
			if json.Unmarshal(raw, &item) == nil {
				answers[i] = languageServerSettingsSection(s.settings, item.Section)
			}
		}
		result = answers
	}
	if request.Method == "workspace/applyEdit" {
		result = map[string]any{"applied": false}
	}
	s.reply(request.ID, result)
}

func (s *stdioLanguageServer) reply(rawID json.RawMessage, result any) {
	var id any
	if err := json.Unmarshal(rawID, &id); err != nil {
		return
	}
	_ = s.queue(map[string]any{"jsonrpc": "2.0", "id": id, "result": result}, false)
}

func (s *stdioLanguageServer) finish(readErr error) {
	s.once.Do(func() {
		close(s.closed)
		s.mu.Lock()
		for id, answer := range s.pending {
			delete(s.pending, id)
			answer <- languageServerResponse{err: errors.New("language server stopped")}
		}
		s.mu.Unlock()
		waitErr := s.process.Wait()
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			waitErr = readErr
		}
		s.done <- waitErr
		close(s.done)
	})
}

func (s *stdioLanguageServer) Close() {
	select {
	case <-s.closed:
		return
	default:
	}
	_, _ = s.request("shutdown", nil, time.Second)
	_ = s.queue(map[string]any{"jsonrpc": "2.0", "method": "exit"}, true)
	_ = s.stdin.Close()
	select {
	case <-s.done:
	case <-time.After(time.Second):
		s.process.Kill()
		select {
		case <-s.done:
		case <-time.After(time.Second):
		}
	}
}

func readLanguageServerMessage(reader *bufio.Reader) ([]byte, error) {
	contentLength := -1
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			contentLength, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return nil, err
			}
		}
	}
	if contentLength < 0 || contentLength > maxLanguageServerMessage {
		return nil, fmt.Errorf("invalid language server message length %d", contentLength)
	}
	message := make([]byte, contentLength)
	_, err := io.ReadFull(reader, message)
	return message, err
}
