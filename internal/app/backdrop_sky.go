package app

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The sky shows the hour of the day and the weather, and nothing that stands on the
// ground. The hour is the real one, by the sun of a place, or one the user has it stay
// at, and so is the weather (sky_sun.go, sky_weather.go). Where the user has a picture
// of their own, the two change the light on that picture instead, as nothing tells
// which part of it is sky.
//
// No clouds are drawn. Before it rains or snows the sky turns gray, a little lighter
// toward the sun, with a grain that runs away overhead to the horizon. Haze and fog
// drift in two depths, the nearer faster, and so do the stars.
//
// It shows for hours, so it must cost little: its shader is one pass with few layers of
// noise, and it is drawn only as often as what moves in it needs (skyPace).

const (
	// skyRate is how many pictures of it show in a second under the stars, which
	// twinkle. By day only haze drifts, slowly, and on a picture of the user's
	// nothing moves but the hour. For what falls it has backdropRate.
	skyRate, skyDayRate, skyStillRate = 15, 6, 1
)

// The colors of an hour.
const (
	// skyAir are the clear sky from the top down.
	skyAir = 0
	// skyCover are a gray sky from the top down.
	skyCover = iota + 3
	_
	_
	// skyRay is the light round the sun.
	skyRay
	// skyDim, skyMid and skyBright are what the dark, middle and light parts of a
	// picture turn into, and skyOver falls on the top of it.
	skyDim
	skyMid
	skyBright
	skyOver
	skyColors
)

// The numbers of an hour.
const (
	// skySunX and skySunY are where the sun stands, in shares of the window, skySunWide
	// how far its light spreads, and skySunOn whether it is up.
	skySunX = iota
	skySunY
	skySunWide
	skySunOn
	// skyMoonX and skyMoonY are where the moon stands while the sky stays at an hour, and
	// skyMoonOn how well it shows. Through a real day it goes its own way (moonOver).
	skyMoonX
	skyMoonY
	skyMoonOn
	skyStars
	// skyGraded is how much the hour changes a picture, skyToned how far it takes on
	// the hour's colors, skyKeep how much of its own color stays, and skyLow is light
	// from low down.
	skyGraded
	skyToned
	skyKeep
	skyLow
	// skyDeep is how dark it is: how well the Milky Way shows.
	skyDeep
	skyNumbers
)

// skyTone is the look of an hour, or of a moment between two.
type skyTone struct {
	colors  [skyColors][3]float32
	numbers [skyNumbers]float32
}

func (a skyTone) mix(b skyTone, on float64) skyTone {
	by := float32(on)
	for i := range a.colors {
		for k := range 3 {
			a.colors[i][k] += (b.colors[i][k] - a.colors[i][k]) * by
		}
	}
	for i := range a.numbers {
		a.numbers[i] += (b.numbers[i] - a.numbers[i]) * by
	}
	return a
}

