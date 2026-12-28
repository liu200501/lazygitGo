package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The aurora is curtains of light that stand on winding lines high over the
// ground, seen from below: each point of the sky gathers the light of many
// heights along the line of sight. More of them stand far behind, lower in the sky, finer,
// dimmer and slower, and the near ones cover those. That is a good deal of work for each point,
// so it is done on a canvas smaller than the window, which the window and
// its panels then show enlarged. Nothing in it is sharp enough to miss the rest.
// It also moves so slowly that a few canvases a second are enough: a picture is
// a blend of the one before it and the one after.

// auroraRate is how many pictures of it show in a second.
const auroraRate = 15

// auroraCanvases is how many canvases are worked out for a second of it,
// however many pictures show.
const auroraCanvases = 5

// auroraTall is the share of the window's height it takes up.
const auroraTall = 0.8

// auroraFoot is the share of that where the last of its light is gone. The
// shader has it too.
const auroraFoot = 0.86

const auroraW, auroraH = 768, 272

// auroraSkies are two canvases, for the moments before and after a picture.
var auroraSkies = sync.OnceValue(func() [2]*ui.Canvas {
	return [2]*ui.Canvas{ui.NewCanvas(auroraW, auroraH), ui.NewCanvas(auroraW, auroraH)}
})

// auroraMoment is what a canvas shows.
type auroraMoment struct {
	seconds float64
	aspect  float32
	tints   [4]s.Color
}

// auroraShown is what each canvas holds.
var auroraShown [2]auroraMoment

var auroraShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float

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

// across is how far from the winding line of a curtain a point of the ground is, below 0
// on one side of it and above on the other.
func across(q vec2, t float) float {
	return 2*noise(q*0.62+vec2(t*0.012, 40)) - 1
}

// blown is where the wind has taken a point of the ground at t.
func blown(p vec2, t float) vec2 {
	return p + (vec2(noise(p*0.55+vec2(t*0.021, 3)), noise(p*0.55+vec2(9, -t*0.017)))-0.5)*2.6
}

// gathered is the light of a curtain from its middle out to v.
func gathered(v float) float {
	return sign(v) * (1 - exp(-abs(v)*15)) / 15
}

// distant is a curtain far away: its foot winds from side to side at the height low, and
// its rays stand on that. It returns the light and how high in the curtain it is.
func distant(q vec2, x, low, tall, t float) vec2 {
	bend := noise(vec2(x*1.3, t*0.02)) + 0.35*noise(vec2(x*2.7, 7+t*0.03)) - 0.67
	rays := noise(vec2(x*13+bend*9, t*0.09))*0.6 + noise(vec2(x*31+bend*20, 5-t*0.13))*0.4
	up := (low + bend*0.3 - q.y) / (tall * (0.55 + 0.9*rays))
	patchy := smoothstep(0.34, 0.72, noise(vec2(x*0.7+30-t*0.012, 11+t*0.015)))
	return vec2(smoothstep(-0.1, 0.12, up)*exp(-max(up, 0)*2.6)*patchy*(0.3+0.9*rays), up)
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	if q.y > 0.86 {
		return vec4(0)
	}
	look := normalize(vec3((q.x-0.5)*Aspect*1.15, 0.1+(1-q.y)*0.95, 1.15))
	toward := look.xz / (look.y + 0.16) * 0.8
	sum := vec3(0)
	all := 0.0
	t := Seconds * 1.25
	was := blown(toward*1.9+vec2(3, 1), t)
	v0 := across(was, t)
	// A step is often longer than a curtain is thick, so that points along it would miss
	// some. What it gathers is worked out from where it starts and ends instead.
	for i := 0; i < 32; i++ {
		end := (float(i) + 1) / 32
		here := blown(toward*(1.9+1.5*end*end)+vec2(3, 1), t)
		v1 := across(here, t)
		change := v1 - v0
		lit := exp(-abs(v0+v1) * 7.5)
		if abs(change) > 0.002 {
			lit = (gathered(v1) - gathered(v0)) / change
		}
		if lit > 0.004 {
			// It is seen where the step comes closest to the line.
			on := 0.5
			if abs(change) > 0.0001 {
				on = clamp(-v0/change, 0, 1)
			}
			at := mix(was, here, on)
			up := end - (1-on)/32
			patchy := smoothstep(0.28, 0.75, noise(at*0.4+vec2(20-t*0.03, t*0.013)))
			rays := 0.45 + 0.55*noise(at*vec2(9, 5)+vec2(t*0.11, 0))
			// It is brightest just over its foot, and reddens as it thins out.
			glow := lit * patchy * rays * smoothstep(0, 0.06, up) * exp(-up*2.7) * 1.125
			hue := mix(mix(Tints[0].rgb, Tints[1].rgb, smoothstep(0.08, 0.34, up)), mix(Tints[2].rgb, Tints[3].rgb, smoothstep(0.5, 0.9, up)), smoothstep(0.2, 0.5, up))
			sum += hue * glow
			all += glow
		}
		was = here
		v0 = v1
	}
	v := (1 - exp(-all*0.72)) * smoothstep(0.86, 0.5, q.y)
	// Far off they are short, and stand close over the ground.
	x := (q.x - 0.5) * Aspect
	one := distant(q, x*1.5+47, 0.72, 0.17, Seconds*0.8)
	two := distant(q, x*2.3+13, 0.79, 0.1, Seconds*0.6)
	two.x *= 0.6
	behind := one.x + two.x
	far := mix(Tints[1].rgb, Tints[2].rgb, smoothstep(0.2, 1.3, one.y))*one.x + mix(Tints[1].rgb, Tints[2].rgb, smoothstep(0.2, 1.3, two.y))*two.x
	w := 0.5 * (1 - exp(-behind*1.1)) * smoothstep(0.86, 0.76, q.y) * (1 - 0.85*v)
	return vec4(sum/max(all, 0.0001), 1)*v + vec4(far/max(behind, 0.0001), 1)*w
}
`)
})

// auroraShow enlarges the canvases, blended by On, with a grain finer than one step of color
// that keeps the dark from banding.
var auroraShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var On float

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	c := mix(image0Sample(at*image0Size()), image1Sample(at*image1Size()), On)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c*Strength+grain*min(c.a*12, 1), 0, 1)
}
`)
})

