package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/launch"
	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/jesseduffield/lazygit/pkg/app/daemon"
	"github.com/sirupsen/logrus"
	"golang.org/x/term"
)

type openState uint8

// appName is the product name window titles and the picker show.
const appName = "lazygitGo"

const (
	stateEmpty openState = iota
	stateLoading
	stateReady
	stateError
	stateCloning
)

type repositoryOpener interface {
	Open(context.Context, string) (repository.Session, error)
	// Init makes a folder a Git repository, so the picker can adopt a
	// folder that has none yet.
	Init(context.Context, string) error
}

// workspaceFolderCreator is an optional local-picker capability. Test and
// specialized openers that model virtual paths can omit it.
type workspaceFolderCreator interface {
	CreateWorkspaceFolder(context.Context, string) error
}

// Main runs the lazygitGo desktop application or its explicit headless CLI.
func Main() {
	// The process that keeps shells running while no window does.
	if code, handled := termhost.Run(os.Args[1:]); handled {
		os.Exit(code)
	}

	if code, handled := runHelpCommand(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// The background process as a command: how it is, and its end.
	if code, handled := runServerCommand(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// The commands with which an agent, or a script, uses the terminals.
	if code, handled := runTerminalCommand(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// Git's own hooks call back into lazygitGo to run its hooks; no window opens.
	if code, handled := runHookCommand(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// A background effect the user brings is first compiled in a process of its
	// own, which is this app with nothing but that to do.
	if code, handled := runEffectCheck(os.Args[1:], os.Stdin, os.Stdout); handled {
		os.Exit(code)
	}

	// Lazygit's history-editing commands invoke this executable as Git's editor.
	// Handle their short-lived todo-file instructions before any GUI or updater
	// initialization, or Git would open another lazygitGo window and hang the rebase.
	if daemon.InDaemonMode() {
		// It runs `git config` itself, which must not flash a window.
		defer executil.HideChildConsoles()()
		daemon.Handle(logrus.New().WithField("component", "git-editor"))
		return
	}

	// Typing the bare command in a terminal means "here", as `lazygitGo .`
	// does. A desktop shortcut or the Dock has no terminal on stdin and keeps
	// opening the picker. This runs before the launcher detaches, which
	// removes the terminal the check needs.
	os.Args = argsWithTerminalDefault(os.Args, term.IsTerminal(int(os.Stdin.Fd())))

	launched, err := launch.LaunchInBackground()
	if lacks, ok := errors.AsType[launch.SystemError](err); ok {
		fmt.Fprintln(os.Stderr, lacks)
		os.Exit(1)
	}
	if err != nil {
		log.Printf("Could not detach the lazygitGo launcher: %v", err)
	}
	if launched {
		return
	}
	// This process was detached itself, or started by something that was.
	termhost.HeedInterrupts()
	// Started in one of its own terminals, it is not in there.
	_ = os.Unsetenv(termhost.PaneVariable)
	termhost.ForgetForeign()
	termhost.ProgramVersion = currentAppVersion()
	// Only the window itself is limited: the agent and git-editor paths above
	// are short commands that must run at normal speed.
	applyResourceLimits()
	// MyGo includes the app name in its single-instance key.
	mygo.App.SetName(appName)
	// A command typed while lazygitGo is running forwards its path to that app's
	// tabbed window instead of creating a second process and window.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	startFaultLog()
	setupUpdater()
	// The window reads the history and settings once it exists: the data
	// directory is resolved from the application, so a first frame already
	// has the chosen theme and the recent repositories.
	opener := newSSHWorkspaceOpener(repository.Opener{})
	path := launchPath(os.Args[1:])
	// Register before Run so folders dropped on the macOS Dock icon during
	// cold launch are captured and opened once the main window is ready.
	mygo.App.OnOpenFile(safeEvent(externalOpenFiles.enqueue))
	mygo.App.OnOpenURL(safeEvent(externalOpenLinks.enqueue))
	mygo.App.OnNotificationClick(safeEvent(onNotificationClick))
	mygo.App.WhenReady(safeEvent0(func() {
		atLogin := startedAtLogin(path)
		openAppWindow(opener, path, atLogin)
		setupTray()
		if atLogin {
			settleLoginStart(mainWindow)
		}
		// The DMG has no install step: put the terminal command on PATH
		// when that needs no password, off the window's startup path.
		go func() {
			defer recoverBackgroundLog()
			ensureCLICommand()
		}()
	}))
	// The end of the session ends the app here, and Run does not return.
	mygo.App.OnWillQuit(safeEvent(func(*mygo.QuitEvent) { endEffectShown() }))
	runErr := mygo.App.Run()
	endEffectShown()
	// OnClosed has already cancelled every page's queue. Let their SFTP
	// cleanup finish before the opener closes the clients those queues use.
	waitForRemoteTransferClose()
	awaitClosedTerminals()
	if err := opener.Close(); err != nil {
		runErr = errors.Join(runErr, err)
	}
	if runErr != nil {
		log.Fatal(runErr)
	}
}

// openAppWindow gives the app its window: one title bar drawn by the app, a
// tab per open repository, and a picker tab to open more. A path opens that
// repository straight away, as a launch from the terminal asks for. A hidden
// window is made without being shown.
func openAppWindow(opener repositoryOpener, path string, hidden bool) {
	s := newShell(opener)
	options := appWindowOptions(ui.View(s.view))
	options.Hidden = hidden
	win := mygo.NewWindow(options)
	s.window = win
	s.notices.notifier = systemNotifier{}
	s.work.bar, s.work.awake = win, systemAwakeKeeper{}
	s.work.after = func(delay time.Duration, run func()) {
		safeAfterFunc(delay, func() { win.Update(safeEvent0(run)) })
	}
	// The views follow signals, which only the window's own updates may set:
	// every callback runs in one, and asks the bindings to read again.
	s.update = func(fn func()) {
		win.Update(safeEvent0(func() {
			fn()
			redraw()
		}))
	}
	s.postMain = func(fn func()) { win.Update(safeEvent0(fn)) }
	s.invalidate = func() { win.Update(safeEvent0(redraw)) }
	customEffects.Lock()
	customEffects.update = s.update
	customEffects.tell = func(name, reason string) {
		if a := s.activeApp(); a != nil {
			a.notify("error", trf("Could not load the background effect %s", name), reason)
		}
	}
	customEffects.Unlock()
	watchUpdater(s)
	rulesStop := make(chan struct{})
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		followAgentRules(dir, rulesStop)
	}
	mainWindow = win
	appShell = s
	mygo.App.OnSecondInstance(safeEvent2(s.openSecondInstance))
	s.bindWindowClose(win)
	win.OnClosed(safeEvent0(func() {
		close(rulesStop)
		externalOpenFiles.detach(s)
		externalOpenLinks.detach(s)
		s.shutdown()
	}))
	// Native events can arrive before handlers are installed, and a window
	// shown in the background may never receive a blur. Sample the window
	// itself both at startup and when a queued notification is delivered.
	syncActivity := func() {
		s.postMain(func() { s.setWindowActivity(nativeWindowActivity(win)) })
	}
	win.OnShow(safeEvent0(syncActivity))
	win.OnFocus(safeEvent0(syncActivity))
	win.OnBlur(safeEvent0(syncActivity))
	win.OnHide(safeEvent0(syncActivity))
	win.OnMinimize(safeEvent0(syncActivity))
	win.OnRestore(safeEvent0(syncActivity))
	// The settings and history are read once the window exists, because the
	// data directory is resolved from it.
	s.loadPreferences()
	s.answerNotificationCommands()
	avatarDirectory := ""
	if s.pathCache != "" {
		avatarDirectory = filepath.Join(s.pathCache, "avatars")
	}
	s.authorAvatars = newAuthorAvatarStore(avatarDirectory)
	win.OnClosed(safeEvent0(s.authorAvatars.cancel))
	installNativeHelpShortcut(s)
	s.start(path)
	s.startSpaces()
	s.openClickedNotification()
	s.tellOfCrashOnceOpen()
	if queued := externalOpenFiles.attach(s); len(queued) > 0 {
		s.openExternalPaths(queued)
	}
	s.openDeepLinks(externalOpenLinks.attach(s))
	// Querying a new MyGo window can show its first frame. Restore the tabs
	// first so that frame sees the user's saved workspace.
	s.setWindowActivity(nativeWindowActivity(win))
	s.startAutoRefresh()
	s.watchSleep(systemPower)
	s.startWindowShortcut(win)
	s.startResourceMonitor()
}

// appWindowOptions is the shape of lazygitGo's only window: a hidden title bar
// under the app's own bar, and the platform's window controls or the app's.
func appWindowOptions(content *ui.Content) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:    appName,
		Width:    1040,
		Height:   700,
		MinWidth: 720,
		// The title bar takes 46 of the window's height, so the page keeps
		// about the room a 440-tall window gave it before.
		MinHeight:     480,
		StateKey:      "main",
		TitleBarStyle: mygo.TitleBarHidden,
		// On macOS the system keeps its traffic lights, and the bar makes
		// room for them on the left. Elsewhere the bar draws the controls
		// itself, on the right, so the system's are hidden.
		HideWindowButtons: !systemWindowControls,
		// The native frame keeps its platform resize behavior. Transparency
		// lets the root surface below draw the same rounded corners on Linux,
		// where MyGo has no native CornerRadius for framed windows.
		Transparent: true,
		Content:     content,
	}
	if systemWindowControls {
		// AppKit puts the lights in the top corner; give them the bar's
		// own centre instead, where the app's other chrome sits.
		opts.TrafficLightPosition = &macOSTrafficLightInset
	}
	return opts
}

// macOSWindowButtonHeight is the height of a standard traffic light in the
// window's title bar.
const macOSWindowButtonHeight float32 = 14

// macOSTrafficLightInset places the close button's top corner so that the
// button's centre lands on the centre of the bar.
var macOSTrafficLightInset = mygo.Point{
	X: 20,
	Y: int(titleBarHeight/2 - macOSWindowButtonHeight/2),
}
