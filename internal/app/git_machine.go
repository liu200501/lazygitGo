package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/gitmachine"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The Git setup of the machine that holds the open workspace, where that is an SSH
// server, a container or a WSL distribution: its Git, its default author, and
// whether its repository can push.

type gitMachineKind int

const (
	machineServer gitMachineKind = iota
	machineContainer
	machineWSL
)

type gitMachine struct {
	key, name string
	kind      gitMachineKind
	// distribution is the WSL one.
	distribution string
}

func (m gitMachine) icon() *ui.SVG {
	if m.kind == machineContainer {
		return containerIcon
	}
	return terminalIcon
}

// gitMachineState is what the setup knows of that machine.
type gitMachineState struct {
	machine gitMachine
	// chosen says the setup shows it and not this computer.
	chosen bool

	read, reading bool
	token         uint64
	state         gitmachine.State
	readError     string

	name, email string
	filled      bool
	formError   string
	saving      bool

	route hostingRouteCheck

	remote    string
	checking  bool
	pushToken uint64
	pushed    *gitmachine.Push
	pushError string
}

// gitMachineCalls is what reaches the machine, which tests replace.
type gitMachineCalls struct {
	read      func(context.Context, gitmachine.Runner) (gitmachine.State, error)
	setAuthor func(ctx context.Context, run gitmachine.Runner, name, email string) error
	push      func(ctx context.Context, run gitmachine.Runner, root, remote string) (gitmachine.Push, error)
}

var machineGit = gitMachineCalls{read: gitmachine.Read, setAuthor: gitmachine.SetAuthor, push: gitmachine.CheckPush}

// gitMachine is the machine whose Git the open workspace uses, when it is not
// this computer.
func (a *app) gitMachine() (gitMachine, bool) {
	if a.location.IsRemote() {
		name, _ := a.sshConnectionBadge()
		machine := gitMachine{key: a.location.ProfileID, name: strings.TrimSuffix(name, " · "+tr("Disconnected"))}
		if _, ok := sshworkspace.ContainerProfileFromID(a.location.ProfileID); ok {
			machine.kind = machineContainer
		}
		return machine, true
	}
	if distribution, _, ok := repository.WSLLocation(drawnRepoPath(a.path)); ok {
		return gitMachine{key: "wsl:" + distribution, name: "WSL · " + distribution, kind: machineWSL, distribution: distribution}, true
	}
	return gitMachine{}, false
}

// gitMachineRunner reaches the machine through the connection the workspace has now.
func (a *app) gitMachineRunner(machine gitMachine) (gitmachine.Runner, error) {
	if machine.kind == machineWSL {
		return gitmachine.WSL(machine.distribution), nil
	}
	if current, ok := a.gitMachine(); !ok || current.key != machine.key {
		return nil, errors.New(tr("The workspace on that machine is no longer open."))
	}
	client, err := a.remoteWorkspaceClient()
	if err != nil {
		return nil, err
	}
	return remoteGitRunner(client), nil
}

func remoteGitRunner(client remoteWorkspaceClient) gitmachine.Runner {
	return func(ctx context.Context, dir, name string, args ...string) (string, string, int, error) {
		var stdout, stderr bytes.Buffer
		result, err := client.RunStreaming(ctx, sshworkspace.ExecOptions{Dir: dir, Stdout: &stdout, Stderr: &stderr}, name, args...)
		if err != nil && result.ExitCode > 0 {
			err = nil
		}
		return stdout.String(), stderr.String(), result.ExitCode, err
	}
}

// openMachineGitReady opens the setup at the machine of the open workspace.
func (a *app) openMachineGitReady(tab gitReadyTab) {
	a.openGitReady(tab)
	if _, ok := a.gitMachine(); ok {
		a.chooseGitMachine(true)
	}
}

// chooseGitMachine goes to the workspace's machine or back to this computer, and
// keeps the part that is shown where both have it.
func (a *app) chooseGitMachine(there bool) {
	g := &a.gitReady
	if there == g.there.chosen {
		return
	}
	g.there.chosen = there
	tab := g.tab
	switch {
	case there && tab == gitReadyKeys:
		tab = gitReadyPush
	case !there && tab == gitReadyPush:
		tab = gitReadyKeys
	}
	if there && !g.there.read {
		a.readGitMachine()
	}
	a.chooseGitReadyTab(tab)
}

func (a *app) readGitMachine() {
	there := &a.gitReady.there
	there.token++
	there.reading, there.readError = true, ""
	token, machine, generation := there.token, there.machine, a.generation
	run, err := a.gitMachineRunner(machine)
	finish := func(state gitmachine.State, err error) {
		there := &a.gitReady.there
		if token != there.token || machine.key != there.machine.key || generation != a.generation {
			return
		}
		there.reading = false
		if err != nil {
			there.readError = machineError(machine, err)
			return
		}
		there.read, there.state = true, state
		if !there.filled {
			there.filled = true
			there.name, there.email = state.Name, state.Email
			if state.Name == "" && state.Email == "" {
				// The likely answer; it is only written when the user saves it.
				own := a.ownDefaultAuthor()
				there.name, there.email = own.Name, own.Email
			}
		}
	}
	if err != nil {
		finish(gitmachine.State{}, err)
		return
	}
	read := machineGit.read
	go func() {
		defer a.recoverBackground()
		state, err := read(context.Background(), run)
		a.update(func() { finish(state, err) })
	}()
}

