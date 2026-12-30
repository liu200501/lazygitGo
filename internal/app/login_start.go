package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Opening at login belongs to the system, which also lets the user turn it off
// in its own settings. So nothing is stored here: the switch shows what the
// system says.

// loginItem is the part of MyGo's application that starts it at login.
type loginItem interface {
	SetOpenAtLogin(bool) error
	OpenAtLogin() bool
}

var systemLogin loginItem = mygo.App

// loginStartAvailable is false in a development build: the system would start a
// temporary executable that is gone by then.
var loginStartAvailable = func() bool { return !mygo.IsDev() }

const loginStartLabel = "Open lazygitGo when I log in"

// loginStartState is what Settings shows: the system's answer when it was last
// asked, and why the last change did not happen.
type loginStartState struct {
	on      bool
	problem string
}

func (a *app) readLoginStart() {
	a.loginStart.on = loginStartAvailable() && systemLogin.OpenAtLogin()
}

func (a *app) setLoginStart(on bool) {
	if !loginStartAvailable() {
		return
	}
	err := systemLogin.SetOpenAtLogin(on)
	a.readLoginStart()
	a.loginStart.problem = ""
	switch {
	case err != nil:
		a.loginStart.problem = loginStartRefusal(err)
	case a.loginStart.on != on:
		a.loginStart.problem = tr("The system did not keep this change.")
	}
}

func loginStartRefusal(err error) string {
	reason := strings.TrimPrefix(err.Error(), "mygo: ")
	if strings.Contains(reason, "System Settings > General > Login Items") {
		return tr("macOS asks for your permission first: allow lazygitGo in System Settings > General > Login Items.")
	}
	return trf("The system did not accept this change: %s", reason)
}

func (a *app) loginStartSetting() {
	a.readLoginStart()
	available := loginStartAvailable()
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
			value := settingsRefusable(func() bool { return a.loginStart.on }, a.setLoginStart)
			revealSetting(recordedInput(ui.Switch(value, "")).Disabled(!available).Label(tr(loginStartLabel)).
				Tooltip(tr("Start lazygitGo with the computer, ready in the tray")), loginStartLabel)
			ui.Text(tr(loginStartLabel)).Style(s.SingleLine(true), smallText(1))
		})
		fieldProblem(func() string { return a.loginStart.problem })
		note := "It starts hidden in the tray and does not take the focus."
		if !available {
			note = "This is a development build, which cannot open at login. The installed app can."
		} else if !trayReady {
			note = "This system has no tray, so the window opens at login, behind the one you are using."
		}
		settingsNote(tr(note), 1).Style(s.MaxWidth(480))
	})
}

// startedAtLogin reports whether the system started the app for the login, so
// that nobody is waiting for its window.
func startedAtLogin(path string) bool { return path == "" && mygo.App.WasOpenedAtLogin() }

// settleLoginStart leaves a window made hidden in the tray, or shows it without
// the focus where only the window can be reached.
func settleLoginStart(window interface{ ShowInactive() }) {
	if !trayReady {
		window.ShowInactive()
		return
	}
	hideApplication()
}

// applicationHidden is set while macOS has the whole app hidden, which leaves
// the keyboard with the program used before.
var applicationHidden bool

// hideSystemApplication and showSystemApplication are macOS's Hide and its
// undoing, nil elsewhere, where a hidden window is enough.
var hideSystemApplication, showSystemApplication = func() (hide, show func()) {
	if runtime.GOOS != "darwin" {
		return nil, nil
	}
	return func() { mygo.App.Hide() }, func() { mygo.App.Show() }
}()

func hideApplication() {
	if hideSystemApplication != nil {
		applicationHidden = true
		hideSystemApplication()
	}
}

// unhideApplication comes before showing a window: one of a hidden app stays
// out of sight.
func unhideApplication() {
	if applicationHidden {
		applicationHidden = false
		showSystemApplication()
	}
}
