package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// slowSpinnerClock lets a test pass the wait before a spinner shows.
func slowSpinnerClock(t *testing.T) (pass func(time.Duration)) {
	t.Helper()
	now := time.Now()
	spinnerClock = func() time.Time { return now }
	t.Cleanup(func() { spinnerClock = time.Now })
	return func(d time.Duration) { now = now.Add(d) }
}

func TestHeaderNamesTheRunningAction(t *testing.T) {
	pass := slowSpinnerClock(t)
	h := menuTestApp(t)
	release := make(chan struct{})
	h.app.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	h.refresh()
	if h.tester.HasText("Pushing the branch…") {
		t.Fatal("a quick action would flicker")
	}
	pass(spinnerDelay)
	h.refresh()
	badge, ok := h.tester.Find("Repository header: Pushing the branch…")
	if !ok || badge.Y > 60 {
		t.Fatalf("the header does not name the action: %v %v; %q", badge, ok, h.texts())
	}
	// The header alone names it.
	named := 0
	for _, text := range h.texts() {
		if text == "Pushing the branch…" {
			named++
		}
	}
	if named != 1 {
		t.Fatalf("the action is named %d times", named)
	}
	if !h.app.remoteActionRunning("Pushed")() || h.app.remoteActionRunning("Fetched")() {
		t.Fatal("the wrong header button turns")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.app.actionStarted = time.Now().Add(-8 * time.Second)
		for _, language := range []string{"en", "zh-Hans"} {
			h.app.settings.Language = language
			currentLanguage = language
			h.app.actionVerb, h.app.actionDoing = workingVerb(tr("Pushed the branch"))
			h.refresh()
			h.tester.Advance(time.Second)
			h.refresh()
			saveScreenshot(t, shots, "working-"+language, h.tester)
		}
		h.app.settings.Language, currentLanguage = "en", "en"
	}
	close(release)
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
	pass(spinnerMinShown)
	h.refresh()
	for _, text := range h.texts() {
		if strings.Contains(text, "Pushing the branch") && !strings.Contains(text, "git") {
			t.Fatalf("still shown: %q", text)
		}
	}
}

func TestAPressedButtonTurnsWhileItsActionIsSlow(t *testing.T) {
	pass := slowSpinnerClock(t)
	h := menuTestApp(t)
	var none *actionRun
	if none.slow() {
		t.Fatal("a button nobody pressed turns")
	}
	release := make(chan struct{})
	h.app.beginRepositoryActionMessage("", "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	run := startedAction
	h.app.workingShown()
	if run.slow() {
		t.Fatal("it turns at once")
	}
	pass(spinnerDelay)
	if !run.slow() {
		t.Fatal("it does not turn")
	}
	h.app.actionStarted = h.app.actionStarted.Add(time.Second)
	if run.slow() {
		t.Fatal("it turns for another action")
	}
	close(release)
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
}

func TestWorkingLineRunsAcrossItsWidth(t *testing.T) {
	for ms := int64(0); ms < 1600; ms += 50 {
		x, length := workingLineSegment(100, time.UnixMilli(ms))
		if x < 0 || length < 0 || x+length > 100.01 {
			t.Fatalf("at %d ms: %v + %v", ms, x, length)
		}
	}
	if x, length := workingLineSegment(100, time.UnixMilli(800)); x < 20 || length < 25 {
		t.Fatalf("half way: %v + %v", x, length)
	}
}

// Running work takes the accent of the theme until the settings name a color.
func TestWorkingColorFollowsTheThemeUntilOneIsChosen(t *testing.T) {
	pass := slowSpinnerClock(t)
	t.Cleanup(func() { setWorkingColor(defaultSettings()) })
	h := menuTestApp(t)
	for _, name := range []string{"Tokyo Night", "GitHub Light"} {
		theme := themeForSettings(appSettings{Theme: name}, true)
		if got := workingColor(theme); got != theme.Accent {
			t.Fatalf("%s: running work is %v, want the accent %v", name, got, theme.Accent)
		}
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	for _, label := range []string{"Custom working color", "Black"} {
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	if h.app.settings.WorkingColor != "#000000" || h.app.settings.Accent != "" {
		t.Fatalf("chose working %q, accent %q", h.app.settings.WorkingColor, h.app.settings.Accent)
	}
	h.tester.Key(0, ui.KeyEscape)
	h.app.settings.WorkingColor = "Teal"
	h.app.settingsChanged()
	h.refresh()
	if got := workingColor(ui.DarkTheme()); got != accentChoices["Teal"] {
		t.Fatalf("running work is %v, want teal", got)
	}
	shots := os.Getenv("MYGO_SHOTS")
	if shots != "" {
		saveScreenshot(t, shots, "working-color-settings", h.tester)
	}
	if err := h.tester.Click("Close settings"); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	h.app.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	h.refresh()
	pass(spinnerDelay)
	h.refresh()
	if shots != "" {
		saveScreenshot(t, shots, "working-color-header", h.tester)
	}
	if !rectHasColor(h.tester, "Repository header: Pushing the branch…", accentChoices["Teal"]) {
		t.Error("the header does not draw running work in the chosen color")
	}
	close(release)
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })

	h.app.resetSettingsToDefaults()
	if got := workingColor(ui.DarkTheme()); got != ui.DarkTheme().Accent {
		t.Fatalf("after a reset running work is %v, want the accent", got)
	}

	if got := normalizeSettings(appSettings{WorkingColor: "#12AbEF"}).WorkingColor; got != "#12abef" {
		t.Fatalf("a custom color became %q", got)
	}
	if got := normalizeSettings(appSettings{WorkingColor: "Chartreuse"}).WorkingColor; got != "" {
		t.Fatalf("an unknown color became %q", got)
	}
}

// The test button shows the marks for a moment, and starts no work.
func TestWorkingColorTestButtonShowsAPreview(t *testing.T) {
	t.Cleanup(func() { setWorkingColor(defaultSettings()) })
	h := menuTestApp(t)
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	const preview = "Working color preview"
	press := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	if _, ok := h.tester.Find(preview); ok {
		t.Fatal("the preview shows before it is asked for")
	}
	press("Test the working color")
	if !rectHasColor(h.tester, preview, themeForSettings(h.app.settings, true).Accent) {
		t.Fatal("the preview is not in the theme's accent")
	}
	h.app.settings.WorkingColor = "Orange"
	h.app.settingsChanged()
	h.refresh()
	if !rectHasColor(h.tester, preview, accentChoices["Orange"]) {
		t.Fatal("the preview does not follow the color chosen")
	}
	if h.app.working() || h.app.workingShown() {
		t.Fatal("the test started work")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "working-color-test", h.tester)
	}
	if _, ok := h.tester.Find("Working color: Teal"); ok {
		t.Fatal("the working color repeats the accent's swatches")
	}
	// A second press starts the time over.
	h.tester.Advance(workingPreviewShown - time.Second)
	press("Test the working color")
	h.tester.Advance(2 * time.Second)
	h.refresh()
	if _, ok := h.tester.Find(preview); !ok {
		t.Fatal("the second press did not start the time over")
	}
	h.tester.Advance(workingPreviewShown)
	h.refresh()
	if _, ok := h.tester.Find(preview); ok {
		t.Fatal("the preview stays")
	}
}