// machineError is why the machine could not be asked. A connection that ended says
// only that, in the words of its protocol.
func machineError(machine gitMachine, err error) string {
	switch {
	case !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed):
		return safeError(err)
	case machine.kind == machineContainer:
		return tr("The connection to the container was lost.")
	}
	return tr("The connection to the SSH host was lost.")
}

// ownDefaultAuthor is this computer's default author.
func (a *app) ownDefaultAuthor() gitidentity.Author {
	for _, identity := range a.identity.set.Identities {
		if identity.Default && identity.Name != "" && identity.Email != "" {
			return gitidentity.Author{Name: identity.Name, Email: identity.Email}
		}
	}
	return a.gitReady.author
}

// authorProblem says why a name and an email cannot be an author.
func authorProblem(name, email string) string {
	switch {
	case name == "" || email == "":
		return tr("Enter a name and an email.")
	case !emailShape.MatchString(email):
		return tr("That does not look like an email address.")
	case strings.ContainsAny(name, "<>\r\n"):
		return tr("The name cannot contain < or >.")
	}
	return ""
}

// saveMachineAuthor shows what changes on the machine first.
func (a *app) saveMachineAuthor() {
	there := &a.gitReady.there
	if there.saving || !there.state.Ready() {
		return
	}
	name, email := strings.TrimSpace(there.name), strings.TrimSpace(there.email)
	if there.formError = authorProblem(name, email); there.formError != "" {
		return
	}
	badges := []confirmBadge{{tr("Machine"), there.machine.name}}
	if there.state.User != "" {
		badges = append(badges, confirmBadge{tr("Account"), there.state.User})
	}
	if old := authorText(there.state.Name, there.state.Email); old != "" {
		badges = append(badges, confirmBadge{tr("Now"), old})
	}
	badges = append(badges, confirmBadge{tr("New"), authorText(name, email)})
	detail := "This writes user.name and user.email to that account's global Git configuration. Everyone who uses the same account there commits as this author. Repositories with an author of their own keep it."
	if there.inContainer() {
		detail = "This writes user.name and user.email to the global Git configuration inside the container. It is gone when the container is recreated. Repositories with an author of their own keep it."
	}
	a.askConfirm(confirmRequest{
		title: "Set the default author there?", message: trf("New commits on %s will be from this author.", there.machine.name), detail: detail,
		badges: badges, confirmLabel: "Save", icon: identityIcon, run: func() { a.writeMachineAuthor(name, email) },
	})
}

func authorText(name, email string) string {
	if email == "" {
		return name
	}
	return strings.TrimSpace(name + " <" + email + ">")
}

func (a *app) writeMachineAuthor(name, email string) {
	there := &a.gitReady.there
	machine, generation := there.machine, a.generation
	run, err := a.gitMachineRunner(machine)
	if err != nil {
		there.formError = safeError(err)
		return
	}
	there.saving = true
	set := machineGit.setAuthor
	go func() {
		defer a.recoverBackground()
		err := set(context.Background(), run, name, email)
		a.update(func() {
			there := &a.gitReady.there
			if machine.key != there.machine.key || generation != a.generation {
				return
			}
			there.saving = false
			if err != nil {
				there.formError = machineError(machine, err)
				return
			}
			a.notifyToast(appToast{kind: "success", title: trf("Commits on %s are from %s", machine.name, email), timeout: 6 * time.Second})
			// What Git answers now, which another configuration could still decide.
			a.readGitMachine()
			if a.session != nil {
				a.loadUserIdentity()
			}
		})
	}()
}

// inContainer says that nothing set or installed there outlives the container.
func (s *gitMachineState) inContainer() bool {
	return s.machine.kind == machineContainer || s.state.Container
}

// checkMachinePush tries a push without sending anything.
func (a *app) checkMachinePush() {
	there := &a.gitReady.there
	if there.checking || a.session == nil {
		return
	}
	machine, generation, remote, root := there.machine, a.generation, there.remote, a.snapshot.Root
	if _, directory, ok := repository.WSLLocation(root); ok {
		root = directory
	}
	there.pushToken++
	token := there.pushToken
	there.pushed, there.pushError = nil, ""
	run, err := a.gitMachineRunner(machine)
	if err != nil {
		there.pushError = safeError(err)
		return
	}
	there.checking = true
	push := machineGit.push
	go func() {
		defer a.recoverBackground()
		result, err := push(context.Background(), run, root, remote)
		a.update(func() {
			there := &a.gitReady.there
			if token != there.pushToken || machine.key != there.machine.key || generation != a.generation {
				return
			}
			there.checking = false
			if err != nil {
				there.pushError = machineError(machine, err)
				return
			}
			there.pushed = &result
		})
	}()
}

