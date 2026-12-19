package app

import (
	"slices"
	"testing"
)

func TestConflictSideLineRangesMatchTheSideTexts(t *testing.T) {
	text := "a\n<<<<<<< x\nours1\nours2\n||||||| b\nbase1\n=======\ntheirs1\n>>>>>>> y\nz\n"
	state := newConflictState("f", text, 0)
	ours, theirs, base := state.sideLineRanges()
	if want := [][2]int{{1, 2}}; !slices.Equal(ours, want) {
		t.Errorf("ours %v, want %v", ours, want)
	}
	if want := [][2]int{{1, 1}}; !slices.Equal(theirs, want) {
		t.Errorf("theirs %v, want %v", theirs, want)
	}
	if want := [][2]int{{1, 1}}; !slices.Equal(base, want) {
		t.Errorf("base %v, want %v", base, want)
	}
	if got := state.baseText(); got != "a\nbase1\nz\n" {
		t.Errorf("base text %q", got)
	}
}
