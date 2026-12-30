package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"image"
	"math"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/space"
	"github.com/FleetingEcho/lazygitGo/internal/script"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A background effect of the other kind: code in Go that draws shapes, figures and
// pictures, as the app's own scenes do. It imports the package draw (scriptDraw), by
// which it is told from a shader, and has a function func Effect(c *draw.Canvas).
//
// Nothing of it is compiled to machine code. The package script runs it step by
// step: it has no files, no network and no other part of the app, only so many steps
// and so much memory for a picture, and it runs away from the window's goroutine,
// which waits for it only for a moment. What it asks for is recorded, and drawn here.

const (
	// maxScriptSource is how long its code may be, in bytes.
	maxScriptSource = 256 << 10
	// scriptWait is how long the window waits for a picture, showing the last one
	// after that.
	scriptWait = 12 * time.Millisecond
	// scriptLeastRate and backdropRate are how often it may have itself drawn.
	scriptLeastRate = 5
)

var (
	// scriptStartLimits are for setting the program's variables, scriptPictureLimits
	// for a picture that is painted once, and scriptFrameLimits for each of the others.
	scriptStartLimits   = script.Limits{Steps: 20_000_000, Memory: 64 << 20}
	scriptPictureLimits = script.Limits{Steps: 60_000_000, Memory: 512 << 20}
	scriptFrameLimits   = script.Limits{Steps: 1_000_000, Memory: 16 << 20}
)

// scriptShade is a shader of the code.
type scriptShade struct {
	code   string
	line   int
	cost   int
	shader *shader.Shader
	// strength is set where it can be shown more faintly.
	strength bool
}

// scriptPicture is a picture that is kept.
type scriptPicture struct {
	w, h  int
	paint script.Func
	// It is on a canvas if a shader has part in it, or else bitmap.
	canvas *ui.Canvas
	bitmap *ui.Bitmap
}

// scriptProgram is the program of such an effect.
type scriptProgram struct {
	machine *script.Machine
	host    *scriptHost
	// native draws an effect of the app's own, which has no machine.
	native func(now scriptMoment, c *draw.Canvas)
	// rate is how many pictures it shows in a second.
	rate float32
	// steps are what a picture of it took at most.
	steps int64

	// The rest is for the window's goroutine. looks is how the pictures are, once
	// painted, and shown what frame shows.
	painted bool
	looks   scriptTheme
	shown   scriptMoment
	frame   *scriptList
	// soft is the frame where the window is so large that its shapes would take too
	// much memory at its full sharpness, of the moment softOf.
	soft   *ui.Canvas
	softOf scriptMoment
	// spare is a list whose memory the next one takes.
	spare *scriptList
	job   *scriptJob
}

// scriptTheme is what the pictures depend on.
type scriptTheme struct {
	dark, gpu bool
	accent    [4]uint8
}

// scriptMoment is what a picture of the window depends on.
type scriptMoment struct {
	scriptTheme
	seconds, amount float64
	w, h            float32
	seed            int
	resting         bool
	// space is what the user chose for that effect.
	space space.Choice
	// rise is what the lanterns go by.
	rise lanternRise
}

// scriptJob is the program at work, away from the window's goroutine.
type scriptJob struct {
	done chan struct{}
	err  error
	// pictures are lists of the pictures in the theme of now, or frame one of the
	// window at now.
	now      scriptMoment
	pictures []*scriptList
	bitmaps  []*ui.Bitmap
	frame    *scriptList
}

// isScript tells the code of a drawn effect from a shader.
func isScript(source string) bool {
	if !strings.Contains(source, `"draw"`) {
		return false
	}
	file, _ := parser.ParseFile(token.NewFileSet(), "", source, parser.ImportsOnly)
	if file == nil {
		return false
	}
	for _, used := range file.Imports {
		if path, _ := strconv.Unquote(used.Path.Value); path == "draw" {
			return true
		}
	}
	return false
}

// scriptError puts an error of the program in the user's language.
func scriptError(err error) error {
	var known *script.Error
	if !errors.As(err, &known) {
		return err
	}
	text := known.Text
	if !known.Checker {
		text = trf(text, known.Args...)
	}
	return &effectError{line: known.Line, text: text}
}

