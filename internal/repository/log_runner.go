package repository

import (
	"strings"
	"sync"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// registeredCommandRunner gives streamed output an unambiguous owner. The
// GUI hook newWriter has no command argument, so a writer registered late
// cannot be associated merely by "the last command name". Register the real
// CmdObj.Args here and serialize streamed command execution: this covers both
// direct git builders and the SSH runner, including hook stderr/stdout.
type registeredCommandRunner struct {
	run      oscommands.ICmdObjRunner
	log      *CommandLog
	streamMu sync.Mutex
	// jj refuses Git mutations once the session reads the repository with jj.
	jj *jjState
	// staging keeps what was staged across a rebase.
	staging *stagingKeeper
	// denied notes git commands the operating system refused for ownership.
	denied *permissionTracker
}

func (r *registeredCommandRunner) start(cmd *oscommands.CmdObj) func() {
	useLiteralPathspecs(cmd)
	if r.jj != nil && r.jj.own != nil {
		if args := cmd.Args(); len(args) > 0 && args[0] == "git" {
			cmd.AddEnvVars(r.jj.own.env()...)
		}
	}
	// Lazygit treats credential-aware commands as streams even without an
	// explicit StreamOutput flag. They use runAndStreamAux and require the
	// same owner token and serialization as explicitly streamed commands.
	if cmd.ShouldStreamOutput() || cmd.GetCredentialStrategy() != oscommands.NONE {
		r.streamMu.Lock()
		if cmd.ShouldLog() {
			r.log.registerStreamingCommand(repoCommandText(cmd.Args()))
		} else {
			r.log.setSilentStream(true)
		}
		return func() {
			r.log.endStreamingCommand()
			r.streamMu.Unlock()
		}
	}
	// Ordinary commands keep their existing library log callback. Logging a
	// second registration here would produce an entry before every command.
	return func() {}
}

func (r *registeredCommandRunner) Run(cmd *oscommands.CmdObj) error {
	if err := r.jj.guard(cmd.Args()); err != nil {
		return err
	}
	return r.staging.around(cmd, func() error {
		defer r.start(cmd)()
		err := r.run.Run(cmd)
		r.denied.note(cmd.Args(), err)
		return err
	})
}

func (r *registeredCommandRunner) RunWithOutput(cmd *oscommands.CmdObj) (string, error) {
	if err := r.jj.guard(cmd.Args()); err != nil {
		return "", err
	}
	var output string
	err := r.staging.around(cmd, func() error {
		defer r.start(cmd)()
		var err error
		output, err = r.run.RunWithOutput(cmd)
		r.denied.note(cmd.Args(), err)
		return err
	})
	return output, err
}

func (r *registeredCommandRunner) RunWithOutputs(cmd *oscommands.CmdObj) (string, string, error) {
	if err := r.jj.guard(cmd.Args()); err != nil {
		return "", "", err
	}
	var stdout, stderr string
	err := r.staging.around(cmd, func() error {
		defer r.start(cmd)()
		var err error
		stdout, stderr, err = r.run.RunWithOutputs(cmd)
		return err
	})
	return stdout, stderr, err
}

func (r *registeredCommandRunner) RunAndProcessLines(cmd *oscommands.CmdObj, onLine func(string) (bool, error)) error {
	if err := r.jj.guard(cmd.Args()); err != nil {
		return err
	}
	finish := r.start(cmd)
	defer finish()
	return r.run.RunAndProcessLines(cmd, onLine)
}

// repoCommandText deliberately matches CmdObj.ToString, so the later lazygit
// log-callback is recognized as the same command rather than duplicated.
func repoCommandText(arguments []string) string {
	words := append([]string(nil), arguments...)
	for i, word := range words {
		if strings.Contains(word, " ") {
			words[i] = `"` + word + `"`
		}
	}
	return strings.Join(words, " ")
}
