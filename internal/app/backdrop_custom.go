package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The background effects a user has added. Each is a file of code in the data
// directory, and shows as one of the backdropScenes once it is compiled.

// customBackdropPrefix starts the name of such an effect in the settings.
const customBackdropPrefix = "custom:"

const (
	customEffectDir  = "background-effects"
	customEffectFile = ".kage"
	// customShownFile stands beside an effect for as long as it is on screen,
	// and the app that shows it holds it. One that nobody holds is of an effect
	// an app ended under: it becomes a customTrialFile, and the effect waits for
	// the user.
	customShownFile = ".shown"
	customTrialFile = ".trial"
	customNameLine  = "// Name: "
	// customFlashLine is what a check for flashes found (flashMark).
	customFlashLine = "// Flashing: "
)

// customEffect is one of them.
type customEffect struct {
	id, name, source string
	// scene draws it, nil until it is compiled.
	scene *backdropScene
	// fault is why it does not show, building that it is being compiled, and
	// halted that the app ended while it was on screen.
	fault    string
	building bool
	halted   bool
	// flash is how it flashes, "" when that is not known. One that asks for it
	// does not show before the user agrees.
	flash effectFlash
	// version counts the times its code changed.
	version int
}

// customEffects are the effects there are. Their fields are read and set with the
// lock held, as they are compiled on goroutines of their own.
var customEffects struct {
	sync.Mutex
	dir  string
	read bool
	list []*customEffect
	// update runs a function on the window's goroutine and shows what changed, and
	// tell reports an effect that does not load.
	update func(fn func())
	tell   func(name, reason string)
}

// useCustomEffects names the data directory that holds the effects.
func useCustomEffects(dataDir string) {
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	if dir := filepath.Join(dataDir, customEffectDir); dataDir != "" && c.dir != dir {
		c.dir, c.read, c.list = dir, false, nil
	}
}