// readScript checks a drawn effect's code and starts its program, whose shaders are
// not compiled yet. It ends early when ctx does.
func readScript(ctx context.Context, source string) (*scriptProgram, error) {
	if len(source) > maxScriptSource {
		return nil, &effectError{text: tr("The code is too long")}
	}
	m, err := script.Compile(source, scriptPackages)
	if err != nil {
		return nil, scriptError(err)
	}
	if !m.Takes("Effect", "*draw.Canvas") {
		return nil, &effectError{text: tr("It needs a function func Effect(c *draw.Canvas)")}
	}
	e := &scriptProgram{machine: m, rate: backdropRate, host: &scriptHost{shades: map[string]*scriptShade{}}}
	m.Host, e.host.machine = e.host, m
	if rate, ok := m.Number("Rate"); ok {
		e.rate = float32(min(max(rate, scriptLeastRate), backdropRate))
	}
	for _, code := range m.Fixed {
		if e.host.shades[code.Text] != nil {
			continue
		}
		shade, err := readScriptShade(code.Text)
		if err != nil {
			return nil, shadeError(code.Line, err)
		}
		shade.line = code.Line
		e.host.shades[code.Text] = shade
	}
	stop := context.AfterFunc(ctx, m.Stop)
	defer stop()
	e.host.starting = true
	err = m.Start(scriptStartLimits)
	e.host.starting = false
	if err != nil {
		return nil, cmp.Or(ctx.Err(), scriptError(err))
	}
	return e, nil
}

// shadeError is an error in a shader of a script, whose own lines start at line.
func shadeError(line int, err error) error {
	var known *effectError
	if !errors.As(err, &known) {
		return err
	}
	text := known.text
	if known.line > 0 {
		text = trf("Line %d: %s", known.line, known.text)
	}
	return &effectError{line: line, text: trf("In this shader: %s", text)}
}

// readScriptShade reads the code of a shader as readEffectCode does that of an
// effect. It has variables of its own, and a Fragment.
func readScriptShade(code string) (*scriptShade, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", code, parser.SkipObjectResolution)
	if err != nil {
		return nil, plainEffectError(err)
	}
	meter := newEffectMeter(files)
	meter.own = true
	inputs := meter.collect(file)
	if meter.funcs["Fragment"] == nil {
		meter.fail(token.NoPos, tr("It needs a function func Fragment(dst vec4, pos vec2) vec4"))
	}
	cost := max(meter.function("Fragment"), 1)
	if meter.err != nil {
		return nil, meter.err
	}
	if cost > maxEffectCost {
		return nil, effectTooCostly(cost)
	}
	return &scriptShade{code: code, cost: cost, strength: inputs["Strength"]}, nil
}

// compile compiles the shaders, and calls compiled after each.
func (e *scriptProgram) compile(compiled func()) error {
	for _, code := range e.machine.Fixed {
		shade := e.host.shades[code.Text]
		if shade.shader != nil {
			continue
		}
		sh, err := compileEffect(shade.code)
		if err != nil {
			return shadeError(shade.line, err)
		}
		shade.shader = sh
		compiled()
	}
	return nil
}

// scriptGeneration numbers the canvases, so that none is used after its time.
var scriptGeneration struct {
	sync.Mutex
	last int64
}

// record has the program draw a picture: the window's for at under 0, or the one of
// that number.
func (e *scriptProgram) record(now scriptMoment, at int, list *scriptList) (*scriptList, error) {
	if list == nil {
		list = &scriptList{}
	}
	*list = scriptList{w: now.w, h: now.h, ops: list.ops[:0], points: list.points[:0]}
	h := e.host
	scriptGeneration.Lock()
	scriptGeneration.last++
	h.id = scriptGeneration.last
	scriptGeneration.Unlock()
	h.list, h.window, h.at, h.room = list, at < 0, at, scriptFrameRoom
	if at >= 0 {
		h.room = scriptPictureRoom
	}
	defer func() { h.list = nil }()
	canvas := &scriptCanvas{w: float64(now.w), h: float64(now.h), time: now.seconds, amount: now.amount, seed: int64(now.seed),
		dark: now.dark, gpu: now.gpu, resting: now.resting, accent: now.accent, id: h.id}
	var err error
	if e.native != nil {
		err = e.recordNative(now, at)
	} else if at < 0 {
		err = e.machine.Call(scriptFrameLimits, "Effect", unsafe.Pointer(&canvas))
		list.steps = scriptFrameLimits.Steps - e.machine.Left()
	} else {
		err = e.machine.CallFunc(scriptPictureLimits, h.pictures[at].paint, unsafe.Pointer(&canvas))
	}
	if err != nil {
		return nil, scriptError(err)
	}
	return list, nil
}

