package app

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The background effects besides stars and rain: snow, petals and leaves that
// fall, bubbles that rise, fireflies that wander, lanterns, an aurora, power lines, fireworks, an ink
// landscape and a medieval country. Where each thing is follows from its
// number and the time alone, so nothing is kept between pictures.

// backdropScene is what sets one of these effects apart.
type backdropScene struct {
	// windy scenes fall aslant, wind degrees until the user chooses.
	windy bool
	wind  float64
	// lands is set for what comes to rest on the bar at the window's foot.
	lands bool
	// settles is set where the user chooses how long that stays.
	settles bool
	// gathers is set where it piles up, as deep as the user chooses.
	gathers bool
	// shows is set where the user chooses between a program and chance.
	shows bool
	// calm, where set, reports that it must not run faster than usual.
	calm func() bool
	// fished is set where the user chooses how many boats there are.
	fished bool
	// rises is set where the user chooses which way.
	rises bool
	// treed is set where the user chooses on which side the tree stands.
	treed bool
	// viewed is set where the user chooses between a level view and one from below.
	viewed bool
	// faint scenes cover more of a panel, so they stay further behind its text.
	faint bool
	// rate is how many pictures show in a second, backdropRate when 0.
	rate float32
	// pace, where set, is the rate it needs for now.
	pace       func() float32
	night, day [4]s.Color
	// A scene is made of sprites, or paints itself.
	layOut func(now sceneMoment, sprites []backdropSprite) []backdropSprite
	paint  func(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32)
	// behind, where set, paints what stands behind the sprites.
	behind func(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32)
}

func sceneTints(a, b, c, d string) [4]s.Color {
	return [4]s.Color{s.Hex(a), s.Hex(b), s.Hex(c), s.Hex(d)}
}

var backdropScenes = map[string]*backdropScene{
	"snow": {windy: true, wind: 6, lands: true, gathers: true, layOut: layOutSnow,
		night: sceneTints("#ffffff", "#e6eefb", "#d3e0f5", "#ffffff"), day: sceneTints("#7f9cc4", "#8fa9cc", "#6d8cb8", "#8fa9cc")},
	"petals": {windy: true, wind: -40, treed: true, lands: true, settles: true, layOut: layOutPetals, behind: paintBlossoms,
		night: sceneTints("#ffc6d6", "#ffd6e2", "#ffb1c8", "#ffe6ee"), day: sceneTints("#f79bb8", "#f9aec6", "#f286a8", "#fabdd0")},
	"leaves": {windy: true, wind: -24, treed: true, viewed: true, lands: true, settles: true, layOut: layOutLeaves, behind: paintAutumn,
		night: sceneTints("#e0701f", "#c9441c", "#e6982c", "#ab2d1a"), day: sceneTints("#d9661c", "#c43f1a", "#e08f26", "#a02816")},
	"aurora": {faint: true, rate: auroraRate, paint: paintAurora,
		night: sceneTints("#5dffa0", "#2fe6b0", "#4a8cff", "#b45cff"), day: sceneTints("#1fbf78", "#22b5a0", "#5a86e8", "#a56be0")},
	"circuit": {faint: true, rate: circuitRate, paint: paintCircuit,
		night: sceneTints("#2fe0ff", "#8f7bff", "#ffffff", "#ffffff"), day: sceneTints("#0a94c4", "#6a55e0", "#123a6e", "#123a6e")},
	"fireworks": {faint: true, shows: true, paint: paintFireworks, night: fireworkNight, day: fireworkDay},
	"bubbles": {layOut: layOutBubbles,
		night: sceneTints("#cfe6ff", "#d9f3ff", "#e2dcff", "#d5fff4"), day: sceneTints("#4f86c0", "#4a9bb8", "#7a76c4", "#4aa091")},
	"lanterns": {rises: true, layOut: layOutLanterns,
		night: sceneTints("#ff9c40", "#ffb257", "#ff8136", "#ffc56c"), day: sceneTints("#e07a1c", "#e8912f", "#d8601a", "#eba83c")},
	// Far hills, near hills, the moon or by day the sun, and what moves among them.
	"ink": {faint: true, fished: true, rate: inkRate, paint: paintInk,
		night: sceneTints("#8ea6bd", "#c2d0dc", "#f4ebd2", "#dfe8f0"), day: sceneTints("#6c7d8c", "#2b3640", "#fab873", "#1f272e")},
	// Its colors are its own, mapDay and mapNight.
	"country": {faint: true, rate: countryRate, paint: paintCountry},
	// Its colors are its own, skyTones.
	skyEffect: {faint: true, lands: true, rate: skyRate, pace: skyPace, paint: paintSky},
	"fireflies": {layOut: layOutFireflies,
		night: sceneTints("#e8f26b", "#ffd96a", "#c6f07a", "#ffe9a0"), day: sceneTints("#c79a12", "#d08a1a", "#9aa61e", "#c9a02c")},
}

