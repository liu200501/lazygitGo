package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalLayoutNode is either a shell leaf or a local split. Splitting turns
// only the active leaf into a node, retaining every other leaf and boundary.
type terminalLayoutNode struct {
	sessionID uint64
	below     bool
	percent   float32
	first     *terminalLayoutNode
	second    *terminalLayoutNode
}

// split replaces sessionID's leaf with two shells in the requested direction.
func (n *terminalLayoutNode) split(sessionID, newID uint64, below bool) bool {
	if n == nil {
		return false
	}
	if n.sessionID != 0 {
		if n.sessionID != sessionID {
			return false
		}
		n.first = &terminalLayoutNode{sessionID: sessionID}
		n.second = &terminalLayoutNode{sessionID: newID}
		n.sessionID = 0
		n.below = below
		n.percent = 50
		return true
	}
	return n.first.split(sessionID, newID, below) || n.second.split(sessionID, newID, below)
}

// removeTerminalLayout collapses a split when one of its shells closes.
func removeTerminalLayout(n *terminalLayoutNode, sessionID uint64) *terminalLayoutNode {
	if n == nil {
		return nil
	}
	if n.sessionID != 0 {
		if n.sessionID == sessionID {
			return nil
		}
		return n
	}
	n.first = removeTerminalLayout(n.first, sessionID)
	n.second = removeTerminalLayout(n.second, sessionID)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

// terminalSessionsView renders the persistent local split tree. Each new
// horizontal or vertical split subdivides the active card and nothing else.
// The tree is made again only when its shape or its shells change.
func (a *app) terminalSessionsView() {
	ui.DynamicOn(func() string {
		trackUI()
		if id := a.zoomedTerminal(); id != 0 {
			return fmt.Sprintf("zoomed %d", id)
		}
		return terminalLayoutShape(a.term.layout)
	}, func(string) {
		if id := a.zoomedTerminal(); id != 0 {
			a.terminalSessionView(id)
			return
		}
		a.terminalLayoutNodeView(a.term.layout, 0)
	})
}

// terminalLayoutShape names a tree's nodes, directions and shells, and not the
// sizes of its splits, which move without making anything anew.
func terminalLayoutShape(n *terminalLayoutNode) string {
	if n == nil {
		return ""
	}
	if n.sessionID != 0 {
		return fmt.Sprintf("%p:%d", n, n.sessionID)
	}
	return fmt.Sprintf("%p%t(%s,%s)", n, n.below, terminalLayoutShape(n.first), terminalLayoutShape(n.second))
}

func (a *app) terminalLayoutNodeView(layout *terminalLayoutNode, node int) {
	if layout == nil {
		return
	}
	if layout.sessionID != 0 {
		if _, session := a.terminalSessionByID(layout.sessionID); session != nil {
			a.terminalSessionView(layout.sessionID)
		}
		return
	}
	if layout.first == nil {
		a.terminalLayoutNodeView(layout.second, node)
		return
	}
	if layout.second == nil {
		a.terminalLayoutNodeView(layout.first, node)
		return
	}
	if layout.percent <= 0 || layout.percent >= 100 {
		layout.percent = 50
	}
	first := func() { a.terminalLayoutNodeView(layout.first, node*2+1) }
	second := func() { a.terminalLayoutNodeView(layout.second, node*2+2) }
	terminalSplitWithGrip(&layout.percent, layout.below, 50, node, first, second)
}

// terminalSplitWithGrip keeps MyGo's accessible splitter and percentages, but
// gives the seam the terminal's quiet presentation: its line stops short of
// the island corners and appears with an ellipsis only over the central grip.
// The transparent grip retains its pointer area while nothing is painted.
func terminalSplitWithGrip(value *float32, vertical bool, reset float32,
	node int, first, second func()) ui.Element {
	return splitWithGrip(trf("%s %d", tr("Resize terminal split"), node+1), value, vertical, reset, first, second)
}

// splitWithGrip is two panes and the seam between them, which its grip drags.
func splitWithGrip(label string, value *float32, vertical bool, reset float32, first, second func()) ui.Element {
	host := ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	if vertical {
		host.Style(s.Width(s.Fill))
	} else {
		host.Style(s.Height(s.Fill))
	}
	host.Children(func() {
		size := bind(value)
		var splitter *ui.SplitElement
		if vertical {
			splitter = ui.SplitVerticalPercent(size, first, second)
		} else {
			splitter = ui.SplitPercent(size, first, second)
		}
		splitter.Reset(reset).Style(s.Width(s.Fill), s.Height(s.Fill))

		room := host.Size()
		total := func() float32 {
			if vertical {
				return room.Get().Height
			}
			return room.Get().Width
		}
		// shown is where the divider sits, as the split places it.
		shown := func() float32 {
			v, total := min(max(size.Get(), 0), 100), total()
			if total > 1 {
				v = v * (total - 1) / 100
			}
			if total > 0 {
				v = min(max(v, paneMinSize), max(total-1-paneMinSize, paneMinSize))
			}
			return v
		}
		hovered, held := ui.NewSignal(false), ui.NewSignal(false)
		lit := func() bool { return hovered.Get() || held.Get() }
		backdrop := themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })
		// Keep the native divider clear of the rounded island corners.
		mask := func(place func(at float32) s.Attr) ui.Element {
			return ui.Box().PassThrough(true).Style(s.Position(s.Absolute), backdrop,
				s.Dynamic(func() s.Attr { return place(shown()) }))
		}
		mask(func(at float32) s.Attr {
			if vertical {
				return s.Of(s.Top(at), s.Left(0), s.Width(paneResizeLineInset), s.Height(1))
			}
			return s.Of(s.Left(at), s.Top(0), s.Height(paneResizeLineInset), s.Width(1))
		})
		mask(func(at float32) s.Attr {
			if vertical {
				return s.Of(s.Top(at), s.Right(0), s.Width(paneResizeLineInset), s.Height(1))
			}
			return s.Of(s.Left(at), s.Bottom(0), s.Height(paneResizeLineInset), s.Width(1))
		})
		mask(func(at float32) s.Attr {
			if vertical {
				return s.Of(s.Top(at), s.Left(paneResizeLineInset), s.Right(paneResizeLineInset), s.Height(1))
			}
			return s.Of(s.Left(at), s.Top(paneResizeLineInset), s.Bottom(paneResizeLineInset), s.Width(1))
		}).Style(s.Dynamic(func() s.Attr {
			if lit() {
				return s.Opacity(0)
			}
			return s.Attr{}
		}))

		// While the pointer is on the divider its line takes the accent color,
		// over the native one.
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.ZIndex(1), s.Dynamic(func() s.Attr {
			if !lit() {
				return s.Of(s.Width(0), s.Height(0))
			}
			at := shown()
			if vertical {
				return s.Of(s.Top(at), s.Left(paneResizeLineInset), s.Right(paneResizeLineInset), s.Height(1), s.Background(s.Palette.Accent))
			}
			return s.Of(s.Left(at), s.Top(paneResizeLineInset), s.Bottom(paneResizeLineInset), s.Width(1), s.Background(s.Palette.Accent))
		}))

		// The whole divider is the grip, so the pointer anywhere along the line
		// lights it; the button at its middle shows while it is lit.
		grip := ui.Box().Label(label).Tooltip(tr("Drag to resize"))
		grip.Style(s.Position(s.Absolute), s.ZIndex(2), s.Dynamic(func() s.Attr {
			at := shown() - paneResizeHitWidth/2
			if vertical {
				return s.Of(s.Left(0), s.Right(0), s.Top(at), s.Height(paneResizeHitWidth), s.Cursor(s.CursorResizeNS))
			}
			return s.Of(s.Left(at), s.Top(0), s.Bottom(0), s.Width(paneResizeHitWidth), s.Cursor(s.CursorResizeEW))
		}))
		grip.OnHover(safeEvent(func(in bool) { hovered.Set(in) }))
		var from, start float32
		grip.OnPointer(safeEvent(func(event ui.PointerEvent) {
			along := event.Window.X
			if vertical {
				along = event.Window.Y
			}
			switch event.Kind {
			case ui.PointerPress:
				if event.Button != 0 {
					return
				}
				if event.Clicks > 1 {
					size.Set(reset)
					return
				}
				from, start = ui.Untrack(shown), along
				held.Set(true)
			case ui.PointerMove:
				if !held.Peek() || along == start {
					return
				}
				total := ui.Untrack(total)
				if total <= 1 {
					return
				}
				next := min(max(from+along-start, paneMinSize), max(total-1-paneMinSize, paneMinSize))
				size.Set(next * 100 / (total - 1))
			case ui.PointerRelease, ui.PointerCancel:
				held.Set(false)
			}
		}))
		grip.Children(func() {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(s.Percent(50)), s.Top(s.Percent(50)),
				s.Align(s.Center), s.Justify(s.Center),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
					width, height := paneResizeGripWidth, paneResizeGripLength
					if vertical {
						width, height = height, width
					}
					middle := s.Translate(-width/2, -height/2)
					if !lit() {
						return s.Of(s.Width(width), s.Height(height), middle, s.Opacity(0))
					}
					return s.Of(s.Width(width), s.Height(height), middle, s.Background(s.Palette.SurfaceHover))
				})).Children(func() {
				icon := ui.Icon(moreIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
				if !vertical {
					icon.Style(s.Rotate(90))
				}
			})
		})
	})
	return host
}
