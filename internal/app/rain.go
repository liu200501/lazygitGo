package app

import (
	"fmt"
	"math"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Rain is the other background effect: thin slanting streaks falling to the foot of the
// window, where they break into droplets that hop up and fall apart, over
// ripples on the wet floor. Like the sky it rests when the desktop asks for less motion.

const (
	// rainSpacing is the width, in DIPs, that holds one drop at amount 1.
	rainSpacing = 24.0
	// rainFall is how fast a drop falls at speed 1, in DIPs a second.
	rainFall = 760.0
	// rainSplash is how long the droplets of a landed drop last, in seconds.
	rainSplash = 0.45
	// rainGravity pulls the droplets back down, in DIPs a second squared.
	rainGravity = 800.0
	// rippleReach is how far a ripple spreads at size 1, in DIPs, and
	// rippleFlat how tall it looks for its width.
	rippleReach = 13.0
	rippleFlat  = 0.2
)

const minRainSpeed, maxRainSpeed = 0.5, 2.0

// From heavyRain up it pours: the drops grow longer, thicker and faster more than they
// grow many, and a curtain of rain falls behind them (rain_pour.go).
const minRainAmount, heavyRain, maxRainAmount = 0.25, 5.0, 10.0

// minRainBounce and maxRainBounce bound how high the droplets of a landed drop
// are thrown.
const minRainBounce, maxRainBounce = 0.25, 6.0

// defaultRainAmount and defaultRainBounce are those until the user chooses;
// speed starts at 1.
const defaultRainAmount, defaultRainBounce = 2.0, 2.0

// evenRainBounce is the bounce at which a splash has a force of 1 and lasts
// rainSplash. It is apart from the default, which may change without changing
// what each bounce looks like.
const evenRainBounce = 3.0

// maxRainAngle is how far from straight down the rain can fall, in degrees to
// either side, and defaultRainAngle a light wind to the right.
const maxRainAngle, defaultRainAngle = 45.0, 7.0

// normalizeRainAngle is the angle in whole degrees, to the right when positive;
// nil, until the user chooses, is the default, as 0 is straight down.
func normalizeRainAngle(v *float64) float64 {
	if v == nil || math.IsNaN(*v) {
		return defaultRainAngle
	}
	return math.Round(min(max(*v, -maxRainAngle), maxRainAngle))
}

// rainAngleText writes an angle with an arrow the way the rain falls.
func rainAngleText(angle float64) string {
	arrow := "↓"
	if angle < 0 {
		arrow = "↙"
	} else if angle > 0 {
		arrow = "↘"
	}
	return fmt.Sprintf("%s %.0f°", arrow, math.Abs(angle))
}

// rainAngleChoice is the user's angle, nil until the settings are loaded.
var rainAngleChoice atomic.Pointer[float64]

// rainSlant is how far the wind carries a drop to the right for each DIP it
// falls, negative to the left.
func rainSlant() float32 {
	return float32(math.Tan(normalizeRainAngle(rainAngleChoice.Load()) * math.Pi / 180))
}

// normalizeRainBounce is normalizeRain for the bounce.
func normalizeRainBounce(v float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		v = defaultRainBounce
	}
	return normalizeRain(v, minRainBounce, maxRainBounce)
}

// normalizeRainAmount is normalizeRain for the amount.
func normalizeRainAmount(v float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		v = defaultRainAmount
	}
	return normalizeRain(v, minRainAmount, maxRainAmount)
}

// normalizeRain keeps a speed, an amount or a bounce within its range; unset is 1.
func normalizeRain(v, lo, hi float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		return 1
	}
	return min(max(v, lo), hi)
}

var rainSpeedBits, rainAmountBits, rainBounceBits atomic.Uint64

// rainChoice is the user's speed, amount and bounce, the defaults until the
// settings are loaded.
func rainChoice() (speed, amount, bounce float64) {
	choice := func(bits *atomic.Uint64, unset float64) float64 {
		if v := bits.Load(); v != 0 {
			return math.Float64frombits(v)
		}
		return unset
	}
	return choice(&rainSpeedBits, 1), choice(&rainAmountBits, defaultRainAmount), choice(&rainBounceBits, defaultRainBounce)
}

// rainCount is how many drops fall down a sheet w wide. It grows faster than
// the amount, until it pours.
func rainCount(w float32, amount float64) int {
	fall := min(amount, heavyRain)
	return int(float64(w) / rainSpacing * fall * math.Sqrt(fall) * (1 + 0.5*rainPour(amount)))
}

// splashBounce is how hard the drops bounce: the user's choice, and harder as
// the rain grows heavy, as a downpour's drops strike.
func splashBounce(bounce, amount float64) float64 {
	return min(bounce*(1+0.08*max(min(amount, heavyRain)-defaultRainAmount, 0)), maxRainBounce)
}

