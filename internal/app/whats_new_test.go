package app

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestUnseenNewsLeavesOutWhatWasSeen(t *testing.T) {
	var news []featureNews
	for _, id := range []string{"e", "d", "c", "b", "a"} {
		news = append(news, featureNews{id: id})
	}
	for _, c := range []struct {
		seen []string
		want string
	}{{nil, "edc"}, {[]string{"a", "b", "c"}, "ed"}, {[]string{"d"}, "ecb"}, {[]string{"a", "b", "c", "d", "e", "gone"}, ""}} {
		got := ""
		for _, feature := range unseenNews(slices.Clone(news), c.seen) {
			got += feature.id
		}
		if got != c.want {
			t.Errorf("after %v: %q, want %q", c.seen, got, c.want)
		}
	}
}

// The list is written by hand.
func TestWhatsNewIsWellFormed(t *testing.T) {
	if len(whatsNew()) == 0 {
		t.Error("no features")
	}
	ids := map[string]bool{}
	for _, feature := range whatsNew() {
		if feature.id == "" || ids[feature.id] || feature.icon == nil {
			t.Errorf("%q needs an icon and an id of its own, not %q", feature.title, feature.id)
		}
		ids[feature.id] = true
		for _, text := range []string{feature.title, feature.text} {
			for _, choice := range i18n.Choices[1:] {
				if i18n.Catalog(choice.Code)[text] == "" {
					t.Errorf("%s has no translation of %q", choice.Code, text)
				}
			}
		}
	}
}

// The terminals are a page of their own, which the dialog must not cover.
func TestNewsOfTheTerminalsLeadsThere(t *testing.T) {
	a, _ := newsPicker(t, true)
	opened := false
	a.openTerminalsPage = func() { opened = true }
	a.openWhatsNew()
	i := slices.IndexFunc(whatsNew(), func(feature featureNews) bool { return feature.id == "agent-terminals" })
	whatsNew()[i].try(a)
	if !opened || a.whatsNewOpen {
		t.Errorf("opened %v, the dialog still there %v", opened, a.whatsNewOpen)
	}
}

func newsPicker(t *testing.T, recents bool) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
	a.pathUserData = t.TempDir()
	a.settingsLoaded = true
	a.historyLoaded = true
	if recents {
		a.recentRepositories = []recentRepository{{Path: "/work/project", LastOpened: timeNow()}}
	}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	return a, tt
}

func TestHomeTellsOfNewFeaturesOnce(t *testing.T) {
	(&fakeHost{}).use(t)
	const flit = "Flit, our own code search engine, is faster"
	a, tt := newsPicker(t, true)
	opened := false
	a.openTerminalsPage = func() { opened = true }
	// One of those Home shows, which leads to the terminals.
	first := whatsNew()[slices.IndexFunc(whatsNew(), func(feature featureNews) bool { return feature.id == "sub-agents" })]
	if !tt.HasText(first.title) {
		t.Fatalf("no news on Home: %q", tt.Texts())
	}
	if _, ok := tt.Find("Try " + flit); ok {
		t.Error("offers to search code with no repository open")
	}
	// Trying one leaves the others there.
	if err := tt.Click("Try " + first.title); err != nil {
		t.Fatal(err)
	}
	if !opened {
		t.Fatal("Try did not open the terminals")
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Close what's new"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if tt.HasText(first.title) {
		t.Error("the card stays after it is closed")
	}
	if kept := loadAppSettings(a.pathUserData).NewsSeen; len(kept) != len(whatsNew()) {
		t.Errorf("the settings keep %q as seen", kept)
	}
	// The way back at the foot lists every feature, over Home.
	if err := tt.Click("What's new"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText(first.title) || !tt.HasText("Absorb staged changes") || !a.modalOpen() {
		t.Errorf("the dialog does not list the features: %q", tt.Texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "whats-new", tt)
	}
	// All of it can be reached by scrolling where it does not fit.
	last := whatsNew()[len(whatsNew())-1].title
	tt.Resize(1280, 460)
	tt.Frame()
	if testControlFullyVisible(tt, last) {
		t.Errorf("%q shows without scrolling: the window is too tall for this test", last)
	}
	tt.Scroll(ui.Point{X: 640, Y: 230}, 0, 6000)
	tt.Frame()
	tt.Frame()
	if !testControlFullyVisible(tt, last) {
		t.Errorf("%q cannot be scrolled to", last)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "whats-new-scrolled", tt)
	}
	tt.Resize(1280, 800)
	tt.Frame()
	if _, ok := tt.Find("Try Absorb staged changes"); ok {
		t.Error("offers to try what needs a repository, with none open")
	}
	tt.Key(0, ui.KeyEscape)
	if a.whatsNewOpen {
		t.Error("Escape leaves the dialog open")
	}
	// A later feature is told of alone.
	a.settings.NewsSeen = slices.DeleteFunc(slices.Clone(a.settings.NewsSeen), func(id string) bool { return id == "issues" })
	redraw()
	tt.Frame()
	if !tt.HasText("A page for issues") || tt.HasText(first.title) {
		t.Errorf("a new feature is not told of alone: %q", tt.Texts())
	}
	a.whatsNewDone()
	a.resetSettingsToDefaults()
	if a.whatsNewUnseen() {
		t.Error("resetting the settings brings the news back")
	}
}

