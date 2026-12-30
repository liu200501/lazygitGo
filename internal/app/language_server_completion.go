package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A completion can come with edits elsewhere in the file: the import of the
// name it inserts. Some servers send them with the list; others, as TypeScript
// and rust-analyzer, only when asked about one completion
// (completionItem/resolve), which is done as it is chosen in the list.

// maxLanguageCompletionVersions is how many versions of the text a list of
// completions is followed for. It is long closed by then.
const maxLanguageCompletionVersions = 64

// languageCompletion is what the server said about one completion of a list.
type languageCompletion struct {
	raw    json.RawMessage
	insert string // the text it inserts, up to a snippet's first field
	// edits are the edits that go with it, as offsets of the text at version.
	edits    []editor.Edit
	version  uint64
	resolved bool
	server   documentLanguageServer
	// detail and documentation are what the server told when asked about it: a
	// list made anew takes them from here.
	detail, documentation string
}

// languageCompletionPart is what one server answered with, or with no id what
// the app adds itself.
type languageCompletionPart struct {
	id         string
	items      []editor.Completion
	entries    []*languageCompletion
	incomplete bool // the server has more for a longer word
}

// languageCompletions is the list of completions a document was last given.
type languageCompletions struct {
	buffer  *editor.Buffer
	version uint64 // the text's when the server was asked
	start   int    // where the word completed starts in that text
	// items is the slice the editor was given and reads as a completion is
	// inserted, so edits put into it here go in with the completion.
	items   []editor.Completion
	entries []*languageCompletion
	// parts are the servers' answers items is made of. Those to the same
	// request, and to the one that asks again for a longer word, join them.
	parts          []languageCompletionPart
	request, again uint64
	asked          uint64 // the version last asked about
	mapped         uint64 // the version the edits in items are for
	selected       int    // the index in items of the one chosen
	moved          bool   // the user chose another than the first
}

func (l *languageCompletions) incomplete() bool {
	return slices.ContainsFunc(l.parts, func(part languageCompletionPart) bool { return part.incomplete })
}

// mapLanguageServerEdits moves edits of the text at version to where they are
// in buffer now. ok is false when the text they touch was changed since.
func mapLanguageServerEdits(buffer *editor.Buffer, version uint64, edits []editor.Edit) ([]editor.Edit, bool) {
	changes, _, ok := buffer.ChangesSince(version)
	if !ok {
		return nil, false
	}
	return moveLanguageServerEdits(changes, edits)
}

func moveLanguageServerEdits(changes [][]editor.Change, edits []editor.Edit) ([]editor.Edit, bool) {
	moved := slices.Clone(edits)
	for _, group := range changes {
		for i := range moved {
			shift := 0
			for _, change := range group {
				if change.OldStart >= moved[i].End {
					continue
				}
				if change.OldEnd > moved[i].Start {
					return nil, false
				}
				shift += change.NewEnd - change.NewStart - (change.OldEnd - change.OldStart)
			}
			moved[i].Start += shift
			moved[i].End += shift
		}
	}
	return moved, true
}

func codeDocumentIsGo(document *codeDocument) bool {
	return strings.EqualFold(filepath.Ext(document.path), ".go")
}

// showLanguageCompletions shows the completions a server answered with, to a
// request made of text at the buffer's version, together with those of the
// document's other servers.
func (a *app) showLanguageCompletions(document *codeDocument, connection languageServerConnection,
	request editor.CompletionRequest, raw json.RawMessage, text string) bool {
	items, entries, incomplete := parseLanguageServerCompletionList(raw, text)
	part := languageCompletionPart{items: items, incomplete: incomplete, entries: make([]*languageCompletion, len(entries))}
	var server documentLanguageServer
	for _, candidate := range a.documentLanguageServers(document) {
		if candidate.connection == connection {
			server = candidate
		}
	}
	part.id = server.id
	for i := range entries {
		entries[i].version, entries[i].server = document.state.Buffer.Version(), server
		part.entries[i] = &entries[i]
	}
	return a.addLanguageCompletions(document, request, part)
}

