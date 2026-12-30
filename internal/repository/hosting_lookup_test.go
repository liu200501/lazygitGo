package repository

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFakeExecutable(t *testing.T, directory, name string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindHostingProgramFallsBackWhenPathLacksTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture")
	}
	t.Setenv("PATH", t.TempDir())
	installed := t.TempDir()
	want := writeFakeExecutable(t, installed, "gh")

	got, err := findHostingProgram("gh", []string{filepath.Join(t.TempDir(), "missing"), installed})
	if err != nil || got != want {
		t.Fatalf("findHostingProgram = %q, %v; want %q", got, err, want)
	}
}

func TestFindHostingProgramPrefersPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture")
	}
	onPath := t.TempDir()
	want := writeFakeExecutable(t, onPath, "gh")
	t.Setenv("PATH", onPath)
	fallback := t.TempDir()
	writeFakeExecutable(t, fallback, "gh")

	got, err := findHostingProgram("gh", []string{fallback})
	if err != nil || got != want {
		t.Fatalf("findHostingProgram = %q, %v; want %q", got, err, want)
	}
}

func TestRunLocalHostingCommandReportsMissingToolAsSetup(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	_, err := runLocalHostingCommand(t.Context(), t.TempDir(), "lazygitgo-no-such-cli", []string{"auth", "status"})
	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Fatalf("err = %v, want a not-found error", err)
	}
}

func TestWithProgramDirectoryOnPath(t *testing.T) {
	t.Parallel()
	sep := string(os.PathListSeparator)
	// The volume makes it absolute on Windows too.
	dir := filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "opt", "homebrew", "bin")
	program := filepath.Join(dir, "gh")

	got := withProgramDirectoryOnPath([]string{"HOME=/x", "PATH=/usr/bin" + sep + "/bin"}, program)
	if got[1] != "PATH=/usr/bin"+sep+"/bin"+sep+dir {
		t.Fatalf("PATH = %q", got[1])
	}
	again := withProgramDirectoryOnPath(got, program)
	if again[1] != got[1] {
		t.Fatalf("directory added twice: %q", again[1])
	}
	if got := withProgramDirectoryOnPath([]string{"HOME=/x"}, program); got[len(got)-1] != "PATH="+dir {
		t.Fatalf("missing PATH not added: %v", got)
	}
	if got := withProgramDirectoryOnPath([]string{"PATH=/bin"}, "gh"); got[0] != "PATH=/bin" {
		t.Fatalf("relative program changed PATH: %v", got)
	}
	if runtime.GOOS == "windows" {
		got := withProgramDirectoryOnPath([]string{"Path=C:\\Windows"}, program)
		if len(got) != 1 || got[0] != "Path=C:\\Windows"+sep+dir {
			t.Fatalf("Windows' Path was not extended: %q", got)
		}
	}
}

func TestConfiguredHostingToolPathsWinAndAcceptFolders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture")
	}
	onPath := t.TempDir()
	writeFakeExecutable(t, onPath, "gh")
	t.Setenv("PATH", onPath)
	chosen := t.TempDir()
	wantGH := writeFakeExecutable(t, chosen, "gh")
	folder := t.TempDir()
	wantGlab := writeFakeExecutable(t, folder, "glab")
	t.Cleanup(func() { SetHostingToolPaths(nil) })

	paths, err := ParseHostingToolPaths(" " + wantGH + " ,, " + folder + " ")
	if err != nil {
		t.Fatal(err)
	}
	SetHostingToolPaths(paths)
	if got, err := ResolveHostingProgram("gh"); err != nil || got != wantGH {
		t.Fatalf("gh = %q, %v; want %q", got, err, wantGH)
	}
	if got, err := ResolveHostingProgram("glab"); err != nil || got != wantGlab {
		t.Fatalf("glab = %q, %v; want %q", got, err, wantGlab)
	}
	SetHostingToolPaths(nil)
	if got, _ := ResolveHostingProgram("gh"); got != filepath.Join(onPath, "gh") {
		t.Fatalf("without configuration gh = %q", got)
	}
}

func TestCheckHostingToolPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gh := hostingToolFixture(t, dir, "gh")
	glab := hostingToolFixture(t, dir, "glab")
	for _, test := range []struct{ program, entry, want string }{{"gh", dir, gh}, {"glab", dir, glab}, {"gh", gh, gh}} {
		if found, err := CheckHostingToolPath(test.program, test.entry); err != nil || !strings.EqualFold(found, test.want) {
			t.Fatalf("%s in %s = %q, %v", test.program, test.entry, found, err)
		}
	}
	for _, test := range []struct {
		path string
		want error
	}{
		{filepath.Join(dir, "missing"), ErrToolPathMissing},
		{t.TempDir(), ErrToolPathEmptyFolder},
		{glab, ErrToolPathWrongName},
	} {
		if _, err := CheckHostingToolPath("gh", test.path); !errors.Is(err, test.want) {
			t.Fatalf("%s: err = %v, want %v", test.path, err, test.want)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	plain := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckHostingToolPath("gh", plain); !errors.Is(err, ErrToolPathNotExecutable) {
		t.Fatalf("a plain file: %v", err)
	}
}

func hostingToolFixture(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// gh and glab are chosen apart, and a folder saved for both keeps serving the
// one that is not changed.
func TestHostingToolEntriesAreApart(t *testing.T) {
	t.Parallel()
	both := filepath.Join(t.TempDir(), "tools, local")
	if err := os.Mkdir(both, 0o755); err != nil {
		t.Fatal(err)
	}
	hostingToolFixture(t, both, "gh")
	glab := hostingToolFixture(t, both, "glab")
	other := hostingToolFixture(t, t.TempDir(), "gh")
	entry := func(program, value string) string {
		entries, err := ParseHostingToolPaths(value)
		if err != nil {
			t.Fatal(value, err)
		}
		return HostingToolEntry(program, entries)
	}
	saved := `"` + both + `"`
	value := ReplaceHostingToolEntry("gh", other, saved)
	if entry("gh", value) != other || !strings.EqualFold(entry("glab", value), glab) {
		t.Fatalf("after choosing gh: %q", value)
	}
	value = ReplaceHostingToolEntry("gh", "", saved)
	if entry("gh", value) != "" || !strings.EqualFold(entry("glab", value), glab) {
		t.Fatalf("after forgetting gh: %q", value)
	}
	if value = ReplaceHostingToolEntry("glab", "", value); value != "" {
		t.Fatalf("after forgetting both: %q", value)
	}
	// A folder chosen for one says nothing about the other.
	if value = ReplaceHostingToolEntry("gh", both, ""); entry("gh", value) == "" || entry("glab", value) != "" {
		t.Fatalf("a folder for gh: %q", value)
	}
	// A path that stopped working is still the one of its program.
	gone := filepath.Join(both, "gone", "glab")
	if value = ReplaceHostingToolEntry("gh", other, `"`+gone+`"`); entry("glab", value) != gone {
		t.Fatalf("a missing glab: %q", value)
	}
}
