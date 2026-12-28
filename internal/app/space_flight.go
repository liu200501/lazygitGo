package app

import (
	"math"
	"sync/atomic"
)

// The stars may also come toward the user, who flies on among them. Each keeps its own
// line past the window: far off it is faint and all but stands still, and it grows and
// quickens as it nears. Only those that pass close by draw a short streak, as they
// would to the eye.

// starFlies is the user's choice to fly on and not to have the stars drift.
var starFlies atomic.Bool

const (
	// flightLasts is how long a star is on its way at a speed of 1, in seconds.
	flightLasts = 36.0
	// flightNear is how near a star comes, as a share of how far off it set out.
	flightNear = 0.04
	// flightArea is the window area, in DIPs, for each star that is under way. Two of
	// three pass outside of what the window shows.
	flightArea, flightMost = 800.0, 5000
	// flightWide is how much more than the window the stars far off fill, as the way
	// ahead sways.
	flightWide = 1.16
	// flightStreak is for how long, in seconds, light lingers behind a star that is
	// nearer than flightClose.
	flightClose  = 0.24
	flightStreak = 0.04
)

// flightStars are the stars of the moment last laid out, as large as each is seen.
var flightStars []spaceStar

// flightTo is the point of the window the flight goes to. It sways a little, as the way
// ahead is never quite straight.
func (now spaceMoment) flightTo(drift float64) (x, y float64) {
	return float64(now.sheet.X) + float64(now.sheet.W)*(0.5+0.055*math.Sin(drift*0.031)+0.02*math.Sin(drift*0.073+1)),
		float64(now.sheet.Y) + float64(now.sheet.H)*(0.47+0.05*math.Sin(drift*0.023+2))
}

// fly adds the stars that show in the window at the moment to seen, and their streaks to
// marks.
func (now spaceMoment) fly(seen []spaceSeen, marks []backdropMark) ([]spaceSeen, []backdropMark) {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	count := min(int(w*h/flightArea), flightMost)
	if cap(flightStars) < count+dustMost {
		flightStars = make([]spaceStar, 0, count+dustMost)
	}
	// What is seen points into it, so that it must not grow from here on.
	flightStars = flightStars[:0]
	drift := now.seconds*now.pace + now.ahead
	cx, cy := now.flightTo(drift)
	left, top := float64(now.sheet.X)-spaceMargin, float64(now.sheet.Y)-spaceMargin
	right, foot := left+w+2*spaceMargin, top+h+2*spaceMargin
	// One that came straight on would swell before the user and vanish.
	clear := flightNear * 1.25 * math.Hypot(w, h) / 2
	for i := range count {
		turns := drift/flightLasts + rainNoise(i, 5001)
		turn := int(math.Floor(turns))
		on := turns - math.Floor(turns)
		z := 1 - (1-flightNear)*on
		of := func(k int) float64 { return rainNoise(i+turn*7919, 5010+k) }
		sx, sy := (of(0)-0.5)*w*flightWide, (of(1)-0.5)*h*flightWide
		if off := math.Hypot(sx, sy); off < clear {
			off = max(off, 0.01)
			sx, sy = sx/off*clear, sy/off*clear
		}
		x, y := cx+sx/z, cy+sy/z
		// The streak goes back to where it was a moment ago.
		back := min(z+(1-flightNear)*flightStreak*now.pace/flightLasts, 1)
		tx, ty := cx+sx/back, cy+sy/back
		if max(x, tx) < left || min(x, tx) > right || max(y, ty) < top || min(y, ty) > foot {
			continue
		}
		// Most are faint and a few bright, as in the sky that drifts.
		might := of(2)
		might *= might * math.Sqrt(might)
		alpha := min((0.22+0.78*might)*(0.50+0.34/z), 1) * easeIn(on/0.16)
		if now.seconds > 0 && now.seconds < starsOut {
			alpha *= easeIn((now.seconds/starsOut*1.4 - rainNoise(i, 9)*(1.1-might)) / 0.4)
		}
		if far := now.seconds * math.Sqrt(now.pace); z > 0.4 {
			// Only far off do they twinkle.
			alpha *= 1 - 0.35*(z-0.4)/0.6*(0.5+0.5*math.Sin(far*(0.5+1.3*of(3))+7*of(4)))
		}
		if alpha <= 0.01 {
			continue
		}
		star := spaceStar{size: float32(min((0.50+0.75*might)*(0.80+0.24/z), 2.7))}
		if star.size > 1.25 {
			star.halo = 3.2 * star.size
		}
		switch roll := of(5); {
		case roll < 0.34:
			star.tint = 1
		case roll < 0.46:
			star.tint = 2
		case roll < 0.50:
			star.tint = 3
		}
		flightStars = append(flightStars, star)
		seen = append(seen, spaceSeen{&flightStars[len(flightStars)-1], float32(x), float32(y), float32(alpha)})
		if z < flightClose && math.Hypot(x-tx, y-ty) > 4 {
			marks = append(marks, backdropMark{kind: markTrail, ax: float32(tx), ay: float32(ty), bx: float32(x), by: float32(y),
				width: 1.7 * star.size, alpha: float32(0.7 * easeIn((flightClose-z)/0.08) * alpha)})
		}
	}
	return now.dust(seen, marks)
}