func (a *app) addLanguageCompletions(document *codeDocument, request editor.CompletionRequest, part languageCompletionPart) bool {
	if a.workspaceTab != sectionCode || !a.codeInColumn(document) {
		return false
	}
	buffer, sequence := document.state.Buffer, document.completionSeq
	version := buffer.Version()
	list := &languageCompletions{
		buffer: buffer, version: version, asked: version, mapped: version, request: sequence, selected: -1,
		start: max(0, request.Offset-len(request.Prefix)), parts: []languageCompletionPart{part},
	}
	if previous := document.completions; previous != nil && previous.buffer == buffer &&
		(previous.request == sequence || previous.again == sequence) {
		// The user is choosing in the list on screen: a longer one that came
		// meanwhile would take the choice away.
		if previous.moved {
			return false
		}
		for _, other := range previous.parts {
			if other.id != part.id {
				list.parts = append(list.parts, other)
			}
		}
	}
	if !slices.ContainsFunc(list.parts, func(part languageCompletionPart) bool { return part.id == editorSnippetPart }) {
		list.parts = append(list.parts, a.editorSnippetCompletions(document, request))
	}
	order := map[string]int{editorSnippetPart: 1}
	for i, server := range a.documentLanguageServers(document) {
		order[server.id] = i - maxLanguageCompletionVersions
	}
	slices.SortStableFunc(list.parts, func(x, y languageCompletionPart) int { return order[x.id] - order[y.id] })
	// Two servers can know the same name; one server that sends a name twice
	// means two, as from two modules. A snippet of the user's always stays.
	seen := map[[2]string]string{}
	for _, part := range list.parts {
		for i, item := range part.items {
			key := [2]string{item.Label, item.Insert}
			if key[1] == "" {
				key[1] = item.Label
			}
			if from, ok := seen[key]; ok && from != part.id && part.id != editorSnippetPart {
				continue
			}
			seen[key] = part.id
			entry := part.entries[i]
			if item.Detail == "" {
				item.Detail = entry.detail
			}
			if item.Documentation == "" {
				item.Documentation = entry.documentation
			}
			if len(entry.edits) > 0 {
				item.Additional, _ = mapLanguageServerEdits(buffer, entry.version, entry.edits)
			}
			list.items = append(list.items, item)
			list.entries = append(list.entries, entry)
		}
	}
	if len(list.items) == 0 {
		return false
	}
	document.completions = list
	document.state.ShowCompletions(list.start, list.items)
	document.completionRevision().Set(document.completionRevision().Peek() + 1)
	return true
}

func (d *codeDocument) completionRevision() *ui.Signal[int] {
	if d.completionRev == nil {
		d.completionRev = ui.NewSignal(0)
	}
	return d.completionRev
}

