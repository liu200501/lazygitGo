package app

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHomeLayoutSwitchKeepsRecentRowsAndFilter(t *testing.T) {
	firstPath, secondPath := nativePath("/work/first"), nativePath("/work/second")
	firstLabel, secondLabel := "Open "+firstPath, "Open "+secondPath
	a, tt, _ := recentTester(t,
		recentRepository{Path: firstPath, Branch: "main"},
		recentRepository{Path: secondPath, Branch: "topic"},
	)
	path, pathOK := tt.Find("Folder path")
	first, firstOK := tt.Find(firstLabel)
	second, secondOK := tt.Find(secondLabel)
	if !pathOK || !firstOK || !secondOK || path.X >= first.X ||
		first.X != second.X || first.H != recentComfortableRowHeight || first.Y+first.H+recentRowGap != second.Y {
		t.Fatalf("side-by-side layout must have an adjacent list with aligned rows: path=%+v first=%+v second=%+v", path, first, second)
	}

	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("second")
	tt.Frame()
	if err := tt.Click("Stacked layout"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	browse, browseOK := tt.Find("Browse folder")
	second, secondOK = tt.Find(secondLabel)
	if !a.pickerStacked || !browseOK || !secondOK || second.Y <= browse.Y+browse.H ||
		tt.HasText(firstPath) || second.H != recentComfortableRowHeight {
		t.Fatalf("stacked layout must put the filtered list beneath the launcher: browse=%+v second=%+v texts=%q", browse, second, tt.Texts())
	}
	if err := tt.Click("Side-by-side layout"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pickerStacked || tt.HasText(firstPath) {
		t.Fatalf("switching back lost the layout or filter: stacked=%v filter=%q", a.pickerStacked, a.recentFilter)
	}

	tt.Resize(720, 800)
	tt.Frame()
	browse, browseOK = tt.Find("Browse folder")
	second, secondOK = tt.Find(secondLabel)
	if !browseOK || !secondOK || second.Y <= browse.Y+browse.H || a.pickerStacked {
		t.Fatalf("narrow window must stack without changing the layout preference: browse=%+v second=%+v", browse, second)
	}
	tt.Resize(1280, 800)
	tt.Frame()
	second, secondOK = tt.Find(secondLabel)
	if !secondOK || second.H != recentComfortableRowHeight {
		t.Fatalf("widening must restore the preferred layout: second=%+v", second)
	}
}

func TestHomeRecentSelectionUsesThemeText(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			a, tt, _ := recentTester(t, recentRepository{Path: "/work/project", Name: "Sample project"})
			if !dark {
				a.settings.Theme = "System"
				a.changed()
			}
			tt.SetDark(dark)
			tt.Frame()
			if !rectHasColor(tt, "Sample project", themeForSettings(a.settings, dark).Text) {
				t.Fatal("selected project title is missing the theme's foreground color")
			}
		})
	}
}

// The list has room for three rows with fewer than that, takes no more of the
// page, and stays as it is while it is filtered.
func TestHomeRecentPanelKeepsItsHeightWithAnyResultCount(t *testing.T) {
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t,
				recentRepository{Path: "/work/first", EditorOnly: true},
				recentRepository{Path: "/work/second", EditorOnly: true},
			)
			a.pickerStacked = stacked
			a.changed()
			tt.Resize(1024, 940)
			tt.Frame()

			title, titleOK := tt.Find("Recent repositories")
			if !titleOK || !tt.HasText("2 folders") {
				t.Fatalf("the list has no title or count: %q", tt.Texts())
			}
			before := a.homeListRect
			if want := recentMinRowsHeight(recentComfortableRowHeight); before.H < want-2 || before.H > want+2 {
				t.Fatalf("the list is %v tall, want three rows, %v", before.H, want)
			}
			for _, step := range []struct{ query, count string }{{"second", "1 folder"}, {"no matches", "0 folders"}} {
				a.recentFilter = step.query
				a.changed()
				tt.Frame()
				after, ok := tt.Find("Recent repositories")
				if !ok || !tt.HasText(step.count) || after.Y != title.Y || a.homeListRect.H != before.H {
					t.Fatalf("filtering by %q moved the list: title %+v, then %+v", step.query, title, after)
				}
			}
		})
	}
}

