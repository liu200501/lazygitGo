package app

import "testing"

// A list on screen outlives the state it was made with: a page that starts over
// and has its new rows before the next frame keeps the list it drew.
func TestListOutlivesItsState(t *testing.T) {
	h, _ := openIssuesHarness(t)
	h.waitFor(t, "the issues", func() bool { return len(h.app.issues.items) > 1 && h.app.issues.list.visible != nil })
	before := h.app.issues
	h.app.resetIssues()
	st := &h.app.issues
	st.items, st.loaded, st.selected = before.items, before.loaded, 1
	h.refresh()
	h.refresh()
	if h.tester.HasText("This window hit an unexpected problem") {
		t.Fatal("the window faulted")
	}
	if err := h.tester.Click(before.items[0].Title); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if st.selected != 0 {
		t.Errorf("issue %d is chosen, want 0", st.selected)
	}
}
