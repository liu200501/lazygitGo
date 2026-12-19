package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// homeBlankClick focuses the recent-folder search by choosing a keyboard
// starting point on plain space, not by clicking the field itself.
func homeBlankClick(t *testing.T, tt *ui.Tester) {
	t.Helper()
	search, ok := tt.Find("Search recent folders")
	if !ok {
		t.Fatalf("no recent-folder search: %q", tt.Texts())
	}
	at := ui.Point{X: search.X + search.W/2, Y: search.Y - 10}
	if at.Y >= search.Y {
		t.Fatalf("point is not above the search field: point=%+v search=%+v", at, search)
	}
	tt.ClickAt(at)
	redraw()
	tt.Frame()
}

// Clicking empty space on Home must not make the following ? disappear into
// the text field that only received focus as a keyboard starting point.
func TestQuestionMarkAfterBlankHomeClickOpensShortcutHelp(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/first", Branch: "main"},
		recentRepository{Path: "/work/second", Branch: "topic"},
	)
	homeBlankClick(t, tt)
	if !a.textFocused() {
		t.Fatal("the blank click did not exercise a text-taking keyboard starting point")
	}
	tt.Key(ui.Shift, ui.KeySlash)
	redraw()
	tt.Frame()
	if !a.keybindingsOpen {
		t.Fatal("? after clicking empty Home space did not open the shortcut help")
	}
	if a.recentFilter != "" {
		t.Fatalf("? was also typed into the recent-folder search: %q", a.recentFilter)
	}
}

// Once the user actually types, the field owns ? again: the blank-click
// exception must not take a filter's text away.
func TestQuestionMarkAfterBlankHomeClickThenTypingStaysInSearch(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/first", Branch: "main"},
		recentRepository{Path: "/work/second", Branch: "topic"},
	)
	homeBlankClick(t, tt)
	tt.Type("a")
	redraw()
	tt.Frame()
	tt.Key(ui.Shift, ui.KeySlash)
	tt.Type("?")
	redraw()
	tt.Frame()
	if a.keybindingsOpen || a.recentFilter != "a?" {
		t.Fatalf("? after typing was not ordinary search text: open=%v filter=%q", a.keybindingsOpen, a.recentFilter)
	}
}

// Clicking the search field itself is an explicit choice to type, so ? stays
// text there even before anything has been entered.
func TestQuestionMarkClickedHomeSearchStaysText(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/first", Branch: "main"},
	)
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("?")
	redraw()
	tt.Frame()
	if a.keybindingsOpen || a.recentFilter != "?" {
		t.Fatalf("? in the clicked search field was not text: open=%v filter=%q", a.keybindingsOpen, a.recentFilter)
	}
}