func toneOf(numbers [skyNumbers]float32, hexes ...string) (tone skyTone) {
	for i, hex := range hexes {
		c := s.Hex(hex)
		tone.colors[i] = [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	}
	tone.numbers = numbers
	return tone
}

// skyTones are the hours. Their colors are in the order of the constants.
var skyTones = sync.OnceValue(func() [skyHours]skyTone {
	return [skyHours]skyTone{
		skyPredawn: toneOf([skyNumbers]float32{0.04, 1.2, 0.8, 0, 0.76, 0.36, 1, 1, 1, 0.66, 0.55, 0, 0.45},
			"#040a1c", "#091735", "#122548", "#1c3154", "#0a1019", "#1a2433", "#202c3d", "#8fa6cc",
			"#02040a", "#0c1a38", "#4c5b82", "#060f22"),
		skyDawn: toneOf([skyNumbers]float32{0.08, 1.06, 0.8, 0, 0.86, 0.56, 0.35, 0.25, 0.9, 0.5, 0.75, 0.1},
			"#10295c", "#305a92", "#8c98bb", "#dcb3a0", "#18222f", "#3c4d62", "#4f6076", "#e0b0a0",
			"#0a1222", "#3d5478", "#c9a9a8", "#3f6498"),
		skySunrise: toneOf([skyNumbers]float32{0.13, 0.90, 0.80, 1, 0.92, 0.7, 0, 0, 0.8, 0.3, 1, 0.35},
			"#3a6ea8", "#7fa9cf", "#f0c9b0", "#ffb27a", "#2e3742", "#7c7b80", "#a08a7c", "#ffe0b0",
			"#1a1c2c", "#9a6a5c", "#ffdcb4", "#7ba2c4"),
		skyMorning: toneOf([skyNumbers]float32{0.22, 0.56, 0.85, 1, 0.95, 0.8, 0, 0, 0.3, 0.15, 1, 0},
			"#3579c0", "#6ca9dd", "#b7d8ec", "#f3e6cf", "#4a5661", "#9dabb4", "#b4bfc5", "#fff0cf",
			"#1c2430", "#8a8370", "#fff2da", "#a8cbea"),
		skyNoon: toneOf([skyNumbers]float32{0.60, 0.15, 1, 1, 0.5, 0.9, 0, 0, 0, 0, 1, 0},
			"#0c469f", "#1f66bd", "#5b9cdb", "#a9cfec", "#4c5963", "#a2b0b9", "#b8c4ca", "#fffaf0",
			"#1c2430", "#8a8a84", "#fffaf0", "#a8cbea"),
		skyAfternoon: toneOf([skyNumbers]float32{0.82, 0.44, 0.95, 1, 0.9, 0.8, 0, 0, 0.4, 0.18, 1, 0.08},
			"#1b5aa6", "#4488c8", "#9ac4de", "#ecdcbb", "#47525c", "#98a3aa", "#b3b6b4", "#ffeabc",
			"#1c1e28", "#96805c", "#ffeec8", "#a6c4dc"),
		skySunset: toneOf([skyNumbers]float32{0.86, 0.92, 0.80, 1, 0.8, 0.5, 0, 0, 1, 0.40, 1.05, 0.5},
			"#0a4560", "#2f7288", "#e3a86c", "#ff8a35", "#28313c", "#716e70", "#97806e", "#ffd08a",
			"#0d1524", "#a4553a", "#ffd394", "#3f7d92"),
		skyBlueHour: toneOf([skyNumbers]float32{0.90, 1.08, 0.80, 0, 0.78, 0.30, 0, 0.55, 1, 0.60, 0.80, 0},
			"#0a1a44", "#1b417f", "#4870a8", "#86a3cc", "#121d34", "#2b3d5e", "#33446a", "#c08090",
			"#030a1e", "#1a3f78", "#8a9cc0", "#143a78"),
		skyNight: toneOf([skyNumbers]float32{0.96, 1.2, 0.8, 0, 0.21, 0.25, 1, 1, 1, 0.66, 0.60, 0, 1},
			"#02050e", "#071229", "#0e2444", "#1d4460", "#0c131e", "#1e2a3b", "#263346", "#8fa6cc",
			"#02050d", "#0e1f42", "#55658f", "#081226"),
	}
})

// skyHourIDs are the ids of the hours a user can have the sky stay at.
var skyHourIDs = [skyHours]string{"predawn", "dawn", "sunrise", "morning", "noon", "afternoon", "sunset", "blue", "night"}

// skyWish is what the user chose of the sky.
type skyWish struct {
	// hour and weather are ids, "" for those of the moment. place is one too, "" for
	// the one guessed.
	hour, weather, place string
	// light is how much a picture takes on.
	light float32
}

func (tune backdropTune) sky() skyWish {
	light := float32(1)
	if tune.Light != nil && !math.IsNaN(*tune.Light) {
		light = float32(min(max(*tune.Light, 0), 1))
	}
	return skyWish{tune.Hour, tune.Weather, tune.Place, light}
}

// skyNow is the time of day the sky follows.
var skyNow = time.Now

// toneAt is the look of a moment.
func (wish skyWish) toneAt(at time.Time) skyTone {
	tones := skyTones()
	for hour, id := range skyHourIDs {
		if id == wish.hour {
			return tones[hour]
		}
	}
	of := func(mix skyHourMix) skyTone { return tones[mix.from].mix(tones[mix.to], mix.on) }
	now, other, share := sunOver(skyPlaceFor(wish.place), at).hours()
	return of(now).mix(of(other), share)
}

// skyState is the look of the sky for a second, over which it does not change to see.
type skyState struct {
	wish   skyWish
	second int64
	tone   skyTone
	clouds skyClouds
	// moonX, moonY and moonOn are where the moon stands and how well it shows.
	moonX, moonY, moonOn float32
}

var skyLast atomic.Pointer[skyState]

func (wish skyWish) state() *skyState {
	at := skyNow()
	if last := skyLast.Load(); last != nil && last.wish == wish && last.second == at.Unix() {
		return last
	}
	place, tone := skyPlaceFor(wish.place), wish.toneAt(at)
	n := &tone.numbers
	next := &skyState{wish: wish, second: at.Unix(), tone: tone, clouds: weatherNow(wish.weather, place, at).clouds(),
		moonX: n[skyMoonX], moonY: n[skyMoonY], moonOn: n[skyMoonOn]}
	if !slices.Contains(skyHourIDs[:], wish.hour) {
		x, y, up := moonOver(place, at)
		next.moonX, next.moonY, next.moonOn = float32(x), float32(y), next.moonOn*float32(up)
	}
	skyLast.Store(next)
	return next
}

// skyPace is how many pictures the sky needs in a second.
func skyPace() float32 {
	choice := currentScene.Load()
	if choice == nil || choice.name != skyEffect {
		return skyRate
	}
	state := choice.sky.state()
	switch clouds := &state.clouds; {
	case clouds.wet > 0 || clouds.snow > 0:
		return backdropRate
	case backdropClock.seconds < sceneComesUp:
		return skyRate
	case skyPictured || currentPicture.Load() != nil:
		if clouds.fog > 0 {
			return skyDayRate
		}
		return skyStillRate
	case state.stars() == 0:
		return skyDayRate
	}
	if _, bright := skyMeteor(backdropClock.seconds*choice.speed + backdropPace.ahead); bright > 0 {
		return backdropRate
	}
	return skyRate
}

// stars is how well they show.
func (state *skyState) stars() float32 {
	return state.tone.numbers[skyStars] * (1 - state.clouds.flat) * (1 - 0.85*state.clouds.fog)
}

// A shooting star may come once in each skyMeteorEvery seconds, and is skyMeteorLasts
// on its way.
const skyMeteorEvery, skyMeteorLasts = 45.0, 0.9

// skyMeteor is where the head of a shooting star is, in shares of the window's height
// from the middle of its top, which way it goes, and how bright it is, 0 for none.
func skyMeteor(run float64) (at [4]float32, bright float32) {
	turn := math.Floor(run / skyMeteorEvery)
	i := int(turn)
	on := (run - turn*skyMeteorEvery - (0.1+0.8*rainNoise(i, 2411))*(skyMeteorEvery-skyMeteorLasts)) / skyMeteorLasts
	if on <= 0 || on >= 1 || rainNoise(i, 2412) > 0.7 {
		return at, 0
	}
	angle := 0.35 + 0.4*rainNoise(i, 2413)
	x, y := math.Cos(angle), math.Sin(angle)
	if rainNoise(i, 2414) < 0.5 {
		x = -x
	}
	return [4]float32{float32((rainNoise(i, 2415)-0.5)*1.1 + (on-0.5)*0.42*x), float32(0.06 + 0.26*rainNoise(i, 2416) + on*0.42*y), float32(x), float32(y)},
		float32(math.Sin(math.Pi * on))
}

const skyEffect = "sky"

// values are colors for a shader.
func (tone *skyTone) values(from, count int) []float32 {
	values := make([]float32, 0, 4*count)
	for _, c := range tone.colors[from : from+count] {
		values = append(values, c[0], c[1], c[2], 1)
	}
	return values
}

func (tone *skyTone) color(i int) s.Color {
	c := tone.colors[i]
	return s.RGB(uint8(c[0]*255+0.5), uint8(c[1]*255+0.5), uint8(c[2]*255+0.5))
}

const skyNoise = `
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

func turn(p vec2) vec2 {
	return vec2(p.x*0.8-p.y*0.6, p.x*0.6+p.y*0.8)
}
`

// skyStarry is what a shader with Seconds draws stars with.
const skyStarry = `
// starsIn are the stars of a layer so many to the window's height, of which a share
// shows, each up to big.
func starsIn(u vec2, count, share, big, tall float) vec3 {
	g := u * count
	at := floor(g)
	if hash(at+51) > share {
		return vec3(0)
	}
	spot := (fract(g) - vec2(0.25+0.5*hash(at+3), 0.25+0.5*hash(at+8))) / count * tall
	much := hash(at + 17)
	much *= much
	blink := 0.8 + 0.2*sin(Seconds*(0.6+1.4*hash(at+5))+40*hash(at+9))
	d := dot(spot, spot)
	light := exp(-d/(0.45+big*much)) + 0.10*big*much*exp(-sqrt(d)/(1+big))
	return mix(vec3(0.70, 0.82, 1), vec3(1, 0.90, 0.76), smoothstep(0.55, 1, hash(at+29))) * light * (0.2+0.8*much) * blink
}

// milkyWay is the light of the Milky Way, which crosses the sky, and in w how many of the
// small stars stand in it. Clouds of dust lie before its middle, and it is widest and
// warmest at its core. deep is how well it shows.
func milkyWay(u vec2, deep float) vec4 {
	along := u.x*0.83 - (u.y-0.42)*0.56
	across := u.x*0.56 + (u.y-0.42)*0.83 + 0.07*along*along
	core := exp(-(along-0.12)*(along-0.12)/0.16)
	band := exp(-across*across/(0.010+0.014*core))
	if deep <= 0 || band <= 0.01 {
		return vec4(0, 0, 0, band)
	}
	p := vec2(along*2.6, across*5.0) + 20
	p += (vec2(noise(p*0.9+4), noise(p*0.9+33)) - 0.5) * 0.7
	heaps := noise(p)*0.50 + noise(turn(p)*2.2+6)*0.30 + noise(turn(p)*5.0+15)*0.20
	d := vec2(along*3.4, across*9) + 50
	d += (vec2(noise(d*0.8+9), noise(d*0.8+41)) - 0.5) * 0.9
	dust := noise(d)*0.50 + noise(turn(d)*2.3+3)*0.30 + noise(turn(d)*5.2+8)*0.20
	dust = smoothstep(0.42, 0.66, dust) * exp(-(across-0.012)*(across-0.012)/0.006)
	much := band * (0.35 + 0.65*smoothstep(0.2, 0.8, heaps)) * (0.45 + 0.75*core) * (1 - 0.60*dust)
	light := mix(mix(vec3(0.11, 0.16, 0.30), vec3(0.20, 0.21, 0.32), core), vec3(0.34, 0.30, 0.34), core*much) * much * deep * 0.72
	return vec4(light, band*mix(1, 0.35+1.1*heaps-0.6*dust, deep))
}
`

// skyShow draws the air and what shines in it. Its grain is finer than one step of
// color, and keeps the sky from banding.
var skyShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Dim float
var Aspect float
var Seconds float
var Bodies float
var Air [4]vec4
var Cover [3]vec4
var Flat float
var Wet float
var Fog float
var Ray vec4
var Sun vec4
var Moon vec3
var Stars float
var Meteor vec4
var Falls float
var Deep float
` + skyNoise + skyStarry + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	u := vec2((q.x-0.5)*Aspect, q.y)
	// Low down the sky follows the curve of the earth, and by day it leans to the sun.
	h := q.y + 0.05*u.x*Sun.w + 0.03*u.x*u.x
	c := mix(Air[0].rgb, Air[1].rgb, smoothstep(0, 0.46, h))
	c = mix(c, Air[2].rgb, smoothstep(0.42, 0.80, h))
	c = mix(c, Air[3].rgb, smoothstep(0.80, 1.06, h))
	open := 1 - Flat
	// The air itself lights up round the sun, widely and without an edge, and the light
	// comes and goes a little.
	off := length(u - vec2((Sun.x-0.5)*Aspect, Sun.y))
	breath := 1 + 0.09*sin(Seconds*0.21) + 0.05*sin(Seconds*0.13+2)
	c = mix(c, Ray.rgb, clamp(0.34*breath*exp(-off/(0.40*Sun.z))+0.11*exp(-off/(0.10*Sun.z)), 0, 1)*Sun.w*open)
	// Haze drifts low down by day, and all over in fog and under a gray sky.
	drift := 0.0
	close := 0.0
	if Sun.w+Flat+Fog > 0 {
		p := vec2(u.x*1.3-Seconds*0.010, h*4.2)
		drift = noise(p+7)*0.65 + noise(turn(p)*2.1+vec2(Seconds*0.013, 3))*0.35
		// Nearer it is wider, lower and passes faster.
		close = noise(vec2(u.x*0.9-Seconds*0.026, h*2.4+Seconds*0.003)+31)*0.7 + noise(vec2(u.x*2.3-Seconds*0.034, h*5.2)+53)*0.3
	}
	c = mix(c, mix(Air[3].rgb, Ray.rgb, 0.4), 0.34*smoothstep(0.30, 0.80, drift)*smoothstep(0.35, 0.62, h)*Sun.w*open)
	c = mix(c, mix(Air[3].rgb, Ray.rgb, 0.65), 0.42*smoothstep(0.42, 0.85, close)*smoothstep(0.58, 0.95, h)*Sun.w*open)
	if Flat > 0 {
		// It turns gray, and darker once it rains. Where the sun is, it is lighter.
		gray := mix(mix(Cover[0].rgb, Cover[1].rgb, smoothstep(0, 0.60, h)), Cover[2].rgb, smoothstep(0.55, 1.05, h))
		// It is a ceiling: wide overhead, and drawn together toward the horizon.
		away := 1 / (1.22 - min(h, 1.05))
		deck := vec2(u.x*away*1.1-Seconds*0.012, away*2.2-Seconds*0.007)
		grain := noise(deck*1.3+11)*0.6 + noise(turn(deck)*3.1+vec2(Seconds*0.009, 5))*0.4
		gray *= 1 + 0.46*(grain-0.5)*(1-smoothstep(0.55, 1.0, h)) + 0.10*(drift-0.5)
		gray = mix(gray, Ray.rgb, 0.34*exp(-off*off/0.20)*Sun.w*(1-0.6*Wet))
		c = mix(c, gray*(1-0.20*Wet), Flat)
	}
	if Fog > 0 {
		c = mix(c, mix(Cover[2].rgb, Air[3].rgb, 0.25), Fog*(0.36+0.36*smoothstep(0.0, 0.85, h+0.7*(drift-0.5))))
		c = mix(c, Cover[2].rgb*1.10, Fog*0.50*smoothstep(0.38, 0.80, close)*smoothstep(0.10, 0.90, h))
	}
	// Dimmed for text the colors would turn to mud, so they grow stronger as they darken.
	c = max(mix(vec3(dot(c, vec3(0.299, 0.587, 0.114))), c, 1+0.75*(1-Dim)), 0) * Dim
	// What shines keeps its light.
	moon := u - vec2((Moon.x-0.5)*Aspect, Moon.y)
	if Stars > 0 {
		// None shines through the dark side of the moon.
		if length(moon) > 0.028*Bodies*Moon.z {
			tall := rectSize().y
			way := milkyWay(u, Deep)
			band := way.w
			less := 1 - 0.15*Moon.z
			// The nearer ones go by before those behind them.
			light := starsIn(u+Seconds*vec2(0.00050, -0.00025), 26, 0.13, 1.3, tall)
			light += starsIn(turn(u)+9+Seconds*vec2(0.00012, 0), 64, 0.06+(0.26+0.30*Deep)*band, 0.2, tall) * 0.7 * less
			light += starsIn(turn(u+Seconds*vec2(0.0016, -0.0008))+31, 7, 0.16, 4.6, tall) * 1.3
			if Deep > 0 {
				light += starsIn(turn(turn(u))+3, 130, (0.04+0.80*band)*Deep, 0.12, tall) * 0.75
			}
			light += way.xyz
			c += light * Stars * mix(0.8, 1.0, Bodies) * smoothstep(0.90, 0.30, q.y)
		}
		if Falls > 0 {
			to := u - Meteor.xy
			back := -dot(to, Meteor.zw)
			if back > -0.004 && back < 0.20 {
				side := (to.x*Meteor.w - to.y*Meteor.z) * rectSize().y
				c += vec3(0.85, 0.92, 1) * exp(-side*side/0.9) * smoothstep(-0.004, 0.002, back) * exp(-back/0.055) * Falls * Stars * mix(0.5, 1.0, Bodies)
			}
		}
	}
	if Bodies > 0 {
		if Sun.w*open > 0 {
			// It is too bright to have a rim. Low down it is larger, and orange, as its
			// light comes a long way through the air. On a dimmed sky it glows more softly.
			low := smoothstep(0.58, 0.90, Sun.y)
			d := off / (1 + 0.40*low)
			soft := 1 - Dim
			much := (exp(-d*d/0.0011) + (0.55-0.15*soft)*exp(-d/(0.032+0.035*soft))) * 1.25
			glare := clamp(much, 0, 1)
			core := mix(mix(Ray.rgb, vec3(1), 0.75), mix(vec3(1.0, 0.56, 0.24), vec3(1.0, 0.93, 0.74), smoothstep(0.3, 1.8, much)), low)
			c = mix(c, core*mix(vec3(1), vec3(0.96, 0.87, 0.72), soft), glare*Sun.w*open)
		}
		if Moon.z > 0 {
			// It is a slim crescent, and the light of the earth lies on the rest of it.
			d := moon / 0.027
			r := length(d)
			c += (vec3(0.42, 0.50, 0.68)*0.13*exp(-max(r-1, 0)/2.2) + vec3(0.30, 0.38, 0.60)*0.05*exp(-max(r-1, 0)/8)) * Moon.z
			if r < 1.2 {
				e := vec2(d.x*0.88+d.y*0.47, d.y*0.88-d.x*0.47)
				deep := sqrt(max(1-r*r, 0))
				lit := smoothstep(-0.03, 0.26, e.x*0.77-deep*0.64)
				seas := 1 - 0.22*smoothstep(0.42, 0.68, noise(e*2.1+12)*0.65+noise(e*5.5+4)*0.35)
				rim := smoothstep(1+0.020/pixelScale(), 1-0.045/pixelScale(), r)
				dark := c + vec3(0.050, 0.064, 0.090)*seas*(0.55+0.45*deep)
				c = mix(c, mix(dark, vec3(1, 0.96, 0.87)*(0.6+0.4*seas), lit), rim*Moon.z)
			}
		}
	}
	c += (hash(dst.xy) + hash(dst.yx+vec2(311, 173)) - 1) / 200
	return vec4(clamp(c, 0, 1), 1) * Strength
}
`)
})

