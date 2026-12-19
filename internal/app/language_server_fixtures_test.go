package app

import (
	"encoding/json"
	"sync"
)

type languageServerDocumentEvent struct {
	kind, uri, language, text string
	version                   uint64
}

type fakeLanguageServerConnection struct {
	mu              sync.Mutex
	events          []languageServerDocumentEvent
	done            chan error
	once            sync.Once
	closed          bool
	formatting      bool
	rangeFormatting bool
	request         func(method string, params any, result func(json.RawMessage, error))
}

func newFakeLanguageServerConnection() *fakeLanguageServerConnection {
	return &fakeLanguageServerConnection{done: make(chan error, 1), formatting: true, rangeFormatting: true}
}

func (s *fakeLanguageServerConnection) DidOpen(uri, language, text string, version uint64) {
	s.record(languageServerDocumentEvent{kind: "open", uri: uri, language: language, text: text, version: version})
}

func (s *fakeLanguageServerConnection) DidChange(uri, text string, version uint64) {
	s.record(languageServerDocumentEvent{kind: "change", uri: uri, text: text, version: version})
}

func (s *fakeLanguageServerConnection) DidSave(uri string) {
	s.record(languageServerDocumentEvent{kind: "save", uri: uri})
}

func (s *fakeLanguageServerConnection) DidClose(uri string) {
	s.record(languageServerDocumentEvent{kind: "close", uri: uri})
}

func (s *fakeLanguageServerConnection) Request(method string, params any, result func(json.RawMessage, error)) {
	if s.request != nil {
		s.request(method, params, result)
	}
}

func (s *fakeLanguageServerConnection) record(event languageServerDocumentEvent) {
	s.mu.Lock()
	s.events = append(s.events, event)
	s.mu.Unlock()
}

func (s *fakeLanguageServerConnection) snapshot() []languageServerDocumentEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]languageServerDocumentEvent(nil), s.events...)
}

func (s *fakeLanguageServerConnection) DocumentFormatting() bool { return s.formatting }

func (s *fakeLanguageServerConnection) DocumentRangeFormatting() bool { return s.rangeFormatting }

func (s *fakeLanguageServerConnection) Done() <-chan error { return s.done }

func (s *fakeLanguageServerConnection) Close() {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		s.done <- nil
		close(s.done)
	})
}

func (s *fakeLanguageServerConnection) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