func paintAurora(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sky := now.sheet
	sky.H *= auroraTall
	if r.Y >= sky.Y+sky.H*auroraFoot {
		return
	}
	strength *= float32(math.Sqrt(now.choice.amount))
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		if !shadersRun(p) {
			paintAuroraSimply(p, sky, now.run(), tints, strength)
			return
		}
		// The even moments are on the first canvas and the odd on the second, so
		// that one is worked out as each moment passes.
		before, on := math.Modf(now.seconds * auroraCanvases)
		var skies [2]*ui.Bitmap
		for _, moment := range [2]float64{before, before + 1} {
			n := int(math.Mod(moment, 2))
			shown := auroraMoment{60 + math.Mod((moment/auroraCanvases*now.choice.speed+now.ahead)*1.6, 7200), sky.W / sky.H, tints}
			if auroraShown[n] != shown {
				auroraShown[n] = shown
				auroraSkies()[n].Draw(p, safeCanvas(func(cp *ui.Painter) {
					auroraShader().Draw(cp, ui.Rect{W: auroraW, H: auroraH}, shader.Options{Uniforms: map[string]any{
						"Tints": tintValues(tints), "Seconds": float32(shown.seconds), "Aspect": shown.aspect}})
				}))
			}
			skies[n] = auroraSkies()[n].Bitmap()
		}
		if math.Mod(before, 2) == 1 {
			on = 1 - on
		}
		lit := sky
		lit.H *= auroraFoot
		clipPaint(p, lit, 0, func() {
			auroraShow().Draw(p, sky, shader.Options{Images: [4]*ui.Bitmap{skies[0], skies[1]}, Uniforms: map[string]any{"Strength": strength, "On": float32(on)}})
		})
	})
}

// paintAuroraSimply hangs one curtain in broad strips, where there is no GPU.
func paintAuroraSimply(p *ui.Painter, sky ui.Rect, t float64, tints [4]s.Color, strength float32) {
	const wide = 16
	for left := float32(0); left < sky.W; left += wide {
		x := float64(left) / 1000
		bend := math.Sin(x*3.1+0.11*t) + 0.45*math.Sin(x*7.3-0.17*t)
		low := float32(0.66+0.09*bend) * sky.H
		bright := float32(0.7+0.3*math.Sin(x*1.9+0.07*t)) * 0.3 * strength
		p.FillGradient(ui.Rect{X: sky.X + left, Y: sky.Y, W: wide, H: low}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: tints[2].Alpha(0), At: 0}, {Color: tints[2].Alpha(bright * 0.4), At: 0.55}, {Color: tints[0].Alpha(bright), At: 0.95}, {Color: tints[0].Alpha(0), At: 1},
		}}, 0)
	}
}
