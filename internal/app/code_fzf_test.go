package app

import (
	"fmt"
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestRankWorkspaceSearchMatchesOrdersLocationsWithinFileGroups(t *testing.T) {
	matches := []flit.Match{
		{Path: "z-prefix.txt", Line: 1, Column: 8, Text: "prefix-needle suffix"},
		{Path: "a-start.txt", Line: 9, Column: 14, Text: "prefix-prefix-needle"},
		{Path: "a-start.txt", Line: 2, Column: 1, Text: "needle suffix"},
	}
	ranked := flit.Rank(matches, flit.Options{Query: "needle", CaseSensitive: true})
	if len(ranked) != len(matches) {
		t.Fatalf("ranking dropped matches: %+v", ranked)
	}
	if ranked[0].Path != "a-start.txt" || ranked[0].Line != 2 || ranked[1].Path != "a-start.txt" || ranked[2].Path != "z-prefix.txt" {
		t.Fatalf("file and location order = %+v", ranked)
	}
}

func TestRankWorkspaceSearchMatchesPreservesRegexAndZeroWidthResults(t *testing.T) {
	for _, options := range []flit.Options{
		{Query: "ra_(playbook|other)", RegularExpr: true, CaseSensitive: true},
		{Query: "^", RegularExpr: true, CaseSensitive: true},
	} {
		matches := []flit.Match{
			{Path: "second.txt", Line: 2, Column: 1, Text: "ra_other"},
			{Path: "first.txt", Line: 1, Column: 8, Text: "prefix ra_playbook"},
		}
		ranked := flit.Rank(matches, options)
		if len(ranked) != len(matches) {
			t.Fatalf("query %q dropped matches: %+v", options.Query, ranked)
		}
		for index := 1; index < len(ranked); index++ {
			if ranked[index-1].Path == ranked[index].Path && ranked[index].Path != ranked[0].Path {
				t.Fatalf("query %q split a file group: %+v", options.Query, ranked)
			}
		}
	}
}

func BenchmarkFilterCodePathsFzf(b *testing.B) {
	paths := make([]string, 135319)
	for index := range paths {
		paths[index] = fmt.Sprintf("profiles/module-%05d/nested/repository/file.go", index)
	}
	paths[len(paths)-1] = "profiles/web/extended/ra_playbook.go"
	b.ResetTimer()
	for range b.N {
		if got := filterCodePaths(paths, "raplaybook"); len(got) == 0 {
			b.Fatal("large-repository query returned no matches")
		}
	}
}

func TestWorkspaceSearchRanksSourceBeforeDocumentationAndTests(t *testing.T) {
	matches := []flit.Match{
		{Path: "Documentation/ABI/sysfs-bus", Line: 1, Text: "perform a read"},
		{Path: "tests/perform_test.go", Line: 1, Text: "perform"},
		{Path: "docs/guide.md", Line: 3, Text: "perform"},
		{Path: "kernel/deep/nested/dir/core.c", Line: 9, Text: "perform the work"},
		{Path: "main.c", Line: 2, Text: "perform the work"},
		{Path: "src/perform.c", Line: 4, Text: "perform the work"},
	}
	var got []string
	for _, match := range flit.Rank(matches, flit.Options{Query: "perform", CaseSensitive: true}) {
		got = append(got, match.Path)
	}
	want := []string{"src/perform.c", "main.c", "kernel/deep/nested/dir/core.c", "tests/perform_test.go", "Documentation/ABI/sysfs-bus", "docs/guide.md"}
	if len(got) != len(want) {
		t.Fatalf("ranked paths = %v", got)
	}
	for i := range want {
		if got[i] != want[i] && i < 3 {
			t.Fatalf("ranked paths = %v, want source files first like %v", got, want)
		}
	}
	if got[3] == "src/perform.c" || got[0] != "src/perform.c" {
		t.Fatalf("a file named after the query is not first: %v", got)
	}
}