// recordPicture is record for the picture of a number in a theme.
func (e *scriptProgram) recordPicture(at int, theme scriptTheme, seed int) (*scriptList, error) {
	picture := e.host.pictures[at]
	return e.record(scriptMoment{scriptTheme: theme, amount: 1, w: float32(picture.w), h: float32(picture.h), seed: seed}, at, nil)
}

// begin has the program work on now away from here: on its pictures, if they are
// of another theme, or else on the window's.
func (e *scriptProgram) begin(now scriptMoment) {
	job := &scriptJob{done: make(chan struct{}), now: now}
	pictures, spare := !e.painted || e.looks != now.scriptTheme, e.spare
	e.job, e.spare = job, nil
	go func() {
		defer close(job.done)
		defer func() {
			if fault := recover(); fault != nil {
				job.err = &effectError{text: fmt.Sprint(fault)}
			}
		}()
		if !pictures {
			job.frame, job.err = e.record(now, -1, spare)
			return
		}
		job.pictures = []*scriptList{}
		room := scriptMaxPixels
		for at := range e.host.pictures {
			list, err := e.recordPicture(at, now.scriptTheme, now.seed)
			if job.err = err; err != nil {
				return
			}
			light, bitmap, err := list.apart(&room)
			if job.err = err; err != nil {
				return
			}
			job.pictures, job.bitmaps = append(job.pictures, light), append(job.bitmaps, bitmap)
		}
	}()
}

// collect takes what the program has done, and waits for it as long as wait.
func (e *scriptProgram) collect(p *ui.Painter, wait time.Duration) (done bool, err error) {
	job := e.job
	select {
	case <-job.done:
	default:
		if wait <= 0 {
			return false, nil
		}
		late := time.NewTimer(wait)
		defer late.Stop()
		select {
		case <-job.done:
		case <-late.C:
			return false, nil
		}
	}
	e.job = nil
	if job.err != nil {
		return true, job.err
	}
	if job.pictures == nil {
		e.frame, e.shown, e.spare = job.frame, job.now, e.frame
		e.steps = max(e.steps, e.frame.steps)
		return true, nil
	}
	for at, list := range job.pictures {
		picture := e.host.pictures[at]
		if picture.bitmap = job.bitmaps[at]; picture.bitmap != nil {
			continue
		}
		if picture.canvas == nil {
			picture.canvas = ui.NewCanvas(picture.w, picture.h)
		}
		var fault string
		picture.canvas.Draw(p, safeCanvas(func(cp *ui.Painter) {
			defer keepEffectFault(&fault)
			look := e.look(ui.Rect{W: list.w, H: list.h}, 1, true)
			look.whole = true
			list.draw(cp, look)
		}))
		if fault != "" {
			return true, &effectError{text: fault}
		}
	}
	e.painted, e.looks = true, job.now.scriptTheme
	// Painting them took far more memory than they keep.
	safeAfterFunc(time.Second, debug.FreeOSMemory)
	return true, nil
}

// look is how a list is drawn at its own size.
func (e *scriptProgram) look(see ui.Rect, strength float32, shaders bool) scriptLook {
	look := scriptLook{scale: 1, strength: strength, see: see, shaders: shaders}
	for _, picture := range e.host.pictures {
		bitmap := picture.bitmap
		if bitmap == nil && picture.canvas != nil {
			bitmap = picture.canvas.Bitmap()
		}
		look.bitmaps = append(look.bitmaps, bitmap)
	}
	return look
}

// scriptPatience is how long the window waits for the program. Tests wait for all.
var scriptPatience = scriptWait

// ready has the program work out the moment, or as much of it as there is time for.
// It paints the pictures, and is called with no clip set.
func (e *scriptProgram) ready(p *ui.Painter, now scriptMoment) error {
	until := time.Now().Add(scriptPatience)
	for e.job != nil || !e.painted || e.looks != now.scriptTheme || e.frame == nil || e.shown != now {
		if e.job == nil {
			e.begin(now)
		}
		done, err := e.collect(p, time.Until(until))
		if err != nil {
			return err
		}
		if !done {
			p.AnimationFrameRate(backdropRate) // it is not there yet
			break
		}
	}
	return e.soften(p)
}

