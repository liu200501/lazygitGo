package app

import (
	"math"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A sky behind the page: stars that twinkle and drift, or come toward the user, see
// effects/space. The
// workspace's panels carry the same stars, dimmed. It is one of the background
// effects, with those of rain.go and backdrop_scenes.go, any of which the user
// can choose for any theme. All rest when the desktop asks for less motion.

// backdropStars and backdropRain are the user's choice, set when the settings
// are loaded or changed; currentScene is any other. backdropLands is set for an
// effect that lands on the step.
var backdropStars, backdropRain, backdropLands atomic.Bool

// setBackdrop takes the background's choices from the settings.
func setBackdrop(settings appSettings) {
	backdropSettings = settings
	backdropStars.Store(settings.BackdropEffect == "stars")
	backdropRain.Store(settings.BackdropEffect == "rain")
	backdropRests.Store(settings.BackdropRests)
	backdropInLight.Store(settings.BackdropInLight)
	backdropPanelBits.Store(math.Float32bits(float32(normalizeHomePanelOpacity(settings.HomePanelOpacity))))
	backdropDayBits.Store(math.Float64bits(settings.BackdropTunes[settings.BackdropEffect].day(settings.BackdropEffect)))
	// Another effect plays from its beginning; another look of the same one goes
	// on. The fireworks have two shows, and so have the petals and the leaves, which
	// come down across the window or toward the user.
	show, tune := settings.BackdropEffect, settings.BackdropTunes[settings.BackdropEffect]
	if tune.Random {
		show += " by chance"
	}
	if scene := sceneFor(settings.BackdropEffect); scene != nil && scene.viewed && tune.Below {
		show += " from below"
	}
	if show != backdropShow {
		backdropShow = show
		backdropTurn.Add(1)
	}
	setScene(settings)
	endOtherEffectShown(settings.BackdropEffect)
	if settings.BackdropEffect != "stars" {
		spaceEffect().forget()
	}
	scene := currentScene.Load()
	backdropLands.Store(settings.BackdropEffect == "rain" || scene != nil && scene.scene.lands)
	rainLightning.Store(settings.RainLightning)
	way := starDirectionFor(settings.StarDirection)
	starWay.Store(&way)
	starFlies.Store(settings.StarFlight)
	starPaceBits.Store(math.Float64bits(normalizeStarSpeed(settings.StarSpeed)))
	rainSpeedBits.Store(math.Float64bits(normalizeRain(settings.RainSpeed, minRainSpeed, maxRainSpeed)))
	rainAmountBits.Store(math.Float64bits(normalizeRainAmount(settings.RainAmount)))
	rainBounceBits.Store(math.Float64bits(normalizeRainBounce(settings.RainBounce)))
	rainAngleChoice.Store(settings.RainAngle)
	look := rippleLookFor(settings)
	rippleChoice.Store(&look)
	backdropChoices.Add(1)
}

// backdropSettings are the settings last taken.
var backdropSettings appSettings

// backdropShow is the effect last set, and backdropTurn counts the times it was
// another than before, or the window was put away.
var (
	backdropShow string
	backdropTurn atomic.Int64
)

// backdropShows reports whether there is an effect to see in a dark or a light
// theme.
func backdropShows(dark bool) bool {
	return (dark || backdropInLight.Load()) && (backdropStars.Load() || backdropRain.Load() || currentScene.Load() != nil)
}

// backdropChoices counts the times the effect was set, for the parts that show
// it to be painted again: at rest nothing else would have them start.
var backdropChoices atomic.Int64

var starPaceBits atomic.Uint64

// starPace is the user's speed, the default until the settings are loaded.
func starPace() float64 {
	if bits := starPaceBits.Load(); bits != 0 {
		return math.Float64frombits(bits)
	}
	return defaultStarSpeed
}

// starDirection is a way for the sky to drift: x and y are the share of a
// star's speed along the window. Random has no way of its own: every star takes
// one and bends as it goes.
type starDirection struct {
	id, arrow, name string
	x, y            float64
	random          bool
}

// starDirections are in the order Settings lists them, round the compass.
var starDirections = []starDirection{
	{"up", "↑", "Drift up", 0, -1, false},
	{"up-right", "↗", "Drift up and right", 0.9, -0.45, false},
	{"right", "→", "Drift right", 1, 0, false},
	{"down-right", "↘", "Drift down and right", 0.9, 0.45, false},
	{"down", "↓", "Drift down", 0, 1, false},
	{"down-left", "↙", "Drift down and left", -0.9, 0.45, false},
	{"left", "←", "Drift left", -1, 0, false},
	{"up-left", "↖", "Drift up and left", -0.9, -0.45, false},
	{"random", "", "Random", 0, 0, true},
}

var defaultStarDirection = starDirections[5]

func starDirectionFor(id string) starDirection {
	for _, way := range starDirections {
		if way.id == id {
			return way
		}
	}
	return defaultStarDirection
}

var starWay atomic.Pointer[starDirection]

// starFlies is the user's choice to fly on and not to have the stars drift.
var starFlies atomic.Bool

func currentStarDirection() starDirection {
	if way := starWay.Load(); way != nil {
		return *way
	}
	return defaultStarDirection
}

const minStarSpeed, defaultStarSpeed, maxStarSpeed = 0.25, 3.0, 5.0

func normalizeStarSpeed(speed float64) float64 {
	if speed <= 0 || math.IsNaN(speed) {
		return defaultStarSpeed
	}
	return min(max(speed, minStarSpeed), maxStarSpeed)
}

var (
	spaceDark  = themeProfiles["Grok Dark"].build()
	spaceLight = themeProfiles["Grok Light"].build()
)

// spaceTheme reports whether t is one of the Grok palettes, whatever accent the
// user laid over it.
func spaceTheme(t *ui.Theme) bool {
	own := spaceLight
	if t.Dark {
		own = spaceDark
	}
	return t.Background == own.Background && t.Surface == own.Surface && t.Border == own.Border && t.Text == own.Text
}

// spaceSelection is what fills the chosen rows of a list in a Grok theme: a
// neutral gray at night, never the solid accent. Both carry the accent's white ink, which rows draw
// on a chosen one.
func spaceSelection(t *ui.Theme) s.Color {
	if t.Dark {
		return s.Hex("#2a2a2a")
	}
	// By day the chosen row keeps a soft wash of the accent.
	return t.Accent.Alpha(0.24).Over(t.Surface)
}

// spaceInk is what rows draw on spaceSelection, in place of the ink an accent
// would take.
func spaceInk(t *ui.Theme) s.Color {
	if t.Dark {
		return s.Hex("#e1e1e1")
	}
	return s.Hex("#262626")
}

// spaceButtonInk is what a Grok theme writes on a solid accent.
func spaceButtonInk(t *ui.Theme) s.Color {
	if t.Dark {
		return t.Background
	}
	return s.Hex("#ffffff")
}

// spaceButton is a Grok theme's main button: filled with the accent.
func spaceButton(t *ui.Theme) s.Attr {
	return s.Of(s.Background(t.Accent), s.BorderColor(t.Accent), s.TextColor(spaceButtonInk(t)),
		s.Hover(s.Background(t.Accent.Mix(t.Background, 0.12))))
}

// onColor fills whatever is chosen or switched on: a row, a toggle, a segment
// or a filter badge. It is the accent, except in a Grok theme, where all of
// them share the one quiet fill of a chosen row.
func onColor(t *ui.Theme) s.Color {
	if spaceTheme(t) {
		return spaceSelection(t)
	}
	return t.Accent
}

// onHover is onColor under the pointer.
func onHover(t *ui.Theme) s.Color {
	if spaceTheme(t) {
		return spaceSelection(t)
	}
	return t.AccentHover
}

// onFill is onColor for a style written with the Palette, inside a binding
// (s.Dynamic). Elsewhere use onBackground.
func onFill() s.Color {
	trackUI()
	if t := ui.Current().Theme(); spaceTheme(t) {
		return spaceSelection(t)
	}
	return s.Palette.Accent
}

// onFillHover is onFill under the pointer.
func onFillHover() s.Color {
	trackUI()
	if t := ui.Current().Theme(); spaceTheme(t) {
		return spaceSelection(t)
	}
	return s.Palette.AccentHover
}

// onBackground is onColor as an element's face, following the theme.
func onBackground() s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.Background(onColor(t)) })
}

