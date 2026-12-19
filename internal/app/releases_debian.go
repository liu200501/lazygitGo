package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	debianExecutable = "/opt/lazygitgo/lazygitgo"
	pkexecExecutable = "/usr/bin/pkexec"
	aptExecutable    = "/usr/bin/apt-get"
)

// The launcher in /usr/bin points to the executable installed by the .deb.
func runningDebianPackage() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(exe)
	return err == nil && filepath.ToSlash(resolved) == debianExecutable
}

func usePackageUpdates(nativeEnabled bool) bool {
	return runtime.GOOS == "linux" && !mygo.IsDev() && (runningDebianPackage() || !nativeEnabled)
}

func debianInstallerAvailable() bool {
	for _, path := range []string{pkexecExecutable, aptExecutable} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			return false
		}
	}
	return runningDebianPackage()
}

func trustedDebianAsset(asset packageRelease) bool {
	u, err := url.Parse(asset.DebURL)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil &&
		u.Path == "/FleetingEcho/lazygitGo/releases/download/v"+asset.Version+"/"+asset.DebName &&
		asset.DebName == "lazygitgo_"+asset.Version+"_"+runtime.GOARCH+".deb" &&
		debianSHA256(asset.DebDigest) != ""
}

func debianSHA256(digest string) string {
	encoded, ok := strings.CutPrefix(digest, "sha256:")
	decoded, err := hex.DecodeString(encoded)
	if !ok || err != nil || len(decoded) != sha256.Size {
		return ""
	}
	return strings.ToLower(encoded)
}

func installDebianUpdate(ctx context.Context, release packageRelease, installing func()) error {
	if !trustedDebianAsset(release) {
		return errors.New("the Debian package has no verifiable release asset")
	}
	return applyDebianUpdate(ctx, &http.Client{Timeout: 5 * time.Minute}, release, func(path string) error {
		installing()
		cmd := exec.CommandContext(ctx, pkexecExecutable, "--disable-internal-agent",
			aptExecutable, "install", "-y", path)
		output, err := cmd.CombinedOutput()
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				if refused := pkexecRefusal(exit.ExitCode(), string(output)); refused != nil {
					return refused
				}
			}
			return fmt.Errorf("APT could not install the update (%w): %s", err, strings.TrimSpace(string(output)))
		}
		return nil
	})
}

var (
	errAuthorizationCanceled = errors.New("system authorization was canceled")
	errAuthorizationRefused  = errors.New("the password was not accepted")
)

// pkexecRefusal says pkexec never ran the command: the password dialog was
// closed (126), or the password was not accepted (127). Both can be tried
// again. It is nil for any other failure, APT's own among them.
func pkexecRefusal(code int, output string) error {
	switch {
	case code == 126:
		return errAuthorizationCanceled
	case code == 127 && strings.Contains(output, "Not authorized"):
		return errAuthorizationRefused
	}
	return nil
}

func authorizationRefused(err error) bool {
	return errors.Is(err, errAuthorizationCanceled) || errors.Is(err, errAuthorizationRefused)
}

// debianDownload is a verified package kept while its password is asked for
// again, so that a mistyped password does not cost a second download.
var debianDownload struct {
	sync.Mutex
	digest, dir string
}

// takeDebianDownload hands over the kept package of this digest, if it is
// still the file that was verified.
func takeDebianDownload(digest string) string {
	debianDownload.Lock()
	defer debianDownload.Unlock()
	dir, kept := debianDownload.dir, debianDownload.digest
	debianDownload.dir, debianDownload.digest = "", ""
	if dir == "" {
		return ""
	}
	file, err := os.Open(filepath.Join(dir, "lazygitgo.deb"))
	if err == nil {
		defer file.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, file); err == nil && kept == digest && hex.EncodeToString(sum.Sum(nil)) == digest {
			return dir
		}
	}
	_ = os.RemoveAll(dir)
	return ""
}

func keepDebianDownload(digest, dir string) {
	discardDebianDownload()
	debianDownload.Lock()
	defer debianDownload.Unlock()
	debianDownload.digest, debianDownload.dir = digest, dir
}

func discardDebianDownload() {
	debianDownload.Lock()
	defer debianDownload.Unlock()
	if debianDownload.dir != "" {
		_ = os.RemoveAll(debianDownload.dir)
	}
	debianDownload.dir, debianDownload.digest = "", ""
}

// installKeptDebian installs the package in dir, keeping it only when the
// password may be asked for again.
func installKeptDebian(digest, dir string, install func(string) error) error {
	err := install(filepath.Join(dir, "lazygitgo.deb"))
	if authorizationRefused(err) {
		keepDebianDownload(digest, dir)
	} else {
		_ = os.RemoveAll(dir)
	}
	return err
}

// applyDebianUpdate passes a private, verified file to the package manager.
// A partial download or a checksum mismatch never reaches the installer.
func applyDebianUpdate(ctx context.Context, client *http.Client, release packageRelease, install func(string) error) error {
	want := debianSHA256(release.DebDigest)
	if want == "" {
		return errors.New("the Debian package has no SHA-256 checksum")
	}
	if dir := takeDebianDownload(want); dir != "" {
		return installKeptDebian(want, dir, install)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, release.DebURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the package download returned %s", resp.Status)
	}

	dir, err := os.MkdirTemp("", "lazygitgo-update-")
	if err != nil {
		return err
	}
	handedOver := false
	defer func() {
		if !handedOver {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, "lazygitgo.deb")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	const maxSize = 256 << 20
	size, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(resp.Body, maxSize+1))
	closeErr := file.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	if size > maxSize {
		return errors.New("the Debian package exceeds the download size limit")
	}
	if hex.EncodeToString(sum.Sum(nil)) != want {
		return errors.New("the Debian package does not match the release checksum")
	}
	handedOver = true
	return installKeptDebian(want, dir, install)
}