// scriptSoftest is how much smaller than the window it is drawn at most.
const scriptSoftest = 0.2

// sharpness is how sharp a frame can be drawn on w by h pixels, 1 for as sharp as they
// are, without taking much memory. scale is how many of them make one of its own.
func (l *scriptList) sharpness(scale, w, h float64) float64 {
	sharp := 1.0
	for sharp > scriptSoftest && l.layers(l.ops, scale*sharp, w*sharp, h*sharp) > apartLayers {
		sharp *= 0.85
	}
	return sharp
}

// soften draws the frame smaller, on a canvas, if it has to be.
func (e *scriptProgram) soften(p *ui.Painter) error {
	if e.frame == nil {
		return nil
	}
	scale := float64(p.Scale())
	w, h := float64(e.frame.w)*scale, float64(e.frame.h)*scale
	sharp := e.frame.sharpness(scale, w, h)
	if sharp == 1 {
		e.soft = nil
		return nil
	}
	if sharp <= scriptSoftest {
		return &effectError{text: tr(scriptTooMuch)}
	}
	wide, tall := max(int(w*sharp), 1), max(int(h*sharp), 1)
	if e.soft != nil {
		if had, high := e.soft.Size(); had != wide || high != tall {
			e.soft = nil
		} else if e.softOf == e.shown {
			return nil
		}
	}
	if e.soft == nil {
		e.soft = ui.NewCanvas(wide, tall)
	}
	e.softOf = e.shown
	var fault string
	e.soft.Draw(p, safeCanvas(func(cp *ui.Painter) {
		defer keepEffectFault(&fault)
		look := e.look(ui.Rect{W: float32(wide), H: float32(tall)}, 1, shadersRun(p))
		look.scale = float32(scale * sharp)
		e.frame.draw(cp, look)
	}))
	if fault != "" {
		return &effectError{text: fault}
	}
	return nil
}

// paint draws the part r of the effect over sheet, as ready left it.
func (e *scriptProgram) paint(p *ui.Painter, sheet, r ui.Rect, strength float32) {
	if e.frame == nil {
		return
	}
	if e.soft != nil {
		w, h := e.soft.Size()
		p.ImageRegion(e.soft.Bitmap(), ui.Rect{W: float32(w), H: float32(h)}, sheet, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, min(strength, 1))})
		return
	}
	look := e.look(r, min(strength, 1), shadersRun(p))
	look.x, look.y = sheet.X, sheet.Y
	e.frame.draw(p, look)
}

// scriptNow is the moment of a scene for the program.
func scriptNow(p *ui.Painter, theme *ui.Theme, sheet ui.Rect, seconds, amount float64) scriptMoment {
	accent := theme.Accent
	return scriptMoment{scriptTheme: scriptTheme{dark: theme.Dark, gpu: shadersRun(p), accent: [4]uint8{accent.R, accent.G, accent.B, accent.A}},
		seconds: seconds, amount: amount, w: sheet.W, h: sheet.H, seed: fireworkSeed}
}

// paintScript is paint for an effect that is a drawing. radius rounds the part r.
func (e *effectProgram) paintScript(p *ui.Painter, sheet, r ui.Rect, radius float32, now scriptMoment, strength float32) {
	defer keepEffectFault(&e.fault)
	if err := e.script.ready(p, now); err != nil {
		e.fault = err.Error()
		return
	}
	clipPaint(p, r, radius, func() { e.script.paint(p, sheet, r, strength) })
}

// scriptTrial draws an effect small and away from any window: to find what is wrong
// with it, and how it flashes.
type scriptTrial struct {
	sync.Mutex
	program *scriptProgram
	// bitmaps are the pictures in a light and in a dark theme, scriptTrialFine as
	// large as they are.
	bitmaps [2][]*ui.Bitmap
	fault   error
}

const scriptTrialFine = 0.25

func scriptTrialTheme(dark, gpu bool) scriptTheme {
	return scriptTheme{dark: dark, gpu: gpu, accent: [4]uint8{97, 153, 242, 255}}
}

