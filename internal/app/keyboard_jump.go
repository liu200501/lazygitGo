package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Jump labels. One key shows a letter on every button, field and panel of the
// page, and the letters pressed next move the focus there. They only move the
// focus: nothing is clicked. The main parts of a page also have a digit, the
// same on every page, so one of them is always two keys away.

// jumpLetters are the label's letters, the easiest to reach first.
const jumpLetters = "asdfjklghewcmpuionrtvxzbqy"

// The digits of a page's main parts.
const (
	jumpSidebar = iota + 1
	jumpList
	jumpDetails
	jumpDiff
	jumpToolbar
	jumpTerminal
)

var jumpPartNames = map[int]string{
	jumpSidebar: "Sidebar", jumpList: "List", jumpDetails: "Details",
	jumpDiff: "Content", jumpToolbar: "Toolbar", jumpTerminal: "Terminal",
}

// jumpMark is a place the focus can jump to: a pane, or else a control.
type jumpMark struct {
	label string
	part  int // its digit, 0 for a place with letters
	rect  ui.Rect
	pane  string
	stop  ui.Element
}

type keyboardJump struct {
	open  bool
	typed string
	marks []jumpMark
	// from is where the focus was, for Escape.
	from jumpMark
	// going is the place chosen, focused once the labels are gone.
	going *jumpMark
}

// jumpLabels are n labels, none the beginning of another: single letters while
// they last, and pairs that begin with the letters kept back for them.
func jumpLabels(n int) []string {
	count := len(jumpLetters)
	kept := 0
	for kept < count && count-kept+kept*count < n {
		kept++
	}
	labels := make([]string, 0, n)
	for _, letter := range jumpLetters[:count-kept] {
		labels = append(labels, string(letter))
	}
	for _, first := range jumpLetters[count-kept:] {
		for _, second := range jumpLetters {
			labels = append(labels, string(first)+string(second))
		}
	}
	return labels[:min(n, len(labels))]
}

// jumpParts are the panes on screen that have a digit.
func (a *app) jumpParts() map[string]int {
	parts := map[string]int{}
	list := a.pagePrimaryPane()
	taken := map[int]bool{}
	give := func(id string, part int) {
		if !taken[part] && parts[id] == 0 {
			parts[id], taken[part] = part, true
		}
	}
	for _, p := range a.visibleKeyboardPanes() {
		switch {
		case p.id == "sidebar":
			give(p.id, jumpSidebar)
		case p.id == list:
			give(p.id, jumpList)
		case strings.HasPrefix(p.id, "terminal-"):
			give(p.id, jumpTerminal)
		case strings.HasSuffix(p.id, "diff"), strings.HasPrefix(p.id, "conflict-"),
			p.id == "code-editor", p.id == "file-editor", p.id == "diff-editor", p.id == "blame":
			give(p.id, jumpDiff)
		case p.id == "changes", p.id == "staged", p.id == "conflicts", frameRegions[p.id]:
		case strings.HasPrefix(p.id, "empty-"), paneParent[p.id] != "":
			give(p.id, jumpDetails)
		}
	}
	return parts
}

func (a *app) openKeyboardJump() {
	if a.jump.open || a.modalOpenExceptDiffFullscreen() {
		return
	}
	a.layoutKeys()
	if a.keyWindow == nil {
		return
	}
	size := a.keyWindow.Size().Peek()
	onScreen := func(r ui.Rect) bool {
		return r.W > 0 && r.H > 0 && r.X+r.W/2 > 0 && r.Y+r.H/2 > 0 && r.X+r.W/2 < size.Width && r.Y+r.H/2 < size.Height
	}
	jump := keyboardJump{open: true, from: jumpMark{pane: a.focusedKeyboardPane()}}
	parts := a.jumpParts()
	var plain []jumpMark
	for _, p := range a.visibleKeyboardPanes() {
		rect := a.keyboardRects[p.id]
		if frameRegions[p.id] || !onScreen(rect) {
			continue
		}
		mark := jumpMark{rect: rect, pane: p.id, part: parts[p.id]}
		if mark.part != 0 {
			jump.marks = append(jump.marks, mark)
		} else {
			plain = append(plain, mark)
		}
	}
	// The first control of each row, then the rest: a single letter reaches
	// every row, and the arrows walk it from there.
	var rest []jumpMark
	toolbar := a.keyboardRects["toolbar"]
	toolbarDone := toolbar.W <= 0
	for _, row := range a.buttonRows {
		for i := row.first; i <= row.last && i < len(a.buttons); i++ {
			b := a.buttons[i]
			if b.handle.FocusWithin() {
				jump.from = jumpMark{stop: *b.handle}
			}
			if !onScreen(b.rect) {
				continue
			}
			mark := jumpMark{rect: b.rect, stop: *b.handle}
			switch {
			case !toolbarDone && contains(toolbar, b.rect):
				toolbarDone = true
				mark.part = jumpToolbar
				jump.marks = append(jump.marks, mark)
			case i == row.first:
				plain = append(plain, mark)
			default:
				rest = append(rest, mark)
			}
		}
	}
	plain = append(plain, rest...)
	for i, label := range jumpLabels(len(plain)) {
		plain[i].label = label
		jump.marks = append(jump.marks, plain[i])
	}
	if len(jump.marks) > 0 {
		a.jump = jump
	}
}