// skyPictured is set while Home paints its picture, which the sky then leaves to it.
var skyPictured bool

// skyDimmed is how much of its light the sky keeps on a panel of a dark theme, where
// the text is pale, and skySolid how much of the panel it takes.
const skyDimmed, skySolid = 0.5, 0.86

// skyBehindText is how light the middle of the sky may be behind the pale text of a
// dark theme that lies on the page itself, as Home's does.
const skyBehindText = 0.30

// behindText is how much of its light the sky keeps there.
func (state *skyState) behindText() float32 {
	return min(1, skyBehindText/max(state.middle(), 0.01))
}

// shade is how light a page of a light theme is with the sky on it. Dark drops would
// not show on a dark one.
func (state *skyState) shade(strength float32) float32 {
	return state.middle()*strength + 0.96*(1-strength)
}

// middle is how light the middle of the sky is.
func (state *skyState) middle() float32 {
	light := func(i int) float32 {
		c := state.tone.colors[i]
		return 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
	}
	flat := state.clouds.flat
	middle := (light(skyAir+1)+light(skyAir+2))/2*(1-flat) + light(skyCover+1)*flat
	middle += (light(skyCover+2) - middle) * 0.7 * state.clouds.fog
	return middle
}

func paintSky(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
	state, dark := now.choice.sky.state(), p.Theme().Dark
	if p.ReduceMotion() && now.choice.sky.hour == "" {
		// Nothing moves, but the day goes on.
		p.RepaintAfter(time.Minute)
	}
	pictured := skyPictured || currentPicture.Load() != nil
	if !pictured {
		dim := float32(1)
		if dark {
			dim = state.behindText()
		}
		if r != now.sheet && dark {
			dim, strength = min(dim, skyDimmed), skySolid*backdropThrough
			if now.seconds > 0 {
				strength *= float32(easeIn(now.seconds / sceneComesUp))
			}
		}
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			if shadersRun(p) {
				state.paint(p, r, now, strength, dim)
			} else {
				state.paintSimply(p, now.sheet, strength, dim)
			}
		})
	} else if !shadersRun(p) {
		// The picture was drawn as it is.
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			p.Fill(r, state.tone.color(skyMid).Alpha(0.4*state.tone.numbers[skyGraded]*state.wish.light*strength), 0)
		})
	}
	if wet := state.clouds.wet; wet > 0 {
		now.rainOver(p, r, dark || !pictured && state.shade(strength) < 0.5, wet*max(strength, 0.8*backdropThrough))
	}
	if snow := state.clouds.snow; snow > 0 && now.choice.snow != nil {
		now.snowOver(p, r, dark, snow*max(strength, 0.8*backdropThrough))
	}
}

