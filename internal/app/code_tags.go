package app

import (
	"regexp"
	"strings"

	"github.com/FleetingEcho/flit"
)

// codeTag is a marker comments use to flag code, with what it means.
type codeTag struct{ name, meaning string }

var codeTags = []codeTag{
	{"TODO", "Something that needs to be done"},
	{"FIXME", "A known issue that needs fixing"},
	{"BUG", "A known bug"},
	{"HACK", "A temporary or inelegant workaround"},
	{"XXX", "Problematic code requiring attention"},
	{"NOTE", "Important information"},
	{"OPTIMIZE", "Code that needs performance improvements"},
	{"REFACTOR", "Code that needs restructuring"},
	{"REVIEW", "Code that needs further review"},
	{"DEPRECATED", "Code that should no longer be used"},
	{"WARNING", "Potential risks or unexpected behavior"},
	{"IDEA", "A potential future improvement"},
}

// codeTagChoices are the menu's entries: every tag first, then one for each.
func codeTagChoices() []string {
	choices := []string{"All tags"}
	for _, tag := range codeTags {
		choices = append(choices, tag.name+" — "+tag.meaning)
	}
	return choices
}

// codeTagAlternatives is the regular expression for one tag, or any of them
// when name is empty or unknown.
func codeTagAlternatives(name string) string {
	for _, tag := range codeTags {
		if tag.name == name {
			return tag.name
		}
	}
	names := make([]string, len(codeTags))
	for i, tag := range codeTags {
		names[i] = tag.name
	}
	return strings.Join(names, "|")
}

// codeTagSearchOptions turns the search panel's options into a search for the
// tag's lines. Without a query that is every line carrying the tag; with one,
// the lines that carry the tag and match the query, in either order. The
// pattern is a regular expression, which Go can only match as an alternation
// of the two orders.
func codeTagSearchOptions(base flit.Options, tag string) flit.Options {
	marker := `\b(?:` + codeTagAlternatives(tag) + `)\b`
	pattern := marker
	if query := strings.TrimSpace(base.Query); query != "" {
		if !base.RegularExpr {
			query = regexp.QuoteMeta(query)
		}
		if base.WholeWord {
			query = `\b(?:` + query + `)\b`
		}
		if !base.CaseSensitive {
			query = `(?i:` + query + `)`
		} else {
			query = `(?:` + query + `)`
		}
		pattern = marker + `.*` + query + `|` + query + `.*` + marker
	}
	base.Query, base.RegularExpr, base.CaseSensitive, base.WholeWord = pattern, true, true, false
	base.IndexDirectory = ""
	return base
}
