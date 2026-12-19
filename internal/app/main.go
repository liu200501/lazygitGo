package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/FleetingEcho/lazygitGo/internal/app/launch"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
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
	if code, handled := runAgentCommand(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// Lazygit's history-editing commands invoke this executable as Git's editor.
	// Handle their short-lived todo-file instructions before any GUI or updater
	// initialization, or Git would open another lazygitGo window and hang the rebase.
	if daemon.InDaemonMode() {
		daemon.Handle(logrus.New().WithField("component", "git-editor"))
		return
	}

	// Typing the bare command in a terminal means "here", as `lazygitGo .`
	// does. A desktop shortcut or the Dock has no terminal on stdin and keeps
	// opening the picker. This runs before the launcher detaches, which
	// removes the terminal the check needs.
	os.Args = argsWithTerminalDefault(os.Args, term.IsTerminal(int(os.Stdin.Fd())))

	launched, err := launch.LaunchInBackground()
	if err != nil {
		log.Printf("Could not detach the lazygitGo launcher: %v", err)
	}
	if launched {
		return
	}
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

	setupUpdater()
	// The window reads the history and settings once it exists: the data
	// directory is resolved from the application, so a first frame already
	// has the chosen theme and the recent repositories.
	opener := newSSHWorkspaceOpener(repository.Opener{})
	path := launchPath(os.Args[1:])
	// Register before Run so folders dropped on the macOS Dock icon during
	// cold launch are captured and opened once the main window is ready.
	mygo.App.OnOpenFile(safeEvent(externalOpenFiles.enqueue))
	mygo.App.WhenReady(safeEvent0(func() {
		openAppWindow(opener, path)
		setupTray()
		// The DMG has no install step: put the terminal command on PATH
		// when that needs no password, off the window's startup path.
		go func() {
			defer recoverBackgroundLog()
			ensureCLICommand()
		}()
	}))
	deliverAgentDesktopNotification = showAgentDesktopNotification
	runErr := mygo.App.Run()
	// OnClosed has already cancelled every page's queue. Let their SFTP
	// cleanup finish before the opener closes the clients those queues use.
	waitForRemoteTransferClose()
	if err := opener.Close(); err != nil {
		runErr = errors.Join(runErr, err)
	}
	if runErr != nil {
		log.Fatal(runErr)
	}
}

// openAppWindow gives the app its window: one title bar drawn by the app, a
// tab per open repository, and a picker tab to open more. A path opens that
// repository straight away, as a launch from the terminal asks for.
func openAppWindow(opener repositoryOpener, path string) {
	s := newShell(opener)
	win := mygo.NewWindow(appWindowOptions(ui.View(s.view)))
	s.window = win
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
	watchUpdater(s)
	mainWindow = win
	appShell = s
	mygo.App.OnSecondInstance(safeEvent2(s.openSecondInstance))
	s.bindWindowClose(win)
	win.OnClosed(safeEvent0(func() {
		externalOpenFiles.detach(s)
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
	avatarDirectory := ""
	if s.pathCache != "" {
		avatarDirectory = filepath.Join(s.pathCache, "avatars")
	}
	s.authorAvatars = newAuthorAvatarStore(avatarDirectory)
	win.OnClosed(safeEvent0(s.authorAvatars.cancel))
	installNativeHelpShortcut(s)
	s.start(path)
	if queued := externalOpenFiles.attach(s); len(queued) > 0 {
		s.openExternalPaths(queued)
	}
	// Querying a new MyGo window can show its first frame. Restore the tabs
	// first so that frame sees the user's saved workspace.
	s.setWindowActivity(nativeWindowActivity(win))
	s.startAutoRefresh()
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
