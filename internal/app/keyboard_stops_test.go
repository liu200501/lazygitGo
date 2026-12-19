package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type keyboardPage struct {
	a      *app
	tt     *ui.Tester
	rows   []string
	chosen int
	list   listState
	text   *ui.Signal[string]
	picked []string
	bound  bool
	ran    int
}

// newKeyboardPage is a page as the views build them: a toolbar, and below it a
// list beside a field and a button.
func newKeyboardPage(t *testing.T) *keyboardPage {
	t.Helper()
	p := &keyboardPage{a: newApp(fakeOpener{}), rows: []string{"first", "second", "third"}}
	p.list.Selected = &p.chosen
	p.list.Chosen = func(i int) { p.picked = append(p.picked, p.rows[i]) }
	p.tt = ui.NewTester(func() {
		a := p.a
		a.attachUI()
		p.text = ui.NewSignal("")
		installWindowKeys()
		addWindowKeys(pageKeysRank, func(_ shortcutDefinition, run func()) { run() }, func(bind keyBinder) {
			if p.bound {
				bind(0, ui.KeyX, shortcut("test/x", "x", "Test"), func() { p.ran++ })
			}
		})
		ui.AfterFrame(a.afterKeyboardFrame)
		a.observeClicks(ui.Column().Style(s.Width(600), s.Height(400))).Children(func() {
			ui.Row().Style(s.Gap(8), s.Padding(8)).Children(func() {
				navButton("One")
				navButton("Two")
				navButton("Off").Disabled(true)
				navButton("Three")
			})
			ui.Row().Style(s.Grow(1), s.Gap(8)).Children(func() {
				a.keyboardList(&p.list, func() []string { return p.rows }, func(v string) string { return v },
					func(v string, _ ui.ListRow) { ui.Text(v) }).Style(s.Width(200), s.Height(200))
				ui.Column().Style(s.Width(300), s.Gap(8)).Children(func() {
					recordedField(ui.TextInput(p.text).Label("Name"))
					navButton("Below")
				})
			})
		})
	}, 600, 400)
	t.Cleanup(p.tt.Close)
	p.tt.Frame()
	return p
}

func (p *keyboardPage) key(mods ui.Modifiers, key ui.Key) {
	p.tt.Key(mods, key)
	p.tt.Frame()
}

func (p *keyboardPage) want(t *testing.T, name, after string) {
	t.Helper()
	if !p.tt.Focused(name) {
		p.a.layoutKeys()
		t.Fatalf("after %s: focus is not on %q (region %q, rects %v, rows %v)",
			after, name, p.a.focusedRegion(), p.a.keyboardRects, p.a.buttonRows)
	}
}

func TestKeyboardStopsWalkRowsAndRegions(t *testing.T) {
	p := newKeyboardPage(t)
	if err := p.tt.Focus("One"); err != nil {
		t.Fatal(err)
	}
	p.tt.Frame()
	p.key(0, ui.KeyRight)
	p.want(t, "Two", "Right")
	p.key(0, ui.KeyRight)
	p.want(t, "Three", "Right past a disabled button")
	p.key(0, ui.KeyLeft)
	p.want(t, "Two", "Left past a disabled button")
	p.key(0, ui.KeyDown)
	p.want(t, "Workspace", "Down into the list")
	p.key(0, ui.KeyUp)
	p.want(t, "Two", "Up from the first row, back where the row was left")
	p.key(0, ui.KeyTab)
	p.want(t, "Workspace", "Tab")
	p.key(0, ui.KeyTab)
	p.want(t, "Name", "Tab to the field")
	p.key(0, ui.KeyTab)
	p.want(t, "Below", "Tab to the button under the field")
	p.key(0, ui.KeyUp)
	p.want(t, "Name", "Up")
	p.key(0, ui.KeyDown)
	p.want(t, "Below", "Down out of the field")
	p.key(ui.Shift, ui.KeyTab)
	p.want(t, "Name", "Shift+Tab")
	p.key(ui.Shift, ui.KeyTab)
	p.want(t, "Workspace", "Shift+Tab to the list")
	requireClean(t, p.tt)
}

func TestKeyboardListKeys(t *testing.T) {
	p := newKeyboardPage(t)
	p.a.focusPane(p.a.keyboardListID(&p.list))
	p.a.layoutKeys()
	p.a.focusPane(p.a.keyboardListID(&p.list))
	p.tt.Frame()
	p.want(t, "Workspace", "focusPane")
	p.key(0, ui.KeyJ)
	p.key(0, ui.KeyDown)
	if p.chosen != 2 || len(p.picked) != 2 || p.picked[0] != "second" || p.picked[1] != "third" {
		t.Fatalf("chosen %d, picked %q", p.chosen, p.picked)
	}
	p.key(0, ui.KeyK)
	if p.chosen != 1 {
		t.Fatalf("k: chosen %d", p.chosen)
	}
	p.key(0, ui.KeyRight)
	p.want(t, "Name", "Right out of the list")
}

func TestWindowKeysFollowTheTables(t *testing.T) {
	p := newKeyboardPage(t)
	// A key no table names goes where it would go otherwise.
	if err := p.tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	p.tt.Frame()
	p.tt.Key(0, ui.KeyX)
	p.tt.Type("x")
	p.tt.Frame()
	if p.ran != 0 || p.text.Peek() != "x" {
		t.Fatalf("unbound: ran %d, text %q", p.ran, p.text.Peek())
	}
	p.bound = true
	p.a.changed()
	p.tt.Frame()
	if err := p.tt.Focus("One"); err != nil {
		t.Fatal(err)
	}
	p.tt.Frame()
	p.key(0, ui.KeyX)
	if p.ran != 1 {
		t.Fatalf("bound: ran %d", p.ran)
	}
	p.bound = false
	p.a.changed()
	p.tt.Frame()
	p.key(0, ui.KeyX)
	if p.ran != 1 {
		t.Fatalf("unbound again: ran %d", p.ran)
	}
	requireClean(t, p.tt)
}

func TestKeyboardClickOnBlankSpaceFocusesTheNearestStop(t *testing.T) {
	p := newKeyboardPage(t)
	below, ok := p.tt.Find("Below")
	if !ok {
		t.Fatal("no Below")
	}
	p.tt.ClickAt(ui.Point{X: below.X + below.W/2, Y: below.Y + below.H + 60})
	p.tt.Frame()
	p.tt.Frame()
	p.want(t, "Below", "a click under it")
}