// knownBackdrop reports whether effect is one there is.
func knownBackdrop(effect string) bool {
	return effect == "stars" || effect == "rain" || backdropScenes[effect] != nil || strings.HasPrefix(effect, customBackdropPrefix)
}

// backdropTune is the user's speed, amount and wind for one scene. A zero, or a
// missing wind, is the default: 1, and the scene's own.
type backdropTune struct {
	Speed  float64  `json:"speed,omitempty"`
	Amount float64  `json:"amount,omitempty"`
	Wind   *float64 `json:"wind,omitempty"`
	// Lie is how many seconds what has landed stays, defaultLie when missing.
	Lie *float64 `json:"lie,omitempty"`
	// Deep is how high the snow piles up, in DIPs, defaultDeep when missing.
	Deep *float64 `json:"deep,omitempty"`
	// Random has fireworks come by chance and not in a program.
	Random bool `json:"random,omitempty"`
	// River has the fireworks seen across a river.
	River bool `json:"river,omitempty"`
	// Left has the tree stand on the left and not on the right.
	Left bool `json:"left,omitempty"`
	// Below has the leaves seen from below and not across the ground.
	Below bool `json:"below,omitempty"`
	// Boats is how many boats there are, inkBoatsUsual when missing.
	Boats *int `json:"boats,omitempty"`
	// Way is the id of the way lanterns rise, one of lanternWays, up when empty.
	Way string `json:"way,omitempty"`
	// Hour and Weather are what the sky stays at, "" for those of the moment. Place is
	// whose sun it follows, "" for one with this computer's time. Light is how much a
	// picture of the user takes on, all of it when missing.
	Hour    string   `json:"hour,omitempty"`
	Weather string   `json:"weather,omitempty"`
	Place   string   `json:"place,omitempty"`
	Light   *float64 `json:"light,omitempty"`
	// Day is how strongly the effect shows in a light theme, the usual of the effect
	// when missing. Every effect has it, those that are no scenes too.
	Day *float64 `json:"day,omitempty"`
}

const defaultLie, maxLie = 30.0, 120.0

func (tune backdropTune) lie() float64 {
	if tune.Lie == nil || math.IsNaN(*tune.Lie) {
		return defaultLie
	}
	return min(max(*tune.Lie, 0), maxLie)
}

// The least and the most an effect shows in a light theme, and how much it does until
// the user chooses: faint scenes and stars as on the first line, rain and the other
// scenes, which are thinner, more.
const (
	minDay, maxDay              = 0.1, 1.0
	faintDay, rainDay, sceneDay = 0.55, 0.8, 0.85
)

// day is how strongly the effect of the name shows in a light theme.
func (tune backdropTune) day(effect string) float64 {
	if tune.Day != nil && !math.IsNaN(*tune.Day) {
		return min(max(*tune.Day, minDay), maxDay)
	}
	if effect == "rain" {
		return rainDay
	}
	if scene := sceneFor(effect); scene != nil && !scene.faint {
		return sceneDay
	}
	return faintDay
}

const defaultDeep, maxDeep = 50.0, 80.0

func (tune backdropTune) deep() float64 {
	if tune.Deep == nil || math.IsNaN(*tune.Deep) {
		return defaultDeep
	}
	return min(max(*tune.Deep, 0), maxDeep)
}

const minTune, maxTune = 0.25, 3.0

func (tune backdropTune) speed() float64  { return normalizeRain(tune.Speed, minTune, maxTune) }
func (tune backdropTune) amount() float64 { return normalizeRain(tune.Amount, minTune, maxTune) }

// wind is the angle the scene falls at, in degrees, to the right when positive.
func (tune backdropTune) wind(scene *backdropScene) float64 {
	if tune.Wind == nil {
		if tune.Left {
			// Away from the tree.
			return -scene.wind
		}
		return scene.wind
	}
	return normalizeRainAngle(tune.Wind)
}

// sceneChoice is the scene the user chose and how, nil for none of these.
type sceneChoice struct {
	name          string
	scene         *backdropScene
	speed, amount float64
	slant         float64
	// storm is how much of a blizzard the snow is, 0 to 1.
	storm float64
	// lie is how long what has landed stays, in seconds.
	lie float64
	// deep is how high the snow piles up.
	deep float64
	// random has fireworks come by chance, and seed sets which there are.
	random bool
	seed   int
	// river has them rise from the far shore of a river.
	river bool
	// left has the tree stand on the left.
	left bool
	// below has the leaves seen from below and not across the ground.
	below bool
	// boats is how many boats there are.
	boats int
	// way is the way lanterns rise.
	way string
	// sky is what of the sky, and snow how it snows there.
	sky  skyWish
	snow *sceneChoice
}

var currentScene atomic.Pointer[sceneChoice]

