package app

import (
	"encoding/json"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// languageServerFileOperationsTimeout is how long a rename waits for a server
// to say which references it would update. A project that is still loading
// can take a while; past this the file is renamed without that help.
const languageServerFileOperationsTimeout = 15 * time.Second

// languageServerFileFilter is one entry of a server's fileOperations filters:
// which renamed paths it wants to hear about.
type languageServerFileFilter struct {
	scheme     string
	glob       *regexp.Regexp
	matches    string // "file", "folder" or "" for both
	ignoreCase bool
}

// languageServerFileOperations is what a server declared for file renames.
type languageServerFileOperations struct {
	willRename, didRename bool
	willFilters           []languageServerFileFilter
	didFilters            []languageServerFileFilter
}

// languageServerRenamedFile is one renamed path, as file URIs.
type languageServerRenamedFile struct {
	OldURI string `json:"oldUri"`
	NewURI string `json:"newUri"`
}

// languageServerFileOperationsFrom reads a server's answer to initialize.
func languageServerFileOperationsFrom(initialized json.RawMessage) languageServerFileOperations {
	var value struct {
		Capabilities struct {
			Workspace struct {
				FileOperations struct {
					WillRename *languageServerFileOperationRegistration `json:"willRename"`
					DidRename  *languageServerFileOperationRegistration `json:"didRename"`
				} `json:"fileOperations"`
			} `json:"workspace"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(initialized, &value) != nil {
		return languageServerFileOperations{}
	}
	operations := value.Capabilities.Workspace.FileOperations
	var result languageServerFileOperations
	if operations.WillRename != nil {
		result.willRename, result.willFilters = true, operations.WillRename.compile()
	}
	if operations.DidRename != nil {
		result.didRename, result.didFilters = true, operations.DidRename.compile()
	}
	return result
}

type languageServerFileOperationRegistration struct {
	Filters []struct {
		Scheme  string `json:"scheme"`
		Pattern struct {
			Glob    string `json:"glob"`
			Matches string `json:"matches"`
			Options struct {
				IgnoreCase bool `json:"ignoreCase"`
			} `json:"options"`
		} `json:"pattern"`
	} `json:"filters"`
}

func (r *languageServerFileOperationRegistration) compile() []languageServerFileFilter {
	filters := make([]languageServerFileFilter, 0, len(r.Filters))
	for _, filter := range r.Filters {
		compiled, err := languageServerGlob(filter.Pattern.Glob, filter.Pattern.Options.IgnoreCase)
		if err != nil {
			continue
		}
		filters = append(filters, languageServerFileFilter{
			scheme: filter.Scheme, glob: compiled, matches: filter.Pattern.Matches, ignoreCase: filter.Pattern.Options.IgnoreCase,
		})
	}
	return filters
}

// languageServerGlob turns an LSP glob pattern (**, *, ?, {a,b}, [abc]) into a
// regular expression over slash-separated absolute paths.
func languageServerGlob(glob string, ignoreCase bool) (*regexp.Regexp, error) {
	var b strings.Builder
	if ignoreCase {
		b.WriteString("(?i)")
	}
	b.WriteString("^")
	braces := 0
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				i++
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '{':
			braces++
			b.WriteString("(?:")
		case '}':
			if braces > 0 {
				braces--
				b.WriteString(")")
			} else {
				b.WriteString(`\}`)
			}
		case ',':
			if braces > 0 {
				b.WriteString("|")
			} else {
				b.WriteString(",")
			}
		case '[':
			end := strings.IndexByte(glob[i:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				break
			}
			class := glob[i+1 : i+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			b.WriteString("[" + class + "]")
			i += end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

// wants reports whether a rename of the file or folder at slash-separated
// absolute path is one the server asked about. A server that gave no filters
// wants every rename.
func languageServerFileOperationWants(filters []languageServerFileFilter, absolutePath string, directory bool) bool {
	if len(filters) == 0 {
		return true
	}
	absolutePath = path.Clean(absolutePath)
	for _, filter := range filters {
		if filter.scheme != "" && filter.scheme != "file" {
			continue
		}
		if filter.matches == "file" && directory || filter.matches == "folder" && !directory {
			continue
		}
		if filter.glob.MatchString(absolutePath) {
			return true
		}
	}
	return false
}

// languageServerFileRenamer is the part of a connection that takes part in
// file renames. A server that does not declare it is never asked.
type languageServerFileRenamer interface {
	WillRenameFiles(files []languageServerRenamedFile, directory bool, result func(json.RawMessage, error))
	DidRenameFiles(files []languageServerRenamedFile, directory bool)
}

// WillRenameFiles asks the server for the edits a rename calls for. The result
// callback gets nil when the server did not ask to be consulted.
func (s *stdioLanguageServer) WillRenameFiles(files []languageServerRenamedFile, directory bool, result func(json.RawMessage, error)) {
	if !s.fileOperations.willRename || !languageServerRenameWanted(s.fileOperations.willFilters, files, directory) {
		result(nil, nil)
		return
	}
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportBackgroundPanic(recovered)
				result(nil, nil)
			}
		}()
		response, err := s.request("workspace/willRenameFiles", map[string]any{"files": files}, languageServerFileOperationsTimeout)
		result(response, err)
	}()
}

// DidRenameFiles tells the server the rename happened.
func (s *stdioLanguageServer) DidRenameFiles(files []languageServerRenamedFile, directory bool) {
	if s.fileOperations.didRename && languageServerRenameWanted(s.fileOperations.didFilters, files, directory) {
		s.notify("workspace/didRenameFiles", map[string]any{"files": files})
	}
}

func languageServerRenameWanted(filters []languageServerFileFilter, files []languageServerRenamedFile, directory bool) bool {
	for _, file := range files {
		if name, ok := languageServerFilePath(file.OldURI); ok &&
			languageServerFileOperationWants(filters, strings.ReplaceAll(name, `\`, "/"), directory) {
			return true
		}
	}
	return false
}

// languageServerRenameParticipants are the running servers that declared they
// take part in file renames. Each one's own filters decide whether a given
// path is of interest to it.
func (a *app) languageServerRenameParticipants() []languageServerFileRenamer {
	var participants []languageServerFileRenamer
	for _, server := range a.lsp.additional {
		if server == nil || server.connection == nil {
			continue
		}
		if renamer, ok := server.connection.(languageServerFileRenamer); ok {
			participants = append(participants, renamer)
		}
	}
	return participants
}

// languageServerRenamedFiles names a rename for the servers.
func (a *app) languageServerRenamedFiles(root, source, destination string) []languageServerRenamedFile {
	return []languageServerRenamedFile{{
		OldURI: languageServerFileURI(filepath.Join(root, filepath.FromSlash(source))),
		NewURI: languageServerFileURI(filepath.Join(root, filepath.FromSlash(destination))),
	}}
}

// updateReferencesForRename asks every participating language server which
// references a rename of source to destination would break, applies what they
// return, and then calls next. The servers get a bounded time: a server that
// is slow, failing or not ready never keeps the file from being renamed. The
// caller renames the file in next, and then tells the servers with
// didRenameFiles.
func (a *app) updateReferencesForRename(participants []languageServerFileRenamer, files []languageServerRenamedFile,
	directory bool, still func() bool, next func()) {
	if len(participants) == 0 {
		next()
		return
	}
	var mu sync.Mutex
	var edits []json.RawMessage
	remaining := len(participants)
	finish := func() {
		a.update(func() {
			if !still() {
				return
			}
			a.applyRenameEdits(edits, next)
		})
	}
	for _, participant := range participants {
		participant.WillRenameFiles(files, directory, func(raw json.RawMessage, err error) {
			mu.Lock()
			if err == nil && len(raw) > 0 && string(raw) != "null" {
				edits = append(edits, raw)
			}
			remaining--
			last := remaining == 0
			mu.Unlock()
			if last {
				finish()
			}
		})
	}
}

// applyRenameEdits applies the servers' edits one after the other, then calls
// next whether or not they all applied, so the rename itself goes ahead.
func (a *app) applyRenameEdits(edits []json.RawMessage, next func()) {
	if len(edits) == 0 {
		next()
		return
	}
	a.applyLanguageServerWorkspaceEdit(edits[0], tr("Updated references"), func(bool) {
		a.applyRenameEdits(edits[1:], next)
	})
}