// Unfolding More, filtering and the check boxes only change what is under the
// heading: both sides of Home stay where they are.
func TestHomeStaysInPlaceAsMoreUnfolds(t *testing.T) {
	for _, stacked := range []bool{false, true} {
		for _, height := range []float32{600, 800, 1230} {
			t.Run(fmt.Sprintf("stacked=%t/%.0f", stacked, height), func(t *testing.T) {
				var repositories []recentRepository
				for i := range 14 {
					repositories = append(repositories, recentRepository{Path: nativePath(fmt.Sprintf("/work/repository-%02d", i)),
						LastOpened: int64(100 - i), InMore: i >= 2})
				}
				a, tt, _ := recentTester(t, repositories...)
				a.pickerStacked = stacked
				a.changed()
				tt.Resize(1400, height)
				tt.Frame()
				place := func() [3]ui.Rect {
					t.Helper()
					tt.Frame()
					title, ok := tt.Find("Recent repositories")
					clone, other := tt.Find("Clone repository")
					field, third := tt.Find("Folder path")
					if !ok || !other || !third {
						t.Fatal("Home does not show both of its sides")
					}
					return [3]ui.Rect{title, clone, field}
				}
				before, folded := place(), a.homeListRect
				if list := folded; !stacked && list.Y+list.H > height-pickerFooterHeight {
					t.Fatalf("the folded list runs off the page: %v", list)
				}
				for _, step := range []struct {
					name string
					do   func()
				}{
					{"unfolding More", a.toggleRecentMore},
					{"filtering", func() { a.recentFilter = "repository-01" }},
					{"clearing the filter", func() { a.recentFilter = "" }},
					{"the check boxes", a.toggleRecentMulti},
					{"folding More", a.toggleRecentMore},
				} {
					step.do()
					a.changed()
					if after := place(); after != before {
						t.Fatalf("%s moved Home: %v, then %v", step.name, before, after)
					}
					if list := a.homeListRect; !stacked && list.Y+list.H > height-pickerFooterHeight {
						t.Fatalf("after %s the list runs off the page: %v", step.name, list)
					}
					if step.name == "unfolding More" && height == 1230 && a.homeListRect.H <= folded.H {
						t.Fatalf("the unfolded list is no taller: %v, then %v", folded, a.homeListRect)
					}
					if dir := os.Getenv("MYGO_SHOTS"); dir != "" && step.name == "unfolding More" {
						saveScreenshot(t, dir, fmt.Sprintf("more-%t-%.0f", stacked, height), tt)
					}
				}
			})
		}
	}
}

func TestHomeRecentScrollLeavesHeadingInPlace(t *testing.T) {
	repositories := make([]recentRepository, 24)
	for i := range repositories {
		repositories[i] = recentRepository{Path: nativePath(fmt.Sprintf("/work/repository-%02d", i+1))}
	}
	firstLabel := "Open " + repositories[0].Path
	lastLabel := "Open " + repositories[len(repositories)-1].Path
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.pickerStacked = stacked
			a.changed()
			tt.Resize(1024, 940)
			tt.Frame()
			row, rowOK := tt.Find(firstLabel)
			title, titleOK := tt.Find("Recent repositories")
			if !rowOK || !titleOK || title.Y >= row.Y {
				t.Fatalf("missing title or first row: title=%+v row=%+v", title, row)
			}
			tt.Scroll(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}, 0, 3000)
			tt.Advance(time.Second)
			tt.Frame()
			last, lastOK := tt.Find(lastLabel)
			after, _ := tt.Find("Recent repositories")
			if list := a.homeListRect; !lastOK || last.Y < list.Y || last.Y+last.H > list.Y+list.H || title.Y != after.Y {
				t.Fatalf("scroll should reveal the last row under the title: last=%+v list=%+v title before/after=%+v/%+v", last, list, title, after)
			}
		})
	}
}