// splashTime is how long a splash lasts, ripple and all: a little longer when
// thrown harder, but never so long that it reads as balls bouncing.
func splashTime(bounce float64) float64 {
	return rainSplash * math.Pow(bounce/evenRainBounce, 0.25)
}

// rainNoise is a fixed number in [0,1) for each pair, so the rain needs no
// state between pictures.
func rainNoise(a, b int) float64 {
	v := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9
	v ^= v >> 31
	v *= 0x94d049bb133111eb
	v ^= v >> 29
	return float64(v>>11) / (1 << 53)
}

// rainDrop is one drop of an area at a moment: falling, landed and splashing,
// or waiting for its next turn.
type rainDrop struct {
	// x and y are the head of a falling drop, from the window's corner, and
	// where a landed one struck.
	x, y, length float32
	// splash is how long ago the drop landed, in seconds, negative before.
	splash float64
	// turn counts the drop's falls, which each take a new place.
	turn int
	// began is when it set out on this fall.
	began float64
	// early is set for a fall that set out before the drop was there.
	early bool
}

// rainSetsIn is how long it takes to rain in full, in seconds.
const rainSetsIn = 4.0

// rainDepths are the layers rain falls in, from far to near: many short, thin and slow
// drops, those in focus, and a few long, blurred streaks close by. lift is how far
// up the floor, which goes away from the eye, they land, and splash how large that is.
var rainDepths = [3]struct{ length, speed, width, alpha, lift, splash [2]float64 }{
	{length: [2]float64{8, 14}, speed: [2]float64{0.5, 0.66}, width: [2]float64{0.55, 0.65}, alpha: [2]float64{0.35, 0.55}, lift: [2]float64{16, 9}, splash: [2]float64{0.35, 0.5}},
	{length: [2]float64{22, 34}, speed: [2]float64{0.9, 1.15}, width: [2]float64{0.85, 1.1}, alpha: [2]float64{0.85, 1.1}, lift: [2]float64{6, 1}, splash: [2]float64{0.7, 1}},
	{length: [2]float64{60, 90}, speed: [2]float64{1.6, 1.95}, width: [2]float64{3, 4.5}, alpha: [2]float64{0.6, 0.45}},
}

// rainDepth is how near drop i is.
func rainDepth(i int) sceneDepth { return depthOf(i, 0.56, 0.38) }

// rainDropAt is drop i of an area w by h, t seconds into the rain.
func (pace *effectPace) rainDropAt(i int, w, h float32, t, speed, splash float64) rainDrop {
	near := rainDepth(i)
	length := near.of(rainDepths[near.layer].length)
	fall := (float64(h) + length) / (rainFall * near.of(rainDepths[near.layer].speed) * speed)
	at, turn, _, early := pace.phase(i, t, speed, fall, splash+0.6*rainNoise(i, 3))
	drop := rainDrop{x: float32(rainNoise(i, 5+turn)) * w, length: float32(length), splash: at - fall, turn: turn, began: t - at, early: early}
	drop.y = h
	if at < fall {
		drop.y = float32(at / fall * (float64(h) + length))
	}
	return drop
}

// rainMoment is all that the look of the rain depends on.
type rainMoment struct {
	sheet                                 ui.Rect
	seconds, speed, amount, bounce, slant float64
	look                                  rippleLook
	floor                                 backdropFloor
	pace                                  *effectPace
}

// rainMarks are the marks of the moment last drawn, which every panel shows a
// part of.
var rainMarks struct {
	of    rainMoment
	marks []backdropMark
}

// drawRain paints the part of the window's rain that falls in r. It is one
// sheet: drops pass the panels by and land at its foot, on the window's edge or
// the step above it.
func drawRain(p *ui.Painter, dark bool, r ui.Rect, strength float32) {
	seconds := backdropSeconds(p)
	ink := s.Hex("#a9bfe0").Alpha(0.55 * strength)
	if !dark {
		ink = s.Hex("#3f5f92").Alpha(0.6 * strength)
	}
	now := rainMoment{sheet: backdropSheetOr(r), seconds: seconds, look: currentRippleLook(), slant: float64(rainSlant())}
	now.speed, now.amount, now.bounce = rainChoice()
	now.speed *= backdropPace.haste(seconds, now.amount)
	now.floor = floorNow(now.sheet, seconds)
	if seconds > 0 {
		backdropPace.follow(backdropClock.turn, seconds, now.speed, 0)
		now.pace = &backdropPace
	}
	if rainMarks.of != now {
		rainMarks.of, rainMarks.marks = now, now.layOut(rainMarks.marks[:0])
	}
	if rainLightning.Load() {
		drawLightning(p, dark, r, seconds, strength)
	}
	now.drawCurtain(p, r, ink)
	drawMarks(p, r, rainMarks.marks, ink)
}

