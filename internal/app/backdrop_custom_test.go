package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEffectCheckProcess is no test: checksEffectsApart runs it as the process
// that compiles an effect.
func TestEffectCheckProcess(t *testing.T) {
	switch os.Getenv("LAZYGITGO_TEST_EFFECT") {
	case "":
		t.Skip("only as a process of its own")
	case "crash":
		os.Exit(2)
	case "hog":
		if limitEffectCheck() != nil {
			os.Exit(0)
		}
		var kept [][]byte
		for len(kept) < 2*effectCheckMemory>>24 {
			block := make([]byte, 1<<24)
			for i := 0; i < len(block); i += 4096 {
				block[i] = 1
			}
			kept = append(kept, block)
			time.Sleep(time.Millisecond)
		}
		runtime.KeepAlive(kept)
		os.Exit(0)
	}
	code, _ := runEffectCheck([]string{effectCheckArgument}, os.Stdin, os.Stdout)
	os.Exit(code)
}

// checksEffectsApart has effects checked by the test's own program, in a data
// directory of the test.
func checksEffectsApart(t *testing.T) (dir string) {
	t.Helper()
	skipsUnderRace(t)
	kept := effectChecker
	effectChecker = func() ([]string, error) {
		return []string{os.Args[0], "-test.run=^TestEffectCheckProcess$"}, nil
	}
	t.Setenv("LAZYGITGO_TEST_EFFECT", "check")
	dir = t.TempDir()
	useCustomEffects(dir)
	t.Cleanup(func() {
		effectChecker = kept
		customEffects.Lock()
		customEffects.dir, customEffects.read, customEffects.list, customEffects.update, customEffects.tell = "", false, nil, nil, nil
		customEffects.Unlock()
		setBackdrop(appSettings{})
	})
	return dir
}

// skipsUnderRace leaves out a test that draws or compiles so much that the race
// detector takes it past the limits of the app itself, on time and on memory.
// scripts/test-without-race.sh runs every test of the files that call this.
func skipsUnderRace(t *testing.T) {
	t.Helper()
	if raceDetector {
		t.Skip("runs without the race detector, in scripts/test-without-race.sh")
	}
}

