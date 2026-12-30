package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBuiltInShortcutRowsShowDisabledControls(t *testing.T) {
	a := newApp(nil)
	a.pathUserData = t.TempDir()
	a.keyEdit.editing = true
	binding := keyBinding{keys: "j / k", label: "Move through a list"}
	tester := ui.NewTester(func() { a.keyBindingRow(binding) }, 600, 120)
	t.Cleanup(tester.Close)

	toggle, ok := tester.Find("Enable Move through a list")
	if _, box := tester.Find("Select Move through a list"); !ok || !box {
		t.Fatal("the built-in row has no switch and checkbox")
	}
	tester.MoveTo(ui.Point{X: toggle.X + toggle.W/2, Y: toggle.Y + toggle.H/2})
	tester.Advance(2e9)
	tester.Frame()
	if !tester.HasText("This key is built in and cannot be changed yet") {
		t.Error("hovering the disabled switch does not say why")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "key-fixed-row", tester)
	}
}
