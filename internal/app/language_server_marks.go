package app

import (
	"encoding/json"
	"regexp"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	languageHighlightMethod = "textDocument/documentHighlight"
	languageLinkedMethod    = "textDocument/linkedEditingRange"
	// maxLanguageHighlights keeps a name used everywhere in a huge file cheap
	// to draw.
	maxLanguageHighlights  = 2000
	languageHighlightWrite = 3
)

// languageLinkedRanges are places of the text that change together, as the
// names of a tag's start and end, in the text at version.
type languageLinkedRanges struct {
	version uint64
	ranges  []editor.Range
	word    *regexp.Regexp
}

// languageLinkedWord is what may be typed in linked places when the server
// does not say: what can be of a tag's name.
var languageLinkedWord = regexp.MustCompile(`^[^\s<>/"'=]*$`)

func (l *languageLinkedRanges) at(offset int) int {
	return slices.IndexFunc(l.ranges, func(r editor.Range) bool { return r.Start <= offset && offset <= r.End })
}

// setLanguageHighlights shows the places of the symbol at the caret, in every
// column the file is in. Without any, the editor lights the same word itself.
func setLanguageHighlights(document *codeDocument, highlights []editor.TextBackground) {
	if len(highlights) == 0 && len(document.languageHighlights) == 0 {
		return
	}
	document.languageHighlights = highlights
	set := func(state *editor.State) {
		if state != nil {
			state.TextBackgrounds, state.NoWordOccurrences = highlights, len(highlights) > 0
			state.Refresh()
		}
	}
	set(document.state)
	for _, view := range document.views {
		if view != document.state {
			set(view)
		}
	}
}

func parseLanguageHighlights(raw json.RawMessage, text string, theme *editor.Theme) []editor.TextBackground {
	var values []struct {
		Range languageServerRange `json:"range"`
		Kind  int                 `json:"kind"`
	}
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	read, write := style.RGBA(128, 128, 128, 0.22), style.RGBA(224, 160, 40, 0.28)
	if theme != nil {
		if theme.Info.IsSet() {
			read = theme.Info.Alpha(0.2)
		}
		if theme.Warning.IsSet() {
			write = theme.Warning.Alpha(0.28)
		}
	}
	offsets := indexLanguageServerLines(text)
	var highlights []editor.TextBackground
	for _, value := range values {
		start, okStart := offsets.exactOffsetAt(value.Range.Start)
		end, okEnd := offsets.exactOffsetAt(value.Range.End)
		if !okStart || !okEnd || end <= start || len(highlights) >= maxLanguageHighlights {
			continue
		}
		color := read
		if value.Kind == languageHighlightWrite {
			color = write
		}
		highlights = append(highlights, editor.TextBackground{Start: start, End: end, Color: color})
	}
	return highlights
}

func parseLanguageLinkedRanges(raw json.RawMessage, text string) ([]editor.Range, *regexp.Regexp) {
	var value struct {
		Ranges      []languageServerRange `json:"ranges"`
		WordPattern string                `json:"wordPattern"`
	}
	if json.Unmarshal(raw, &value) != nil || len(value.Ranges) < 2 {
		return nil, nil
	}
	offsets := indexLanguageServerLines(text)
	var ranges []editor.Range
	for _, r := range value.Ranges {
		start, okStart := offsets.exactOffsetAt(r.Start)
		end, okEnd := offsets.exactOffsetAt(r.End)
		if !okStart || !okEnd || end < start {
			return nil, nil
		}
		ranges = append(ranges, editor.Range{Start: start, End: end})
	}
	slices.SortFunc(ranges, func(x, y editor.Range) int { return x.Start - y.Start })
	for i, r := range ranges {
		// They are one name: a server that says otherwise is of another text.
		if i > 0 && r.Start <= ranges[i-1].End || text[r.Start:r.End] != text[ranges[0].Start:ranges[0].End] {
			return nil, nil
		}
	}
	word := languageLinkedWord
	if value.WordPattern != "" {
		// The pattern is one of JavaScript's, most of which Go reads.
		if pattern, err := regexp.Compile("^(?:" + value.WordPattern + ")?$"); err == nil {
			word = pattern
		}
	}
	return ranges, word
}