// readCustomEffects lists the files once. The lock is held.
func readCustomEffects() []*customEffect {
	c := &customEffects
	if c.read || c.dir == "" {
		return c.list
	}
	c.read = true
	files, _ := os.ReadDir(c.dir)
	for _, file := range files {
		// It is named for the effect and, after a dot, the app that shows it.
		if shown, ok := strings.CutSuffix(file.Name(), customShownFile); ok {
			if dot := strings.LastIndexByte(shown, '.'); dot > 0 {
				claimEffectMarker(filepath.Join(c.dir, file.Name()), filepath.Join(c.dir, shown[:dot]+customTrialFile))
			}
		}
	}
	for _, file := range files {
		id, ours := strings.CutSuffix(file.Name(), customEffectFile)
		if !ours || !file.Type().IsRegular() {
			continue
		}
		path := filepath.Join(c.dir, file.Name())
		if info, err := file.Info(); err != nil || info.Size() > 2*maxScriptSource {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		effect := &customEffect{id: id, name: id, source: strings.ReplaceAll(string(data), "\r\n", "\n")}
		if first, rest, ok := strings.Cut(effect.source, "\n"); ok && strings.HasPrefix(first, customNameLine) {
			if name := strings.TrimSpace(strings.TrimPrefix(first, customNameLine)); name != "" {
				effect.name, effect.source = name, rest
			}
		}
		if first, rest, ok := strings.Cut(effect.source, "\n"); ok && strings.HasPrefix(first, customFlashLine) {
			effect.source = rest
			effect.flash = knownFlash(strings.TrimPrefix(first, customFlashLine), rest)
		}
		if _, err := os.Stat(filepath.Join(c.dir, id+customTrialFile)); err == nil {
			effect.halted = true
			effect.fault = "halted"
		}
		c.list = append(c.list, effect)
	}
	slices.SortFunc(c.list, func(a, b *customEffect) int { return strings.Compare(a.name, b.name) })
	return c.list
}

// findCustomEffect returns the effect a setting names, or nil. The lock is held.
func findCustomEffect(setting string) *customEffect {
	id, custom := strings.CutPrefix(setting, customBackdropPrefix)
	if !custom {
		return nil
	}
	for _, effect := range readCustomEffects() {
		if effect.id == id {
			return effect
		}
	}
	return nil
}

// customEffectNow is a copy of the effect a setting names.
func customEffectNow(setting string) (customEffect, bool) {
	customEffects.Lock()
	defer customEffects.Unlock()
	if effect := findCustomEffect(setting); effect != nil {
		return *effect, true
	}
	return customEffect{}, false
}

// customEffectNames are the settings and names of the effects.
func customEffectNames() (settings, names []string) {
	customEffects.Lock()
	defer customEffects.Unlock()
	for _, effect := range readCustomEffects() {
		settings, names = append(settings, customBackdropPrefix+effect.id), append(names, effect.name)
	}
	return settings, names
}

// sceneFor is the scene of an effect, or nil: a custom one is compiled when it is
// first asked for, and the background stays plain until then.
func sceneFor(effect string) *backdropScene {
	if scene := backdropScenes[effect]; scene != nil {
		return scene
	}
	customEffects.Lock()
	defer customEffects.Unlock()
	custom := findCustomEffect(effect)
	if custom == nil {
		return nil
	}
	if custom.scene == nil && custom.fault == "" && !custom.building {
		custom.building = true
		go loadCustomEffect(custom, custom.version, custom.source, custom.flash)
	}
	return custom.scene
}

// loadCustomEffect compiles an effect that was added before.
func loadCustomEffect(effect *customEffect, version int, source string, known effectFlash) {
	defer recoverBackgroundLog()
	program, err := buildEffect(context.Background(), source, known)
	c := &customEffects
	c.Lock()
	if effect.version != version {
		c.Unlock()
		return
	}
	effect.building = false
	if err == nil {
		effect.flash = program.flash
		if program.flash.asks() {
			err = &effectError{text: program.flash.reason()}
		}
	}
	if err != nil {
		effect.fault = err.Error()
	} else {
		effect.scene = customScene(effect.id, program)
	}
	name, update, tell := effect.name, c.update, c.tell
	c.Unlock()
	if update == nil {
		return
	}
	update(func() {
		if err != nil && tell != nil {
			tell(name, err.Error())
		}
		refreshCustomScene()
	})
}

// refreshCustomScene has the effect in use show, or not, after a change of it.
func refreshCustomScene() {
	if settings := backdropSettings; strings.HasPrefix(settings.BackdropEffect, customBackdropPrefix) {
		setBackdrop(settings)
	}
}

// customScene is the scene an effect's program paints.
func customScene(id string, program *effectProgram) *backdropScene {
	rate := float32(0)
	if program.script != nil {
		rate = program.script.rate
	}
	return &backdropScene{faint: true, rate: rate, calm: func() bool { return program.flash == flashFast }, paint: func(p *ui.Painter, r ui.Rect, now sceneMoment, _ [4]s.Color, strength float32) {
		if program.fault != "" {
			return
		}
		markEffectShown(id)
		if program.script != nil {
			moment := scriptNow(p, p.Theme(), now.sheet, now.run(), now.choice.amount)
			moment.resting = now.seconds == 0
			program.paintScript(p, now.sheet, r, panelRadius(p, r, now.sheet), moment, strength)
			if program.fault != "" {
				faultCustomEffect(id, program.fault)
			}
			return
		}
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			program.paint(p, now.sheet, now.run(), float32(now.choice.amount), strength)
		})
		if program.fault != "" {
			faultCustomEffect(id, program.fault)
		}
	}}
}

// faultCustomEffect takes an effect that failed as it was drawn off the screen.
func faultCustomEffect(id, reason string) {
	c := &customEffects
	c.Lock()
	effect := findCustomEffect(customBackdropPrefix + id)
	if effect == nil {
		c.Unlock()
		return
	}
	effect.scene, effect.fault = nil, reason
	name, update, tell := effect.name, c.update, c.tell
	c.Unlock()
	endEffectShown()
	if update != nil {
		go update(func() {
			if tell != nil {
				tell(name, reason)
			}
			refreshCustomScene()
		})
	}
}

// effectShown is the effect on screen, with the marker that tells so. There is
// none while id is empty.
var effectShown struct {
	sync.Mutex
	id     string
	marker *os.File
}

// markEffectShown notes that an effect is on screen, before each time it is drawn.
func markEffectShown(id string) {
	shown := &effectShown
	shown.Lock()
	defer shown.Unlock()
	if shown.id == id {
		return
	}
	dropEffectMarker()
	customEffects.Lock()
	dir := customEffects.dir
	customEffects.Unlock()
	if dir == "" {
		return
	}
	shown.id = id
	var random [6]byte
	if _, err := rand.Read(random[:]); err == nil {
		shown.marker, _ = holdEffectMarker(filepath.Join(dir, id+"."+hex.EncodeToString(random[:])+customShownFile))
	}
}

// dropEffectMarker takes the marker away. The lock of effectShown is held.
func dropEffectMarker() {
	shown := &effectShown
	if shown.marker != nil {
		path := shown.marker.Name()
		_ = shown.marker.Close()
		_ = os.Remove(path)
	}
	shown.id, shown.marker = "", nil
}

