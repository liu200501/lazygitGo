package app

import "math"

// What is flat and light does not come down evenly. The air holds it up while it lies
// flat, and it slips down along the way it leans until that raises its front, stops it
// and has it lean the other way. So one angle tells how fast it falls, where it goes and
// which side of it is seen. All of it is worked out from the time alone.

// flightKind is a way to come down.
type flightKind int

const (
	// flightRocks slides from side to side.
	flightRocks flightKind = iota
	// flightTumbles turns over and over.
	flightTumbles
	// flightSpins whirls round nearly on the spot.
	flightSpins
)

// flight is how one petal or leaf comes down.
type flight struct {
	kind flightKind
	// rate is how fast it rocks, hold how much the air holds it up in between: at 1 it
	// stops for a moment, and above that it rises a little.
	rate, phase, hold float64
	// side is 1 or -1, which way it turns, and other where it is in changing its ways.
	side, other float64
}

// flightOf is that of a thing of which chance tells what is its own. A leaf is heavier
// than a petal: it rocks more slowly and rarely tumbles.
func flightOf(chance func(k int) float64, leaf bool) flight {
	f := flight{rate: 1.7 + 0.9*chance(0), phase: 2 * math.Pi * chance(1), hold: 0.75 + 0.4*chance(2), side: math.Copysign(1, chance(3)-0.5), other: 2 * math.Pi * chance(4)}
	rocks, tumbles := 0.52, 0.28
	if leaf {
		f.rate, f.hold = 1.15+0.6*chance(0), 0.75+0.35*chance(2)
		rocks, tumbles = 0.68, 0.14
	}
	switch kind := chance(5); {
	case kind < rocks:
	case kind < rocks+tumbles:
		f.kind = flightTumbles
	default:
		f.kind = flightSpins
	}
	return f
}

// flightPose is how something is at a moment.
type flightPose struct {
	// aside is how far it slid, from -1 to 1, and sink how many seconds of its fall it
	// is ahead of an even one.
	aside, sink float64
	// lean is how it is turned as seen from the side, and turn as seen from below.
	lean, turn float64
	// edge and flat are how much of its face shows from the side and from below: 1 is
	// all of it, 0 only its edge, and below 0 it is its back that shows.
	edge, flat float64
}

// at is how it is once it was under way for a time.
func (f flight) at(time float64) flightPose {
	p := f.rate*time + f.phase
	if f.kind == flightSpins {
		q := 1.7 * p * f.side
		return flightPose{aside: 0.3 * math.Cos(q), sink: -0.12 / f.rate * math.Sin(p), lean: 0.5 * math.Sin(q), turn: q, edge: 0.5 + 0.38*math.Cos(q), flat: 0.86 + 0.1*math.Sin(p)}
	}
	// It leans to the right while it is on the left, which is what takes it back.
	lean := math.Cos(p)
	rocks := flightPose{aside: -lean, sink: -f.hold / (2 * f.rate) * math.Sin(2*p), lean: 0.72 * lean, edge: math.Sin(0.42 + 0.85*lean*f.side), flat: math.Cos(1.05 * lean)}
	// As it turns over it falls while its edge is down.
	q := 1.5 * p * f.side
	tumbles := flightPose{aside: -0.6 * lean, sink: -0.3 * f.hold / f.rate * math.Sin(2*q) * f.side, lean: 0.4 * lean, edge: math.Sin(q), flat: math.Cos(q)}
	// Now and then it goes over into the other way.
	much := smoothRise(0.5, 0.95, math.Sin(0.33*time+f.other))
	if f.kind == flightTumbles {
		much = 1 - much
	}
	mix := func(a, b float64) float64 { return a + (b-a)*much }
	return flightPose{aside: mix(rocks.aside, tumbles.aside), sink: mix(rocks.sink, tumbles.sink), lean: mix(rocks.lean, tumbles.lean),
		edge: mix(rocks.edge, tumbles.edge), flat: mix(rocks.flat, tumbles.flat)}
}

// smoothRise goes from 0 at from to 1 at to.
func smoothRise(from, to, x float64) float64 {
	x = min(max((x-from)/(to-from), 0), 1)
	return x * x * (3 - 2*x)
}

// gustReaches is how many seconds later than at the window's left a gust is at x, for
// it to sweep across with the wind.
func gustReaches(x, slant float64) float64 { return 0.0013 * x * min(max(2*slant, -1), 1) }

// gustLifts is how much of its way a gust that blows has lifted what it carries. The
// wind the user chose does not matter, for nothing to leap as they change it.
func gustLifts(blow float64) float64 {
	blow = max(blow, 0)
	return 0.6 * blow * blow
}

// slides is how far something that comes down at so many DIPs a second across slides on
// over the floor, rest seconds after it landed.
func slides(across, rest float64) float64 {
	return min(max(across, -60), 60) / 5 * (1 - math.Exp(-5*max(rest, 0)))
}

// atLeast is face, though no less of it shows than least. Its side stays the same.
func atLeast(face, least float64) float64 {
	return math.Copysign(max(math.Abs(face), least), face)
}

// landing is how fast it goes aside as it comes down after time, where it slides wide
// DIPs to each side.
func (f flight) landing(time, wide float64) float64 {
	return (f.at(time).aside - f.at(time-0.05).aside) / 0.05 * wide
}

// flightBelow is how what comes down toward the eye flies: along is by how much of its
// way of lasts seconds it is ahead of an even fall, and dx and dy where it slid, from -1
// to 1. Its broad side goes first. gait is that of its pace.
func (f flight) flightBelow(swing, on, lasts, speed, gait float64) (pose flightPose, along, dx, dy float64) {
	pose = f.at(swing)
	heading := f.phase + 0.12*swing*f.side
	along = 0.5 * pose.sink * gait / (lasts * speed) * min(on/0.1, 1) * min((1-on)/0.1, 1)
	sin, cos := math.Sincos(heading)
	pose.turn += heading + math.Pi/2
	return pose, along, pose.aside * cos, pose.aside * sin
}

// gustBelow is how far ahead of an even wind a gust has what is at x of the window, where
// one looks up.
func (now sceneMoment) gustBelow(x, slant float64) float64 {
	return 0.5 * blows(now.seconds*math.Sqrt(now.choice.speed)+now.sway-gustReaches(x, slant))
}