// layOut adds the marks of the moment to marks.
func (now rainMoment) layOut(marks []backdropMark) []backdropMark {
	sheet, slant := now.sheet, float32(now.slant)
	bounce := splashBounce(now.bounce, now.amount)
	splash, force := splashTime(bounce), splashForce(bounce)
	// Slanting rain comes from a wider sky, so it needs more drops to fall as
	// thick.
	count := rainCount(sheet.W+sheet.H*abs32(slant), now.amount)
	ripples := rippleShare(count)
	// Those far off come on top of what the amount tells, as they show so little.
	count += count / 2
	pour := rainPour(now.amount)
	for i := range now.pace.count(count) {
		floor, step := now.floor.under(i, sheet)
		depth := rainDepth(i)
		look := rainDepths[depth.layer]
		floor -= float32(depth.of(look.lift))
		drop := now.pace.rainDropAt(i, sheet.W, floor-sheet.Y, now.seconds, now.speed, splash)
		// It sets in with a few drops and then more.
		if now.seconds > 0 && drop.began < rainSetsIn*rainNoise(i, 9) {
			continue
		}
		// More of them come from above the window, and those that are too many land first.
		if now.pace.left(i, count, drop.turn) || now.seconds > 0 && drop.early {
			continue
		}
		// The wind carries every drop sideways as it falls, so they start as
		// far upwind as that takes to cover the whole foot.
		// The head stops at the floor while the tail catches up.
		y := min(sheet.Y+drop.y, floor)
		x := float32(now.pace.carried(i, drop.turn, now.slant, func(slant float64) float64 {
			drift := float64(floor-sheet.Y) * slant
			return float64(sheet.X) + float64(drop.x)*(float64(sheet.W)+math.Abs(drift))/float64(sheet.W) - max(drift, 0) + float64(y-sheet.Y)*slant
		}))
		if drop.splash < 0 {
			// Of a downpour some drops are close by.
			pour := now.pace.poured(i, drop.turn, pour)
			near := float32(pour * rainNoise(i, 10))
			near *= near
			kind := markLine
			if depth.layer == 2 {
				near, kind = 0, markBlur
			}
			top := sheet.Y + drop.y - drop.length*(1+float32(pour)*0.6+1.4*near)
			// One thin, even streak, as a falling drop looks to the eye. A
			// bright head with a fading tail reads as a shooting star.
			marks = append(marks, backdropMark{kind: kind, ax: x - (y-top)*slant, ay: top, bx: x, by: y,
				width: float32(depth.of(look.width)) + 1.1*near, alpha: float32(depth.of(look.alpha)) * (1 - 0.25*near)})
			continue
		}
		// Past the ends of the step there is nothing to strike, and one close by falls
		// past the floor.
		if depth.layer == 2 || drop.splash >= splash || step && (x < now.floor.left || x > now.floor.right) {
			continue
		}
		at := splashAt{x: x, y: floor + 0.5, age: drop.splash, gone: drop.splash / splash,
			force: force, wind: 60 * now.slant, size: depth.of(look.splash), seed: i + drop.turn*7}
		if !step {
			// Nothing shows below the window's edge, so the ripple lies just
			// within it.
			at.y = floor - 1 - float32(rippleWidth(force, now.look)*rippleFlat*now.look.height)
		}
		marks = at.layOut(marks, now.look, ripples)
	}
	return marks
}

// rippleLook is how ripples are drawn: size, height (how open the ring looks),
// brightness and depth (how low on the floor's edge it lies) multiply the
// defaults, and rings is how many set out, one after another.
type rippleLook struct {
	size, height, brightness, depth float64
	rings                           int
}

const minRipple, maxRipple = 0.25, 3.0

// maxRippleDepth keeps the rings touching the floor's edge.
const maxRippleDepth = 2.5

const defaultRippleRings, maxRippleRings = 2, 4

// normalizeRipple keeps a multiplier of the look within its range; unset is 1.
func normalizeRipple(v float64) float64 { return normalizeRain(v, minRipple, maxRipple) }

func normalizeRippleDepth(v float64) float64 { return normalizeRain(v, minRipple, maxRippleDepth) }

func normalizeRippleRings(n int) int {
	if n <= 0 {
		return defaultRippleRings
	}
	return min(n, maxRippleRings)
}

func rippleLookFor(settings appSettings) rippleLook {
	return rippleLook{
		size:       normalizeRipple(settings.RippleSize),
		height:     normalizeRipple(settings.RippleHeight),
		brightness: normalizeRipple(settings.RippleBrightness),
		depth:      normalizeRippleDepth(settings.RippleDepth),
		rings:      normalizeRippleRings(settings.RippleRings),
	}
}

