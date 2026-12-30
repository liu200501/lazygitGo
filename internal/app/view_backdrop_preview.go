package app

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The preview of the effect dialog: the effect running, in either theme, at any
// speed and amount and any moment, and how sharp it will be in the window.

// effectPreview is how the dialog plays the effect.
type effectPreview struct {
	dark          bool
	speed, amount float64
	// seconds is how far it has played, and painted when it last did.
	seconds float64
	painted time.Time
	screen  effectScreen
	// full has it fill the whole screen, and cover has the window do so.
	full  bool
	cover func(bool)
}

// effectScreen is the window an effect will fill, in logical pixels, and how it is
// painted.
type effectScreen struct {
	w, h, scale float32
	gpu         bool
}

// skip moves the preview on by so many seconds.
func (v *effectPreview) skip(seconds float64) { v.seconds += seconds }

// play moves it on to now and returns the seconds to show. calm is an effect that
// must not run faster than usual.
func (v *effectPreview) play(now time.Time, still, calm bool) float64 {
	if past := now.Sub(v.painted); !still && !v.painted.IsZero() && past < time.Second {
		speed := v.speed
		if calm {
			speed = min(speed, 1)
		}
		v.seconds += past.Seconds() * speed
	}
	v.painted = now
	return v.seconds
}

// effectPreviewPane is the effect running, with its controls.
func (a *app) effectPreviewPane() {
	state := &a.effectEditor
	view := &state.preview
	effectStep("Preview", func() {
		effectPreviewThemes(view)
		iconButton("View full screen", "Watch the effect on the whole screen", fullscreenIcon,
			func() bool { return !a.effectPlays() }, a.enterEffectFull)
	})
	type playing struct {
		program *effectProgram
		full    bool
	}
	ui.Box().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(live(func() playing {
			if a.effectFlashes() != "" {
				return playing{}
			}
			return playing{state.program, view.full}
		}), func(now playing) {
			ui.Box().Label(tr("Preview")).Style(s.Width(s.Fill), s.Height(230), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				cornerRadius(8), s.Background(s.Palette.Background)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				if !view.full { // it plays in one place at a time
					a.paintEffectPreview(p, r, now.program)
				}
			}))
		})
		// The place where the effect is to show says that it is on its way.
		ui.Show(live(func() bool { return state.checking }), func() {
			ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
				cornerRadius(8), s.Background(s.Palette.Accent.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent)).Children(func() {
				ui.Spinner().Label(tr("Checking the code…")).Style(s.FontSize(36), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Checking the code…")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			})
		})
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() { effectPreviewSkips(view) })
	for _, tune := range []struct {
		name  string
		value *float64
	}{{"Effect speed", &view.speed}, {"Effect amount", &view.amount}} {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Text(tr(tune.name)).Style(s.Width(110), s.NoShrink(true), smallText(1))
			recordedInput(ui.Slider(bindFunc(func() float64 { return *tune.value }, func(v float64) { *tune.value = v }), minTune, maxTune)).
				Step(0.25).Label(tr(tune.name)).Style(s.Width(0), s.Grow(1))
			ui.Text(live(func() string { return fmt.Sprintf("%.2f×", *tune.value) })).Style(s.Width(42), s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	}
}

// effectPreviewThemes switches between the themes.
func effectPreviewThemes(view *effectPreview) {
	for _, theme := range []struct {
		name, hint string
		dark       bool
	}{{"Light", "Show the effect in a light theme", false}, {"Dark", "Show the effect in a dark theme", true}} {
		settingsOptionButton(tr(theme.name), func() bool { return view.dark == theme.dark }).Label(tr(theme.name)).Tooltip(tr(theme.hint)).
			OnClick(handler(func() { view.dark = theme.dark }))
	}
}

// effectPreviewSkips go to another moment.
func effectPreviewSkips(view *effectPreview) {
	iconButton("Start over", "Play the effect from its first moment", undoIcon, nil, func() { view.seconds = 0 })
	for _, skip := range []struct {
		name    string
		seconds float64
	}{{"+10 s", 10}, {"+1 min", 60}} {
		smallTextButton(navButton(skip.name)).Tooltip(tr("Skip ahead, to see what happens later")).OnClick(handler(func() { view.skip(skip.seconds) }))
	}
}

// effectPlays reports whether there is an effect to see in the preview.
func (a *app) effectPlays() bool {
	state := &a.effectEditor
	return state.open && state.program != nil && state.program.fault == "" && a.effectFlashes() == ""
}

// enterEffectFull shows the preview on the whole screen.
func (a *app) enterEffectFull() {
	view := &a.effectEditor.preview
	view.full, view.cover = true, a.markdownFullScreen()
	view.cover(true)
}

// leaveEffectFull goes back to the dialog, and the window to how it was.
func (a *app) leaveEffectFull() {
	view := &a.effectEditor.preview
	if view.cover != nil {
		view.cover(false)
	}
	view.full, view.cover = false, nil
}

// effectFullPreview is the preview on the whole screen.
func (a *app) effectFullPreview() {
	state := &a.effectEditor
	view := &state.preview
	modalOverlay(func() bool { return view.full && a.effectPlays() }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.leaveEffectFull))
		back.Children(func() {
			ui.Box().Label(tr("Preview")).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Background(s.Palette.Background)).
				Draw(safeDraw(func(p *ui.Painter, r ui.Rect) { a.paintEffectPreview(p, r, state.program) }))
			ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(20), s.Justify(s.Center)).Children(func() {
				ui.Row().Role(ui.RoleToolbar).Label(tr("Preview")).Style(s.Align(s.Center), s.Gap(8), s.Padding(8, 10),
					cornerRadius(10), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					effectPreviewThemes(view)
					effectPreviewSkips(view)
					iconButton("Exit full screen", "Escape", exitFullscreenIcon, nil, a.leaveEffectFull)
				})
			})
		})
	})
}

