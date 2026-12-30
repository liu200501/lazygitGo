package app

import (
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestCodeTagSearchMatchesTagsAndTheQuery(t *testing.T) {
	line := func(options flit.Options, text string) bool {
		expr, err := options.RegularExpression()
		if err != nil {
			t.Fatalf("pattern %q: %v", options.Query, err)
		}
		return expr.MatchString(text)
	}
	any := codeTagSearchOptions(flit.Options{}, "")
	if !line(any, "// TODO: tidy this") || !line(any, "# FIXME later") || line(any, "// todo lowercase is prose") || line(any, "TODOS everywhere") {
		t.Fatal("all tags should match whole upper-case tag words only")
	}
	fix := codeTagSearchOptions(flit.Options{}, "FIXME")
	if line(fix, "// TODO: tidy this") || !line(fix, "// FIXME: broken") {
		t.Fatal("a chosen tag should match only itself")
	}
	narrowed := codeTagSearchOptions(flit.Options{Query: "parser (v2)"}, "")
	if !line(narrowed, "// TODO rewrite the Parser (v2)") || !line(narrowed, "parser (v2) // NOTE: old") || line(narrowed, "// TODO something else") || line(narrowed, "the parser (v2) alone") {
		t.Fatal("a query should narrow to tag lines that contain it, in either order, literally")
	}
}

func TestFindBookmarkLineReportsAReplacedFile(t *testing.T) {
	lines := []string{"one", "two", "three"}
	line := func(i int) string { return lines[i] }
	if got, found := findBookmarkLine(line, 3, codeBookmark{Line: 0, Text: "three"}); got != 2 || !found {
		t.Fatalf("moved line = %d, %v", got, found)
	}
	if _, found := findBookmarkLine(line, 3, codeBookmark{Line: 1, Text: "gone"}); found {
		t.Fatal("a line that no longer exists should not be found")
	}
}
