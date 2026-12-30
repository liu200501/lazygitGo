package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// sudoUIState is the dialog that runs a refused git command again with sudo.
// The password lives here only while the dialog is open and is cleared the
// moment it is sent; it is never saved, logged or put in a command line.
type sudoUIState struct {
	open     bool
	busy     bool
	command  string
	args     []string
	password string
	err      string
	// danger names how much the command can destroy ("" for an ordinary one),
	// and understood is the user's tick that they accept it.
	danger     string
	understood bool
	// direct says the user chose the command from a menu, rather than it having
	// been refused first.
	direct bool
	// files lists what a clean would remove, read without sudo, so it can miss
	// folders the user cannot read; previewing says the read is still running.
	files      []string
	previewing bool
}

// canRunWithSudo says whether the refused command can be run with a password
// here: a local repository, and a command whose arguments are known.
func (a *app) canRunWithSudo(denied *repository.PermissionError) bool {
	if denied == nil || len(denied.Args) == 0 || a.location.IsRemote() {
		return false
	}
	_, ok := a.session.(repository.PrivilegedSession)
	return ok
}

func (a *app) openSudoPassword(denied *repository.PermissionError) {
	if !a.canRunWithSudo(denied) {
		return
	}
	a.sudo = sudoUIState{open: true, command: "sudo " + denied.Command, args: append([]string(nil), denied.Args...),
		danger: repository.DangerOf(denied.Args)}
}

// sudoMenuAvailable says a command can be run with sudo from a menu here.
func (a *app) sudoMenuAvailable() bool {
	if a.session == nil || a.actionBusy || a.location.IsRemote() {
		return false
	}
	_, ok := a.session.(repository.PrivilegedSession)
	return ok
}

// openSudoRun opens the password dialog for a git command the user chose from
// a menu, such as removing untracked files that another user owns. A clean
// lists what it would remove, read in the background so the dialog opens at once.
func (a *app) openSudoRun(args []string) {
	if !a.sudoMenuAvailable() {
		return
	}
	state := sudoUIState{open: true, direct: true, command: "sudo git " + strings.Join(args, " "),
		args: append([]string(nil), args...), danger: repository.DangerOf(args)}
	clean := args[0] == "clean"
	state.previewing = clean
	a.sudo = state
	if !clean {
		return
	}
	session, ok := a.session.(interface {
		CleanPreview(context.Context, bool) ([]string, error)
	})
	if !ok {
		a.sudo.previewing = false
		return
	}
	includeIgnored := slices.Contains(args, "-fdx") || slices.Contains(args, "-x")
	generation := a.generation
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), 2*time.Minute)
	go func() {
		defer a.recoverBackground()
		defer cancel()
		paths, _ := session.CleanPreview(ctx, includeIgnored)
		a.update(func() {
			if generation != a.generation || !a.sudo.open || !a.sudo.direct {
				return
			}
			a.sudo.files, a.sudo.previewing = paths, false
		})
	}()
}

func (a *app) closeSudoPassword() {
	if a.sudo.busy {
		return
	}
	a.sudo = sudoUIState{}
}

// submitSudoPassword runs the command off the UI thread, so the window and its
// spinner keep moving while sudo works.
func (a *app) submitSudoPassword() {
	state := &a.sudo
	session, ok := a.session.(repository.PrivilegedSession)
	if !ok || state.busy || state.password == "" || state.danger != "" && !state.understood {
		return
	}
	password, args, command := state.password, state.args, state.command
	// The field is emptied before anything else, so the secret is not kept
	// beside the dialog's state while the command runs.
	state.password, state.err, state.busy = "", "", true
	a.runPrivileged(command, func(ctx context.Context) (string, error) {
		defer func() { password = "" }()
		return session.RunGitWithSudo(ctx, args, password)
	})
}

// submitSystemPrompt runs the command through the operating system's own
// password prompt: the password is typed there and never reaches this window.
func (a *app) submitSystemPrompt() {
	state := &a.sudo
	session, ok := a.session.(repository.SystemPromptSession)
	if !ok || state.busy || state.danger != "" && !state.understood {
		return
	}
	args, command := state.args, strings.Replace(state.command, "sudo ", "pkexec ", 1)
	state.password, state.err, state.busy = "", "", true
	a.runPrivileged(command, func(ctx context.Context) (string, error) {
		return session.RunGitWithSystemPrompt(ctx, args)
	})
}

