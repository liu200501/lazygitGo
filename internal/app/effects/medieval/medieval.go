// A medieval country, seen aslant from above like an old map: a village along its
// road, fields, a stream and a castle on its mountain. Merchants, soldiers, robbers
// and shepherds go about in it, and what comes of one tale leads to the next.
//
// This is the whole effect in one file, and what the app itself runs for the effect
// Medieval country. Change what you like, and see it in the preview.
package medieval

import (
	"cmp"
	"math"
	"slices"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

// The country itself and the figures are each painted once, on pictures of their own.
var ground, figures = pictures()

func pictures() (ground, figures *draw.Picture) {
	ground = draw.NewPicture(countryW*countryFine, countryH*countryFine, func(c *draw.Canvas) { (&mapPen{p: c, scale: countryFine, mapInks: inksOf(c)}).paintCountry() })
	figures = draw.NewPicture(figuresAcross*figureCell, figuresDown*figureCell, func(c *draw.Canvas) {
		pen := &mapPen{p: c, scale: 1, mapInks: inksOf(c)}
		if c.Dark {
			// They are easier to tell from the dark ground with a pale outline.
			pen.mapInks.line = draw.Hex("#07090d")
		}
		for row := range figureRows {
			for step := range figureSteps + 1 {
				pen.figure(row, step)
			}
		}
	})
	return ground, figures
}

func inksOf(c *draw.Canvas) mapInks {
	if c.Dark {
		return mapNight
	}
	return mapDay
}

// shows is the shader of the ground.
const shows = `package main

var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos / rectSize() * image0Size())
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c*Strength+grain*min(c.a*12, 1), 0, 1)
}
`

// Effect draws one picture: the ground, and whoever moves about on it.
func Effect(c *draw.Canvas) {
	w, h := float32(c.W), float32(c.H)
	// It covers the window; what is too much is cut off, more of it on the left.
	k := max(w/countryW, h/countryH)
	x0, y0 := (w-countryW*k)*0.6, (h-countryH*k)*0.45
	all := draw.Rect{X: float64(x0), Y: float64(y0), W: float64(countryW * k), H: float64(countryH * k)}
	if c.GPU {
		c.Shade(shows, all, nil, ground)
	} else {
		c.Draw(ground, draw.Rect{W: countryW * countryFine, H: countryH * countryFine}, all, 1, false)
	}
	var places []draw.Rect
	var data []float64
	for _, f := range layOutCountry(c, nil, c.Dark) {
		wide := float32(figureWide*f.size) * k
		x, y := x0+float32(f.x)*k-wide/2, y0+float32(f.y)*k-wide*figureFootY/figureCell
		if f.row == figureGlow {
			y = y0 + float32(f.y)*k - wide/2
		}
		at := draw.Rect{X: float64(x), Y: float64(y), W: float64(wide), H: float64(wide)}
		if !c.GPU {
			if f.row != figureGlow {
				column, line := f.row.cell(f.step)
				c.Draw(figures, draw.Rect{X: float64(column * figureCell), Y: float64(line * figureCell), W: figureCell, H: figureCell}, at, f.alpha, f.left)
			}
			continue
		}
		turned, shadow := 0.0, 1.0
		switch f.row {
		case figureGlow:
			turned = 2
		case figureSmoke, figureCrow, figureFlag, figureFire:
			shadow = 0
		}
		if f.left && f.row != figureGlow {
			turned = 1
		}
		places = append(places, at)
		column, line := f.row.cell(f.step)
		data = append(data, float64(column), float64(line), turned, f.alpha, shadow)
	}
	if len(places) > 0 {
		c.ShadeMany(countryShader, places, data, 5, map[string][]float64{"Cells": {float64(figuresAcross), float64(figuresDown)}}, figures)
	}
}

// The country has its tales, one each countryRound seconds, and what comes of one
// leads to the next, see countryTale.next.
//
// In the first a wagon of silver leaves the castle under guard. West of the bridge
// robbers come running from the west. A knight gallops up from the castle and drives
// them off, or the guards do it themselves, or the robbers do not dare, or they make
// off to the west with the wagon before he is there. Then the country is uneasy: few
// are on the roads, the patrols are strong, and a troop marches out to the west after
// them. It comes back with the robbers and the silver, or beaten.
//
// Whoever comes into the country does so over its edge, out of a house or through the
// gate of the castle, and leaves it the same way. No one comes out of the woods.
//
// In peace a messenger may gallop in from the west and up to the castle. Soon
// the gate opens and a troop marches off to the south: a captain with his banner,
// riders, foot soldiers two by two, and their wagons.
//
// In peace merchants come through too, see below, where there is also
// what else happens beside the tales: the wolf at the sheep, and the thief.
//
// Nobody dies in any of them. Later a patrol comes through from the east. All the
// while peasants go about their work, sheep graze, soldiers keep their camp and
// smoke rises.

const (
	// Rate is how many pictures of it show in a second.
	Rate         = 20
	countryRound = 240.0
	// countryStill is the moment it shows where it stands still.
	countryStill = 95.0
	// How fast they go, in units of the country a second.
	countryWalks, countryRides, countryGallops = 22.0, 30.0, 92.0
)

// figureRow is one kind of figure: a row of pictures of its movement.
type figureRow uint8

const (
	figureKnight figureRow = iota
	figureCaptain
	figureRider
	figureSpear
	figureFight
	figureRobber
	figureRobs
	figurePeasant
	figureHoes
	figureSows
	figureGleans
	figureFlees
	figureCaptive
	figureHurt
	figureThief
	// figureSack is the thief with what he took, and at rest the sack on the ground.
	figureSack
	figureChases
	figureShepherd
	figureDrives
	figureWolf
	figureTrots
	figureWares
	figureTrader
	figureAtones
	// figureVillager goes about the village, and figureTalks is he as he speaks.
	// figureAnswers is a peasant whom the watch has stopped.
	figureVillager
	figureTalks
	figureAnswers
	figureWife
	figureWifeTalks
	figureDrinks
	figureLantern
	figureCart
	figureDray
	figureSheep
	figureFlag
	figureFire
	figureCrow
	figureSmoke
	figureRows
	// figureGlow is the light of a torch, which has no picture.
	figureGlow
)

const (
	// figureSteps is how many pictures a movement has; one more shows the figure at rest.
	figureSteps = 8
	// figureCell is how large a picture is, in pixels, and figureUnit a length in it: a
	// man is some 1.6 high. figureWide is how large it shows in the country.
	figureCell, figureUnit, figureWide = 128, 43.0, 62.0
	// figureFootX and figureFootY are where in its picture a figure stands.
	figureFootX, figureFootY = 60.0, 120.0
)

// countryFigure is one of the moment, whose feet are at x and y.
type countryFigure struct {
	row  figureRow
	step int
	x, y float64
	// size is 1 for the usual, and left is set where it faces that way.
	size, alpha float64
	left        bool
}

// The pictures stand in two columns of rows, as one would be higher than a picture may be.
const figuresAcross, figuresDown = 2 * (figureSteps + 1), (int(figureRows) + 1) / 2

// cell is where the picture of a movement is among them.
func (row figureRow) cell(step int) (column, line int) {
	return step + int(row)/figuresDown*(figureSteps+1), int(row) % figuresDown
}

// limb is a leg or an arm through points, in one color with an outline.
func (m *mapPen) limb(width float64, ink draw.Color, points ...mapPoint) {
	m.quill(points, width+3.4, m.mapInks.line)
	m.quill(points, width, ink)
}

// figure paints a picture of the atlas.
func (m *mapPen) figure(row figureRow, step int) {
	const u = figureUnit
	column, down := row.cell(step)
	left, foot := float64(column*figureCell)+figureFootX, float64(down*figureCell)+figureFootY
	at := func(x, y float64) mapPoint { return mapPoint{left + x*u, foot + y*u} }
	all := func(points ...mapPoint) []mapPoint {
		out := make([]mapPoint, len(points))
		for i, q := range points {
			out[i] = at(q[0], q[1])
		}
		return out
	}
	rests := step == figureSteps
	switch row {
	case figureFight, figureRobs, figureDrives, figureTalks, figureAnswers, figureWifeTalks:
		// They stand where they are, and only their arms move.
		rests = true
	}
	phase := 2 * math.Pi * float64(step) / figureSteps
	line := m.mapInks.line
	const thin = 2.2

	// leg goes from the hip to a foot that swings, bent at its knee.
	leg := func(hipX, hipY, swing, lift, knee, turn, width float64, ink draw.Color) {
		sin, cos := math.Sincos(phase + turn)
		if rests {
			sin, cos = 0.12*math.Copysign(1, math.Sin(turn+0.4)), -1
		}
		fx, fy := hipX+swing*sin, -lift*max(cos, 0)
		m.limb(width*u, ink, at(hipX, hipY), at((hipX+fx)/2+knee*max(cos, 0.15), (hipY+fy)/2), at(fx, fy))
	}
	bob := 0.0
	if !rests {
		bob = -0.035 * math.Abs(math.Sin(phase))
	}

	horse := func(coat draw.Color, cloth *draw.Color) {
		far := shade(coat, 0.72)
		leg(-0.36, -0.62, 0.24, 0.16, -0.1, math.Pi/2, 0.085, far)
		leg(0.44, -0.62, 0.24, 0.18, 0.1, math.Pi*1.5, 0.08, far)
		sway := 0.05 * math.Sin(phase)
		m.paint(shade(coat, 0.5), thin, m.curve(all(mapPoint{-0.52, -0.98 + bob}, mapPoint{-0.76 - sway, -0.82}, mapPoint{-0.8 - sway, -0.42}, mapPoint{-0.66 - sway, -0.5}, mapPoint{-0.56, -0.78}), true)...)
		leg(-0.42, -0.62, 0.24, 0.16, -0.1, math.Pi*1.5, 0.095, coat)
		leg(0.4, -0.62, 0.24, 0.18, 0.1, math.Pi/2, 0.09, coat)
		nod := bob + 0.03*math.Sin(phase*2)
		m.paint(coat, thin, m.curve(all(mapPoint{1.06, -1.13 + nod}, mapPoint{1.02, -1.27 + nod}, mapPoint{0.88, -1.44 + nod}, mapPoint{0.8, -1.58 + nod}, mapPoint{0.72, -1.46 + nod}, mapPoint{0.54, -1.27 + nod},
			mapPoint{0.34, -1.04 + bob}, mapPoint{0.02, -0.97 + bob}, mapPoint{-0.34, -1.04 + bob}, mapPoint{-0.54, -0.92 + bob}, mapPoint{-0.56, -0.68 + bob}, mapPoint{-0.36, -0.52 + bob}, mapPoint{0.06, -0.46 + bob},
			mapPoint{0.42, -0.52 + bob}, mapPoint{0.6, -0.76 + bob}, mapPoint{0.72, -1.06 + nod}, mapPoint{0.86, -1.13 + nod}, mapPoint{0.98, -1.05 + nod}), true)...)
		if cloth != nil {
			body := m.curve(all(mapPoint{0.74, -1.47 + nod}, mapPoint{0.54, -1.29 + nod}, mapPoint{0.34, -1.06 + bob}, mapPoint{0, -0.99 + bob}, mapPoint{-0.36, -1.06 + bob}, mapPoint{-0.57, -0.92 + bob}, mapPoint{-0.64 - sway, -0.34}), false)
			for i := range 5 {
				x := -0.64 + 0.26*float64(i)
				body = append(body, m.curve(all(mapPoint{x - sway, -0.34}, mapPoint{x + 0.13 - sway, -0.24}, mapPoint{x + 0.26 - sway, -0.34}), false)...)
			}
			body = append(body, m.curve(all(mapPoint{0.66, -0.36}, mapPoint{0.68, -0.8}, mapPoint{0.8, -1.12 + nod}), false)...)
			m.paint(*cloth, thin, body...)
			m.fill(all(mapPoint{-0.63, -0.52}, mapPoint{0.66, -0.52}, mapPoint{0.66, -0.43}, mapPoint{-0.64, -0.43}), m.ochre)
		} else {
			m.quill(m.curve(all(mapPoint{0.76, -1.52 + nod}, mapPoint{0.54, -1.27 + nod}, mapPoint{0.36, -1.06 + bob}), false), 0.12*u, shade(coat, 0.5))
			m.plate(shade(m.red, 0.8), 1.8, all(mapPoint{-0.24, -1.02 + bob}, mapPoint{0.24, -1.02 + bob}, mapPoint{0.2, -0.74 + bob}, mapPoint{-0.2, -0.74 + bob})...)
		}
		m.quill(all(mapPoint{0.96, -1.12 + nod}, mapPoint{0.6, -1.14 + nod}, mapPoint{0.24, -1.26 + bob}), 1.8, line)
		eye := at(0.86, -1.32+nod)
		m.p.Box(draw.Rect{X: eye[0] - 1.6, Y: eye[1] - 1.6, W: 3.2, H: 3.2}, 1.6, line)
	}
	// flag flies from a pole's head.
	flag := func(x, y, long, high float64, ink draw.Color) {
		wave := func(t float64) float64 { return 0.055 * t * math.Sin(phase-5*t) }
		var points []mapPoint
		for i := range 7 {
			t := float64(i) / 6
			points = append(points, mapPoint{x - long*t, y + 0.25*high*t + wave(t)*1.6})
		}
		for i := range 7 {
			t := 1 - float64(i)/6
			points = append(points, mapPoint{x - long*t, y + high*(1-0.25*t) + wave(t)*1.6})
		}
		m.paint(ink, thin, all(points...)...)
	}
	head := func(x, y float64, helmet int) {
		m.paint(m.skin, 1.8, m.curve(all(mapPoint{x - 0.1, y}, mapPoint{x, y - 0.13}, mapPoint{x + 0.12, y - 0.02}, mapPoint{x + 0.08, y + 0.13}, mapPoint{x - 0.08, y + 0.12}), true)...)
		switch helmet {
		case 0:
			m.plate(m.steel, thin, all(mapPoint{x - 0.14, y + 0.17}, mapPoint{x - 0.16, y - 0.06}, mapPoint{x - 0.04, y - 0.25}, mapPoint{x + 0.1, y - 0.12}, mapPoint{x + 0.2, y + 0.02}, mapPoint{x + 0.12, y + 0.17})...)
			m.line(2.4, all(mapPoint{x, y - 0.04}, mapPoint{x + 0.17, y - 0.01})...)
		case 1:
			// A kettle hat, with its brim.
			m.paint(m.steel, 1.8, m.curve(all(mapPoint{x - 0.12, y - 0.05}, mapPoint{x - 0.08, y - 0.2}, mapPoint{x + 0.08, y - 0.2}, mapPoint{x + 0.12, y - 0.05}), true)...)
			m.limb(0.05*u, m.steel, at(x-0.2, y-0.02), at(x, y-0.07), at(x+0.2, y-0.02))
		case 2:
			m.paint(shade(m.mapInks.tree, 0.7), 1.8, m.curve(all(mapPoint{x - 0.17, y + 0.16}, mapPoint{x - 0.15, y - 0.12}, mapPoint{x + 0.02, y - 0.2}, mapPoint{x + 0.08, y - 0.08}, mapPoint{x - 0.02, y + 0.06}), true)...)
		case 3:
			m.limb(0.055*u, m.thatch, at(x-0.22, y-0.05), at(x, y-0.11), at(x+0.22, y-0.05))
			m.paint(m.thatch, 1.8, m.curve(all(mapPoint{x - 0.09, y - 0.09}, mapPoint{x, y - 0.24}, mapPoint{x + 0.09, y - 0.09}), true)...)
		case 5:
			// A merchant's cap, which hangs over at the back.
			m.paint(m.blue, 1.8, m.curve(all(mapPoint{x + 0.13, y - 0.05}, mapPoint{x + 0.08, y - 0.2}, mapPoint{x - 0.16, y - 0.22}, mapPoint{x - 0.26, y - 0.04}, mapPoint{x - 0.12, y - 0.06}), true)...)
		}
	}
	shield := func(x, y float64, ink draw.Color) {
		m.paint(ink, thin, m.curve(all(mapPoint{x - 0.19, y - 0.24}, mapPoint{x, y - 0.28}, mapPoint{x + 0.19, y - 0.24}, mapPoint{x + 0.17, y + 0.06}, mapPoint{x, y + 0.28}, mapPoint{x - 0.17, y + 0.06}), true)...)
		m.quill(all(mapPoint{x, y - 0.24}, mapPoint{x, y + 0.24}), 2.6, m.steel)
		m.quill(all(mapPoint{x - 0.15, y - 0.06}, mapPoint{x + 0.15, y - 0.06}), 2.6, m.steel)
	}
	// mounted is who sits on the horse.
	mounted := func(coat, targe draw.Color, helmet int) {
		m.limb(0.12*u, shade(m.steel, 0.7), at(0.02, -1.02+bob), at(0.2, -0.76+bob), at(0.14, -0.46+bob), at(0.26, -0.43+bob))
		m.paint(coat, thin, m.curve(all(mapPoint{-0.2, -1.58 + bob}, mapPoint{0, -1.64 + bob}, mapPoint{0.17, -1.56 + bob}, mapPoint{0.17, -1.25 + bob}, mapPoint{0.24, -0.92 + bob}, mapPoint{0, -0.86 + bob}, mapPoint{-0.26, -0.94 + bob}, mapPoint{-0.18, -1.25 + bob}), true)...)
		m.limb(0.1*u, coat, at(0.08, -1.5+bob), at(0.2, -1.28+bob), at(0.32, -1.3+bob))
		head(0.01, -1.76+bob, helmet)
		shield(-0.1, -1.3+bob, targe)
	}
	// man is one on foot. reach is how his arm goes, NaN where he only walks.
	man := func(coat, hose draw.Color, helmet int) {
		leg(0.02, -0.68, 0.24, 0.1, 0.07, math.Pi, 0.1, shade(hose, 0.75))
		leg(-0.02, -0.68, 0.24, 0.1, 0.07, 0, 0.11, hose)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.17, -1.2 + bob}, mapPoint{0, -1.27 + bob}, mapPoint{0.16, -1.2 + bob}, mapPoint{0.16, -0.9 + bob}, mapPoint{0.23, -0.58 + bob}, mapPoint{0, -0.54 + bob}, mapPoint{-0.23, -0.58 + bob}, mapPoint{-0.16, -0.9 + bob}), true)...)
		m.quill(all(mapPoint{-0.16, -0.86 + bob}, mapPoint{0.16, -0.86 + bob}), 2.6, line)
		head(0.01, -1.4+bob, helmet)
	}
	// strike is the turn of a weapon that is raised slowly and falls fast.
	beat := float64(step%figureSteps) / figureSteps
	// says is how high a hand is raised by one who speaks.
	says := 0.0
	if step < figureSteps {
		says = 0.5 - 0.5*math.Cos(phase)
	}
	strike := -1.9 + 1.0*beat
	if beat > 0.6 {
		strike = -1.3 + 1.7*(beat-0.6)/0.15
		strike = min(strike, 0.4) - 1.6*max(beat-0.75, 0)/0.25
	}
	arm := func(coat draw.Color, long float64, blade draw.Color, width float64) {
		sin, cos := math.Sincos(strike)
		hx, hy := 0.08+0.32*cos, -1.12+0.32*sin
		m.limb(width*u, blade, at(hx-0.08*cos, hy-0.08*sin), at(hx+long*cos, hy+long*sin))
		m.limb(0.1*u, coat, at(0.04, -1.14), at(hx, hy))
	}

	switch row {
	case figureKnight:
		horse(m.steel, &m.red)
		m.limb(0.035*u, m.thatch, at(0.36, -0.86+bob), at(0.2, -2.62+bob))
		flag(0.2, -2.56+bob, 0.6, 0.26, m.ochre)
		mounted(m.red, m.ochre, 0)
	case figureCaptain:
		horse(shade(m.horse, 0.7), &m.blue)
		m.limb(0.035*u, m.thatch, at(0.3, -0.86+bob), at(0.24, -2.68+bob))
		flag(0.24, -2.64+bob, 0.86, 0.56, m.blue)
		m.quill(all(mapPoint{0.2, -2.32 + bob}, mapPoint{-0.4, -2.2 + bob}), 0.09*u, m.ochre)
		mounted(m.blue, m.blue, 0)
	case figureRider:
		horse(m.horse, nil)
		m.limb(0.03*u, m.thatch, at(0.36, -0.9+bob), at(0.24, -2.42+bob))
		m.plate(m.steel, 1.8, all(mapPoint{0.19, -2.4 + bob}, mapPoint{0.23, -2.66 + bob}, mapPoint{0.29, -2.4 + bob})...)
		mounted(shade(m.wall, 0.9), m.blue, 1)
	case figureSpear:
		m.limb(0.03*u, m.thatch, at(0.28, -0.3+bob), at(0.2, -2.1+bob))
		m.plate(m.steel, 1.8, all(mapPoint{0.15, -2.08 + bob}, mapPoint{0.19, -2.32 + bob}, mapPoint{0.25, -2.08 + bob})...)
		man(m.blue, shade(m.horse, 0.9), 1)
		m.limb(0.1*u, m.blue, at(0.06, -1.14+bob), at(0.16, -0.94+bob), at(0.25, -1.06+bob))
		shield(-0.1, -0.94+bob, m.blue)
	case figureFight:
		man(m.blue, shade(m.horse, 0.9), 1)
		arm(m.blue, 0.72, m.steel, 0.05)
		shield(0.2, -0.86, m.blue)
	case figureRobber:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.055*u, m.thatch, at(0.02, -0.8+bob), at(0.62, -1.3+bob))
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.12+bob), at(0.12, -0.9+bob), at(0.26, -0.98+bob))
	case figureRobs:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		arm(shade(m.mapInks.tree, 0.85), 0.66, m.thatch, 0.075)
	case figurePeasant:
		m.paint(m.thatch, thin, m.curve(all(mapPoint{-0.42, -1.3 + bob}, mapPoint{-0.2, -1.46 + bob}, mapPoint{-0.06, -1.2 + bob}, mapPoint{-0.16, -0.84 + bob}, mapPoint{-0.4, -0.9 + bob}), true)...)
		man(shade(m.ochre, 0.8), shade(m.rock, 0.8), 3)
		m.limb(0.1*u, shade(m.ochre, 0.8), at(0.04, -1.14+bob), at(0.12, -0.92+bob), at(0.02, -0.96+bob))
	case figureHoes, figureSows, figureGleans, figureFlees, figureAtones:
		m.farmer(row, step, at, leg)
	case figureVillager, figureTalks, figureAnswers:
		coat := shade(m.rock, 1.1)
		if row == figureAnswers {
			// It is he who was on his way, with his pack.
			coat = shade(m.ochre, 0.8)
			m.paint(m.thatch, thin, m.curve(all(mapPoint{-0.42, -1.3}, mapPoint{-0.2, -1.46}, mapPoint{-0.06, -1.2}, mapPoint{-0.16, -0.84}, mapPoint{-0.4, -0.9}), true)...)
		}
		man(coat, shade(m.horse, 0.9), 3)
		if row == figureVillager {
			m.limb(0.1*u, coat, at(0.02, -1.13+bob), at(0.05, -0.88+bob), at(0.12, -0.68+bob))
			return
		}
		m.limb(0.1*u, coat, at(0.04, -1.13), at(0.2, -0.95), at(0.38+0.1*says, -1.0-0.24*says))
		m.limb(0.07*u, m.skin, at(0.38+0.1*says, -1.0-0.24*says), at(0.43+0.1*says, -1.03-0.26*says))
	case figureWife, figureWifeTalks:
		leg(0.05, -0.4, 0.13, 0.05, 0.03, math.Pi, 0.09, shade(m.horse, 0.7))
		leg(-0.05, -0.4, 0.13, 0.05, 0.03, 0, 0.09, m.horse)
		dress := shade(m.red, 0.85)
		m.paint(dress, thin, m.curve(all(mapPoint{-0.14, -1.18 + bob}, mapPoint{0, -1.24 + bob}, mapPoint{0.14, -1.18 + bob}, mapPoint{0.13, -0.86 + bob}, mapPoint{0.29, -0.14 + bob}, mapPoint{0, -0.09 + bob}, mapPoint{-0.29, -0.14 + bob}, mapPoint{-0.13, -0.86 + bob}), true)...)
		m.paint(m.wall, 1.6, all(mapPoint{0.0, -0.84 + bob}, mapPoint{0.12, -0.84 + bob}, mapPoint{0.24, -0.26 + bob}, mapPoint{0.02, -0.24 + bob})...)
		// The kerchief, and the basket on her arm.
		m.paint(m.wall, 1.8, m.curve(all(mapPoint{-0.16, -1.2 + bob}, mapPoint{-0.17, -1.42 + bob}, mapPoint{0, -1.55 + bob}, mapPoint{0.12, -1.42 + bob}, mapPoint{0.06, -1.22 + bob}), true)...)
		m.paint(m.skin, 1.6, m.curve(all(mapPoint{0, -1.36 + bob}, mapPoint{0.06, -1.46 + bob}, mapPoint{0.13, -1.36 + bob}, mapPoint{0.07, -1.25 + bob}), true)...)
		m.paint(m.thatch, 1.8, all(mapPoint{-0.3, -0.76 + bob}, mapPoint{-0.02, -0.76 + bob}, mapPoint{-0.06, -0.56 + bob}, mapPoint{-0.26, -0.56 + bob})...)
		m.limb(0.09*u, dress, at(-0.06, -1.1+bob), at(-0.17, -0.8+bob))
		if row == figureWifeTalks {
			m.limb(0.09*u, dress, at(0.05, -1.1), at(0.19, -0.95), at(0.34+0.08*says, -1.02-0.2*says))
			m.limb(0.065*u, m.skin, at(0.34+0.08*says, -1.02-0.2*says), at(0.39+0.08*says, -1.05-0.22*says))
		}
	case figureDrinks:
		// He sits on a log. The mug goes from his knee to his mouth, and back.
		m.limb(0.26*u, m.horse, at(-0.26, -0.2), at(0.08, -0.2))
		coat, hose := shade(m.rock, 0.95), shade(m.horse, 0.75)
		m.limb(0.11*u, hose, at(-0.05, -0.42), at(0.27, -0.44), at(0.27, 0), at(0.36, 0))
		m.paint(coat, thin, m.curve(all(mapPoint{-0.17, -0.96}, mapPoint{0, -1.03}, mapPoint{0.14, -0.95}, mapPoint{0.13, -0.66}, mapPoint{0.1, -0.36}, mapPoint{-0.2, -0.36}, mapPoint{-0.18, -0.68}), true)...)
		head(0.02, -1.16, 3)
		up := 0.0
		if step < figureSteps {
			up = min(1.6*math.Sin(math.Pi*(beat+0.5/figureSteps)), 1)
		}
		hx, hy := 0.3-0.02*up, -0.6-0.5*up
		m.limb(0.1*u, coat, at(0.03, -0.9), at(0.16+0.08*up, -0.68-0.05*up), at(hx, hy))
		m.plate(m.ochre, 1.6, all(mapPoint{hx - 0.04, hy - 0.1}, mapPoint{hx + 0.12, hy - 0.1}, mapPoint{hx + 0.12, hy + 0.1}, mapPoint{hx - 0.04, hy + 0.1})...)
	case figureLantern:
		man(m.blue, shade(m.horse, 0.9), 1)
		// At rest he holds it up, to see who is before him.
		hx, hy := 0.3, -0.95+bob
		if step == figureSteps {
			hx, hy = 0.46, -1.36
		}
		m.limb(0.1*u, m.blue, at(0.05, -1.13+bob), at(0.2, (-1.13+hy)/2-0.02), at(hx, hy))
		m.quill(all(mapPoint{hx, hy}, mapPoint{hx, hy + 0.12}), 2.6, line)
		m.plate(m.steel, 1.8, all(mapPoint{hx - 0.1, hy + 0.36}, mapPoint{hx - 0.09, hy + 0.14}, mapPoint{hx + 0.09, hy + 0.14}, mapPoint{hx + 0.1, hy + 0.36})...)
		m.fill(all(mapPoint{hx - 0.055, hy + 0.32}, mapPoint{hx - 0.05, hy + 0.18}, mapPoint{hx + 0.05, hy + 0.18}, mapPoint{hx + 0.055, hy + 0.32}), m.ochre)
		shield(-0.1, -0.94+bob, m.blue)
	case figureCaptive:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.02, -1.12+bob), at(0.1, -0.86+bob), at(0.32, -0.84+bob))
		m.limb(0.09*u, m.wall, at(0.26, -0.94+bob), at(0.27, -0.76+bob))
	case figureHurt:
		man(m.blue, shade(m.horse, 0.9), 4)
		m.limb(0.07*u, m.wall, at(-0.12, -1.47+bob), at(0.13, -1.45+bob))
		m.limb(0.07*u, m.wall, at(-0.12, -1.18+bob), at(0.14, -0.86+bob))
		m.limb(0.045*u, m.horse, at(0.42, 0), at(0.34, -1.08+bob))
		m.limb(0.1*u, m.blue, at(0.08, -1.12+bob), at(0.18, -0.9+bob), at(0.35, -0.98+bob))
	case figureThief:
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		// On tiptoe, with his hands before him.
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.12+bob), at(0.2, -0.92+bob), at(0.4, -1.08+bob))
	case figureSack:
		if rests {
			m.paint(m.wall, thin, m.curve(all(mapPoint{-0.3, 0}, mapPoint{-0.34, -0.3}, mapPoint{-0.08, -0.5}, mapPoint{0.02, -0.66}, mapPoint{0.12, -0.5}, mapPoint{0.32, -0.28}, mapPoint{0.28, 0}), true)...)
			m.quill(all(mapPoint{-0.08, -0.5}, mapPoint{0.12, -0.5}), 2.6, line)
			return
		}
		m.paint(m.wall, thin, m.curve(all(mapPoint{0.02, -1.24 + bob}, mapPoint{-0.24, -1.62 + bob}, mapPoint{-0.62, -1.56 + bob}, mapPoint{-0.74, -1.12 + bob}, mapPoint{-0.5, -0.78 + bob}, mapPoint{-0.2, -0.86 + bob}), true)...)
		man(shade(m.mapInks.tree, 0.85), shade(m.horse, 0.7), 2)
		m.limb(0.1*u, shade(m.mapInks.tree, 0.85), at(0.06, -1.1+bob), at(0.2, -1.0+bob), at(0.04, -1.24+bob))
	case figureChases:
		man(shade(m.ochre, 0.8), shade(m.rock, 0.8), 3)
		arm(shade(m.ochre, 0.8), 0.8, m.horse, 0.06)
	case figureShepherd, figureDrives:
		cloak := shade(m.straw, 0.72)
		if row == figureShepherd {
			m.limb(0.045*u, m.horse, at(0.32, 0), at(0.3, -1.6+bob))
			m.limb(0.045*u, m.horse, m.curve(all(mapPoint{0.3, -1.58 + bob}, mapPoint{0.32, -1.78 + bob}, mapPoint{0.46, -1.76 + bob}, mapPoint{0.45, -1.62 + bob}), false)...)
		}
		man(cloak, shade(m.horse, 0.9), 3)
		if row == figureDrives {
			arm(cloak, 0.95, m.horse, 0.05)
		} else {
			m.limb(0.1*u, cloak, at(0.06, -1.12+bob), at(0.18, -0.92+bob), at(0.3, -1.02+bob))
		}
	case figureWolf:
		coat := shade(m.steel, 0.52)
		far := shade(coat, 0.7)
		leg(-0.34, -0.44, 0.24, 0.12, -0.07, math.Pi/2, 0.075, far)
		leg(0.36, -0.44, 0.24, 0.12, 0.07, math.Pi*1.5, 0.075, far)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.5, -0.66 + bob}, mapPoint{-0.76, -0.5}, mapPoint{-1.02, -0.26}, mapPoint{-0.84, -0.3}, mapPoint{-0.52, -0.48 + bob}), true)...)
		leg(-0.4, -0.44, 0.24, 0.12, -0.07, math.Pi*1.5, 0.085, coat)
		leg(0.32, -0.44, 0.24, 0.12, 0.07, math.Pi/2, 0.085, coat)
		m.paint(coat, thin, m.curve(all(mapPoint{-0.56, -0.56 + bob}, mapPoint{-0.4, -0.74 + bob}, mapPoint{0.1, -0.72 + bob}, mapPoint{0.4, -0.86 + bob}, mapPoint{0.62, -0.9 + bob}, mapPoint{0.8, -0.74 + bob}, mapPoint{1.04, -0.62 + bob},
			mapPoint{0.98, -0.52 + bob}, mapPoint{0.72, -0.54 + bob}, mapPoint{0.5, -0.42 + bob}, mapPoint{0, -0.38 + bob}, mapPoint{-0.4, -0.38 + bob}), true)...)
		m.plate(coat, 1.8, all(mapPoint{0.5, -0.88 + bob}, mapPoint{0.52, -1.1 + bob}, mapPoint{0.68, -0.88 + bob})...)
		m.limb(0.05*u, m.wall, at(0.76, -0.55+bob), at(0.96, -0.55+bob))
		eye := at(0.72, -0.76+bob)
		m.p.Box(draw.Rect{X: eye[0] - 1.8, Y: eye[1] - 1.8, W: 3.6, H: 3.6}, 1.8, m.ochre)
	case figureTrader:
		man(shade(m.red, 0.95), shade(m.rock, 0.7), 5)
		m.limb(0.13*u, m.ochre, at(-0.14, -0.72+bob), at(-0.12, -0.64+bob))
		m.limb(0.04*u, m.horse, at(0.36, 0), at(0.3, -1.3+bob))
		m.limb(0.1*u, shade(m.red, 0.95), at(0.06, -1.12+bob), at(0.18, -0.92+bob), at(0.31, -1.0+bob))
	case figureCart, figureWares:
		m.limb(0.05*u, m.horse, at(0.7, -0.5), at(1.45, -0.62))
		wheel := func(x, y float64) {
			var rim []mapPoint
			for i := range 17 {
				sin, cos := math.Sincos(2 * math.Pi * float64(i) / 16)
				rim = append(rim, at(x+0.3*cos, y+0.3*sin))
			}
			m.fill(rim, line.Alpha(0.25))
			m.quill(rim, 0.13*u, line)
			m.quill(rim, 0.055*u, shade(m.horse, 1.3))
			for i := range 4 {
				sin, cos := math.Sincos(phase/8 + math.Pi/4*float64(i))
				m.quill([]mapPoint{at(x-0.27*cos, y-0.27*sin), at(x+0.27*cos, y+0.27*sin)}, 3, line)
			}
		}
		m.plate(m.horse, thin, all(mapPoint{-0.92, -0.42}, mapPoint{0.78, -0.42}, mapPoint{0.86, -0.78}, mapPoint{-1, -0.78})...)
		m.line(1.6, all(mapPoint{-0.95, -0.6}, mapPoint{0.8, -0.6})...)
		cover := m.curve(all(mapPoint{-1, -0.78}, mapPoint{-0.96, -1.3}, mapPoint{-0.7, -1.52}, mapPoint{-0.1, -1.46}, mapPoint{0.5, -1.52}, mapPoint{0.78, -1.3}, mapPoint{0.84, -0.78}), false)
		m.paint(m.wall, thin, cover...)
		if row == figureWares {
			// The merchants' covers are striped, and barrels hang at the side.
			for _, x := range []float64{-0.78, -0.32, 0.16, 0.6} {
				m.quill(m.curve(all(mapPoint{x - 0.04, -0.82}, mapPoint{x + 0.03, -1.12}, mapPoint{x, -1.4}), false), 0.2*u, m.red)
			}
		}
		for _, x := range []float64{-0.6, -0.1, 0.42} {
			m.quill(m.curve(all(mapPoint{x - 0.05, -0.8}, mapPoint{x + 0.03, -1.15}, mapPoint{x, -1.46}), false), 1.8, line.Alpha(0.7))
		}
		wheel(-0.55, -0.3)
		wheel(0.45, -0.3)
	case figureDray:
		horse(shade(m.horse, 1.2), nil)
	case figureSheep, figureTrots:
		graze := 0.1 * math.Sin(phase)
		for i, x := range []float64{-0.24, -0.1, 0.14, 0.26} {
			swing := 0.0
			if row == figureTrots {
				graze = -0.12 + 0.03*math.Sin(phase*2)
				swing = 0.11 * math.Sin(phase+math.Pi*float64(i))
			}
			m.limb(0.05*u, shade(line, 1), at(x, -0.25), at(x+swing, 0))
		}
		m.paint(shade(m.wall, 1.12), thin, m.curve(all(mapPoint{-0.4, -0.4}, mapPoint{-0.3, -0.62}, mapPoint{-0.08, -0.6}, mapPoint{0.1, -0.66}, mapPoint{0.32, -0.56}, mapPoint{0.38, -0.36}, mapPoint{0.2, -0.2}, mapPoint{0, -0.24}, mapPoint{-0.24, -0.18}), true)...)
		m.paint(shade(m.rock, 0.6), 1.8, m.curve(all(mapPoint{0.34, -0.5 + graze}, mapPoint{0.5, -0.44 + graze}, mapPoint{0.6, -0.24 + graze}, mapPoint{0.5, -0.2 + graze}, mapPoint{0.36, -0.32 + graze}), true)...)
	case figureFlag:
		m.limb(0.035*u, m.thatch, at(0.6, 0), at(0.6, -1.5))
		flag(0.6, -1.46, 1.3, 0.62, m.red)
	case figureFire:
		m.limb(0.09*u, m.horse, at(-0.3, 0), at(0.3, -0.12))
		m.limb(0.09*u, m.horse, at(0.3, 0), at(-0.3, -0.12))
		for i, ink := range []draw.Color{m.red, draw.Hex("#f08a2c"), draw.Hex("#ffd769")} {
			k := 1 - 0.3*float64(i)
			lick := 0.08 * math.Sin(phase+float64(i))
			m.fill(m.curve(all(mapPoint{-0.24 * k, -0.12}, mapPoint{-0.2 * k, -0.4 * k}, mapPoint{lick, (-0.85 + lick) * k}, mapPoint{0.18 * k, -0.42 * k}, mapPoint{0.24 * k, -0.12}), true), ink)
		}
	case figureCrow:
		flap := 0.34 * math.Sin(phase)
		m.fill(m.curve(all(mapPoint{-0.4, -1.02}, mapPoint{0, -1.1}, mapPoint{0.36, -1.04}, mapPoint{0, -0.94}), true), line)
		m.fill(m.curve(all(mapPoint{-0.14, -1.05}, mapPoint{-0.34, -1.1 - flap*2}, mapPoint{0.02, -1.08 - flap}, mapPoint{0.16, -1.05}), true), line)
	case figureSmoke:
		m.fill(m.curve(all(mapPoint{-0.4, -0.9}, mapPoint{-0.24, -1.26}, mapPoint{0.12, -1.3}, mapPoint{0.4, -1.02}, mapPoint{0.28, -0.7}, mapPoint{-0.1, -0.6}), true), shade(m.steel, 1.08))
	}
}