// parseLanguageServerCompletionList reads a completion reply to a request made
// of text.
func parseLanguageServerCompletionList(raw json.RawMessage, text string) ([]editor.Completion, []languageCompletion, bool) {
	items := parseLanguageServerCompletions(raw)
	if len(items) == 0 {
		return nil, nil, false
	}
	incomplete := false
	if raw[0] == '{' {
		var list struct {
			Incomplete bool            `json:"isIncomplete"`
			Items      json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(raw, &list)
		incomplete, raw = list.Incomplete, list.Items
	}
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || len(values) != len(items) {
		return items, make([]languageCompletion, len(items)), incomplete
	}
	entries := make([]languageCompletion, len(items))
	lines := indexLanguageServerLines(text)
	for i, value := range values {
		entries[i].raw = value
		insert := items[i].Insert
		if insert == "" {
			insert = items[i].Label
		}
		if items[i].Snippet != nil {
			if at := strings.IndexAny(insert, "$\\\n"); at >= 0 {
				insert = insert[:at]
			}
		}
		entries[i].insert = insert
		if edits := parseLanguageServerCompletionEdits(value, lines); len(edits) > 0 {
			// It may still have more to say of the completion.
			entries[i].edits, entries[i].resolved = edits, items[i].Documentation != ""
			items[i].Additional = edits
		}
	}
	return items, entries, incomplete
}

// parseLanguageServerCompletionEdits returns the additionalTextEdits of a
// completion, none when one of them is not in the text.
func parseLanguageServerCompletionEdits(raw json.RawMessage, lines languageServerLineOffsets) []editor.Edit {
	var value struct {
		Edits []languageServerTextEdit `json:"additionalTextEdits"`
	}
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	edits := make([]editor.Edit, 0, len(value.Edits))
	for _, edit := range value.Edits {
		start, startOK := lines.exactOffsetAt(edit.Range.Start)
		end, endOK := lines.exactOffsetAt(edit.Range.End)
		if !startOK || !endOK || end < start {
			return nil
		}
		edits = append(edits, editor.Edit{Start: start, End: end, Text: edit.NewText})
	}
	return edits
}

// followLanguageCompletions moves the edits of the list on screen along with
// the text typed since, before the editor inserts one.
func (a *app) followLanguageCompletions(document *codeDocument) {
	list := document.completions
	if list == nil || document.state == nil {
		return
	}
	if document.state.Buffer != list.buffer {
		document.completions = nil
		return
	}
	version := list.buffer.Version()
	if version == list.mapped {
		return
	}
	list.mapped = version
	changes, _, ok := list.buffer.ChangesSince(list.version)
	if !ok || len(changes) > maxLanguageCompletionVersions {
		document.completions = nil
		return
	}
	for i := range list.entries {
		if entry := list.entries[i]; len(entry.edits) > 0 {
			// Edits that no longer fit are left out: the name goes in
			// without its import rather than breaking the text.
			list.items[i].Additional, _ = mapLanguageServerEdits(list.buffer, entry.version, entry.edits)
		}
	}
}

// renderLanguageCompletions is the editor's own list, which also asks the
// server about the completion chosen, and again for a longer word when the
// server did not send all it has.
func (a *app) renderLanguageCompletions(panel ui.Element, menu *editor.CompletionMenu, document *codeDocument) {
	ui.Dynamic(func() {
		// The editor builds the list anew as its length or the word changes;
		// another list of the same length is the app's to tell.
		document.completionRevision().Get()
		editor.DefaultCompletions(panel, menu)
	})
	selected := menu.Selected()
	ui.Watch(func() [2]int { return [2]int{selected.Get(), document.completionRevision().Get()} }, func(now, _ [2]int) {
		a.chooseLanguageCompletion(document, menu.Items(), now[0])
	})
	a.requestMoreLanguageCompletions(document, menu.Prefix())
}

// languageCompletionIndex finds which of items the one at index of shown is.
// shown keeps the order of those alike, as one name of two modules.
func languageCompletionIndex(items, shown []editor.Completion, index int) int {
	if index < 0 || index >= len(shown) {
		return -1
	}
	same := func(x, y editor.Completion) bool {
		return x.Label == y.Label && x.FilterText == y.FilterText
	}
	skip := 0
	for _, item := range shown[:index] {
		if same(item, shown[index]) {
			skip++
		}
	}
	for i, item := range items {
		if same(item, shown[index]) {
			if skip == 0 {
				return i
			}
			skip--
		}
	}
	return -1
}

func (a *app) chooseLanguageCompletion(document *codeDocument, shown []editor.Completion, index int) {
	list := document.completions
	if list == nil {
		return
	}
	a.followLanguageCompletions(document)
	list.moved = index > 0
	list.selected = languageCompletionIndex(list.items, shown, index)
	if list.selected >= 0 {
		a.resolveLanguageCompletion(document, list, list.selected)
	}
}

func (a *app) requestMoreLanguageCompletions(document *codeDocument, prefix string) {
	list := document.completions
	if list == nil || !list.incomplete() || document.state == nil || document.state.Buffer != list.buffer {
		return
	}
	version := list.buffer.Version()
	offset, ok := codeLanguageOffset(document)
	if !ok || version == list.asked {
		return
	}
	list.asked = version
	// The servers that sent all they have are not asked again: what they sent
	// stays in the list.
	complete := make(map[string]bool)
	for _, part := range list.parts {
		complete[part.id] = !part.incomplete
	}
	list.again = document.completionSeq + 1
	a.requestLanguageCompletions(document, editor.CompletionRequest{Offset: offset, Prefix: prefix, Version: version}, complete)
}

// requestLanguageCompletions asks the document's servers but those skipped, and
// completes from the words of the open files when none answers completions.
func (a *app) requestLanguageCompletions(document *codeDocument, request editor.CompletionRequest, skip map[string]bool) {
	if _, _, supported := a.documentLanguageServerFor(document, "textDocument/completion"); !supported {
		a.showWordCompletions(document, request)
	} else if codeDocumentIsGo(document) {
		a.requestGoLanguageCompletions(document, request)
	} else {
		a.requestAdditionalLanguageCompletions(document, request, skip)
	}
}

// resolveLanguageCompletion asks the server for the edits and the description
// that go with a completion, once.
func (a *app) resolveLanguageCompletion(document *codeDocument, list *languageCompletions, index int) {
	entry := list.entries[index]
	server := entry.server
	if entry.resolved || len(entry.raw) == 0 || server.connection == nil || !server.valid() {
		return
	}
	if !languageServerAbilitiesOf(server.connection).resolveCompletion {
		// Data is only for the server to know the completion again by, so one
		// that sends some resolves it: rust-analyzer does without saying so.
		var value struct {
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(entry.raw, &value) != nil || !languageServerJSONPresent(value.Data) {
			return
		}
	}
	entry.resolved = true
	// The server answers about the text as it has it now.
	server.sync()
	version, text := list.buffer.Version(), list.buffer.String()
	server.connection.Request("completionItem/resolve", entry.raw, func(raw json.RawMessage, err error) {
		if err != nil {
			return
		}
		edits := parseLanguageServerCompletionEdits(raw, indexLanguageServerLines(text))
		detail, documentation := parseLanguageServerCompletionNotes(raw)
		if len(edits) == 0 && detail == "" && documentation == "" {
			return
		}
		a.updateChanged(func() bool {
			// Another server's answer may have made the list anew since.
			list := document.completions
			if list == nil || document.state == nil || document.state.Buffer != list.buffer ||
				a.code.documents[document.path] != document || document.readOnly {
				return false
			}
			index := slices.Index(list.entries, entry)
			if index < 0 {
				return false
			}
			entry.detail, entry.documentation = detail, documentation
			item, described := &list.items[index], false
			if item.Detail == "" && detail != "" {
				item.Detail, described = detail, true
			}
			if item.Documentation == "" && documentation != "" {
				item.Documentation, described = documentation, true
			}
			if described {
				document.completionRevision().Set(document.completionRevision().Peek() + 1)
			}
			if len(edits) == 0 || len(entry.edits) > 0 {
				return described
			}
			entry.edits, entry.version = edits, version
			mapped, ok := mapLanguageServerEdits(list.buffer, version, edits)
			if !ok {
				return described
			}
			if list.selected == index && list.accepted(index) {
				// Chosen before the answer came: the import follows it.
				document.completions = nil
				document.state.Buffer.Edit(mapped...)
				return true
			}
			item.Additional = mapped
			return described
		})
	})
}

func parseLanguageServerCompletionNotes(raw json.RawMessage) (detail, documentation string) {
	var value struct {
		Detail        string          `json:"detail"`
		Documentation json.RawMessage `json:"documentation"`
	}
	if json.Unmarshal(raw, &value) != nil {
		return "", ""
	}
	return value.Detail, languageServerMarkupText(value.Documentation)
}

// accepted reports whether the completion at index was inserted since the list
// was made: one edit replaced the word, from its start, by the completion's
// text. Typing the same letters does not count.
func (l *languageCompletions) accepted(index int) bool {
	changes, now, ok := l.buffer.ChangesSince(l.version)
	insert := l.entries[index].insert
	if !ok || insert == "" {
		return false
	}
	start := l.start
	for i, group := range changes {
		for _, change := range group {
			if change.OldStart != start || change.OldEnd == change.OldStart && change.NewEnd-change.NewStart < 2 {
				continue
			}
			written, ok := moveLanguageServerEdits(changes[i+1:], []editor.Edit{{Start: change.NewStart, End: change.NewStart + len(insert)}})
			if ok && change.NewEnd-change.NewStart >= len(insert) && written[0].End <= now.Len() &&
				now.Slice(written[0].Start, written[0].End) == insert {
				return true
			}
		}
		moved, ok := moveLanguageServerEdits(changes[i:i+1], []editor.Edit{{Start: start, End: start}})
		if !ok {
			return false
		}
		start = moved[0].Start
	}
	return false
}
