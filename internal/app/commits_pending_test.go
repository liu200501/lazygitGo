package app

import (
	"bytes"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Window-relative overlays leave the title bar and its divider alone on macOS,
// where AppKit draws the traffic lights above them. Other platforms keep the
// overlays at the window's top edge, as before.
func TestShellOverlaysRespectNativeWindowControls(t *testing.T) {
	was := systemWindowControls
	defer func() { systemWindowControls = was }()

	for _, test := range []struct {
		name   string
		native bool
	}{
		{name: "macOS", native: true},
		{name: "Linux and Windows", native: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			systemWindowControls = test.native
			s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
			tab := readyShellTab(s, nativePath("/work/project"))
			s.activate(s.indexOf(tab))
			a := tab.app
			tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 72})
			const chromeBottom = float32(53)

			assertClear := func(label string) {
				t.Helper()
				control, found := tt.Find(label)
				if !found {
					t.Fatalf("the overlay has no %q control", label)
				}
				if test.native && control.Y < chromeBottom {
					t.Errorf("%q starts at y=%v, inside the native title bar ending at %v", label, control.Y, chromeBottom)
				}
				if !test.native && control.Y >= chromeBottom {
					t.Errorf("%q starts at y=%v, retaining the macOS-only top inset", label, control.Y)
				}
			}

			a.fileHistoryOpen = true
			a.fileHistoryPath = "one.txt"
			redraw()
			redraw()
			tt.Frame()
			assertClear("Close file history")

			a.closeFileHistory()
			a.diffFullscreen = true
			redraw()
			redraw()
			tt.Frame()
			// The maximized diff leads with the repository toolbar; its
			// first control must clear the same native title bar.
			assertClear("Settings")
		})
	}
}

func TestShellIdleWorkspaceDoesNotRepaintOrFlash(t *testing.T) {
	s, tester, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	page := readyShellTab(s, nativePath("/work/project"))
	s.activate(s.indexOf(page))
	page.app.workspaceTab = sectionHistory
	redraw()
	tester.Frame()
	pixels := append([]byte(nil), tester.Image().Pix...)

	for frame := 1; frame <= 20; frame++ {
		tester.Advance(25 * time.Millisecond)
		redraw()
		tester.Frame()
		if tester.FrameRequested() {
			t.Fatalf("idle workspace requested another frame at step %d", frame)
		}
		if !bytes.Equal(pixels, tester.Image().Pix) {
			t.Fatalf("idle workspace pixels changed at step %d", frame)
		}
	}
}
