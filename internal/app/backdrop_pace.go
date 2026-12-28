package app

import "math"

// A background effect is worked out from the time alone. Were its speed just a
// factor of that time, another speed would change what has passed too, and the
// picture would leap to where it had been had it always run so. backdropPace
// keeps what to add for it to go on from where it is.

// effectPace is that of the effect that runs.
type effectPace struct {
	turn    int64
	seconds float64
	speed   float64
	// ahead is added to seconds*speed, and sway to seconds*sqrt(speed), at which
	// things swing and twinkle.
	ahead, sway float64
	// ways are of the things that set out again and again, by number.
	ways []thingWay
	// risers are the lanterns, by number. The first of them were there at opened,
	// and added is when the last that came later sets out.
	risers        []lanternPace
	opened, added float64
	// eased is what ease has come to, once easing is set.
	eased  float64
	easing bool
	// past is how what a shader draws has fallen.
	past fallPast
	// shed is that of the petals that come off the cherry tree.
	shed *effectPace
}

// lanternPace is what is kept of a lantern.
type lanternPace struct {
	// start is when it first sets out.
	start float64
	// lean is the way it took as it set out on a turn.
	turn int
	lean float64
	// leaving is set once there are to be fewer, and last is the turn it still ends.
	leaving bool
	last    int
}

// backdropPace is of the backdropClock's turn.
var backdropPace effectPace

// follow takes the effect's speed at a moment. lead is how long it runs at first
// at the usual speed whatever the user chose.
func (pace *effectPace) follow(turn int64, seconds, speed, lead float64) {
	if seconds == 0 {
		// It stands still in this window.
		return
	}
	pace.begin(turn, seconds)
	if pace.speed == 0 {
		pace.speed = speed
	}
	if pace.speed != speed {
		pace.ahead += (seconds - lead) * (pace.speed - speed)
		pace.sway += seconds * (math.Sqrt(pace.speed) - math.Sqrt(speed))
		pace.speed = speed
	}
	pace.seconds = seconds
}

// begin starts anew for another turn of the effect.
func (pace *effectPace) begin(turn int64, seconds float64) {
	if pace.turn != turn || seconds < pace.seconds {
		*pace = effectPace{turn: turn, ways: pace.ways[:0], risers: pace.risers[:0]}
	}
}

// ease is want, which it comes to little by little when the user changes it: all the way
// from 0 to 1 takes so many seconds. It is asked for before follow.
func (pace *effectPace) ease(turn int64, seconds, want, takes float64) float64 {
	if seconds == 0 {
		return want
	}
	pace.begin(turn, seconds)
	if !pace.easing {
		pace.easing, pace.eased = true, want
	}
	step := (seconds - pace.seconds) / takes
	pace.eased += min(max(want-pace.eased, -step), step)
	return pace.eased
}

// thingWay is a thing that is long seconds under way and then rests, for as long
// again to be under way.
type thingWay struct {
	speed, long, rest float64
	// ahead is added to the time, and sway to its swing.
	ahead, sway float64
	// begun is the turn it was first there in, of which only the rest was to see.
	begun int
	// leaving is set once there are to be fewer, last is the turn it still ends,
	// and gone is set after it.
	leaving, gone bool
	last          int
	// slant is the wind it was last in, on the turn blew, and aside how far winds before
	// that have put it from where this one would have.
	blew         int
	slant, aside float64
	// heavy is how hard it poured when it set out, on the turn fell.
	fell  int
	heavy float64
}

// carried is where thing i is across the window, which x tells for a wind that has always
// been the same. Another wind takes it on from where it is.
func (pace *effectPace) carried(i, turn int, slant float64, x func(slant float64) float64) float64 {
	if pace == nil || i >= len(pace.ways) {
		return x(slant)
	}
	way := &pace.ways[i]
	if way.blew != turn {
		way.blew, way.slant, way.aside = turn, slant, 0
	} else if way.slant != slant {
		way.aside += x(way.slant) - x(slant)
		way.slant = slant
	}
	return x(slant) + way.aside
}

// poured is how hard it poured when thing i set out on its turn, pour if that is now.
func (pace *effectPace) poured(i, turn int, pour float64) float64 {
	if pace == nil || i >= len(pace.ways) {
		return pour
	}
	way := &pace.ways[i]
	if way.fell != turn {
		way.fell, way.heavy = turn, pour
	}
	return way.heavy
}

// phase is where thing i is at a moment: at seconds into its turn, of which long
// are under way. swing is the time by which it swings. early reports that this
// turn set out before the thing was there. Where the pace is nil, everything has
// always run as it does.
func (pace *effectPace) phase(i int, seconds, speed, long, rest float64) (at float64, turn int, swing float64, early bool) {
	return pace.phaseFrom(i, rainNoise(i, 4), seconds, speed, long, rest)
}