// closeKeyboardJump takes the labels away and sends the focus to mark, or back
// to where it was.
func (a *app) closeKeyboardJump(mark *jumpMark) {
	if mark == nil && (a.jump.from.pane != "" || a.jump.from.stop.Valid()) {
		from := a.jump.from
		mark = &from
	}
	a.jump = keyboardJump{going: mark}
}

// finishKeyboardJump focuses the place chosen. It runs after a frame, when the
// labels no longer hold the focus.
func (a *app) finishKeyboardJump() {
	mark := a.jump.going
	if mark == nil || a.jump.open {
		return
	}
	a.jump.going = nil
	if mark.pane != "" {
		a.keyboardGo("", mark.pane)
		return
	}
	if i := a.stopIndex(mark.stop); i >= 0 && !a.tryButton(i) {
		// A button that is off cannot take the focus: its row does.
		if row := a.rowIndexOf(i); row >= 0 {
			a.focusRow(row)
		}
	}
}

func (a *app) jumpKey(event ui.KeyEvent) {
	if event.Repeat {
		return
	}
	switch {
	case event.Key == ui.KeyEscape, event.Key == ui.KeySemicolon:
		a.closeKeyboardJump(nil)
	case event.Key == ui.KeyBackspace:
		a.jump.typed = ""
	case event.Mods&^ui.Shift != 0:
	case event.Key >= ui.Key1 && event.Key <= ui.Key9:
		part := int(event.Key-ui.Key1) + 1
		for i := range a.jump.marks {
			if a.jump.marks[i].part == part {
				a.closeKeyboardJump(&a.jump.marks[i])
				return
			}
		}
	case event.Key >= ui.KeyA && event.Key <= ui.KeyZ:
		typed := a.jump.typed + string(rune('a'+int(event.Key-ui.KeyA)))
		begins := false
		for i := range a.jump.marks {
			switch label := a.jump.marks[i].label; {
			case label == typed:
				a.closeKeyboardJump(&a.jump.marks[i])
				return
			case strings.HasPrefix(label, typed):
				begins = true
			}
		}
		if begins {
			a.jump.typed = typed
		}
	}
}

// keyboardJumpOverlay draws the labels over the page and takes every key while
// they show.
func (a *app) keyboardJumpOverlay() {
	modalOverlay(func() bool { return a.jump.open }, func() {
		marks := a.jump.marks
		back := ui.Box().Modal().Role(ui.RoleDialog).Label(tr("Jump to a button or panel")).Focusable().FocusRing(false).
			Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, 0.22))).
			AutoFocus(ui.FocusOptions{Silent: true})
		back.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
			handler(func() { a.jumpKey(event) })()
			return true
		}))
		back.OnClick(handler(func() { a.closeKeyboardJump(nil) }))
		back.Children(func() {
			ui.DynamicOn(live(func() string { return a.jump.typed }), func(typed string) {
				for _, mark := range marks {
					if mark.part != 0 && typed == "" || mark.part == 0 && strings.HasPrefix(mark.label, typed) {
						jumpBadge(mark, typed)
					}
				}
			})
			jumpHint(marks)
		})
	})
}

func jumpBadge(mark jumpMark, typed string) {
	text, size, x, y := strings.ToUpper(strings.TrimPrefix(mark.label, typed)), float32(11), mark.rect.X-3, mark.rect.Y-5
	if mark.part != 0 {
		text, size, x, y = string(rune('0'+mark.part)), 15, mark.rect.X+4, mark.rect.Y+4
	}
	ui.Row().Style(s.Position(s.Absolute), s.Left(max(1, x)), s.Top(max(1, y)), s.Padding(1, 5), s.Align(s.Center), cornerRadius(4),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.35)}), themed(func(t *ui.Theme) s.Attr {
			if mark.part != 0 {
				return s.Of(s.Background(t.Accent), s.TextColor(t.AccentText))
			}
			return s.Of(s.Background(t.Text), s.TextColor(t.Background))
		})).Children(func() {
		ui.Text(text).Style(s.FontSize(size), s.FontWeight(s.Bold), s.SingleLine(true))
	})
}

// jumpHint is the line at the bottom that says what the labels are for, with
// the parts of this page that have a digit.
func jumpHint(marks []jumpMark) {
	ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(34), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Padding(8, 14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.3)}),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			ui.Text(tr("Press a label to move there")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			for part := jumpSidebar; part <= jumpTerminal; part++ {
				for _, mark := range marks {
					if mark.part == part {
						ui.Text(string(rune('0'+part)) + " " + tr(jumpPartNames[part])).Style(s.SingleLine(true))
						break
					}
				}
			}
			ui.Text(tr("Esc closes")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
}