func setScene(settings appSettings) {
	choice := sceneChoiceOf(settings, settings.BackdropEffect)
	if choice != nil && choice.name == skyEffect {
		choice.snow = sceneChoiceOf(settings, "snow")
		choice.snow.deep = 0
	}
	currentScene.Store(choice)
	// What another scene was painted with is not kept.
	if choice == nil || choice.name != "leaves" {
		autumnPictures.view, autumnPictures.bough = nil, nil
	}
	if choice == nil || choice.name != "petals" {
		blossomPicture.canvas = nil
	}
}

// sceneChoiceOf is the scene of the name as the user has it, nil where there is none.
func sceneChoiceOf(settings appSettings, name string) *sceneChoice {
	scene := sceneFor(name)
	if scene == nil {
		return nil
	}
	tune := settings.BackdropTunes[name]
	choice := &sceneChoice{name: name, scene: scene, speed: tune.speed(), amount: tune.amount(), lie: tune.lie(), deep: tune.deep(), random: tune.Random, river: tune.River, left: tune.Left, below: tune.Below, boats: tune.boats(), seed: fireworkSeed, way: tune.Way, sky: tune.sky()}
	if scene.windy {
		choice.slant = math.Tan(tune.wind(scene) * math.Pi / 180)
	}
	if name == "snow" {
		choice.storms(tune.snowAmount())
	}
	return choice
}

// sceneMoment is all that the look of a scene depends on.
type sceneMoment struct {
	choice  sceneChoice
	sheet   ui.Rect
	seconds float64
	floor   backdropFloor
	// fallen is the snow that has gathered at the foot and on the step.
	fallen [2]float64
	// ahead and sway are the effectPace's, and pace is that of its things, nil
	// where the speed has always been the same.
	ahead, sway float64
	pace        *effectPace
}

// run is how far the scene has run, in seconds at the usual speed.
func (now sceneMoment) run() float64 { return now.seconds*now.choice.speed + now.ahead }

// sceneSprites are the things of the moment last drawn, which every panel shows
// a part of.
var sceneSprites struct {
	of      sceneMoment
	sprites []backdropSprite
}

// sceneComesUp is how long a scene that paints itself takes to show in full.
const sceneComesUp = 3.5

// early reports whether a thing on its turn-th way set out before the scene
// began. It is left out, so that the scene starts empty and fills as one after
// the other sets out. A picture that stands still has them all.
func (now sceneMoment) early(turn int) bool { return turn == 0 && now.seconds > 0 }

// drawScene paints the part of the scene that shows in r.
func drawScene(p *ui.Painter, dark bool, r ui.Rect, choice *sceneChoice, strength float32) {
	seconds := backdropSeconds(p)
	sheet := backdropSheetOr(r)
	now := sceneMoment{choice: *choice, sheet: sheet, seconds: seconds}
	if choice.scene.calm != nil && choice.scene.calm() {
		now.choice.speed = min(now.choice.speed, 1)
	}
	if seconds > 0 {
		lead := 0.0
		if choice.scene.shows {
			lead = fireworkDark
		}
		if choice.scene.gathers {
			now.choice.stormsAt(backdropPace.ease(backdropClock.turn, seconds, choice.storm, stormRises))
		}
		backdropPace.follow(backdropClock.turn, seconds, now.choice.speed, lead)
		now.pace, now.ahead, now.sway = &backdropPace, backdropPace.ahead, backdropPace.sway
	}
	if choice.scene.lands {
		now.floor = floorNow(sheet, seconds)
	}
	if choice.scene.gathers {
		now.fallen = now.gatherSnow()
	}
	tints := choice.scene.night
	if !dark {
		tints = choice.scene.day
	}
	if choice.scene.faint {
		if r != sheet {
			strength = max(strength*0.75, 0.4)
		}
	} else {
		strength = max(strength, sceneDay)
	}
	if !dark {
		strength = min(strength, backdropDay())
	}
	if choice.scene.paint != nil {
		// The fireworks open on a dark sky; the others come up out of nothing.
		if !choice.scene.shows && seconds > 0 {
			strength *= float32(easeIn(seconds / sceneComesUp))
		}
		choice.scene.paint(p, r, now, tints, strength)
		return
	}
	if sceneSprites.of != now {
		sceneSprites.of, sceneSprites.sprites = now, choice.scene.layOut(now, sceneSprites.sprites[:0])
	}
	if choice.scene.behind != nil {
		up := float32(1)
		if seconds > 0 {
			up = float32(easeIn(seconds / sceneComesUp))
		}
		choice.scene.behind(p, r, now, tints, strength*up)
	}
	now.drawStorm(p, r, tints[0], strength)
	drawSprites(p, r, sceneSprites.sprites, tints, strength)
}

// shadersRun reports whether p draws shaders on a GPU, which they are made for. It
// is a variable for tests to see them without one.
var shadersRun = (*ui.Painter).Accelerated