// farmer paints one who works in the fields, bent over it, or runs from them. at
// is a place in the picture, and leg paints a leg that walks.
func (m *mapPen) farmer(row figureRow, step int, at func(x, y float64) mapPoint, leg func(hipX, hipY, swing, lift, knee, turn, width float64, ink draw.Color)) {
	const u = figureUnit
	coat, hose := shade(m.rock, 0.95), shade(m.horse, 0.9)
	// Who once was a thief still has his hood.
	atones := row == figureAtones
	if atones {
		row, coat = figureSows, shade(m.mapInks.tree, 0.85)
	}
	beat, phase := float64(step)/figureSteps, 2*math.Pi*float64(step)/figureSteps
	rests := step == figureSteps
	// lean is how far the back is bent.
	lean, walks := 0.12, true
	// raised is how high the hoe is: it goes up slowly and falls fast.
	raised := easeIn(beat / 0.5)
	if beat > 0.5 {
		raised = max(1-(beat-0.5)/0.12, 0)
	}
	switch row {
	case figureHoes:
		walks = false
		lean = 0.95 - 1.15*raised
		if rests {
			lean = 0.2
		}
	case figureGleans:
		walks = false
		lean = 1.25 + 0.08*math.Sin(phase)
	case figureFlees:
		lean = 0.42
	}
	if walks {
		swing := 0.2
		if row == figureFlees {
			swing = 0.36
		}
		leg(0.02, -0.66, swing, 0.14, 0.09, math.Pi, 0.1, shade(hose, 0.75))
		leg(-0.02, -0.66, swing, 0.14, 0.09, 0, 0.11, hose)
	} else {
		m.limb(0.1*u, shade(hose, 0.75), at(0.03, -0.66), at(0.22, -0.34), at(0.24, 0))
		m.limb(0.11*u, hose, at(-0.03, -0.66), at(-0.06, -0.34), at(-0.2, 0))
	}
	// on is a place on the back, up from the hip and forward of it.
	sin, cos := math.Sincos(lean)
	on := func(up, fore float64) mapPoint { return at(sin*up+cos*fore, -0.62-cos*up+sin*fore) }
	hoe := func(x, y, turn float64) {
		sin, cos := math.Sincos(turn)
		m.limb(0.05*u, m.horse, at(x-0.3*cos, y-0.3*sin), at(x+0.78*cos, y+0.78*sin))
		// Its iron stands across the end of the shaft.
		sin2, cos2 := math.Sincos(turn + 1.75)
		tx, ty := x+0.78*cos, y+0.78*sin
		m.limb(0.13*u, m.steel, at(tx-0.04*cos2, ty-0.04*sin2), at(tx+0.27*cos2, ty+0.27*sin2))
	}
	if row == figureGleans {
		// The basket on the back, with ears of corn.
		m.paint(m.thatch, 2, m.curve([]mapPoint{on(0.12, -0.16), on(0.1, -0.46), on(0.5, -0.5), on(0.52, -0.16)}, true)...)
		for i := range 4 {
			m.limb(0.03*u, m.ochre, on(0.48, -0.44+0.09*float64(i)), on(0.7, -0.52+0.12*float64(i)))
		}
	}
	if row == figureFlees {
		// The hoe goes over the shoulder.
		hoe(-0.02, -1.24, -2.7)
	}
	m.paint(coat, 2.2, m.curve([]mapPoint{on(0.6, -0.15), on(0.67, 0), on(0.6, 0.15), on(0.28, 0.16), on(-0.04, 0.21), on(-0.08, 0), on(-0.04, -0.21), on(0.28, -0.16)}, true)...)
	m.quill([]mapPoint{on(0.24, -0.16), on(0.24, 0.16)}, 2.6, m.mapInks.line)
	hx, hy := sin*0.8+0.03, -0.62-cos*0.8
	m.paint(m.skin, 1.8, m.curve([]mapPoint{at(hx-0.1, hy), at(hx, hy-0.13), at(hx+0.12, hy-0.02), at(hx+0.08, hy+0.13), at(hx-0.08, hy+0.12)}, true)...)
	if atones {
		m.paint(shade(m.mapInks.tree, 0.7), 1.8, m.curve([]mapPoint{at(hx-0.17, hy+0.16), at(hx-0.15, hy-0.12), at(hx+0.02, hy-0.2), at(hx+0.08, hy-0.08), at(hx-0.02, hy+0.06)}, true)...)
	} else {
		m.limb(0.055*u, m.thatch, at(hx-0.22, hy-0.05), at(hx, hy-0.11), at(hx+0.22, hy-0.03))
		m.paint(m.thatch, 1.8, m.curve([]mapPoint{at(hx-0.09, hy-0.09), at(hx, hy-0.24), at(hx+0.09, hy-0.09)}, true)...)
	}
	shoulder := on(0.52, 0.04)
	switch row {
	case figureHoes:
		if rests {
			// Both hands lie on the end of the shaft, the iron on the ground.
			hoe(0.46, -0.8, math.Pi/2)
			m.limb(0.1*u, coat, shoulder, at(0.3, -0.86), at(0.46, -1.08))
			return
		}
		x, y, turn := 0.62-0.34*raised, -0.62-0.82*raised, 0.86-2.9*raised
		hoe(x, y, turn)
		m.limb(0.1*u, coat, shoulder, at(x-0.04, y))
		if beat > 0.6 && beat < 0.9 {
			// Earth flies up where it struck.
			for i := range 4 {
				m.limb(0.05*u, m.horse, at(1.0+0.13*float64(i), -0.12-0.1*float64(i%2)-0.5*(beat-0.6)), at(1.04+0.13*float64(i), -0.14-0.1*float64(i%2)-0.5*(beat-0.6)))
			}
		}
	case figureSows:
		m.paint(m.wall, 2, m.curve([]mapPoint{on(0.02, 0.08), on(0.26, 0.1), on(0.26, 0.4), on(0, 0.38)}, true)...)
		// The arm goes from the bag out to the front.
		throw := 0.5 - 0.5*math.Cos(phase)
		x, y := 0.3+0.42*throw, -0.8-0.24*throw
		m.limb(0.1*u, coat, shoulder, at(x-0.1, y+0.06), at(x, y))
		if throw > 0.6 {
			for i := range 5 {
				m.limb(0.035*u, m.ochre, at(x+0.12+0.09*float64(i), y+0.04+0.1*float64((i*2)%5)), at(x+0.15+0.09*float64(i), y+0.06+0.1*float64((i*2)%5)))
			}
		}
	case figureGleans:
		reach := 0.5 - 0.5*math.Cos(phase)
		m.limb(0.1*u, coat, shoulder, at(0.62+0.1*reach, -0.5+0.3*reach), at(0.6+0.16*reach, -0.34+0.26*reach))
		m.limb(0.035*u, m.ochre, at(0.6+0.16*reach, -0.3+0.26*reach), at(0.78+0.16*reach, -0.5+0.26*reach))
	case figureFlees:
		m.limb(0.1*u, coat, shoulder, at(0.3, -0.92), at(0.14, -1.16))
	}
}