// The step is the top of the bar along the window's foot: some of what falls
// lands on it, the rest goes by to the window's edge.
var backdropStep struct {
	y, left, right float32
	// at is the effect's own time, which rests when the effect does, and turn
	// the beginning it counts from.
	at   float64
	turn int64
	page *app
}

// backdropPage is the page the effect was last painted for, and how many times
// in a row. Not every page has a bar along its foot.
var backdropPage struct {
	app    *app
	paints int
}

// noteBackdropStep records where the bar it is drawn for begins.
func noteBackdropStep(p *ui.Painter, r ui.Rect) {
	// Its round corners have no edge to land on.
	const corner = 8
	backdropStep.y, backdropStep.left, backdropStep.right, backdropStep.at = r.Y, r.X+corner, r.X+r.W-corner, backdropClock.seconds
	backdropStep.turn, backdropStep.page = backdropClock.turn, backdropPage.app
	// A bar that does not change is not painted again unless it asks, and the
	// step it noted would lapse.
	if backdropLands.Load() && backdropShows(p.Theme().Dark) {
		backdropSeconds(p)
	}
}

// backdropFloor is what there is to land on besides the window's edge: the step
// while a page has drawn one, and its ends.
type backdropFloor struct {
	step           bool
	y, left, right float32
}

func floorNow(sheet ui.Rect, seconds float64) backdropFloor {
	top := backdropStep
	// The bar of a page that was left holds nothing up, nor does one from before
	// the effect began again, whose time is no measure for this one.
	if top.page != backdropPage.app && backdropPage.paints > 1 || top.turn != backdropClock.turn || seconds < top.at {
		return backdropFloor{}
	}
	if top.y <= sheet.Y || top.y >= sheet.Y+sheet.H || seconds-top.at >= 1 {
		return backdropFloor{}
	}
	return backdropFloor{true, top.y, top.left, top.right}
}