func (state *skyState) paint(p *ui.Painter, r ui.Rect, now sceneMoment, strength, dim float32) {
	n, open := &state.tone.numbers, 1-state.clouds.flat
	var meteor [4]float32
	falls := float32(0)
	if now.seconds > 0 {
		meteor, falls = skyMeteor(now.run())
	}
	// The sun and the moon are not on a panel, where they would lie under the text.
	bodies := float32(0)
	if r == now.sheet {
		bodies = 1
	}
	skyShow().Draw(p, now.sheet, shader.Options{Uniforms: map[string]any{
		"Strength": strength, "Dim": dim, "Seconds": float32(math.Mod(now.run(), 2*86400)), "Aspect": now.sheet.W / now.sheet.H,
		"Air": state.tone.values(skyAir, 4), "Cover": state.tone.values(skyCover, 3), "Flat": state.clouds.flat, "Wet": state.clouds.wet, "Fog": state.clouds.fog,
		"Ray": state.tone.values(skyRay, 1), "Sun": []float32{n[skySunX], n[skySunY], n[skySunWide], n[skySunOn]},
		"Moon": []float32{state.moonX, state.moonY, state.moonOn * open}, "Stars": state.stars(), "Bodies": bodies,
		"Meteor": meteor[:], "Falls": falls, "Deep": n[skyDeep]}})
}

