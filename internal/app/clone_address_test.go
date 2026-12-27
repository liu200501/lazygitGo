package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGitAddress(t *testing.T) {
	for text, want := range map[string]string{
		"https://github.com/egoist/mygo":                 "https://github.com/egoist/mygo",
		" https://example.com/a/b.git\n":                 "https://example.com/a/b.git",
		"git clone https://example.com/a/b.git":          "https://example.com/a/b.git",
		"git@github.com:egoist/mygo.git":                 "git@github.com:egoist/mygo.git",
		"git@example.com:team/repo":                      "git@example.com:team/repo",
		"example.com:team/repo.git":                      "example.com:team/repo.git",
		"ssh://git@example.com:2222/team/repo.git":       "ssh://git@example.com:2222/team/repo.git",
		"ssh://git@github.com/egoist/mygo":               "ssh://git@github.com/egoist/mygo",
		"ssh://me@example.com/home/me/work":              "",
		"docker://box/work":                              "",
		"wsl://Ubuntu/home/me":                           "",
		"https://":                                       "",
		"https://github.com":                             "",
		`C:\work\repo.git`:                               "",
		"C:/work/repo.git":                               "",
		"/work/repo.git":                                 "",
		"~/work":                                         "",
		"":                                               "",
		"see https://example.com/a/b for more":           "",
		"https://example.com/a/b\nhttps://example.com/c": "",
	} {
		got, ok := gitAddress(text)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%q is read as %q, %v", text, got, ok)
		}
	}
}

// A repository's address in Home's path field, pasted or typed, goes to the
// clone form, and nothing is cloned before the user says so.
func TestPathFieldTakesAGitAddress(t *testing.T) {
	h := cloneTestApp(t, &cloneTestOpener{started: make(chan cloneAttempt, 1), release: make(chan error, 1)})
	a := h.app
	a.cloneParent = t.TempDir()
	opened := func(url string) {
		t.Helper()
		h.refresh()
		if !a.cloneOpen || a.cloneURL != url || a.cloneURLError != "" || a.cloneDestination != filepath.Join(a.cloneParent, "mygo") {
			t.Fatalf("open %v with %q (%s) into %q", a.cloneOpen, a.cloneURL, a.cloneURLError, a.cloneDestination)
		}
		if a.path != "" || a.state != stateEmpty {
			t.Fatalf("the field still has %q, or a clone runs", a.path)
		}
		a.closeCloneForm()
		h.refresh()
	}
	paste := func(text string) {
		t.Helper()
		a.pickerPathFocus.Focus()
		h.refresh()
		h.tester.SetClipboard(text)
		h.tester.Key(ui.Cmd, ui.KeyV)
	}
	hostedShot(t, "home-clone", h.tester)
	paste("https://github.com/egoist/mygo.git")
	h.refresh()
	hostedShot(t, "home-clone-form", h.tester)
	opened("https://github.com/egoist/mygo.git")
	paste("git@github.com:egoist/mygo.git\n")
	opened("git@github.com:egoist/mygo.git")

	a.path = "https://github.com/egoist/mygo"
	h.refresh()
	a.pickerPathFocus.Focus()
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	opened("https://github.com/egoist/mygo")

	folder := filepath.Join(t.TempDir(), "work")
	paste(folder)
	h.refresh()
	if a.cloneOpen || strings.TrimSpace(a.path) != folder {
		t.Errorf("a folder pasted leaves %q, form open %v", a.path, a.cloneOpen)
	}

	a.path = ""
	paste("https://me:secret@example.com/a/mygo.git")
	h.refresh()
	if !a.cloneOpen || a.cloneURLError == "" {
		t.Error("an address with a password is not refused at once")
	}
}
