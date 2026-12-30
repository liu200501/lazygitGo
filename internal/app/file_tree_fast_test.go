package app

import (
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// The fast builder must make exactly the rows the general one does, for sorted
// input: folders before files, folded folders hiding what is inside, extra
// (empty) folders among them.
func TestFastFileTreeRowsMatchTheGeneralBuilder(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	names := []string{"a", "b", "ab", "a.c", "a-x", "src", "z", "main.go", "x.txt", "dir", "lib", "A"}
	for round := 0; round < 400; round++ {
		files := map[string]bool{}
		folders := map[string]bool{}
		for i := random.Intn(60); i >= 0; i-- {
			depth := 1 + random.Intn(4)
			parts := make([]string, depth)
			for d := range parts {
				parts[d] = names[random.Intn(len(names))]
			}
			// A name is a folder or a file, never both.
			clash := false
			for d := 1; d < depth; d++ {
				if files[strings.Join(parts[:d], "/")] {
					clash = true
				}
			}
			path := strings.Join(parts, "/")
			if clash || folders[path] {
				continue
			}
			files[path] = true
			for d := 1; d < depth; d++ {
				folders[strings.Join(parts[:d], "/")] = true
			}
		}
		var paths []string
		for path := range files {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		var extra []string
		for i := random.Intn(4); i > 0; i-- {
			name := names[random.Intn(len(names))] + "/" + names[random.Intn(len(names))] + "e"
			if !files[name] && !files[strings.Split(name, "/")[0]] {
				extra = append(extra, name)
			}
		}
		sort.Strings(extra)
		extra = dedupeSorted(extra)
		collapsed := map[string]bool{}
		for directory := range folders {
			if random.Intn(3) == 0 {
				collapsed[fileTreeCollapseKey("scope", directory)] = true
			}
		}
		for _, directory := range extra {
			if random.Intn(3) == 0 {
				collapsed[fileTreeCollapseKey("scope", directory)] = true
			}
		}
		want := buildFileTreeRowsWithDirectories(paths, extra, true, collapsed, "scope")
		got := buildFileTreeRowsFast(paths, extra, false, func(directory string) bool {
			return collapsed[fileTreeCollapseKey("scope", directory)]
		})
		if len(want) == 0 && len(got) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: rows differ\npaths %q\nextra %q\ncollapsed %v\nwant %+v\ngot  %+v", round, paths, extra, collapsed, want, got)
		}
	}
}

func dedupeSorted(values []string) []string {
	var out []string
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}

func TestFastTreeFoldsAChainOfSingleFolders(t *testing.T) {
	paths := []string{"a/b/c/one.go", "a/b/c/two.go", "x/y/z/only.go", "x/y/z/w/deep.go"}
	rows := buildFileTreeRowsFast(paths, nil, true, func(string) bool { return false })
	var names []string
	for _, row := range rows {
		names = append(names, row.name)
	}
	want := []string{"a/b/c", "one.go", "two.go", "x/y/z", "w", "deep.go", "only.go"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("rows = %v, want %v", names, want)
	}
	if rows[0].path != "a/b/c" || rows[1].depth != 1 {
		t.Fatalf("the folded row should stand for the deepest folder: %+v", rows[:2])
	}
}
