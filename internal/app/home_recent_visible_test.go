package app

import (
	"fmt"
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The list is as tall as the number of repositories chosen in Settings, and the
// others are reached by scrolling or with the arrows.
func TestRecentListShowsAsManyAsChosen(t *testing.T) {
	recentTestDay(t)
	var repositories []recentRepository
	for i := range 30 {
		repositories = append(repositories, recentRepository{Path: nativePath(fmt.Sprintf("/work/repo%02d", i)), LastOpened: timeNow() - int64(i)})
	}
	repositories = append(repositories, recentRepository{Path: nativePath("/work/hidden"), LastOpened: timeNow() - 99, InMore: true})
	shot := func(tt *ui.Tester, name string) {
		if dir := os.Getenv("RECENT_VISIBLE_SHOTS"); dir != "" {
			f, err := os.Create(dir + "/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows := func(n int, height float32) float32 {
		return float32(n)*height + float32(n-1)*recentRowGap + 2*recentListPadding
	}
	for _, stacked := range []bool{false, true} {
		t.Run(fmt.Sprintf("stacked=%t", stacked), func(t *testing.T) {
			a, tt, _ := recentTester(t, repositories...)
			a.pickerStacked = stacked
			show := func() float32 {
				a.changed()
				tt.Resize(1280, 900)
				for range 3 {
					tt.Frame()
				}
				return a.homeListRect.H
			}
			automatic := show()
			top := a.homeListRect.Y
			if automatic < rows(5, recentComfortableRowHeight) {
				t.Fatalf("the list is %v tall by itself", automatic)
			}
			for _, visible := range []int{1, 2, 4} {
				a.settings.RecentVisible = visible
				if got, want := show(), rows(visible, recentComfortableRowHeight); got < want-1 || got > want+1 {
					t.Errorf("%d in view: the list is %v tall, want %v", visible, got, want)
				}
			}
			a.settings.RecentVisible = 2
			show()
			// The page is centred by the height the list now has.
			if a.homeListRect.Y < top+100 {
				t.Errorf("the list stays at %v, where the tall one was (%v)", a.homeListRect.Y, top)
			}
			shot(tt, fmt.Sprintf("two-%t", stacked))
			for range 12 {
				tt.Key(0, ui.KeyDown)
				tt.Frame()
			}
			tt.Frame()
			row, ok := tt.Find("Open " + repositories[a.selectedRecent].Path)
			if list := a.homeListRect; a.selectedRecent < 5 || !ok || row.Y < list.Y-1 || row.Y+row.H > list.Y+list.H+1 {
				t.Errorf("repository %d is not in view: %+v in %+v", a.selectedRecent, row, a.homeListRect)
			}
			// Nothing found still has room to say so.
			a.recentFilter = "no such folder"
			show()
			if !tt.HasText("No folders match your search") {
				t.Errorf("nothing says that nothing is found: %q", tt.Texts())
			}
			a.recentFilter, a.settings.RecentVisible = "", 0
			if got := show(); got != automatic {
				t.Errorf("back to automatic the list is %v tall, want %v", got, automatic)
			}
		})
	}

	// The More row stays in view where it comes next, folded or not.
	few := append(append([]recentRepository{}, repositories[:2]...), repositories[30])
	a, _, _ := recentTester(t, few...)
	a.settings.RecentVisible = 2
	want := rows(2, recentComfortableRowHeight) + recentRowGap + recentMoreHeight
	for _, open := range []bool{false, true} {
		a.recentMoreOpen = open
		if got := a.recentRowsHeight(recentComfortableRowHeight); got != want {
			t.Errorf("More open %t: %v tall, want %v", open, got, want)
		}
	}
	// The titles of the compact view are not counted as repositories.
	a.recentCompact, a.recentMoreOpen = true, false
	if got, want := a.recentRowsHeight(recentCompactRowHeight), rows(2, recentCompactRowHeight)+recentGroupRowHeight+2*recentRowGap+recentMoreHeight; got != want {
		t.Errorf("compact: %v tall, want %v", got, want)
	}
}

func TestRecentVisibleIsChosenInSettings(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: nativePath("/work/a")})
	a.openSettings()
	a.settingsUI.page = settingsPageBehavior
	a.changed()
	tt.Resize(1280, 900)
	for range 4 {
		tt.Frame()
	}
	if !tt.HasText("Recent repositories in view") || !tt.HasExactText("Auto") {
		t.Fatalf("no such setting: %q", tt.Texts())
	}
	a.settings.RecentVisible = 2
	a.changed()
	tt.Frame()
	if !tt.HasExactText("2") {
		t.Fatalf("the setting does not say 2: %q", tt.Texts())
	}
	if dir := os.Getenv("RECENT_VISIBLE_SHOTS"); dir != "" {
		if f, err := os.Create(dir + "/settings.png"); err == nil {
			defer f.Close()
			_ = png.Encode(f, tt.Image())
		}
	}
	for chosen, want := range map[int]int{-1: 0, 0: 0, 2: 2, 500: mostRecentVisible} {
		if got := normalizeRecentVisible(chosen); got != want {
			t.Errorf("%d gives %d, want %d", chosen, got, want)
		}
	}
}
