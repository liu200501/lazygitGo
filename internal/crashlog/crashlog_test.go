package crashlog

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

func hide(text string) string { return strings.ReplaceAll(text, "hunter2", "***") }

func report(t *testing.T, l *Log) string {
	t.Helper()
	var out strings.Builder
	if err := l.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The child ends as the app does: by a panic nothing contains, which the
// runtime writes to crash.log.
func TestRealCrashIsKeptForTheNextRun(t *testing.T) {
	if dir := os.Getenv("CRASHLOG_CHILD"); dir != "" {
		Start(dir, "1.2.3", hide)
		file, err := os.OpenFile(filepath.Join(dir, crashName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil || debug.SetCrashOutput(file, debug.CrashOptions{}) != nil {
			os.Exit(0)
		}
		go func() { panic("boom hunter2") }()
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
	dir := t.TempDir()
	command := exec.Command(os.Args[0], "-test.run=^TestRealCrashIsKeptForTheNextRun$")
	command.Env = append(os.Environ(), "CRASHLOG_CHILD="+dir)
	if err := command.Run(); err == nil {
		t.Fatal("the child did not crash")
	}
	l := Start(dir, "1.2.4", hide)
	text := report(t, l)
	for _, want := range []string{"lazygitGo 1.2.3", "panic: boom ***", "goroutine "} {
		if l.Previous() == "" || !strings.Contains(text, want) {
			t.Errorf("no %q in %q:\n%s", want, l.Previous(), text)
		}
	}
	if strings.Contains(text, "hunter2") {
		t.Error("the secret was kept")
	}
	// The run after that did not follow a crash, and still has the file.
	if l = Start(dir, "1.2.4", hide); l.Previous() != "" || !strings.Contains(report(t, l), "boom") {
		t.Errorf("previous = %q", l.Previous())
	}
}

func TestOnlyTheLatestCrashesAreKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, crashName)
	for i := range keptCrashes + 2 {
		if err := os.WriteFile(path, []byte("crash number "+strconv.Itoa(i)), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, i+1, 0, 0, 0, 0, time.Local)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		Start(dir, "1", hide)
	}
	l := Start(dir, "1", hide)
	text := report(t, l)
	if len(l.crashes()) != keptCrashes || strings.Contains(text, "number 1") || !strings.Contains(text, "number 6") {
		t.Fatalf("kept %q:\n%s", l.crashes(), text)
	}
}

func TestFaultsAreBounded(t *testing.T) {
	l := Start(t.TempDir(), "9.9", hide)
	if !strings.Contains(report(t, l), "None.") {
		t.Fatal("a new log is not empty")
	}
	for range 50 {
		l.Fault("same hunter2", []byte("the stack"))
	}
	for i := range 2 * sessionFault {
		l.Fault(errors.New("fault "+strconv.Itoa(i)), nil)
	}
	text := report(t, l)
	if n := strings.Count(text, "same ***"); n != sameFaults {
		t.Errorf("the same fault was written %d times", n)
	}
	if n := strings.Count(text, "lazygitGo 9.9"); n != sessionFault {
		t.Errorf("%d faults were written", n)
	}
	if !strings.Contains(text, "the stack") || strings.Contains(text, "hunter2") {
		t.Error("the stack is missing or the secret is not")
	}
}

func TestFaultLogStartsOverWhenLarge(t *testing.T) {
	l := Start(t.TempDir(), "1", hide)
	path := filepath.Join(l.dir, faultsName)
	if err := os.WriteFile(path, make([]byte, maxFaults+1), 0o600); err != nil {
		t.Fatal(err)
	}
	l.Fault("later", nil)
	if info, err := os.Stat(path); err != nil || info.Size() > 1000 {
		t.Fatalf("%v %v", info, err)
	}
}

func TestWithoutAFolderNothingFails(t *testing.T) {
	var l *Log
	l.Fault("x", nil)
	if l.Previous() != "" || !strings.Contains(report(t, l), "no log folder") {
		t.Fatal("a nil log does something")
	}
	Start(filepath.Join(t.TempDir(), "missing"), "1", hide).Fault("x", nil)
}
