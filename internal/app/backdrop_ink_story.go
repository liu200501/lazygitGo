package app

import (
	"math"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// On the water of the ink landscape a night goes by in each inkRound seconds.
// The boats come out and light their lamps, and fish. A ferry with a passenger
// draws up beside one of them: a fish goes over for a jar of wine, and they drink
// to each other. Later one has a fish on the line that drags the boat along, and
// lands it, or loses it and is laughed at. Those who have enough go home. Now and
// then a fish leaps, or an egret steals one out of a basket.

// inkBoatsLeast, inkBoatsMost and inkBoatsUsual are how many boats there are. From
// two on, one of them is the ferry.
const inkBoatsLeast, inkBoatsMost, inkBoatsUsual = 0, 5, 3

// The kinds of inkFigure.
const (
	inkBird = iota
	inkFerry
	inkAngler
	// inkLeaper is a fish in the air, inkGoods what goes from boat to boat, and
	// inkRing a ring on the water.
	inkLeaper
	inkGoods
	inkRing
	inkEgret
)

// What a figure's act says of an angler beyond how far he is into landing a fish,
// from 0 to 1.
const (
	inkSculls = -1.0
	// inkRests has the rod laid down, and inkFights and up to 1 more a big fish
	// pulling at it, which from inkLands to 1 more comes up.
	inkRests  = 2.0
	inkFights = 3.0
	inkLands  = 10.0
	// inkBig and inkJar are added to load for a big fish and a jar on board.
	inkBig, inkJar = 10, 20
)

// inkFigure is a bird, a boat or a thing about x and y in the window's DIPs. turn
// is how far a bird's wings are up, from -1 to 1, or the way it faces, which
// passes through 0 as a boat turns about.
type inkFigure struct {
	kind                    int
	x, y, size, turn, alpha float32
	// beat is where the oars are in their stroke, act how far it is into what it
	// does, and lamp how bright its lamp burns.
	beat, act, lamp float32
	// mood is what the arms do: up to 1 they reach over, up to 2 they raise a
	// cup, and below 0 they are thrown up. An egret stoops with it.
	mood float32
	// load is how many fish lie in the basket, or jars on the ferry.
	load int
	// row is where on the water it is, of the window's height, and 0 for what is
	// before all the hills.
	row float32
}

// inkFigureShader draws the birds, the boats and who is in them with a few strokes
// each, and the boats once more in the water.
var inkFigureShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4
var Lamp vec4
var Sheet vec2
var Feet vec3
` + inkNoise + `
func stroke(p, a, b vec2, from, to float) float {
	along := b - a
	t := clamp(dot(p-a, along)/dot(along, along), 0, 1)
	return length(p-a-along*t) - mix(from, to, t)
}

func box(p, at, half vec2) float {
	d := abs(p-at) - half
	return max(d.x, d.y)
}

func jar(p, at vec2) float {
	return min(length(p-at)-0.075, box(p, at-vec2(0, 0.085), vec2(0.04, 0.025)))
}

// fish hangs by its mouth from the middle of p.
func fish(p vec2, wag float) float {
	f := vec2(p.x*cos(wag)-p.y*sin(wag), p.x*sin(wag)+p.y*cos(wag)) - vec2(0, 0.1)
	return min((length(f*vec2(2.1, 1))-0.1)*0.6, max(abs(f.x)-(f.y-0.06)*0.7, max(0.06-f.y, f.y-0.17)))
}

// person is someone in a robe and a wide straw hat, from the feet to the
// shoulders.
func person(p, feet, neck vec2, wide float) float {
	d := stroke(p, feet, neck, wide, wide*0.62)
	head := neck + vec2(0.01, -0.075)
	d = min(d, length(p-head)-0.045)
	hat := p - head - vec2(0, -0.085)
	return min(d, max(abs(hat.x)*0.5-hat.y, hat.y-0.085)*0.9)
}

// boat is how far p is from the boat and all on it, and from its finest lines.
func boat(p vec2, kind, face, beat, act, load, mood float) vec2 {
	pale := 9.0
	// It faces the way it goes, and is seen end on as it turns about.
	q := vec2(p.x/(sign(face)*max(abs(face), 0.22)), p.y)
	x2 := q.x * q.x
	// The hull is flat below and runs out thin at both ends, the bow higher.
	sheer := -0.17*x2 - 0.05*x2*q.x
	d := max(max(q.y-0.15+0.3*x2*x2, sheer-q.y), abs(q.x)-1)
	swing := sin(beat)
	reach := clamp(mood, 0, 1)
	drink := clamp(mood-1, 0, 1)
	if kind < 1.5 {
		// The awning, of mats over hoops, open at both ends.
		roof := length((q-vec2(0.08, 0.02))*vec2(0.72, 1)) - 0.31
		d = min(d, max(max(roof, q.y-0.02), abs(q.x-0.08)-0.36))
		neck := vec2(-0.66+0.06*swing*(1-act), -0.5)
		d = min(d, person(q, vec2(-0.7, -0.1), neck, 0.075))
		// The ferryman leans on the pole, or holds it upright.
		top := mix(vec2(-0.42+0.1*swing, -0.92), vec2(-0.82, -0.98), act)
		foot := mix(vec2(-0.98+0.12*swing, 0.28), vec2(-0.86, 0.22), act)
		d = min(d, stroke(q, top, foot, 0.013, 0.013))
		d = min(d, stroke(q, neck+vec2(0, 0.07), mix(top, foot, 0.42), 0.028, 0.02))
		// The jars stand before him, and the passenger sits at the bow.
		if load > 0.5 {
			d = min(d, jar(q, vec2(-0.42, -0.08)))
		}
		if load > 1.5 {
			d = min(d, jar(q, vec2(-0.26, -0.06)))
		}
		sits := vec2(0.64+0.03*reach, -0.33)
		d = min(d, person(q, vec2(0.62, -0.08), sits, 0.09))
		hand := mix(mix(vec2(0.78, -0.2), vec2(0.94, -0.32), reach), vec2(0.8, -0.5), drink)
		d = min(d, stroke(q, sits+vec2(0, 0.06), hand, 0.032, 0.022))
		if drink > 0.1 {
			d = min(d, box(q, hand+vec2(0.01, -0.035), vec2(0.035, 0.025)))
		}
		return vec2(d, pale)
	}
	sits := vec2(0.32, -0.26)
	d = min(d, person(q, vec2(0.3, -0.02), sits, 0.095))
	// What lies on board: a jar, a big fish over the side, and the basket with
	// the tails of what he caught.
	if load > 19.5 {
		load -= 20
		d = min(d, jar(q, vec2(0.04, -0.07)))
	}
	if load > 9.5 {
		load -= 10
		b := q - vec2(-0.72, -0.17)
		b = vec2(b.x*0.97-b.y*0.24, b.x*0.24+b.y*0.97)
		d = min(d, (length(b*vec2(1, 2.7))-0.25)*0.4)
		d = min(d, max(abs(b.y)-(-0.16-b.x)*0.7, max(b.x+0.16, -0.38-b.x)))
	}
	d = min(d, box(q, vec2(-0.3, -0.09), vec2(0.13-0.2*(q.y+0.09), 0.09)))
	for i := 0; i < 3; i++ {
		if float(i) < load-0.5 {
			at := vec2(-0.39+0.09*float(i), -0.17)
			tail := at + vec2(0.02*float(i-1), -0.09)
			d = min(d, stroke(q, at, tail, 0.03, 0.012))
			d = min(d, min(stroke(q, tail, tail+vec2(-0.045, -0.05), 0.012, 0.012), stroke(q, tail, tail+vec2(0.045, -0.05), 0.012, 0.012)))
		}
	}
	hand := vec2(0.52, -0.2)
	if act < -0.5 {
		// On the way he sculls, with the rod laid up.
		d = min(d, stroke(q, vec2(-0.55, -0.22+0.04*swing), vec2(-1.12, 0.24+0.05*cos(beat)), 0.012, 0.028))
		d = min(d, stroke(q, hand, vec2(-0.75, -0.62), 0.011, 0.007))
	} else if act > 1.5 && act < 2.5 {
		// The rod lies along the boat, and his hand is free.
		d = min(d, stroke(q, vec2(0.8, -0.2), vec2(-1.05, -0.46), 0.012, 0.007))
		hand = mix(mix(hand, vec2(0.66, -0.34), reach), vec2(0.47, -0.45), drink)
		if drink > 0.1 {
			d = min(d, box(q, hand+vec2(0.01, -0.035), vec2(0.035, 0.025)))
		}
	} else if act > 2.5 && act < 5 {
		// It pulls the rod down before the boat, and the line cuts the water.
		pull := act - 3
		bend := vec2(0.98, -0.5+0.1*pull)
		tip := vec2(1.3, -0.42+0.26*pull)
		d = min(d, min(stroke(q, hand, bend, 0.015, 0.011), stroke(q, bend, tip, 0.011, 0.007)))
		end := vec2(1.62+0.08*sin(beat*2.3), 0.2)
		pale = min(pale, stroke(q, tip, end, 0.009, 0.009))
		splash := q - end
		for i := 0; i < 3; i++ {
			way := float(i-1) * 0.7
			at := fract(beat*0.7 + float(i)*0.37)
			d = min(d, length(splash-vec2(way*at*0.22, -0.34*at*(1-at)*(1.2+pull)))-0.022*(1-at))
		}
	} else {
		big := step(9, act)
		act -= 10 * big
		tug := smoothstep(0, 0.06, act) * (1 - smoothstep(0.55, 0.7, act))
		tip := vec2(1.32-0.06*tug, -0.72+(0.2+0.12*big)*tug+0.03*tug*sin(beat*9))
		bend := vec2(0.98, -0.6+0.03*tug)
		d = min(d, min(stroke(q, hand, bend, 0.013, 0.01), stroke(q, bend, tip, 0.01, 0.006)))
		// The line's end: in the water, up with the fish, over the basket, and
		// out again.
		end := vec2(1.3, 0.2)
		end = mix(end, vec2(1.24, -0.22), smoothstep(0.25, 0.55, act))
		end = mix(end, vec2(-0.28-0.3*big, -0.3-0.2*big), smoothstep(0.55, 0.8, act))
		end = mix(end, vec2(1.3, 0.2), smoothstep(0.84, 1, act))
		pale = min(pale, stroke(q, tip, end, 0.008, 0.008))
		if act > 0.25 && act < 0.82 {
			much := 1 + 1.3*big
			d = min(d, fish((q-end)/much, 0.35*sin(beat*(11-4*big)))*much)
		} else {
			// The float bobs in its rings.
			ring := length((q-vec2(1.3, 0.21))*vec2(1, 3.4))
			wide := fract(beat*0.16) * 0.34
			pale = min(pale, max(abs(ring-wide)-0.03, wide-0.3))
			d = min(d, length(q-vec2(1.3, 0.17+0.015*swing+0.05*tug))-0.026)
		}
	}
	d = min(d, stroke(q, sits+vec2(0.01, 0.05), hand, 0.03, 0.022))
	if mood < -0.05 {
		// He throws an arm up, and shakes it.
		up := mix(vec2(0.14, -0.16), vec2(0.1+0.05*sin(beat*5), -0.56), -mood)
		d = min(d, stroke(q, sits+vec2(-0.02, 0.05), up, 0.03, 0.02))
	}
	return vec2(d, pale)
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := instanceData(0)
	size := instanceData(3)
	p := (pos - vec2(instanceData(1), instanceData(2))) / size
	// A hill whose foot is nearer than the boat hides it, and what of the boat and
	// its image would lie on the water below that foot too.
	behind := instanceData(11)
	open := 1.0
	if behind < 1.5 {
		at := (vec2(instanceData(12), instanceData(13)) + p*size) / Sheet
		for k := 0; k < 3; k++ {
			if (float(k)+4)/6 > behind {
				hills := image0Sample(vec2(at.x, min(at.y, Feet[k]-0.004)) * image0Size())
				open = min(open, 1-hills.b*step(behind, hills.g))
			}
		}
		if open < 0.01 {
			return vec4(0, 0, 0, 0)
		}
	}
	face := instanceData(4)
	beat := instanceData(6)
	act := instanceData(7)
	load := instanceData(8)
	mood := instanceData(10)
	sharp := size * pixelScale()
	d := 9.0
	a := 0.0
	if kind < 0.5 {
		// Two wings, each bent once, that beat with the lift.
		q := vec2(abs(p.x), p.y)
		elbow := vec2(0.48, -0.3*face-0.06)
		d = min(stroke(q, vec2(0, 0), elbow, 0.1, 0.085), stroke(q, elbow, vec2(1, 0.12-0.42*face), 0.085, 0.02))
	} else if kind < 2.5 {
		if p.y < 0.38 {
			// Nothing of the boat itself reaches lower.
			it := boat(p, kind, face, beat, act, load, mood)
			d = it.x
			a = 0.42 * clamp(0.5-it.y*sharp, 0, 1)
		}
		deep := p.y - 0.14
		if deep > 0 && abs(p.x) < 1.25 {
			// The water shows it upside down, drawn out and broken by the waves,
			// the more so the farther down.
			sway := (0.02 + 0.2*deep) * (0.6*sin(p.y*29-beat*0.9) + 0.4*sin(p.y*17+beat*0.55))
			seen := boat(vec2(p.x+sway, 0.14-deep*1.2), kind, face, beat, act, load, mood)
			broken := smoothstep(0.24, 0.62, noise(vec2(p.x*1.7+beat*0.05, p.y*13-beat*0.3)))
			blur := sharp / (1 + 0.12*sharp*deep)
			a = max(a, 0.5*exp(-deep/0.34)*mix(1, broken, smoothstep(0, 0.12, deep))*clamp(0.5-seen.x*blur, 0, 1))
			// Where the hull parts the water there is a little light.
			line := (deep - 0.02) / 0.018
			a = max(a, 0.36*exp(-line*line)*smoothstep(1, 0.5, abs(p.x)/max(abs(face), 0.22)))
		}
	} else if kind < 3.5 {
		// A fish bent in its leap, the head first up and then down.
		lean := (act - 0.5) * 2.4 * sign(face)
		q := vec2(p.x*cos(lean)+p.y*sin(lean), p.y*cos(lean)-p.x*sin(lean))
		q.x *= sign(face)
		q.y -= 0.35 * q.x * q.x
		d = (length(q*vec2(1, 2.6)) - 0.72) * 0.45
		d = min(d, max(abs(q.y)-(-0.5-q.x)*0.7, max(q.x+0.5, -1-q.x)))
	} else if kind < 4.5 {
		if act < 0.5 {
			d = fish((p+vec2(0, 0.3))/2.4, 0.4*sin(beat*3)) * 2.4
		} else {
			d = jar(p/3.2, vec2(0, 0)) * 3.2
		}
	} else if kind < 5.5 {
		ring := length(p * vec2(1, 3.4))
		wide := 0.95 * sqrt(act)
		a = 0.5 * (1 - act) * clamp(0.5-(abs(ring-wide)-0.05)*sharp*0.5, 0, 1)
		a = max(a, 0.3*(1-act)*clamp(0.5-(abs(ring-wide*0.55)-0.04)*sharp*0.5, 0, 1))
	} else {
		// The egret: on long legs, or with them trailing and its wings beating.
		q := vec2(p.x*sign(face), p.y)
		flies := 1 - act
		body := mix(vec2(0, -0.5), vec2(0, 0), flies)
		d = stroke(q, body+mix(vec2(-0.22, 0.1), vec2(-0.26, 0.02), flies), body+mix(vec2(0.1, -0.08), vec2(0.18, -0.02), flies), 0.05, 0.1)
		neck := body + mix(vec2(0.24, -0.3), vec2(0.34, -0.1), flies)
		head := mix(body+mix(vec2(0.16, -0.5), vec2(0.42, -0.1), flies), vec2(0.62, -0.32), mood*act)
		neck = mix(neck, vec2(0.34, -0.62), mood*act)
		d = min(d, min(stroke(q, body+vec2(0.1, -0.06), neck, 0.05, 0.035), stroke(q, neck, head, 0.035, 0.045)))
		beak := head + mix(vec2(0.24, 0.05), vec2(0.18, 0.2), mood*act)
		d = min(d, stroke(q, head, beak, 0.03, 0.008))
		if act > 0.5 {
			d = min(d, min(stroke(q, vec2(-0.04, -0.4), vec2(-0.02, 0), 0.014, 0.014), stroke(q, vec2(0.04, -0.42), vec2(0.1, 0), 0.014, 0.014)))
		} else {
			lift := sin(beat * 2.6)
			d = min(d, stroke(q, body+vec2(-0.2, 0.02), vec2(-0.72, 0.1), 0.014, 0.012))
			mid := vec2(-0.08, -0.34*lift)
			d = min(d, min(stroke(q, body, mid, 0.09, 0.085), stroke(q, mid, vec2(-0.34, -0.8*lift+0.06), 0.085, 0.02)))
			mid = vec2(0.1, -0.3*lift)
			d = min(d, min(stroke(q, body+vec2(0.06, 0), mid, 0.08, 0.07), stroke(q, mid, vec2(-0.02, -0.72*lift+0.04), 0.07, 0.015)))
		}
		if load > 0.5 {
			d = min(d, fish((q-beak)/1.5, 0.3*sin(beat*3))*1.5)
		}
	}
	a = max(a, clamp(0.5-d*sharp, 0, 1))
	c := vec4(Ink.rgb, 1) * a * min(Ink.a*instanceData(5), 1)
	burns := Lamp.a * instanceData(9) * instanceData(5)
	if kind > 0.5 && kind < 2.5 && burns > 0 {
		// The lamp hangs at the bow, or before the awning, and lies on the water.
		hangs := vec2(0.74, -0.34)
		if kind < 1.5 {
			hangs = vec2(0.44, -0.42)
		}
		at := p - hangs*vec2(face, 1)
		light := 0.3*exp(-dot(at, at)*9) + 0.95*exp(-dot(at, at)*420)
		low := p - vec2(hangs.x*face+0.05*sin(p.y*23-beat*0.8), 0.42)
		light += 0.24 * exp(-dot(low*vec2(5, 3.6), low*vec2(5, 3.6))) * smoothstep(0.14, 0.2, p.y) * (0.6 + 0.4*sin(p.y*41-beat*1.3))
		light = clamp(light*burns, 0, 1)
		c = vec4(Lamp.rgb, 1)*light + c*(1-light)
	}
	return c * open
}
`)
})

// The hours of the night, in seconds from its beginning.
const (
	inkRound = 240.0
	// The ferry comes, draws up beside the first angler and goes on.
	inkFerryComes, inkFerryStops, inkFerryGoes, inkFerryGone = 30.0, 96.0, 126.0, 180.0
	inkFishOver, inkJarOver, inkDrinks, inkDrunk             = 101.0, 106.0, 112.0, 121.0
	// The big fish bites, and the fight is over.
	inkBigBites, inkBigEnds = 138.0, 158.0
	// The egret comes, takes its fish and is off.
	inkEgretComes, inkEgretLands, inkEgretTakes, inkEgretGoes, inkEgretGone = 63.0, 71.0, 75.0, 77.0, 89.0
	// inkLanding is how long it takes to land a fish, inkAbout to turn about and
	// inkHome to go home from the middle of the water.
	inkLanding, inkAbout, inkHome = 6.0, 4.0, 36.0
)

// inkPlan is one angler's night. side is 1 for one who comes from the left.
type inkPlan struct {
	side, x, y float64
	// from and to are when he comes and is there, and leaves when he turns home.
	from, to, leaves float64
	// home is how long the way home takes, longer the farther off he is.
	home  float64
	bites []float64
	// meets is set for the one the ferry stops by, and hero for the one with the
	// big fish, whom the egret robs too.
	meets, hero bool
}

// inkTale is what chance has in store for one night.
type inkTale struct {
	round int
	side  float64
	won   bool
	egret bool
	leaps bool
}

func (night inkTale) noise(k int) float64 { return rainNoise(night.round, 320+k) }

func inkNightOf(round int) inkTale {
	night := inkTale{round: round, side: 1}
	if night.noise(0) < 0.5 {
		night.side = -1
	}
	night.won = night.noise(1) < 0.5
	chance := night.noise(2)
	night.leaps, night.egret = chance < 0.4, chance > 0.55
	return night
}

// plans are the nights of the anglers among so many boats. They keep to places and rows of their
// own, so that none is in another's way.
func (night inkTale) plans(count int) []inkPlan {
	if count == 0 {
		return nil
	}
	plans := night.anglers(max(count-1, 1))
	if count == 1 {
		// He is alone, and nobody comes to trade.
		plans[0].meets = false
	}
	for i := range plans {
		// All are gone before the night is over.
		plans[i].home = min(inkHome/inkNearness(plans[i].y), inkRound-6-inkAbout-plans[i].leaves)
	}
	return plans
}

func (night inkTale) anglers(count int) []inkPlan {
	side, noise := night.side, night.noise
	place := func(x float64) float64 {
		if side < 0 {
			return 1 - x
		}
		return x
	}
	leaves := 196.0
	if night.won {
		leaves = 172
	}
	first := inkPlan{side: -side, x: place(0.52 + 0.05*noise(3)), y: 0.78 + 0.008*noise(14), from: 2, to: 38, leaves: 168, meets: true,
		bites: []float64{42 + 6*noise(4), 60 + 8*noise(5), 129.5 + 2*noise(6)}}
	second := inkPlan{side: side, x: place(0.16 + 0.05*noise(7)), y: 0.89 + 0.015*noise(15), from: 8, to: 40, leaves: leaves, hero: true,
		bites: []float64{48 + 3*noise(8), 92 + 10*noise(9)}}
	if !night.won {
		second.bites = append(second.bites, 176+4*noise(10))
	}
	if count == 1 {
		first.hero, first.leaves = true, leaves
		first.bites = append(first.bites[:2], second.bites[2:]...)
		return []inkPlan{first}
	}
	plans := []inkPlan{first, second}
	for k, at := range [...]struct{ side, x, y float64 }{{-side, 0.6, 0.73}, {-side, 0.74, 0.92}} {
		if len(plans) >= count {
			break
		}
		of := func(n int) float64 { return noise(20 + 10*k + n) }
		from := 12 + 6*float64(k)
		plan := inkPlan{side: at.side, x: place(at.x + 0.04*(of(0)-0.5)), y: at.y + 0.008*of(7), from: from}
		plan.to = from + min(28/inkNearness(plan.y), 46)
		want := 2 + int(2*of(1))
		for n := range want {
			plan.bites = append(plan.bites, plan.to+6+25*float64(n)+10*of(2+n))
		}
		plan.leaves = plan.bites[want-1] + inkLanding + 4 + 5*of(6)
		plans = append(plans, plan)
	}
	return plans
}

// inkBehind is how near a hill must be, as inkHillShader has it in green, to stand
// before what meets the water at the row. More than 1 is none.
func inkBehind(row float32) float32 {
	last := len(inkRanges)/4 - 1
	for l := range last + 1 {
		if row > 0 && row < inkRanges[4*l+3] {
			return (float32(l) - 0.5) / float32(last)
		}
	}
	return 2
}

// inkFeet are where the three ranges that rise from the water have their feet.
func inkFeet() [3]float32 {
	return [3]float32{inkRanges[4*4+3], inkRanges[4*5+3], inkRanges[4*6+3]}
}

// inkCome is how far something is on its way that it ends slowly, and inkLeave
// one that it begins slowly.
func inkCome(t, from, to float64) float64 {
	return 1 - math.Pow(1-min(max((t-from)/(to-from), 0), 1), 1.5)
}

func inkLeave(t, from, to float64) float64 { return math.Pow(min(max((t-from)/(to-from), 0), 1), 1.5) }

// inkWhile rises to 1 at from and falls back at to.
func inkWhile(t, from, to float64) float64 {
	return easeIn((t-from)/0.8) * easeIn((to-t)/0.8)
}

// inkLit is how bright a lamp burns that was lit at from. It flares up first.
func inkLit(t, from float64) float32 {
	if t <= from {
		return 0
	}
	return float32(easeIn((t-from)/1.5) * (1 + 0.5*math.Exp(-(t-from)/0.9)))
}

// inkScene is the moment of the night the boats are laid out for.
type inkScene struct {
	night      inkTale
	t, w, h    float64
	x, y, unit float64
}

// inkNearness is the size of a boat at y of the window's height, 1 in the middle of
// the water. Those by the far shore are small.
func inkNearness(y float64) float64 { return 0.44 + 3.4*(y-0.72) }

func (at inkScene) figure(kind int, x, y, size float64) inkFigure {
	return inkFigure{kind: kind, x: float32(at.x + x), y: float32(at.y + y), size: float32(size), turn: 1, alpha: 0.85, beat: float32(at.t * 1.9)}
}

// scale is the size of a boat at y of the window's height: the nearer the larger.
func (at inkScene) scale(y float64) float64 { return at.unit * inkNearness(y) }

// float lays a boat on the water, which lifts it.
func (at inkScene) float(kind int, x, y float64) inkFigure {
	size := at.scale(y)
	boat := at.figure(kind, x, y*at.h+0.03*size*math.Sin(at.t*0.9+y*90), size)
	boat.row, boat.alpha = float32(y), float32(min(0.5+0.4*inkNearness(y), 0.9))
	return boat
}

// angler is the boat of the plan at the moment.
func (at inkScene) angler(plan inkPlan) inkFigure {
	t, size := at.t, at.scale(plan.y)
	edge := at.w/2 - plan.side*(at.w/2+2*size)
	spot := plan.x * at.w
	x, turn, act, mood := edge+(spot-edge)*inkCome(t, plan.from, plan.to), plan.side, inkSculls, 0.0
	load := 0
	if t > plan.to {
		act = 0
	}
	for _, bite := range plan.bites {
		gone := (t - bite) / inkLanding
		if gone > 0.8 {
			load++
		}
		if gone > 0 && gone < 1 {
			act = gone
		}
	}
	if plan.meets {
		if t > inkFerryStops-2 && t < inkFerryGoes-1 {
			act = inkRests
		}
		mood = max(inkWhile(t, inkFishOver-2, inkFishOver+0.8), inkWhile(t, inkJarOver+0.6, inkJarOver+3.4), 2*inkWhile(t, inkDrinks, inkDrunk))
		if t > inkFishOver {
			load--
		}
		if t > inkJarOver+2.5 {
			load += inkJar
		}
	}
	if plan.hero {
		if at.night.egret {
			if t > inkEgretTakes {
				load--
			}
			mood -= inkWhile(t, inkEgretTakes+0.6, inkEgretGoes+4)
		}
		// The big one drags him along.
		spot += plan.side * 2.4 * size * easeIn((t-inkBigBites-2)/14)
		if t > plan.to {
			x = spot
		}
		switch won := at.night.won; {
		case t > inkBigBites && t < inkBigEnds:
			act = inkFights + (0.62+0.3*math.Sin(t*2.3)+0.08*math.Sin(t*7.1))*easeIn((t-inkBigBites)/1.5)
		case won && t >= inkBigEnds && t < inkBigEnds+7:
			act = inkLands + (t-inkBigEnds)/7*0.8 + 0.2
			if act > inkLands+0.8 {
				load += inkBig
			}
		case won && t >= inkBigEnds+7:
			load += inkBig
		case !won && t >= inkBigEnds && t < inkBigEnds+7:
			act = inkRests
		}
	} else if t > plan.to && t < plan.leaves {
		// The others laugh, or cheer.
		late := 0.7 * math.Abs(plan.x-0.5)
		mood -= inkWhile(t, inkBigEnds+1+late, inkBigEnds+6.5+late)
	}
	if t >= plan.leaves {
		act = inkSculls
		turn = plan.side * math.Cos(math.Pi*easeIn((t-plan.leaves)/inkAbout))
		x = spot + (edge-spot)*inkLeave(t, plan.leaves+inkAbout-1, plan.leaves+inkAbout+plan.home)
	}
	boat := at.float(inkAngler, x, plan.y)
	boat.turn, boat.act, boat.mood, boat.load, boat.lamp = float32(turn), float32(act), float32(mood), load, inkLit(t, plan.from+11)
	return boat
}

// ferry is the boat that crosses, and stops beside the angler who sits at meets.
func (at inkScene) ferry(meets inkPlan) inkFigure {
	row := meets.y + 0.034
	t, size, side := at.t, at.scale(row), -meets.side
	start, end := at.w/2-side*(at.w/2+2*size), at.w/2+side*(at.w/2+2*size)
	// Its bow comes to lie by his, so that their hands can meet.
	stop := meets.x*at.w - side*(0.66*at.scale(meets.y)+0.94*size+0.12*size)
	x := start + (stop-start)*inkCome(t, inkFerryComes, inkFerryStops)
	if t > inkFerryGoes {
		x = stop + (end-stop)*inkLeave(t, inkFerryGoes, inkFerryGone)
	}
	boat := at.float(inkFerry, x, row)
	boat.turn, boat.lamp, boat.load = float32(side), inkLit(t, inkFerryComes+12), 2
	boat.act = float32(easeIn((t-inkFerryStops+3)/2) * easeIn((inkFerryGoes+1-t)/2))
	boat.mood = float32(max(inkWhile(t, inkFishOver+0.6, inkFishOver+3.4), inkWhile(t, inkJarOver-1.6, inkJarOver+0.8), 2*inkWhile(t, inkDrinks+0.3, inkDrunk)))
	if t > inkJarOver {
		boat.load = 1
	}
	return boat
}

// handed is what goes from one boat to the other, in a small arc.
func (at inkScene) handed(from, to inkFigure, fromHand, toHand [2]float64, begin float64, act float32) (inkFigure, bool) {
	gone := (at.t - begin) / 2.5
	if gone <= 0 || gone >= 1 {
		return inkFigure{}, false
	}
	hand := func(f inkFigure, at [2]float64) (x, y float64) {
		return float64(f.x) + at[0]*float64(f.size)*float64(f.turn), float64(f.y) + at[1]*float64(f.size)
	}
	ax, ay := hand(from, fromHand)
	bx, by := hand(to, toHand)
	gone = easeIn(gone)
	thing := at.figure(inkGoods, 0, 0, float64(from.size+to.size)*0.2)
	thing.row = from.row
	thing.x, thing.y = float32(ax+(bx-ax)*gone), float32(ay+(by-ay)*gone-0.22*float64(from.size)*math.Sin(math.Pi*gone))
	thing.act = act
	return thing, true
}

// robber is the egret, which comes from behind the angler and stands on his stern.
func (at inkScene) robber(angler inkFigure) (inkFigure, bool) {
	t := at.t
	if t < inkEgretComes || t > inkEgretGone {
		return inkFigure{}, false
	}
	side := float64(angler.turn)
	size := at.unit * 0.72
	perchX, perchY := float64(angler.x)-at.x-side*0.84*float64(angler.size), float64(angler.y)-at.y-0.1*float64(angler.size)
	x, y := perchX, perchY
	if t < inkEgretLands {
		gone := inkCome(t, inkEgretComes, inkEgretLands)
		from := at.w/2 - side*(at.w/2+2*size)
		x, y = from+(perchX-from)*gone, at.h*0.6+(perchY-at.h*0.6)*gone*gone
	} else if t > inkEgretGoes {
		gone := inkLeave(t, inkEgretGoes, inkEgretGone)
		to := at.w/2 + side*(at.w/2+2*size)
		x, y = perchX+(to-perchX)*gone, perchY+(at.h*0.42-perchY)*math.Sqrt(gone)
	}
	bird := at.figure(inkEgret, x, y, size)
	bird.turn, bird.alpha = float32(side), 1
	bird.act = float32(easeIn((t-inkEgretLands+0.4)/0.8) * easeIn((inkEgretGoes+0.4-t)/0.8))
	bird.mood = float32(inkWhile(t, inkEgretTakes-0.8, inkEgretTakes+0.8))
	if t > inkEgretTakes {
		bird.load = 1
	}
	return bird, true
}

// leapers adds the fish that leaps twice, and its rings.
func (at inkScene) leapers(figures []inkFigure) []inkFigure {
	const aloft, rings = 1.3, 3.0
	begin := 82 + 6*at.night.noise(12)
	x, side := at.w*(0.36+0.24*at.night.noise(13)), at.night.side
	y, wide := at.h*0.895, 1.9*at.unit
	for leap := range 2 {
		from, start := begin+2.1*float64(leap), x+side*float64(leap)*1.25*wide
		for k, when := range [...]float64{from, from + aloft} {
			if gone := (at.t - when) / rings; gone > 0 && gone < 1 {
				ring := at.figure(inkRing, start+side*float64(k)*wide, y, at.unit*0.9)
				ring.act = float32(gone)
				figures = append(figures, ring)
			}
		}
		if gone := (at.t - from) / aloft; gone > 0 && gone < 1 {
			fish := at.figure(inkLeaper, start+side*gone*wide, y-4*gone*(1-gone)*1.05*at.unit, at.unit*0.34)
			fish.turn, fish.act, fish.alpha = float32(side), float32(gone), 1
			figures = append(figures, fish)
		}
	}
	return figures
}

// inkBoats are the boats of the moment, the farthest first, and what goes on about
// them.
func (now sceneMoment) inkBoats() []inkFigure {
	t := now.run()
	if now.seconds == 0 {
		// A picture that stands still has them drinking.
		t = inkDrinks + 4
	}
	round := int(t / inkRound)
	h := float64(now.sheet.H)
	at := inkScene{night: inkNightOf(round), t: t - float64(round)*inkRound, w: float64(now.sheet.W), h: h,
		x: float64(now.sheet.X), y: float64(now.sheet.Y), unit: min(max(h*0.04, 19), 44)}
	plans := at.night.plans(now.choice.boats)
	var figures, over []inkFigure
	for _, plan := range plans {
		angler := at.angler(plan)
		if plan.meets {
			ferry := at.ferry(plan)
			figures = append(figures, ferry)
			his, hers := [2]float64{0.66, -0.34}, [2]float64{0.94, -0.32}
			if fish, ok := at.handed(angler, ferry, his, hers, inkFishOver, 0); ok {
				over = append(over, fish)
			}
			if wine, ok := at.handed(ferry, angler, hers, his, inkJarOver, 1); ok {
				over = append(over, wine)
			}
		}
		if plan.hero {
			if at.night.egret {
				if bird, ok := at.robber(angler); ok {
					over = append(over, bird)
				}
			}
			if gone := (at.t - inkBigEnds) / 3; !at.night.won && gone > 0 && gone < 1 {
				// The line parts, and it is gone.
				ring := at.figure(inkRing, 0, 0, 1.1*at.unit)
				ring.x, ring.y, ring.act = angler.x+1.6*angler.size*angler.turn, angler.y+0.2*angler.size, float32(gone)
				over = append(over, ring)
			}
		}
		figures = append(figures, angler)
	}
	slices.SortStableFunc(figures, func(a, b inkFigure) int { return int(math.Copysign(1, float64(a.y-b.y))) })
	if at.night.leaps {
		over = at.leapers(over)
	}
	return append(figures, over...)
}

// boats is how many boats there are.
func (tune backdropTune) boats() int {
	if tune.Boats == nil {
		return inkBoatsUsual
	}
	return min(max(*tune.Boats, inkBoatsLeast), inkBoatsMost)
}

// inkFigures are the boats and the birds of the moment.
func (now sceneMoment) inkFigures(night bool) []inkFigure {
	// Every panel shows a part of the same moment.
	if inkMoment.figures == nil || inkMoment.of != now || inkMoment.night != night {
		inkMoment.of, inkMoment.night, inkMoment.figures = now, night, now.layOutInk(night)
	}
	return inkMoment.figures
}

// inkMoment is what inkFigures last laid out.
var inkMoment struct {
	of      sceneMoment
	night   bool
	figures []inkFigure
}

func (now sceneMoment) layOutInk(night bool) []inkFigure {
	sheet, t := now.sheet, now.run()
	w, h := float64(sheet.W), float64(sheet.H)
	figures := now.inkBoats()
	if night {
		// The flocks are asleep.
		return figures
	}
	turn := int(t / inkFlight)
	flown := (t - float64(turn)*inkFlight) / inkCrossing
	if now.seconds == 0 {
		flown = 0.3
	}
	if flown >= 1 {
		return figures
	}
	heading := 1.0
	if rainNoise(turn, 301) < 0.5 {
		heading = -1
	}
	count := min(int((4+5*rainNoise(turn, 302))*math.Sqrt(now.choice.amount)+0.5), 16)
	lead := flown*(w+500) - 60
	if heading < 0 {
		lead = w - lead
	}
	high := h * (0.13 + 0.14*rainNoise(turn, 303))
	for i := range count {
		// They fly in a loose wedge, one side longer than the other.
		rank, side := float64((i+1)/2), 1.0
		if i%2 == 1 {
			side = -0.8
		}
		x := lead - heading*(rank*19+5*rainNoise(i, 304+turn)) + 3*math.Sin(t*0.5+float64(i))
		y := high + side*rank*8.5 + 4*rainNoise(i, 305+turn) - flown*h*0.05 + 5*math.Sin(t*0.23+0.4*float64(i))
		figures = append(figures, inkFigure{x: sheet.X + float32(x), y: sheet.Y + float32(y), size: float32(4.6 + 1.6*rainNoise(i, 306)),
			turn: float32(math.Sin(t*(4.2+0.8*rainNoise(i, 307)) + 6*rainNoise(i, 308))), alpha: 0.75})
	}
	return figures
}

// draw paints the figure simply, where there is no GPU.
func (f inkFigure) draw(p *ui.Painter, ink s.Color) {
	at := func(x, y float32) [2]float32 { return [2]float32{f.x + x*f.size, f.y + y*f.size} }
	switch f.kind {
	case inkBird:
	case inkFerry, inkAngler:
		p.StrokePolyline([][2]float32{at(-1, -0.12), at(-0.6, 0.06), at(0.6, 0.06), at(1, -0.12)}, f.size*0.16, ink)
		p.StrokePolyline([][2]float32{at(-0.6*f.turn, 0), at(-0.58*f.turn, -0.55)}, f.size*0.13, ink)
		return
	case inkRing:
		return
	default:
		p.Fill(ui.Rect{X: f.x - f.size*0.4, Y: f.y - f.size*0.2, W: f.size * 0.8, H: f.size * 0.4}, ink, f.size*0.2)
		return
	}
	p.StrokePolyline([][2]float32{at(-1, 0.12-0.42*f.turn), at(-0.48, -0.06-0.3*f.turn), at(0, 0), at(0.48, -0.06-0.3*f.turn), at(1, 0.12-0.42*f.turn)}, 1, ink)
}
