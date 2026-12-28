package app

import (
	_ "embed" // the picture
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The cherry blossom seen level is made as the autumn leaves are: ground covered in petals
// under blossoms so far out of focus that only their light is left, which is a picture
// that TestPaintBlossomPicture paints, and boughs in focus that hang in from the corner.

//go:embed assets/blossom/ground.jpg
var blossomGround []byte

// gardenW and gardenH are the room those twigs take in a window of 1280 by 800, in DIPs:
// about a third of its top.
const gardenW, gardenH = 640, 360

// gardenBlossoms are the twigs in focus, and gardenBehind those just behind them.
var (
	gardenBlossoms = sync.OnceValue(func() blossomSprig {
		return growSprig(121, []blossomTwig{
			{[][2]float64{{655, 18}, {545, 38}, {430, 34}, {320, 58}, {240, 104}}, 12, 10, 0.17},
			{[][2]float64{{655, 118}, {595, 132}, {545, 172}, {515, 228}}, 8, 6, 0.20},
			{[][2]float64{{490, -14}, {450, 40}, {415, 96}, {405, 130}}, 3.5, 4, 0},
			{[][2]float64{{325, -14}, {270, 4}, {205, 8}}, 3, 3, 0},
		}, 17, 0.52)
	})
	gardenBehind = sync.OnceValue(func() blossomSprig {
		return growSprig(122, []blossomTwig{
			{[][2]float64{{655, 70}, {560, 86}, {480, 80}, {390, 100}}, 5, 7, 0.25},
			{[][2]float64{{655, 185}, {620, 205}, {600, 250}}, 4, 3, 0.2},
			{[][2]float64{{655, -10}, {540, -4}, {420, -8}, {330, 6}}, 4, 7, 0.2},
		}, 15, 0.24)
	})
)

// gardenNight and gardenDay are canopyNight and canopyDay for boughs the sun shines on.
var (
	gardenNight = [4]s.Color{s.Hex("#d05f8b"), s.Hex("#f39dbb"), s.Hex("#ffe0ea"), s.Hex("#6b4b46")}
	gardenDay   = [4]s.Color{s.Hex("#d8628e"), s.Hex("#f59fbd"), s.Hex("#ffe2eb"), s.Hex("#77544d")}
)

// gardenPicture is the painted boughs, and what they were painted for.
var gardenPicture struct {
	canvas      *ui.Canvas
	scale       float32
	night, fast bool
}

// gardenBitmap is the boughs at so many pixels for each DIP of their room.
func gardenBitmap(p *ui.Painter, scale float32, night bool) *ui.Bitmap {
	scale = float32(math.Ceil(float64(scale)*4)) / 4
	fast := shadersRun(p)
	shown := &gardenPicture
	if shown.canvas == nil || shown.scale != scale || shown.night != night || shown.fast != fast {
		inks := gardenDay
		if night {
			inks = gardenNight
		}
		w, h := int(gardenW*scale), int(gardenH*scale)
		all := ui.Rect{W: float32(w), H: float32(h)}
		canvas := func(draw func(cp *ui.Painter)) *ui.Canvas {
			made := ui.NewCanvas(w, h)
			made.Draw(p, safeCanvas(draw))
			return made
		}
		blurred := func(layer *ui.Canvas, of lens) *ui.Canvas {
			if !fast {
				return layer
			}
			for _, pass := range of.passes(scale) {
				from := layer.Bitmap()
				layer = canvas(func(cp *ui.Painter) {
					canopyBlur().Draw(cp, all, shader.Options{Images: [4]*ui.Bitmap{from}, Uniforms: pass})
				})
			}
			return layer
		}
		far := blurred(canvas(func(cp *ui.Painter) { gardenBehind().draw(cp, scale, inks) }), lens{wide: 3})
		shown.canvas = canvas(func(cp *ui.Painter) {
			cp.ImageRegion(far.Bitmap(), all, all, ui.ImageOptions{})
			gardenBlossoms().draw(cp, scale, inks)
		})
		shown.scale, shown.night, shown.fast = scale, night, fast
	}
	return shown.canvas.Bitmap()
}

// gardenRoom is where the boughs hang in the window, on the side the user chose, and how
// large they are.
func (now sceneMoment) gardenRoom() (room ui.Rect, size float32) {
	size = min(max(min(now.sheet.H/800, now.sheet.W/1280), 0.5), 1.7)
	room = ui.Rect{X: now.sheet.X + now.sheet.W - gardenW*size, Y: now.sheet.Y, W: gardenW * size, H: gardenH * size}
	if now.choice.left {
		room.X = now.sheet.X
	}
	return room, size
}

// paintBlossoms paints what is behind the petals.
func paintBlossoms(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	night := tints == now.choice.scene.night
	if now.choice.below {
		// Only what the view that shows is painted with is kept.
		gardenPicture.canvas, autumnPictures.view = nil, nil
		paintCanopy(p, r, now, night, strength)
		return
	}
	forgetCanopy()
	flag := func(on bool) float32 {
		if on {
			return 1
		}
		return 0
	}
	time := float32(math.Mod(now.seconds*math.Sqrt(now.choice.speed)+now.sway, 36000))
	// The picture is a pale one, and light text needs the dark behind it.
	bright := float32(1.28)
	if r != now.sheet {
		bright = 0.80
	}
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		if !shadersRun(p) {
			ink := s.Hex("#5d3a56")
			if !night {
				ink = s.Hex("#f6d3df")
			}
			p.Fill(now.sheet, ink.Alpha(0.5*strength), 0)
		} else if view := heldView(p, &blossomGround); view != nil {
			autumnShader().Draw(p, now.sheet, shader.Options{Images: [4]*ui.Bitmap{view}, Uniforms: map[string]any{
				"Strength": 0.92 * strength, "Time": time, "Below": float32(0), "Day": flag(!night), "Mirror": flag(now.choice.left),
				"Bright": bright, "Light": [3]float32{1, 0.78, 0.80}, "Mist": [3]float32{1, 0.96, 0.975}}})
		}
		room, size := now.gardenRoom()
		if room.X > r.X+r.W || room.X+room.W < r.X || room.Y > r.Y+r.H || room.Y+room.H < r.Y {
			return
		}
		// What is written in the narrow panels stays easy to read.
		switch {
		case r.W < 0.4*now.sheet.W:
			strength *= 0.45
		case r != now.sheet && night:
			strength *= 0.62
		case r != now.sheet:
			strength *= 0.8
		}
		bough := gardenBitmap(p, size*p.Scale(), night)
		if bough == nil {
			return
		}
		if !shadersRun(p) {
			w, h := gardenPicture.canvas.Size()
			p.ImageRegion(bough, ui.Rect{W: float32(w), H: float32(h)}, room, ui.ImageOptions{FlipX: now.choice.left, Tint: s.RGB(255, 255, 255).Alpha(strength)})
			return
		}
		blossomShader().Draw(p, room, shader.Options{Images: [4]*ui.Bitmap{bough}, Uniforms: map[string]any{
			"Strength": strength, "Time": time, "Mirror": flag(now.choice.left), "Blow": float32(now.choice.blow)}})
	})
}