// countryShader shows figures from their atlas, each with a shadow under it.
const countryShader = `package main

var Strength float
var Cells vec2

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	alpha := instanceData(3) * Strength
	if instanceData(2) > 1.5 {
		d := length(q-0.5) * 2
		return vec4(1, 0.66, 0.26, 1) * 0.5 * exp(-d*d*4.5) * smoothstep(1, 0.7, d) * alpha
	}
	if instanceData(2) > 0.5 {
		q.x = 1 - q.x
	}
	at := clamp(q, 0.006, 0.994) + vec2(instanceData(0), instanceData(1))
	c := image0Sample(at / Cells * image0Size())
	foot := (q - vec2(0.5, 0.945)) / vec2(0.34, 0.05)
	shadow := 0.3 * smoothstep(1, 0.4, length(foot)) * instanceData(4)
	return (c + vec4(0, 0, 0, shadow)*(1-c.a)) * alpha
}
`

// countryWay is a way measured in its length.
type countryWay struct {
	points []mapPoint
	along  []float64
	// from and to are how long the stretches are at its ends where one comes out of
	// a house, or goes into it.
	from, to float64
}

func newCountryWay(points ...[]mapPoint) *countryWay {
	pen, way := &mapPen{}, &countryWay{}
	for _, part := range points {
		way.points = append(way.points, pen.curve(part, false)...)
	}
	return way.measure()
}

func (way *countryWay) measure() *countryWay {
	way.along = make([]float64, len(way.points))
	for i := 1; i < len(way.points); i++ {
		way.along[i] = way.along[i-1] + math.Hypot(way.points[i][0]-way.points[i-1][0], way.points[i][1]-way.points[i-1][1])
	}
	return way
}

// into is the way that leaves this one so far along it.
func (way *countryWay) into(far float64, points ...mapPoint) *countryWay {
	i, _ := slices.BinarySearch(way.along, far)
	x, y, _ := way.at(far)
	kept := append(slices.Clone(way.points[:i]), (&mapPen{}).curve(append([]mapPoint{{x, y}}, points...), false)...)
	return (&countryWay{points: kept}).measure()
}

// back is the way the other way about.
func (way *countryWay) back() *countryWay {
	return (&countryWay{points: backward(way.points), from: way.to, to: way.from}).measure()
}

// shows is how much of one so far along it shows.
func (way *countryWay) shows(far float64) float64 {
	shown := 1.0
	if way.from > 0 {
		shown = min(shown, far/way.from)
	}
	if way.to > 0 {
		shown = min(shown, (way.long()-far)/way.to)
	}
	return max(shown, 0)
}

func (way *countryWay) long() float64 { return way.along[len(way.along)-1] }

// at is the place so far along the way, and whether it leads to the left there.
func (way *countryWay) at(far float64) (x, y float64, left bool) {
	i, _ := slices.BinarySearch(way.along, far)
	i = min(max(i, 1), len(way.along)-1)
	a, b := way.points[i-1], way.points[i]
	t := min(max((far-way.along[i-1])/max(way.along[i]-way.along[i-1], 0.001), 0), 1)
	// Which way it leads is told from further off, for no one to turn about at a bend.
	c, d := way.points[max(i-6, 0)], way.points[min(i+6, len(way.points)-1)]
	return a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, d[0] < c[0]
}

// near is how far along the way it comes closest to x.
func (way *countryWay) near(x float64) float64 {
	best, far := math.Inf(1), 0.0
	for i, at := range way.points {
		if off := math.Abs(at[0] - x); off < best {
			best, far = off, way.along[i]
		}
	}
	return far
}

func backward(points []mapPoint) []mapPoint {
	points = slices.Clone(points)
	slices.Reverse(points)
	return points
}

// countrySpot is how far to the east they stop the wagon.
const countrySpot = 214

// robbersCome is how long the robbers run from the edge of the country to there.
const robbersCome = 7.0

// robbersFrom is where the i-th of them is beyond the edge in the west.
func robbersFrom(i int) (x, y float64) {
	return -44 - 26*float64(i/2), 660 + 12*float64(i%2)
}

// countryWays are where the travelers go.
var countryWays = sync.OnceValue(func() (ways struct{ out, in, war, patrol *countryWay }) {
	ways.out, ways.in = newCountryWay(backward(append(slices.Clone(countryRoad), countryClimb[1:]...))), newCountryWay(append(slices.Clone(countryRoad), countryClimb[1:]...))
	// The troop turns off the road where the lane to the south begins.
	ways.war = newCountryWay(append(backward(countryClimb), []mapPoint{{1040, 512}, {880, 492}, {815, 506}, {830, 590}, {800, 700}, {850, 810}, {960, 900}, {1010, 1050}}...))
	ways.patrol = newCountryWay(append(backward(countryEast), []mapPoint{{1040, 512}, {880, 492}, {700, 486}, {520, 512}, {372, 528}, {230, 566}, {90, 628}, {-60, 668}}...))
	return ways
})

// countryCast gathers the figures of a moment.
type countryCast struct {
	figures []countryFigure
	t       float64
	night   bool
	// tale is the one that is told since began, and before the one ahead of it.
	tale, before countryTale
	began        float64
	// turned has those who travel face against their way, as they flee back along it.
	turned bool
	// seed sets what comes by chance.
	seed int
}

func (cast *countryCast) add(f countryFigure) {
	if f.alpha <= 0 {
		return
	}
	if f.size == 0 {
		f.size = 1
	}
	cast.figures = append(cast.figures, f)
}

// torch lights up what is about x and y at night.
func (cast *countryCast) torch(x, y, size float64) {
	if cast.night {
		flicker := 0.9 + 0.07*math.Sin(7.3*cast.t+x*0.1) + 0.03*math.Sin(17*cast.t)
		cast.add(countryFigure{row: figureGlow, x: x, y: y, size: size, alpha: flicker})
	}
}

// step is the picture of a movement far units on, of which one takes stride.
func countryStep(far, stride float64) int {
	return int(math.Floor(math.Mod(far/stride, 1)*figureSteps+figureSteps)) % figureSteps
}

// travels has a figure go along a way. moves is false while it stands. aside is how
// far off the middle of the way it keeps.
func (cast *countryCast) travels(row figureRow, way *countryWay, far, aside float64, moves bool) (x, y float64, shown bool) {
	if far <= 0 || far > way.long() {
		return 0, 0, false
	}
	x, y, left := way.at(far)
	y += aside
	left = left != cast.turned
	stride := 17.0
	switch row {
	case figureKnight, figureCaptain, figureRider, figureDray:
		stride = 34
	case figureCart, figureWares:
		stride = 44
	case figureHurt:
		stride = 14
	}
	step := figureSteps
	if moves {
		step = countryStep(far+aside*3, stride)
	} else if row == figureCart || row == figureWares {
		step = countryStep(far, stride)
	}
	// They come out of the gate, and go in, out of the dark.
	alpha := gateDark(x, y) * way.shows(far)
	cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: alpha, left: left})
	return x, y, alpha > 0
}

// gateDark is how much of one shows who passes the castle's gate at x and y.
func gateDark(x, y float64) float64 {
	if math.Abs(x-countryPeak[0]) > 30 || y > 275 {
		return 1
	}
	return min(max((y-248)/12, 0), 1)
}

// wagon is a cart with its horse.
func (cast *countryCast) wagon(way *countryWay, far float64, moves bool) {
	cast.travels(figureDray, way, far+34, 0, moves)
	if x, y, ok := cast.travels(figureCart, way, far, 1, moves); ok {
		cast.torch(x, y-16, 1.3*way.shows(far))
	}
}

// goes is how far one has come by t who began at start and goes so fast.
func goes(t, start, speed float64) float64 { return max(t-start, 0) * speed }

// silver is the tale of the wagon that is robbed.
func (cast *countryCast) silver(t float64, count func(int) int) {
	ways, end := countryWays(), cast.tale.end
	out := ways.out
	spot := out.near(countrySpot)
	// It sets out from behind the gate, with all who go before it.
	const sets, stands, behind = 1.0, 25.0, 90.0
	stops := sets + (spot+behind)/countryWalks
	// fled is when the fight is over, and comes when the knight is there.
	fled, comes := stops+15.5, stops+15.5
	switch end {
	case endGuards:
		fled, comes = stops+11, stops+18
	case endRobbed:
		fled, comes = stops+11, stops+21
	case endShy:
		fled = stops + 0.5
	}
	held := end != endShy && t > stops
	far := min(goes(t, sets, countryWalks)-behind, spot) + goes(t, stops+stands, countryWalks)
	drives := 0.0
	switch end {
	case endShy:
		far = goes(t, sets, countryWalks) - behind
	case endRobbed:
		// They drive on by the road, out of the country.
		drives = goes(t, fled+2.5, 38)
		far = min(far, spot) + drives
	}
	moves := !held || t > stops+stands || drives > 0
	cast.wagon(out, far, moves)
	sx, sy, _ := out.at(spot)
	cx, cy, _ := out.at(far)
	cx -= max(far-out.long(), 0)

	// fights is how far the guards have left the wagon to meet the robbers.
	fights := easeIn((t-stops)/1.5) * (1 - easeIn((t-fled-3)/2.5))
	if !held {
		fights = 0
	}
	guards := []mapPoint{{66, -9}, {66, 10}, {-34, -9}, {-34, 10}, {-54, 0}, {84, 1}}
	guarding, robbing := min(count(cast.tale.guards()), len(guards)), cast.tale.robbers(count)
	// Each guard has a robber before him. Those of whom there are more help the one
	// beside them, from the other side. i counts from the left, of so many on his side.
	pairs := min(guarding, robbing)
	duel := func(i, all int) (x, y, helps float64) {
		k := i * pairs / all
		helps = float64(i - (k*all+pairs-1)/pairs)
		return sx + 10 + 46*(float64(k)-float64(pairs-1)/2), sy + 28 + 4*float64(k%2) + 9*helps, min(helps, 1)
	}
	for i := range guarding {
		// The road leads to the left: who is further along it stands further left.
		place := 0
		for j, other := range guards[:guarding] {
			if other[0] > guards[i][0] || other[0] == guards[i][0] && j < i {
				place++
			}
		}
		tx, ty, helps := duel(place, guarding)
		tx -= 38 * helps
		if end == endRobbed && t > fled {
			// They run for the castle.
			at := spot + guards[i][0] - goes(t, fled, 50)
			if at <= 0 {
				continue
			}
			x, y, left := out.at(at)
			y += guards[i][1]
			on := easeIn((t - fled) / 2)
			cast.add(countryFigure{row: figureSpear, step: countryStep(at+5*float64(i), 26), x: tx + (x-tx)*on, y: ty + (y-ty)*on, alpha: gateDark(x, y), left: !left})
			continue
		}
		at := far + guards[i][0]
		x, y, _ := out.at(at)
		if at <= 0 || at >= out.long() {
			continue
		}
		y += guards[i][1]
		if fights > 0 {
			x, y = x+(tx-x)*fights, y+(ty-y)*fights
			row, step := figureFight, countryStep(t+0.37*float64(i), 1.1)
			if fights < 1 {
				row, step = figureSpear, countryStep(t, 0.6)
			} else if t > fled {
				step = figureSteps
				row = figureSpear
			}
			cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: 1, left: i%2 == 1})
			continue
		}
		cast.travels(figureSpear, out, at, guards[i][1], moves)
	}
	for i := range robbing {
		// dares is how far they come: at a strong guard they think better of it.
		sees, dares := stops+1.1-robbersCome, 1.0
		if end == endShy {
			sees, dares = stops-1-robbersCome, 0.5
		}
		goesBack := easeIn((t - fled - 0.25*float64(i)) / robbersCome)
		if end == endRobbed {
			goesBack = 0
		}
		if t < sees || goesBack >= 1 {
			continue
		}
		hx, hy := robbersFrom(i)
		tx, ty, helps := duel(i, robbing)
		tx += 38*helps - 20
		on := dares * easeIn((t-sees)/robbersCome) * (1 - goesBack)
		x, y := hx+(tx-hx)*on, hy+(ty-hy)*on
		row, step := figureRobs, countryStep(t+0.61*float64(i), 0.95)
		if on < 0.98 {
			row, step = figureRobber, countryStep(t+0.2*float64(i), 0.42)
			if on == dares {
				step = figureSteps
			}
		}
		left := goesBack > 0
		if end == endRobbed && t > fled {
			// They run along with the wagon.
			with := easeIn((t - fled) / 3)
			x += (cx - 62 + 24*float64(i) - x) * with
			y += (cy + 15 - 26*float64(i%2) - y) * with
			if x < -44 {
				continue
			}
			row, step, left = figureRobber, countryStep(t+0.2*float64(i), 0.42), true
		}
		cast.add(countryFigure{row: row, step: step, x: x, y: y, alpha: 1, left: left})
	}
	if end == endShy {
		return
	}
	// The knight, who reaches them at a gallop and then rides behind the wagon.
	halt := spot - 90
	leaves := comes - halt/countryGallops
	if t <= leaves {
		return
	}
	run := min(goes(t, leaves, countryGallops), halt)
	goesOn := stops + stands
	gallops := t < comes
	// He rides at them, off the road, and drives them to the west.
	charge := 0.0
	if end == endKnight && t > comes-0.2 {
		charge = easeIn((t-comes+0.2)/2) * (1 - easeIn((t-comes-4)/3))
	}
	turned := charge > 0.02 && t > comes+4
	if end == endRobbed {
		// He finds them gone, and rides back to tell of it.
		goesOn = comes + 8
		run -= goes(t, goesOn, 1.4*countryRides)
		turned = t > goesOn
	} else {
		run += goes(t, goesOn, countryWalks)
	}
	if run <= 0 || run >= out.long() {
		return
	}
	x, y, left := out.at(run)
	step := figureSteps
	if gallops || t > goesOn || charge > 0.02 && charge < 0.98 {
		step = countryStep(run+60*charge, 34)
	}
	alpha := gateDark(x, y)
	x, y = x-84*charge, y+44*charge
	cast.add(countryFigure{row: figureKnight, step: step, x: x, y: y, size: 1.08, alpha: alpha, left: left != turned})
	cast.torch(x, y-30, 1.5*alpha)
	if gallops {
		cast.dust(x, y-8, run, left)
	}
}

