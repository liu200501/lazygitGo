package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// What falls lands on the bar of the page in front, and on none that is gone:
// not of a page that was left, nor of one from before the effect began again.
func TestNothingLandsOnABarThatIsGone(t *testing.T) {
	step, page, clock := backdropStep, backdropPage, backdropClock
	t.Cleanup(func() { backdropStep, backdropPage, backdropClock = step, page, clock })
	sheet := ui.Rect{W: 800, H: 600}
	repo, terminals := &app{}, &app{}
	noted := func() {
		backdropClock.turn, backdropClock.seconds = 7, 500
		backdropPage.app, backdropPage.paints = repo, 5
		backdropStep.y, backdropStep.left, backdropStep.right = 560, 8, 792
		backdropStep.at, backdropStep.turn, backdropStep.page = 500, 7, repo
	}
	if noted(); !floorNow(sheet, 500.5).step {
		t.Fatal("nothing lands on the bar in front")
	}
	if floorNow(sheet, 502).step {
		t.Error("a bar no longer drawn")
	}
	// The effect begins again, with its time at nothing.
	backdropClock.turn = 8
	if floorNow(sheet, 0.1).step {
		t.Error("a bar from before the effect began again")
	}
	// Another page, while the effect rests and its time stands still.
	noted()
	backdropPage.app, backdropPage.paints = terminals, 1
	if !floorNow(sheet, 500).step {
		t.Error("the ground jumps before the new page has drawn its bar")
	}
	backdropPage.paints = 2
	if floorNow(sheet, 500).step {
		t.Error("the bar of a page that was left")
	}
}