func TestANewUserIsNotToldWhatIsNew(t *testing.T) {
	a, tt := newsPicker(t, false)
	if tt.HasText(a.newsInOrder()[0].title) {
		t.Error("news for a first run")
	}
	a.skipNewsForNewUser()
	a.recentRepositories = []recentRepository{{Path: "/work/project", LastOpened: timeNow()}}
	if a.whatsNewUnseen() {
		t.Error("news after the first repository is opened")
	}
}

// In a window too short for it, Home scrolls to the end of the card.
func TestShortHomeScrollsToTheNews(t *testing.T) {
	for name, setup := range map[string]struct{ recents, stacked bool }{
		"stacked": {true, true}, "no recent": {false, false},
	} {
		t.Run(name, func(t *testing.T) {
			a, tt := newsPicker(t, true)
			last := unseenNews(a.newsInOrder(), nil)
			title := last[len(last)-1].title
			a.pickerStacked = setup.stacked
			a.settings.HomeRecentHidden = !setup.recents
			tt.Resize(1024, 440)
			redraw()
			tt.Frame()
			bottom := float32(440 - pickerFooterHeight)
			before, ok := tt.Find(title)
			if !ok || before.Y+before.H <= bottom {
				t.Fatalf("the news already shows at %+v: the window is not short enough", before)
			}
			tt.Scroll(ui.Point{X: before.X + 20, Y: 200}, 0, 2000)
			tt.Advance(time.Second)
			tt.Frame()
			after, ok := tt.Find(title)
			if !ok || after.Y+after.H > bottom || after.Y < pickerHeaderHeight {
				if !setup.stacked {
					t.Fatalf("the news is at %+v after scrolling, and the page ends at %v", after, bottom)
				}
				if after.Y >= before.Y {
					t.Fatalf("the page did not scroll: %+v", after)
				}
			}
		})
	}
}

// Beside the recent repositories, the launcher and its news fit the window: the
// page has no scroll bar of its own.
func TestHomeNewsDoesNotMakeThePageScroll(t *testing.T) {
	a, tt := newsPicker(t, true)
	a.openWorkbenchTab = func() {}
	for _, language := range []string{"en", "zh-Hans", "ja", "es", "fr"} {
		a.settings.Language = language
		a.settingsChanged()
		for _, height := range []float32{700, 749, 750, 799, 800, 849, 850, 1000} {
			tt.Resize(1280, height)
			for range 3 {
				redraw()
				tt.Frame()
			}
			before, ok := tt.Find(tr("Browse folder"))
			if !ok {
				t.Fatalf("%s: Home is not drawn", language)
			}
			tt.Scroll(ui.Point{X: before.X + 20, Y: before.Y + 80}, 0, 500)
			tt.Frame()
			if after, _ := tt.Find(tr("Browse folder")); after.Y != before.Y {
				t.Errorf("%s at %v high: Home scrolls by %v", language, height, before.Y-after.Y)
				tt.Scroll(ui.Point{X: before.X + 20, Y: before.Y + 80}, 0, -500)
				tt.Frame()
			}
			if shown := tt.HasText(tr(a.newsInOrder()[0].title)); shown != (height >= 750) {
				t.Errorf("%s at %v high: news shown %v", language, height, shown)
			}
			if language == "zh-Hans" && height == 800 {
				hostedShot(t, "home-zh", tt)
			}
		}
	}
	a.settings.Language = "en"
	a.settingsChanged()
}

