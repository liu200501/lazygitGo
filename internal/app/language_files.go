package app

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The languages dialog tells what the source of the checked-out commit is made
// of: which folders and files, in which language, and how much of it is tests.
// Nothing is read until it opens. One read then holds every file, and what is
// searched and chosen is counted from that, without asking Git again.

type sourceFilesSession interface {
	SourceFiles(ctx context.Context, known string) (repository.SourceFiles, bool, error)
}

// What the amounts are counted in, which files count, and what is listed.
const (
	measureLines = iota
	measureSize
	measureFiles
)

const (
	testsCounted = iota
	testsLeftOut
	testsAlone
)

const (
	listFolders = iota
	listFiles
)

// languageCountInline is how many files are counted at once, as a letter is
// typed. More are counted in the background, so typing never waits.
const languageCountInline = 20_000

// languageAmount is how much source something holds.
type languageAmount struct {
	Lines, Files int
	Bytes        int64
}

func (n *languageAmount) add(file *repository.SourceFile) {
	n.Lines += file.Lines
	n.Bytes += file.Bytes
	n.Files++
}

func (n languageAmount) in(measure int) int64 {
	switch measure {
	case measureSize:
		return n.Bytes
	case measureFiles:
		return int64(n.Files)
	}
	return int64(n.Lines)
}

// languageCount is one language with what it holds.
type languageCount struct {
	Name string
	languageAmount
}

// languageEntry is a listed folder or file.
type languageEntry struct {
	// Path is from the repository's root, without a slash at the end; Name is
	// what is left of it in the folder shown.
	Path, Name string
	Folder     bool
	languageAmount
	// Language is that of a file, Languages are those of a folder, the most
	// first.
	Language  string
	Languages []languageCount
}

// sourceIndex is a finished read, with what searching it needs.
type sourceIndex struct {
	repository.SourceFiles
	// lower are the paths in lower case, which share the memory of those that
	// already are.
	lower []string
}

func newSourceIndex(files repository.SourceFiles) *sourceIndex {
	index := &sourceIndex{SourceFiles: files, lower: make([]string, len(files.Files))}
	for i := range files.Files {
		index.lower[i] = strings.ToLower(files.Files[i].Path)
	}
	return index
}

// languageQuery is what the dialog is asked for.
type languageQuery struct {
	filter         string
	languages      map[string]bool
	measure, tests int
	list           int
	folder         string
}

// languageAnswer is what it shows for that.
type languageAnswer struct {
	// Languages are counted without regard to the ones chosen, so the others
	// can still be picked by what they hold.
	Languages []languageCount
	Scope     languageAmount
	// Total and Entries are of the chosen languages.
	Total   languageAmount
	Entries []languageEntry
}

