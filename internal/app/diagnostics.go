package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/crashlog"
	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// faultLog keeps crashes and contained faults, or is nil without a log folder,
// as in tests. It is set once, before the window opens.
var faultLog *crashlog.Log

var appStarted = time.Now()

// startFaultLog must run before mygo.App.Run, which starts writing crash.log.
func startFaultLog() {
	defer func() { _ = recover() }() // the app opens without its log
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	faultLog = crashlog.Start(dir, currentAppVersion(), redactDiagnostics)
	safego.SetSink(faultLog.Fault)
	flit.SetPanicHandler(faultLog.Fault)
}

// reportViewFault records what ui.Errored caught, with the stack where it began.
func reportViewFault(err error) {
	var fault *ui.PanicError
	if errors.As(err, &fault) {
		safego.Report(&safego.PanicError{Value: fault.Value, Stack: fault.Stack})
		return
	}
	safego.Report(err)
}

// redactDiagnostics takes out secrets and the user's home folder, whose name is
// often the user's own.
func redactDiagnostics(text string) string {
	text = repository.RedactSecrets(text)
	home, err := os.UserHomeDir()
	if err != nil || len(filepath.Clean(home)) < 4 {
		return text
	}
	home = filepath.Clean(home)
	text = strings.ReplaceAll(text, home, "~")
	return strings.ReplaceAll(text, filepath.ToSlash(home), "~")
}

// tellOfCrashOnceOpen waits for the page to be there: one that opens takes the
// notices of the page before it away.
func (s *shell) tellOfCrashOnceOpen() {
	if faultLog.Previous() == "" {
		return
	}
	s.work.after(crashNoticeDelay, func() {
		if a := s.activeApp(); a != nil && (a.state == stateLoading || a.actionBusy) {
			s.tellOfCrashOnceOpen()
			return
		}
		s.tellOfCrash()
		redraw()
	})
}

// crashNoticeDelay also leaves a page that has just opened time to settle.
const crashNoticeDelay = time.Second

// tellOfCrash says, once, that the run before this one crashed.
func (s *shell) tellOfCrash() {
	a := s.activeApp()
	if a == nil || faultLog.Previous() == "" {
		return
	}
	a.notifyToast(appToast{
		kind: "warning", title: "lazygitGo closed unexpectedly last time",
		description: tr("A crash log was kept on this computer. Nothing was sent."),
		action:      "Export diagnostics", onAction: a.exportDiagnostics,
		moreActions: []appToastAction{{label: "Report a problem", onAction: func() { a.reportCrash(faultLog.Previous()) }}},
		timeout:     30 * time.Second,
	})
}

// exportDiagnostics saves a report the user can read, and attach to an issue.
func (a *app) exportDiagnostics() {
	name := "lazygitgo-diagnostics-" + time.Now().Format("20060102-150405") + ".txt"
	a.saveFile(tr("Export diagnostics"), name, tr("Text files"), []string{"txt"}, "Saved the diagnostics", writeDiagnostics)
}

func writeDiagnostics(w io.Writer) error {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	out := bufio.NewWriter(w)
	fmt.Fprintf(out, "lazygitGo diagnostics\n\n"+
		"This file was made on your computer and was not sent anywhere. Secrets and your home folder were taken out,\n"+
		"but error messages can still name files, branches and servers. Read it before you share it.\n\n"+
		"== Application ==\n\nVersion: %s\nSystem: %s/%s, %d CPUs\nGo: %s\nMade: %s\nRunning for: %s\nMemory: %d MiB in use, %d MiB from the system\nGoroutines: %d\nGit: %s\n",
		currentAppVersion(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version(),
		time.Now().Format("2006-01-02 15:04:05 -07:00"), time.Since(appStarted).Round(time.Second),
		memory.HeapAlloc>>20, memory.Sys>>20, runtime.NumGoroutine(), toolVersion("git"))
	if program, ok := repository.DetectJJ(); ok {
		fmt.Fprintf(out, "jj: %s\n", toolVersion(program))
	}
	fmt.Fprintln(out)
	if err := faultLog.Write(out); err != nil {
		return err
	}
	// What every goroutine is at tells why an app hangs. It holds the app's own
	// function names, and no data.
	var stacks bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&stacks, 1); err == nil {
		fmt.Fprintf(out, "\n== Goroutines ==\n\n%s\n", redactDiagnostics(stacks.String()))
	}
	return out.Flush()
}

func toolVersion(program string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := executil.CommandContext(ctx, program, "--version").Output()
	if err != nil {
		return "not found"
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	return redactDiagnostics(line)
}
