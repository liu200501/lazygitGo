package app

import (
	"bytes"
	"context"
	"fmt"

	"github.com/FleetingEcho/lazygitGo/internal/app/proc"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// customCommandSetting is one user-defined shell command bound to an
// optional key. Contexts names the workspace sections the key fires in;
// "everywhere" covers all of them. An empty Key makes the command
// reachable only from the commands menu and the settings list.
type customCommandSetting struct {
	Name     string   `json:"name"`
	Command  string   `json:"command"`
	Key      string   `json:"key,omitempty"`
	Contexts []string `json:"contexts,omitempty"`
	// Confirm asks before the command runs.
	Confirm bool `json:"confirm,omitempty"`
}

// customCommandContexts lists the section ids a command can scope to, in the
// order the settings page presents them.
var customCommandContexts = []struct {
	id   string
	name string
}{
	{"everywhere", "Everywhere"},
	{"changes", "Changes"},
	{"history", "History and graph"},
	{"branches", "Branches"},
	{"remotes", "Remotes"},
	{"stash", "Stash"},
	{"tags", "Tags"},
	{"worktrees", "Worktrees"},
	{"submodules", "Submodules"},
	{"reflog", "Reflog"},
	{"compare", "Compare refs"},
	{"diff", "Diff review"},
	{"code", "Editor"},
}

// keyboardGroupContext maps keyboardCommands groups to custom command
// contexts so a command scoped to "history" fires in History and Graph.
func keyboardGroupContext(group string) string {
	switch group {
	case "Changes":
		return "changes"
	case "History and graph", "Historical files":
		return "history"
	case "Diff review":
		return "diff"
	case "Branches":
		return "branches"
	case "Remotes", "Remote branches":
		return "remotes"
	case "Stash":
		return "stash"
	case "Tags":
		return "tags"
	case "Worktrees":
		return "worktrees"
	case "Submodules":
		return "submodules"
	case "Reflog":
		return "reflog"
	case "Compare refs":
		return "compare"
	case "Code":
		return "code"
	default:
		return ""
	}
}

func normalizeCustomCommands(commands []customCommandSetting) []customCommandSetting {
	if len(commands) == 0 {
		return nil
	}
	known := map[string]bool{}
	for _, ctx := range customCommandContexts {
		known[ctx.id] = true
	}
	normalized := make([]customCommandSetting, 0, len(commands))
	seen := map[string]bool{}
	for _, command := range commands {
		command.Name = strings.TrimSpace(command.Name)
		command.Command = strings.TrimSpace(command.Command)
		if command.Command == "" {
			continue
		}
		if command.Name == "" {
			command.Name = firstLine(command.Command)
		}
		key := strings.ToLower(strings.TrimSpace(command.Key))
		if _, _, ok := parseCustomCommandKey(key); !ok && key != "" {
			key = ""
		}
		command.Key = key
		contexts := make([]string, 0, len(command.Contexts))
		seenContext := map[string]bool{}
		for _, contextID := range command.Contexts {
			contextID = strings.ToLower(strings.TrimSpace(contextID))
			// "everywhere" subsumes the rest, keep it alone.
			if contextID == "everywhere" {
				seenContext = map[string]bool{"everywhere": true}
				contexts = []string{"everywhere"}
				break
			}
			if !known[contextID] || seenContext[contextID] {
				continue
			}
			seenContext[contextID] = true
			contexts = append(contexts, contextID)
		}
		switch {
		case len(contexts) == 0:
			contexts = []string{"everywhere"}
		case len(contexts) > 1 && seenContext["everywhere"]:
			contexts = []string{"everywhere"}
		}
		command.Contexts = contexts
		dedupe := command.Name + "\x00" + command.Key + "\x00" + command.Command
		if seen[dedupe] {
			continue
		}
		seen[dedupe] = true
		normalized = append(normalized, command)
	}
	return normalized
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if len(line) > 60 {
		line = line[:60] + "…"
	}
	return line
}

func customCommandInContext(command customCommandSetting, group string) bool {
	if len(command.Contexts) == 0 {
		return true
	}
	for _, contextID := range command.Contexts {
		if contextID == "everywhere" {
			return true
		}
		if contextID == keyboardGroupContext(group) {
			return true
		}
	}
	return false
}

// shellQuote single-quotes a value for POSIX shells. Commands run through
// sh -c (or cmd /C on Windows); Windows is quoted the way cmd expects.
func shellQuote(value string) string {
	if runtime.GOOS == "windows" {
		return cmdQuote(value)
	}
	return posixShellQuote(value)
}

func posixShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// cmdQuote quotes a value for both of its readers on Windows: cmd.exe, then the
// program splitting its own arguments. Everything is in double quotes except
// the two characters cmd would act on there, which stand outside behind a
// caret: a quote, and the percent sign that starts a variable. A commit subject
// must not become code.
func cmdQuote(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	backslashes := 0
	// Backslashes before a quote are doubled, or the program reads it as one.
	double := func() {
		out.WriteString(strings.Repeat(`\`, backslashes))
		backslashes = 0
	}
	for _, r := range value {
		switch r {
		case '\\':
			backslashes++
			out.WriteRune(r)
			continue
		case '"':
			double()
			out.WriteString(`"\^""`)
		case '%':
			double()
			out.WriteString(`"^%"`)
		default:
			out.WriteRune(r)
		}
		backslashes = 0
	}
	double()
	out.WriteByte('"')
	return out.String()
}

// customCommandPlaceholders is deliberately a single-pass expansion. A
// placeholder-looking sequence inside a branch name, path, or other value is
// data, not another template instruction. Expanding replacement values again
// could turn a quoted value into executable text.
func customCommandPlaceholders(command string, values map[string]string) string {
	parts := make([]string, 0, 2*len(values))
	quote := shellQuote
	_, dir, wsl := repository.WSLLocation(values["root"])
	if wsl {
		quote = posixShellQuote
	}
	for key, value := range values {
		if wsl && key == "root" {
			value = dir
		}
		parts = append(parts, "{{"+key+"}}", quote(value))
	}
	return strings.NewReplacer(parts...).Replace(command)
}

// commandContextValues collects the values a custom command can reference.
func (a *app) commandContextValues() map[string]string {
	values := map[string]string{
		"root":   a.snapshot.Root,
		"branch": a.snapshot.Branch,
	}
	if a.snapshot.HeadHash != "" {
		values["commit"] = a.snapshot.HeadHash
		values["head"] = a.snapshot.HeadHash
	}
	if commit, ok := a.selectedVisibleCommit(); ok {
		values["commit"] = commit.Hash
		values["commitSubject"] = commit.Subject
	}
	if len(a.snapshot.Files) > 0 {
		index := a.selectedFile
		if index >= 0 && index < len(a.changeRows) && a.changeRows[index].isFile() {
			values["file"] = a.changeRows[index].file.Path
		} else if len(a.snapshot.Files) == 1 {
			values["file"] = a.snapshot.Files[0].Path
		}
	}
	if a.selectedTag >= 0 && a.selectedTag < len(a.snapshot.Tags) {
		values["tag"] = a.snapshot.Tags[a.selectedTag].Name
	}
	if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) {
		values["stash"] = fmt.Sprintf("stash@{%d}", a.snapshot.Stashes[a.selectedStash].Index)
	}
	if remote, ok := a.selectedRemoteName(); ok {
		values["remote"] = remote
	}
	return values
}

func (a *app) selectedRemoteName() (string, bool) {
	if a.selectedRemote >= 0 && a.selectedRemote < len(a.snapshot.Remotes) {
		return a.snapshot.Remotes[a.selectedRemote].Name, true
	}
	if len(a.snapshot.Remotes) == 1 {
		return a.snapshot.Remotes[0].Name, true
	}
	return "", false
}

// runTrustedShellCommand executes a user's command through the local system
// shell with the user's full permissions and the repository as its working
// directory. It is deliberately not a sandbox: commands inherit normal local
// environment/filesystem access and may use the network or write files. Both
// custom commands and Continue checks use this exact implementation, so their
// trust declaration describes the code that actually runs.
func runTrustedShellCommand(ctx context.Context, root, command string) (string, error) {
	return runTrustedShellCommandStream(ctx, root, command, nil)
}

// lockedOutput collects a command's combined output while handing each chunk
// to emit as it arrives. One writer serves stdout and stderr, so they stay
// interleaved in order exactly as CombinedOutput would keep them.
type lockedOutput struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	emit  func(string)
	limit int
}