// under is where thing i lands: every other one on the step.
func (f backdropFloor) under(i int, sheet ui.Rect) (y float32, step bool) {
	if f.step && i%2 == 0 {
		return f.y, true
	}
	return sheet.Y + sheet.H, false
}

// backdropSheet is the window the effect fills, as it last found it. It is
// painted before the panels over it, so each window's panels read their own.
var backdropSheet ui.Rect

// backdropSheetOr is the window, or r before any has been painted.
func backdropSheetOr(r ui.Rect) ui.Rect {
	if backdropSheet.W <= 0 || backdropSheet.H <= 0 {
		return r
	}
	return backdropSheet
}

// backdropWaits is how often the effect looks, in a second, whether the first
// page is there.
const backdropWaits = 10

// backdropOpen is set once Home or the workspace that was open last shows. The
// effect plays from then on, and not while the app still opens.
var backdropOpen bool

// drawSpaceBackdrop paints the background effect over r, which is the page.
func (a *app) drawSpaceBackdrop(p *ui.Painter, r ui.Rect) {
	if a.state != stateLoading {
		backdropOpen = true
	}
	backdropSheet = r
	if backdropPage.app != a {
		backdropPage.app, backdropPage.paints = a, 0
		if backdropStep.page != a {
			// The page's own bar is painted after this. The next picture tells
			// whether it has one, also while the effect rests.
			p.AnimationFrame()
		}
	}
	backdropPage.paints++
	drawBackdrop(p, r, 1, backdropDay())
}

// drawSpaceCard lets the effect, and the Home image, show on a panel's own face,
// faint enough to sit under text.
func drawSpaceCard(p *ui.Painter, r ui.Rect) {
	if picture := currentPicture.Load(); picture != nil {
		drawPicture(p, r, backdropSheetOr(r), picture, picture.onPanel())
	}
	// A solid panel has nothing of the effect to paint.
	if through := 1 - math.Float32frombits(backdropPanelBits.Load()); through > 0 {
		backdropThrough = through
		defer func() { backdropThrough = 1 }()
		drawBackdrop(p, r, 0.6, 0.3)
	}
}

// backdropThrough is the share of its strength at which the effect shows, less than all
// of it while a panel that hides some of it paints.
var backdropThrough float32 = 1

// drawBackdrop paints the chosen effect, at the strength for night or day.
func drawBackdrop(p *ui.Painter, r ui.Rect, night, day float32) {
	dark := p.Theme().Dark
	if !backdropShows(dark) {
		return
	}
	if !backdropOpen {
		p.AnimationFrameRate(backdropWaits)
		return
	}
	scene := currentScene.Load()
	strength := night
	if !dark {
		strength = day
	}
	if scene != nil {
		drawScene(p, dark, r, scene, strength)
		return
	}
	if backdropRain.Load() {
		// Rain keeps more of its strength by day, being thin.
		strength = max(strength, rainDay)
		if !dark {
			strength = min(strength, backdropDay())
		}
		drawRain(p, dark, r, strength*backdropThrough)
		return
	}
	if !dark {
		strength = min(strength, backdropDay())
	}
	drawSpaceStars(p, r, strength*backdropThrough)
}

// backdropRate is how many pictures of an effect show in a second. It is kept
// in step with the display's own refreshes: a timer that falls between two of
// them would crowd out the frames of whatever the user is doing.
const backdropRate = 30

// backdropClock is the moment every panel shows, in seconds of the effect
// having run since it was chosen, and when it last moved. At zero an effect stands
// still, and shows the picture it has once it is well under way.
var backdropClock struct {
	seconds float64
	at      time.Time
	// since is when it went on after its last rest.
	since time.Time
	// turn is the backdropTurn it runs for.
	turn int64
}

// backdropRests is the user's choice to have the effect rest in a window that is
// not the active one.
var backdropRests atomic.Bool

