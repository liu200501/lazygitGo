package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/lanterns"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lanternRise is what the lanterns of a moment go by, besides the time: the way that the
// user chose, and which turn of the effect it is, at how many seconds.
type lanternRise struct {
	way     string
	turn    int64
	seconds float64
}

// lanternPace has the lanterns under way go on as they are when the user changes a
// setting: how many there are to be, or which way they rise.
type lanternPace struct {
	turn int64
	// seconds is the moment last drawn, and now how far the effect has run by then, in
	// seconds at the usual speed.
	seconds, now float64
	// kept are the lanterns, by number. The first of them were there at opened, and added
	// is when the last that came later sets out.
	kept          []lanternKept
	opened, added float64
}

// lanternKept is what is kept of a lantern.
type lanternKept struct {
	// start is when it first sets out.
	start float64
	// lean is the way it took as it set out on a turn.
	turn int
	lean float64
	// leaving is set once there are to be fewer, and last is the turn it still ends.
	leaving bool
	last    int
}

// lanternsKept is that of the effect that runs. Only what draws the effect uses it.
var lanternsKept lanternPace

var lanternEffect = nativeEffect(lanterns.Rate, nil, func(now scriptMoment, c *draw.Canvas) {
	lanternsKept.draw(now.rise, c)
})

// draw draws the lanterns of a moment.
func (pace *lanternPace) draw(rise lanternRise, c *draw.Canvas) {
	pace.follows(rise, c)
	lanterns.Effect(c)
}

// follows has the effect ask pace about its lanterns from now on.
func (pace *lanternPace) follows(rise lanternRise, c *draw.Canvas) {
	lanterns.Way = rise.way
	keep := &lanterns.Keep
	if c.Resting {
		keep.Count, keep.SetsOut, keep.Gone, keep.Lean = nil, nil, nil, nil
		return
	}
	if pace.turn != rise.turn || rise.seconds < pace.seconds {
		*pace = lanternPace{turn: rise.turn, kept: pace.kept[:0]}
	}
	pace.seconds, pace.now = rise.seconds, c.Time
	keep.Count = func(want int) int { return max(want, len(pace.kept)) }
	keep.SetsOut, keep.Gone, keep.Lean = pace.setsOut, pace.gone, pace.lean
}

// lean is the way lantern i took as it set out on a turn, which is asked for once.
func (pace *lanternPace) lean(i, turn int, take func() float64) float64 {
	took := &pace.kept[i]
	if took.turn != turn {
		took.turn, took.lean = turn, take()
	}
	return took.lean
}

// setsOut is when lantern i first sets out. Those that come as there are to be more set
// out one after the other too.
func (pace *lanternPace) setsOut(i int) float64 {
	if len(pace.kept) == 0 {
		pace.opened, pace.added = pace.now, 0
	}
	for len(pace.kept) <= i {
		start := lanterns.SetsOut(len(pace.kept))
		if pace.now > pace.opened {
			pace.added = max(start, pace.next(len(pace.kept)))
			start = pace.added
		}
		pace.kept = append(pace.kept, lanternKept{start: start, turn: -1})
	}
	return pace.kept[i].start
}

// next is when lantern i sets out that is there only now.
func (pace *lanternPace) next(i int) float64 {
	pace.added = max(pace.added, pace.now) + 0.3 + 0.9*rainNoise(i, 9)
	return pace.added
}

// gone reports whether lantern i, on a turn, is not to be seen, as there are to be only
// want. It rises to the end of its way, and one that comes again sets out anew.
func (pace *lanternPace) gone(i, want, turn int) bool {
	is := &pace.kept[i]
	if i >= want {
		if !is.leaving {
			is.leaving, is.last = true, turn
		}
		return turn > is.last
	}
	if is.leaving {
		is.leaving = false
		if turn > is.last {
			is.start, is.turn = pace.next(i), -1
			return true
		}
	}
	return false
}

func paintLanterns(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	moment := scriptNow(p, p.Theme(), now.sheet, now.run(), now.choice.amount)
	moment.resting, moment.seed = now.seconds == 0, now.choice.seed
	moment.rise = lanternRise{way: lanternWay(now.choice.way), turn: backdropClock.turn, seconds: now.seconds}
	lanternEffect().show(p, now.sheet, r, moment, strength)
}