// perArea is how many things the scene has when each takes area square DIPs.
func (now sceneMoment) perArea(area float64) int {
	return int(float64(now.sheet.W) * float64(now.sheet.H) / area * now.choice.amount)
}

// sceneFall is something on its way down, or at rest where it landed.
type sceneFall struct {
	x, y float64
	// aloft is how long it has fallen, and rest how long it has lain, negative
	// before. above is the height still to fall.
	aloft, rest, above float64
	// swing is the time by which it swings, and early is set where it set out
	// before the scene began, or before it was there.
	swing float64
	turn  int
	step  bool
	early bool
}

// sceneAbove is how far over the window things set out, in DIPs.
const sceneAbove = 16

// fall is thing i of a scene that comes down at speed DIPs a second and lies
// for lie seconds, before it falls again in another place. swing is how far it
// swings to each side, and beat how fast. gust is how far gusts carry it.
func (now sceneMoment) fall(i int, speed, lie, swing, beat, gust float64) sceneFall {
	floor, step := now.floor.under(i, now.sheet)
	height := float64(floor-now.sheet.Y) + sceneAbove
	speed *= now.choice.speed
	at, turn, swing, early := now.pace.phase(i, now.seconds, now.choice.speed, height/speed, lie)
	f := sceneFall{aloft: min(at, height/speed), rest: at - height/speed, swing: swing, turn: turn, step: step, early: early}
	fell := f.aloft * speed
	f.above = height - fell
	width := float64(now.sheet.W)
	if gust != 0 {
		// What lies on the ground stays there.
		gust *= blows(now.seconds*math.Sqrt(now.choice.speed)+now.sway-0.002*fell) * min(f.above/200, 1)
	}
	f.x = now.pace.carried(i, turn, now.choice.slant, func(slant float64) float64 {
		drift := height * slant
		return float64(now.sheet.X) + rainNoise(i, 5+turn)*(width+math.Abs(drift)) - max(drift, 0) + (fell+gust)*slant
	}) +
		swing*math.Sin(beat*f.swing+2*math.Pi*rainNoise(i, 8))
	f.y = float64(now.sheet.Y) - sceneAbove + fell
	return f
}

// lies reports whether there is a floor under what has landed.
func (now sceneMoment) lies(f sceneFall) bool {
	return !f.step || float32(f.x) >= now.floor.left && float32(f.x) <= now.floor.right
}

// snowMelts is how long a flake is still to be seen where it landed, in seconds.
const snowMelts = 0.7

// snowDepths are the layers snow falls in, from far to near: a fine haze that hardly
// sways, the flakes in focus, and a few close by, which pass fast, wide and blurred.
var snowDepths = [3]struct{ size, speed, alpha, swing [2]float64 }{
	{size: [2]float64{1, 1.6}, speed: [2]float64{18, 27}, alpha: [2]float64{0.42, 0.65}, swing: [2]float64{1.5, 4}},
	{size: [2]float64{2.1, 3.5}, speed: [2]float64{42, 62}, alpha: [2]float64{0.75, 0.95}, swing: [2]float64{8, 15}},
	{size: [2]float64{7, 12}, speed: [2]float64{100, 135}, alpha: [2]float64{0.34, 0.26}, swing: [2]float64{24, 40}},
}

// snowflake is how near flake i is, and how fast it falls.
func snowflake(i int) (near sceneDepth, speed float64) {
	near = depthOf(i, 0.62, 0.35)
	return near, near.of(snowDepths[near.layer].speed)
}

// sceneDepth is how near a thing is: in which layer, 0 the farthest and 2 the nearest,
// and how far on in it, from 0 to 1. All that tells the eye of its distance comes from
// it alone. Were each left to chance, a thing would be near by one and far by another,
// and all of them would seem to lie in one plane.
type sceneDepth struct {
	layer int
	in    float64
}

// depthOf is that of thing i, where so large shares are far and in the middle.
func depthOf(i int, far, middle float64) sceneDepth {
	at := rainNoise(i, 1)
	switch {
	case at < far:
		return sceneDepth{0, at / far}
	case at < far+middle:
		return sceneDepth{1, (at - far) / middle}
	}
	return sceneDepth{2, (at - far - middle) / (1 - far - middle)}
}

// of is what lies so far between the first, for the farthest of a layer, and the last.
func (d sceneDepth) of(span [2]float64) float64 { return span[0] + (span[1]-span[0])*d.in }

// snowFlakes is how many flakes there are.
func (now sceneMoment) snowFlakes() int { return now.perArea(1700) }

// snowPerFlake is how much a flake that lands on each DIP of the way would add, in
// DIPs. At the usual speed and amount, a minute brings some ten.
const snowPerFlake = 8.8

