package launch

import (
	"fmt"

	"github.com/ebitengine/purego"
)

// The first GTK that MyGo runs on.
const gtkMajor, gtkMinor = 4, 14

// checkSystem says what the system lacks for a window. Only the launcher asks,
// as the detached copy has no terminal to say it in, and must itself load GTK
// after a library that comes before it.
func checkSystem() error {
	library, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return SystemError(gtkAdvice(0, 0, err))
	}
	var major, minor func() uint32
	for name, function := range map[string]*func() uint32{"gtk_get_major_version": &major, "gtk_get_minor_version": &minor} {
		symbol, err := purego.Dlsym(library, name)
		if err != nil {
			return nil // MyGo is the judge of a GTK like that.
		}
		purego.RegisterFunc(function, symbol)
	}
	if advice := gtkAdvice(major(), minor(), nil); advice != "" {
		return SystemError(advice)
	}
	return nil
}

// gtkAdvice is what to do about the GTK that was found, "" for a good one.
func gtkAdvice(major, minor uint32, missing error) string {
	const commands = `

  Debian, Ubuntu:  sudo apt install libgtk-4-1
  Fedora:          sudo dnf install gtk4
  Arch Linux:      sudo pacman -S gtk4`
	if missing != nil {
		return fmt.Sprintf("lazygitGo needs GTK %d.%d or later, which could not be loaded:\n  %v\n\nInstall it, then start lazygitGo again:%s", gtkMajor, gtkMinor, missing, commands)
	}
	if major > gtkMajor || major == gtkMajor && minor >= gtkMinor {
		return ""
	}
	return fmt.Sprintf("lazygitGo needs GTK %d.%d or later, and this system has %d.%d.\n\nUpdate it, then start lazygitGo again. A release of the system that has no later one must be upgraded itself, such as to Ubuntu 24.04 or Debian 13.", gtkMajor, gtkMinor, major, minor)
}