func (o *lockedOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	if o.limit > 0 {
		o.buf.Write(p[:min(len(p), o.limit-o.buf.Len())])
	} else {
		o.buf.Write(p)
	}
	o.mu.Unlock()
	if o.emit != nil {
		o.emit(string(p))
	}
	return len(p), nil
}

func (o *lockedOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// runTrustedShellCommandStream is runTrustedShellCommand that also reports
// output while the command runs.
func runTrustedShellCommandStream(ctx context.Context, root, command string, emit func(string)) (string, error) {
	return runShellWithOutput(ctx, root, command, &lockedOutput{emit: emit})
}

func runShellWithOutput(ctx context.Context, root, command string, output *lockedOutput) (string, error) {
	cmd := repository.WorkspaceShell(ctx, root, command)
	repository.ConfigureBackgroundCommand(cmd)
	proc.ConfigureCustomCancellation(cmd)
	cmd.Stdout = output
	cmd.Stderr = output
	err := cmd.Run()
	return output.String(), err
}

// runCustomCommand runs a custom command, or an ad-hoc prompt command, in
// the repository root. Output goes to the command log; a toast reports the
// outcome. Custom commands are unavailable in SSH workspaces.
func (a *app) runCustomCommand(command, label string) {
	a.startCustomCommand(command, label)
}

// startCustomCommand is runCustomCommand that reports the command-log record
// it created, or 0 when nothing was started.
func (a *app) startCustomCommand(command, label string) uint64 {
	if strings.TrimSpace(command) == "" {
		return 0
	}
	if a.actionBusy || a.customCommandRunning {
		a.notify("warning", "A command is already running", tr("Wait for the current operation to finish, then try again."))
		return 0
	}
	if a.location.IsRemote() {
		a.notify("warning", "Commands run locally", tr("Custom commands run on this computer and cannot act on an SSH workspace yet."))
		return 0
	}
	if a.snapshot.Root == "" {
		return 0
	}
	root := a.snapshot.Root
	expanded := customCommandPlaceholders(command, a.commandContextValues())
	entryID, complete := a.commandLog.BeginUserCommandEntry(expanded)
	commandLog := a.commandLog
	generation := a.generation
	a.customCommandSeq++
	job := a.customCommandSeq
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.customCommandCancel = cancel
	a.customCommandRunning = true
	work := a.beginWork(workOther, finishedOperation{message: tr("Command finished"), failure: tr("Command failed")})
	a.customCommandDone = make(chan struct{})
	jobDone := a.customCommandDone
	// Publish the running entry immediately, including when the log modal was
	// already open; completion will replace Running with the command's result.
	a.update(func() {})
	done := func(output string, failed bool) {
		// Read before the job's deferred cancel: only the user's Cancel, or a
		// closing repository, has ended the context by now.
		cancelled := ctx.Err() != nil
		complete(output, failed)
		work.land()
		a.update(func() {
			defer work.cancel()
			if job == a.customCommandSeq {
				a.customCommandRunning = false
				a.customCommandCancel = nil
			}
			if generation != a.generation || a.commandLog != commandLog || a.snapshot.Root != root {
				return
			}
			// A command the user stopped did not fail.
			if failed && cancelled {
				a.requestQuietRefresh()
				return
			}
			if failed {
				work.finish(errCommandFailed)
				a.notifyToast(appToast{
					kind:        "error",
					title:       tr("Command failed"),
					description: trf("%s exited with an error. See the command log for its output.", label),
					action:      tr("View log"),
					onAction:    a.openCommandLog,
					timeout:     12 * time.Second,
				})
				return
			}
			work.finish(nil)
			a.notify("success", label, tr("The command completed. Its output is in the command log."))
			a.requestQuietRefresh()
		})
	}
	go func() {
		defer a.recoverBackground()
		defer a.abandonWork(work)
		defer close(jobDone)
		defer cancel()
		output, err := runTrustedShellCommandStream(ctx, root, expanded, func(text string) {
			commandLog.AppendOutput(entryID, text)
		})
		done(output, err != nil)
	}()
	return entryID
}

// cancelCustomCommand stops the running custom command, if any. The command's
// own completion records its result in the log.
func (a *app) cancelCustomCommand() {
	if a.customCommandCancel != nil {
		a.customCommandCancel()
	}
}

// runCustomCommandByMenu runs a stored command from the commands menu.
func (a *app) runCustomCommandByMenu(command customCommandSetting) {
	label := command.Name
	if label == "" {
		label = "Custom command"
	}
	if !command.Confirm {
		a.runCustomCommand(command.Command, label)
		return
	}
	a.askConfirm(confirmRequest{
		title: "Run command", message: trf("Run %s?", label), detail: command.Command, confirmLabel: "Run",
		run: func() { a.runCustomCommand(command.Command, label) },
	})
}

// openCommandPrompt opens the one-off command line, the same as pressing :.
func (a *app) openCommandPrompt() {
	if a.state != stateReady {
		return
	}
	a.commandPromptText = ""
	a.commandPromptOpen = true
}

func (a *app) closeCommandPrompt() {
	a.commandPromptOpen = false
	a.commandPromptText = ""
}

// submitCommandPrompt runs the entered line and closes the prompt.
func (a *app) submitCommandPrompt() {
	command := strings.TrimSpace(a.commandPromptText)
	a.closeCommandPrompt()
	if command == "" {
		return
	}
	a.runCustomCommand(command, commandTitle(command))
}

func commandTitle(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "Command"
	}
	if len(fields) == 1 {
		return fields[0]
	}
	return strings.Join(fields[:2], " ")
}

// commandPromptModal is the one-off command line opened with :. It runs in
// the repository root and leaves the output in the command log.
func (a *app) commandPromptModal() {
	modalOverlay(func() bool { return a.commandPromptOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := handler(a.closeCommandPrompt)
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Run a command"))
			panel.Style(s.Width(620), s.MaxWidth(s.Percent(92)), s.Padding(14), s.Gap(8), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			pressOnBackdrop(back, panel, dismiss)
			panel.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Run a command")).Style(s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, dismiss)
				})
				input := textInput(bind(&a.commandPromptText)).Placeholder(tr("git log --oneline -10")).
					OnSubmit(handler(a.submitCommandPrompt))
				recordedField(input.Element).Label(tr("Command")).AutoFocus()
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Runs in the repository root; output opens in the command log.")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
					dialogSecondaryButton(tr("Cancel")).OnClick(safeEvent0(dismiss))
					navPrimaryButton(tr("Run")).OnClick(handler(a.submitCommandPrompt))
				})
			})
		})
	})
}
