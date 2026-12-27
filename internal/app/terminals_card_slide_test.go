package app

import (
	"testing"
	"time"
)

// The terminals slide to their strip and back, without a new width for the
// shell on the way, and with the card built once.
func TestTerminalsCardSlidesTheTerminals(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	click("Show the folder panel")
	terminalsWait(t, tt, updated, "the card", func() bool { return a.cardFocused() && a.term.sessions[0].pane != nil })
	left := func() float32 {
		t.Helper()
		box, ok := tt.Find("Folder panel")
		if !ok {
			t.Fatal("the card is gone")
		}
		return box.X
	}
	terminal := func() float32 {
		if box, ok := tt.Find("Terminal pane"); ok {
			return box.W
		}
		return 0
	}
	slide := func(shut bool) (steps int) {
		t.Helper()
		width, last := terminal(), left()
		for range 40 {
			redraw()
			tt.Frame()
			at := left()
			if shut && at > last+1 || !shut && at < last-1 {
				t.Fatalf("the card went from %.0f to %.0f, shut=%v", last, at, shut)
			}
			moved := at != last
			if moved {
				steps++
			}
			if now := terminal(); width == 0 {
				width = now
			} else if now != 0 && (now < width-2 || now > width+2) {
				t.Fatalf("the terminal went from %.0f to %.0f wide", width, now)
			}
			if moved && steps == 5 {
				cardShot(t, tt, map[bool]string{true: "card-sliding-shut", false: "card-sliding-open"}[shut])
			}
			last = at
			tt.Advance(10 * time.Millisecond)
		}
		return steps
	}
	open := left()
	click("Collapse the terminals")
	if steps := slide(true); steps < 5 {
		t.Fatalf("the terminals went in %d steps", steps)
	}
	list, _ := tt.Find("Workspaces")
	if _, shown := tt.Find("Back to the terminal"); !shown || terminal() != 0 || left() > open-200 || left() < list.X {
		t.Fatalf("the terminals did not fold: %.0f from %.0f", left(), open)
	}
	cardShot(t, tt, "card-slid")
	click("Back to the terminal")
	if steps := slide(false); steps < 5 {
		t.Fatalf("the terminals came back in %d steps", steps)
	}
	if at := left(); at < open-2 || at > open+2 {
		t.Fatalf("the card is at %.0f, not %.0f", at, open)
	}
	// Turned around halfway, and enlarged with the lists sliding too.
	click("Collapse the terminals")
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	c.goToTerminal()
	slideEnds := func() {
		for range 60 {
			redraw()
			tt.Frame()
			tt.Advance(10 * time.Millisecond)
		}
	}
	slideEnds()
	if at := left(); at < open-2 || at > open+2 {
		t.Fatalf("turned around, the card is at %.0f, not %.0f", at, open)
	}
	c.setZoom(true)
	slideEnds()
	if at := left(); at < 85 || at > 100 {
		t.Fatalf("enlarged, the card is at %.0f", at)
	}
	c.setZoom(false)
	slideEnds()
	if at := left(); at < open-2 || at > open+2 {
		t.Fatalf("after enlarging, the card is at %.0f, not %.0f", at, open)
	}
}
