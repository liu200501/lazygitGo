package app

import (
	"context"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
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

// setupUpdater is disabled in this fork: automatic updates are never set up,
// checked or installed in any situation.
func setupUpdater() {}

// watchUpdater keeps the update state empty and the manual update action inert,
// so neither the native updater nor the package updater can start a check.
func watchUpdater(s *shell) {
	s.checkForUpdates = func() {}
	s.setUpdateInfo(appUpdateInfo{Enabled: false})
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