// dust is what one at a gallop leaves behind.
func (cast *countryCast) dust(x, y, far float64, left bool) {
	back := 1.0
	if left {
		back = -1
	}
	for i := range 4 {
		gone := math.Mod(far/40+float64(i)/4, 1)
		cast.add(countryFigure{row: figureSmoke, step: i, x: x - back*(18+44*gone), y: y + 14 - 8*gone, size: 0.25 + 0.35*gone, alpha: 0.34 * (1 - gone)})
	}
}

// war is the story of the troop that marches off.
func (cast *countryCast) war(t float64, count func(int) int) {
	ways := countryWays()
	if far := goes(t, 4, countryGallops); far > 0 {
		if x, y, ok := cast.travels(figureRider, ways.in, far, 0, true); ok {
			cast.dust(x, y, far, false)
			cast.torch(x, y-28, 1.3)
		}
	}
	n := func(k int) float64 { return rainNoise(cast.tale.number, 1460+k) }
	column := &countryColumn{cast: cast, way: ways.war, lead: goes(t, 31, countryWalks)}
	column.captain()
	column.pairs(figureRider, count(4+int(5*n(1))), 46, 18)
	column.back += 4
	column.pairs(figureSpear, count(10+int(8*n(2))), 24, 17)
	for range min(count(1+int(3*n(3))), 4) {
		column.wagon()
	}
	column.pairs(figureSpear, count(4), 24, 17)
}

// countryColumn is a troop on its way. back is how far behind the lead the next are.
type countryColumn struct {
	cast       *countryCast
	way        *countryWay
	lead, back float64
}

func (c *countryColumn) captain() {
	if x, y, ok := c.cast.travels(figureCaptain, c.way, c.lead, 0, true); ok {
		c.cast.torch(x, y-28, 1.6)
	}
	c.back = 52
}

// pairs go two by two, apart from the next two and wide from each other.
func (c *countryColumn) pairs(row figureRow, count int, apart, wide float64) {
	for i := range count {
		// They keep in step, but not to a hair.
		aside, late := wide*(float64(i%2)-0.5), 5*float64(i%2)+3*rainNoise(i, 1400+int(row))
		x, y, ok := c.cast.travels(row, c.way, c.lead-c.back-late, aside, true)
		if ok && i%4 == 0 {
			c.cast.torch(x, y-26, 1.2)
		}
		if i%2 == 1 || i == count-1 {
			c.back += apart
		}
	}
}

func (c *countryColumn) wagon() {
	c.back += 62
	c.cast.wagon(c.way, c.lead-c.back, true)
	c.back += 26
}

// hunt is the tale of the troop that goes after the robbers, out of the country to the
// west and back again.
func (cast *countryCast) hunt(t float64, count func(int) int) {
	ways := countryWays()
	const sets, outward, leaves, homeward = 4.0, 26.0, 124.0, 25.0
	riders, foot := min(count(4), 6), min(count(8), 14)
	if t < leaves {
		column := &countryColumn{cast: cast, way: ways.out, lead: goes(t, sets, outward)}
		column.captain()
		column.pairs(figureRider, riders, 46, 18)
		column.back += 4
		column.pairs(figureSpear, foot, 24, 17)
		return
	}
	column := &countryColumn{cast: cast, way: ways.in, lead: goes(t, leaves, homeward)}
	column.captain()
	if cast.tale.end == endWon {
		column.pairs(figureRider, riders, 46, 18)
		column.back += 4
		// Each of them has a guard at his side.
		robbers := cast.tale.robbers(count)
		for range robbers {
			cast.travels(figureCaptive, column.way, column.lead-column.back, 6, true)
			cast.travels(figureSpear, column.way, column.lead-column.back-4, -9, true)
			column.back += 22
		}
		column.wagon()
		column.pairs(figureSpear, max(foot-robbers, 0), 24, 17)
		return
	}
	column.pairs(figureSpear, foot/2, 24, 17)
	column.pairs(figureHurt, foot-foot/2, 24, 15)
	column.back += 14
	column.pairs(figureRider, riders, 46, 18)
}

// patrol rides through from the east.
func (cast *countryCast) patrol(t float64, count func(int) int) {
	way := countryWays().patrol
	riders := 3
	if cast.tale.after {
		riders = 7
	}
	for i := range count(riders) {
		row := figureRider
		if i == 0 {
			row = figureCaptain
		}
		far := goes(t, 0, countryRides) - 40*float64((i+1)/2)
		x, y, ok := cast.travels(row, way, far, 16*float64(i%2)*float64(min(i, 1))-8*float64(min(i, 1)), true)
		if ok && i%2 == 0 {
			cast.torch(x, y-28, 1.4)
		}
	}
}

// countryErrands are the ways of those who have something to do elsewhere. Each begins
// at the door of a house, and leads out of the country or, where home is set, to the
// door of another. The first two come from the north, away from where the watch goes.
var countryErrands = sync.OnceValue(func() (errands []*countryWay) {
	for _, errand := range []struct {
		way  []mapPoint
		home bool
	}{
		{[]mapPoint{{642, 447}, {652, 467}, {692, 478}, {716, 466}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -70}}, false},
		{[]mapPoint{{799, 445}, {794, 470}, {752, 478}, {728, 460}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -70}}, false},
		{[]mapPoint{{1014, 744}, {1050, 744}, {1064, 704}, {1072, 652}, {1140, 580}, {1168, 536}, {1230, 540}, {1380, 560}, {1500, 530}, {1680, 505}}, false},
		{[]mapPoint{{564, 677}, {600, 686}, {656, 692}, {706, 716}, {790, 728}, {802, 690}, {828, 590}, {812, 520}, {802, 486}, {799, 445}}, true},
		{[]mapPoint{{744, 688}, {752, 724}, {800, 730}, {850, 810}, {960, 900}, {1010, 1070}}, false},
		{[]mapPoint{{990, 465}, {994, 494}, {1050, 508}, {1120, 508}, {1230, 540}, {1380, 560}, {1500, 530}, {1680, 505}}, false},
		{[]mapPoint{{907, 460}, {902, 482}, {850, 492}, {808, 504}, {830, 590}, {802, 690}, {850, 810}, {960, 900}, {1010, 1070}}, false},
	} {
		way := newCountryWay(errand.way)
		way.from = 12
		if errand.home {
			way.to = 12
		}
		errands = append(errands, way)
	}
	return errands
})

// errands has peasants go somewhere and come home again: to the next village, or to a
// neighbor with something they carry. At night some are on their way home still.
func (cast *countryCast) errands(count func(int) int) {
	about, ways := min(count(6), 12), countryErrands()
	if cast.night {
		about, ways = min(count(2), 4), ways[:2]
	}
	for i := range about {
		way := ways[i%len(ways)]
		pace := 12 + 4*rainNoise(i, 1410)
		walk, stays := way.long()/pace, 20+25*rainNoise(i, 1411)
		round := 2*walk + 2*stays
		at := math.Mod(cast.t+round*rainNoise(i, 1412), round)
		// In uneasy times most stay at home, once they are back there.
		if i%3 != 0 && cast.uneasy(cast.t-at) {
			continue
		}
		far, back := at*pace, at > walk+stays
		if back {
			far = way.long() - (at-walk-stays)*pace
		} else if cast.night {
			continue
		}
		cast.turned = back
		if x, y, ok := cast.travels(figurePeasant, way, far, 0, true); ok {
			cast.torch(x, y-14, way.shows(far))
		}
		cast.turned = false
	}
}

// dailyLife is what goes on whatever else happens.
func (cast *countryCast) dailyLife(count func(int) int) {
	t := cast.t
	cast.errands(count)
	for i, at := range []mapPoint{{120, 230}, {196, 300}, {600, 150}, {560, 900}, {890, 150}, {1300, 740}, {1366, 722}, {120, 830}, {90, 110}, {640, 850}} {
		if cast.night || i >= count(7) {
			break
		}
		f := countryFigure{row: figureHoes, x: at[0] + 26*math.Sin(t/47+float64(i)), y: at[1], size: 0.94, alpha: 1, left: i%2 == 0}
		switch i % 5 {
		case 2:
			// This one walks up and down the strip to sow it.
			f.row, f.step = figureSows, countryStep(t, 1.9)
			f.y += 34 * math.Asin(math.Sin(t/7+float64(i))) / (math.Pi / 2)
			f.left = math.Cos(t/47+float64(i)) < 0
		case 4:
			f.row, f.step = figureGleans, countryStep(t+float64(i), 2.6)
		default:
			// They hoe a while, and lean on it a while.
			f.step = figureSteps
			if math.Mod(t/21+rainNoise(i, 1420), 1) < 0.72 {
				f.step = countryStep(t+3*rainNoise(i, 1421), 2.3)
			}
		}
		cast.flees(&f, i)
		cast.add(f)
	}
	cast.chats(count)
	cast.evening(count)
	cast.shepherd()
	cast.wolves()
	cast.atones()
	for i := range min(count(8), 18) {
		if cast.night {
			break // they are in the barn
		}
		n := func(k int) float64 { return rainNoise(i, 1430+k) }
		x, y := countryFold[0]+70*(n(1)-0.5)+7*math.Sin(t*0.05+9*n(2)), countryFold[1]+84*(n(3)-0.5)+4*math.Sin(t*0.04+9*n(4))
		sheep := countryFigure{row: figureSheep, step: countryStep(t+9*n(5), 5+3*n(6)), x: x, y: y, size: 0.82, alpha: 1, left: n(7) > 0.5}
		cast.strays(&sheep, i)
		cast.add(sheep)
	}
	// Sentries at the gate, and the camp with its fire.
	for i, at := range []mapPoint{{1268, 262}, {1332, 262}, {countryCamp[0] - 32, countryCamp[1] + 38}, {countryCamp[0] + 38, countryCamp[1] + 36}, {countryCamp[0] + 74, countryCamp[1] + 52}} {
		cast.add(countryFigure{row: figureSpear, step: figureSteps, x: at[0], y: at[1], alpha: 1, left: i%2 == 1})
		if i < 2 {
			cast.torch(at[0], at[1]-26, 1.3)
		}
	}
	pace := 70 * math.Asin(math.Sin(t*0.12)) / (math.Pi / 2)
	cast.add(countryFigure{row: figureSpear, step: countryStep(math.Abs(pace)+t*0.01, 17), x: countryCamp[0] + pace, y: countryCamp[1] - 52, alpha: 1, left: math.Cos(t*0.12) < 0})
	fx, fy := countryCamp[0]+4, countryCamp[1]+36
	cast.add(countryFigure{row: figureFire, step: countryStep(t, 0.8), x: fx, y: fy, size: 0.95, alpha: 1})
	cast.torch(fx, fy-8, 2.6)
	cast.add(countryFigure{row: figureFlag, step: countryStep(t, 1.6), x: 1230, y: 78, size: 0.8, alpha: 1})
	cast.add(countryFigure{row: figureFlag, step: countryStep(t+0.5, 1.5), x: countryCamp[0] + 4, y: countryCamp[1] - 64, size: 0.55, alpha: 1})
	for i, house := range countryHouses {
		if i%2 == 1 || i%6 == 4 {
			continue
		}
		for puff := range 4 {
			gone := math.Mod(t/7+float64(puff)/4+rainNoise(i, 1440), 1)
			cast.add(countryFigure{row: figureSmoke, step: puff, x: house.x + house.long*0.22 + 30*gone + 4*math.Sin(t+float64(puff)*2), y: house.y - 24 - 48*gone, size: 0.18 + 0.5*gone, alpha: 0.4 * (1 - gone) * min(gone*6, 1)})
		}
	}
	if !cast.night {
		flight := math.Mod(t, 58) / 26
		for i := range 6 {
			if flight < 1 {
				n := func(k int) float64 { return rainNoise(i, 1450+k) }
				cast.add(countryFigure{row: figureCrow, step: countryStep(t+n(1), 0.7+0.2*n(2)), x: -60 + 1720*flight + 90*n(3) - 40*float64(i), y: 190 + 60*n(4) + 40*math.Sin(3*flight+n(5)), size: 0.5 + 0.14*n(6), alpha: 0.9})
			}
		}
	}
}

// flees has one in the fields where the robbers come run off, and come back when
// all is over.
func (cast *countryCast) flees(f *countryFigure, i int) {
	to, ok := map[int]mapPoint{0: {-10, -70}, 1: {40, -70}, 7: {110, 1070}, 8: {-30, -70}}[i]
	in := cast.t - cast.began
	if !ok {
		return
	}
	starts := 0.8 * rainNoise(i, 1490)
	switch {
	case cast.tale.kind == taleSilver:
		starts += 0.2 + countryWays().out.near(countrySpot)/countryWalks
	case cast.tale.end == endChased:
		starts += tradeMeets() - 5
	default:
		return
	}
	long := math.Hypot(to[0]-f.x, to[1]-f.y)
	far, runs := min(goes(in, starts, 52), long), in < starts+60
	if !runs {
		far = max(long-goes(in, starts+60, 20), 0)
	}
	if far <= 0 {
		return
	}
	f.row, f.step, f.left = figureFlees, countryStep(far, 24), runs
	f.x, f.y = f.x+(to[0]-f.x)*far/long, f.y+(to[1]-f.y)*far/long
	if far == long {
		f.alpha = 0
	}
}

// duels has those fight who have someone before them to fight with, face to face. The
// others stand: they are early, or theirs has run.
func (cast *countryCast) duels() {
	fighters := make([]int, 0, 16)
	for i, f := range cast.figures {
		if f.row == figureFight || f.row == figureRobs {
			fighters = append(fighters, i)
		}
	}
	idle := make([]bool, len(fighters))
	for n, i := range fighters {
		f, nearest := &cast.figures[i], math.Inf(1)
		for _, j := range fighters {
			foe := cast.figures[j]
			dx, dy := math.Abs(foe.x-f.x), math.Abs(foe.y-f.y)
			if foe.row != f.row && dx <= countryReachX && dy <= countryReachY && dx+dy < nearest {
				nearest, f.left = dx+dy, foe.x < f.x
			}
		}
		idle[n] = math.IsInf(nearest, 1)
	}
	for n, i := range fighters {
		if f := &cast.figures[i]; idle[n] {
			f.step = figureSteps
			if f.row == figureFight {
				f.row = figureSpear
			} else {
				f.row = figureRobber
			}
		}
	}
}

// countryReachX and countryReachY are how far one who fights can reach.
const countryReachX, countryReachY = 26.0, 22.0

// countryFold is where the sheep graze.
var countryFold = mapPoint{1128, 752}