func TestHomeRecentArrowKeysRevealSelection(t *testing.T) {
	repositories := make([]recentRepository, 12)
	for i := range repositories {
		repositories[i].Path = nativePath(fmt.Sprintf("/work/repository-%02d", i+1))
	}
	firstLabel := "Open " + repositories[0].Path
	lastLabel := "Open " + repositories[len(repositories)-1].Path
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.pickerStacked = stacked
			a.changed()
			tt.Frame()
			if !tt.Focused("Folder path") {
				t.Fatal("the path field should still receive typing by default")
			}
			for range len(repositories) {
				tt.Key(0, ui.KeyDown)
				tt.Frame()
			}
			last, ok := tt.Find(lastLabel)
			list := a.homeListRect
			if a.selectedRecent != 11 || !ok || last.H == 0 || last.Y+last.H > list.Y+list.H+0.5 {
				t.Fatalf("Down did not reveal the last repository: selected=%d last=%+v list=%+v", a.selectedRecent, last, list)
			}
			for range len(repositories) {
				tt.Key(0, ui.KeyUp)
				tt.Frame()
			}
			first, ok := tt.Find(firstLabel)
			if a.selectedRecent != 0 || !ok || first.H == 0 || first.Y < list.Y {
				t.Fatalf("Up did not reveal the first repository: selected=%d first=%+v list=%+v", a.selectedRecent, first, list)
			}
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.path != repositories[1].Path {
				t.Fatalf("Enter opened %q, want %q", a.path, repositories[1].Path)
			}
		})
	}
}

func TestHomeRecentArrowKeysUseFilteredEditorFolders(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/notes-repo"},
		recentRepository{Path: "/work/notes-1", EditorOnly: true},
		recentRepository{Path: "/work/other", EditorOnly: true},
		recentRepository{Path: "/work/notes-2", EditorOnly: true},
	)
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("notes")
	tt.Frame()
	// The repository card matches too and is chosen first; two Downs pass
	// notes-1 and skip "other" on the way to notes-2.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.selectedRecent != 3 || a.recentFilter != "notes" {
		t.Fatalf("Down should skip nonmatching rows: selected=%d filter=%q", a.selectedRecent, a.recentFilter)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.path != "/work/notes-2" {
		t.Fatalf("Enter from the filter opened %q, want /work/notes-2", a.path)
	}
}

func TestHomeLayoutsScreenshot(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to capture the home layouts")
	}
	repositories := make([]recentRepository, 12)
	for i, name := range []string{"core-platform", "lazygitApp", "lazygitgo", "lazygit",
		"design-system", "api-gateway", "desktop-client", "build-tools", "docs", "web-console", "server", "metrics"} {
		repositories[i] = recentRepository{Path: "/work/" + name, Branch: "main", LastOpened: timeNow() - int64(300*(i+1))}
	}
	repositories[0].Pinned = true
	repositories[2].Branch, repositories[2].Worktree, repositories[2].RepositoryPath = "fix/rows", true, "/work/core-platform"
	repositories[3].Path = "ssh://build/work/lazygit"
	repositories[9].LastOpened -= 3 * 86400
	repositories = append(repositories, recentRepository{Path: "/home", EditorOnly: true, LastOpened: timeNow() - 86400})
	cases := []struct {
		name    string
		stacked bool
		compact bool
		editor  bool
		empty   bool
	}{
		{name: "home-stacked", stacked: true},
		{name: "home-side-by-side"},
		{name: "home-compact", compact: true},
		{name: "home-editor", editor: true},
		{name: "home-empty", empty: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.openWorkbenchTab = func() {}
			a.pickerStacked, a.recentCompact = tc.stacked, tc.compact
			if tc.editor {
				a.recentFilter = "/home"
			}
			if tc.empty {
				a.recentRepositories = nil
			}
			a.changed()
			tt.Resize(1024, 940)
			tt.SetDark(true)
			tt.Frame()
			saveScreenshot(t, dir, tc.name, tt)
		})
	}
}