func TestReadEffect(t *testing.T) {
	body := func(code string) string {
		return "package main\n\nvar Time float\n\nfunc Effect(pos vec2) vec4 {\n" + code + "\n}\n"
	}
	for _, c := range []struct{ name, source, want string }{
		{"nothing", " ", "no code"},
		{"no function", "package main\n", "func Effect"},
		{"not code", "Sure! Here is your effect.", ""},
		{"uniform bound", body("x := 0.0\nfor i := 0; i < int(Time); i++ { x += 1 }\nreturn vec4(x)"), "Line 7: A loop must count"},
		{"bound hidden by a variable", "package main\nconst n = 4\nvar Time float\nfunc Effect(pos vec2) vec4 {\nn := int(Time)\nx := 0.0\nfor i := 0; i < n; i++ { x += 1 }\nreturn vec4(x)\n}", "A loop must count"},
		{"no step", body("x := 0.0\nfor i := 0; i < 4; i += 0 { x += 1 }\nreturn vec4(x)"), "A loop must count"},
		{"wrong way", body("x := 0.0\nfor i := 0; i < 4; i-- { x += 1 }\nreturn vec4(x)"), "A loop must count"},
		{"counter set back", body("x := 0.0\nfor i := 0; i < 4; i++ { i = 0 }\nreturn vec4(x)"), "A loop must count"},
		{"endless", body("x := 0.0\nfor i := 0; i < 100000; i++ { for j := 0; j < 100000; j++ { x += 1 } }\nreturn vec4(x)"), "steps for each point"},
		{"recursion", "package main\nfunc a(x float) float { return b(x) }\nfunc b(x float) float { return a(x) }\nfunc Effect(pos vec2) vec4 { return vec4(a(pos.x)) }", "calls itself"},
		{"own input", "package main\nvar Speed float\nfunc Effect(pos vec2) vec4 { return vec4(Speed) }", "no input Speed"},
		{"input of another type", "package main\nvar Size vec3\nfunc Effect(pos vec2) vec4 { return vec4(Size, 1) }", "Size must be a vec2"},
		{"own entry", "package main\nfunc Fragment(dst vec4, pos vec2) vec4 { return dst }\nfunc Effect(pos vec2) vec4 { return vec4(0) }", "cannot use Fragment"},
		{"what is behind", body("return backdropAt(pos)"), "cannot use backdropAt"},
		{"images", body("return image0At(pos)"), "cannot use image0At"},
		{"huge array", body("var a [100000]float\nreturn vec4(a[0])"), "at most 256"},
	} {
		_, _, err := readEffect(c.source)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	for name, source := range map[string]string{
		"example":                effectExample,
		"objects":                effectObjects,
		"without its first line": strings.TrimPrefix(effectExample, "package main\n"),
		"loops":                  body("const n = 3\nx := 0.0\nfor i := 0; i < 2*n; i++ { for j := 8; j > 0; j -= 2 { if j == 4 { continue }\nx += float(i) } }\nfor k := range 4 { x += float(k) }\nreturn vec4(x)"),
	} {
		full, cost, err := readEffect(source)
		if err != nil || cost < 1 || cost > 6000 {
			t.Errorf("%s: cost %d, %v", name, cost, err)
			continue
		}
		if _, err := compileEffect(full); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCleanEffectSource(t *testing.T) {
	want := strings.TrimSpace(effectExample)
	for _, answer := range []string{effectExample, "Here it is:\r\n\r\n```go\r\n" + strings.ReplaceAll(effectExample, "\n", "\r\n") + "```\r\nEnjoy!", "```\n" + effectExample + "\n```"} {
		if got := cleanEffectSource(answer); got != want {
			t.Errorf("cleaned %q", got)
		}
	}
	if !strings.Contains(effectPrompt(), effectExample) || !strings.Contains(effectPrompt(), effectObjects) || !strings.HasSuffix(effectPrompt(), "The effect I want: ") {
		t.Error("the prompt lacks an example or the place for the wish")
	}
}

func TestEffectIsCompiledInAnotherProcess(t *testing.T) {
	checksEffectsApart(t)
	if _, err := buildEffect(context.Background(), effectExample, ""); err != nil {
		t.Fatal(err)
	}
	_, err := buildEffect(context.Background(), "package main\nfunc Effect(pos vec2) vec4 {\n\treturn vec4(missing)\n}\n", "")
	var known *effectError
	if !errors.As(err, &known) || known.line != 3 || !strings.Contains(known.text, "missing") {
		t.Fatalf("an error of the compiler: %v", err)
	}
	t.Setenv("LAZYGITGO_TEST_EFFECT", "crash")
	if _, err := buildEffect(context.Background(), effectExample, ""); err == nil || !strings.Contains(err.Error(), "crashed") {
		t.Fatalf("a crash of the compiler: %v", err)
	}
}

func TestEffectCanvasFollowsItsCost(t *testing.T) {
	for _, c := range []struct {
		cost int
		gpu  bool
		w, h int
	}{{cost: 100, gpu: true, w: 1920, h: 1080}, {cost: maxEffectCost, gpu: true, w: 164, h: 92}, {cost: maxEffectCost}} {
		e := effectProgram{cost: c.cost}
		if w, h := e.canvasSize(1920, 1080, 1, c.gpu); w != c.w || h != c.h {
			t.Errorf("cost %d: %d×%d, want %d×%d", c.cost, w, h, c.w, c.h)
		}
	}
}

// An effect is added in the dialog, shows behind the window, and is there again
// the next time.
func TestAddingABackgroundEffect(t *testing.T) {
	h := menuTestApp(t)
	dir := checksEffectsApart(t)
	a := h.app
	customEffects.update = a.update
	var told []string
	customEffects.tell = func(name, reason string) { told = append(told, name+": "+reason) }
	a.openEffectEditor("")
	h.refresh()
	settle := func(what string, done func() bool) {
		t.Helper()
		// The code is tried once it rests.
		h.tester.Advance(effectTyping + time.Millisecond)
		h.refresh()
		h.waitFor(t, what, done)
	}
	a.effectEditor.source = "package main\nfunc Effect(pos vec2) vec4 { return vec4(oops) }"
	h.refresh()
	settle("error", func() bool { return a.effectEditor.fault != "" })
	if marks := a.jsonEditors[&a.effectEditor.source].state.Diagnostics(); len(marks) != 1 || marks[0].Start != len("package main\n") {
		t.Errorf("the wrong line is not marked: %+v", marks)
	}
	if a.effectReady() || !h.tester.HasText("This effect cannot be loaded") {
		t.Fatalf("broken code counts as ready: %q", h.texts())
	}
	a.effectEditor.source, a.effectEditor.name = "```go\n"+effectExample+"```", "Lights"
	h.refresh()
	settle("effect", a.effectReady)
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.tester.Advance(time.Second)
		saveScreenshot(t, shots, "effect-editor", h.tester)
	}
	if a.effectEditor.source != strings.TrimSpace(effectExample) {
		t.Errorf("more than the code of the answer stays: %q", a.effectEditor.source)
	}
	field := a.jsonEditors[&a.effectEditor.source].state
	if field.Buffer.String() != a.effectEditor.source || field.Buffer.Language() == nil || len(field.Diagnostics()) != 0 {
		t.Errorf("the editor shows %q, %d errors", field.Buffer.String(), len(field.Diagnostics()))
	}
	a.saveEffectEditor()
	h.refresh()
	setting := a.settings.BackdropEffect
	if a.effectEditor.open || !strings.HasPrefix(setting, customBackdropPrefix) || currentScene.Load() == nil {
		t.Fatalf("not in use: %q", setting)
	}
	files, _ := filepath.Glob(filepath.Join(dir, customEffectDir, "*"+customEffectFile))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	h.tester.Advance(time.Second)
	if a.crash != "" {
		t.Fatal(a.crash)
	}
	trial := filepath.Join(dir, customEffectDir, strings.TrimPrefix(setting, customBackdropPrefix)+customTrialFile)
	shown := func() int {
		markers, _ := filepath.Glob(filepath.Join(dir, customEffectDir, "*"+customShownFile))
		return len(markers)
	}
	if shown() != 1 {
		t.Error("nothing tells that it is on screen")
	}
	again := func() {
		customEffects.Lock()
		customEffects.read, customEffects.list = false, nil
		customEffects.Unlock()
		setBackdrop(a.settings)
	}
	// Another app that starts meanwhile leaves it alone.
	again()
	if effect, _ := customEffectNow(setting); effect.halted || shown() != 1 {
		t.Fatal("an app that runs counts as one that crashed")
	}
	settle("effect in the other app", func() bool { return currentScene.Load() != nil })
	// The app ended while it was showing: it waits for the user.
	h.tester.Advance(time.Minute)
	setScene(appSettings{})
	effectShown.Lock()
	_ = effectShown.marker.Close()
	effectShown.id, effectShown.marker = "", nil
	effectShown.Unlock()
	again()
	if effect, _ := customEffectNow(setting); effect.fault == "" || effect.name != "Lights" || currentScene.Load() != nil {
		t.Fatalf("it shows after a crash: %+v", effect)
	}
	endEffectShown()
	if _, err := os.Stat(trial); err != nil {
		t.Error("an orderly end forgets the crash")
	}
	retryCustomEffect(setting)
	setBackdrop(a.settings)
	settle("effect again", func() bool { return currentScene.Load() != nil })
	h.tester.Advance(time.Second)
	if shown() != 1 {
		t.Error("nothing tells that it is on screen again")
	}
	// Another effect in its place, as an orderly end, leaves no marker.
	setBackdrop(appSettings{BackdropEffect: "snow"})
	if _, err := os.Stat(trial); err == nil || shown() != 0 {
		t.Error("an effect that left the screen counts as showing")
	}
	// One that no longer compiles is told of, and the app goes on without it.
	if err := os.WriteFile(files[0], []byte("// Name: Lights\npackage main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	again()
	settle("word of the failure", func() bool { return len(told) > 0 })
	if !strings.HasPrefix(told[0], "Lights: ") || currentScene.Load() != nil || a.crash != "" {
		t.Fatalf("told %q, crash %q", told, a.crash)
	}
	if err := deleteCustomEffect(setting); err != nil {
		t.Fatal(err)
	}
	if _, names := customEffectNames(); len(names) != 0 {
		t.Errorf("still there: %q", names)
	}
}

// An effect that fails as it is drawn goes, and the window stays.
func TestFailingEffectLeavesTheWindow(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	var told []string
	customEffects.update = h.app.update
	customEffects.tell = func(name, reason string) { told = append(told, name) }
	setting, err := saveCustomEffect("", "Broken", effectExample, &effectProgram{cost: 1})
	if err != nil {
		t.Fatal(err)
	}
	h.app.settings.BackdropEffect = setting
	h.app.settingsChanged()
	h.refresh()
	h.tester.Advance(100 * time.Millisecond)
	h.waitFor(t, "word of the failure", func() bool { return len(told) > 0 })
	if currentScene.Load() != nil || h.app.crash != "" {
		t.Fatalf("it is still drawn, crash %q", h.app.crash)
	}
	h.app.settings.BackdropEffect = "snow"
	h.app.settingsChanged()
	at := backdropClock.seconds
	h.refresh()
	for range 10 {
		h.tester.Advance(100 * time.Millisecond)
	}
	if backdropClock.seconds == at {
		t.Error("no other effect shows after it")
	}
}

func TestClearingHomeLeavesTheBackground(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundDisabled = true
	tt.SetDark(true)
	// What a page puts on the keyboard follows it by a frame.
	frames := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
	}
	show := func(effect string) {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		tt.Frame()
	}
	show("")
	if _, ok := tt.Find("Show only the background"); ok {
		t.Fatal("there is nothing to look at")
	}
	show("snow")
	at, ok := tt.Find("Show only the background")
	if !ok {
		t.Fatal("no button")
	}
	if settings, ok := tt.Find("Settings"); !ok || at.X <= settings.X {
		t.Errorf("the button is at %v, and Settings at %v: want it last", at, settings)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "home-clear-button", tt)
	}
	if err := tt.Click("Show only the background"); err != nil {
		t.Fatal(err)
	}
	frames()
	if _, ok := tt.Find("Settings"); ok || !a.homeCleared {
		t.Fatal("Home is still there")
	}
	back, ok := tt.Find("Bring Home back")
	if !ok {
		t.Fatal("no way back")
	}
	if off := back.X - at.X; off > 1 || off < -1 {
		t.Errorf("the way back moved from %v to %v", at, back)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		for range 20 * 30 {
			tt.Advance(time.Second / 30)
		}
		saveScreenshot(t, shots, "home-cleared", tt)
	}
	tt.Key(0, ui.KeyEscape)
	frames()
	if _, ok := tt.Find("Settings"); !ok || a.homeCleared {
		t.Fatal("Escape does not bring Home back")
	}
}

func TestEffectShots(t *testing.T) {
	shots := os.Getenv("MYGO_SHOTS")
	if shots == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.settings.Language = "zh-Hans"
	h.refresh()
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.openEffectEditor("")
	a.effectEditor.name, a.effectEditor.source = "山水", effectExample
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "effect", a.effectReady)
	h.tester.Advance(time.Second)
	saveScreenshot(t, shots, "effect-editor-zh", h.tester)
	a.effectEditor.name = tr("Snow")
	h.refresh()
	saveScreenshot(t, shots, "effect-name-zh", h.tester)
	h.clickButton(t, "查看 AI 提示词")
	h.refresh()
	h.tester.Advance(time.Second)
	saveScreenshot(t, shots, "effect-prompt-zh", h.tester)
	a.effectEditor.promptOpen = false
	a.effectEditor.source = "package main\nfunc Effect(pos vec2) vec4 {\n\treturn vec4(oops)\n}"
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "error", func() bool { return a.effectEditor.fault != "" })
	h.tester.Advance(time.Second)
	saveScreenshot(t, shots, "effect-error-zh", h.tester)
	a.effectEditor.source = effectExample
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "effect", a.effectReady)
	a.saveEffectEditor()
	a.trySetting(settingsPageAppearance, "Background effect")
	h.refresh()
	h.tester.Advance(time.Second)
	h.refresh()
	saveScreenshot(t, shots, "effect-setting-zh", h.tester)
}

