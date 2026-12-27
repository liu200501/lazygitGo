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
	for range 40 {
		redraw()
		tt.Frame()
		tt.Advance(10 * time.Millisecond)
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

// The card slides in as it opens and out as it closes, over terminals that keep
// their width, and shows its repository until it is gone.
func TestTerminalsCardSlidesInAndOut(t *testing.T) {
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
	width := func() float32 { box, _ := tt.Find("Terminal pane"); return box.W }
	left := func() float32 {
		box, ok := tt.Find("Folder panel")
		if !ok {
			return -1
		}
		return box.X
	}
	terminalsWait(t, tt, updated, "the shell", func() bool { return a.term.sessions[0].pane != nil && width() > 0 })
	// The terminal is made once, whatever the card does.
	made := a.terminalDockHandle
	kept := func(when string) {
		t.Helper()
		if !made.Valid() || a.terminalDockHandle != made {
			t.Fatalf("the terminal was made again as the card %s", when)
		}
	}
	// spare is how much wider the terminal may be on the way.
	full, spare := width(), float32(2)
	taken := map[bool]bool{}
	slide := func(in bool, frames int) (steps int) {
		t.Helper()
		tt.Frame()
		last := left()
		for range frames {
			redraw()
			tt.Frame()
			at := left()
			if at < 0 {
				if in {
					t.Fatal("the card is gone")
				}
				break
			}
			if last >= 0 && (in && at > last+1 || !in && at < last-1) {
				t.Fatalf("the card went from %.0f to %.0f, in=%v", last, at, in)
			}
			if at != last {
				steps++
				if steps == 3 && !taken[in] {
					taken[in] = true
					cardShot(t, tt, map[bool]string{true: "card-coming", false: "card-going"}[in])
				}
				if a.onCard == nil {
					t.Fatal("the card slides without its repository")
				}
			}
			if now := width(); panesSliding() > 0 && (now < full-2 || now > full+spare) {
				t.Fatalf("the terminal is %.0f wide in the slide, was %.0f", now, full)
			}
			last = at
			tt.Advance(10 * time.Millisecond)
		}
		return steps
	}
	click("Show the folder panel")
	if steps := slide(true, 40); steps < 4 {
		t.Fatalf("the card came in %d steps", steps)
	}
	kept("opened")
	open := left()
	if now := width(); now > full-200 || panesSliding() != 0 {
		t.Fatalf("beside the card the terminal is %.0f wide, was %.0f", now, full)
	}
	terminalsWait(t, tt, updated, "the keyboard in the card", a.cardFocused)

	click("Hide the folder panel")
	if steps := slide(false, 60); steps < 4 {
		t.Fatalf("the card went in %d steps", steps)
	}
	terminalsWait(t, tt, updated, "the card to close", func() bool {
		return !c.open && !c.closing && a.onCard == nil && a.terminalFocused() && left() < 0
	})
	kept("closed")
	if now := width(); now < full-2 || now > full+2 {
		t.Fatalf("the terminal is %.0f wide again, was %.0f", now, full)
	}

	// Turned around on its way out, it comes back.
	c.setOpen(true)
	slide(true, 40)
	c.setOpen(false)
	slide(false, 4)
	if !c.closing {
		t.Fatal("the card closed at once")
	}
	c.setOpen(true)
	slide(true, 40)
	if at := left(); c.closing || !c.open || at < open-2 || at > open+2 {
		t.Fatalf("turned around, the card is at %.0f, not %.0f", at, open)
	}

	// Closed while the terminals are folded, it gives them all of the room.
	click("Collapse the terminals")
	for range 40 {
		redraw()
		tt.Frame()
		tt.Advance(10 * time.Millisecond)
	}
	spare = 50 // Both slides run at once.
	c.setOpen(false)
	slide(false, 60)
	spare = 2
	terminalsWait(t, tt, updated, "the folded card to close", func() bool { return !c.open && a.terminalFocused() && width() > full-2 })

	// A page left halfway closes it all the same.
	c.setOpen(true)
	slide(true, 40)
	c.setOpen(false)
	slide(false, 3)
	s.activateTab(repo)
	terminalsWait(t, tt, updated, "the repository's tab", func() bool { return !c.open && !c.closing && a.onCard == nil && panesSliding() == 0 })
}
