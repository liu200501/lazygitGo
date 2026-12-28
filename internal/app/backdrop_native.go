package app

import (
	"errors"
	"slices"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/medieval"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/space"
	"github.com/FleetingEcho/lazygitGo/internal/script"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Some of the app's effects are drawn effects like those a user adds, each one file in a
// package under effects. The app has them compiled in, as they cost far less than when
// they are run step by step, and the dialog for the user's own effects shows the same
// file as an example.

// nativeEffect is such an effect.
func nativeEffect(rate float32, pictures []*draw.Picture, paint func(now scriptMoment, c *draw.Canvas)) func() *scriptProgram {
	return sync.OnceValue(func() *scriptProgram {
		host := &scriptHost{shades: map[string]*scriptShade{}, native: pictures}
		for _, picture := range pictures {
			host.pictures = append(host.pictures, &scriptPicture{w: picture.W, h: picture.H})
		}
		return &scriptProgram{host: host, rate: rate, native: paint}
	})
}

var medievalEffect = nativeEffect(medieval.Rate, medieval.Pictures(), func(_ scriptMoment, c *draw.Canvas) { medieval.Effect(c) })

// spaceEffect takes the user's choice as it draws: one picture is drawn after the other.
var spaceEffect = nativeEffect(space.Rate, space.Pictures(), func(now scriptMoment, c *draw.Canvas) {
	space.Chosen = now.space
	space.Effect(c)
})

// recordNative has an effect of the app draw into the host's list, see record.
func (e *scriptProgram) recordNative(now scriptMoment, at int) (err error) {
	defer func() {
		switch fault := recover().(type) {
		case nil:
		case *script.Error:
			err = fault
		default:
			panic(fault)
		}
	}()
	c := &draw.Canvas{W: float64(now.w), H: float64(now.h), Time: now.seconds, Amount: now.amount, Seed: now.seed, Dark: now.dark, GPU: now.gpu,
		Resting: now.resting, Accent: draw.Color{R: now.accent[0], G: now.accent[1], B: now.accent[2], A: now.accent[3]}, To: nativeSink{e.host}}
	if at >= 0 {
		e.host.native[at].Paint(c)
	} else {
		e.native(now, c)
	}
	return nil
}

// show draws the part r of an effect of the app.
func (e *scriptProgram) show(p *ui.Painter, sheet, r ui.Rect, now scriptMoment, strength float32) {
	if err := e.ready(p, now); err != nil {
		panic(err)
	}
	clipPaint(p, r, panelRadius(p, r, sheet), func() { e.paint(p, sheet, r, strength) })
}

// forget lets go of the pictures, which are painted again when the effect next shows.
func (e *scriptProgram) forget() {
	e.painted, e.frame, e.spare, e.soft = false, nil, nil, nil
	for _, picture := range e.host.pictures {
		picture.canvas, picture.bitmap = nil, nil
	}
}

func paintMedieval(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	moment := scriptNow(p, p.Theme(), now.sheet, now.run(), now.choice.amount)
	moment.resting, moment.seed = now.seconds == 0, now.choice.seed
	medievalEffect().show(p, now.sheet, r, moment, strength)
}

// drawSpaceStars paints the part r of the stars. Every panel shows its own part of one sky.
func drawSpaceStars(p *ui.Painter, r ui.Rect, strength float32) {
	sheet, seconds := backdropSheetOr(r), backdropSeconds(p)
	way := currentStarDirection()
	moment := scriptNow(p, p.Theme(), sheet, seconds, 1)
	moment.resting = seconds == 0
	moment.space = space.Choice{Forward: starFlies.Load(), Speed: starPace(), X: way.x, Y: way.y, Random: way.random}
	if seconds > 0 {
		backdropPace.follow(backdropClock.turn, seconds, moment.space.Speed, 0)
		moment.space.Ahead, moment.space.Sway = backdropPace.ahead, backdropPace.sway
	}
	spaceEffect().show(p, sheet, r, moment, strength)
}

// nativeSink notes what an effect of the app draws, as scriptPackages does for others.
type nativeSink struct{ h *scriptHost }

func (n nativeSink) picture(p *draw.Picture) int {
	at := slices.Index(n.h.native, p)
	if at < 0 || !n.h.window && at >= n.h.at {
		panic(errors.New("an effect draws a picture that is not among its Pictures"))
	}
	return at
}

func (n nativeSink) pictures(of []*draw.Picture) (at []int) {
	for _, p := range of {
		at = append(at, n.picture(p))
	}
	return at
}

func (n nativeSink) shade(code string, values map[string][]float64, pictures []*draw.Picture) *scriptMore {
	return n.h.shade(code, func(use func(name string, v []float64)) {
		for name, v := range values {
			use(name, v)
		}
	}, n.pictures(pictures))
}

func (n nativeSink) Fill(points []draw.Point, color draw.Color) {
	n.h.shape(scriptOp{kind: opFill, color: color}, points)
}

func (n nativeSink) FillDown(points []draw.Point, stops []draw.Stop) { n.h.fillDown(points, stops) }

func (n nativeSink) Box(at draw.Rect, radius float64, color draw.Color) {
	n.h.add(scriptOp{kind: opBox, at: scriptBox(at), alpha: float32(radius), color: color}, 1)
}

func (n nativeSink) Glow(at draw.Rect, radius float64, stops []draw.Stop) {
	n.h.glow(at, radius, stops)
}

func (n nativeSink) Segment(a, b draw.Point, width float64, color draw.Color) {
	n.h.segment(a, b, width, color)
}

func (n nativeSink) Draw(p *draw.Picture, from, to draw.Rect, alpha float64, flip bool) {
	n.h.add(scriptOp{kind: opDraw, at: scriptBox(to), alpha: float32(alpha), flip: flip, more: &scriptMore{picture: n.picture(p), from: scriptBox(from)}}, 1)
}

func (n nativeSink) Shade(code string, at draw.Rect, values map[string][]float64, pictures []*draw.Picture) {
	n.h.add(scriptOp{kind: opShade, at: scriptBox(at), more: n.shade(code, values, pictures)}, 1)
}

func (n nativeSink) ShadeMany(code string, at []draw.Rect, data []float64, stride int, values map[string][]float64, pictures []*draw.Picture) {
	n.h.shadeMany(at, data, int64(stride), func() *scriptMore { return n.shade(code, values, pictures) })
}