// paintEffectPreview paints the preview, and notes what window the effect is for.
func (a *app) paintEffectPreview(p *ui.Painter, r ui.Rect, program *effectProgram) {
	state := &a.effectEditor
	view := &state.preview
	if program == nil || program.fault != "" {
		return
	}
	window := backdropSheetOr(r)
	if screen := (effectScreen{window.W, window.H, p.Scale(), p.Accelerated()}); screen != view.screen && a.update != nil {
		go a.update(func() { state.preview.screen = screen })
	}
	theme := p.Theme()
	if theme.Dark != view.dark {
		theme = a.effectPreviewTheme(view.dark)
	}
	seconds := view.play(p.Now(), p.ReduceMotion(), program.flash == flashFast)
	if !p.ReduceMotion() {
		p.AnimationFrameRate(backdropRate)
	}
	strength := float32(1)
	if !view.dark {
		// As it shows behind Home.
		strength = float32(a.settings.BackdropTunes[state.setting].day(state.setting))
	}
	radius := chromeRadius(8)
	if view.full {
		radius = 0
	}
	clipPaint(p, r, radius, func() {
		p.Fill(r, theme.Background, 0)
		// The moment is the Time the code sees.
		shown := math.Mod(seconds+effectStart, effectAround)
		if program.script != nil {
			shown = seconds
			program.paintScript(p, r, r, 0, scriptNow(p, theme, r, max(seconds, 0.001), view.amount), strength)
		} else {
			program.paintIn(p, theme, r, seconds, float32(view.amount), strength)
		}
		moment := ui.ShapeText(fmt.Sprintf("Time %.0f", shown), s.FontSize(11), 0)
		w, h := moment.Width+12, moment.Height+6
		label := ui.Rect{X: r.X + r.W - w - 8, Y: r.Y + r.H - h - 8, W: w, H: h}
		p.Fill(label, theme.Background.Alpha(0.75), 5)
		p.Text(moment, label.X+6, label.Y+3, theme.TextMuted)
	})
	if fault := program.fault; fault != "" && a.update != nil {
		go a.update(func() {
			if state.program == program {
				state.fault = fault
				a.leaveEffectFull()
			}
		})
	}
}

// effectPreviewTheme is the user's own theme for the light or the dark.
func (a *app) effectPreviewTheme(dark bool) *ui.Theme {
	settings := a.settings
	theme := previewTheme(settings, dark)
	if theme.Dark == dark {
		return theme
	}
	// The theme in use has one side only, and another stands in for it.
	settings.Theme = "System"
	return previewTheme(settings, dark)
}

// effectSharpness tells how sharp a program is in a window.
type effectSharpness struct {
	// lines are what to say of it, and soft that it is worth making it lighter.
	lines string
	soft  bool
}

// sharpness works that out, "" while the window is not known.
func (e *effectProgram) sharpness(on effectScreen) effectSharpness {
	if on.w <= 0 || on.h <= 0 {
		return effectSharpness{}
	}
	if e.script != nil {
		return effectSharpness{lines: trf("It is drawn as sharp as the window is. A picture takes %d of at most %d steps.", e.script.steps, scriptFrameLimits.Steps)}
	}
	full := float64(on.w*on.scale) * float64(on.h*on.scale)
	work := effectWork
	if !on.gpu {
		work = effectWorkCPU
	}
	var told effectSharpness
	look := func(name string, cost, sittings int, w, h int) {
		line := ""
		switch share := math.Sqrt(float64(w) * float64(h) / full); {
		case w == 0:
			line, told.soft = trf("%s is too much work to show in this window: it takes %d steps for each pixel.", name, cost), true
		case share < 0.99:
			line = trf("In this window %s is drawn at %d×%d and scaled up, so it looks soft. It takes %d steps for each pixel, and up to %d stay sharp.",
				name, w, h, cost, int(work*float64(sittings)/full))
			told.soft = told.soft || share < 0.5
		default:
			line = trf("%s is sharp in this window: %d steps for each pixel.", name, cost)
		}
		if told.lines != "" {
			told.lines += "\n"
		}
		told.lines += line
	}
	w, h := e.canvasSize(on.w, on.h, on.scale, on.gpu)
	look("Effect", e.cost, 1, w, h)
	if e.still != nil {
		w, h = e.still.canvasSize(on.w, on.h, on.scale, on.gpu)
		look(effectStillFunc, e.still.cost, stillSittings, w, h)
	} else if told.soft {
		told.lines += "\n" + tr("Put what does not move into a function Still, which is drawn only once.")
	}
	return told
}

// effectSharpnessNote says it under the preview.
func (a *app) effectSharpnessNote(program *effectProgram) {
	ui.DynamicOn(live(func() effectSharpness { return program.sharpness(a.effectEditor.preview.screen) }), func(now effectSharpness) {
		if now.lines == "" {
			return
		}
		tint := s.Palette.TextMuted
		if now.soft {
			tint = s.Palette.Warning
		}
		ui.Text(now.lines).Selectable().Style(s.Width(s.Fill), s.TextColor(tint), smallText(1))
		if now.soft {
			iconTextButton("Copy a prompt to make it sharper", "Ask the assistant for an effect that is less work", copyIcon, false,
				func() {
					a.copyEffectText(effectLighterPrompt(now.lines, a.effectEditor.checked), "Paste it into any AI assistant")
				})
		}
	})
}