// layOutCountry is who is where at the moment.
func layOutCountry(c *draw.Canvas, figures []countryFigure, night bool) []countryFigure {
	t := c.Time
	if c.Resting {
		t = countryStill
	}
	round := math.Floor(t / countryRound)
	in := t - round*countryRound
	cast := &countryCast{figures: figures, t: t, night: night, began: t - in, seed: c.Seed}
	if !c.Resting {
		cast.before, cast.tale = countryTales(c.Seed, int(round), night)
	}
	count := func(n int) int { return max(int(math.Round(float64(n)*c.Amount)), 1) }
	cast.dailyLife(count)
	cast.rounds(in)
	switch cast.tale.kind {
	case taleSilver:
		cast.silver(in, count)
		cast.thief(in)
	case taleWar:
		cast.war(in, count)
	case taleHunt:
		cast.hunt(in, count)
	case taleTrade:
		cast.trade(in, count)
	}
	// While the troop is out after the robbers, none is left to ride about, and those
	// who saved the merchants have been. A thief gets away where none comes.
	if in > countryPatrol && cast.tale.kind != taleHunt && cast.tale.end != endChased && cast.tale.thief != thiefAway {
		cast.patrol(in-countryPatrol, count)
	}
	cast.duels()
	slices.SortStableFunc(cast.figures, func(a, b countryFigure) int {
		// Smoke, birds and light are over all that stand on the ground.
		over := func(f countryFigure) int {
			switch f.row {
			case figureGlow:
				return 2
			case figureSmoke, figureCrow, figureFlag:
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(over(a), over(b)), cmp.Compare(a.y, b.y))
	})
	return cast.figures
}

// countryKind is what a tale of the country is about.
type countryKind uint8

const (
	// taleTrade is the merchants on their way. taleSilver is the wagon of silver, taleHunt the troop that goes after the
	// robbers, and taleWar the one that marches off to the south.
	taleSilver countryKind = iota
	taleHunt
	taleWar
	taleTrade
)

// countryEnd is how a tale ends.
type countryEnd uint8

const (
	// The knight drives the robbers off, the guards do it, the robbers do not dare, or
	// they get the wagon.
	endKnight countryEnd = iota
	endGuards
	endShy
	endRobbed
	// The troop brings the robbers in, or is beaten.
	endWon
	endLost
	// Sheep hold the merchants up, or robbers do while the riders are after a wolf.
	endSheep
	endChased
)

// countryThief is what comes of the thief in the village.
type countryThief uint8

const (
	thiefNone countryThief = iota
	// He is caught and led to the castle, or gets away without the sack, or it is only
	// the owner of the house, who cannot find his key.
	thiefCaught
	thiefAway
	thiefOwner
)

const (
	// countryPatrol is when in a tale the patrol comes.
	countryPatrol = 150.0
	// countryTurns is when in a tale the country hears how it ends.
	countryTurns = 110.0
)

// countryTale is one of the tales, of which one follows from another. The first is
// any of those told in peace.
type countryTale struct {
	number int
	kind   countryKind
	end    countryEnd
	// uneasy is how the country is as it begins, and after as it ends.
	uneasy, after bool
	thief         countryThief
	// night is set where it is told at night, when the robbers are more and bolder.
	night bool
	// joined is set while a thief who got away is with the robbers, and caught is one
	// more than the number of the tale in which the last was caught, 0 for none.
	joined bool
	caught int
}

// tell sets how the tale ends, by chance, and what that does to the country.
func (tale countryTale) tell(seed int) countryTale {
	chance := rainNoise(tale.number*8191+seed, 1500)
	tale.after = tale.uneasy
	switch tale.kind {
	case taleSilver:
		// In uneasy times the wagon is well guarded.
		ends := [...]float64{endKnight: 0.35, endGuards: 0.22, endShy: 0.23, endRobbed: 0.2}
		switch {
		case tale.uneasy && tale.night:
			ends = [...]float64{endKnight: 0.32, endGuards: 0.35, endShy: 0.13, endRobbed: 0.2}
		case tale.uneasy:
			ends = [...]float64{endKnight: 0.28, endGuards: 0.4, endShy: 0.27, endRobbed: 0.05}
		case tale.night:
			ends = [...]float64{endKnight: 0.33, endGuards: 0.15, endShy: 0.07, endRobbed: 0.45}
		}
		for end, share := range ends {
			tale.end = countryEnd(end)
			if chance -= share; chance < 0 {
				break
			}
		}
		switch tale.end {
		case endRobbed:
			tale.after = true
		case endKnight, endGuards:
			tale.after = false
		}
		// No thief comes while the last one is paying for it, nor while the knight
		// and the guards run through the village.
		if tale.end != endRobbed && !tale.pays(tale.number) && rainNoise(tale.number*8191+seed, 1502) < 0.5 {
			away, luck := 0.25, rainNoise(tale.number*8191+seed, 1503)
			if tale.after {
				away = 0.7
			}
			switch {
			case luck < away:
				tale.thief = thiefAway
			case luck < away+0.15:
				tale.thief = thiefOwner
			default:
				tale.thief = thiefCaught
			}
		}
	case taleTrade:
		tale.end = endSheep
		if chance > 0.55 {
			tale.end = endChased
		}
	case taleHunt:
		tale.end, tale.after = endWon, false
		if chance > 0.7 {
			tale.end, tale.after = endLost, true
		}
	}
	return tale
}

// next is the tale that follows. While the robbers are about, the troop goes after
// them; when it was beaten, the silver travels with a strong guard. In peace the
// troop may march off to the south, but not twice in a row.
func (tale countryTale) next(seed int) countryTale {
	then := countryTale{number: tale.number + 1, uneasy: tale.after, joined: tale.joined, caught: tale.caught, night: tale.night}
	switch {
	case tale.thief == thiefAway:
		then.joined = true
	case tale.thief == thiefCaught:
		then.caught = tale.number + 1
	case tale.end == endWon:
		then.joined = false
	}
	chance := rainNoise(then.number*8191+seed, 1501)
	switch {
	case tale.kind == taleSilver && tale.after:
		then.kind = taleHunt
	case tale.after:
	case chance < 0.35 && tale.kind != taleWar:
		then.kind = taleWar
	case chance < 0.75 && tale.kind != taleTrade:
		then.kind = taleTrade
	}
	return then.tell(seed)
}

// firstTale is by chance too, so that each run of the app begins with another.
func firstTale(seed int, night bool) countryTale {
	kinds := [...]countryKind{taleSilver, taleWar, taleTrade}
	return countryTale{kind: kinds[int(rainNoise(seed, 1504)*float64(len(kinds)))], night: night}.tell(seed)
}

// pays reports whether in the tale of the number the last thief caught is held, or
// works in the fields for it.
func (tale countryTale) pays(number int) bool {
	return tale.caught > 0 && number < tale.caught+paysUntil
}

// From paysFrom to paysUntil tales after he was caught a thief works in the fields.
const paysFrom, paysUntil = 2, 5

// countryTales are the tale of a round, and the one before it.
func countryTales(seed, round int, night bool) (before, tale countryTale) {
	tale = firstTale(seed, night)
	for range round {
		before, tale = tale, tale.next(seed)
	}
	return before, tale
}

// guards is how many go with the wagon. Robbers look for one with few.
func (tale countryTale) guards() int {
	switch {
	case tale.uneasy || tale.end == endShy:
		return 6
	case tale.end == endRobbed:
		return 3
	}
	return 4
}

// robbers is how many of them there are, more once they have had their way
// and at night.
func (tale countryTale) robbers(count func(int) int) int {
	all := 4
	if tale.uneasy {
		all++
	}
	if tale.night {
		all++
	}
	if tale.joined {
		all++
	}
	return min(count(all), 7)
}

// uneasy reports whether the country was at t, in this tale or the last.
func (cast *countryCast) uneasy(t float64) bool {
	tale, in := cast.tale, t-cast.began
	if in < 0 {
		tale, in = cast.before, in+countryRound
	}
	turns := countryTurns
	if tale.kind == taleHunt {
		turns = 150 // the troop is not back before
	}
	if in > turns {
		return tale.after
	}
	return tale.uneasy
}

// Those who meet each other in the country: merchants, whom sheep or robbers hold up,
// the shepherd with his flock, the wolf, the thief and who runs after him. As in
// all the tales, what happens in one is settled as it begins, and where each is
// follows from the time alone.

// countryPaths are the ways of these.
var countryPaths = sync.OnceValue(func() (paths struct {
	trade, side, rescue         *countryWay
	stray, herds, wards, prowls *countryWay
	barn                        *countryWay
	sneak, escape, chase        *countryWay
	watch, visit                *countryWay
	split                       float64
	// rounds is the way of the watch at night, passes that of whom they stop, and met
	// and asked how far along these they are then.
	rounds, passes, halts *countryWay
	met, asked            float64
}) {
	patrol := countryWays().patrol
	paths.trade = newCountryWay(append(backward(countryEast), append([]mapPoint{{1040, 512}, {880, 492}, {775, 488}, {726, 455}}, countryUp[1:]...)...))
	// Off the road from the east to the flock, and from there to the robbers.
	paths.split = patrol.near(1230)
	paths.side = patrol.into(paths.split, mapPoint{1214, 600}, mapPoint{1196, 690}, mapPoint{1174, 768}, mapPoint{1112, 800})
	i, _ := slices.BinarySearch(patrol.along, paths.split)
	paths.rescue = (&countryWay{points: append(backward(paths.side.points[i:]), patrol.points[i:]...)}).measure()

	paths.stray = newCountryWay([]mapPoint{countryFold, {1166, 690}, {1116, 640}, {1140, 582}, {1162, 528}})
	paths.herds = newCountryWay([]mapPoint{countryShepherd, {1176, 690}, {1126, 640}, {1148, 588}, {1188, 566}})
	paths.wards = newCountryWay([]mapPoint{countryShepherd, {1166, 790}, {1104, 808}})
	paths.prowls = newCountryWay([]mapPoint{{880, 1060}, {900, 940}, {950, 850}, {1020, 812}, {1066, 800}})

	paths.sneak = newCountryWay([]mapPoint{{1660, 505}, {1500, 530}, {1380, 560}, {1230, 540}, {1160, 520}, {1080, 514}, {992, 514}, {964, 560}, {946, 606}, {908, 600}})
	paths.sneak.to = 12
	paths.escape = paths.sneak.back()
	paths.chase = newCountryWay([]mapPoint{{1012, 614}, {984, 604}, {966, 560}, {992, 514}, {1080, 514}, {1160, 520}})
	paths.chase.from = 26
	paths.watch = newCountryWay(append(backward(countryClimb), mapPoint{1122, 510}))
	paths.visit = newCountryWay(append(backward(countryClimb), []mapPoint{{1080, 514}, {992, 514}, {966, 560}, {954, 600}}...))
	paths.rounds = newCountryWay(append(backward(countryClimb), []mapPoint{{1160, 520}, {1140, 580}, {1070, 650}, {940, 668}, {850, 652}, {808, 680}, {800, 710}, {850, 810}, {960, 900}, {1010, 1050}}...))
	paths.passes = newCountryWay([]mapPoint{{1010, 1050}, {960, 900}, {850, 810}, {800, 710}, {808, 680}, {850, 652}, {940, 668}, {1070, 650}, {1140, 580}, {1172, 540}, {1230, 540}, {1380, 560}, {1500, 530}, {1660, 505}})
	onLane := func(way *countryWay, past func(x float64) bool) float64 {
		i := slices.IndexFunc(way.points, func(at mapPoint) bool { return at[1] > 600 && at[1] < 700 && past(at[0]) })
		return way.along[i]
	}
	paths.met = onLane(paths.rounds, func(x float64) bool { return x < 905 })
	paths.asked = onLane(paths.passes, func(x float64) bool { return x > 870 })
	paths.halts = newCountryWay(append(backward(countryClimb[1:]), mapPoint{1172, 492}, mapPoint{1160, 508}, mapPoint{1188, 525}))
	paths.barn = newCountryWay([]mapPoint{{1014, 744}, {1034, 753}, {1050, 750}})
	return paths
})

// countryShepherd is where the shepherd stands.
var countryShepherd = mapPoint{1178, 742}

// When the sheep leave for the road and when they are driven home, and when the
// merchants go on.
const strayStarts, strayEnds, tradeGoesOn = 4.0, 46.0, 57.0

// tradeMeets is when the robbers stop the merchants.
func tradeMeets() float64 {
	return 5 + (countryWays().patrol.near(240)+90)/countryWalks
}

// trade is the tale of the merchants.
func (cast *countryCast) trade(t float64, count func(int) int) {
	if cast.tale.end == endChased {
		cast.saved(t, count)
		return
	}
	paths := countryPaths()
	const speed = 20.0
	halt, village := paths.trade.near(1280), paths.trade.near(800)
	there := tradeGoesOn + (village-halt)/speed
	leaves := there + 24
	if cast.night {
		// There are no sheep on the road now, but the watch. And nobody buys at night.
		far := min(goes(t, 6, speed)-90, halt) + goes(t, tradeGoesOn, speed)
		cast.merchants(paths.trade, far, 0, far != halt, count)
		cast.halts(t)
		return
	}
	far := min(goes(t, 6, speed)-90, halt) + min(goes(t, tradeGoesOn, speed), village-halt) + goes(t, leaves, speed)
	cast.merchants(paths.trade, far, 0, far != halt && far != village, count)
	// The village comes to see what they have.
	for i, at := range []struct{ door, to mapPoint }{{mapPoint{792, 446}, mapPoint{770, 470}}, {mapPoint{800, 446}, mapPoint{806, 468}}, {mapPoint{905, 455}, mapPoint{868, 468}}, {mapPoint{912, 455}, mapPoint{900, 470}}, {mapPoint{806, 446}, mapPoint{838, 466}}} {
		long := math.Hypot(at.to[0]-at.door[0], at.to[1]-at.door[1])
		comes, back := goes(t, there+1.3*float64(i)-2, 18), goes(t, leaves-1+0.8*float64(i), 18)
		on := min(comes, long) - back
		if on <= 0 {
			continue
		}
		step := figureSteps
		if comes < long || back > 0 {
			step = countryStep(on, 15)
		}
		cast.add(countryFigure{row: figurePeasant, step: step, x: at.door[0] + (at.to[0]-at.door[0])*on/long, y: at.door[1] + (at.to[1]-at.door[1])*on/long, size: 0.94, alpha: min(on/14, 1), left: (at.to[0] < at.door[0]) != (back > 0)})
	}
}

// merchants are two wagons, so far along the way, and who walks with them. turn is
// how far they have turned about, from 0 to 1.
func (cast *countryCast) merchants(way *countryWay, far, turn float64, moves bool, count func(int) int) {
	cast.turned = turn > 0.5
	sin, cos := math.Sincos(math.Pi * turn)
	cast.travels(figureTrader, way, far+66, 5, moves)
	for i := range min(count(2), 3) {
		at := far - 92*float64(i)
		cast.travels(figureDray, way, at+34*cos, 12*sin, moves)
		if x, y, ok := cast.travels(figureWares, way, at, 1, moves); ok {
			cast.torch(x, y-16, 1.3)
		}
		cast.travels(figureTrader, way, at-44, 6-11*float64(i%2), moves)
	}
	cast.turned = false
}

// saved is how robbers stop the merchants while the riders are after a wolf, and what
// comes of it.
func (cast *countryCast) saved(t float64, count func(int) int) {
	paths, patrol, meets := countryPaths(), countryWays().patrol, tradeMeets()
	// They turn about and run for the castle, until the riders are past them.
	const runs = 10.0
	far := min(goes(t, 5, countryWalks)-90, patrol.near(240)) - 44*min(goes(t, meets+1, 1), runs) + goes(t, meets+26, countryWalks)
	turn := easeIn((t-meets)/1.3) - easeIn((t-meets-24)/1.6)
	stands := t > meets && t < meets+1 || t > meets+1+runs && t < meets+26
	cast.merchants(patrol, far, turn, !stands, count)

	// The riders leave the road for the wolf, and hear of it there.
	const called = 2.0
	flock := 2 + paths.split/countryRides
	side := paths.side.long() - paths.split
	halt, goesOn := side+patrol.near(330)-paths.split, meets+36
	for i := range min(count(4), 6) {
		row, off, aside := figureRider, 40*float64(i/2), 16*float64(i%2)-8
		if i == 0 {
			row = figureCaptain
		}
		way, gallops := paths.side, t > flock
		far := min(goes(t, 2, countryRides), paths.split) + goes(t, flock, 75)
		far = min(far, paths.side.long()) - off
		moves := goes(t, flock, 75) < side
		if t > meets+called {
			way = paths.rescue
			ran := goes(t, meets+called, countryGallops)
			gallops = ran < halt
			moves = gallops || t > goesOn
			far = off + min(ran, halt) + goes(t, goesOn, countryWalks)
		}
		x, y, ok := cast.travels(row, way, far, aside, moves)
		if ok && i%2 == 0 {
			cast.torch(x, y-28, 1.4)
			if moves && gallops {
				_, _, left := way.at(far)
				cast.dust(x, y, far, left)
			}
		}
	}

	// The robbers run after the merchants, until they see the riders.
	in := countryWays().in
	sees, fled := meets+0.9-robbersCome, meets+12.5
	for i := range cast.tale.robbers(count) {
		back := easeIn((t - fled - 0.2*float64(i)) / robbersCome)
		if t < sees || back >= 1 {
			continue
		}
		hx, hy := robbersFrom(i)
		run := goes(t, meets+1, 42)
		long := 165 - 20*float64(i)
		tx, ty, _ := in.at(in.near(130) + 18*float64(i%3) + min(run, long))
		ty += 18 - 9*float64(i%3)
		on := easeIn((t-sees)/robbersCome) * (1 - back)
		f := countryFigure{row: figureRobber, step: countryStep(t+0.2*float64(i), 0.42), x: hx + (tx-hx)*on, y: hy + (ty-hy)*on, alpha: 1, left: back > 0}
		if run >= long && back == 0 {
			// They are too late, and stand there.
			f.step = figureSteps
		}
		cast.add(f)
	}
}

// wolfComes is when in the tale a wolf sets out for the flock, and when after that
// it is driven off. ok is false where none comes.
func (cast *countryCast) wolfComes() (starts, driven float64, ok bool) {
	if cast.tale.kind == taleTrade {
		// This one the riders see from the road.
		return 1, 2 + countryPaths().split/countryRides + 2.6 - 1, cast.tale.end == endChased
	}
	if cast.t == countryStill && cast.tale == (countryTale{}) {
		return 0, 0, false
	}
	// By day they seldom dare, and in uneasy times nobody watches out for them.
	chance := 0.25
	if cast.night {
		chance = 0.55
	}
	if cast.tale.uneasy {
		chance += 0.2
	}
	n := cast.tale.number*8191 + cast.seed
	return 15 + 60*rainNoise(n, 1511), 18, rainNoise(n, 1510) < chance
}

// pack is how many wolves there are.
func (cast *countryCast) pack() int {
	if cast.night {
		return 2 + cast.tale.number%2
	}
	return 1
}

func (cast *countryCast) wolves() {
	starts, driven, ok := cast.wolfComes()
	t := cast.t - cast.began - starts
	if !ok || t < 0 {
		return
	}
	way := countryPaths().prowls
	for i := range cast.pack() {
		late, end := 1.1*float64(i), way.long()-26*float64(i)
		// It trots up, and creeps the last of the way.
		far := min(goes(t, late, 30), end-55)
		far += min(goes(t, late+(end-55)/30, 9), 55)
		row, aside, flees := figureWolf, 11*float64(i%2), t > driven+0.3*float64(i)
		if flees {
			far -= goes(t, driven+0.3*float64(i), 78)
			cast.turned = true
		}
		if far <= 0 {
			cast.turned = false
			continue
		}
		cast.travels(row, way, far, aside, flees || far < end)
		cast.turned = false
	}
}

// strays has a sheep of the flock crowd together before the wolf, or walk off to the
// road and be driven home.
func (cast *countryCast) strays(sheep *countryFigure, i int) {
	in := cast.t - cast.began
	if starts, driven, ok := cast.wolfComes(); ok {
		t := in - starts
		crowds := easeIn((t-driven+6-1.5*rainNoise(i, 1520))/2.6) * (1 - easeIn((t-driven-8-3*rainNoise(i, 1521))/8))
		if crowds > 0 {
			sheep.x += (1138 + 0.45*(sheep.x-countryFold[0]) - sheep.x) * crowds
			sheep.y += (724 + 0.4*(sheep.y-countryFold[1]) - sheep.y) * crowds
			if crowds < 0.98 {
				sheep.row, sheep.step = figureTrots, countryStep(crowds*30, 9)
				sheep.left = t > driven
			}
		}
		return
	}
	if cast.tale.end != endSheep {
		return
	}
	way := countryPaths().stray
	late := 0.22 * float64(i)
	went, back := min(goes(in, strayStarts+late, 13), way.long()), goes(in, strayEnds+late, 22)
	far := went - back
	if far <= 0 {
		return
	}
	x, y, left := way.at(far)
	// They keep closer together on the way.
	near := 1 - 0.4*easeIn(far/60)
	sheep.x, sheep.y = x+(sheep.x-countryFold[0])*near, y+(sheep.y-countryFold[1])*near
	if went < way.long() || back > 0 {
		sheep.row, sheep.step, sheep.left = figureTrots, countryStep(far+float64(3*i), 9), left != (back > 0)
	}
}

// shepherd stands by his flock, and runs to where he is needed. At night the sheep
// are in the barn and he is at home, until a wolf comes.
func (cast *countryCast) shepherd() {
	paths, in := countryPaths(), cast.t-cast.began
	// waves is until when he shakes his staff: while a wolf is near him, or his sheep
	// are on the road.
	way, starts, waves, ends := paths.wards, math.Inf(1), math.Inf(1), math.Inf(1)
	if from, driven, ok := cast.wolfComes(); ok {
		starts, ends = from+driven-3, from+driven+8
		waves = from + driven + 1.4 + 0.3*float64(cast.pack()-1)
	} else if cast.tale.end == endSheep && !cast.night {
		way, starts, ends = paths.herds, 34, strayEnds+5
	}
	pace := 42.0
	if cast.night {
		way, pace = paths.barn, 22
	}
	went := min(goes(in, starts, pace), way.long())
	far := max(went-goes(in, ends, 19), 0)
	x, y, left := way.at(far)
	f := countryFigure{row: figureShepherd, step: figureSteps, x: x, y: y, size: 0.96, alpha: 1, left: !cast.night}
	if cast.night {
		if f.alpha = min(far/20, 1); far <= 0 {
			return
		}
	}
	switch {
	case in > waves && in < ends:
		// He looks after it.
	case in > starts && in < ends && went < way.long():
		f.step, f.left = countryStep(far, 26), left
	case in > starts && in < ends:
		f.row, f.step = figureDrives, countryStep(in, 0.9)
	case in > ends && far > 0:
		f.step, f.left = countryStep(far, 16), !left
	}
	cast.add(f)
	cast.torch(x, y-22, 1.4)
}

// countryGreen is where the village has its fire in the evening.
var countryGreen = mapPoint{715, 750}

// countryChats are the ways from the doors to where neighbors meet, two or three of
// them at each place, who stand before each other there.
var countryChats = sync.OnceValue(func() (chats [][]*countryWay) {
	for _, chat := range [][][]mapPoint{
		{{{642, 447}, {640, 456}, {632, 464}}, {{574, 468}, {620, 472}, {660, 465}}},
		{{{894, 758}, {920, 768}, {948, 764}}, {{1014, 743}, {1000, 758}, {977, 765}}, {{894, 758}, {930, 756}, {963, 755}}},
		{{{744, 688}, {738, 698}, {726, 706}}, {{744, 688}, {750, 698}, {754, 707}}},
		{{{564, 678}, {562, 684}, {556, 690}}, {{473, 683}, {520, 694}, {528, 691}}},
		{{{472, 471}, {470, 478}, {466, 484}}, {{574, 468}, {530, 482}, {494, 485}}},
		{{{701, 583}, {700, 590}, {690, 595}}, {{701, 583}, {708, 590}, {718, 594}}},
		{{{522, 598}, {520, 602}, {510, 606}}, {{522, 598}, {530, 602}, {538, 605}}},
	} {
		var ways []*countryWay
		for _, way := range chat {
			ways = append(ways, newCountryWay(way))
		}
		chats = append(chats, ways)
	}
	return chats
})

// countrySeats are the ways to the seats about the fire. The first are taken all the
// evening, and whoever has one of the others goes home for a while.
var countrySeats = sync.OnceValue(func() (seats []*countryWay) {
	for _, way := range [][]mapPoint{
		{{744, 688}, {690, 730}, {670, 754}}, {{744, 688}, {762, 730}, {760, 754}}, {{744, 688}, {710, 716}, {686, 734}},
		{{744, 688}, {750, 716}, {745, 734}}, {{564, 678}, {640, 712}, {656, 760}, {682, 772}}, {{744, 688}, {778, 730}, {772, 768}, {749, 773}},
	} {
		seats = append(seats, newCountryWay(way))
	}
	return seats
})

// comes is how far one is along the way who sets out at first, stays there until
// leaves and goes home again. back is set on the way home.
func (way *countryWay) comes(t, first, leaves float64) (far float64, back bool) {
	const pace = 14.0
	return min(goes(t, first, pace), way.long()) - goes(t, leaves, pace), t > leaves
}

// chats has neighbors come out of their houses by day, to talk with each other. One
// speaks at a time, when there is someone to hear it, and the others look at him.
func (cast *countryCast) chats(count func(int) int) {
	for i, ways := range countryChats() {
		if cast.night || i >= count(5) {
			return
		}
		n := func(k int) float64 { return rainNoise(i, 1530+k) }
		round := 95 + 40*n(1)
		at := math.Mod(cast.t+round*n(2), round)
		if cast.uneasy(cast.t - at) {
			continue
		}
		type neighbor struct {
			figure countryFigure
			here   bool
		}
		var all []neighbor
		var here []int
		for k, way := range ways {
			far, back := way.comes(at, 3*float64(k), round-26-3*float64(k))
			if far <= 0 {
				continue
			}
			x, y, left := way.at(far)
			f := countryFigure{row: figureVillager, step: countryStep(far, 15), x: x, y: y, size: 0.94, alpha: min(far/12, 1), left: left != back}
			if (i+k)%2 == 1 {
				f.row = figureWife
			}
			there := far == way.long()
			if there {
				f.step = figureSteps
				here = append(here, len(all))
			}
			all = append(all, neighbor{f, there})
		}
		if len(here) > 1 {
			// Each says a few words, and then another.
			turn := int(cast.t / 3.6)
			speaks := here[min(int(rainNoise(i*977+turn, 1540)*float64(len(here))), len(here)-1)]
			for _, k := range here {
				f, other := &all[k].figure, all[speaks].figure
				if k == speaks {
					other = all[here[0]].figure
					if k == here[0] {
						other = all[here[1]].figure
					}
					f.step = countryStep(cast.t, 1.8)
					if f.row == figureWife {
						f.row = figureWifeTalks
					} else {
						f.row = figureTalks
					}
				}
				f.left = other.x < f.x
			}
		} else if len(here) == 1 {
			// Who is there first looks out for the other.
			f := &all[here[0]].figure
			for _, other := range all {
				if !other.here {
					f.left = other.figure.x < f.x
				}
			}
		}
		for _, one := range all {
			cast.add(one.figure)
		}
	}
}

// evening is the fire in the village at night. One stands and tells of something, the
// others sit about the fire with their mugs, listen, and drink to it when it is told.
func (cast *countryCast) evening(count func(int) int) {
	if !cast.night {
		return
	}
	const round, tells, drinks = 26.0, 16.0, 3.2
	x, y, t := countryGreen[0], countryGreen[1], math.Mod(cast.t, 26)
	cast.add(countryFigure{row: figureFire, step: countryStep(cast.t, 0.8), x: x, y: y, size: 0.95, alpha: 1})
	cast.torch(x, y-8, 3.4)
	teller := countryFigure{row: figureVillager, step: figureSteps, x: x + 2, y: y - 30, size: 0.94, alpha: 1, left: math.Mod(cast.t, 9) < 4.5}
	if t < tells {
		teller.row, teller.step = figureTalks, countryStep(cast.t, 1.8)
	}
	cast.add(teller)
	for i, way := range countrySeats() {
		if i >= max(count(6), 2) {
			break
		}
		far, back := way.long(), false
		if i > 2 {
			// These come for a while, but not while there are robbers about.
			round := 120 + 30*rainNoise(i, 1550)
			at := math.Mod(cast.t+round*rainNoise(i, 1551), round)
			if cast.uneasy(cast.t - at) {
				continue
			}
			far, back = way.comes(at, 0, round-24)
		}
		if far <= 0 {
			continue
		}
		fx, fy, left := way.at(far)
		if far < way.long() {
			cast.add(countryFigure{row: figureVillager, step: countryStep(far, 15), x: fx, y: fy, size: 0.94, alpha: min(far/12, 1), left: left != back})
			continue
		}
		f := countryFigure{row: figureDrinks, step: figureSteps, x: fx, y: fy, size: 0.94, alpha: 1, left: fx > x}
		// They all drink when the tale is told, and one or the other once more after it.
		sips := t - tells
		if sips > drinks && rainNoise(int(cast.t/round)*31+i, 1552) < 0.5 {
			sips -= drinks + 0.4 + 2*rainNoise(i, 1553)
		}
		if sips >= 0 && sips < drinks {
			f.step = int(sips / drinks * figureSteps)
		}
		cast.add(f)
	}
}

// rounds has the watch go about at night when it is out of the way of all who come
// down from the castle. Where no thief is about, it comes once more.
func (cast *countryCast) rounds(in float64) {
	if !cast.night {
		return
	}
	const late = 118.0
	switch {
	case cast.tale.kind == taleWar:
		cast.watch(in - late)
	case cast.tale.kind == taleTrade:
		cast.watch(in - 106)
	default:
		cast.watch(in - 16)
		if cast.tale.thief == thiefNone {
			cast.watch(in - late)
		}
	}
}

// watch are two soldiers, who go through the village at night. On the lane they
// meet one who is still on his way. They hold the lantern up to him and ask where he
// goes, he tells them, and they let him go on.
func (cast *countryCast) watch(in float64) {
	const asks, pace = 11.0, 18.0
	paths := countryPaths()
	t := in - paths.met/countryWalks
	held := t >= 0 && t < asks
	far := min(goes(in, 0, countryWalks), paths.met) + goes(t, asks, countryWalks)
	if x, y, ok := cast.travels(figureLantern, paths.rounds, far, 0, !held); ok {
		cast.torch(x, y-22, 1.7)
	}
	cast.travels(figureSpear, paths.rounds, far-27, -9, !held)
	passed := min(goes(t, -paths.asked/pace, pace), paths.asked) + goes(t, asks, pace)
	row, step := figurePeasant, !held
	if held && (t > 2.5 && t < 5.3 || t > 7 && t < 9.6) {
		row = figureAnswers
	}
	before := len(cast.figures)
	// He goes around them.
	x, y, ok := cast.travels(row, paths.passes, passed, 13*easeIn((t-asks)/1.4), step)
	if ok {
		if row == figureAnswers {
			cast.figures[before].step = countryStep(t, 1.7)
		}
		cast.torch(x, y-14, 0.8)
	}
}

// halts is how the watch stops the merchants at night, where the way to the castle
// leaves the road: one holds up the lantern, and the other looks at what they carry.
func (cast *countryCast) halts(t float64) {
	const looks, stays, lets = 41.0, 5.5, tradeGoesOn + 14
	way := countryPaths().halts
	long := way.long()
	back := goes(t, lets, countryWalks)
	far := min(goes(t, 1, countryWalks), long) - back
	moves := far < long
	// They step off the road for the wagons.
	aside := -15 * easeIn((t-tradeGoesOn+2)/1.5) * (1 - easeIn((t-lets)/1.5))
	cast.turned = back > 0
	if x, y, ok := cast.travels(figureLantern, way, far, aside, moves); ok {
		cast.torch(x, y-22, 1.7)
	}
	const goesFor = 4.5
	on := easeIn((t-looks)/goesFor) * (1 - easeIn((t-looks-goesFor-stays)/goesFor))
	if on == 0 {
		cast.travels(figureSpear, way, far-27, aside, moves)
	} else {
		x, y, _ := way.at(far - 27)
		step := figureSteps
		if on < 1 {
			step = countryStep(on*100, 17)
		}
		cast.add(countryFigure{row: figureSpear, step: step, x: x + (1262-x)*on, y: y + (560-y)*on, alpha: 1, left: t > looks+goesFor+stays})
	}
	cast.turned = false
}

// thief is he who comes by the road from the east, and goes into a house while its
// owner is out.
func (cast *countryCast) thief(in float64) {
	if cast.tale.thief == thiefNone {
		return
	}
	const comes, pace = 78.0, 17.0
	t, paths := in-comes, countryPaths()
	sneak, escape := paths.sneak, paths.escape
	// He stops in the yard to look about.
	yard := sneak.long() - 62
	far := min(goes(t, 0, pace), yard) + goes(t, yard/pace+3, pace)
	inside := sneak.long()/pace + 3
	if cast.tale.thief == thiefOwner {
		cast.mistaken(t, far, inside)
		return
	}
	if t > 0 && t < inside {
		row, looks := figureThief, t > yard/pace && t < yard/pace+3
		cast.turned = looks && math.Mod(t, 1.6) < 0.8
		cast.travels(row, sneak, far, 0, !looks)
		cast.turned = false
	}
	// Out he comes with a sack, and runs once he is seen.
	out := inside + 8
	seen := out + 4
	ran := min(goes(t, out, 19), 76) + goes(t, seen, 32)
	drops := escape.near(1122)
	if cast.tale.thief == thiefAway {
		drops = escape.near(1146)
	}
	caught := seen + (drops-76)/32
	switch {
	case t <= out:
	case t < caught:
		cast.travels(figureSack, escape, ran, 0, true)
	case cast.tale.thief == thiefAway:
		cast.travels(figureThief, escape, ran, 0, true)
	}
	// The owner is at the neighbors', runs after him, and takes the sack home.
	sx, sy, _ := escape.at(drops)
	stop := paths.chase.near(sx - 24)
	owner := goes(t, seen-0.5, 35)
	reached := seen - 0.5 + stop/35
	takes := max(reached, caught) + 3
	switch {
	case owner <= 0:
	case owner < stop:
		cast.travels(figureChases, paths.chase, owner, 0, true)
	case t < takes:
		cast.travels(figurePeasant, paths.chase, stop, 0, false)
	default:
		cast.travels(figurePeasant, sneak, sneak.near(sx-24)+goes(t, takes, 19), 0, true)
	}
	if t > caught && t < takes {
		cast.add(countryFigure{row: figureSack, step: figureSteps, x: sx - 8, y: sy + 9, size: 0.9, alpha: min((takes-t)*2, 1)})
	}
	if cast.tale.thief != thiefCaught {
		return
	}
	// Two of the watch come down from the castle just then, and lead him up there.
	watch := paths.watch
	long := watch.long()
	came := min(goes(t, caught-long/countryWalks, countryWalks), long)
	back := goes(t, caught+5, countryWalks)
	at := came - back
	walks := came < long || back > 0
	cast.turned = back > 0
	cast.travels(figureSpear, watch, at-14, 4, walks)
	if x, y, ok := cast.travels(figureSpear, watch, at-62, 0, walks); ok {
		cast.torch(x, y-26, 1.3)
	}
	cast.turned = false
	if t >= caught {
		led := easeIn((t - caught - 3) / 2.4)
		if place := long - 38*led - back; place > 0 {
			x, y, _ := watch.at(place)
			_, _, left := watch.at(place)
			step := figureSteps
			if led > 0 {
				step = countryStep(place, 17)
			}
			cast.add(countryFigure{row: figureCaptive, step: step, x: sx + (x-sx)*led, y: sy + (y-sy)*led, alpha: gateDark(x, y), left: !left})
		}
	}
}

// mistaken is he who seems a thief, but cannot find the key to his own door.
func (cast *countryCast) mistaken(t, far, inside float64) {
	paths := countryPaths()
	door := paths.sneak.long() - 22
	asked := inside + 12
	goesIn := asked + 7
	if t > 0 {
		row, moves := figureThief, far < door
		if t > asked+2 {
			// He throws back his hood.
			row = figurePeasant
		}
		cast.turned = !moves && t < asked && math.Mod(t, 3) < 1.5
		cast.travels(row, paths.sneak, min(far, door)+goes(t, goesIn, 14), 0, moves || t > goesIn)
		cast.turned = false
	}
	long := paths.visit.long()
	came := min(goes(t, asked-long/countryWalks, countryWalks), long)
	back := goes(t, goesIn, countryWalks)
	cast.turned = back > 0
	for i := range 2 {
		cast.travels(figureSpear, paths.visit, came-back-1-26*float64(i), 5*float64(i), came < long || back > 0)
	}
	cast.turned = false
}

// atones has a thief who was caught sow a field, some tales later.
func (cast *countryCast) atones() {
	tale, in := cast.tale, cast.t-cast.began
	since := tale.number - tale.caught
	if cast.night || tale.caught == 0 || since < paysFrom || since >= paysUntil {
		return
	}
	// He comes over the hill in the first of them, and leaves in the last.
	far := 170.0
	if since == paysFrom {
		far = min(goes(in, 6, 13), far)
	}
	if since == paysUntil-1 {
		far = min(far, 13*(countryRound-20-in))
	}
	if far <= 0 {
		return
	}
	cast.add(countryFigure{row: figureAtones, step: countryStep(cast.t, 1.9), x: 930 + 0.12*far, y: -40 + far + 14*math.Sin(cast.t/6)*far/170, size: 0.94, alpha: 1, left: since == paysFrom && far < 170})
}

// The country is painted as on an old map, with a quill and washes of color: no
// line is quite straight or of one width.

type mapPoint = [2]float64

// mapInks are the colors of the country.
type mapInks struct {
	line, grass, road, field, straw, water, tree, roof, thatch, wall, rock, fence draw.Color
	red, blue, ochre, skin, steel, horse                                          draw.Color
	night                                                                         bool
}

var (
	mapDay = mapInks{line: draw.Hex("#4a3222"), grass: draw.Hex("#a3a16c"), road: draw.Hex("#d8d0b5"), field: draw.Hex("#cdbd8a"), straw: draw.Hex("#b7ad74"), water: draw.Hex("#8c9fa3"),
		tree: draw.Hex("#77734a"), roof: draw.Hex("#a9573b"), thatch: draw.Hex("#cfbf8c"), wall: draw.Hex("#d9cba6"), rock: draw.Hex("#b3a68a"), fence: draw.Hex("#a0583f"),
		red: draw.Hex("#b5352a"), blue: draw.Hex("#35608f"), ochre: draw.Hex("#d9a03c"), skin: draw.Hex("#e0b48c"), steel: draw.Hex("#c3c6c4"), horse: draw.Hex("#7a5236")}
	mapNight = mapInks{line: draw.Hex("#0a0d12"), grass: draw.Hex("#232e2d"), road: draw.Hex("#4c5055"), field: draw.Hex("#393b32"), straw: draw.Hex("#2f362f"), water: draw.Hex("#2b4c66"),
		tree: draw.Hex("#1a2826"), roof: draw.Hex("#6b372c"), thatch: draw.Hex("#5c5440"), wall: draw.Hex("#686557"), rock: draw.Hex("#4a4d52"), fence: draw.Hex("#533630"),
		red: draw.Hex("#b8402f"), blue: draw.Hex("#3d6ea6"), ochre: draw.Hex("#c9953c"), skin: draw.Hex("#c79a76"), steel: draw.Hex("#9aa3aa"), horse: draw.Hex("#6b4a34"), night: true}
)

// mapPen draws, in units of which scale make a pixel's length.
type mapPen struct {
	p     *draw.Canvas
	scale float64
	mapInks
	// What is drawn is moved by x and y after it is made zoom times as large, 0 for as it is.
	x, y, zoom float64
	// strokes counts them, for each to tremble in its own way.
	strokes int
}

// curve is a smooth line through points.
func (m *mapPen) curve(points []mapPoint, closed bool) []mapPoint {
	n := len(points)
	at := func(i int) mapPoint {
		if closed {
			return points[(i+n)%n]
		}
		return points[min(max(i, 0), n-1)]
	}
	last := n - 1
	if closed {
		last = n
	}
	var out []mapPoint
	for i := range last {
		a, b, c, d := at(i-1), at(i), at(i+1), at(i+2)
		for step := range 10 {
			t := float64(step) / 10
			var q mapPoint
			for k := range 2 {
				q[k] = 0.5 * (2*b[k] + (c[k]-a[k])*t + (2*a[k]-5*b[k]+4*c[k]-d[k])*t*t + (3*b[k]-a[k]-3*c[k]+d[k])*t*t*t)
			}
			out = append(out, q)
		}
	}
	return append(out, at(last))
}

// wave is a slow tremble along a stroke, from -1 to 1.
func (m *mapPen) wave(at float64, k int) float64 {
	i := math.Floor(at)
	f := at - i
	f = f * f * (3 - 2*f)
	a, b := rainNoise(int(i)+m.strokes*131, k), rainNoise(int(i)+1+m.strokes*131, k)
	return 2*(a+(b-a)*f) - 1
}

// quill draws a line through points, width wide, thin at its ends.
func (m *mapPen) quill(points []mapPoint, width float64, ink draw.Color) {
	m.strokes++
	type step struct{ x, y, gone float64 }
	var steps []step
	gone := 0.0
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		long := math.Hypot(b[0]-a[0], b[1]-a[1])
		parts := max(int(long/3.5), 1)
		for part := range parts {
			t := float64(part) / float64(parts)
			steps = append(steps, step{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, gone + long*t})
		}
		gone += long
	}
	end := points[len(points)-1]
	steps = append(steps, step{end[0], end[1], gone})
	if len(steps) < 2 || gone == 0 {
		return
	}
	left, right := make([]mapPoint, len(steps)), make([]mapPoint, len(steps))
	for i, at := range steps {
		a, b := steps[max(i-1, 0)], steps[min(i+1, len(steps)-1)]
		dx, dy := b.x-a.x, b.y-a.y
		long := max(math.Hypot(dx, dy), 0.001)
		nx, ny := -dy/long, dx/long
		off := 0.55 * m.wave(at.gone/17, 1) * min(gone/40, 1)
		tip := min(min(at.gone, gone-at.gone)/(4*width), 1)
		half := width / 2 * (0.78 + 0.32*m.wave(at.gone/11, 2)) * (0.35 + 0.65*tip)
		left[i] = mapPoint{at.x + nx*(off+half), at.y + ny*(off+half)}
		right[len(steps)-1-i] = mapPoint{at.x + nx*(off-half), at.y + ny*(off-half)}
	}
	m.fill(append(left, right...), ink)
}

