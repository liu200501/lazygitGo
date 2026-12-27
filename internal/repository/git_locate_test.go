package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// resetToolPath makes the test's PATH the one the app started with. Call it after
// t.Setenv, which gives the real one back.
func resetToolPath(t *testing.T) {
	t.Helper()
	reset := func() {
		toolPath.Lock()
		toolPath.captured, toolPath.original, toolPath.git, toolPath.lfs = false, "", "", ""
		toolPath.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

// realGit copies nothing: it is the Git of this computer, and its folder.
func realGit(t *testing.T) string {
	t.Helper()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	return program
}

func placeFile(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckGitPathTakesWhatPeopleChoose(t *testing.T) {
	root := filepath.Join(t.TempDir(), "My Git")
	program := placeFile(t, root, "cmd", gitProgramName())
	bash := placeFile(t, root, "git-bash.exe")
	other := placeFile(t, root, "notepad.exe")
	empty := t.TempDir()
	for _, entry := range []string{program, filepath.Dir(program), root, bash, `"` + program + `"`, "  " + root + "  "} {
		if got, err := CheckGitPath(entry); err != nil || got != program {
			t.Errorf("CheckGitPath(%q) = %q, %v", entry, got, err)
		}
	}
	for entry, want := range map[string]error{
		"": ErrGitPathMissing, "  ": ErrGitPathMissing, filepath.Join(root, "gone"): ErrGitPathMissing,
		empty: ErrGitPathEmptyFolder, other: ErrGitPathWrongName,
	} {
		if _, err := CheckGitPath(entry); !errors.Is(err, want) {
			t.Errorf("CheckGitPath(%q) error = %v, want %v", entry, err, want)
		}
	}
}

func TestSetGitPathWorksAtOnceAndSurvivesTheLFSPath(t *testing.T) {
	program := realGit(t)
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	resetToolPath(t)
	chosen := placeFile(t, t.TempDir(), gitProgramName())
	if err := SetGitPath(chosen); err != nil {
		t.Fatal(err)
	}
	// Every change of the settings sets both, one after the other.
	_ = SetGitLFSPath("")
	if got, err := exec.LookPath("git"); err != nil || got != chosen {
		t.Fatalf("the chosen Git is not used: %q, %v", got, err)
	}
	if err := SetGitPath(program); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(os.Getenv("PATH"), filepath.Dir(chosen)) {
		t.Fatalf("the former choice stays on PATH: %q", os.Getenv("PATH"))
	}
	if info := DetectGit(context.Background()); !info.Installed || !info.VersionKnown {
		t.Fatalf("DetectGit = %+v", info)
	}
	if err := SetGitPath(filepath.Join(empty, "gone")); !errors.Is(err, ErrGitPathMissing) {
		t.Fatalf("a missing choice gives %v", err)
	}
	if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), empty) {
		t.Fatal("a choice that cannot be used took the original PATH away")
	}
}

func TestSearchGitTellsOfAChoiceThatIsGone(t *testing.T) {
	realGit(t)
	t.Setenv("PATH", os.Getenv("PATH"))
	resetToolPath(t)
	gone := filepath.Join(t.TempDir(), "gone")
	_ = SetGitPath(gone)
	search := SearchGit(context.Background())
	if search.Entry != gone || !errors.Is(search.EntryError, ErrGitPathMissing) {
		t.Fatalf("search = %+v", search)
	}
	if !search.Current.Installed {
		t.Fatal("the Git on PATH is not used instead")
	}
	for _, other := range search.Others {
		if gitInstallation(other.Path) == gitInstallation(search.Current.Path) {
			t.Errorf("the Git in use is listed again: %s", other.Path)
		}
	}
}

func TestAGitThatDoesNotRunSaysWhy(t *testing.T) {
	broken := placeFile(t, t.TempDir(), gitProgramName())
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(broken, []byte("#!/bin/sh\necho 'agree to the license' >&2\nexit 69\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	info := readGit(context.Background(), broken)
	if info.Installed || info.Problem == "" || info.Path != broken {
		t.Fatalf("info = %+v", info)
	}
	if runtime.GOOS != "windows" && info.Problem != "agree to the license" {
		t.Fatalf("problem = %q", info.Problem)
	}
}

func TestAddToPathKeepsTheOrderAndAddsOnlyWhatIsNew(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	separator := string(os.PathListSeparator)
	got := addToPath(a+separator+b, []string{b + string(filepath.Separator), "", "relative", `"` + c + `"`, a, c})
	if want := strings.Join([]string{a, b, c}, separator); got != want {
		t.Fatalf("PATH = %q, want %q", got, want)
	}
}

func TestGitDirectoriesHaveNoRelativeFolder(t *testing.T) {
	none := func(string) string { return "" }
	for _, goos := range []string{"darwin", "linux"} {
		if got := gitDirectories(goos, "", none); len(got) == 0 {
			t.Errorf("%s has no folders", goos)
		}
	}
	for _, directory := range gitDirectories("windows", "", none) {
		if filepath.IsAbs(directory) {
			continue
		}
		t.Errorf("windows without its variables looks in %q", directory)
	}
}

// What the system's PATH has and this process's lacks is found from then on.
func TestRefreshPathTakesInTheSystems(t *testing.T) {
	added := systemPathDirectories()
	if len(added) == 0 {
		t.Skip("the system keeps no PATH")
	}
	first := t.TempDir()
	t.Setenv("PATH", first)
	resetToolPath(t)
	RefreshPath()
	path := filepath.SplitList(os.Getenv("PATH"))
	for _, directory := range filepath.SplitList(addToPath("", added)) {
		if directory != "" && !slices.ContainsFunc(path, func(part string) bool { return strings.EqualFold(filepath.Clean(part), filepath.Clean(directory)) }) {
			t.Errorf("%s is missing", directory)
		}
	}
	if !slices.Contains(path, first) {
		t.Error("the PATH it had is gone")
	}
}
