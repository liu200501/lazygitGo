package app

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/editor"
)

// Files whose language no running server completes are completed from the words
// already written in them and in the open files of their kind.

const (
	// wordCompletionPrefix is how much of a word is typed before the list
	// comes by itself.
	wordCompletionPrefix = 2
	// maxWordCompletionText is how much of a file is read for words, around
	// the caret, and maxWordCompletions how many are offered.
	maxWordCompletionText = 1 << 20
	maxWordCompletions    = 5000
	maxCompletionWord     = 80
)

// codeDocumentIsProse reports whether the file is written rather than
// programmed: a list that Enter takes a word from is in the way there.
func codeDocumentIsProse(document *codeDocument) bool {
	language := document.state.Buffer.Language()
	return language == nil || strings.EqualFold(language.Name, "markdown")
}

// showWordCompletions completes from the words of the open files and the
// user's snippets.
func (a *app) showWordCompletions(document *codeDocument, request editor.CompletionRequest) {
	if document.state == nil || document.state.Buffer == nil {
		return
	}
	document.completionSeq++
	if !request.Explicit && (len([]rune(request.Prefix)) < wordCompletionPrefix || codeDocumentIsProse(document)) {
		return
	}
	part := languageCompletionPart{}
	if !a.settings.EditorWordCompletionOff {
		for _, word := range a.wordCompletions(document, request) {
			part.items = append(part.items, editor.Completion{Label: word, Kind: editor.CompletionText})
			part.entries = append(part.entries, &languageCompletion{insert: word, resolved: true})
		}
	}
	a.addLanguageCompletions(document, request, part)
}

// wordCompletions are the words that begin as the one being typed does, those
// nearest above the caret first.
func (a *app) wordCompletions(document *codeDocument, request editor.CompletionRequest) []string {
	buffer := document.state.Buffer
	start := max(0, request.Offset-len(request.Prefix))
	from := max(0, start-maxWordCompletionText/2)
	to := min(buffer.Len(), request.Offset+maxWordCompletionText/2)
	_, wordEnd := languageServerWordRange(buffer.Slice(request.Offset, min(to, request.Offset+maxCompletionWord)), 0)

	seen := map[string]bool{}
	var words []string
	add := func(text string, backwards bool) {
		found := completionWords(text, request.Prefix)
		if backwards {
			slices.Reverse(found)
		}
		for _, word := range found {
			if len(words) >= maxWordCompletions {
				return
			}
			if !seen[word] {
				seen[word] = true
				words = append(words, word)
			}
		}
	}
	// The word being typed is not one to offer.
	add(buffer.Slice(from, start), true)
	add(buffer.Slice(min(to, request.Offset+wordEnd), to), false)
	extension := filepath.Ext(document.path)
	paths := make([]string, 0, len(a.code.documents))
	for path := range a.code.documents {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		other := a.code.documents[path]
		if other == document || other.binary || other.state == nil || other.state.Buffer == nil ||
			!strings.EqualFold(filepath.Ext(path), extension) {
			continue
		}
		add(other.state.Buffer.Slice(0, min(other.state.Buffer.Len(), maxWordCompletionText/4)), false)
	}
	return words
}

// completionWords are the words of text that begin with prefix, in any case, in
// their order. Numbers are no words.
func completionWords(text, prefix string) []string {
	var words []string
	take := func(word string) {
		if len(word) > len(prefix) && len(word) <= maxCompletionWord && strings.EqualFold(word[:len(prefix)], prefix) &&
			len([]rune(word)) > 2 && !unicode.IsDigit([]rune(word)[0]) {
			words = append(words, word)
		}
	}
	start := -1
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			take(text[start:i])
			start = -1
		}
	}
	if start >= 0 {
		take(text[start:])
	}
	return words
}