// answer counts the files a query asks for.
func (index *sourceIndex) answer(query languageQuery) languageAnswer {
	words := strings.Fields(strings.ReplaceAll(strings.ToLower(query.filter), `\`, "/"))
	prefix := ""
	if query.folder != "" {
		prefix = query.folder + "/"
	}
	var languages [256]languageAmount
	var chosen [256]bool
	for i, name := range index.Languages {
		chosen[i] = len(query.languages) == 0 || query.languages[name]
	}
	type group struct {
		entry     languageEntry
		languages map[uint8]languageAmount
	}
	folders := map[string]*group{}
	var answer languageAnswer
next:
	for i := range index.Files {
		file := &index.Files[i]
		if file.Test && query.tests == testsLeftOut || !file.Test && query.tests == testsAlone || !strings.HasPrefix(file.Path, prefix) {
			continue
		}
		for _, word := range words {
			if !strings.Contains(index.lower[i], word) {
				continue next
			}
		}
		languages[file.Language].add(file)
		answer.Scope.add(file)
		if !chosen[file.Language] {
			continue
		}
		answer.Total.add(file)
		name := file.Path[len(prefix):]
		if folder, _, inside := strings.Cut(name, "/"); inside && query.list == listFolders {
			found := folders[folder]
			if found == nil {
				found = &group{entry: languageEntry{Path: prefix + folder, Name: folder, Folder: true}, languages: map[uint8]languageAmount{}}
				folders[folder] = found
			}
			found.entry.add(file)
			part := found.languages[file.Language]
			part.add(file)
			found.languages[file.Language] = part
			continue
		}
		entry := languageEntry{Path: file.Path, Name: name, Language: index.Languages[file.Language]}
		entry.add(file)
		answer.Entries = append(answer.Entries, entry)
	}
	bySize := func(a, b languageCount) int {
		return cmp.Or(cmp.Compare(b.in(query.measure), a.in(query.measure)), cmp.Compare(a.Name, b.Name))
	}
	for i, name := range index.Languages {
		if languages[i].Files > 0 {
			answer.Languages = append(answer.Languages, languageCount{name, languages[i]})
		}
	}
	slices.SortFunc(answer.Languages, bySize)
	for _, folder := range folders {
		for number, amount := range folder.languages {
			folder.entry.Languages = append(folder.entry.Languages, languageCount{index.Languages[number], amount})
		}
		slices.SortFunc(folder.entry.Languages, bySize)
		answer.Entries = append(answer.Entries, folder.entry)
	}
	// Every file is one file: their lines tell them apart instead.
	measure := query.measure
	if measure == measureFiles && query.list == listFiles {
		measure = measureLines
	}
	slices.SortFunc(answer.Entries, func(a, b languageEntry) int {
		return cmp.Or(cmp.Compare(b.in(measure), a.in(measure)), cmp.Compare(a.Path, b.Path))
	})
	return answer
}

// languageFilesState is the dialog. What is counted, and in what, is kept when it
// is opened again; what was searched is not.
type languageFilesState struct {
	open    bool
	query   languageQuery
	index   *sourceIndex
	answer  languageAnswer
	loading bool
	err     string
	cancel  context.CancelFunc
	// generation is the repository index is of.
	generation uint64
	// token is the read, counted the count that is waited for; shown changes
	// with every answer, languages only with what the list of them says.
	token, counted, shown, languages uint64
}

// openLanguageFiles opens the dialog, for one language when it is given.
func (a *app) openLanguageFiles(language string) {
	state := &a.languageFiles
	state.open, state.err = true, ""
	state.query.filter, state.query.folder, state.query.languages = "", "", map[string]bool{}
	if language != "" {
		state.query.languages[language] = true
	}
	if state.generation != a.generation {
		state.index = nil
	}
	a.countLanguageFiles()
	a.readLanguageFiles()
}

func (a *app) closeLanguageFiles() {
	state := &a.languageFiles
	state.open, state.loading = false, false
	state.token++
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
}

// releaseLanguageFiles forgets what was read, once the app's tab is hidden.
func (a *app) releaseLanguageFiles() {
	if state := &a.languageFiles; !state.open {
		state.counted++
		state.index, state.answer = nil, languageAnswer{}
	}
}

// readLanguageFiles reads the files, unless those held are still HEAD's.
func (a *app) readLanguageFiles() {
	state := &a.languageFiles
	session, ok := a.session.(sourceFilesSession)
	if !ok {
		return
	}
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel, state.loading = cancel, true
	state.token++
	token, generation, known := state.token, a.generation, ""
	if state.index != nil {
		known = state.index.Tree
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		files, same, err := session.SourceFiles(ctx, known)
		var index *sourceIndex
		if err == nil && !same {
			index = newSourceIndex(files)
		}
		a.update(func() {
			if state.token != token || a.generation != generation {
				return
			}
			state.loading, state.cancel = false, nil
			switch {
			case err != nil:
				state.err = safeError(err)
			case !same:
				state.index, state.generation = index, generation
				a.countLanguageFiles()
			}
		})
	}()
}

// languageMeasure is what the amounts are counted in: sizes, where the lines
// could not be read.
func (a *app) languageMeasure() int {
	state := &a.languageFiles
	if state.query.measure == measureLines && state.index != nil && state.index.LinesError != nil {
		return measureSize
	}
	return state.query.measure
}

// countLanguageFiles answers the query as it now is.
func (a *app) countLanguageFiles() {
	state := &a.languageFiles
	state.counted++
	index, counted := state.index, state.counted
	if index == nil {
		a.showLanguageAnswer(languageAnswer{})
		return
	}
	query := state.query
	query.measure = a.languageMeasure()
	query.languages = maps.Clone(query.languages)
	if len(index.Files) <= languageCountInline {
		a.showLanguageAnswer(index.answer(query))
		return
	}
	go func() {
		defer a.recoverBackground()
		answer := index.answer(query)
		a.update(func() {
			if state.counted == counted {
				a.showLanguageAnswer(answer)
			}
		})
	}()
}

func (a *app) showLanguageAnswer(answer languageAnswer) {
	state := &a.languageFiles
	if !slices.Equal(state.answer.Languages, answer.Languages) {
		state.languages++
	}
	state.answer = answer
	state.shown++
}

// askLanguageFiles changes the query, and counts anew.
func (a *app) askLanguageFiles(change func(query *languageQuery)) {
	change(&a.languageFiles.query)
	a.countLanguageFiles()
}

func (a *app) toggleLanguageFilter(name string) {
	a.askLanguageFiles(func(query *languageQuery) {
		if query.languages[name] {
			delete(query.languages, name)
		} else {
			query.languages[name] = true
		}
	})
}

// openLanguageEntry goes into a folder, or opens a file in the Editor.
func (a *app) openLanguageEntry(entry languageEntry) {
	if entry.Folder {
		a.askLanguageFiles(func(query *languageQuery) { query.folder = entry.Path })
		return
	}
	a.closeLanguageFiles()
	a.setWorkspaceTab(sectionCode)
	a.openCodeFile(entry.Path, 0)
}
