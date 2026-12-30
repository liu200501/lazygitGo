package app

import (
	"math"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The fireworks light up what is about them: the sky, the smoke they leave, and the
// river they are seen across, with the lanterns of the festival along its far shore.
// One shader draws all of it, by the few shells that are brightest.

const (
	// fireworkShore is how far down the window the far shore is, as a share of it.
	fireworkShore = 0.83
	// airLights is how many shells light the air, and how many leave smoke, at once.
	airLights = 8
	// smokeStays is how many seconds their smoke is to be seen. It is gone before the
	// shell is (fireworkLongest).
	smokeStays = 6.0
)

// fireworkFoot is where the shells leave the ground.
func (now sceneMoment) fireworkFoot() float64 {
	h := float64(now.sheet.H)
	if now.choice.river {
		h *= fireworkShore
	}
	return float64(now.sheet.Y) + h
}

// fireworkAir is what the shells of a moment do to the air: lights are where each is in
// the sheet, how far it reaches and how bright it is, in colors, and puffs are where
// smoke hangs, how wide and how thick.
type fireworkAir struct {
	lights, colors, puffs [airLights][4]float32
	lit, smoky            bool
}

func (now sceneMoment) fireworkAir(tints [4]s.Color) (air fireworkAir) {
	type light struct{ at, color [4]float32 }
	var lights []light
	var puffs [][4]float32
	now.fireworksAloft(tints, func(since float64, f fireworkShell) {
		at := since - f.climbs
		if at <= 0 || f.kind == fireworkComet {
			return
		}
		x, y := float32(f.x-float64(now.sheet.X)), float32(f.y-float64(now.sheet.Y))
		fades := 1.1
		if f.kind == fireworkWillow || f.kind == fireworkCrown || f.kind == fireworkGreatShell {
			fades = 0.55
		}
		if shine := f.glow * min(at/0.2, 1) * math.Exp(-fades*at); shine > 0.02 {
			c := f.shines(at)
			lights = append(lights, light{[4]float32{x, y, float32(2.3 * f.size), float32(shine)}, [4]float32{c[0], c[1], c[2]}})
		}
		if thick := 0.8 * easeIn(at/1.6) * (1 - at/smokeStays); thick > 0.01 {
			// It spreads, and the wind takes it along.
			puffs = append(puffs, [4]float32{x + float32(11*at), y + float32(5*at), float32(f.size * (0.8 + 0.1*at)), float32(thick)})
		}
	})
	// Those that are too many fade out before they are left out.
	slices.SortFunc(lights, func(a, b light) int { return compareLight(a.at, b.at) })
	slices.SortFunc(puffs, compareLight)
	for i := range min(len(lights), airLights) {
		air.lights[i], air.colors[i], air.lit = lights[i].at, lights[i].color, true
		if len(lights) > airLights {
			air.lights[i][3] -= lights[airLights].at[3]
		}
	}
	for i := range min(len(puffs), airLights) {
		air.puffs[i], air.smoky = puffs[i], true
		if len(puffs) > airLights {
			air.puffs[i][3] -= puffs[airLights][3]
		}
	}
	return air
}

// compareLight puts the brightest, or the thickest, first.
func compareLight(a, b [4]float32) int {
	switch {
	case a[3] > b[3]:
		return -1
	case a[3] < b[3]:
		return 1
	}
	return 0
}

var airShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Lights [8]vec4
var Colors [8]vec4
var Puffs [8]vec4
// Shore is how far down the far shore is, beyond the window without a river.
var Shore float
var Night float
var Strength float
var Time float
` + skyNoise + `
// lantern is the light of the lanterns along the shore, near across from one.
func lantern(x float) vec2 {
	cell := floor(x / 23)
	if hash(vec2(cell, 7)) < 0.42 {
		return vec2(100, 0)
	}
	near := (fract(x/23) - 0.3 - 0.4*hash(vec2(cell, 9))) * 23
	return vec2(near, 0.7+0.3*sin(Time*(1.3+hash(vec2(cell, 4)))+cell))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	warm := mix(vec3(0.85, 0.45, 0.12), vec3(1, 0.72, 0.38), Night)
	color := vec3(0)
	alpha := 0.0
	if pos.y < Shore {
		glow := vec3(0)
		lit := vec3(0)
		for i := 0; i < 8; i++ {
			if Lights[i].w <= 0 {
				break
			}
			to := pos - Lights[i].xy
			q := dot(to, to) / (Lights[i].z * Lights[i].z)
			c := Colors[i].rgb * Lights[i].w
			if q < 1 {
				glow += c * (1 - q) * (1 - q) * (1 - q)
			}
			lit += c / (1 + 5*q)
		}
		smoke := 0.0
		for i := 0; i < 8; i++ {
			if Puffs[i].w <= 0 {
				break
			}
			to := (pos - Puffs[i].xy) / Puffs[i].z
			q := dot(to, to)
			if q < 1 {
				smoke += Puffs[i].w * (1 - q) * (1 - q)
			}
		}
		if smoke > 0.004 {
			at := pos - vec2(11*Time, 5*Time)
			n := noise(at*0.011)*0.62 + noise(at*0.027+vec2(0, Time*0.1))*0.38
			smoke = min(smoke, 1) * smoothstep(0.28, 0.8, n)
		}
		color = glow*0.17 + smoke*(lit*0.34+mix(vec3(0.10, 0.11, 0.13), vec3(0.045, 0.05, 0.062), Night))
		alpha = max(max(color.r, color.g), color.b)
		up := Shore - pos.y
		if up < 60 {
			// Low hills, and nearer the shore trees and roofs.
			hill := 12 + 38*noise(vec2(pos.x*0.0042, 3)) + 5*noise(vec2(pos.x*0.03, 8))
			near := 3 + 11*noise(vec2(pos.x*0.021, 5)) + 4*noise(vec2(pos.x*0.11, 6))
			far := clamp((hill-up)*0.8, 0, 1) * mix(0.10, 0.45, Night)
			land := max(far, clamp((near-up)*pixelScale(), 0, 1)*mix(0.22, 0.8, Night))
			ink := mix(vec3(0.30, 0.38, 0.52), vec3(0.018, 0.022, 0.036), Night) + lit*0.05
			color = color*(1-land) + ink*land
			alpha = alpha*(1-land) + land
			lamp := lantern(pos.x)
			to := length(vec2(lamp.x, up-4))
			light := (exp(-to*to/1.7) + 0.22*exp(-to*to/30)) * lamp.y
			color = color*(1-light) + warm*light
			alpha = max(alpha, light)
		}
	} else {
		tall := size.y - Shore
		down := (pos.y - Shore) / tall
		// The waves are wider the nearer they are.
		row := 26 * log(down+0.07)
		wave := noise(vec2(pos.x*0.018/(0.16+down), row-Time*0.55))*0.6 + noise(vec2(pos.x*0.05/(0.16+down)+Time*0.2, row*2.3-Time*0.8))*0.4
		glint := smoothstep(0.42, 0.72, wave)
		color = mix(vec3(0.42, 0.58, 0.78)*0.13, vec3(0.020, 0.032, 0.060)*0.5, Night) * (0.8 + 0.5*wave)
		alpha = mix(0.13, 0.5, Night) * (0.8 + 0.5*wave)
		mirrored := vec3(0)
		for i := 0; i < 8; i++ {
			if Lights[i].w <= 0 {
				break
			}
			across := (pos.x - Lights[i].x + (wave-0.5)*70*(down+0.15)) / (Lights[i].z * 0.30)
			deep := (down - (Shore-Lights[i].y)*0.24/tall) / 0.55
			mirrored += Colors[i].rgb * Lights[i].w * exp(-across*across-deep*deep)
		}
		mirrored *= 0.13 + 0.85*glint
		lamp := lantern(pos.x + (wave-0.5)*9*(0.3+down))
		mirrored += warm * lamp.y * exp(-lamp.x*lamp.x/5) * exp(-down*4.5) * (0.12 + 0.6*glint)
		color += mirrored
		alpha = max(alpha, max(max(mirrored.r, mirrored.g), mirrored.b)) + (1-Night)*0.3*alpha*glint
	}
	// Such faint light would show in steps.
	color += (hash(floor(dst.xy)) - 0.5) / 255 * step(0.002, alpha)
	return vec4(clamp(color, vec3(0), vec3(1)), clamp(alpha, 0, 1)) * Strength
}
`)
})

// paint draws the air, and the river where there is one.
func (air *fireworkAir) paint(p *ui.Painter, now sceneMoment, night, strength float32) {
	shore := float32(now.fireworkFoot()) - now.sheet.Y
	if !shadersRun(p) {
		if now.choice.river {
			// Only the water, with nothing in it.
			ink := s.RGB(8, 12, 22).Alpha(0.5 * strength)
			if night == 0 {
				ink = s.RGB(107, 148, 199).Alpha(0.13 * strength)
			}
			p.Fill(ui.Rect{X: now.sheet.X, Y: now.sheet.Y + shore, W: now.sheet.W, H: now.sheet.H - shore}, ink, 0)
		}
		return
	}
	if !air.lit && !air.smoky && !now.choice.river {
		return
	}
	area := now.sheet
	if !air.lit && !air.smoky {
		// The sky is dark: there is only the shore and what lies below.
		shore = min(shore, 64)
		top := float32(now.fireworkFoot()) - shore
		area.H -= top - area.Y
		area.Y = top
	}
	if !now.choice.river {
		shore = 1e6
	}
	airShader().Draw(p, area, shader.Options{Uniforms: map[string]any{
		"Lights": airRows(air.lights), "Colors": airRows(air.colors), "Puffs": airRows(air.puffs), "Shore": shore, "Night": night, "Strength": strength,
		"Time": float32(math.Mod(now.fireworkTime(), 4096))}})
}

func airRows(rows [airLights][4]float32) []float32 {
	all := make([]float32, 0, 4*airLights)
	for _, row := range rows {
		all = append(all, row[:]...)
	}
	return all
}
