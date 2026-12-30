package launch

import (
	"errors"
	"strings"
	"testing"
)

func TestGTKAdvice(t *testing.T) {
	missing := gtkAdvice(0, 0, errors.New("libgtk-4.so.1: no such file"))
	for _, part := range []string{"GTK 4.14", "libgtk-4.so.1: no such file", "sudo apt install libgtk-4-1", "sudo dnf install gtk4", "sudo pacman -S gtk4"} {
		if !strings.Contains(missing, part) {
			t.Errorf("no %q in %q", part, missing)
		}
	}
	for _, version := range [][2]uint32{{4, 14}, {4, 20}, {5, 0}} {
		if advice := gtkAdvice(version[0], version[1], nil); advice != "" {
			t.Errorf("GTK %v: %q", version, advice)
		}
	}
	for _, version := range [][2]uint32{{4, 13}, {4, 6}, {3, 24}} {
		if advice := gtkAdvice(version[0], version[1], nil); !strings.Contains(advice, "this system has") {
			t.Errorf("GTK %v: %q", version, advice)
		}
	}
}
