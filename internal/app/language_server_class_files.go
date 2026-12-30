package app

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

// Eclipse JDT names a class of a library or of the JDK by a jdt:// address and
// sends its source when asked, from the library's sources or decompiled. Here
// such a class goes by a path like any other file outside the workspace,
// /spring-boot-4.0.0.jar/org/springframework/boot/SpringApplication.java, and
// this remembers the address each one stands for.
var languageServerClassFiles struct {
	sync.Mutex
	uris map[string]string
}

const languageServerClassFileScheme = "jdt://contents/"

func languageServerClassFilePath(uri string) (string, bool) {
	name, ok := strings.CutPrefix(uri, languageServerClassFileScheme)
	if !ok {
		return "", false
	}
	name, _, _ = strings.Cut(name, "?")
	parts := strings.Split(name, "/")
	if len(parts) != 3 {
		return "", false
	}
	for i := range parts {
		part, err := url.PathUnescape(parts[i])
		if err != nil || part == ".." || strings.ContainsAny(part, "/\\\x00") {
			return "", false
		}
		parts[i] = part
	}
	// It ends in .java when the library's sources are there.
	class, ok := strings.CutSuffix(parts[2], ".class")
	if !ok {
		class, ok = strings.CutSuffix(parts[2], ".java")
	}
	if !ok || class == "" || parts[0] == "" {
		return "", false
	}
	// An absolute path needs a volume on Windows.
	name = filepath.ToSlash(filepath.VolumeName(os.TempDir())) +
		path.Join("/", parts[0], strings.ReplaceAll(parts[1], ".", "/"), class+".java")
	languageServerClassFiles.Lock()
	defer languageServerClassFiles.Unlock()
	if languageServerClassFiles.uris == nil {
		languageServerClassFiles.uris = make(map[string]string)
	}
	languageServerClassFiles.uris[name] = uri
	return filepath.FromSlash(name), true
}

func languageServerClassFileURI(name string) (string, bool) {
	languageServerClassFiles.Lock()
	defer languageServerClassFiles.Unlock()
	uri, ok := languageServerClassFiles.uris[filepath.ToSlash(name)]
	return uri, ok
}

// requestClassFileDocument fills a document with a library class's source.
func (a *app) requestClassFileDocument(document *codeDocument, uri string) {
	invalidateCodeBlame(document)
	document.generation++
	token := document.generation
	document.loading, document.loadError = true, ""
	finish := func(raw json.RawMessage, err error) bool {
		if a.code.documents[document.path] != document || token != document.generation {
			return false
		}
		document.loading = false
		var text string
		if err == nil && (json.Unmarshal(raw, &text) != nil || text == "") {
			err = errors.New("the Java language server has no source for this class")
		}
		if err != nil {
			document.loadError = safeError(err)
			return a.codeDocumentShown(document)
		}
		document.readOnly, document.state.ReadOnly = true, true
		document.state.Buffer.Reset(text)
		document.state.Buffer.SetLanguage(editor.LanguageFor(document.path))
		document.loaded = true
		a.configureGoLanguageDocument(document)
		a.revealCodeLine(document)
		a.trimCodePreviewCache()
		return a.codeDocumentShown(document)
	}
	server := a.lsp.additional["java"]
	if server == nil || server.connection == nil {
		finish(nil, errors.New("the Java language server is not running"))
		return
	}
	// The library's sources may have to be downloaded first.
	requestLanguageServerWithin(server.connection, time.Minute, "java/classFileContents", languageServerTextDocument{URI: uri}, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool { return finish(raw, err) })
	})
}
