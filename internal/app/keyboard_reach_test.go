package app

import (
	"sort"
	"testing"

	"github.com/egoist/mygo/ui"
)

// reachableControls are the visible, enabled buttons of the page the last frame
// drew, other than the per-row actions inside a list (those are reached through
// their row).
func reachableControls(h *harness, a *app) map[string]int {
	out := map[string]int{}
	for _, info := range h.tester.AccessAll() {
		if info.Role != ui.RoleButton || info.Disabled || !info.Focusable || info.Bounds.W <= 0 || info.Bounds.H <= 0 || info.Name == "" {
			continue
		}
		if a.insideListPane(info.Bounds) {
			continue
		}
		out[info.Name]++
	}
	return out
}

// walkWithKeys visits what forward travel reaches: Tab goes to the next stop
// and Right walks along the row it landed on, never leaving that line.
func walkWithKeys(h *harness, steps int) map[string]bool {
	// A button that cannot take the focus is stepped over a frame at a time.
	frames := func() {
		for i := 0; i < 8; i++ {
			h.refresh()
		}
	}
	seen := map[string]bool{}
	for i := 0; i < steps; i++ {
		h.tester.Key(0, ui.KeyTab)
		frames()
		start, ok := focusedButton(h)
		if !ok {
			continue
		}
		seen[start.Name] = true
		// Right walks exactly the buttons the row holds; past its end it would
		// go on to the next row, which Tab reaches by itself.
		if start.Role != ui.RoleButton && start.HasPopup == ui.PopupNone {
			// Fields, tab strips and choices keep their own arrows.
			continue
		}
		members := 1
		for _, r := range h.app.buttonRows {
			if cx, cy := start.Bounds.X+start.Bounds.W/2, start.Bounds.Y+start.Bounds.H/2; cx >= r.rect.X && cx <= r.rect.X+r.rect.W && cy >= r.rect.Y && cy <= r.rect.Y+r.rect.H {
				members = 0
				for _, info := range h.tester.AccessAll() {
					if info.Focusable && !info.Disabled && info.Bounds.W > 0 && info.Role != ui.RoleList && info.Role != ui.RoleGroup && info.Bounds.X+info.Bounds.W/2 >= r.rect.X && info.Bounds.X+info.Bounds.W/2 <= r.rect.X+r.rect.W && info.Bounds.Y+info.Bounds.H/2 >= r.rect.Y && info.Bounds.Y+info.Bounds.H/2 <= r.rect.Y+r.rect.H {
						members++
					}
				}
				break
			}
		}
		for j := 1; j < members; j++ {
			h.tester.Key(0, ui.KeyRight)
			frames()
			if cur, ok := focusedButton(h); ok {
				seen[cur.Name] = true
			}
		}
	}
	return seen
}

// Every button of a page can be reached with Tab and the arrows alone.
func TestKeyboardEveryButtonOfChangesIsReachable(t *testing.T) {
	h, _ := changesTestApp(t, nil)
	h.app.keyboardFocus = "sidebar"
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	want := reachableControls(h, h.app)
	seen := walkWithKeys(h, 40)
	var missing []string
	for name := range want {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("Tab and the arrows never reach: %q", missing)
	}
}

func TestKeyboardEveryButtonOfHistoryIsReachable(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.selectedCommit = 0
	h.waitFor(t, "history details", func() bool { return len(h.app.commitFiles) > 0 })
	h.app.keyboardFocus = "sidebar"
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	want := reachableControls(h, h.app)
	seen := walkWithKeys(h, 60)
	if !seen["Switch layout (Left/Right)"] && !seen["Switch layout (Top/Bottom)"] {
		t.Errorf("Tab never reaches the commit details layout switch")
	}
	var missing []string
	for name := range want {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("Tab and the arrows never reach: %q", missing)
	}
}

// Every page of the workspace: each of its buttons is reachable with Tab and the
// arrows alone.
func TestKeyboardEveryButtonOfEveryPageIsReachable(t *testing.T) {
	for section, name := range workspaceSections {
		t.Run(name, func(t *testing.T) {
			h, _ := changesTestApp(t, nil)
			h.app.workspaceTab = section
			h.app.keyboardFocus = "sidebar"
			for i := 0; i < 8; i++ {
				h.refresh()
			}
			want := reachableControls(h, h.app)
			seen := walkWithKeys(h, 80)
			t.Logf("%d buttons, %d reached", len(want), len(seen))
			var missing []string
			for n := range want {
				if !seen[n] {
					missing = append(missing, n)
				}
			}
			sort.Strings(missing)
			if len(missing) > 0 {
				t.Errorf("Tab and the arrows never reach: %q", missing)
			}
		})
	}
}

// A one-line field lets Up and Down leave it, and Tab goes on in the page's order.
func TestKeyboardFieldUpDownAndTabLeaveIt(t *testing.T) {
	h, _ := changesTestApp(t, nil)
	frames := func() {
		for i := 0; i < 8; i++ {
			h.refresh()
		}
	}
	h.app.keyboardFocus = "changes"
	frames()
	for i := 0; i < 8 && !h.tester.Focused("Search files"); i++ {
		h.tester.Key(ui.Shift, ui.KeyTab)
		frames()
	}
	if !h.tester.Focused("Search files") {
		t.Fatal("Shift+Tab never reached the search field")
	}
	h.tester.Key(0, ui.KeyUp)
	frames()
	if h.tester.Focused("Search files") {
		t.Fatal("Up did not leave the search field")
	}
	h.tester.Key(0, ui.KeyDown)
	frames()
	if !h.tester.Focused("Search files") && !h.tester.Focused("File filters") {
		t.Fatal("Down did not return to the search field's row")
	}
}

// On a repository page too, Tab goes on from the place that was clicked.
func TestKeyboardTabStartsWhereTheUserClickedOnAPage(t *testing.T) {
	h, _ := changesTestApp(t, nil)
	frames := func() {
		for i := 0; i < 8; i++ {
			h.refresh()
		}
	}
	frames()
	heading, ok := h.tester.Find("Repository header")
	_ = heading
	files, ok2 := h.tester.Find("Search files")
	if !ok || !ok2 {
		t.Skip("the page layout is not as expected")
	}
	// A click on the plain space just under the search field.
	h.tester.ClickAt(ui.Point{X: files.X + 4, Y: files.Y + files.H + 10})
	frames()
	h.tester.Key(0, ui.KeyTab)
	frames()
	if h.tester.Focused("Refresh") || h.tester.Focused("Fetch") || h.tester.Focused("Collapse workspace sidebar") {
		t.Fatal("Tab started from the top of the page, not from the click")
	}
}
