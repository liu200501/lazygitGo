package app

import "testing"

func TestManagedLanguageServerInstallableBySystem(t *testing.T) {
	for _, test := range []struct {
		id, goos, goarch string
		want             bool
	}{
		{"java", "windows", "amd64", false},
		{"kotlin", "windows", "amd64", true},
		{"java", "linux", "amd64", true},
		{"swift", "darwin", "arm64", false},
		{"dart", "windows", "amd64", false},
		{"clangd", "windows", "amd64", true},
		{"clangd", "windows", "arm64", false},
		{"lua", "windows", "arm64", false},
		{"marksman", "windows", "amd64", true},
		{"rust", "windows", "amd64", true},
	} {
		if got := managedLanguageServerInstallable(test.id, test.goos, test.goarch); got != test.want {
			t.Errorf("installable(%s, %s/%s) = %v, want %v", test.id, test.goos, test.goarch, got, test.want)
		}
	}
}

func TestMarksmanAssetNameMatchesTheReleaseFiles(t *testing.T) {
	for _, test := range []struct{ goos, goarch, want string }{
		{"windows", "amd64", "marksman.exe"},
		{"darwin", "arm64", "marksman-macos"},
		{"linux", "amd64", "marksman-linux-x64"},
		{"linux", "arm64", "marksman-linux-arm64"},
	} {
		if got := marksmanAssetName(test.goos, test.goarch); got != test.want {
			t.Errorf("asset for %s/%s = %q, want %q", test.goos, test.goarch, got, test.want)
		}
	}
}