// The card's motion plays, ends by itself and is played again by the pointer.
func TestWhatsNewMotionEnds(t *testing.T) {
	before := modalMotionEnabled
	modalMotionEnabled = true
	t.Cleanup(func() { modalMotionEnabled = before })
	a, tt := newsPicker(t, true)
	card := func() ui.Rect {
		first, ok := tt.Find(a.newsInOrder()[0].title)
		if !ok {
			t.Fatalf("no news on Home: %q", tt.Texts())
		}
		return first
	}
	tt.Advance(1100 * time.Millisecond)
	tt.Frame()
	if a.newsIntro.start.IsZero() || a.newsIntro.over {
		t.Fatalf("the motion is not under way: %+v", a.newsIntro)
	}
	hostedShot(t, "whats-new-motion", tt)
	tt.Advance(newsLaps * newsLap)
	tt.Frame()
	if !a.newsIntro.over {
		t.Fatalf("the motion did not end: %+v", a.newsIntro)
	}
	hostedShot(t, "whats-new-rest", tt)
	rect := card()
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Frame()
	tt.MoveTo(ui.Point{X: rect.X + 5, Y: rect.Y + 5})
	tt.Frame()
	if a.newsIntro.over || a.newsIntro.laps != 1 {
		t.Fatalf("the pointer did not play it again: %+v", a.newsIntro)
	}
	tt.Advance(2 * newsLap)
	tt.Frame()
	if !a.newsIntro.over {
		t.Fatal("the second motion did not end")
	}
}

// The newest entries open the setting they tell of, with it in view.
func TestTheNewestNewsOpensItsSetting(t *testing.T) {
	for id, setting := range map[string]struct {
		page  int
		label string
	}{
		"custom-formatters":        {settingsPageEditor, "Formatters"},
		"custom-commit-tags":       {settingsPageBehavior, "Custom commit tags"},
		"custom-effects":           {settingsPageAppearance, "Background effect"},
		"sky-weather":              {settingsPageAppearance, "Background effect"},
		"medieval-country":         {settingsPageAppearance, "Background effect"},
		"cherry-and-leaves":        {settingsPageAppearance, "Background effect"},
		"working-color":            {settingsPageAppearance, "Working color"},
		"agent-sounds":             {settingsPageTerminal, "When an agent needs you"},
		"terminal-prefix-key":      {settingsPageTerminal, "Prefix key"},
		"code-snippets":            {settingsPageEditor, "Code snippets"},
		"language-server-versions": {settingsPageLSP, "Language Server Catalog"},
	} {
		t.Run(id, func(t *testing.T) {
			(&fakeHost{}).use(t)
			a, tt := newsPicker(t, true)
			i := slices.IndexFunc(whatsNew(), func(feature featureNews) bool { return feature.id == id })
			if i < 0 {
				t.Fatal("no such feature")
			}
			whatsNew()[i].try(a)
			for range 4 {
				redraw()
				tt.Frame()
			}
			if !a.settingsUI.open || a.settingsUI.page != setting.page || !testControlFullyVisible(tt, setting.label) {
				t.Errorf("settings open %v at page %d, without %q in view", a.settingsUI.open, a.settingsUI.page, setting.label)
			}
			hostedShot(t, "news-"+id, tt)
		})
	}
}

// The newest features stand first and the rest under a heading, whatever can be
// tried from where the dialog is opened.
func TestEarlierNewsStandsUnderItsOwnHeading(t *testing.T) {
	(&fakeHost{}).use(t)
	a, tt := newsPicker(t, true)
	recent := map[string]bool{}
	for _, feature := range whatsNew()[:recentNews] {
		recent[feature.id] = true
	}
	for i, feature := range a.newsInOrder() {
		if recent[feature.id] != (i < recentNews) {
			t.Errorf("%q stands at %d", feature.title, i)
		}
	}
	a.openWhatsNew()
	tt.Resize(1280, 2000)
	for range 3 {
		redraw()
		tt.Frame()
	}
	news := a.newsInOrder()
	last, okLast := tt.Find(news[recentNews-1].text)
	heading, ok := tt.Find("Earlier highlights")
	next, okNext := tt.Find(news[recentNews].text)
	if !ok || !okLast || !okNext || last.Y >= heading.Y || heading.Y >= next.Y {
		t.Errorf("last recent at %v, heading at %v, first earlier at %v", last, heading, next)
	}
	hostedShot(t, "news-groups", tt)
	a.settings.Language = "zh-Hans"
	a.settingsChanged()
	for range 3 {
		redraw()
		tt.Frame()
	}
	hostedShot(t, "news-groups-zh", tt)
	a.settings.Language = "en"
	a.settingsChanged()
}

func TestTheFlitNewsOpensCodeSearch(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.openWhatsNew()
	h.refresh()
	// Newer features stand above it.
	const try = "Try Flit, our own code search engine, is faster"
	for range 40 {
		if testControlFullyVisible(h.tester, try) {
			break
		}
		h.tester.Scroll(ui.Point{X: 640, Y: 400}, 0, 80)
		h.refresh()
	}
	if err := h.tester.Click(try); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.whatsNewOpen || a.workspaceTab != sectionCode || a.code.sidebar != codeSidebarSearch {
		t.Fatalf("dialog open %v, page %d", a.whatsNewOpen, a.workspaceTab)
	}
}
