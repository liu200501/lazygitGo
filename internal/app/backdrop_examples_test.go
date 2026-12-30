package app

import (
	"context"
	"os"
	"testing"
	"time"
)

// Every example passes the check, and none of them flashes.
func TestEffectExamplesWork(t *testing.T) {
	checksEffectsApart(t)
	for _, sample := range effectSamples() {
		t.Run(sample.name, func(t *testing.T) {
			// One at a time, and again where a busy computer had no time to tell
			// whether it flashes.
			program, err := buildEffect(context.Background(), sample.source, "")
			for tries := 1; tries < 3 && err == nil && program.flash == flashUnsure; tries++ {
				program, err = buildEffect(context.Background(), sample.source, "")
			}
			if err != nil || program.fault != "" || program.flash != flashSteady {
				t.Errorf("%+v, %v", program, err)
			}
		})
	}
}

// The examples can be switched at any time. Only code of the user's own is asked about.
func TestEffectExamplesAreSwitched(t *testing.T) {
	waitsForScripts(t)
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.openEffectEditor("")
	h.refresh()
	choose := func(name string) {
		t.Helper()
		h.clickAndSettle(t, "Examples")
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "effect-examples-menu", h.tester)
		}
		h.chooseMenuItem(t, name)
		h.refresh()
	}
	for _, sample := range effectSamples() {
		choose(backdropName(sample.name))
		if a.confirm != nil || a.effectSampleNow() != sample.name || !h.tester.HasText(backdropName(sample.name)) {
			t.Fatalf("%s is not on show, but %q", sample.name, a.effectSampleNow())
		}
	}
	choose("Space")
	h.waitFor(t, "effect", a.effectReady)
	h.refresh()
	for range 60 {
		h.tester.Advance(time.Second / 10)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "effect-examples", h.tester)
	}
	const typed = "package main\n// half done"
	a.effectEditor.source = typed
	h.refresh()
	for _, replace := range []bool{false, true} {
		choose("Misty mountains")
		if a.confirm == nil || a.effectEditor.source != typed {
			t.Fatal("it does not ask first")
		}
		if replace {
			a.acceptConfirm()
		} else {
			a.cancelConfirm()
		}
		h.refresh()
		if got := a.effectSampleNow() == "Misty mountains"; got != replace {
			t.Errorf("replaced: %v, want %v", got, replace)
		}
	}
}
