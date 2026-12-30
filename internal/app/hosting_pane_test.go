package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// In a small window the header of a request scrolls away with its page, which
// would have next to no room below it; in a large one it stays.
func TestSmallWindowGivesTheRequestItsPane(t *testing.T) {
	body := "First words\n\n" + strings.Repeat("A paragraph of the description.\n\n", 60) + "Last words"
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.git("push", "-q", w.host.bare("octo/app"), "HEAD:refs/heads/feature/add-login")
		w.host.openPull("octo/app", "feature/add-login", "main", "Logging in", body)
	})
	w.app.setWorkspaceTab(sectionPullRequests)
	w.until("the request", func() bool { return w.app.changeRequests.detail != nil })
	w.app.workspacePaneCollapsed[sectionPullRequests] = true
	settle := func() {
		for range 4 {
			w.refresh()
		}
	}
	for _, size := range []struct {
		w, h  float32
		stays bool
	}{{1000, 520, false}, {1600, 1100, true}, {1100, 480, false}} {
		w.tester.Resize(size.w, size.h)
		settle()
		link, found := w.tester.Find("PR #1")
		if !found {
			t.Fatalf("no header: %q", w.texts())
		}
		// With the pointer over the title, which is the whole pane's in a
		// small window.
		w.tester.Scroll(ui.Point{X: link.X + 5, Y: link.Y + 30}, 0, 300)
		settle()
		after, found := w.tester.Find("PR #1")
		if stayed := found && after.Y == link.Y; stayed != size.stays {
			t.Errorf("%vx%v: the header stays %v, want %v", size.w, size.h, stayed, size.stays)
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" && !size.stays {
			saveScreenshot(t, dir, "hosting-pane-small", w.tester)
		}
		w.tester.Scroll(ui.Point{X: link.X + 60, Y: size.h - 120}, 0, 100000)
		settle()
		w.tester.Scroll(ui.Point{X: link.X + 60, Y: size.h - 120}, 0, 100000)
		settle()
		if _, ok := w.tester.Find("Close request"); !ok {
			t.Errorf("%vx%v: the end of the page cannot be reached", size.w, size.h)
		}
		w.tester.Scroll(ui.Point{X: link.X + 60, Y: size.h - 120}, 0, -100000)
		settle()
		w.tester.Scroll(ui.Point{X: link.X + 60, Y: size.h - 120}, 0, -100000)
		settle()
	}
}