// backdropInLight is the user's choice to have the effect in light themes too.
var backdropInLight atomic.Bool

// backdropPanelBits is how solid the panels of an open repository are over the effect:
// at zero they show it as strongly as text on them allows.
var backdropPanelBits atomic.Uint32

// backdropDayBits is how strongly the effect shows in a light theme. No panel shows
// more of it than the page.
var backdropDayBits atomic.Uint64

func backdropDay() float32 { return float32(math.Float64frombits(backdropDayBits.Load())) }

// backdropPaused is set while a window whose effect rests paints, and
// backdropAway while one that is not the active one does.
var backdropPaused, backdropAway bool

// backdropGap is the time without a picture that counts as a rest, and
// backdropEase how long the effect takes to its full speed after one: it would
// seem to jump if it went from standing still to that at once.
const backdropGap, backdropEase = 200 * time.Millisecond, 700 * time.Millisecond

// backdropScrolling is how long after the last scroll the effect goes on in
// every frame, which is longer than the pause between two of them.
const backdropScrolling = 400 * time.Millisecond

// backdropScrollsUntil is when the user no longer scrolls.
var backdropScrollsUntil time.Time

// smoothBackdrop has the effect move in every frame while the user scrolls in
// el. The window is drawn anew in each of them as it is, so that costs next to
// nothing, while an effect that moved in only some would seem to stutter beside
// what glides. A lower rate would also have the display refresh less often
// between two scrolls. It only listens: whatever takes the scroll still does.
func smoothBackdrop(el ui.Element) ui.Element {
	window := ui.Current()
	return el.OnScroll(safeEventBool(func(ui.ScrollEvent) bool {
		backdropScrollsUntil = window.Now().Add(backdropScrolling)
		return false
	}))
}

// withBackdrop has draw paint a part of the effect on el. Where
// the user chose so, the effect rests while the window is not the active one,
// on the picture it had, and goes on from there: each picture has the whole window shown anew, which costs far
// more than the effect does.
func withBackdrop(el ui.Element, draw func(p *ui.Painter, r ui.Rect)) ui.Element {
	active := ui.Current().WindowActive()
	el.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		backdropAway = !active.Peek()
		backdropPaused = backdropAway && backdropRests.Load()
		draw(p, r)
	}))
	shown := backdropChoices.Load()
	ui.Effect(func() {
		if active.Get() {
			el.Repaint()
		}
	})
	ui.Effect(func() {
		trackUI()
		if chosen := backdropChoices.Load(); chosen != shown {
			shown = chosen
			el.Repaint()
		}
	})
	return el
}

// backdropSeconds is the effect's clock, and asks for the next picture. It
// moves once for each picture, so that a panel painted alone in between still
// agrees with its neighbors. It stands at zero when the desktop asks for less
// motion.
func backdropSeconds(p *ui.Painter) float64 {
	if p.ReduceMotion() {
		return 0
	}
	clock := &backdropClock
	if turn := backdropTurn.Load(); clock.turn != turn {
		// It begins just after zero, at which it would stand under way, and
		// waits there if the window is not the active one.
		clock.turn, clock.at, clock.since = turn, p.Now(), time.Time{}
		clock.seconds = 1.0 / backdropRate
	}
	if backdropPaused {
		return clock.seconds
	}
	rate := float32(backdropRate)
	if choice := currentScene.Load(); choice != nil && choice.scene.rate > 0 {
		rate = choice.scene.rate
		if choice.scene.pace != nil {
			rate = choice.scene.pace()
		}
	}
	if backdropAway {
		// Still smooth: a slower rate shows, and more so as the user comes back.
		rate = min(rate, backdropRate)
	}
	now := p.Now()
	step := time.Duration(float32(time.Second) / rate)
	if now.Before(backdropScrollsUntil) {
		p.AnimationFrame()
		// No display shows frames closer than this: a panel painted again in
		// the same frame agrees with its neighbors.
		step = 2 * time.Millisecond
	} else {
		p.AnimationFrameRate(rate)
	}
	// After a rest, or in the window of another clock, it takes one step and
	// gathers speed from there.
	if since := now.Sub(clock.at); since >= step*3/4 || since < 0 {
		if since < 0 || since > max(4*step, backdropGap) {
			since, clock.since = step, now
		}
		pace := 1.0
		if gone := now.Sub(clock.since); gone >= 0 && gone < backdropEase {
			pace = easeIn(float64(gone+step) / float64(backdropEase+step))
		}
		clock.seconds, clock.at = clock.seconds+since.Seconds()*pace, now
	}
	return clock.seconds
}

// easeIn goes from 0 to 1 as x does, slowly at both ends.
func easeIn(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}