// endEffectShown is for an effect that leaves the screen, and for an app that
// ends as it should.
func endEffectShown() {
	effectShown.Lock()
	defer effectShown.Unlock()
	dropEffectMarker()
}

// endOtherEffectShown is for a choice of effect, which may be the one on screen.
func endOtherEffectShown(setting string) {
	effectShown.Lock()
	defer effectShown.Unlock()
	if effectShown.id != "" && customBackdropPrefix+effectShown.id != setting {
		dropEffectMarker()
	}
}

// retryCustomEffect has an effect that failed tried again, or one shown that
// flashes.
func retryCustomEffect(setting string) {
	customEffects.Lock()
	effect := findCustomEffect(setting)
	if effect != nil {
		effect.fault, effect.scene, effect.halted = "", nil, false
		if effect.flash.asks() {
			effect.flash = flashAccepted
			if err := writeCustomEffect(effect); err != nil {
				log.Printf("background effect: %v", err)
			}
		}
		_ = os.Remove(filepath.Join(customEffects.dir, effect.id+customTrialFile))
	}
	customEffects.Unlock()
}

// writeCustomEffect writes an effect's file. The lock is held.
func writeCustomEffect(effect *customEffect) error {
	text := customNameLine + effect.name + "\n"
	if effect.flash != "" {
		text += customFlashLine + flashMark(effect.flash, effect.source) + "\n"
	}
	path := filepath.Join(customEffects.dir, effect.id+customEffectFile)
	if err := os.WriteFile(path+".tmp", []byte(text+effect.source), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// numberedName is name, with a number after it if that is taken.
func numberedName(name string, taken func(string) bool) string {
	for base, n := name, 2; taken(name); n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

// freeEffectName is the name an effect gets that is to be called name: one that no
// other in list has, nor one of the app's own. The names tell them apart.
func freeEffectName(id, name string, list []*customEffect) string {
	return numberedName(strings.Join(strings.Fields(name), " "), func(name string) bool {
		return slices.Contains(backdropNames(), name) ||
			slices.ContainsFunc(list, func(other *customEffect) bool { return other.id != id && other.name == name })
	})
}

// savedEffectName is the name that saveCustomEffect would give an effect.
func savedEffectName(id, name string) string {
	customEffects.Lock()
	defer customEffects.Unlock()
	return freeEffectName(id, name, readCustomEffects())
}

// saveCustomEffect keeps an effect's code, as a new one for an empty id, and
// returns the setting that names it.
func saveCustomEffect(id, name, source string, program *effectProgram) (string, error) {
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	if c.dir == "" {
		return "", os.ErrNotExist
	}
	list := readCustomEffects()
	if id == "" {
		var random [6]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", err
		}
		id = hex.EncodeToString(random[:])
	}
	name = freeEffectName(id, name, list)
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return "", err
	}
	// Who saves one that flashes has seen it.
	if program.flash.asks() {
		program.flash = flashAccepted
	}
	if err := writeCustomEffect(&customEffect{id: id, name: name, source: source, flash: program.flash}); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(c.dir, id+customTrialFile))
	effect := findCustomEffect(customBackdropPrefix + id)
	if effect == nil {
		effect = &customEffect{id: id}
		c.list = append(c.list, effect)
	}
	effect.name, effect.source, effect.fault, effect.building, effect.halted = name, source, "", false, false
	effect.flash = program.flash
	effect.version++
	effect.scene = customScene(id, program)
	return customBackdropPrefix + id, nil
}