// snowfall is how high the snow would lie at the window's foot and on the step by
// now, if it had always fallen as it does: what each flake has brought, from its
// first landing on.
func (now sceneMoment) snowfall() (fallen [2]float64) {
	for i := range now.snowFlakes() {
		_, speed := snowflake(i)
		floor, step := now.floor.under(i, now.sheet)
		down := (float64(floor-now.sheet.Y) + sceneAbove) / (speed * now.choice.speed)
		cycle := down + snowMelts
		// Its first fall is the one that sets out after the scene began (fall).
		if since := now.seconds - cycle*(1-rainNoise(i, 4)) - down; since > 0 {
			at := 0
			if step {
				at = 1
			}
			fallen[at] += since / cycle
		}
	}
	for at := range fallen {
		fallen[at] *= snowPerFlake / float64(now.sheet.W)
		if now.floor.step {
			// Each has half of the flakes.
			fallen[at] *= 2
		}
	}
	return fallen
}

// snowLies is the snow that has gathered since the scene began, at the window's
// foot and on the step. It is added up, for another speed or amount to change what
// comes and not what lies there.
var snowLies struct {
	turn    int64
	seconds float64
	fallen  [2]float64
}

func (now sceneMoment) gatherSnow() [2]float64 {
	lies := &snowLies
	if turn := backdropClock.turn; lies.turn != turn || now.seconds < lies.seconds {
		lies.turn, lies.seconds, lies.fallen = turn, 0, [2]float64{}
	}
	if now.seconds > lies.seconds {
		before := now
		before.seconds = lies.seconds
		was, is := before.snowfall(), now.snowfall()
		for at := range is {
			lies.fallen[at] += max(is[at]-was[at], 0)
		}
		lies.seconds = now.seconds
	}
	return lies.fallen
}

// snowDeep is how high snow lies of which so much has fallen: all of it, until it
// comes near the depth the user chose.
func (now sceneMoment) snowDeep(fallen float64) float64 {
	const free = 0.7
	most := now.choice.deep
	if now.seconds == 0 || most <= 0 {
		return most
	}
	if share := fallen / most; share > free {
		return most * (1 - (1-free)*math.Exp(-(share-free)/(1-free)))
	}
	return fallen
}

func layOutSnow(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	// Under the bar at the foot, whose text it would hide, there is only a
	// little.
	bankAt := func(y float32, deep float64) backdropSprite {
		// The first of it is a mere dusting.
		return backdropSprite{kind: spriteBank, x: now.sheet.X, y: y, size: float32(deep), angle: now.sheet.W, alpha: float32(0.9 * min(deep/5, 1)), tint: 1, soft: now.stormWind(), squash: now.stormGusts()}
	}
	foot := bankAt(now.sheet.Y+now.sheet.H, now.snowDeep(now.fallen[0]))
	var ledge backdropSprite
	if now.floor.step {
		foot.size = min(foot.size, 4)
		ledge = bankAt(now.floor.y+1, now.snowDeep(now.fallen[1]))
	}
	count := now.snowFlakes()
	for i := range now.pace.count(count) {
		near, speed := snowflake(i)
		look := snowDepths[near.layer]
		f := now.fall(i, speed, snowMelts, near.of(look.swing), 0.5+0.9*rainNoise(i, 6), 0)
		// More of them come from above the window, and those that are too many land first.
		if now.pace.left(i, count, f.turn) || f.early {
			continue
		}
		alpha, soft := near.of(look.alpha), float32(0)
		if near.layer == 2 {
			soft = 1
		}
		if f.rest > 0 {
			// One close by falls past the floor, and not on it.
			if !now.lies(f) || near.layer == 2 {
				continue
			}
			alpha *= 1 - f.rest/snowMelts
		}
		// It is lost in the snow that lies there already.
		bank := foot
		if f.step {
			bank = ledge
		}
		if sunk := float32(f.y) - bank.y + bank.top(float32(f.x)); bank.size > 0 && sunk > 0 {
			if alpha *= 1 - float64(sunk)/4; alpha <= 0 {
				continue
			}
		}
		sprites = append(sprites, backdropSprite{kind: spriteFlake, x: float32(f.x), y: float32(f.y), size: float32(near.of(look.size)), alpha: float32(alpha), tint: i % 4, soft: soft})
	}
	for _, bank := range [...]backdropSprite{foot, ledge} {
		if bank.size > 0 {
			sprites = append(sprites, bank)
		}
	}
	return sprites
}

func layOutPetals(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	return now.flutter(now.shed(sprites), spritePetal, 4800, &petalDepths)
}

// flutterDepths are the layers petals or leaves fall in, from far to near. gust is how far
// the wind that comes and goes carries them, in a wind at 45 degrees.
type flutterDepths [3]struct{ size, speed, alpha, swing, gust [2]float64 }

