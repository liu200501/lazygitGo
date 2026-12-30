package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A downpour has too many drops to lay each out on the CPU. Those farther off are a
// curtain that one shader draws: streaks in two depths, thicker and thinner as gusts
// pass, in a gray veil, and where they land the floor is full of splashes and spray.

// rainPour is how much it pours, 0 to 1.
func rainPour(amount float64) float64 {
	return min(max((amount-heavyRain)/(maxRainAmount-heavyRain), 0), 1)
}

// rainHaste is how much faster the drops of a downpour fall.
func rainHaste(amount float64) float64 { return 1 + 0.35*rainPour(amount) }

// haste is rainHaste of an amount, which the drops in the air take on little by little.
func (pace *effectPace) haste(seconds, amount float64) float64 {
	return 1 + 0.35*pace.ease(backdropClock.turn, seconds, rainPour(amount), 2)
}

// How long the way of one streak after another is at the two depths of the curtain, in
// DIPs.
const (
	pourFarLong, pourNearLong = 90.0, 170.0
	// pourWraps is after how many streaks they begin anew, for the numbers of the
	// shader to stay exact. One picture has other streaks then, as every picture has.
	pourWraps = 1024
	// pourSplash is how long one of its splashes lasts, in seconds.
	pourSplash = 0.5
	// pourPast is how far apart the moments of its past are (fallPast).
	pourPast = 0.08
)

var pourShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4
// Floors are the step and the window's foot: how far down each is, and from where to
// where it goes.
var Floors [2]vec4
var Splash float
var Far float
var Near float
var Gust float
` + skyNoise + pastSource + `
// streaks are those of a depth, which falls speed DIPs in a unit of the past.
func streaks(pos vec2, wide, long, fell, speed, share float) float {
	y := pos.y
	x := pos.x - past(y/speed).y*speed
	column := floor(x / wide)
	set := 7 * hash(vec2(column, 3))
	down := y/long - fell + set
	row := floor(down)
	pour := past(max((row+0.5+fell-set)*long, 0) / speed).x
	row -= floor(row/1024) * 1024
	if hash(vec2(column, row+11)) > share+0.35*pour {
		return 0
	}
	on := fract(down)
	from := 0.35 * hash(vec2(column+5, row))
	side := abs(fract(x/wide)-0.25-0.5*hash(vec2(column+9, row))) * wide
	return smoothstep(from, from+0.30, on) * smoothstep(1, 0.92, on) * clamp(0.5+(0.42-side)*pixelScale(), 0, 1) * pour
}

// splashes are drops that break up on a floor, up over it. Each has a stretch of the
// floor to itself, and strikes another place of it every time.
func splashes(x, up, wide, shift, share float) float {
	at := x/wide + shift
	cell := floor(at)
	run := Splash + hash(vec2(cell, shift+5))
	turn := floor(run)
	turn -= floor(turn/1024) * 1024
	if hash(vec2(cell+turn*3, shift+turn)) > share {
		return 0
	}
	t := fract(run)
	from := (fract(at) - 0.35 - 0.3*hash(vec2(cell, turn+shift))) * wide
	light := 0.0
	for i := 0; i < 5; i++ {
		k := float(i)
		much := hash(vec2(cell*5+k, turn+shift+9))
		to := vec2(from-(k-2)*wide*0.15*t*(0.6+0.8*much), up-(9+19*much)*4*t*(1-t))
		light += clamp(0.5+(0.75-length(to))*pixelScale(), 0, 1)
	}
	// The water jumps where it strikes, and spreads.
	light += clamp(1.3-abs(up-1), 0, 1) * smoothstep(1.5, 0, abs(from)-wide*0.32*t) * 0.7
	return light * (1 - t*t)
}

func Fragment(dst vec4, pos vec2) vec4 {
	// How hard it pours as far down as here.
	here := past(pos.y / 1140)
	pour := here.x
	x := pos.x - here.y*1140
	gust := noise(vec2(x*0.0035-Gust, pos.y*0.0012-Gust*1.7))
	light := streaks(pos, 5, 90, Far, 836, 0.30) * 0.30
	light += streaks(pos+vec2(300, 0), 11, 170, Near, 1140, 0.25) * 0.55
	light *= 0.45 + 0.9*gust
	// The veil, and the spray that hangs over the floor.
	light += (0.05 + 0.13*gust*gust) * pour
	for i := 0; i < 2; i++ {
		floor := Floors[i]
		up := floor.x - pos.y
		if up <= 0 || up >= 110 || pos.x < floor.y || pos.x > floor.z {
			continue
		}
		if up < 32 {
			light += (splashes(pos.x, up, 17, 0.0, 0.35+0.6*pour) + splashes(pos.x, up, 23, 40.4, 0.35+0.6*pour) + splashes(pos.x, up, 29, 80.7, 0.35+0.6*pour)) * 1.1 * pour
		}
		light += pour * 0.42 * exp(-up/(12+22*noise(vec2(x*0.02+Gust*3, Gust*5)))) * (0.6 + 0.4*noise(vec2(x*0.06-Gust*9, up*0.05+Gust*8)))
	}
	return vec4(Ink.rgb, 1) * min(Ink.a*light, 1)
}
`)
})

// drawCurtain paints the rain behind the drops that shows in r, where it pours and there
// is a GPU.
func (now rainMoment) drawCurtain(p *ui.Painter, r ui.Rect, ink s.Color) {
	pour := rainPour(now.amount)
	if !shadersRun(p) {
		return
	}
	run := now.seconds * now.speed
	if now.pace != nil {
		run = now.pace.now()
		// It sets in after the first drops.
		pour *= easeIn(now.seconds / rainSetsIn)
	}
	past := &fallPast{}
	if now.pace != nil {
		past = &now.pace.past
	}
	past.follow(run, pourPast, pour, now.slant)
	if past.clear() {
		return
	}
	fell := func(speed, long float64) float32 { return float32(math.Mod(run*speed/long, pourWraps)) }
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		pourShader().Draw(p, now.sheet, shader.Options{Uniforms: past.uniforms(map[string]any{
			"Ink": ink, "Floors": now.floor.shaderFloors(now.sheet), "Splash": float32(math.Mod(run/pourSplash, pourWraps)),
			"Far": fell(rainFall*1.1, pourFarLong), "Near": fell(rainFall*1.5, pourNearLong), "Gust": float32(math.Mod(run*0.35, 4096))})})
	})
}
