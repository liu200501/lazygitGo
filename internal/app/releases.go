package app

import (
	"context"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

const projectRepositoryURL = "https://github.com/FleetingEcho/lazygitGo"

// updateCheckInterval is how often a running app looks for a new release on
// its own. Releases are rare, so a few hours is prompt enough, and it keeps the
// requests per person far below the rate limit a shared office address has.
const updateCheckInterval = 4 * time.Hour

// appVersionFallback is the version to show when the build carries none.
// Release builds get APP_VERSION from package.json via scripts/version.sh;
// `go run` and the tests fall back to "dev".
func appVersionFallback() string {
	if v := strings.TrimSpace(os.Getenv("APP_VERSION")); v != "" {
		return v
	}
	return "dev"
}

// appUpdateInfo is the updater state the title bar and Settings share. The
// updater owns the check and installation flow; the app only presents its
// latest result.
type appUpdateInfo struct {
	AvailableVersion string
	LastCheck        time.Time
	Enabled          bool
}

// currentAppVersion is the running build's version.
func currentAppVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return appVersionFallback()
}

// setupUpdater installs the native update window before the application
// starts. lazygitGo has no webview, so the native plugin keeps updates available
// on every platform without adding a browser runtime.
func setupUpdater() {
	mygo.Use(updater.New(updater.Options{Interval: updateCheckInterval}))
}

// watchUpdater connects the process-wide updater to this window's chrome.
// Automatic checks happen in the plugin; the shell only keeps the version it
// should advertise and opens the plugin window when its icon is clicked.
func watchUpdater(s *shell) {
	s.checkForUpdates = updater.CheckForUpdates
	nativeEnabled := mygo.Updater.Enabled()
	if usePackageUpdates(nativeEnabled) {
		if debianInstallerAvailable() {
			s.packageUpdate.install = installDebianUpdate
		}
		s.packageUpdate.restart = func() { mygo.App.Relaunch() }
		watchPackageUpdates(s, checkPackageRelease)
		return
	}
	s.setUpdateInfo(appUpdateInfo{
		AvailableVersion: updater.AvailableVersion(),
		LastCheck:        updater.LastCheck(),
		Enabled:          nativeEnabled,
	})
	s.stopUpdateWatch = updater.OnChange(safeEvent0(func() {
		info := appUpdateInfo{
			AvailableVersion: updater.AvailableVersion(),
			LastCheck:        updater.LastCheck(),
			Enabled:          mygo.Updater.Enabled(),
		}
		s.update(func() { s.setUpdateInfo(info) })
	}))
}

// nextUpdateCheck is the wait before the next automatic check: the interval
// plus up to a tenth more, so that apps started together do not all ask at once.
func nextUpdateCheck(interval time.Duration) time.Duration {
	return interval + time.Duration(rand.Int64N(int64(interval/10)+1))
}

// watchPackageUpdates checks the latest release at launch, then every
// updateCheckInterval for as long as the app runs, and again whenever the
// update button is pressed. Automatic checks never open the dialog or disturb
// one that is open; a found release only lights the badge.
func watchPackageUpdates(s *shell, check func(context.Context) (*packageRelease, error)) {
	run := func(manual bool) {
		p := &s.packageUpdate
		if manual {
			p.open = true
		} else if p.open {
			return
		}
		if p.checking || p.installing || p.installed {
			return
		}
		p.checking = true
		p.release = nil
		p.err = ""
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					reportBackgroundPanic(recovered)
					if s.update != nil {
						func() {
							defer func() { _ = recover() }()
							s.update(func() { p.checking = false })
						}()
					}
				}
			}()
			release, err := check(context.Background())
			s.update(func() { s.finishPackageCheck(release, err) })
		}()
	}
	s.setUpdateInfo(appUpdateInfo{Enabled: true})
	s.checkForUpdates = func() { run(true) }
	run(false)
	stop := make(chan struct{})
	s.stopUpdateWatch = func() { close(stop) }
	go func() {
		defer recoverBackgroundLog()
		for {
			timer := time.NewTimer(nextUpdateCheck(updateCheckInterval))
			select {
			case <-stop:
				timer.Stop()
				return
			case <-timer.C:
				s.update(func() { run(false) })
			}
		}
	}()
}

// finishPackageCheck publishes the result to the badge and the update dialog.
func (s *shell) finishPackageCheck(release *packageRelease, err error) {
	info := appUpdateInfo{Enabled: true}
	if err == nil {
		info.LastCheck = time.Now()
		if release != nil {
			info.AvailableVersion = release.Version
		}
	} else {
		info = s.updateInfo()
	}
	s.setUpdateInfo(info)
	p := &s.packageUpdate
	p.checking = false
	p.release = release
	p.err = safeError(err)
}

func (s *shell) setUpdateInfo(info appUpdateInfo) {
	s.availableUpdate = info.AvailableVersion
	s.lastUpdateCheck = info.LastCheck
	s.updaterEnabled = info.Enabled
}

func (s *shell) updateInfo() appUpdateInfo {
	return appUpdateInfo{
		AvailableVersion: s.availableUpdate,
		LastCheck:        s.lastUpdateCheck,
		Enabled:          s.updaterEnabled,
	}
}