// line draws straight strokes from point to point.
func (m *mapPen) line(width float64, points ...mapPoint) {
	for i := 1; i < len(points); i++ {
		m.quill(points[i-1:i+1], width, m.mapInks.line)
	}
}

// place is where a point is, in pixels.
func (m *mapPen) place(q mapPoint) (x, y float32) {
	zoom := cmp.Or(m.zoom, 1)
	return float32((q[0]*zoom + m.x) * m.scale), float32((q[1]*zoom + m.y) * m.scale)
}

// spots is place for the canvas.
func (m *mapPen) spots(points []mapPoint) []mapPoint {
	out := make([]mapPoint, len(points))
	for i, q := range points {
		x, y := m.place(q)
		out[i] = mapPoint{float64(x), float64(y)}
	}
	return out
}

func (m *mapPen) fill(points []mapPoint, ink draw.Color) { m.p.Fill(m.spots(points), ink) }

// paint is a shape of one color with its outline.
func (m *mapPen) paint(ink draw.Color, width float64, points ...mapPoint) {
	m.fill(points, ink)
	m.quill(append(points[:len(points):len(points)], points[0]), width, m.mapInks.line)
}

// plate is a paint with straight sides, whose corners stay sharp.
func (m *mapPen) plate(ink draw.Color, width float64, points ...mapPoint) {
	m.fill(points, ink)
	m.line(width, append(points[:len(points):len(points)], points[0])...)
}

