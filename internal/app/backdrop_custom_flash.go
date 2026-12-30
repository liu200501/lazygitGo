package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Light that flashes more than three times in a second over a good part of what
// one looks at can bring on a seizure. An effect is therefore drawn small, off
// screen and ahead of time, and measured as the accessibility guidelines of the
// web do (WCAG 2.3.1): a flash is two opposing changes of a tenth of the full
// brightness, or of a saturated red, and three in a second are the most there may
// be over a quarter of any piece of 320 by 240.
//
// It looks at samples of the time and at the usual amount, so it finds what an
// effect does by itself, and not what one hides on purpose.

// effectFlash is what that found.
type effectFlash string

const (
	flashSteady effectFlash = "steady"
	// flashFast is an effect that flashes once it plays faster than usual.
	flashFast effectFlash = "fast"
	// flashFound flashes as it is, and flashUnsure takes too long to tell.
	flashFound  effectFlash = "flashing"
	flashUnsure effectFlash = "unsure"
	// flashAccepted is one of the last two that the user shows all the same.
	flashAccepted effectFlash = "accepted"
)

// asks reports whether the user has to agree before the effect shows.
func (f effectFlash) asks() bool { return f == flashFound || f == flashUnsure }

// reason tells the user what was found, "" for nothing to say.
func (f effectFlash) reason() string {
	switch f {
	case flashFound:
		return tr("It flashes quickly, which can trigger seizures in people with photosensitive epilepsy")
	case flashUnsure:
		return tr("It is too much work to check for quick flashing, which can trigger seizures")
	case flashFast:
		return tr("It would flash at a higher speed, so it plays at 1.00× at most")
	}
	return ""
}

// flashMark ties what was found to the code it was found in, for the file.
func flashMark(flash effectFlash, source string) string {
	sum := sha256.Sum256([]byte("1\n" + strings.TrimSpace(source)))
	return string(flash) + " " + hex.EncodeToString(sum[:8])
}

// knownFlash is what a file's mark says, "" when it is of other code.
func knownFlash(mark, source string) effectFlash {
	word, _, _ := strings.Cut(mark, " ")
	switch flash := effectFlash(word); flash {
	case flashSteady, flashFast, flashFound, flashUnsure, flashAccepted:
		if mark == flashMark(flash, source) {
			return flash
		}
	}
	return ""
}

const (
	// A picture has a point for each square of 80 of a window of 1280 by 720, and
	// flashPatchWide by flashPatchTall of them are the piece that counts.
	flashWide, flashTall           = 16, 9
	flashCell                      = 80
	flashPatchWide, flashPatchTall = 4, 3
	flashPatchLeast                = flashPatchWide * flashPatchTall / 4
	// flashChanges are more changes in a second than three flashes have.
	flashChanges = 7
	// flashBudget is how long all of it may take.
	flashBudget = 5 * time.Second
)

// flashSpans are the times looked at, as their starts and lengths in seconds. The
// first is what one sees as an effect comes up.
var flashSpans = [...][2]float32{{effectStart, 12}, {60, 2}, {185, 2}, {610, 2}, {1805, 2}, {3620, 2}, {5410, 2}, {7100, 2}}

// flashRun is one stretch of pictures.
type flashRun struct {
	from, speed float32
	dark        bool
	pictures    []*image.RGBA
	// left counts the pictures that are not drawn yet.
	left atomic.Int32
}

// findFlashes measures an effect. draw gives a picture of it at a time.
func findFlashes(ctx context.Context, draw func(seconds float32, dark bool) *image.RGBA) effectFlash {
	ctx, cancel := context.WithTimeout(ctx, flashBudget)
	defer cancel()
	type picture struct {
		run *flashRun
		at  int
	}
	var runs []*flashRun
	var pictures []picture
	for _, speed := range []float32{1, maxTune} {
		for i, span := range flashSpans {
			for _, dark := range []bool{true, false} {
				if speed > 1 && i > 0 && !dark {
					continue // the faster ones are looked at less closely
				}
				count := int(span[1] * backdropRate)
				run := &flashRun{from: span[0], speed: speed, dark: dark, pictures: make([]*image.RGBA, count)}
				run.left.Store(int32(count))
				runs = append(runs, run)
				for at := range count {
					pictures = append(pictures, picture{run, at})
				}
			}
		}
	}
	var next atomic.Int64
	var work sync.WaitGroup
	for range min(max(runtime.NumCPU()/2, 1), 4) {
		work.Go(func() {
			for ctx.Err() == nil {
				n := int(next.Add(1)) - 1
				if n >= len(pictures) {
					return
				}
				p := pictures[n]
				p.run.pictures[p.at] = draw(p.run.from+float32(p.at)*p.run.speed/backdropRate, p.run.dark)
				if p.run.left.Add(-1) == 0 && p.run.speed == 1 && flashes(p.run.pictures) {
					cancel() // nothing else can change the answer
				}
			}
		})
	}
	work.Wait()
	found := flashSteady
	for i, run := range runs {
		switch {
		case run.left.Load() > 0:
			// The first ones, in a dark and a light theme, are the least to know.
			if i < 2 && found == flashSteady {
				found = flashUnsure
			}
		case !flashes(run.pictures):
		case run.speed == 1:
			return flashFound
		case found == flashSteady:
			found = flashFast
		}
	}
	return found
}

