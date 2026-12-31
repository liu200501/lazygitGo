package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalsStripWidth is the Terminals page's list folded to its colors.
const terminalsStripWidth float32 = 56

// terminalsStripBelow is how wide the sliding lists still have room for what is
// in them. Narrower than that the strip shows in their place.
const terminalsStripBelow float32 = 160

// foldRail folds the lists to the strip, or opens them again.
func (st *terminalsState) foldRail(folded bool) {
	// The slide starts first, so that no frame shows the end of it.
	if st.slideRail != nil {
		st.slideRail(folded)
	}
	st.railCollapsed = folded
}

// terminalsSplit is the lists, or their strip, beside the shown terminals. It is
// one split throughout, whose first size slides, so that the terminals are not
// made again when the lists fold.
func (a *app) terminalsSplit(st *terminalsState) {
	width, tick, sliding := new(float32), ui.NewSignal(0), ui.NewSignal(false)
	rest := func() float32 {
		if st.railCollapsed {
			return terminalsStripWidth
		}
		return st.railW
	}
	*width = rest()
	seen, folded := *width, st.railCollapsed
	slideTicks[width] = tick
	move := func(to float32) {
		*width = to
		tick.Set(tick.Peek() + 1)
	}
	animation := ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut}
	pos, target := ui.NewAnimated(*width, animation), *width
	finish := func() {
		sliding.Set(false)
		paneSlideEnded()
		move(target)
		seen = target
		redraw()
	}
	st.slideRail = func(next bool) {
		if next == folded {
			return
		}
		folded, target = next, st.railW
		if next {
			target = terminalsStripWidth
		}
		if paneCollapseDuration <= 0 {
			move(target)
			seen = target
			return
		}
		if !sliding.Peek() {
			sliding.Set(true)
			paneSlideStarted()
		}
		pos.Jump(*width)
		pos.Animate(target, animation)
	}
	ui.OnCleanup(safeEvent0(func() {
		delete(slideTicks, width)
		st.slideRail = nil
		// A page that goes mid-slide must not keep the others waiting.
		if sliding.Peek() {
			paneSlideEnded()
		}
	}))
	ui.Watch(func() float32 { return pos.Get() }, func(v, _ float32) {
		if !sliding.Peek() {
			return
		}
		if v > target-0.5 && v < target+0.5 {
			finish()
			return
		}
		move(v)
	})
	ui.Watch(func() bool { return pos.Settled() }, func(settled, _ bool) {
		if settled && sliding.Peek() {
			finish()
		}
	})
	// Folded or opened by something else than the buttons, as the saved layout.
	ui.Watch(func() bool { trackUI(); return st.railCollapsed }, func(now, _ bool) { st.slideRail(now) })
	// At rest a drag of the divider is the new width, and a width set from
	// outside moves the divider.
	ui.Watch(func() float32 { trackUI(); return *width + st.railW }, func(_, _ float32) {
		if sliding.Peek() {
			return
		}
		if !st.railCollapsed && *width != seen {
			st.railW = *width
		} else if *width != rest() {
			move(rest())
		}
		seen = *width
	})
	ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		paneSplit(width, func() {
			ui.DynamicOn(func() bool {
				trackUI()
				tick.Get()
				if sliding.Get() {
					return *width < terminalsStripBelow
				}
				return st.railCollapsed
			}, func(strip bool) {
				if strip {
					a.terminalsStrip(st)
				} else {
					a.terminalsRail(st)
				}
			})
		}, func() { a.terminalsBody(st) })
		// The strip has the one width: its divider is out of reach.
		ui.Show(liveBool(func() bool { return st.railCollapsed }), func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(terminalsStripWidth-paneResizeHitWidth/2), s.Width(paneResizeHitWidth)).
				OnHover(func(bool) {}).OnPointer(func(ui.PointerEvent) {})
		})
	})
}

// terminalsStrip is the page's list folded: a color for each workspace and
// repository, with the mark of its agents.
func (a *app) terminalsStrip(st *terminalsState) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Role(ui.RoleGroup).
		Label(tr("Terminals by repository")).Children(func() {
		terminalIslandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Padding(10, 0), s.Gap(6))).Children(func() {
			flatIconButton("Expand the list", "Expand the list", paneCollapsedIcon, 15, 4, nil, func() { st.foldRail(false) })
			flatIconButton("New workspace", "New workspace in the folder on show", plusIcon, 14, 4, nil, st.shell.newTerminalSpace)
			ui.ScrollView().Label(tr("Workspaces")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.For(live(st.entryKeys), func(key string) string { return key }, func(key string) { a.terminalsTile(st, key) })
				})
			})
		})
	})
}

func (a *app) terminalsTile(st *terminalsState, key string) {
	tile := navButtonBase().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if st.shownKey() == key {
				return s.Background(s.Palette.SurfaceHover)
			}
			return s.Attr{}
		}))
	a.terminalsRowActions(st, key, tile)
	tile.Tooltip(live(func() string {
		entry := st.entry(key)
		if folder := entry.folder(); folder != "" {
			return entry.name + " · " + folder
		}
		return entry.name
	}))
	tile.Children(func() {
		a.terminalsColorTile(st, key, 24)
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Right(2), s.Bottom(2)).Children(func() {
			agentDot(func() agentMark {
				return st.markOf(func(entry agentEntry) bool { return entry.terminals == key })
			})
		})
	})
}
