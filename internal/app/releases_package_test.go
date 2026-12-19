package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDebianUpdateVerifiesTheDownloadBeforeInstalling(t *testing.T) {
	const payload = "package contents"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(server.Close)
	goodDigest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload)))
	for _, digest := range []string{"", "sha256:" + strings.Repeat("a", 64), goodDigest} {
		var installedPath string
		err := applyDebianUpdate(context.Background(), server.Client(), packageRelease{DebURL: server.URL, DebDigest: digest}, func(path string) error {
			installedPath = path
			data, err := os.ReadFile(path)
			if err == nil && string(data) != payload {
				t.Errorf("installed bytes = %q, want %q", data, payload)
			}
			return err
		})
		if digest == goodDigest {
			if err != nil || installedPath == "" {
				t.Fatalf("verified update did not reach installer: %v", err)
			}
			if _, err := os.Stat(installedPath); !os.IsNotExist(err) {
				t.Errorf("temporary package was not removed: %v", err)
			}
		} else if err == nil || installedPath != "" {
			t.Errorf("invalid digest reached installer: digest=%q path=%q err=%v", digest, installedPath, err)
		}
	}
}

// A refused password keeps the verified package, so trying again does not
// download it a second time.
func TestDebianUpdateKeepsTheDownloadForAnotherPassword(t *testing.T) {
	const payload = "package contents"
	downloads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		downloads++
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(discardDebianDownload)
	release := packageRelease{DebURL: server.URL, DebDigest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload)))}
	var path string
	run := func(result error) error {
		return applyDebianUpdate(context.Background(), server.Client(), release, func(p string) error {
			path = p
			return result
		})
	}
	for _, refused := range []error{pkexecRefusal(127, "Error executing command as another user: Not authorized"), pkexecRefusal(126, "")} {
		if err := run(refused); !authorizationRefused(err) {
			t.Fatalf("err = %v", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("the package was not kept: %v", err)
		}
	}
	if err := run(nil); err != nil || downloads != 1 {
		t.Fatalf("err = %v, downloads = %d", err, downloads)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the installed package was not removed: %v", err)
	}
	if pkexecRefusal(127, "Error getting authority") != nil || pkexecRefusal(100, "Not authorized") != nil {
		t.Fatal("another failure was taken for the password")
	}
}

func TestVersionNewerComparesDottedNumbers(t *testing.T) {
	for _, test := range []struct {
		latest, current string
		want            bool
	}{
		{"1.24.0", "1.23.0", true}, {"1.23.0", "1.23.0", false}, {"1.9.0", "1.23.0", false},
		{"v2.0", "1.99.9", true}, {"1.23.1", "1.23", true}, {"1.23.0-beta", "1.23.0", false},
	} {
		if got := versionNewer(test.latest, test.current); got != test.want {
			t.Errorf("versionNewer(%q, %q) = %v, want %v", test.latest, test.current, got, test.want)
		}
	}
}

func TestFetchLatestReleaseFindsTheDebForTheArchitecture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v1.24.0","html_url":"https://example.test/r","assets":[
			{"name":"lazygitgo_1.24.0_arm64.deb","browser_download_url":"https://example.test/arm.deb"},
			{"name":"lazygitgo_1.24.0_amd64.deb","browser_download_url":"https://example.test/amd.deb","digest":"sha256:test"}]}`))
	}))
	defer server.Close()
	previous := latestReleaseAPI
	latestReleaseAPI = server.URL
	defer func() { latestReleaseAPI = previous }()
	release, err := fetchLatestRelease(context.Background(), server.Client(), "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if release.Version != "1.24.0" || release.DebURL != "https://example.test/amd.deb" || release.DebName != "lazygitgo_1.24.0_amd64.deb" || release.DebDigest != "sha256:test" {
		t.Fatalf("release = %+v", release)
	}
	if advice := packageUpdateAdvice(release); advice == "" {
		t.Fatal("no advice")
	}
}

func TestFetchLatestReleaseRejectsAFailingFeed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) }))
	defer server.Close()
	previous := latestReleaseAPI
	latestReleaseAPI = server.URL
	defer func() { latestReleaseAPI = previous }()
	if _, err := fetchLatestRelease(context.Background(), server.Client(), "amd64"); err == nil {
		t.Fatal("a failing feed should be an error")
	}
}

func TestAutomaticUpdateChecksRunEveryFourHoursWithSmallJitter(t *testing.T) {
	if updateCheckInterval != 4*time.Hour {
		t.Fatalf("interval = %v, want 4h", updateCheckInterval)
	}
	for range 200 {
		wait := nextUpdateCheck(updateCheckInterval)
		if wait < updateCheckInterval || wait > updateCheckInterval+updateCheckInterval/10 {
			t.Fatalf("wait %v is outside the interval plus a tenth", wait)
		}
	}
}
