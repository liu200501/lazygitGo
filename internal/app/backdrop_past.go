package app

import "math"

// What falls is as it was when it set out: were a curtain that a shader draws to go by
// the wind and the thickness of the moment, another choice of the user's would change all
// of it at once, down to the floor. fallPast keeps how both have been, and the shader
// looks up how they were when what it draws was at the top.

// pastSteps is how many moments are kept.
const pastSteps = 48

type fallPast struct {
	on bool
	// run is how far the effect has run, last how many steps that were, and step how
	// long each is.
	run, step float64
	last      int
	// level is how thick it falls, and blown how far the wind has carried it, for each
	// DIP it falls in a unit of run.
	level, blown float64
	// levels and blows are the same as they were at the last steps, the latest first.
	levels, blows [pastSteps]float64
}

// follow takes how it falls now. It has always been so when it begins.
func (past *fallPast) follow(run, step, level, slant float64) {
	last := int(math.Floor(run / step))
	if !past.on || run < past.run || past.step != step || last-past.last > pastSteps {
		*past = fallPast{on: true, run: run, step: step, last: last, level: level}
		for i := range past.levels {
			past.levels[i], past.blows[i] = level, -slant*(run-float64(last-i)*step)
		}
		return
	}
	past.blown += slant * (run - past.run)
	for past.last < last {
		past.last++
		copy(past.levels[1:], past.levels[:pastSteps-1])
		copy(past.blows[1:], past.blows[:pastSteps-1])
		past.levels[0], past.blows[0] = level, past.blown-slant*(run-float64(past.last)*step)
	}
	past.run, past.level = run, level
}

// clear reports whether nothing is in the air.
func (past *fallPast) clear() bool {
	for _, level := range past.levels {
		if level > 0.001 {
			return false
		}
	}
	return past.level <= 0.001
}

// uniforms adds what pastSource reads.
func (past *fallPast) uniforms(to map[string]any) map[string]any {
	was := make([]float32, 0, 4*pastSteps)
	for i := range past.levels {
		was = append(was, float32(past.levels[i]), float32(past.blown-past.blows[i]), 0, 0)
	}
	to["Past"], to["Level"], to["Step"], to["Rest"] = was, float32(past.level), float32(past.step), float32(past.run-float64(past.last)*past.step)
	return to
}

// pastSource has past, which is how thick it fell so long ago, how far the wind has
// carried since what set out then, and how aslant it was.
const pastSource = `
var Past [48]vec4
var Level float
var Step float
var Rest float

func past(ago float) vec3 {
	if ago < Rest {
		long := max(Rest, 0.0001)
		return vec3(mix(Level, Past[0].x, clamp(ago/long, 0, 1)), Past[0].y*ago/long, Past[0].y/long)
	}
	at := (ago - Rest) / Step
	i := int(min(at, 46))
	on := at - float(i)
	from := Past[i]
	to := Past[i+1]
	return vec3(mix(from.x, to.x, min(on, 1)), mix(from.y, to.y, on), (to.y-from.y)/Step)
}
`