// flashTrack follows one value of a point through its changes.
type flashTrack struct {
	low, high float32
	// way is where it last went, 1 up and -1 down.
	way     int
	changes []int
}

// follow takes the value of a picture. least is how much makes a change, and
// counts whether one may count that starts or ends here.
func (t *flashTrack) follow(at int, v, least float32, counts func(low, high float32) bool) {
	if at == 0 {
		t.low, t.high = v, v
		return
	}
	t.low, t.high = min(t.low, v), max(t.high, v)
	switch {
	case t.way <= 0 && v-t.low >= least && counts(t.low, v):
		t.way, t.high = 1, v
	case t.way >= 0 && t.high-v >= least && counts(v, t.high):
		t.way, t.low = -1, v
	default:
		return
	}
	if t.way > 0 {
		t.low = v
	} else {
		t.high = v
	}
	t.changes = append(t.changes, at)
}

// flashes reports whether a run of pictures flashes too often over too large a
// piece.
func flashes(pictures []*image.RGBA) bool {
	const points = flashWide * flashTall
	var light, red [points]flashTrack
	for at, picture := range pictures {
		for i := range points {
			pixel := picture.Pix[picture.PixOffset(i%flashWide, i/flashWide):]
			r, g, b := linearLight(pixel[0]), linearLight(pixel[1]), linearLight(pixel[2])
			// One that stays bright is no flash.
			light[i].follow(at, 0.2126*r+0.7152*g+0.0722*b, 0.1, func(low, _ float32) bool { return low < 0.8 })
			// Red counts by how far it is ahead of the rest, once it is most of it.
			ahead := float32(0)
			if r > 0 && r/(r+g+b) >= 0.8 {
				ahead = max(r-g-b, 0)
			}
			red[i].follow(at, ahead, 20.0/320, func(_, _ float32) bool { return true })
		}
	}
	for _, tracks := range []*[points]flashTrack{&light, &red} {
		// often are the moments at which a point has changed too often in the
		// second before.
		often := make([][points]bool, len(pictures))
		for i := range tracks {
			changes := tracks[i].changes
			for n := flashChanges - 1; n < len(changes); n++ {
				first, last := changes[n-flashChanges+1], changes[n]
				for at := last; at < min(first+backdropRate, len(pictures)); at++ {
					often[at][i] = true
				}
			}
		}
		for at := range often {
			for top := range flashTall - flashPatchTall + 1 {
				for left := range flashWide - flashPatchWide + 1 {
					count := 0
					for y := range flashPatchTall {
						for x := range flashPatchWide {
							if often[at][(top+y)*flashWide+left+x] {
								count++
							}
						}
					}
					if count >= flashPatchLeast {
						return true
					}
				}
			}
		}
	}
	return false
}

// linearLight is the light of an sRGB value.
func linearLight(v uint8) float32 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

// drawEffectSmall draws an effect as findFlashes looks at it, without a GPU. still
// is the part of it that does not move, or nil.
func drawEffectSmall(sh, still *shader.Shader) func(seconds float32, dark bool) *image.RGBA {
	look := func(dark bool) effectMoment {
		return effectMoment{amount: 1, size: ui.Rect{W: flashWide * flashCell, H: flashTall * flashCell}, dark: dark, accent: s.RGB(97, 153, 242)}
	}
	// The ground is the same in all pictures of a theme.
	ground := func(dark bool) func() *ui.Bitmap {
		return sync.OnceValue(func() *ui.Bitmap {
			return ui.NewBitmap(ui.RenderDraw(flashWide, flashTall, 1, func(p *ui.Painter, r ui.Rect) {
				window := s.RGB(255, 255, 255)
				if dark {
					window = s.RGB(24, 26, 31)
				}
				p.Fill(r, window, 0)
				if still != nil {
					still.Draw(p, r, shader.Options{Uniforms: look(dark).uniforms(map[string]any{"StillPiece": []float32{0, 0, flashWide * flashCell, flashTall * flashCell}})})
				}
			}))
		})
	}
	light, dim := ground(false), ground(true)
	return func(seconds float32, dark bool) *image.RGBA {
		under := light()
		if dark {
			under = dim()
		}
		now := look(dark)
		now.seconds = float32(math.Mod(float64(seconds), effectAround))
		return ui.RenderDraw(flashWide, flashTall, 1, func(p *ui.Painter, r ui.Rect) {
			p.ImageRegion(under, r, r, ui.ImageOptions{})
			sh.Draw(p, r, shader.Options{Uniforms: now.uniforms(nil)})
		})
	}
}
