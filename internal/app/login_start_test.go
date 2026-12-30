package app

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

type fakeLogin struct {
	on     bool
	err    error
	ignore bool
	sets   []bool
}

func (l *fakeLogin) OpenAtLogin() bool { return l.on }
func (l *fakeLogin) SetOpenAtLogin(on bool) error {
	l.sets = append(l.sets, on)
	if l.err == nil && !l.ignore {
		l.on = on
	}
	return l.err
}

func useFakeLogin(t *testing.T, available bool) *fakeLogin {
	t.Helper()
	login := &fakeLogin{}
	previous, previousAvailable := systemLogin, loginStartAvailable
	t.Cleanup(func() { systemLogin, loginStartAvailable = previous, previousAvailable })
	systemLogin, loginStartAvailable = login, func() bool { return available }
	return login
}

func TestLoginSwitchShowsWhatTheSystemSays(t *testing.T) {
	login := useFakeLogin(t, true)
	a := newApp(nil)
	tester := ui.NewTester(a.loginStartSetting, 700, 240)
	defer tester.Close()
	tester.Frame()
	click := func() {
		t.Helper()
		if err := tester.Click(tr(loginStartLabel)); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	if a.loginStart.on || len(login.sets) != 0 {
		t.Fatal("opening at login must be off until it is asked for")
	}
	click()
	if !login.on || !a.loginStart.on || a.loginStart.problem != "" {
		t.Fatalf("system %v, shown %v, problem %q", login.on, a.loginStart.on, a.loginStart.problem)
	}
	// Turned off in the system's own settings meanwhile.
	login.on = false
	a.readLoginStart()
	redraw()
	tester.Frame()
	if a.loginStart.on {
		t.Fatal("the switch shows a state the system does not have")
	}
	login.err = errors.New("mygo: no .app bundle")
	click()
	if a.loginStart.on || a.loginStart.problem != trf("The system did not accept this change: %s", "no .app bundle") {
		t.Fatalf("shown %v, problem %q", a.loginStart.on, a.loginStart.problem)
	}
	login.err, login.ignore = nil, true
	click()
	if a.loginStart.on || a.loginStart.problem == "" {
		t.Fatal("a change the system dropped was shown as made")
	}
	if !slices.Equal(login.sets, []bool{true, true, true}) {
		t.Fatalf("asked for %v", login.sets)
	}
}

func TestDevelopmentBuildNeverTouchesLoginItems(t *testing.T) {
	login := useFakeLogin(t, false)
	login.on = true
	a := newApp(nil)
	a.setLoginStart(true)
	a.readLoginStart()
	if len(login.sets) != 0 || a.loginStart.on {
		t.Fatal("a development build used the system's login items")
	}
}

type inactiveWindow struct{ shows int }

func (w *inactiveWindow) ShowInactive() { w.shows++ }

func TestLoginStartHidesOnlyWithATray(t *testing.T) {
	previous := trayReady
	t.Cleanup(func() { trayReady = previous })
	calls := withoutSystemHide(t)
	window := &inactiveWindow{}
	trayReady = true
	settleLoginStart(window)
	if window.shows != 0 || !slices.Equal(*calls, []string{"hide"}) {
		t.Fatalf("with a tray: shown %d times, %v", window.shows, *calls)
	}
	*calls = nil
	trayReady = false
	settleLoginStart(window)
	if window.shows != 1 || len(*calls) != 0 {
		t.Fatalf("without a tray: shown %d times, %v", window.shows, *calls)
	}
}

func TestLoginArgumentIsNoPath(t *testing.T) {
	const login = "--mygo-opened-at-login"
	if path := launchPath([]string{login}); path != "" {
		t.Fatalf("opened %q", path)
	}
	if startedAtLogin("/work/project") {
		t.Fatal("a launch with a repository must show its window")
	}
}