// paintSimply paints the air alone, where there is no GPU.
func (state *skyState) paintSimply(p *ui.Painter, sheet ui.Rect, strength, dim float32) {
	black := s.RGB(0, 0, 0)
	ink := func(i, cover int) s.Color {
		return state.tone.color(i).Mix(state.tone.color(cover), state.clouds.flat).Mix(black, 1-dim).Alpha(strength)
	}
	p.FillGradient(sheet, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ink(skyAir, skyCover), At: 0}, {Color: ink(skyAir+1, skyCover+1), At: 0.46}, {Color: ink(skyAir+2, skyCover+1), At: 0.8}, {Color: ink(skyAir+3, skyCover+2), At: 1}}}, 0)
}

// skyRainPace is the rain's own, as the sky has another speed.
var skyRainPace effectPace

// rainOver lets it rain as the user has the rain, of the same name as the effect,
// fall.
func (now sceneMoment) rainOver(p *ui.Painter, r ui.Rect, dark bool, strength float32) {
	ink := s.Hex("#a9bfe0").Alpha(min(0.68*strength, 1))
	if !dark {
		ink = s.Hex("#3f5f92").Alpha(0.6 * strength)
	}
	rain := rainMoment{sheet: now.sheet, seconds: now.seconds, look: currentRippleLook(), slant: float64(rainSlant()), floor: now.floor}
	rain.speed, rain.amount, rain.bounce = rainChoice()
	rain.speed *= skyRainPace.haste(now.seconds, rain.amount)
	if now.seconds > 0 {
		skyRainPace.follow(backdropClock.turn, now.seconds, rain.speed, 0)
		rain.pace = &skyRainPace
	}
	if rainMarks.of != rain {
		rainMarks.of, rainMarks.marks = rain, rain.layOut(rainMarks.marks[:0])
	}
	if rainLightning.Load() {
		drawLightning(p, dark, r, now.seconds, strength)
	}
	rain.drawCurtain(p, r, ink)
	drawMarks(p, r, rainMarks.marks, ink)
}