var petalDepths = flutterDepths{
	{size: [2]float64{2.8, 4.2}, speed: [2]float64{26, 36}, alpha: [2]float64{0.42, 0.62}, swing: [2]float64{4, 8}, gust: [2]float64{20, 29}},
	{size: [2]float64{6, 9}, speed: [2]float64{54, 74}, alpha: [2]float64{0.85, 0.98}, swing: [2]float64{12, 22}, gust: [2]float64{43, 60}},
	{size: [2]float64{10, 11.8}, speed: [2]float64{98, 122}, alpha: [2]float64{0.9, 0.98}, swing: [2]float64{24, 38}, gust: [2]float64{78, 98}},
}

// blows is how far the gusts have carried things ahead of an even wind at a time, or
// left them behind it, from about -1 to 1. It never changes by more than 1 in a second:
// a gust quickens what falls and a lull holds it up, but nothing goes against the wind.
func blows(time float64) float64 {
	return 0.68*math.Sin(0.6*time) + 0.3*math.Sin(1.7*time+1)
}

// maxFlutter bounds how many petals or leaves there are, on the ground and off.
const maxFlutter = 3000

// flutter lays out petals or leaves, which tumble down swinging from side to
// side and lie a while where they land. One is in the air for each area square
// DIPs, however many lie on the ground.
func (now sceneMoment) flutter(sprites []backdropSprite, kind spriteKind, area float64, depths *flutterDepths) []backdropSprite {
	const fade = 2.5
	lie := now.choice.lie + fade
	aloft := float64(now.sheet.H) / (50 * now.choice.speed)
	count := min(int(float64(now.perArea(area))*(aloft+lie)/aloft), maxFlutter)
	for i := range now.pace.count(count) {
		beat := 0.7 + 0.6*rainNoise(i, 6)
		depth := depthOf(i, 0.52, 0.41)
		look := depths[depth.layer]
		// One close by falls past the floor.
		passes, lies := depth.layer == 2, lie
		if passes {
			lies = 0.1
		}
		f := now.fall(i, depth.of(look.speed), lies, depth.of(look.swing), beat, depth.of(look.gust))
		if now.pace.left(i, count, f.turn) || f.early {
			continue
		}
		phase := 2 * math.Pi * rainNoise(i, 8)
		// It leans into its swing, turns slowly round and shows now its face
		// and now its edge.
		angle := 0.8*math.Cos(beat*f.swing+phase) + (0.5+0.7*rainNoise(i, 9))*f.swing*math.Copysign(1, rainNoise(i, 10)-0.5)
		face := 0.3 + 0.7*math.Abs(math.Cos((0.9+rainNoise(i, 11))*f.swing+phase))
		size, alpha := depth.of(look.size), depth.of(look.alpha)
		// Near the floor it settles flat.
		if settle := 1 - f.above/36; settle > 0 && !passes {
			level := math.Round(angle/math.Pi) * math.Pi
			angle += (level - angle) * settle
			face += (0.34 - face) * settle
		}
		shape := kind
		if kind == spritePetal && i%13 == 4 && !passes {
			// A whole flower now and then.
			shape, size, face = spriteBlossom, 1.3*size, max(face, 0.42)
		}
		if f.rest > 0 {
			if passes || !now.lies(f) {
				continue
			}
			alpha *= min(1, (lie-f.rest)/fade)
			// Those on the ground lie each its own way, some on others.
			angle += (rainNoise(i, 14+f.turn) - 0.5) * 0.7 * min(f.rest*3, 1)
			f.y -= 2.5 * rainNoise(i, 15+f.turn) * min(f.rest*3, 1)
		}
		sprite := backdropSprite{kind: shape, x: float32(f.x), y: float32(f.y) - 1, size: float32(size),
			angle: float32(math.Mod(angle, 2*math.Pi)), squash: float32(face), alpha: float32(alpha), tint: i % 4}
		if kind == spriteLeaf {
			sprite.soft, sprite.own = leafShape(i), i
		}
		sprites = append(sprites, sprite)
	}
	slices.SortStableFunc(sprites, func(a, b backdropSprite) int { return cmp.Compare(a.size, b.size) })
	return sprites
}

