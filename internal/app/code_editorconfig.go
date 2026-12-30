package app

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/editor"
)

// editorConfigSettings are the EditorConfig properties the editor honors for
// one file. A nil or empty field was not set, or was set to "unset".
type editorConfigSettings struct {
	indentStyle                      string // "tab" or "space"
	indentSize                       int    // columns of one level of spaces, 0 when unset
	tabWidth                         int    // columns of a tab, 0 when unset
	endOfLine                        string // "lf", "crlf" or "cr"
	trimTrailing, insertFinalNewline *bool
}

func (s editorConfigSettings) empty() bool { return s == (editorConfigSettings{}) }

type editorConfigSection struct {
	glob       *regexp.Regexp
	properties map[string]string
}

type editorConfigFile struct {
	root     bool
	sections []editorConfigSection
}

// parseEditorConfig reads one .editorconfig. Sections whose pattern is not a
// valid glob are skipped.
func parseEditorConfig(text string) editorConfigFile {
	var file editorConfigFile
	var current *editorConfigSection
	inPreamble := true
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' && strings.HasSuffix(line, "]") {
			inPreamble = false
			glob := line[1 : len(line)-1]
			current = nil
			if expression, ok := editorConfigGlob(glob); ok {
				file.sections = append(file.sections, editorConfigSection{glob: expression, properties: map[string]string{}})
				current = &file.sections[len(file.sections)-1]
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			key, value, ok = strings.Cut(line, ":")
		}
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		switch {
		case inPreamble:
			if key == "root" && strings.EqualFold(value, "true") {
				file.root = true
			}
		case current != nil:
			current.properties[key] = strings.ToLower(value)
		}
	}
	return file
}

// editorConfigGlob compiles a section's pattern. A pattern without a slash
// matches a file name at any depth, one with a slash is relative to the
// directory of the .editorconfig; the result matches "/"-led relative paths.
func editorConfigGlob(glob string) (*regexp.Regexp, bool) {
	if glob == "" {
		return nil, false
	}
	switch {
	case !strings.Contains(glob, "/"):
		glob = "**/" + glob
	case !strings.HasPrefix(glob, "/"):
		glob = "/" + glob
	}
	expression, err := languageServerGlob(glob, false)
	return expression, err == nil
}

// editorConfigFor works out the settings of the file at relative, a
// slash-separated path inside root.
func editorConfigFor(root, relative string) editorConfigSettings {
	return editorConfigFrom(relative, func(dir string) *editorConfigFile {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), ".editorconfig"))
		if err != nil {
			return nil
		}
		file := parseEditorConfig(string(data))
		return &file
	})
}

// editorConfigFrom reads the .editorconfig files from the file's folder up to
// the workspace's, "", the nearest winning, up to one that says root = true.
// Only the workspace is searched. read returns nil for a folder without one.
func editorConfigFrom(relative string, read func(dir string) *editorConfigFile) editorConfigSettings {
	type configFile struct {
		dir  string
		file *editorConfigFile
	}
	var files []configFile
	for dir := relative; dir != ""; {
		if dir = path.Dir(dir); dir == "." || dir == "/" {
			dir = ""
		}
		if file := read(dir); file != nil {
			files = append(files, configFile{dir, file})
			if file.root {
				break
			}
		}
	}
	properties := map[string]string{}
	for i := len(files) - 1; i >= 0; i-- {
		target := "/" + strings.TrimPrefix(strings.TrimPrefix(relative, files[i].dir), "/")
		for _, section := range files[i].file.sections {
			if section.glob.MatchString(target) {
				for key, value := range section.properties {
					properties[key] = value
				}
			}
		}
	}
	return editorConfigFromProperties(properties)
}

func editorConfigFromProperties(properties map[string]string) editorConfigSettings {
	var settings editorConfigSettings
	number := func(value string) int {
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || n > 32 {
			return 0
		}
		return n
	}
	flag := func(value string) *bool {
		switch value {
		case "true":
			v := true
			return &v
		case "false":
			v := false
			return &v
		}
		return nil
	}
	if style := properties["indent_style"]; style == "tab" || style == "space" {
		settings.indentStyle = style
	}
	settings.tabWidth = number(properties["tab_width"])
	if size := properties["indent_size"]; size == "tab" {
		settings.indentSize = settings.tabWidth
	} else {
		settings.indentSize = number(size)
	}
	if eol := properties["end_of_line"]; eol == "lf" || eol == "crlf" || eol == "cr" {
		settings.endOfLine = eol
	}
	settings.trimTrailing = flag(properties["trim_trailing_whitespace"])
	settings.insertFinalNewline = flag(properties["insert_final_newline"])
	// A tab's width defaults to the indent size, and a level of tabs is as
	// wide as the tab.
	if settings.tabWidth == 0 && settings.indentStyle != "space" {
		settings.tabWidth = settings.indentSize
	}
	return settings
}