// phaseFrom is phase for a thing that is so much of a turn, from 0 to 1, ahead of others.
func (pace *effectPace) phaseFrom(i int, lead, seconds, speed, long, rest float64) (at float64, turn int, swing float64, early bool) {
	since := func(long, rest, ahead float64) (float64, int) {
		cycle := long + rest
		at := seconds + cycle*lead + ahead
		turn := math.Floor(at / cycle)
		return at - turn*cycle, int(turn)
	}
	if pace == nil || seconds == 0 {
		at, turn = since(long, rest, 0)
		return at, turn, min(at, long) * math.Sqrt(speed), turn == 0 && seconds > 0
	}
	for len(pace.ways) <= i {
		pace.ways = append(pace.ways, thingWay{})
	}
	way := &pace.ways[i]
	if way.speed == 0 {
		*way = thingWay{speed: speed, long: long, rest: rest}
		_, way.begun = since(long, rest, 0)
	} else if way.speed != speed || way.long != long || way.rest != rest {
		// It goes on from the same part of its way, or of its rest.
		was, turn := since(way.long, way.rest, way.ahead)
		is := was / way.long * long
		if was > way.long {
			is = long + min(was-way.long, rest)
		}
		cycle := long + rest
		way.ahead = float64(turn)*cycle + is - seconds - cycle*lead
		way.sway += min(was, way.long)*math.Sqrt(way.speed) - min(is, long)*math.Sqrt(speed)
		way.speed, way.long, way.rest = speed, long, rest
	}
	at, turn = since(long, rest, way.ahead)
	return at, turn, min(at, long)*math.Sqrt(speed) + way.sway, turn <= way.begun
}

// lean is the way thing i took as it set out on a turn, which is asked for once.
func (pace *effectPace) lean(i, turn int, take func() float64) float64 {
	if pace == nil {
		return take()
	}
	took := &pace.risers[i]
	if took.turn != turn {
		took.turn, took.lean = turn, take()
	}
	return took.lean
}

// lanterns is how many to go through where there are to be want: more while some
// of those before still rise.
func (pace *effectPace) lanterns(want int) int {
	if pace == nil {
		return want
	}
	return max(want, len(pace.risers))
}

// setsOut is when lantern i first sets out, at a moment now. Those that come as
// there are to be more set out one after the other too.
func (pace *effectPace) setsOut(i int, now float64) float64 {
	if pace == nil {
		return lanternSetsOut(i)
	}
	if len(pace.risers) == 0 {
		pace.opened, pace.added = now, 0
	}
	for len(pace.risers) <= i {
		start := lanternSetsOut(len(pace.risers))
		if now > pace.opened {
			pace.added = max(start, pace.next(len(pace.risers), now))
			start = pace.added
		}
		pace.risers = append(pace.risers, lanternPace{start: start, turn: -1})
	}
	return pace.risers[i].start
}

// next is when lantern i sets out that is there only now.
func (pace *effectPace) next(i int, now float64) float64 {
	pace.added = max(pace.added, now) + 0.3 + 0.9*rainNoise(i, 9)
	return pace.added
}

// lanternGone reports whether lantern i, on a turn, is not to be seen, as there
// are to be only want. It rises to the end of its way, and one that comes again
// sets out anew.
func (pace *effectPace) lanternGone(i, want, turn int) bool {
	if pace == nil {
		return false
	}
	is := &pace.risers[i]
	if i >= want {
		if !is.leaving {
			is.leaving, is.last = true, turn
		}
		return turn > is.last
	}
	if is.leaving {
		is.leaving = false
		if turn > is.last {
			is.start, is.turn = pace.next(i, pace.now()), -1
			return true
		}
	}
	return false
}

// now is how far the effect has run, in seconds at the usual speed.
func (pace *effectPace) now() float64 { return pace.seconds*pace.speed + pace.ahead }

// count is how many things to go through where there are to be want: more while
// some of those before still end their turn.
func (pace *effectPace) count(want int) int {
	if pace == nil {
		return want
	}
	return max(want, len(pace.ways))
}

// left reports whether thing i is not to be seen, as there are to be only want.
// It ends the turn it is in, and one that comes again sets out anew.
func (pace *effectPace) left(i, want, turn int) bool {
	if pace == nil || i >= len(pace.ways) {
		return i >= want
	}
	way := &pace.ways[i]
	if i < want {
		came := way.gone
		if came {
			way.begun = turn
		}
		way.leaving, way.gone = false, false
		return came
	}
	if !way.leaving {
		way.leaving, way.last = true, turn
	}
	way.gone = way.gone || turn > way.last
	return way.gone
}
