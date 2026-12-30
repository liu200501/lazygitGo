package launch

import "slices"

// loginArgument is what MyGo has the system pass when it starts the app at
// login. MyGo takes it out of os.Args before main runs, so the detached copy
// that replaces the launcher has to be given it again.
const loginArgument = "--mygo-opened-at-login"

// detachedArguments are the arguments of the detached copy: the launcher's own,
// and the login argument if commandLine, as the system passed it, has it.
func detachedArguments(commandLine, arguments []string) []string {
	if len(commandLine) > 1 && slices.Contains(commandLine[1:], loginArgument) {
		return append([]string{loginArgument}, arguments...)
	}
	return arguments
}