// requestLanguageMarks asks about the symbol the caret rests on.
func (a *app) requestLanguageMarks(document *codeDocument) {
	if document.state == nil || document.state.Buffer == nil || !document.loaded || isScratchCodePath(document.path) {
		return
	}
	state := document.state
	selections := state.Selections()
	if len(selections) != 1 || !selections[0].Empty() || state.Composing() {
		return
	}
	offset, version := selections[0].Head, state.Buffer.Version()
	ask := func(method string, sequence *uint64, result func(raw json.RawMessage, text string)) {
		if !a.languageServerDocumentFeatureSupported(document, method) {
			return
		}
		text := state.Buffer.String()
		params := languageServerTextPosition{
			TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
			Position:     languageServerPositionAt(text, offset),
		}
		a.languageServerActionRequest(document, sequence, method, params, func(raw json.RawMessage, err error) bool {
			now := document.state.Selection()
			if err == nil && document.state == state && now.Empty() && now.Head == offset {
				result(raw, text)
			}
			return false
		})
	}
	if !slices.ContainsFunc(document.languageHighlights, func(h editor.TextBackground) bool { return h.Start <= offset && offset <= h.End }) {
		ask(languageHighlightMethod, &document.highlightSeq, func(raw json.RawMessage, text string) {
			setLanguageHighlights(document, parseLanguageHighlights(raw, text, state.Theme))
		})
	}
	linked := &document.linked
	if document.readOnly || state.ReadOnly || a.settings.EditorLinkedEditingOff || linked.version == version && linked.at(offset) >= 0 {
		return
	}
	ask(languageLinkedMethod, &document.linkedSeq, func(raw json.RawMessage, text string) {
		ranges, word := parseLanguageLinkedRanges(raw, text)
		document.linked = languageLinkedRanges{version: version, ranges: ranges, word: word}
	})
}

// editLinkedRanges types what was just typed in one of the linked places in
// the others too, in the same step of undo.
func (a *app) editLinkedRanges(document *codeDocument, buffer *editor.Buffer, before, after editor.Snapshot, changes []editor.Change) {
	linked := document.linked
	if len(linked.ranges) == 0 || linked.version != before.Version() {
		return
	}
	document.linked = languageLinkedRanges{}
	// More text follows after an undo or a redo of several edits, which change
	// every place by themselves.
	if len(changes) != 1 || document.state == nil || document.state.Buffer != buffer || document.state.Composing() ||
		buffer.Version() != after.Version() || buffer.CanRedo() || a.settings.EditorLinkedEditingOff {
		return
	}
	change := changes[0]
	at := slices.IndexFunc(linked.ranges, func(r editor.Range) bool { return r.Start <= change.OldStart && change.OldEnd <= r.End })
	if at < 0 {
		return
	}
	delta := (change.NewEnd - change.NewStart) - (change.OldEnd - change.OldStart)
	name := after.Slice(linked.ranges[at].Start, linked.ranges[at].End+delta)
	if !linked.word.MatchString(name) {
		// A space ends the name: what follows is of this tag alone.
		return
	}
	var edits []editor.Edit
	ranges, moved, grown := make([]editor.Range, len(linked.ranges)), 0, 0
	for i, r := range linked.ranges {
		length := r.End - r.Start
		if i != at {
			edits = append(edits, editor.Edit{Start: r.Start + moved, End: r.End + moved, Text: name})
		} else {
			moved = delta
		}
		ranges[i] = editor.Range{Start: r.Start + grown, End: r.Start + grown + len(name)}
		grown += len(name) - length
	}
	buffer.EditJoined(edits...)
	document.linked = languageLinkedRanges{version: buffer.Version(), ranges: ranges, word: linked.word}
}

// followLanguageMarks keeps the marks of the symbol at the caret, and links the
// places that change together.
func (a *app) followLanguageMarks(document *codeDocument, state *editor.State) {
	window := ui.Current()
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	buffer := state.Buffer
	off := buffer.OnEdit(func(before, after editor.Snapshot, changes []editor.Change) {
		a.editLinkedRanges(document, buffer, before, after, changes)
	})
	type place struct {
		version uint64
		caret   editor.Selection
	}
	at := func() place {
		selection := state.Selection()
		return place{state.Buffer.Version(), selection}
	}
	ask := func() {
		stop()
		cancel = window.After(languageTypingIdle, safeEvent0(func() {
			cancel = nil
			if a.code.documents[document.path] == document && document.state == state {
				a.requestLanguageMarks(document)
			}
		}))
	}
	ui.Watch(at, func(now, was place) {
		if document.state != state {
			return
		}
		inside := now.caret.Empty() && slices.ContainsFunc(document.languageHighlights, func(h editor.TextBackground) bool {
			return h.Start <= now.caret.Head && now.caret.Head <= h.End
		})
		if now.version != was.version || !inside {
			// They are of a text or a place left behind.
			setLanguageHighlights(document, nil)
		}
		ask()
	})
	ask()
	ui.OnCleanup(safeEvent0(func() {
		stop()
		off()
	}))
}
