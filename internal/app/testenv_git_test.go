package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FleetingEcho/flit"
)

// posixModes reports whether files carry permission bits here.
const posixModes = runtime.GOOS != "windows"

// globNameCharacters are pattern characters a file name can carry besides [].
var globNameCharacters = map[bool]string{true: "*?", false: ""}[posixModes]

// requireCodeSearchIndex skips a test where Flit does not run.
func requireCodeSearchIndex(t *testing.T) {
	t.Helper()
	if !flit.Supported() {
		t.Skip("the code search index is not available on this platform")
	}
}

// nativePath spells a made-up folder as this platform does: absolute, and on
// Windows with a drive and backslashes, which is how the app keeps it.
func nativePath(path string) string {
	absolute, err := filepath.Abs(filepath.FromSlash(path))
	if err != nil {
		panic(err)
	}
	return absolute
}

// pinGitLineEndings keeps fixtures byte for byte: Git for Windows installs with
// core.autocrlf=true, which would check the files these tests write out as CRLF.
func pinGitLineEndings() {
	_ = os.Setenv("GIT_CONFIG_COUNT", "1")
	_ = os.Setenv("GIT_CONFIG_KEY_0", "core.autocrlf")
	_ = os.Setenv("GIT_CONFIG_VALUE_0", "false")
}