var rippleChoice atomic.Pointer[rippleLook]

func currentRippleLook() rippleLook {
	if look := rippleChoice.Load(); look != nil {
		return *look
	}
	return rippleLookFor(appSettings{})
}

// rippleShare is the part of the drops that leave a ripple: all of them in
// ordinary rain, fewer in heavy rain, where the rings would run together.
func rippleShare(count int) float64 { return min(1, 150/float64(max(count, 1))) }

// splashForce is how hard a drop is thrown back up, 1 at evenRainBounce.
// Height goes with the square of the throw, so it follows the bounce.
func splashForce(bounce float64) float64 { return math.Sqrt(bounce / evenRainBounce) }

// rippleWidth is how far a ripple spreads to each side in the end.
func rippleWidth(force float64, look rippleLook) float64 {
	return rippleReach * look.size * math.Sqrt(force)
}

// splashAt is one landed drop at a moment.
type splashAt struct {
	// x and y are where it struck.
	x, y float32
	// age is the time since, in seconds, and gone the same as a share of the
	// splash's life.
	age, gone float64
	force     float64
	// wind carries the droplets on the way the rain was going, in DIPs a second.
	wind float64
	// size is the drop's own, 1 for the largest.
	size float64
	seed int
}

// layOut adds what a drop breaks into: droplets thrown up and to the sides,
// which fall back and fade, a finer spray low over the floor, and a ripple.
func (at splashAt) layOut(marks []backdropMark, look rippleLook, ripples float64) []backdropMark {
	if rainNoise(at.seed, 32) < ripples {
		marks = at.ripples(marks, look)
	}
	// The water jumps where the drop strikes, for a moment.
	if flash := 1 - at.age/0.07; flash > 0 {
		half := float32((1 + 25*at.age) * at.size)
		marks = append(marks, backdropMark{ax: at.x - half, ay: at.y, bx: at.x + half, by: at.y, width: 0.7, alpha: float32(flash * at.size)})
	}
	for k := range 4 {
		vx := (rainNoise(at.seed, k)-0.5)*120*at.force + at.wind
		vy := (110 + 80*rainNoise(at.seed, k+8)) * at.force
		marks = at.droplet(marks, vx, vy, 1+0.7*rainNoise(at.seed, k+16), (1-at.gone*at.gone)*1.2)
	}
	for k := range 3 {
		vx := (rainNoise(at.seed, k+40)-0.5)*150 + at.wind
		vy := 45 + 45*rainNoise(at.seed, k+44)
		marks = at.droplet(marks, vx, vy, 0.7, 0.8)
	}
	return marks
}

// droplet adds a droplet thrown at vx and vy, drawn out along the way it moves
// while it is fast, until it is back on the floor.
func (at splashAt) droplet(marks []backdropMark, vx, vy, size, alpha float64) []backdropMark {
	rise := vy*at.age - rainGravity*at.age*at.age/2
	if rise < 0 {
		return marks
	}
	size *= math.Sqrt(at.size)
	// Where it was a moment ago: the shutter's share of its flight.
	const trail = 0.006
	x, y := at.x+float32(vx*at.age*at.size), at.y-float32(rise*at.size)
	dx, dy := float32(vx*trail*at.size), float32((vy-rainGravity*at.age)*trail*at.size)
	return append(marks, backdropMark{ax: x - dx, ay: y + dy, bx: x, by: y, width: float32(size), alpha: float32(alpha * at.size)})
}

// ripples adds the rings that set out from a drop one after another, each
// smaller and fainter than the one before.
func (at splashAt) ripples(marks []backdropMark, look rippleLook) []backdropMark {
	for n := range look.rings {
		later := float64(n) / float64(look.rings)
		start := 0.5 * later
		spread := (at.gone - start) / (1 - start)
		if spread <= 0 {
			continue
		}
		// Quick at first and slowing, and losing its height as it widens.
		grown := 1 - (1-spread)*(1-spread)
		rx := (1.5 + rippleWidth(at.force, look)*(1-0.5*later)*grown) * at.size
		ry := rx * rippleFlat * look.height
		alpha := (1 - spread) * math.Sqrt(1-spread) * (1.9 - 0.9*later) * look.brightness * at.size
		// The ring lies round where the drop struck, unless the user moved it.
		marks = append(marks, backdropMark{kind: markRipple, ax: at.x, ay: at.y + float32(ry*0.6*(look.depth-1)), bx: float32(rx), by: float32(ry),
			width: float32(2 * math.Pi * rainNoise(at.seed, 48+n)), alpha: float32(alpha)})
	}
	return marks
}