func layOutBubbles(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	const pop = 0.22
	count := now.perArea(24000)
	for i := range now.pace.count(count) {
		big := rainNoise(i, 1)
		big *= big
		size := 2.4 + 7.5*big
		speed := (20 + 26*big + 8*rainNoise(i, 2)) * now.choice.speed
		// Each rises to a height of its own and bursts there.
		tall := float64(now.sheet.H) * (0.35 + 0.6*rainNoise(i, 3))
		at, turn, swing, early := now.pace.phase(i, now.seconds, now.choice.speed, tall/speed, pop+1.5*rainNoise(i, 7))
		if now.pace.left(i, count, turn) || early {
			continue
		}
		aloft := min(at, tall/speed)
		x := float64(now.sheet.X) + rainNoise(i, 20+turn)*float64(now.sheet.W) +
			(4+7*rainNoise(i, 5))*math.Sin((0.9+0.8*rainNoise(i, 6))*swing+2*math.Pi*rainNoise(i, 8))
		y := float64(now.sheet.Y+now.sheet.H) + size - aloft*speed
		// It swells as it comes up, and fades in from the foot.
		size *= 0.7 + 0.3*aloft*speed/tall
		alpha, whole := (0.4+0.3*rainNoise(i, 9))*min(1, aloft*speed/40), float32(1)
		if burst := (at - tall/speed) / pop; burst > 0 {
			if burst >= 1 {
				continue
			}
			size *= 1 + 0.5*burst
			alpha *= 1 - burst
			whole = 0
		}
		sprites = append(sprites, backdropSprite{kind: spriteBubble, x: float32(x), y: float32(y), size: float32(size), squash: whole, alpha: float32(alpha), tint: i % 4})
	}
	return sprites
}

func layOutFireflies(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	t := now.run()
	for i := range now.perArea(20000) {
		wave := func(k int, slow, fast float64) float64 {
			return math.Sin((slow+(fast-slow)*rainNoise(i, k))*t + 2*math.Pi*rainNoise(i, k+1))
		}
		// Slow loops with quicker ones on them never quite repeat.
		x := float64(now.sheet.X) + rainNoise(i, 1)*float64(now.sheet.W) + 90*wave(10, 0.05, 0.12) + 34*wave(12, 0.2, 0.45) + 7*wave(14, 0.9, 1.6)
		y := float64(now.sheet.Y) + rainNoise(i, 2)*float64(now.sheet.H) + 60*wave(16, 0.05, 0.12) + 26*wave(18, 0.2, 0.45) + 6*wave(20, 0.9, 1.6)
		// It lights up for a while and goes nearly dark for longer.
		lit := max(wave(22, 0.5, 1.1), 0)
		// They come one by one.
		shown := 1.0
		if now.seconds > 0 {
			if shown = easeIn((now.seconds - 18*rainNoise(i, 4)) / 2); shown == 0 {
				continue
			}
		}
		sprites = append(sprites, backdropSprite{kind: spriteGlow, x: float32(x), y: float32(y), size: float32(1.8 + 1.1*rainNoise(i, 3)),
			alpha: float32((0.1 + 0.85*lit) * shown), tint: i % 4})
	}
	return sprites
}

// nearLanterns is how many of the first are near enough to be seen well.
const nearLanterns = 5

// lanternDepths are the layers lanterns rise in, from far to near. sway is how far each
// swings on its own, and wind how far the wind takes it.
var lanternDepths = [3]struct{ size, pace, alpha, sway, wind [2]float64 }{
	{size: [2]float64{2.4, 4.2}, pace: [2]float64{9, 12}, alpha: [2]float64{0.42, 0.62}, sway: [2]float64{1.5, 3}, wind: [2]float64{10, 16}},
	{size: [2]float64{7, 12.5}, pace: [2]float64{15, 22}, alpha: [2]float64{0.8, 0.94}, sway: [2]float64{6, 10}, wind: [2]float64{34, 50}},
	{size: [2]float64{14.5, 17.5}, pace: [2]float64{27, 30}, alpha: [2]float64{0.92, 0.96}, sway: [2]float64{14, 20}, wind: [2]float64{70, 90}},
}

// lanternSetsOut is when lantern i first sets out, in seconds: the second a while
// after the first, some ten within half a minute, and then more and more of them.
func lanternSetsOut(i int) float64 {
	const slow, soon = 11.0, 0.5
	root := math.Sqrt(float64(i) + soon)
	apart := slow / 2 / root
	if i == 0 {
		return 0.2
	}
	return slow*(root-math.Sqrt(soon)) + 0.7*apart*(rainNoise(i, 4)-0.5)
}

// lanternWays are the ids of the starDirections lanterns can rise in.
var lanternWays = [...]string{"up-left", "up", "up-right", "random"}

// lanternWay is that of these which a setting stands for.
func lanternWay(id string) string {
	if slices.Contains(lanternWays[:], id) {
		return id
	}
	return "up"
}

// lanternLean is how far to the right a lantern goes for each DIP it rises, by
// when it sets out. At random the wind turns now and then, slowly.
func (now sceneMoment) lanternLean(setsOut float64) float64 {
	const lean, turns = 0.75, 50.0
	switch lanternWay(now.choice.way) {
	case "up-right":
		return lean
	case "up-left":
		return -lean
	case "random":
		turn := math.Floor(setsOut / turns)
		wind := func(turn float64) float64 { return 2*rainNoise(int(turn)+now.choice.seed, 700) - 1 }
		before, after := wind(turn), wind(turn+1)
		return lean * (before + (after-before)*easeIn((setsOut/turns-turn)*2-1))
	}
	return 0
}

