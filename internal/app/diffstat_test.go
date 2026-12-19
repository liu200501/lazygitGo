package app

import (
	"image/color"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCommitDiffStatBlocksUseTheCountsPalette(t *testing.T) {
	var success s.Color
	tester := ui.NewTester(func() {
		success = s.Palette.Success
		commitDiffStatBlocksSized("f0aca5c", 2, 0, 6, nil)
	}, 100, 40)
	t.Cleanup(tester.Close)
	tester.SetDark(true)
	tester.Frame()
	want := success.SRGB()
	ink := color.RGBA{R: want.R, G: want.G, B: want.B, A: 255}
	image := tester.Image()
	found := false
	for y := 0; y < image.Bounds().Dy() && !found; y++ {
		for x := 0; x < image.Bounds().Dx() && !found; x++ {
			got := color.RGBAModel.Convert(image.At(x, y)).(color.RGBA)
			found = colorChannelDelta(got.R, ink.R) <= 48 &&
				colorChannelDelta(got.G, ink.G) <= 48 && colorChannelDelta(got.B, ink.B) <= 48
		}
	}
	if !found {
		seen := map[color.RGBA]bool{}
		for y := 0; y < image.Bounds().Dy() && len(seen) < 8; y++ {
			for x := 0; x < image.Bounds().Dx() && len(seen) < 8; x++ {
				seen[color.RGBAModel.Convert(image.At(x, y)).(color.RGBA)] = true
			}
		}
		t.Logf("want palette color %v, got image colors %v", ink, seen)
		t.Fatal("a +2/-0 commit rendered muted blocks instead of the additions palette")
	}
}

func TestInternalRecoveryHelperDoesNotQueueDiffStatistics(t *testing.T) {
	for _, commit := range []repository.Commit{
		{Hash: "metadata", ShortHash: "metadata", Subject: "lazygitGo workspace metadata", StatsPending: true},
		{Hash: "snapshot", ShortHash: "snapshot", Subject: "After checkout main", StatsPending: true, RecoveryPoint: true},
	} {
		t.Run(commit.Subject, func(t *testing.T) {
			a := newApp(fakeOpener{})
			tester := ui.NewTester(func() {
				a.commitDiffStatBlocks(commit, nil)
			}, 140, 40)
			t.Cleanup(tester.Close)
			tester.Frame()
			if !tester.HasText(tr("Recovery")) {
				t.Fatal("the internal recovery row does not identify itself as recovery structure")
			}
			if len(a.commitCountQueue) != 0 || a.commitCountsBusy {
				t.Fatal("the internal recovery commit entered the expensive commit statistics queue")
			}
		})
	}
}

func rectHasColor(tester *ui.Tester, label string, want s.Color) bool {
	rect, ok := tester.Find(label)
	if !ok {
		return false
	}
	return areaHasColor(tester, rect, want)
}

// areaHasColor reports whether any pixel in rect is close to want.
func areaHasColor(tester *ui.Tester, rect ui.Rect, want s.Color) bool {
	want = want.SRGB()
	ink := color.RGBA{R: want.R, G: want.G, B: want.B, A: 255}
	image := tester.Image()
	for y := max(int(rect.Y), 0); y < min(int(rect.Y+rect.H), image.Bounds().Dy()); y++ {
		for x := max(int(rect.X), 0); x < min(int(rect.X+rect.W), image.Bounds().Dx()); x++ {
			got := color.RGBAModel.Convert(image.At(x, y)).(color.RGBA)
			// Small text is antialiased against the row, so even a stroke's
			// centre can be a blend rather than the exact palette value.
			if colorChannelDelta(got.R, ink.R) <= 48 &&
				colorChannelDelta(got.G, ink.G) <= 48 &&
				colorChannelDelta(got.B, ink.B) <= 48 {
				return true
			}
		}
	}
	return false
}

func colorChannelDelta(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