// skySnow is the snow of the sky: its own pace, as the sky has another speed, and the
// flakes of the moment last drawn.
var skySnow struct {
	pace    effectPace
	of      sceneMoment
	sprites []backdropSprite
}

// snowOver lets it snow as the user has the snow, of the same name as the effect, fall.
// It melts where it lands, as the weather changes too soon for it to pile up.
func (now sceneMoment) snowOver(p *ui.Painter, r ui.Rect, dark bool, strength float32) {
	snow := sceneMoment{choice: *now.choice.snow, sheet: now.sheet, seconds: now.seconds, floor: now.floor}
	if now.seconds > 0 {
		snow.choice.stormsAt(skySnow.pace.ease(backdropClock.turn, now.seconds, snow.choice.storm, stormRises))
		skySnow.pace.follow(backdropClock.turn, now.seconds, snow.choice.speed, 0)
		snow.pace, snow.ahead, snow.sway = &skySnow.pace, skySnow.pace.ahead, skySnow.pace.sway
	}
	if skySnow.of != snow {
		skySnow.of, skySnow.sprites = snow, layOutSnow(snow, skySnow.sprites[:0])
	}
	tints := snow.choice.scene.night
	if !dark {
		tints = snow.choice.scene.day
	}
	snow.drawStorm(p, r, tints[0], strength)
	drawSprites(p, r, skySnow.sprites, tints, strength)
}

var skyGradeShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Tones [4]vec4
var Graded float
var Toned float
var Keep float
var Low float
var Gloom float
var Wet float
var Fog float
var Seconds float
` + skyNoise + `
func fbm(p vec2) float {
	v := 0.0
	a := 0.5
	for i := 0; i < 6; i++ {
		v += a * noise(p)
		p = turn(p)*2.03 + 17
		a *= 0.5
	}
	return v / 0.984
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	k := image0Sample(q * image0Size())
	c := k.rgb / max(k.a, 0.004)
	gray := vec3(0.299, 0.587, 0.114)
	if Graded > 0 {
		l := dot(c, gray)
		tone := mix(mix(Tones[0].rgb, Tones[1].rgb, smoothstep(0, 0.55, l)), Tones[2].rgb, smoothstep(0.45, 1, l))
		high := smoothstep(0.52, 0.0, q.y)
		light := mix(mix(Tones[1].rgb, Tones[2].rgb, 0.35), Tones[3].rgb, high*0.85)
		tone = mix(tone, Tones[3].rgb*(0.30+0.95*l), high*0.85)
		// What color stays takes the light of the hour too.
		own := max(mix(vec3(l), c, Keep), 0) * light / max(dot(light, gray), 0.05) * dot(mix(Tones[2].rgb, Tones[3].rgb*1.35, high*0.7), gray)
		lit := mix(own*mix(0.62, 1.0, l), tone, Toned)
		if Low > 0 {
			d := (q - vec2(0.5, 0.58)) * vec2(1.0, 2.1)
			lit = 1 - (1-lit)*(1-vec3(1.0, 0.52, 0.20)*exp(-dot(d, d)/0.10)*Low)
			lit *= mix(1.0, 0.72, smoothstep(0.35, 0, q.y)*min(Low*2, 1))
		}
		c = mix(c, lit, Graded)
	}
	if Gloom > 0 {
		l := dot(c, gray)
		dull := mix(vec3(l), c, 0.52) * vec3(0.80, 0.86, 0.90)
		dull = mix(dull, vec3(0.46, 0.51, 0.54)*(0.25+0.9*l), 0.30)
		c = mix(c, dull, Gloom)
	}
	if Wet > 0 {
		m := fbm(vec2(q.x*2.6-Seconds*0.006, q.y*5.5)+4)
		bank := smoothstep(0.30, 0.62, q.y) * smoothstep(0.98, 0.64, q.y)
		c = mix(c, Tones[2].rgb*vec3(0.50, 0.56, 0.60)+c*0.18, Wet*(0.10+bank*(0.10+0.42*m)))
	}
	if Fog > 0 {
		m := noise(vec2(q.x*2.6-Seconds*0.010, q.y*5.5)+4)*0.65 + noise(vec2(q.x*5.7+Seconds*0.013, q.y*11)+9)*0.35
		c = mix(c, mix(vec3(0.60, 0.63, 0.66), Tones[2].rgb, 0.3)*mix(0.30, 1.0, dot(Tones[2].rgb, gray)), Fog*(0.18+0.55*smoothstep(0.10, 1.0, q.y+0.5*(m-0.5))))
	}
	c += (hash(dst.xy) - 0.5) / 128
	return vec4(clamp(c, 0, 1), 1) * (k.a * Strength)
}
`)
})

// skyGrades draws a picture of the user in the light of the hour and the weather, and
// reports whether it did.
func skyGrades(p *ui.Painter, picture *ui.Bitmap, box ui.Rect, strength float32) bool {
	choice := currentScene.Load()
	if choice == nil || choice.name != skyEffect || !backdropShows(p.Theme().Dark) || !shadersRun(p) {
		return false
	}
	state, light := choice.sky.state(), choice.sky.light
	n, clouds := &state.tone.numbers, &state.clouds
	skyGradeShader().Draw(p, box, shader.Options{Images: [4]*ui.Bitmap{picture}, Uniforms: map[string]any{
		"Strength": strength, "Tones": state.tone.values(skyDim, 4), "Graded": n[skyGraded] * light, "Toned": n[skyToned], "Keep": n[skyKeep],
		"Low": n[skyLow] * (1 - clouds.flat), "Gloom": clouds.gloom * light, "Wet": clouds.wet * light, "Fog": clouds.fog * light,
		"Seconds": float32(math.Mod(backdropClock.seconds*choice.speed, 2*86400))}})
	return true
}