// layOutLanterns has paper lanterns rise from below the window and shrink away
// into the sky: at first one, then another, then more and more. All of them lean with the same slow wind.
func layOutLanterns(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	t := now.run()
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	want := now.perArea(15000)
	for i := range now.pace.lanterns(want) {
		// Most are far off: small, dim and slow.
		near := depthOf(i, 0.66, 0.295)
		if i < nearLanterns {
			// The first are near enough to be seen.
			near = sceneDepth{1, 0.9 - 0.2*float64(i)}
		}
		look := lanternDepths[near.layer]
		size, pace := near.of(look.size), near.of(look.pace)
		// Its flame is the first of it to be hidden, and its glow the last.
		below := 2.6 * size
		cycle := (h + 2*below) / pace
		at := cycle * rainNoise(i, 4)
		if now.seconds > 0 {
			at = t - now.pace.setsOut(i, t)
		}
		turn := int(math.Floor(at / cycle))
		if now.pace.lanternGone(i, want, turn) || turn < 0 {
			continue
		}
		up := at/cycle - float64(turn)
		beat, phase := 0.25+0.2*rainNoise(i, 6), 2*math.Pi*rainNoise(i, 8)
		wind := math.Sin(0.06*t + 1.3*up)
		// One that is under way keeps to the way it set out on. They set out from
		// further upwind too, for the sky to be as full on that side.
		lean := now.pace.lean(i, turn, func() float64 { return now.lanternLean(t - up*cycle) })
		drift := lean * (h + 2*below)
		x := float64(now.sheet.X) + (rainNoise(i, 20+turn)*1.1-0.05)*(w+math.Abs(drift)) - max(drift, 0) + up*drift + near.of(look.wind)*wind + near.of(look.sway)*math.Sin(beat*t+phase)
		y := float64(now.sheet.Y) + h + below - up*(h+2*below)
		flame := 0.9 + 0.06*math.Sin(5.1*t+phase) + 0.04*math.Sin(11.3*t+3*phase)
		sprites = append(sprites, backdropSprite{kind: spriteLantern, x: float32(x), y: float32(y), size: float32(size * (1.12 - 0.3*up)),
			angle: float32(0.2*lean + 0.05*wind + 0.09*math.Cos(beat*t+phase)), squash: float32(flame),
			alpha: float32(near.of(look.alpha) * (1 - 0.4*up)), tint: i % 4})
	}
	// The near ones hang in front.
	slices.SortStableFunc(sprites, func(a, b backdropSprite) int { return cmp.Compare(a.size, b.size) })
	return sprites
}

// Lightning far off lights up the clouds now and then: at most once in each
// lightningEvery seconds.
const lightningEvery = 16.0

var rainLightning atomic.Bool

// lightningAt is how bright the sky is from it, from 0 to 1, at a moment. It
// swells and dies down twice, slower than a flash that could harm anyone.
func lightningAt(seconds float64) float64 {
	turn := int(seconds / lightningEvery)
	if seconds == 0 || rainNoise(turn, 201) > 0.8 {
		return 0
	}
	at := seconds - float64(turn)*lightningEvery - rainNoise(turn, 200)*(lightningEvery-2)
	swell := func(from, long, bright float64) float64 {
		if at <= from || at >= from+long {
			return 0
		}
		gone := (at - from) / long
		return bright * math.Sin(math.Pi*math.Sqrt(gone))
	}
	return max(swell(0, 0.45, 0.6), swell(0.5, 1.2, 1)) * (0.5 + 0.5*rainNoise(turn, 202))
}

// panelRadius keeps the light on r within its round corners, when it is a panel
// and not the whole sheet.
func panelRadius(p *ui.Painter, r, sheet ui.Rect) float32 {
	if r == sheet {
		return 0
	}
	return chromeRadius(p.Theme().Radius + 4)
}

// drawLightning lights r as part of the whole window's sky, brightest at the
// top.
func drawLightning(p *ui.Painter, dark bool, r ui.Rect, seconds float64, strength float32) {
	// No storm before it rains.
	bright := lightningAt(seconds) * easeIn(seconds-rainSetsIn)
	if bright < 0.01 {
		return
	}
	ink, most := s.Hex("#c9d8ff"), 0.13
	if !dark {
		ink, most = s.Hex("#5a78b8"), 0.1
	}
	sheet := backdropSheetOr(r)
	fade := sheet.H * 0.85
	light := func(y float32) float32 {
		return float32(bright*most) * strength * max(1-(y-sheet.Y)/fade, 0)
	}
	if light(r.Y) <= 0 {
		return
	}
	end := min((sheet.Y+fade-r.Y)/r.H, 1)
	p.FillGradient(r, ui.LinearGradient{From: ink.Alpha(light(r.Y)), To: ink.Alpha(light(r.Y + r.H)), Angle: 180, Start: 0, End: end}, panelRadius(p, r, sheet))
}