// shade is ink darker where by is under 1, and lighter over it.
func shade(ink draw.Color, by float64) draw.Color {
	part := func(v uint8) uint8 { return uint8(min(float64(v)*by, 255)) }
	ink.R, ink.G, ink.B = part(ink.R), part(ink.G), part(ink.B)
	return ink
}

// The medieval country is seen aslant from above: a village along its road, fields,
// woods, a stream and a castle. It never changes, so it is painted once, on a
// canvas. Who moves about in it is above.

// countryW and countryH are the size of the country, in its own units. It covers
// the window, which cuts off what is too much of it.
const countryW, countryH, countryFine = 1600.0, 1000.0, 1.5

// The ways of the country. Whoever travels keeps to them.
var (
	countryRoad = []mapPoint{{-60, 668}, {90, 628}, {230, 566}, {372, 528}, {520, 512}, {700, 486}, {880, 492}, {1040, 512}, {1160, 484}}
	// countryClimb goes on from it, up the mountain to the gate of the castle.
	countryClimb = []mapPoint{{1160, 484}, {1270, 466}, {1390, 442}, {1456, 412}, {1410, 380}, {1300, 366}, {1194, 344}, {1158, 318}, {1204, 298}, {1268, 288}, {1300, 270}, {1300, 246}}
	countryEast  = []mapPoint{{1100, 502}, {1230, 540}, {1380, 560}, {1500, 530}, {1660, 505}}
	countryUp    = []mapPoint{{716, 486}, {742, 390}, {724, 280}, {770, 160}, {760, 60}, {790, -50}}
	countryDown  = []mapPoint{{800, 488}, {830, 590}, {800, 700}, {850, 810}, {960, 900}, {1010, 1050}}
	countryLane  = []mapPoint{{820, 640}, {940, 668}, {1070, 650}, {1140, 580}, {1160, 520}}
	countryBeck  = []mapPoint{{470, -40}, {452, 70}, {390, 170}, {404, 290}, {356, 400}, {372, 530}, {330, 650}, {362, 780}, {310, 900}, {330, 1050}}
)

type countryField struct {
	at     [4]mapPoint
	strips int
}

var countryFields = []countryField{
	{[4]mapPoint{{-20, 40}, {196, -20}, {330, 330}, {150, 440}}, 6},
	{[4]mapPoint{{-20, 470}, {60, 440}, {150, 560}, {-20, 610}}, 3},
	{[4]mapPoint{{500, 40}, {690, 30}, {672, 230}, {500, 260}}, 5},
	{[4]mapPoint{{840, 20}, {1010, 60}, {960, 260}, {812, 230}}, 5},
	{[4]mapPoint{{430, 800}, {640, 740}, {740, 930}, {500, 1010}}, 6},
	{[4]mapPoint{{1180, 660}, {1420, 640}, {1480, 800}, {1210, 840}}, 7},
	{[4]mapPoint{{1450, 610}, {1620, 590}, {1620, 780}, {1520, 790}}, 4},
	{[4]mapPoint{{30, 760}, {210, 720}, {250, 860}, {50, 930}}, 5},
}

// countryHouse is a house about x and y, long along turn.
type countryHouse struct {
	x, y, long, wide, turn float64
	straw                  bool
}

var countryHouses = []countryHouse{
	{470, 452, 74, 40, -0.1, false}, {566, 440, 60, 38, 1.35, true}, {640, 428, 70, 40, -0.15, false}, {800, 424, 84, 44, 0.05, false}, {905, 432, 64, 40, 1.5, true},
	{992, 446, 74, 40, 0.12, false}, {520, 580, 70, 40, -0.12, true}, {606, 572, 62, 40, 1.45, false}, {700, 562, 84, 44, -0.05, false}, {906, 572, 80, 42, 0.05, false},
	{1012, 588, 62, 38, 1.4, true}, {806, 330, 70, 38, 0.1, false}, {742, 660, 60, 36, 1.5, false}, {900, 740, 72, 40, 0.3, true},
	{1010, 726, 64, 38, -0.2, false}, {566, 660, 66, 38, 0.1, true}, {470, 660, 54, 34, 1.4, false},
}

// countryYards are the fences.
var countryYards = [][]mapPoint{
	{{430, 480}, {424, 390}, {520, 376}, {530, 474}}, {{530, 474}, {520, 376}, {610, 362}, {690, 372}, {694, 456}},
	{{766, 460}, {760, 372}, {870, 366}, {872, 462}}, {{872, 462}, {870, 366}, {960, 380}, {1050, 392}, {1060, 480}},
	{{480, 548}, {476, 620}, {560, 616}, {652, 612}, {646, 530}}, {{652, 612}, {770, 604}, {772, 520}},
	{{860, 530}, {866, 622}, {960, 630}, {1070, 616}, {1078, 548}}, {{430, 620}, {424, 710}, {530, 706}, {640, 696}},
	{{862, 690}, {850, 776}, {960, 790}, {1070, 770}, {1080, 690}},
	{{520, 376}, {490, 350}, {488, 290}, {506, 284}}, {{640, 284}, {668, 290}, {672, 340}, {610, 362}}, {{766, 290}, {860, 286}, {868, 366}},
}

// countryWoods are the middle of each wood, how far it spreads and how many
// trees stand there.
var countryWoods = [][5]float64{
	{300, 90, 90, 90, 26}, {250, 690, 76, 46, 16}, {150, 960, 170, 46, 32}, {1480, 250, 130, 120, 60}, {1540, 60, 110, 80, 34}, {1060, 160, 60, 120, 28}, {1400, 920, 200, 70, 54},
	{1090, 880, 70, 70, 20}, {620, 130, 220, 160, 14}, {560, 540, 330, 220, 46}, {950, 540, 300, 260, 50}, {430, 330, 40, 90, 14}, {1330, 600, 220, 50, 22}, {60, 400, 90, 260, 18},
	{420, 760, 70, 60, 14}, {740, 860, 90, 90, 18}, {1100, 420, 60, 40, 10}, {1420, 420, 120, 30, 14}, {250, 480, 60, 40, 10},
}

// flat puts a point of the country, high over the ground, where it is seen.
func flat(x, y, high float64) mapPoint { return mapPoint{x, y - 0.8*high} }

// ribbon is a way through points, wide on the whole.
func (m *mapPen) ribbon(points []mapPoint, wide, rough float64, ink draw.Color) (left, right []mapPoint) {
	m.strokes++
	way := m.curve(points, false)
	left, right = make([]mapPoint, len(way)), make([]mapPoint, len(way))
	for i, at := range way {
		a, b := way[max(i-1, 0)], way[min(i+1, len(way)-1)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		long := max(math.Hypot(dx, dy), 0.001)
		one, other := wide/2+rough*m.wave(float64(i)/3, 1), wide/2+rough*m.wave(float64(i)/3, 2)
		left[i] = mapPoint{at[0] - dy/long*one, at[1] + dx/long*one}
		right[i] = mapPoint{at[0] + dy/long*other, at[1] - dx/long*other}
	}
	back := slices.Clone(right)
	slices.Reverse(back)
	m.fill(append(slices.Clone(left), back...), ink)
	return left, right
}

func (m *mapPen) farmland(field countryField, seed int) {
	at := func(u, v float64) mapPoint {
		a, b, c, d := field.at[0], field.at[1], field.at[2], field.at[3]
		var q mapPoint
		for k := range 2 {
			q[k] = (a[k]*(1-u)+b[k]*u)*(1-v) + (d[k]*(1-u)+c[k]*u)*v
		}
		return q
	}
	for i := range field.strips {
		u0, u1 := (float64(i)+0.04)/float64(field.strips), (float64(i)+0.94)/float64(field.strips)
		ink := m.field
		if (i+seed)%3 == 1 {
			ink = m.straw
		}
		ink = shade(ink, 0.94+0.12*rainNoise(i+seed*20, 1310))
		m.fill([]mapPoint{at(u0, 0), at(u1, 0), at(u1, 1), at(u0, 1)}, ink)
		m.quill([]mapPoint{at(u1, 0), at(u1, 0.5), at(u1, 1)}, 1.1, m.mapInks.line.Alpha(0.5))
		for k := 1; k < 4; k++ {
			u := u0 + (u1-u0)*float64(k)/4
			from, to := 0.02+0.1*rainNoise(i*4+k, 1311+seed), 0.98-0.1*rainNoise(i*4+k, 1312+seed)
			m.quill([]mapPoint{at(u, from), at(u, (from+to)/2), at(u, to)}, 0.8, m.mapInks.line.Alpha(0.24))
		}
	}
}

// house is one with a ridge along its length.
func (m *mapPen) house(h countryHouse, seed int) {
	sin, cos := math.Sincos(h.turn)
	at := func(a, b, high float64) mapPoint { return flat(h.x+a*cos-b*sin, h.y+(a*sin+b*cos)*0.85, high) }
	l, w, wall, top := h.long/2, h.wide/2, 17.0, 17+h.wide*0.52
	m.fill([]mapPoint{at(-l, -w, 0), {at(l, -w, 0)[0] + 15, at(l, -w, 0)[1] + 7}, {at(l, w, 0)[0] + 15, at(l, w, 0)[1] + 9}, {at(-l, w, 0)[0] + 12, at(-l, w, 0)[1] + 9}}, m.mapInks.line.Alpha(0.24))
	roof := m.roof
	if h.straw {
		roof = m.thatch
	}
	roof = shade(roof, 0.9+0.2*rainNoise(seed, 1320))
	// Only the sides that face the viewer show.
	for _, end := range [2]float64{-1, 1} {
		if end*sin > 0.02 {
			m.plate(shade(m.wall, 1-0.12*end*cos), 1.3, at(end*l, -w, 0), at(end*l, w, 0), at(end*l, w, wall), at(end*l, 0, top), at(end*l, -w, wall))
			m.lamp(at(end*l, 0, wall*0.8), 4, 6)
		}
	}
	side := 1.0
	if cos < 0 {
		side = -1
	}
	if math.Abs(cos) > 0.1 {
		m.plate(m.wall, 1.3, at(-l, side*w, 0), at(l, side*w, 0), at(l, side*w, wall), at(-l, side*w, wall))
		for _, a := range []float64{-0.62, 0.55} {
			m.lamp(at(a*l, side*w, wall*0.42), 4, 6)
		}
		m.fill([]mapPoint{at(-0.12*l, side*w, 0), at(0.12*l, side*w, 0), at(0.12*l, side*w, wall*0.72), at(-0.12*l, side*w, wall*0.72)}, m.mapInks.line)
	}
	const over = 4
	for _, b := range [2]float64{-side, side} {
		light := 1.12
		if (b*-sin) > 0.3 || b == side && math.Abs(sin) < 0.5 {
			light = 0.92
		}
		eave := wall - 3
		m.plate(shade(roof, light), 1.6, at(-l-over, b*(w+over), eave), at(l+over, b*(w+over), eave), at(l+over, 0, top), at(-l-over, 0, top))
		rows := int(h.long / 7)
		for i := 1; i < rows; i++ {
			a := (2*float64(i)/float64(rows) - 1) * (l + over)
			from, to := 0.1+0.3*rainNoise(seed*40+i, 1321), 0.7+0.3*rainNoise(seed*40+i, 1322)
			down := func(t float64) mapPoint { return at(a, b*(w+over)*t, top+(eave-top)*t) }
			m.quill([]mapPoint{down(from), down(to)}, 0.8, m.mapInks.line.Alpha(0.5))
		}
	}
	m.quill([]mapPoint{at(-l-over, 0, top+0.5), at(l+over, 0, top+0.5)}, 2, m.mapInks.line)
	if seed%2 == 0 {
		q := at(l*0.45, 0, top)
		m.plate(m.rock, 1.1, mapPoint{q[0] - 4, q[1] + 3}, mapPoint{q[0] + 4, q[1] + 3}, mapPoint{q[0] + 4, q[1] - 9}, mapPoint{q[0] - 4, q[1] - 9})
	}
}

// lamp is a window, which is lit at night.
func (m *mapPen) lamp(at mapPoint, w, h float64) {
	ink := m.mapInks.line
	if m.night {
		ink = draw.Hex("#ffc35a")
		r := 4 * h
		x0, y0 := m.place(mapPoint{at[0] - r, at[1] - r})
		x1, y1 := m.place(mapPoint{at[0] + r, at[1] + r})
		m.p.Glow(draw.Rect{X: float64(x0), Y: float64(y0), W: float64(x1 - x0), H: float64(y1 - y0)}, float64((x1-x0)/2),
			draw.Stop{Color: ink.Alpha(0.4), At: 0}, draw.Stop{Color: ink.Alpha(0), At: 0.68})
	}
	m.fill([]mapPoint{{at[0] - w/2, at[1] + h/2}, {at[0] - w/2, at[1] - h/2}, {at[0] + w/2, at[1] - h/2}, {at[0] + w/2, at[1] + h/2}}, ink)
}

// tree is a crown seen from above, darker away from the light.
func (m *mapPen) tree(x, y, r float64, seed int) {
	ring := func(dx, dy, by float64) []mapPoint {
		var points []mapPoint
		for i := range 11 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / 11)
			long := r * by * (0.88 + 0.24*rainNoise(seed*11+i, 1330))
			points = append(points, mapPoint{x + dx + cos*long, y - r*0.7 + dy + sin*long*0.92})
		}
		return m.curve(points, true)
	}
	tint := shade(m.mapInks.tree, 0.88+0.26*rainNoise(seed, 1331))
	m.fill(ring(r*0.45, r*0.55, 0.95), m.mapInks.line.Alpha(0.22))
	m.paint(shade(tint, 0.82), 1.5, ring(0, 0, 1)...)
	m.fill(ring(-r*0.14, -r*0.15, 0.76), tint)
	m.fill(ring(-r*0.28, -r*0.3, 0.42), shade(tint, 1.14))
	for i := range 3 {
		a := 2.1*float64(i) + 5*rainNoise(seed, 1332)
		cx, cy := x+math.Cos(a)*r*0.42, y-r*0.7+math.Sin(a)*r*0.4
		m.quill(m.curve([]mapPoint{{cx - r*0.2, cy + r*0.06}, {cx - r*0.05, cy + r*0.17}, {cx + r*0.18, cy + r*0.02}}, false), 1, m.mapInks.line.Alpha(0.65))
	}
}

func (m *mapPen) fenceLine(a, b mapPoint) {
	m.quill([]mapPoint{{a[0] + 2, a[1] + 3}, {b[0] + 2, b[1] + 3}}, 5, m.mapInks.line.Alpha(0.2))
	m.quill([]mapPoint{a, b}, 6, m.mapInks.line)
	m.quill([]mapPoint{{a[0], a[1] - 0.8}, {b[0], b[1] - 0.8}}, 3.6, m.fence)
	parts := int(math.Hypot(b[0]-a[0], b[1]-a[1]) / 7)
	for i := 1; i < parts; i++ {
		t := float64(i) / float64(parts)
		x, y := a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t
		m.quill([]mapPoint{{x - 0.6, y - 3}, {x + 0.6, y + 2}}, 0.9, m.mapInks.line.Alpha(0.7))
	}
}

// rampart is a piece of wall from a to b.
func (m *mapPen) rampart(a, b mapPoint, high float64, light float64) {
	up := func(p mapPoint, h float64) mapPoint { return mapPoint{p[0], p[1] - 0.8*h} }
	m.plate(shade(m.wall, light), 1.6, a, b, up(b, high), up(a, high))
	long := math.Hypot(b[0]-a[0], b[1]-a[1])
	on := func(t float64) mapPoint { return mapPoint{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t} }
	for i := range int(long / 9) {
		t, h := 0.04+0.86*rainNoise(i, 1340), high*(0.15+0.7*rainNoise(i, 1341))
		m.quill([]mapPoint{up(on(t), h), up(on(t+7/long), h)}, 0.8, m.mapInks.line.Alpha(0.6))
	}
	teeth := max(int(long/11), 2)
	for i := range teeth {
		p, q := on((float64(i)+0.2)/float64(teeth)), on((float64(i)+0.75)/float64(teeth))
		m.plate(shade(m.wall, light*1.06), 1.1, up(p, high-1), up(q, high-1), up(q, high+8), up(p, high+8))
	}
}

// keep is a round tower at x and y.
func (m *mapPen) keep(x, y, r, high float64, roofed bool) {
	arc := func(cy, r float64, from, to float64) []mapPoint {
		var points []mapPoint
		for i := range 13 {
			sin, cos := math.Sincos(from + (to-from)*float64(i)/12)
			points = append(points, mapPoint{x + cos*r, cy + sin*r*0.42})
		}
		return points
	}
	top := y - high
	m.fill(append(arc(y, r, 0, math.Pi), mapPoint{x + r*2.2, y + r*0.9}), m.mapInks.line.Alpha(0.2))
	m.paint(m.wall, 1.7, append(arc(y, r, 0, math.Pi), arc(top, r, math.Pi, 0)...)...)
	m.fill(append(append([]mapPoint{{x + r*0.35, top + r*0.4}}, mapPoint{x + r, top}), mapPoint{x + r, y}, mapPoint{x + r*0.35, y + r*0.38}), m.mapInks.line.Alpha(0.2))
	for i := range int(high / 7) {
		h, a := top+6+(high-8)*rainNoise(i+int(x), 1342), -r*0.8+r*1.3*rainNoise(i+int(x), 1343)
		m.quill([]mapPoint{{x + a, h + 3}, {x + a + r*0.3, h + 3}}, 0.8, m.mapInks.line.Alpha(0.6))
	}
	m.lamp(mapPoint{x - r*0.15, top + high*0.32}, r*0.24, r*0.5)
	wide := r * 1.18
	m.paint(shade(m.wall, 1.05), 1.4, append(arc(top, wide, 0, math.Pi), arc(top-r*0.4, wide, math.Pi, 0)...)...)
	if roofed {
		m.paint(m.roof, 1.7, append(arc(top-r*0.4, wide*1.08, 0, math.Pi), mapPoint{x, top - r*2.7})...)
		m.fill([]mapPoint{{x, top - r*2.6}, {x + wide, top - r*0.38}, {x + wide*0.45, top}}, m.mapInks.line.Alpha(0.22))
		return
	}
	m.paint(shade(m.wall, 0.62), 1.3, arc(top-r*0.4, wide*0.98, 0, 2*math.Pi)...)
	for i := range 6 {
		a := math.Pi * (0.06 + 0.176*float64(i))
		cx, cy := x+math.Cos(a)*wide*0.94, top-r*0.4+math.Sin(a)*wide*0.4
		w := r * 0.17
		m.plate(shade(m.wall, 1.05), 1, mapPoint{cx - w, cy}, mapPoint{cx + w, cy}, mapPoint{cx + w, cy - r*0.36}, mapPoint{cx - w, cy - r*0.36})
	}
}

func (m *mapPen) crag(x, y, w, h float64) {
	points := []mapPoint{{x - w*0.62, y}, {x - w*0.5, y - h*0.3}, {x - w*0.42, y - h*0.42}, {x - w*0.38, y - h*0.72}, {x - w*0.27, y - h*0.8}, {x - w*0.24, y - h},
		{x + w*0.24, y - h}, {x + w*0.28, y - h*0.82}, {x + w*0.4, y - h*0.66}, {x + w*0.42, y - h*0.4}, {x + w*0.56, y - h*0.26}, {x + w*0.66, y}}
	m.plate(m.rock, 2, points...)
	m.fill([]mapPoint{{x + w*0.08, y - h}, {x + w*0.24, y - h}, points[7], points[8], points[9], points[10], points[11], {x + w*0.1, y}, {x + w*0.18, y - h*0.4}}, m.mapInks.line.Alpha(0.2))
	for i := range 9 {
		n := func(k int) float64 { return rainNoise(i+int(x), 1250+k) }
		t := 0.08 + 0.8*n(1)
		at := x + w*(-0.32+0.62*n(2))
		m.line(1.1, mapPoint{at, y - h*t}, mapPoint{at + w*0.05, y - h*(t-0.09)}, mapPoint{at - w*0.01, y - h*(t-0.17)})
	}
}