// deleteCustomEffect removes an effect and its file.
func deleteCustomEffect(setting string) error {
	c := &customEffects
	c.Lock()
	defer c.Unlock()
	effect := findCustomEffect(setting)
	if effect == nil {
		return nil
	}
	if err := os.Remove(filepath.Join(c.dir, effect.id+customEffectFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Join(c.dir, effect.id+customTrialFile))
	effect.version++
	c.list = slices.DeleteFunc(c.list, func(other *customEffect) bool { return other == effect })
	return nil
}

// effectProgram is a compiled effect with the canvas it is worked out on. The
// window and its panels show parts of that one canvas, and its size follows from
// how much work the effect is, so that a costly one gets softer and not slow.
type effectProgram struct {
	shader *shader.Shader
	cost   int
	flash  effectFlash
	// script is set for one that is a drawing and no shader.
	script *scriptProgram
	// still is the part that does not move, or nil.
	still  *effectStill
	canvas *ui.Canvas
	shown  effectMoment
	// both is the two parts in one without a GPU, of the bitmaps bothOf at bothAt.
	both   *ui.Canvas
	bothOf [2]*ui.Bitmap
	bothAt effectMoment
	// fault is what went wrong as it was drawn, after which it is not again.
	fault string
}

// effectMoment is what a canvas shows.
type effectMoment struct {
	seconds, amount float32
	size            ui.Rect
	dark            bool
	accent          s.Color
}

// uniforms are the inputs of an effect for the moment, added to more.
func (m effectMoment) uniforms(more map[string]any) map[string]any {
	values := map[string]any{"Time": m.seconds, "Size": []float32{m.size.W, m.size.H}, "Dark": float32(0), "Amount": m.amount,
		"Accent": []float32{float32(m.accent.R) / 255, float32(m.accent.G) / 255, float32(m.accent.B) / 255}}
	if m.dark {
		values["Dark"] = float32(1)
	}
	maps.Copy(values, more)
	return values
}

const (
	// effectWork is how many steps a picture may take on the GPU, and
	// effectWorkCPU without one.
	effectWork, effectWorkCPU = 1.5e9, 4e6
	// effectLeastPixels is the smallest canvas that still shows anything.
	effectLeastPixels = 300
	// effectStart is how far an effect is as it begins, for one that comes up
	// slowly to show at once, and at rest.
	effectStart = 20
	// effectAround is after how many seconds it starts over: a number that grows
	// for days gets too coarse to move by.
	effectAround = 7200
)

// canvasSize is the size of the canvas for a sheet at the painter's scale, 0 for
// none.
func (e *effectProgram) canvasSize(w, h, scale float32, gpu bool) (int, int) {
	return effectCanvasSize(float64(e.cost), w, h, scale, gpu)
}

// effectCanvasSize is canvasSize for so many steps a point.
func effectCanvasSize(cost float64, w, h, scale float32, gpu bool) (int, int) {
	work := effectWork
	if !gpu {
		work = effectWorkCPU
	}
	full := float64(w*scale) * float64(h*scale)
	if full < 1 {
		return 0, 0
	}
	pixels := min(full, work/cost)
	if pixels < effectLeastPixels && pixels < full {
		return 0, 0
	}
	share := math.Sqrt(pixels / full)
	return max(int(math.Ceil(float64(w*scale)*share)), 1), max(int(math.Ceil(float64(h*scale)*share)), 1)
}

// keepEffectFault is deferred where an effect is drawn. It takes the panic itself,
// not safeDraw: a fault has to turn the effect off.
func keepEffectFault(fault *string) {
	if found := recover(); found != nil {
		*fault = fmt.Sprint(found)
	}
}

// paint draws the effect over sheet.
func (e *effectProgram) paint(p *ui.Painter, sheet ui.Rect, seconds float64, amount, strength float32) {
	e.paintIn(p, p.Theme(), sheet, seconds, amount, strength)
}

// paintIn is paint for a theme that need not be the window's.
func (e *effectProgram) paintIn(p *ui.Painter, theme *ui.Theme, sheet ui.Rect, seconds float64, amount, strength float32) {
	if e.fault != "" {
		return
	}
	defer keepEffectFault(&e.fault)
	w, h := e.canvasSize(sheet.W, sheet.H, p.Scale(), p.Accelerated())
	if w == 0 {
		return
	}
	if e.canvas != nil {
		if had, tall := e.canvas.Size(); had != w || tall != h {
			e.canvas = nil
		}
	}
	now := effectMoment{seconds: float32(math.Mod(seconds+effectStart, effectAround)), amount: amount,
		size: ui.Rect{W: sheet.W, H: sheet.H}, dark: theme.Dark, accent: theme.Accent}
	if e.canvas == nil || e.shown != now {
		if e.canvas == nil {
			e.canvas = ui.NewCanvas(w, h)
		}
		e.shown = now
		e.canvas.Draw(p, safeCanvas(func(cp *ui.Painter) {
			defer keepEffectFault(&e.fault)
			e.shader.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Uniforms: now.uniforms(nil)})
		}))
	}
	bitmap := e.canvas.Bitmap()
	if e.still != nil {
		if still := e.still.bitmap(p, now, &e.fault); still != nil {
			e.showOverStill(p, sheet, still, bitmap, strength)
			return
		}
	}
	if p.Accelerated() {
		auroraShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{bitmap, bitmap}, Uniforms: map[string]any{"Strength": strength, "On": float32(0)}})
		return
	}
	p.ImageRegion(bitmap, ui.Rect{W: float32(w), H: float32(h)}, sheet, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, strength)})
}
