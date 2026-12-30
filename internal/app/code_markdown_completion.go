package app

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// markdownCompleters are the lists of the Markdown editor: "[[" links to
// another Markdown file of the repository, "@" names a person or a day. What
// they search is gathered as a list opens, not at every key.
func (a *app) markdownCompleters(document *codeDocument, state *codeMarkdownEditor) []mdeditor.Completer {
	var notes []string
	var people []markdownPerson
	completers := []mdeditor.Completer{{
		Triggers: []string{"@", "＠"}, Label: tr("Mentions"),
		Find: func(query string) []mdeditor.Completion {
			if query == "" || people == nil {
				people = markdownPeople(state.doc.Rich().Text().String(), a.snapshot.Commits)
			}
			return markdownMentions(people, query, time.Now())
		},
	}}
	if document.diskPath != "" {
		// A file from elsewhere has no part in the repository's links.
		return completers
	}
	return append(completers, mdeditor.Completer{
		Triggers: []string{"[[", "【【"}, Label: tr("Markdown files"),
		Find: func(query string) []mdeditor.Completion {
			if query == "" || notes == nil {
				notes = markdownNotes(a.code.files)
			}
			return findMarkdownNotes(notes, document.path, query)
		},
	})
}

// openMarkdownWikiLink opens the file that [[name]] means in document, or is
// nil where such a link leads nowhere.
func (a *app) openMarkdownWikiLink(document *codeDocument) func(string) {
	if document.diskPath != "" {
		return nil
	}
	return func(name string) {
		if file, ok := markdownNoteNamed(markdownNotes(a.code.files), document.path, name); ok {
			a.openPinnedCodeFile(file, 0)
			return
		}
		a.notify("error", "Could not show the file", trf("No Markdown file is called %s", name))
	}
}

// markdownNotes are the Markdown files a [[link]] can be written to.
func markdownNotes(files []string) []string {
	var notes []string
	for _, file := range files {
		if isMarkdownDocument(file) && !strings.ContainsAny(file, "[]|#") {
			notes = append(notes, file)
		}
	}
	return notes
}

func markdownNoteName(file string) string { return strings.TrimSuffix(file, path.Ext(file)) }

// findMarkdownNotes returns the files whose path holds query: those whose name
// starts with it first, and of these the ones beside the document at from. A
// name that several files have is written with its folder, from the root.
func findMarkdownNotes(notes []string, from, query string) []mdeditor.Completion {
	query = strings.ToLower(strings.TrimSpace(query))
	names, paths := map[string]int{}, map[string]int{}
	for _, file := range notes {
		name := strings.ToLower(markdownNoteName(file))
		paths[name]++
		names[path.Base(name)]++
	}
	var ranked [4][]mdeditor.Completion
	for _, file := range notes {
		if file == from {
			continue
		}
		name := markdownNoteName(file)
		title := path.Base(name)
		rank := 3
		switch at := strings.Index(strings.ToLower(title), query); {
		case at == 0 && path.Dir(file) == path.Dir(from):
			rank = 0
		case at == 0:
			rank = 1
		case at > 0:
			rank = 2
		case !strings.Contains(strings.ToLower(name), query):
			continue
		}
		target := title
		if paths[strings.ToLower(name)] > 1 {
			target = file
		} else if names[strings.ToLower(title)] > 1 {
			target = name
		}
		found := mdeditor.Completion{Title: title, Link: richtext.WikiLink(target)}
		if dir := path.Dir(file); dir != "." {
			found.Subtitle = dir
		}
		ranked[rank] = append(ranked[rank], found)
	}
	return slices.Concat(ranked[:]...)
}