// Code that means to hold up the graphics card or the app is refused, whatever
// it hides behind.
func TestHostileEffectsAreRefused(t *testing.T) {
	body := func(code string) string {
		return "package main\nfunc Effect(pos vec2) vec4 {\nx := 0.0\n" + code + "\nreturn vec4(x)\n}\n"
	}
	const work = "{ x += sin(x) }"
	var chain strings.Builder
	chain.WriteString("package main\nconst c0 = 1\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&chain, "const c%d = c%d + c%d - c%d\n", i, i-1, i-1, i-1)
	}
	const loop, use = "A loop must count", "cannot use"
	for _, c := range []struct{ name, source, want string }{
		{"a counter that overflows", body("for i := 2147483646; i <= 2147483647; i++ " + work), loop},
		{"a counter too large to move", body("for i := 16777216.0; i < 16777220.0; i += 1.0 " + work), loop},
		{"a step too small to move", body("for i := 100.0; i < 100.1; i += 0.0000001 " + work), loop},
		{"constants past the limit", body("for i := 0; i < 1000000*1000000-999999999999; i++ " + work), loop},
		{"a constant lost in rounding", "package main\nconst n = (1180591620717411303425 - 1180591620717411303424) * 1000000\n" + strings.TrimPrefix(body("for i := 0; i < n; i++ "+work), "package main\n"), loop},
		{"a constant of two values", "package main\nconst n = 4\nvar Time float\nfunc f() float {\nvar a [n]float\nreturn a[0]\n}\nfunc Effect(pos vec2) vec4 {\nconst n = 900000\nx := f()\nfor i := 0; i < n; i++ " + work + "\nreturn vec4(x)\n}", "An array holds"},
		{"a constant of itself", "package main\nconst a = b\nconst b = a\n" + strings.TrimPrefix(body("for i := 0; i < a; i++ "+work), "package main\n"), loop},
		{"iota", "package main\nconst iota = 0\n" + strings.TrimPrefix(body("for i := 0; i < iota; i++ "+work), "package main\n"), loop},
		{"a counter in parentheses", body("for i := 0; i < 4; i++ { (i) = 0 }"), loop},
		{"a counter in two of them", body("for i := 0; i < 4; i++ { ((i))-- }"), loop},
		{"a counter among others", body("for i := 0; i < 4; i++ { x, i = 1.0, 0 }"), loop},
		{"a counter of another loop", body("for i := 0; i < 4; i++ { for i = range 1 {} }"), loop},
		{"a counter of a range", body("for i := range 4 { i = 0 }"), loop},
		{"no condition", body("for " + work), loop},
		{"only a condition", body("for x < 1 " + work), loop},
		{"goto", body("again:\nx += 1\nif x < 9 { goto again }"), use},
		{"a function in a variable", body("f := func() float { return 1.0 }\nx = f()"), use},
		{"a call in parentheses", "package main\nfunc f() float {\nx := 0.0\nfor i := 0; i < 50000; i++ " + work + "\nreturn x\n}\nfunc Effect(pos vec2) vec4 { return vec4((f)()) }", "steps for each point"},
		{"recursion in parentheses", "package main\nfunc f() float { return (f)() }\nfunc Effect(pos vec2) vec4 { return vec4(f()) }", "calls itself"},
		{"loops in loops", body("for i := 0; i < 1000000; i++ { for j := 0; j < 1000000; j++ { for k := 0; k < 1000000; k++ " + work + "}}"), "steps for each point"},
		{"constants of constants", chain.String() + strings.TrimPrefix(body("for i := 0; i < c60; i++ "+work), "package main\n"), loop},
	} {
		start := time.Now()
		_, _, err := readEffect(c.source)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: read in %v", c.name, took)
		}
	}
	// Constants of constants are fine where they come to something.
	short := strings.Join(strings.SplitAfter(chain.String(), "\n")[:12], "")
	if _, _, err := readEffect(short + strings.TrimPrefix(body("for i := 0; i < c10; i++ "+work), "package main\n")); err != nil {
		t.Errorf("a chain of constants: %v", err)
	}
	kept := effectReadTime
	defer func() { effectReadTime = kept }()
	effectReadTime = 0
	if _, _, err := readEffect(effectExample); err == nil || !strings.Contains(err.Error(), "too long to check") {
		t.Errorf("no end to the reading: %v", err)
	}
}

