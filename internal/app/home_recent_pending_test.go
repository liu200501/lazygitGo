package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The list has its place from the first frame, and nothing moves when its rows
// arrive.
func TestHomeKeepsThePlaceOfRecentRepositoriesWhileTheyAreRead(t *testing.T) {
	dir := t.TempDir()
	var stored []recentRepository
	for i, name := range []string{"one", "two", "three", "four", "five"} {
		stored = append(stored, recentRepository{Path: nativePath("/w/" + name), LastOpened: int64(100 - i), Branch: "main", InMore: name == "five"})
	}
	if err := saveRecentRepositories(dir, stored); err != nil {
		t.Fatal(err)
	}
	original := recentIdentityForPath
	t.Cleanup(func() { recentIdentityForPath = original })
	release := make(chan struct{})
	recentIdentityForPath = func(string) (recentIdentity, bool) { <-release; return recentIdentity{branch: "main"}, true }

	s := newShell(pathOpener{})
	s.setWindowActivity(windowForeground)
	s.pathUserData = dir
	updated := newUpdates()
	s.update = func(fn func()) { updated.update(func() { fn(); redraw() }) }
	s.invalidate = redraw
	s.start("")
	s.activeApp().historyStarted = time.Unix(1_000_000, 0) // the tester's own clock
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	place := func() [2]ui.Rect {
		t.Helper()
		title, ok := tt.Find("Recent repositories")
		clone, other := tt.Find("Clone repository")
		if !ok || !other {
			t.Fatal("Home does not show both of its sides")
		}
		return [2]ui.Rect{title, clone}
	}
	before := place()
	if _, ok := tt.Find("No folders match your search"); ok {
		t.Fatal("a list being read says that nothing matches")
	}
	// Only a wait that is felt shows that the list is being read.
	drawn := func() bool {
		tt.Frame()
		img := tt.Image()
		box, ok := tt.Find("Loading…")
		if !ok {
			t.Fatal("nothing stands for the rows")
		}
		empty := img.At(int(box.X)+2, int(box.Y)+2)
		return img.At(int(box.X+recentListPadding+10+recentMarkSize/2), int(box.Y+recentListPadding+recentComfortableRowHeight/2)) != empty
	}
	tt.Advance(200 * time.Millisecond)
	if drawn() {
		t.Fatal("a short wait shows placeholders")
	}
	tt.Advance(400 * time.Millisecond)
	if !drawn() {
		t.Fatal("a long wait shows no placeholders")
	}
	if dir := os.Getenv("LAZYGITGO_SCREENSHOT_DIR"); dir != "" {
		saveScreenshot(t, dir, "home-recent-pending", tt)
	}
	close(release)
	a := s.activeApp()
	for a.historyLoading {
		updated.waitForUpdate(t)
	}
	tt.Frame()
	if dir := os.Getenv("LAZYGITGO_SCREENSHOT_DIR"); dir != "" {
		saveScreenshot(t, dir, "home-recent-ready", tt)
	}
	if after := place(); after != before {
		t.Fatalf("Home moved when the list arrived: %v, then %v", before, after)
	}
	if _, ok := tt.Find("Open " + stored[0].Path); !ok {
		t.Fatal("the rows did not replace the placeholder")
	}
}
