package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// revealSplit is the split of the terminals and the card, which slides in from
// the right as it opens, and out again before it closes. One that is open as the
// split is made is there at once, and while it is closed the terminals have all
// of the room. view is the terminals' share in percent at rest. The terminals
// have the whole width during a slide and the card its own, so that neither is
// laid out anew at every step: the card moves over the terminals.
func (c *terminalsCard) revealSplit(view *float32, hide, pad func(func()) func(), terminals, card func()) {
	animation := ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut}
	shown, tick, moving := new(float32), ui.NewSignal(0), ui.NewSignal(false)
	// present is whether the card is in the split, sliding or at rest.
	present := ui.NewSignal(c.open)
	viewTick := slideTicks[view]
	slideTicks[shown] = tick
	// pos is how much of the card is in, from 0 to 1.
	pos, target := ui.NewAnimated(1, animation), float32(1)
	rest := func() float32 {
		if present.Peek() {
			return *view
		}
		return 100
	}
	*shown = rest()
	seen := *shown
	move := func(to float32) {
		if *shown != to {
			*shown = to
			tick.Set(tick.Peek() + 1)
		}
		seen = to
	}
	finish := func() {
		moving.Set(false)
		paneSlideEnded()
		if target == 0 {
			present.Set(false)
			move(rest())
			c.closed()
			return
		}
		move(rest())
		redraw()
	}
	reveal := func(open bool) {
		if open && !moving.Peek() {
			return
		}
		if !present.Peek() {
			// Closed before it was ever drawn.
			c.closed()
			return
		}
		target = 0
		if open {
			target = 1
		}
		if !moving.Peek() {
			moving.Set(true)
			paneSlideStarted()
			pos.Jump(1)
		}
		pos.Animate(target, animation)
	}
	if paneCollapseDuration > 0 {
		c.reveal = reveal
	}
	ui.Watch(func() bool { trackUI(); return c.open }, func(open, _ bool) {
		if open == present.Peek() {
			return
		}
		present.Set(open)
		switch {
		case !open:
			// Closed at once, by something else than its button.
			if moving.Peek() {
				moving.Set(false)
				paneSlideEnded()
			}
			move(rest())
		case paneCollapseDuration <= 0:
			move(rest())
		default:
			target = 1
			moving.Set(true)
			paneSlideStarted()
			pos.Jump(0)
			pos.Animate(1, animation)
		}
	})
	ui.OnCleanup(safeEvent0(func() {
		delete(slideTicks, shown)
		c.reveal = nil
		// A page that goes mid-slide must not keep the others waiting, nor the
		// card open.
		if moving.Peek() {
			paneSlideEnded()
		}
		if c.closing {
			c.closing, c.open = false, false
		}
	}))
	type place struct{ in, view, shown float32 }
	ui.Watch(func() place {
		trackUI()
		if viewTick != nil {
			viewTick.Get()
		}
		return place{pos.Get(), *view, *shown}
	}, func(now, _ place) {
		switch {
		case moving.Peek():
			move(*view + (100-*view)*(1-min(max(now.in, 0), 1)))
		case *shown != seen:
			// The divider was dragged.
			seen, *view = *shown, *shown
			redraw()
		default:
			move(rest())
		}
	})
	ui.Watch(func() bool { return pos.Settled() }, func(settled, _ bool) {
		if settled && moving.Peek() {
			finish()
		}
	})

	host := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip))
	room := host.Size()
	// held keeps the width of what is in a pane while the pane slides.
	held := func(holds func() bool, width func() float32, content func()) func() {
		return func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
				ui.Column().Style(s.Height(s.Fill), s.MinHeight(0), s.NoShrink(true), s.Dynamic(func() s.Attr {
					if holds() && room.Get().Width > 0 {
						return s.Width(width())
					}
					return s.Width(s.Fill)
				})).Children(content)
			})
		}
	}
	cardWidth := func() float32 {
		if viewTick != nil {
			viewTick.Get()
		}
		return room.Get().Width * (100 - *view) / 100
	}
	host.Children(func() {
		// The split keeps some room for its second pane: what is too much of it
		// lies past the edge, with the divider while there is no card.
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Dynamic(func() s.Attr {
			if !present.Get() {
				return s.Right(-(paneMinSize + paneResizeHitWidth))
			}
			if !moving.Get() {
				return s.Right(0)
			}
			tick.Get()
			return s.Right(-max(paneMinSize-room.Get().Width*(100-*shown)/100, 0))
		})).Children(func() {
			paneSplitPercent(shown,
				hide(held(func() bool { return moving.Get() || !present.Get() }, func() float32 { return room.Get().Width }, terminals)),
				pad(held(moving.Get, cardWidth, func() { ui.Show(present.Get, card) })))
		})
	})
}

// closed ends the slide of a card that was closed.
func (c *terminalsCard) closed() {
	c.closing, c.open = false, false
	c.shell.syncTerminalsCard()
	redraw()
}