// markdownNoteNamed returns the file that [[name]] means in the document at
// from: the one at that path, or else one of that name, the nearest first.
func markdownNoteNamed(notes []string, from, name string) (string, bool) {
	name, _, _ = strings.Cut(name, "#")
	name = strings.TrimPrefix(strings.TrimSpace(strings.ReplaceAll(name, `\`, "/")), "/")
	if name == "" {
		return "", false
	}
	beside := path.Join(path.Dir(from), name)
	for _, is := range []func(file string) bool{
		func(file string) bool { return strings.EqualFold(file, name) },
		func(file string) bool { return strings.EqualFold(markdownNoteName(file), name) },
		func(file string) bool {
			return strings.EqualFold(file, beside) || strings.EqualFold(markdownNoteName(file), beside)
		},
		func(file string) bool {
			base := path.Base(file)
			return strings.EqualFold(base, name) || strings.EqualFold(markdownNoteName(base), name)
		},
	} {
		if i := slices.IndexFunc(notes, is); i >= 0 {
			return notes[i], true
		}
	}
	return "", false
}

// markdownPerson is who "@" names: login is the account that a mention
// reaches, empty when only the name is known.
type markdownPerson struct{ login, name string }

var (
	markdownMention = regexp.MustCompile(`(?:^|[^A-Za-z0-9@])@([\p{L}\p{N}_][\p{L}\p{N}_-]*)`)
	// markdownLoginEmail is the address GitHub gives an account that hides its
	// own, the one place where a commit names the account.
	markdownLoginEmail = regexp.MustCompile(`^(?:\d+\+)?([A-Za-z0-9-]+)@users\.noreply\.github\.com$`)
)

// markdownPeople are those text mentions already, then the authors of commits,
// each once.
func markdownPeople(text string, commits []repository.Commit) []markdownPerson {
	people := []markdownPerson{}
	seen := map[string]bool{}
	add := func(person markdownPerson) {
		key := strings.ToLower("@" + person.login)
		if person.login == "" {
			key = strings.ToLower(person.name)
		}
		if !seen[key] {
			seen[key] = true
			people = append(people, person)
		}
	}
	names := map[string]string{} // of the accounts, by login
	known := map[string]bool{}   // names that have an account
	logins := make([]string, len(commits))
	for i, commit := range commits {
		if match := markdownLoginEmail.FindStringSubmatch(commit.AuthorEmail); match != nil {
			logins[i] = match[1]
			if key := strings.ToLower(match[1]); names[key] == "" {
				names[key] = commit.AuthorName
			}
			known[strings.ToLower(commit.AuthorName)] = true
		}
	}
	for _, match := range markdownMention.FindAllStringSubmatchIndex(text, -1) {
		// @scope/package is no person.
		if strings.HasPrefix(text[match[3]:], "/") {
			continue
		}
		login := text[match[2]:match[3]]
		add(markdownPerson{login, names[strings.ToLower(login)]})
	}
	for i, commit := range commits {
		switch {
		case commit.AuthorName == "" || strings.HasSuffix(commit.AuthorName, "[bot]"):
		case logins[i] != "":
			add(markdownPerson{logins[i], commit.AuthorName})
		case !known[strings.ToLower(commit.AuthorName)]:
			add(markdownPerson{name: commit.AuthorName})
		}
	}
	return people
}

// markdownMentions returns the people and the days that query finds. A person
// without a known account is written by name alone: an "@" before it would
// mention whoever has that account.
func markdownMentions(people []markdownPerson, query string, now time.Time) (found []mdeditor.Completion) {
	query = strings.ToLower(query)
	starts := func(words ...string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(strings.ToLower(word), query) })
	}
	for _, person := range people {
		if strings.EqualFold(person.login, query) && person.name == "" || !starts(append(strings.Fields(person.name), person.name, person.login)...) {
			continue
		}
		if person.login == "" {
			found = append(found, mdeditor.Completion{Title: person.name, Text: person.name + " "})
			continue
		}
		found = append(found, mdeditor.Completion{Title: "@" + person.login, Subtitle: person.name, Text: "@" + person.login + " "})
	}
	days := []struct {
		label, pinyin string
		add           int
	}{{"Today", "jt jintian", 0}, {"Tomorrow", "mt mingtian", 1}, {"Yesterday", "zt zuotian", -1}}
	for _, day := range days {
		words := []string{day.label, tr(day.label)}
		if strings.HasPrefix(currentLanguage, "zh") {
			words = append(words, strings.Fields(day.pinyin)...)
		}
		if starts(words...) {
			date := now.AddDate(0, 0, day.add).Format(time.DateOnly)
			found = append(found, mdeditor.Completion{Title: tr(day.label), Subtitle: date, Text: date})
		}
	}
	return found
}