func TestEffectCompilerHasALimitOfMemory(t *testing.T) {
	checksEffectsApart(t)
	t.Setenv("LAZYGITGO_TEST_EFFECT", "hog")
	if _, err := checkEffectApart(context.Background(), effectCode{}, ""); err == nil || !strings.Contains(err.Error(), "crashed") {
		t.Fatalf("it took twice its limit: %v", err)
	}
}

// The prompt shows over the dialog, whole and not to be changed.
func TestEffectPromptIsReadAndCopied(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.openEffectEditor("")
	h.refresh()
	h.clickButton(t, "View AI prompt")
	h.refresh()
	if !h.tester.HasText(effectPrompt()) {
		t.Fatalf("the prompt does not show: %q", h.texts())
	}
	h.clickButton(t, "Copy prompt")
	h.refresh()
	if copied := h.tester.Clipboard(); copied != effectPrompt() {
		t.Errorf("copied %q", copied)
	}
	// Escape closes the prompt, and only then the dialog.
	for _, want := range []bool{true, false} {
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if a.effectEditor.promptOpen || a.effectEditor.open != want {
			t.Fatalf("open %v, prompt %v, want the dialog open: %v", a.effectEditor.open, a.effectEditor.promptOpen, want)
		}
	}
}

func TestFlashesAreFound(t *testing.T) {
	light := func(level func(seconds float32, x, y int) float64) func(float32, bool) *image.RGBA {
		return func(seconds float32, _ bool) *image.RGBA {
			picture := image.NewRGBA(image.Rect(0, 0, flashWide, flashTall))
			for i := range flashWide * flashTall {
				v := uint8(255 * min(max(level(seconds, i%flashWide, i/flashWide), 0), 1))
				copy(picture.Pix[4*i:], []uint8{v, v, v, 255})
			}
			return picture
		}
	}
	wave := func(rate, low, high float64) func(float32, int, int) float64 {
		return func(seconds float32, _, _ int) float64 {
			return low + (high-low)*(0.5+0.5*math.Sin(2*math.Pi*rate*float64(seconds)))
		}
	}
	for _, c := range []struct {
		name string
		draw func(float32, bool) *image.RGBA
		want effectFlash
	}{
		{"still", light(wave(0, 0.5, 0.5)), flashSteady},
		{"slow breath", light(wave(0.5, 0, 1)), flashSteady},
		{"two a second", light(wave(2, 0, 1)), flashFast},
		{"five a second", light(wave(5, 0, 1)), flashFound},
		{"ten a second", light(wave(10, 0, 1)), flashFound},
		{"every picture", light(func(at float32, _, _ int) float64 { return float64(int(math.Round(float64(at)*backdropRate)) % 2) }), flashFound},
		{"faint and quick", light(wave(5, 0.3, 0.38)), flashSteady},
		{"a small lamp", light(func(at float32, x, y int) float64 {
			if x == 4 && y == 4 {
				return wave(5, 0, 1)(at, x, y)
			}
			return 0
		}), flashSteady},
		{"a corner", light(func(at float32, x, y int) float64 {
			if x < 2 && y < 2 {
				return wave(5, 0, 1)(at, x, y)
			}
			return 0
		}), flashFound},
		{"later on", light(func(at float32, x, y int) float64 {
			if at > 3000 {
				return wave(5, 0, 1)(at, x, y)
			}
			return 0
		}), flashFound},
		{"only in the light", func(at float32, dark bool) *image.RGBA {
			if dark {
				return light(wave(0, 0, 0))(at, dark)
			}
			return light(wave(5, 0, 1))(at, dark)
		}, flashFound},
		{"red", func(at float32, _ bool) *image.RGBA {
			picture := image.NewRGBA(image.Rect(0, 0, flashWide, flashTall))
			for i := range flashWide * flashTall {
				picture.Pix[4*i] = uint8(150 * wave(5, 0, 1)(at, 0, 0))
			}
			return picture
		}, flashFound},
	} {
		if got := findFlashes(context.Background(), c.draw); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	over, cancel := context.WithCancel(context.Background())
	cancel()
	if got := findFlashes(over, light(wave(0, 0, 0))); got != flashUnsure {
		t.Errorf("out of time: %s", got)
	}
	if knownFlash(flashMark(flashSteady, "a"), "b") != "" || knownFlash(flashMark(flashSteady, "a"), "a") != flashSteady {
		t.Error("what was found goes with other code")
	}
}

const strobeEffect = `package main
var Time float
func Effect(pos vec2) vec4 {
	return vec4(1, 1, 1, step(0, sin(Time*40)))
}
`

// One that flashes waits for the user, in the dialog and from its file.
func TestFlashingEffectAsksFirst(t *testing.T) {
	h := menuTestApp(t)
	dir := checksEffectsApart(t)
	a := h.app
	customEffects.update = a.update
	a.openEffectEditor("")
	a.effectEditor.source = strobeEffect
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	h.waitFor(t, "the check", func() bool { return a.effectEditor.program != nil })
	h.refresh()
	if a.effectReady() || !h.tester.HasText("Flashing lights") || a.effectEditor.program.canvas != nil {
		t.Fatalf("a strobe plays unasked: %q", h.texts())
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		a.settings.Language = "zh-Hans"
		h.refresh()
		h.tester.Advance(time.Second)
		saveScreenshot(t, shots, "effect-flash-zh", h.tester)
		a.settings.Language = "en"
		h.refresh()
	}
	h.clickButton(t, "Play it anyway")
	h.refresh()
	if !a.effectReady() {
		t.Fatal("it cannot be kept once the user agrees")
	}
	a.saveEffectEditor()
	h.refresh()
	setting := a.settings.BackdropEffect
	read := func() customEffect {
		customEffects.Lock()
		customEffects.read, customEffects.list = false, nil
		customEffects.Unlock()
		endEffectShown()
		setBackdrop(a.settings)
		h.waitFor(t, "the effect", func() bool { effect, _ := customEffectNow(setting); return !effect.building })
		effect, _ := customEffectNow(setting)
		return effect
	}
	if effect := read(); effect.flash != flashAccepted || effect.scene == nil {
		t.Fatalf("the user is asked again: %+v", effect)
	}
	// Other code in the file is other code.
	files, _ := filepath.Glob(filepath.Join(dir, customEffectDir, "*"+customEffectFile))
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0], []byte(strings.Replace(string(data), "Time*40", "Time*50", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if effect := read(); effect.flash != flashFound || effect.scene != nil {
		t.Fatalf("changed code shows unasked: %+v", effect)
	}
	retryCustomEffect(setting)
	setBackdrop(a.settings)
	h.waitFor(t, "the effect the user agrees to", func() bool { return currentScene.Load() != nil })
	if effect := read(); effect.flash != flashAccepted {
		t.Fatalf("the answer is forgotten: %+v", effect)
	}
}

func TestOrdinaryEffectsAreSteady(t *testing.T) {
	checksEffectsApart(t)
	for _, c := range []struct{ name, source string }{{"landscape", effectExample}, {"objects", effectObjects}} {
		start := time.Now()
		effect, err := buildEffect(context.Background(), c.source, "")
		if err != nil || effect.flash != flashSteady {
			t.Errorf("%s: %+v, %v", c.name, effect, err)
			continue
		}
		t.Logf("%s: cost %d, checked in %v", c.name, effect.cost, time.Since(start))
	}
}

// A name that is taken gets a number, which the dialog says before it saves.
func TestEffectNamesDoNotRepeat(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	const told = "There is an effect of this name already, so it is saved as “%s”"
	a.openEffectEditor("")
	for _, c := range [][2]string{{"Snow", "Snow 2"}, {" Snow ", "Snow 2"}, {"Lights", ""}, {"", ""}} {
		a.effectEditor.name = c[0]
		h.refresh()
		if got := a.effectRenamed(); got != c[1] || got != "" && !h.tester.HasText(trf(told, got)) {
			t.Errorf("%q becomes %q, want %q", c[0], got, c[1])
		}
	}
	first, err := saveCustomEffect("", "Lights", effectExample, &effectProgram{cost: 1})
	if err != nil {
		t.Fatal(err)
	}
	a.effectEditor.name = "Lights"
	if got := a.effectRenamed(); got != "Lights 2" {
		t.Errorf("a second one becomes %q", got)
	}
	// An effect keeps its own name.
	a.openEffectEditor(first)
	if got := a.effectRenamed(); got != "" {
		t.Errorf("saved again it becomes %q", got)
	}
	a.closeEffectEditor()
	// One may be called what the app's own is called in another language.
	currentLanguage = "zh-Hans"
	setting, err := saveCustomEffect("", "Snow", effectExample, &effectProgram{cost: 1})
	if err != nil {
		t.Fatal(err)
	}
	currentLanguage = defaultLanguage
	a.settings.BackdropEffect = setting
	a.settingsUI.open = true
	h.refresh()
	a.trySetting(settingsPageAppearance, "Background effect")
	h.refresh()
	if !h.tester.HasText("Snow 2") {
		t.Errorf("the list has two of the name Snow: %q", h.texts())
	}
}

// The editors of a theme and of an effect open over Settings, which is there
// again, or still, when they close.
func TestSettingsStaysUnderItsEditors(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.trySetting(settingsPageAppearance, "Theme")
	h.refresh()
	settings := func() bool {
		for _, info := range h.tester.AccessAll() {
			if info.Role == ui.RoleDialog && info.Name == "Settings" {
				return true
			}
		}
		return false
	}
	if !settings() {
		t.Fatal("Settings is not open")
	}
	var customize []ui.Rect
	for _, info := range h.tester.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "Customize" {
			customize = append(customize, info.Bounds)
		}
	}
	if len(customize) != 2 {
		t.Fatalf("%d buttons to customize, want one for the theme and one for the effect", len(customize))
	}
	shots := os.Getenv("MYGO_SHOTS")
	for i, open := range []func() bool{
		func() bool { return a.settingsUI.themeEditorOpen },
		func() bool { return a.effectEditor.open },
	} {
		h.tester.ClickAt(customize[i].Center())
		h.refresh()
		if !open() || !a.settingsUI.open {
			t.Fatalf("editor %d open: %v, Settings: %v", i, open(), a.settingsUI.open)
		}
		if shots != "" {
			h.tester.Advance(time.Second)
			saveScreenshot(t, shots, fmt.Sprint("settings-editor-", i), h.tester)
		}
		// Beside the editor lies its backdrop, not that of Settings.
		h.tester.ClickAt(ui.Point{X: 5, Y: 400})
		h.refresh()
		if !a.settingsUI.open {
			t.Fatalf("a click beside editor %d closes Settings", i)
		}
		if open() {
			h.tester.Key(0, ui.KeyEscape)
			h.refresh()
		}
		if open() || !a.settingsUI.open || !settings() {
			t.Fatalf("after Escape editor %d open: %v, Settings: %v", i, open(), a.settingsUI.open)
		}
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.settingsUI.open {
		t.Fatal("Escape no longer closes Settings")
	}
}