// runPrivileged runs a command with more rights off the UI thread, so the
// window and its spinner keep moving, and reports the result in the dialog.
func (a *app) runPrivileged(command string, run func(context.Context) (string, error)) {
	state := &a.sudo
	generation, log := a.generation, a.commandLog
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		output, err := run(ctx)
		a.update(func() {
			state.busy = false
			if generation != a.generation {
				a.sudo = sudoUIState{}
				return
			}
			if log != nil {
				log.Record(command, strings.TrimSpace(output), err != nil)
			}
			switch {
			case err == nil:
				a.sudo = sudoUIState{}
				a.notify("success", "Done", tr("The command ran with sudo. Its output is in the command log."))
				a.beginRefresh()
			case errors.Is(err, repository.ErrSudoPassword):
				state.err = tr("That password was not accepted. Try again.")
			case errors.Is(err, repository.ErrPromptDismissed):
				state.err = tr("The system password prompt was closed or refused.")
			case errors.Is(err, repository.ErrSudoUnavailable):
				state.err = tr("sudo is not available on this computer.")
			default:
				state.err = lastNonEmptyLine(output, err)
			}
		})
	}()
}

func lastNonEmptyLine(output string, err error) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return repository.RedactSecrets(line)
		}
	}
	return repository.RedactSecrets(err.Error())
}

func (a *app) sudoModal() {
	state := &a.sudo
	a.repositoryFormModal(&state.open, 560, "Run with sudo", "", terminalIcon, func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(live(func() string {
				if state.direct {
					return tr("Run this git command with administrator rights? Use it for files that belong to another user, such as ones a container created.")
				}
				return tr("Some files belong to another user, so git was refused. Run it again with administrator rights?")
			})).Style(s.TextColor(s.Palette.TextMuted))
			ui.Show(live(func() bool { return state.danger != "" }), func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start), s.Padding(10, 12), s.BorderWidth(1),
					s.BorderColor(s.Palette.Danger.Alpha(0.45)), s.Background(s.Palette.Danger.Alpha(0.1)),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
					ui.Icon(conflictIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Danger), s.NoShrink(true))
					ui.Text(live(func() string { return sudoDangerText(state.danger) })).
						Style(s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
				})
			})
			ui.Text(live(func() string { return state.command })).Style(smallText(1), s.Padding(8, 10),
				s.Background(s.Palette.Surface.Alpha(0.6)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }))
			ui.Show(live(func() bool { return state.direct && (state.previewing || len(state.files) > 0) }), func() {
				confirmNoticeBox(func() confirmNotice {
					if state.previewing {
						return confirmNotice{title: tr("Finding the files to remove…"), busy: true}
					}
					return confirmNotice{title: trf("%d files and folders are listed. Folders you cannot read may be missing from this list.", len(state.files)),
						items: state.files, warn: true}
				})
			})
			input := textInput(bind(&state.password)).Password(true).Placeholder(tr("Your password")).
				OnSubmit(handler(a.submitSudoPassword))
			recordedField(input.Element).Label(tr("sudo password")).AutoFocus()
			ui.Show(live(func() bool { return state.err != "" }), func() {
				ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Danger), smallText(1))
			})
			ui.Show(live(func() bool { return state.danger != "" }), func() {
				confirmOptionCard(&state.understood, "I understand this cannot be undone", func() string {
					return tr("Run it only if you are sure about the files it will change.")
				})
			})
			ui.Text(tr("The password goes to sudo once. It is not saved, logged or shown. Files git writes while running as sudo belong to root afterwards.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(live(func() bool { return state.busy }), func() {
				ui.Spinner().Label(tr("Working"))
				ui.Text(tr("Running…")).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.Spacer()
			if repository.SystemPromptAvailable() {
				dialogSecondaryButton(tr("Use system prompt")).Tooltip(tr("Type the password in the system's own dialog instead of here")).
					Disabled(liveBool(func() bool { return state.busy || state.danger != "" && !state.understood })).
					OnClick(handler(a.submitSystemPrompt))
			}
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeSudoPassword))
			navPrimaryButton(tr("Run with sudo")).
				Disabled(liveBool(func() bool {
					return state.busy || state.password == "" || state.danger != "" && !state.understood
				})).
				OnClick(handler(a.submitSudoPassword))
		})
	})
}

// sudoDangerText says what the command about to run with more rights destroys.
func sudoDangerText(danger string) string {
	switch danger {
	case "clean":
		return tr("This permanently deletes untracked files, and ignored ones when it uses -x. They cannot be brought back.")
	case "reset-hard":
		return tr("This throws away every uncommitted change in the tracked files. It cannot be undone.")
	case "overwrite":
		return tr("This overwrites files in your working folder with the committed version. Your edits to them are lost.")
	}
	return ""
}