func scriptTrialMoment(dark, gpu bool, seconds, amount float64) scriptMoment {
	return scriptMoment{scriptTheme: scriptTrialTheme(dark, gpu), seconds: seconds, amount: amount, w: flashWide * flashCell, h: flashTall * flashCell, resting: seconds == 0}
}

// newScriptTrial runs the program at moments of all kinds, and has its pictures ready
// if look is set.
func newScriptTrial(program *scriptProgram, look bool) (*scriptTrial, error) {
	t := &scriptTrial{program: program}
	for i := range t.bitmaps {
		room := scriptMaxPixels
		for at := range program.host.pictures {
			list, err := program.recordPicture(at, scriptTrialTheme(i == 1, true), 1)
			if err != nil {
				return nil, err
			}
			if err := list.checkMemory(&room); err != nil {
				return nil, err
			}
			if !look {
				continue
			}
			w, h := max(int(list.w*scriptTrialFine), 1), max(int(list.h*scriptTrialFine), 1)
			drawn, err := drawScriptSmall(list, w, h, scriptLook{scale: scriptTrialFine, strength: 1, shaders: true, bitmaps: t.bitmaps[i], fine: scriptTrialFine}, nil)
			if err != nil {
				return nil, err
			}
			t.bitmaps[i] = append(t.bitmaps[i], ui.NewBitmap(drawn))
		}
	}
	for _, dark := range []bool{true, false} {
		for _, gpu := range []bool{true, false} {
			for _, seconds := range []float64{0, 0.02, 7, 100, 1000, 90_000} {
				for _, amount := range []float64{minTune, 1, maxTune} {
					list, err := program.record(scriptTrialMoment(dark, gpu, seconds, amount), -1, nil)
					if err != nil {
						return nil, err
					}
					// In a window of a usual size, it is to be sharp.
					if scale := 1920 / float64(list.w); list.sharpness(scale, 1920, float64(list.h)*scale) < 1 {
						return nil, &effectError{text: tr(scriptTooLarge)}
					}
				}
			}
		}
	}
	return t, nil
}

// drawScriptSmall draws a list off screen.
func drawScriptSmall(list *scriptList, w, h int, look scriptLook, under *s.Color) (drawn *image.RGBA, err error) {
	look.see = ui.Rect{W: float32(w), H: float32(h)}
	fault := ""
	paint := func(p *ui.Painter, r ui.Rect) {
		defer keepEffectFault(&fault)
		if under != nil {
			p.Fill(r, *under, 0)
		}
		list.draw(p, look)
	}
	if under == nil {
		drawn = ui.RenderDrawTransparent(w, h, 1, paint)
	} else {
		drawn = ui.RenderDraw(w, h, 1, paint)
	}
	if fault != "" {
		return nil, &effectError{text: fault}
	}
	return drawn, nil
}

// draw is a picture for findFlashes. seconds start at effectStart there. One is drawn
// after the other: the program runs once at a time, and a bitmap makes its smaller
// sizes as it is drawn, which it cannot do for two at once.
func (t *scriptTrial) draw(seconds float32, dark bool) *image.RGBA {
	t.Lock()
	defer t.Unlock()
	list, err := t.program.record(scriptTrialMoment(dark, true, math.Max(float64(seconds)-effectStart, 0.01), 1), -1, nil)
	window, of := s.RGB(255, 255, 255), 0
	if dark {
		window, of = s.RGB(24, 26, 31), 1
	}
	var drawn *image.RGBA
	if err == nil {
		drawn, err = drawScriptSmall(list, flashWide, flashTall, scriptLook{scale: 1.0 / flashCell, strength: 1, shaders: true, bitmaps: t.bitmaps[of], fine: scriptTrialFine}, &window)
	}
	if err != nil {
		t.fault = cmp.Or(t.fault, err)
		return image.NewRGBA(image.Rect(0, 0, flashWide, flashTall))
	}
	return drawn
}

// buildScript makes the program of a drawn effect here, after it was tried apart.
func buildScript(ctx context.Context, source string, flash effectFlash) (*effectProgram, error) {
	program, err := readScript(ctx, source)
	if err == nil {
		err = program.compile(func() {})
	}
	if err != nil {
		return nil, err
	}
	return &effectProgram{script: program, cost: 1, flash: flash}, nil
}