// documentEditorConfig is the settings of an open file, read once and kept
// until the file is reloaded or an .editorconfig is saved.
func (a *app) documentEditorConfig(document *codeDocument) editorConfigSettings {
	if document == nil || document.editorConfigRead {
		if document != nil {
			return document.editorConfig
		}
		return editorConfigSettings{}
	}
	document.editorConfigRead = true
	document.editorConfig = editorConfigSettings{}
	if isUntitledCodePath(document.path) || isExternalCodePath(document.path) || a.snapshot.Root == "" {
		return document.editorConfig
	}
	if a.location.IsRemote() {
		a.requestRemoteEditorConfig(document)
		return document.editorConfig
	}
	document.editorConfig = editorConfigFor(a.snapshot.Root, document.path)
	return document.editorConfig
}

// requestRemoteEditorConfig reads the settings of a file over SSH. The file has
// none until they come. The folders' files are kept: each costs a round trip.
func (a *app) requestRemoteEditorConfig(document *codeDocument) {
	client, err := a.remoteWorkspaceClient()
	if err != nil || client == nil {
		return
	}
	root, name, generation := a.snapshot.Root, document.path, a.generation
	if a.code.remoteEditorConfigs == nil {
		a.code.remoteEditorConfigs = &sync.Map{}
	}
	known := a.code.remoteEditorConfigs
	go func() {
		defer a.recoverBackground()
		settings := editorConfigFrom(name, func(dir string) *editorConfigFile {
			if file, ok := known.Load(dir); ok {
				return file.(*editorConfigFile)
			}
			var file *editorConfigFile
			data, _, err := readRemoteWorkingFile(client, root, path.Join(dir, ".editorconfig"))
			if err == nil {
				parsed := parseEditorConfig(string(data))
				file = &parsed
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			known.Store(dir, file)
			return file
		})
		a.updateChanged(func() bool {
			// forgetEditorConfigs starts another map.
			if generation != a.generation || a.code.documents[name] != document || a.code.remoteEditorConfigs != known {
				return false
			}
			document.editorConfig = settings
			return !settings.empty()
		})
	}()
}

// forgetEditorConfigs makes every open file read its settings again, after an
// .editorconfig changed.
func (a *app) forgetEditorConfigs() {
	a.code.remoteEditorConfigs = nil
	for _, document := range a.code.documents {
		if document != nil {
			document.editorConfigRead = false
		}
	}
}

// applyEditorConfig sets the editor's indentation as the file's .editorconfig
// says.
func (a *app) applyEditorConfig(document *codeDocument) {
	if document == nil || document.state == nil {
		return
	}
	settings := a.documentEditorConfig(document)
	if settings.empty() {
		return
	}
	switch settings.indentStyle {
	case "tab":
		document.state.Indent = editor.IndentTabs
		if settings.tabWidth > 0 {
			document.state.TabSize = settings.tabWidth
		}
	case "space":
		document.state.Indent = editor.IndentSpaces
		switch {
		case settings.indentSize > 0:
			document.state.TabSize = settings.indentSize
		case settings.tabWidth > 0:
			document.state.TabSize = settings.tabWidth
		}
	default:
		if settings.indentSize > 0 {
			document.state.TabSize = settings.indentSize
		} else if settings.tabWidth > 0 {
			document.state.TabSize = settings.tabWidth
		}
	}
}

// applyEditorConfigOnSave makes the text what the file's .editorconfig asks
// of a saved file: its line endings, no trailing white space, and a final
// newline, or none.
func (a *app) applyEditorConfigOnSave(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	settings := a.documentEditorConfig(document)
	buffer := document.state.Buffer
	if settings.endOfLine != "" {
		ending := map[string]string{"lf": "\n", "crlf": "\r\n", "cr": "\r"}[settings.endOfLine]
		if buffer.MixedLineEndings() || buffer.LineEnding() != ending {
			buffer.SetLineEnding(ending)
		}
	}
	if a.code.autoSaving {
		return
	}
	text := buffer.String()
	var edits []editor.Edit
	if settings.trimTrailing != nil && *settings.trimTrailing {
		offset := 0
		for _, line := range strings.SplitAfter(text, "\n") {
			content := strings.TrimSuffix(line, "\n")
			trimmed := strings.TrimRight(content, " \t")
			if len(trimmed) < len(content) {
				edits = append(edits, editor.Edit{Start: offset + len(trimmed), End: offset + len(content)})
			}
			offset += len(line)
		}
	}
	if settings.insertFinalNewline != nil && text != "" {
		hasFinal := strings.HasSuffix(text, "\n")
		switch {
		case *settings.insertFinalNewline && !hasFinal:
			edits = append(edits, editor.Edit{Start: len(text), End: len(text), Text: "\n"})
		case !*settings.insertFinalNewline && hasFinal:
			edits = append(edits, editor.Edit{Start: len(text) - 1, End: len(text)})
		}
	}
	if len(edits) > 0 {
		buffer.Edit(edits...)
	}
}