// castle stands on the mountain, with a tower on each of two crags.
func (m *mapPen) castle(x, y float64) {
	corners := []mapPoint{{x - 150, y + 14}, {x - 168, y - 50}, {x - 60, y - 96}, {x + 76, y - 96}, {x + 172, y - 48}, {x + 150, y + 14}, {x + 30, y + 46}, {x - 30, y + 46}}
	yard := slices.Clone(corners)
	m.fill(yard, m.road)
	for i := 1; i < 4; i++ {
		m.rampart(corners[i], corners[i+1], 26, 0.86)
	}
	m.keep(corners[2][0], corners[2][1]+2, 13, 40, true)
	m.keep(corners[3][0], corners[3][1]+2, 13, 40, true)
	m.crag(x-84, y-22, 76, 92)
	m.keep(x-84, y-110, 18, 62, false)
	m.crag(x+88, y-26, 68, 116)
	m.keep(x+88, y-138, 14, 72, true)
	m.house(countryHouse{x + 4, y - 40, 86, 42, 0.02, false}, 91)
	m.house(countryHouse{x - 92, y - 2, 52, 28, 0.1, true}, 93)
	m.house(countryHouse{x + 98, y - 2, 52, 28, -0.1, true}, 95)
	m.rampart(corners[1], corners[0], 26, 0.8)
	m.rampart(corners[4], corners[5], 26, 0.8)
	m.keep(corners[1][0], corners[1][1]+2, 15, 42, true)
	m.keep(corners[4][0], corners[4][1]+2, 15, 42, true)
	m.rampart(corners[0], corners[7], 28, 1)
	m.rampart(corners[6], corners[5], 28, 0.94)
	m.keep(corners[0][0], corners[0][1]+4, 16, 44, false)
	m.keep(corners[5][0], corners[5][1]+4, 16, 44, false)
	// The gatehouse, and its dark arch.
	m.plate(m.wall, 1.7, mapPoint{x - 32, y + 52}, mapPoint{x + 32, y + 52}, mapPoint{x + 32, y + 4}, mapPoint{x - 32, y + 4})
	m.fill([]mapPoint{{x - 13, y + 52}, {x - 13, y + 30}, {x - 8, y + 21}, {x, y + 17}, {x + 8, y + 21}, {x + 13, y + 30}, {x + 13, y + 52}}, shade(m.mapInks.line, 0.8))
	m.lamp(mapPoint{x - 21, y + 22}, 4, 7)
	m.lamp(mapPoint{x + 21, y + 22}, 4, 7)
	for i := range 5 {
		left := x - 34 + 14.5*float64(i)
		m.plate(shade(m.wall, 1.05), 1.1, mapPoint{left, y + 5}, mapPoint{left + 9, y + 5}, mapPoint{left + 9, y - 4}, mapPoint{left, y - 4})
	}
}

// countryPeak is where the castle stands.
var countryPeak = mapPoint{1300, 205}

// cliff is a face of rock under an edge, some deep high.
func (m *mapPen) cliff(edge []mapPoint, deep float64, seed int) {
	edge = m.curve(edge, false)
	low := make([]mapPoint, len(edge))
	for i, at := range edge {
		t := float64(i) / float64(len(edge)-1)
		// It runs out at both ends.
		low[i] = mapPoint{at[0] + 3*(rainNoise(i, 1370+seed)-0.5), at[1] + deep*(0.5+0.75*rainNoise(i/2, 1371+seed))*math.Sqrt(math.Sin(math.Pi*min(max(t, 0.02), 0.98)))}
	}
	back := slices.Clone(low)
	slices.Reverse(back)
	m.fill(append(slices.Clone(edge), back...), m.rock)
	for i := 0; i+3 < len(edge); i += 3 {
		// Every other face of it is turned from the light.
		if rainNoise(i, 1372+seed) < 0.55 {
			m.fill([]mapPoint{edge[i], edge[i+2], low[i+3], low[i+1]}, m.mapInks.line.Alpha(0.26))
		}
		m.quill([]mapPoint{edge[i], {(edge[i][0]+low[i][0])/2 + 3, (edge[i][1] + low[i][1]) / 2}, low[i+1]}, 1.4, m.mapInks.line.Alpha(0.85))
	}
	m.quill(edge, 1.5, m.mapInks.line)
	m.quill(low, 1.7, m.mapInks.line)
}

// fades fills a shape whose foot is lost in the plain.
func (m *mapPen) fades(points []mapPoint, ink draw.Color, strength float64) {
	m.p.FillDown(m.spots(points), draw.Stop{Color: ink.Alpha(strength), At: 0}, draw.Stop{Color: ink.Alpha(strength), At: 0.7}, draw.Stop{Color: ink.Alpha(0), At: 0.98})
}

// mountain rises over the country, with the way up to the castle on its near side.
func (m *mapPen) mountain() {
	body := m.curve([]mapPoint{{1000, 462}, {1046, 400}, {1084, 330}, {1118, 250}, {1160, 190}, {1230, 150}, {1370, 150}, {1440, 190}, {1484, 250}, {1524, 330}, {1572, 402}, {1630, 462}, {1520, 484}, {1380, 494}, {1240, 482}, {1110, 474}}, true)
	m.fades(body, shade(m.grass, 0.84), 1)
	m.fades(m.curve([]mapPoint{{1440, 190}, {1484, 250}, {1524, 330}, {1572, 402}, {1630, 462}, {1520, 484}, {1500, 400}, {1466, 300}}, true), m.mapInks.line, 0.2)
	// Strokes run down its slopes.
	for i := range 190 {
		n := func(k int) float64 { return rainNoise(i, 1380+k) }
		a := math.Pi * (0.02 + 0.96*n(1))
		far := 0.5 + 0.5*n(2)
		sin, cos := math.Sincos(a)
		x, y := 1300+cos*300*far, 215+sin*262*far
		long := 12 + 16*n(3)
		m.quill([]mapPoint{{x, y}, {x + cos*long, y + long*0.75}}, 1.3, m.mapInks.line.Alpha(0.34))
	}
	m.quill(body[:len(body)*11/16], 2, m.mapInks.line.Alpha(0.8))
	m.cliff([]mapPoint{{1108, 278}, {1128, 232}, {1158, 210}, {1190, 214}}, 74, 1)
	m.cliff([]mapPoint{{1410, 214}, {1446, 210}, {1474, 236}, {1494, 286}}, 78, 2)
	m.cliff([]mapPoint{{1160, 212}, {1210, 226}, {1272, 246}, {1330, 246}, {1390, 226}, {1440, 212}}, 62, 3)
	m.cliff([]mapPoint{{1150, 330}, {1196, 356}, {1300, 378}, {1420, 392}, {1462, 414}}, 44, 4)
	m.cliff([]mapPoint{{1340, 300}, {1390, 296}, {1440, 310}, {1480, 336}}, 50, 5)
	m.cliff([]mapPoint{{1040, 430}, {1070, 396}, {1104, 392}, {1140, 410}}, 36, 6)
	m.cliff([]mapPoint{{1500, 420}, {1540, 408}, {1586, 440}}, 34, 7)
	way := append([]mapPoint{{1070, 508}, {1116, 496}}, countryClimb...)
	m.ribbon(way, 27, 1.6, shade(m.road, 0.7))
	m.ribbon(way, 22, 1.6, m.road)
}

func (m *mapPen) church(x, y float64) {
	m.house(countryHouse{x + 34, y, 84, 42, 0, false}, 97)
	w, h := 15.0, 62.0
	m.plate(m.wall, 1.6, mapPoint{x - 24 - w, y + 16}, mapPoint{x - 24 + w, y + 16}, mapPoint{x - 24 + w, y + 16 - h}, mapPoint{x - 24 - w, y + 16 - h})
	m.fill([]mapPoint{{x - 24 + w*0.3, y + 16}, {x - 24 + w, y + 16}, {x - 24 + w, y + 16 - h}, {x - 24 + w*0.3, y + 16 - h}}, m.mapInks.line.Alpha(0.18))
	m.lamp(mapPoint{x - 25, y - 28}, 5, 9)
	m.plate(m.roof, 1.7, mapPoint{x - 24 - w - 4, y + 17 - h}, mapPoint{x - 24 + w + 4, y + 17 - h}, mapPoint{x - 24, y - 30 - h})
	m.fill([]mapPoint{{x - 24, y - 28 - h}, {x - 24 + w + 3, y + 16 - h}, {x - 20, y + 16 - h}}, m.mapInks.line.Alpha(0.2))
	m.line(1.6, mapPoint{x - 24, y - 30 - h}, mapPoint{x - 24, y - 44 - h})
	m.line(1.6, mapPoint{x - 28, y - 39 - h}, mapPoint{x - 20, y - 39 - h})
}

// paintCountry paints the whole country.
func (m *mapPen) paintCountry() {
	sheet := draw.Rect{W: countryW * m.scale, H: countryH * m.scale}
	m.p.Box(sheet, 0, m.grass)
	m.p.Shade(countryGround, sheet, map[string][]float64{"Dark": parts(shade(m.grass, 0.78)), "Light": parts(shade(m.grass, 1.16))})
	for i, field := range countryFields {
		m.farmland(field, i)
	}
	left, right := m.ribbon(countryBeck, 20, 3, m.water)
	m.quill(left, 1.8, m.mapInks.line)
	m.quill(right, 1.8, m.mapInks.line)
	for _, way := range [][]mapPoint{countryEast, countryUp, countryDown, countryLane} {
		m.ribbon(way, 23, 2.4, shade(m.road, 0.84))
	}
	m.ribbon(countryRoad, 37, 3, shade(m.road, 0.84))
	for _, way := range [][]mapPoint{countryEast, countryUp, countryDown, countryLane} {
		m.ribbon(way, 19, 2.4, m.road)
	}
	m.ribbon(countryRoad, 32, 3, m.road)
	for _, off := range []float64{-5, 5} {
		rut := make([]mapPoint, len(countryRoad))
		for i, at := range countryRoad {
			rut[i] = mapPoint{at[0], at[1] + off}
		}
		m.quill(m.curve(rut, false), 1.2, m.mapInks.line.Alpha(0.16))
	}
	m.mountain()
	// The way up runs into the road without a seam.
	m.ribbon([]mapPoint{{960, 501}, {1040, 512}, {1100, 503}, {1158, 486}}, 23, 1, m.road)
	m.ribbon([]mapPoint{{1070, 508}, {1130, 506}, {1200, 527}}, 15, 1, m.road)
	// The bridge.
	m.fill([]mapPoint{{342, 520}, {404, 508}, {406, 542}, {344, 556}}, m.wall)
	for _, off := range []float64{0, 34} {
		m.quill([]mapPoint{{338, 521 + off}, {372, 511 + off}, {408, 507 + off}}, 6, m.mapInks.line)
		m.quill([]mapPoint{{339, 520 + off}, {372, 510 + off}, {407, 506 + off}}, 3.4, m.rock)
	}
	// Where they sit in the evening there are ashes in a ring of stones, and barrels.
	x, y := countryGreen[0], countryGreen[1]
	m.fill(m.curve([]mapPoint{{x - 17, y + 1}, {x, y - 7}, {x + 17, y + 1}, {x, y + 9}}, true), shade(m.rock, 0.55))
	for i := range 9 {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / 9)
		m.paint(m.rock, 1.1, m.curve([]mapPoint{{x + 17*cos - 3.4, y + 1 + 8*sin}, {x + 17*cos, y - 2 + 8*sin}, {x + 17*cos + 3.4, y + 1 + 8*sin}, {x + 17*cos, y + 3 + 8*sin}}, true)...)
	}
	for _, at := range []mapPoint{{768, 706}, {781, 711}} {
		x, y := at[0], at[1]
		m.paint(m.horse, 1.4, m.curve([]mapPoint{{x - 5, y - 15}, {x + 5, y - 15}, {x + 7, y - 7}, {x + 5, y}, {x - 5, y}, {x - 7, y - 7}}, true)...)
		for _, off := range []float64{-11, -4} {
			m.quill([]mapPoint{{x - 6, y + off}, {x + 6, y + off}}, 1.6, m.steel)
		}
	}
	type thing struct {
		y    float64
		draw func()
	}
	var things []thing
	put := func(y float64, draw func()) { things = append(things, thing{y, draw}) }
	for _, yard := range countryYards {
		for i := 1; i < len(yard); i++ {
			put((yard[i-1][1]+yard[i][1])/2-6, func() { m.fenceLine(yard[i-1], yard[i]) })
		}
	}
	for i, house := range countryHouses {
		put(house.y+10, func() { m.house(house, i) })
	}
	put(290, func() { m.church(560, 300) })
	put(250, func() {
		m.x, m.y, m.zoom = countryPeak[0], countryPeak[1], 0.74
		m.castle(0, 0)
		m.x, m.y, m.zoom = 0, 0, 0
	})
	for i, at := range []mapPoint{{1086, 392}, {1108, 420}, {1072, 432}, {1130, 380}, {1136, 262}, {1118, 300}, {1484, 300}, {1510, 340}, {1494, 372}, {1536, 396}, {1552, 436}, {1512, 440}, {1300, 420}, {1262, 432}, {1330, 330}, {1226, 412}} {
		put(at[1], func() { m.tree(at[0], at[1], 11+4*rainNoise(i, 1361), 5000+i) })
	}
	// Trees stand where nothing else is.
	var taken [][3]float64
	for i, way := range [][]mapPoint{countryRoad, countryBeck, countryEast, countryUp, countryDown, countryLane} {
		for _, at := range m.curve(way, false) {
			taken = append(taken, [3]float64{at[0], at[1], []float64{36, 22, 26, 26, 26, 26}[i]})
		}
	}
	for _, house := range countryHouses {
		taken = append(taken, [3]float64{house.x, house.y - 8, 52})
	}
	for _, chat := range countryChats() {
		for _, way := range chat {
			x, y, _ := way.at(way.long())
			taken = append(taken, [3]float64{x, y, 24})
		}
	}
	taken = append(taken, [3]float64{countryGreen[0], countryGreen[1], 66}, [3]float64{countryFold[0], countryFold[1], 62}, [3]float64{590, 280, 82}, [3]float64{1300, 250, 215}, [3]float64{1150, 400, 125}, [3]float64{1300, 420, 95}, [3]float64{1470, 390, 125}, [3]float64{countryCamp[0], countryCamp[1], 90})
	for wood, at := range countryWoods {
		for i := range int(at[4]) {
			n := func(k int) float64 { return rainNoise(wood*100+i, 1360+k) }
			sin, cos := math.Sincos(2 * math.Pi * n(1))
			far := math.Sqrt(n(2))
			x, y, r := at[0]+cos*far*at[2], at[1]+sin*far*at[3], 13+9*n(3)
			if slices.ContainsFunc(taken, func(t [3]float64) bool { return math.Hypot(t[0]-x, (t[1]-y+r*0.5)*1.1) < t[2]+r*0.4 }) ||
				slices.ContainsFunc(countryFields, func(f countryField) bool { return f.holds(x, y) }) {
				continue
			}
			put(y, func() { m.tree(x, y, r, wood*100+i) })
		}
	}
	for i, at := range []mapPoint{{-46, 6}, {4, -26}, {50, 8}} {
		x, y := countryCamp[0]+at[0], countryCamp[1]+at[1]
		put(y, func() { m.tent(x, y, 1.15, []draw.Color{m.blue, m.red, m.blue}[i]) })
	}
	slices.SortStableFunc(things, func(a, b thing) int { return cmp.Compare(a.y, b.y) })
	for _, thing := range things {
		thing.draw()
	}
	dark := 0.0
	if m.night {
		dark = 1
	}
	m.p.Shade(countryAge, sheet, map[string][]float64{"Night": {dark}})
}

// holds reports whether the field has x and y in it.
func (field countryField) holds(x, y float64) bool {
	in := true
	for i := range 4 {
		a, b := field.at[i], field.at[(i+1)%4]
		in = in && (b[0]-a[0])*(y-a[1])-(b[1]-a[1])*(x-a[0]) > -600
	}
	return in
}

// countryCamp is where soldiers have their tents.
var countryCamp = mapPoint{1300, 905}

func (m *mapPen) tent(x, y, u float64, ink draw.Color) {
	m.fill([]mapPoint{{x - 15*u, y}, {x + 18*u, y}, {x + 34*u, y + 6*u}, {x, y + 7*u}}, m.mapInks.line.Alpha(0.22))
	m.plate(m.wall, 1.5, mapPoint{x - 18*u, y}, mapPoint{x + 18*u, y}, mapPoint{x + 13*u, y - 16*u}, mapPoint{x, y - 36*u}, mapPoint{x - 13*u, y - 16*u})
	for _, side := range []float64{-1, 1} {
		m.fill([]mapPoint{{x + side*18*u, y}, {x + side*9*u, y}, {x + side*6*u, y - 16*u}, {x, y - 35*u}, {x + side*13*u, y - 16*u}}, ink)
	}
	m.line(1.2, mapPoint{x - 13*u, y - 16*u}, mapPoint{x + 13*u, y - 16*u})
	m.fill([]mapPoint{{x - 4*u, y}, {x, y - 15*u}, {x + 4*u, y}}, m.mapInks.line)
}

// countryGround varies the grass, as a wash that dried unevenly.
const countryGround = `package main

var Dark vec4
var Light vec4
` + inkNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	p := pos / rectSize() * vec2(16, 10)
	v := noise(turn(p*0.6))*0.5 + noise(turn(p*1.7)+9)*0.3 + noise(turn(turn(p*4.1))+4)*0.2
	// Where a wash ended it left a rim.
	rim := smoothstep(0.02, 0, abs(v-0.55)) * 0.25
	a := smoothstep(0.5, 0.25, v) * 0.75 + rim
	b := smoothstep(0.52, 0.78, v) * 0.8
	return vec4(Dark.rgb, 1)*min(a, 1)*(1-b) + vec4(Light.rgb, 1)*b
}
`

// countryAge lays the paper's grain and its worn edges over all.
const countryAge = `package main

var Night float
` + inkNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	p := q * vec2(16, 10)
	cloud := noise(turn(p*0.5))*0.6 + noise(turn(p*1.4)+7)*0.4
	fiber := noise(turn(p*vec2(30, 6))) * noise(turn(p*vec2(9, 40)))
	speck := noise(p*60) * 0.6 + noise(turn(p*28))*0.4
	edge := max(abs(q.x-0.5), abs(q.y-0.5)) * 2
	worn := smoothstep(0.7, 1.1, edge+0.2*(cloud-0.5))
	dark := 0.1*(cloud-0.4) + 0.2*(fiber-0.25) + 0.22*(speck-0.5) + 0.28*worn
	if dark < 0 {
		return vec4(1, 0.96, 0.84, 1) * min(-dark*mix(0.9, 0.2, Night), 1)
	}
	return vec4(mix(vec3(0.33, 0.24, 0.12), vec3(0.01, 0.015, 0.03), Night), 1) * min(dark, 1)
}
`

// parts are what a shader takes of a color.
func parts(c draw.Color) []float64 {
	return []float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
}

const inkNoise = `
func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), f.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), f.x), f.y)
}

// turn leans p over, so that the squares noise is made of line up with nothing.
func turn(p vec2) vec2 {
	return vec2(p.x*0.8-p.y*0.6, p.x*0.6+p.y*0.8)
}
`

// rainNoise is a fixed number in [0,1) for each pair, so the rain needs no
// state between pictures.
func rainNoise(a, b int) float64 {
	v := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9
	v ^= v >> 31
	v *= 0x94d049bb133111eb
	v ^= v >> 29
	return float64(v>>11) / (1 << 53)
}

// easeIn goes from 0 to 1 as x does, slowly at both ends.
func easeIn(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}