// choosePushRemote picks the remote to try, and drops the answer for another.
func (a *app) choosePushRemote(name string) {
	there := &a.gitReady.there
	there.remote, there.pushed, there.pushError, there.checking = name, nil, "", false
	there.pushToken++
}

// typeMachineCommand puts a command into a terminal on the machine. It does not run
// it: the user reads it and presses Enter.
func (a *app) typeMachineCommand(command string) {
	a.closeGitReady()
	a.typeLineInNewTerminal(command)
}

// warnWithoutWSLGit explains a WSL folder that failed to open for want of Git in
// its distribution, which the error itself does not say.
func (a *app) warnWithoutWSLGit(path string) {
	distribution, _, ok := repository.WSLLocation(cleanRepoPath(path))
	if !ok {
		return
	}
	read, generation := machineGit.read, a.generation
	go func() {
		defer a.recoverBackground()
		state, err := read(context.Background(), gitmachine.WSL(distribution))
		if err != nil || state.Ready() {
			return
		}
		a.update(func() {
			if generation == a.generation {
				a.notifyMachineWithoutGit("WSL · " + distribution)
			}
		})
	}()
}

func (a *app) notifyMachineWithoutGit(machine string) {
	a.notifyToast(appToast{
		id: gitInitOfferToastID, kind: "warning", title: "Git is not installed",
		description: trf("%s has no Git. It is needed there for changes, history, branches and the other repository features.", machine),
		action:      "How to install it", onAction: func() { a.openMachineGitReady(gitReadyGit) }, timeout: -1,
	})
}

// machinePushText says in words how the check ended, and what to do about it.
func machinePushText(push gitmachine.Push, machine gitMachine) (title, advice string) {
	host := push.Host
	if host == "" {
		host = push.URL
	}
	switch push.Outcome {
	case gitmachine.CanPush:
		if !push.Certain() {
			return trf("%s can sign in to %s, which offers to take a push.", machine.name, host),
				tr("Gitea and Forgejo check the right to write only when something is really pushed. Branch protection and hooks can turn down a push too.")
		}
		return trf("%s can push to %s.", machine.name, push.Remote), tr("Branch protection and hooks on the server can still turn down a single push.")
	case gitmachine.CanRead:
		return trf("%s can reach %s.", machine.name, push.Remote), tr("There is no commit yet to try a push with. Check again after the first one.")
	case gitmachine.NoRemote:
		return tr("This repository has no remote."), tr("Add one under Remotes, then check again.")
	case gitmachine.UnknownHost:
		return trf("%s has never connected to %s.", machine.name, host), tr("Connect once in a terminal there. Compare the fingerprint with the one the service publishes before you accept it.")
	case gitmachine.ChangedHost:
		return trf("%s answers with another key than before.", host), tr("Somebody may be in between, or the server changed its key. Ask who runs it before you go on.")
	case gitmachine.NoKey:
		return trf("%s has no SSH key to offer.", machine.name), trf("Make a key there and add its public half to your account on %s, or use an HTTPS address with a sign-in.", host)
	case gitmachine.KeyRefused:
		return trf("%s does not know the SSH key of %s.", host, machine.name), tr("Add the public key from that machine to your account. The keys of this computer are not used there.")
	case gitmachine.KeyLocked:
		return tr("The SSH key there has a passphrase."), tr("Add it to an SSH agent on that machine so that Git can use it.")
	case gitmachine.KeyExposed:
		return tr("SSH refuses the key there."), tr("Other users of that machine can read the file. Allow only its owner to read it.")
	case gitmachine.NoSSH:
		return trf("%s has no ssh program.", machine.name), tr("Install the OpenSSH client there, or use an HTTPS address.")
	case gitmachine.NoCredentials:
		advice = tr("Set up a credential helper there, or use an SSH address. The sign-ins of this computer are not used there.")
		if machine.kind == machineWSL {
			advice = tr("Set up a credential helper in the distribution, or use an SSH address. It can also use the credential manager of Git for Windows.")
		}
		return trf("Git on %s has no sign-in for %s.", machine.name, host), advice
	case gitmachine.CredentialsRefused:
		return trf("%s did not accept the sign-in of %s.", host, machine.name), tr("The token may have expired or been revoked. Services such as GitHub take a token, not a password.")
	case gitmachine.NoAccess:
		return tr("The account used there may not push to this repository."), tr("Ask for write access, push to a fork, or use another account there.")
	case gitmachine.NotFound:
		return tr("The server does not have this repository."), tr("Check the address of the remote. A private repository also looks missing to an account without access.")
	case gitmachine.Unreachable:
		return trf("%s did not answer.", host), trf("Check the network, VPN or proxy of %s; some networks block SSH.", machine.name)
	case gitmachine.Certificate:
		return trf("%s does not trust the certificate of %s.", machine.name, host), tr("A small image may lack the ca-certificates package. A company server may need its own certificate installed there.")
	case gitmachine.Untrusted:
		return tr("Git does not trust this folder."), tr("Another user owns it there. Open the folder from the SSH or Docker window to trust it, or change its owner.")
	}
	return tr("The check did not succeed."), ""
}
