package repository

import (
	"os"
	"runtime"
)

// posixModes reports whether files carry permission bits here. Windows has none:
// nothing can be made executable or unreadable with chmod.
const posixModes = runtime.GOOS != "windows"

// pinGitLineEndings keeps fixtures byte for byte: Git for Windows installs with
// core.autocrlf=true, which would check the files these tests write out as CRLF.
func pinGitLineEndings() {
	_ = os.Setenv("GIT_CONFIG_COUNT", "1")
	_ = os.Setenv("GIT_CONFIG_KEY_0", "core.autocrlf")
	_ = os.Setenv("GIT_CONFIG_VALUE_0", "false")
}
