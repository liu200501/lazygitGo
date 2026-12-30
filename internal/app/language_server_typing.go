package app

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// languageTypingIdle is how long typing rests before the language servers get
// the text and are asked again about the whole of it. Typing repaints the
// editor alone, so without this they would hear of an edit only as the caret
// leaves its line.
const languageTypingIdle = 200 * time.Millisecond

// languageServerCancelableRequester is a connection whose requests can be given
// up: the server is told, and the answer is an error.
type languageServerCancelableRequester interface {
	RequestCancelable(method string, params any, result func(json.RawMessage, error)) (cancel func())
}

// languageRequest is a request still out about the text at version.
type languageRequest struct {
	version uint64
	cancels []func()
}

func (r *languageRequest) cancel() {
	for _, cancel := range r.cancels {
		cancel()
	}
	r.cancels = nil
}

// beginLanguageRequest numbers a new request of the kind sequence counts, and
// gives up the one before it, whose answer nobody waits for.
func (d *codeDocument) beginLanguageRequest(sequence *uint64) (uint64, *languageRequest) {
	*sequence++
	if previous := d.languageRequests[sequence]; previous != nil {
		previous.cancel()
	}
	if d.languageRequests == nil {
		d.languageRequests = make(map[*uint64]*languageRequest)
	}
	request := &languageRequest{version: d.state.Buffer.Version()}
	d.languageRequests[sequence] = request
	return *sequence, request
}

// send asks connection, so that the request can be given up when it allows it.
func (r *languageRequest) send(connection languageServerConnection, method string, params any, result func(json.RawMessage, error)) {
	if cancelable, ok := connection.(languageServerCancelableRequester); ok {
		r.cancels = append(r.cancels, cancelable.RequestCancelable(method, params, result))
		return
	}
	connection.Request(method, params, result)
}

// cancelStaleLanguageRequests gives up the requests about a text that has been
// edited since: their answers would be dropped.
func (d *codeDocument) cancelStaleLanguageRequests() {
	if d.state == nil || d.state.Buffer == nil {
		return
	}
	version := d.state.Buffer.Version()
	for sequence, request := range d.languageRequests {
		if request.version != version {
			request.cancel()
			delete(d.languageRequests, sequence)
		}
	}
}

// languageTypingRests reports whether the text is as it was when typing last
// rested, so that it is worth asking about all of it.
func (d *codeDocument) languageTypingRests() bool {
	return !d.languageTyping
}

// followLanguageEdits hands the language servers the text once typing rests.
func (a *app) followLanguageEdits(document *codeDocument, state *editor.State) {
	// An edit another view was about to hand over is handed over here.
	document.languageTyping = false
	window := ui.Current()
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	rest := func() {
		cancel = nil
		document.languageTyping = false
		if a.code.documents[document.path] != document || document.state == nil || document.state.Buffer != state.Buffer {
			return
		}
		for _, server := range a.documentLanguageServers(document) {
			server.sync()
		}
		a.syncLanguageDocumentFeatures(document)
		if document.signatureWanted {
			// The answer was to a text typed on since.
			a.requestLanguageSignature(document)
		}
	}
	ui.Watch(func() uint64 {
		// Reading the caret is what follows the editor's edits.
		state.CursorPos()
		return state.Buffer.Version()
	}, func(version, was uint64) {
		if version == was {
			return
		}
		document.languageTyping = true
		document.cancelStaleLanguageRequests()
		stop()
		cancel = window.After(languageTypingIdle, safeEvent0(rest))
	})
	ui.OnCleanup(safeEvent0(func() {
		if cancel != nil {
			document.languageTyping = false
		}
		stop()
	}))
}
