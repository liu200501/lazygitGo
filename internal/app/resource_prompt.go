package app

import (
	"bytes"
	"context"
	"errors"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func guardMessage(reason guardReason) string {
	switch reason {
	case guardMemory:
		return tr("lazygitGo is using most of the computer's memory.")
	case guardCPU:
		return tr("lazygitGo is using almost all of the computer's processor.")
	}
	return tr("lazygitGo is not responding.")
}

// nativePrompt asks through a dialog the platform draws: the app's own window
// may be the thing that is stuck. It reports whether to restart, and false (keep
// waiting) when no dialog could be shown.
func nativePrompt(reason guardReason) bool {
	title := appName
	message := guardMessage(reason) + "\n" + tr("Restart it, or keep waiting?")
	restart, keep := tr("Restart"), tr("Keep waiting")
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		script := `display dialog ` + appleScriptQuote(message) + ` with title ` + appleScriptQuote(title) +
			` buttons {` + appleScriptQuote(keep) + `, ` + appleScriptQuote(restart) + `} default button ` + appleScriptQuote(keep) + ` with icon caution`
		output, err := exec.CommandContext(ctx, "osascript", "-e", script).Output()
		return err == nil && bytes.Contains(output, []byte("button returned:"+restart))
	case "windows":
		script := `Add-Type -AssemblyName PresentationFramework; ` +
			`[System.Windows.MessageBox]::Show(` + powershellQuote(message+"\n\nYes: "+restart+"\nNo: "+keep) + `,` + powershellQuote(title) + `,'YesNo','Warning')`
		command := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", script)
		repository.ConfigureBackgroundCommand(command)
		output, err := command.Output()
		return err == nil && strings.TrimSpace(string(output)) == "Yes"
	}
	if path, err := exec.LookPath("zenity"); err == nil {
		err := exec.CommandContext(ctx, path, "--question", "--title="+title, "--text="+message, "--ok-label="+restart,
			"--cancel-label="+keep, "--icon-name=dialog-warning", "--width=420").Run()
		return err == nil
	}
	if path, err := exec.LookPath("kdialog"); err == nil {
		err := exec.CommandContext(ctx, path, "--title", title, "--yes-label", restart, "--no-label", keep, "--warningyesno", message).Run()
		return err == nil
	}
	if path, err := exec.LookPath("xmessage"); err == nil {
		err := exec.CommandContext(ctx, path, "-center", "-buttons", restart+":10,"+keep+":11", "-default", keep, message).Run()
		var exit *exec.ExitError
		return errors.As(err, &exit) && exit.ExitCode() == 10
	}
	log.Printf("%s: no dialog program is available to ask whether to restart", reasonLog(reason))
	return false
}

func reasonLog(reason guardReason) string {
	return [...]string{"not responding", "memory", "processor"}[reason]
}

func appleScriptQuote(text string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text) + `"`
}

func powershellQuote(text string) string {
	return `'` + strings.ReplaceAll(text, `'`, `''`) + `'`
}

// restartProcess starts the app again in place of this one.
func restartProcess() {
	executable, err := os.Executable()
	if err != nil {
		log.Printf("restart: %v", err)
		return
	}
	if runtime.GOOS != "windows" {
		// exec replaces the process, so nothing of the stuck one is left to
		// hold the single-instance lock.
		endEffectShown()
		log.Printf("restart: %v", syscall.Exec(executable, os.Args, os.Environ()))
		return
	}
	script := `Start-Sleep -Seconds 2; Start-Process -FilePath ` + powershellQuote(executable)
	if len(os.Args) > 1 {
		quoted := make([]string, 0, len(os.Args)-1)
		for _, arg := range os.Args[1:] {
			quoted = append(quoted, powershellQuote(arg))
		}
		script += ` -ArgumentList ` + strings.Join(quoted, ",")
	}
	restartCommand := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	repository.ConfigureBackgroundCommand(restartCommand)
	if err := restartCommand.Start(); err != nil {
		log.Printf("restart: %v", err)
		return
	}
	endEffectShown()
	os.Exit(0)
}
