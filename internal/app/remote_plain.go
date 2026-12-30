package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshpool"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// plainRemoteFolder is a folder on an SSH host opened without Git: the Editor
// gets its files through the connection, as it does in a repository, but no
// repository session stands behind it. It owns one lease of the shared SSH
// connection until the tab leaves it.
type plainRemoteFolder struct {
	client remoteWorkspaceClient
	// ssh is the same connection for what only it offers (transfers); nil
	// where a test stands in for the server.
	ssh   *sshworkspace.Client
	root  string
	close func()
	// probe looks around the folder once it is open.
	probe func(context.Context) plainRemoteProbe
}

// plainRemoteProbe is what a plain folder's neighbourhood holds: whether the
// host has Git, and which Git repositories are inside the folder.
type plainRemoteProbe struct {
	gitInstalled bool
	repositories []string
}

// plainRemoteOpener is implemented by the SSH-aware opener.
type plainRemoteOpener interface {
	OpenPlainRemote(ctx context.Context, location workspace.Location) (*plainRemoteFolder, error)
}

func (f *plainRemoteFolder) Close() {
	if f != nil && f.close != nil {
		f.close()
	}
}

func (o appSSHRepositoryOpener) OpenPlainRemote(ctx context.Context, location workspace.Location) (*plainRemoteFolder, error) {
	lease, err := o.acquire(ctx, location)
	if err != nil {
		return nil, err
	}
	return openPlainRemoteWith(lease, location)
}

// openPlainRemoteWith opens the folder over lease, which the folder then owns.
func openPlainRemoteWith(lease *sshpool.Lease, location workspace.Location) (*plainRemoteFolder, error) {
	client := lease.Client()
	info, err := client.Stat(location.Root)
	if err != nil {
		_ = lease.Close()
		return nil, fmt.Errorf("open SSH folder: %w", err)
	}
	if !info.IsDir() {
		_ = lease.Close()
		return nil, fmt.Errorf("open SSH folder: %s is not a folder", location.Root)
	}
	folder := &plainRemoteFolder{
		client: client, ssh: client, root: location.Root,
		close: func() { _ = lease.Close() },
	}
	folder.probe = func(ctx context.Context) plainRemoteProbe {
		return probePlainRemote(ctx, client, location.Root)
	}
	return folder, nil
}

// probePlainRemote asks the host whether it has Git and which repositories sit
// inside the folder. Both are best effort and bounded in time: a folder the
// scan cannot read simply reports none.
func probePlainRemote(ctx context.Context, client *sshworkspace.Client, root string) plainRemoteProbe {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var probe plainRemoteProbe
	if result, err := client.Run(ctx, "", "git", "--version"); err == nil && result.ExitCode == 0 {
		probe.gitInstalled = true
	}
	if repositories, err := client.FindGitRepositories(ctx, root, 3, 50); err == nil {
		probe.repositories = repositories
	}
	return probe
}

// closePlainRemote lets go of the folder a plain remote tab held.
func (a *app) closePlainRemote() {
	if a.plainRemote != nil {
		a.plainRemote.Close()
		a.plainRemote = nil
	}
}

// remoteSSHClient is the SSH connection of the open remote workspace, whether
// a repository session or a plain folder holds it.
func (a *app) remoteSSHClient() (*sshworkspace.Client, error) {
	if a.session == nil {
		if a.plainRemote != nil && a.plainRemote.ssh != nil {
			return a.plainRemote.ssh, nil
		}
		return nil, errors.New("remote repository SSH client is not connected")
	}
	provider, ok := a.session.(sshClientSession)
	if !ok {
		return nil, errors.New("remote repository session does not provide an SSH client")
	}
	client := provider.SSHClient()
	if client == nil {
		return nil, errors.New("remote repository SSH client is not connected")
	}
	return client, nil
}

// openPlainRemote opens a folder that is not a Git repository in the Editor.
// It runs on the opening goroutine; ok reports that this path took the open.
func (a *app) openPlainRemote(ctx context.Context, path string, generation uint64) (handled bool) {
	location, err := workspace.Parse(path)
	if err != nil || !location.IsRemote() {
		return false
	}
	opener, ok := a.opener.(plainRemoteOpener)
	if !ok {
		return false
	}
	folder, openErr := opener.OpenPlainRemote(ctx, location)
	a.update(func() {
		if generation != a.generation {
			folder.Close()
			return
		}
		if openErr != nil {
			a.setOpenError(path, generation, openErr)
			return
		}
		a.cancelOpen = nil
		a.closePlainRemote()
		a.plainRemote = folder
		a.installOpenedRepository(nil, repository.Snapshot{Root: location.Root})
		a.offerAfterPlainRemoteOpen(folder, path, generation)
	})
	return true
}

// offerAfterPlainRemoteOpen tells the user what this folder is. Repositories
// inside it come first: initializing Git in a folder that already holds
// projects is rarely what anyone wants. Otherwise it offers to initialize Git.
func (a *app) offerAfterPlainRemoteOpen(folder *plainRemoteFolder, path string, generation uint64) {
	if folder.probe == nil {
		return
	}
	go func() {
		defer a.recoverBackground()
		probe := folder.probe(context.Background())
		a.update(func() {
			if generation != a.generation || a.plainRemote != folder {
				return
			}
			switch {
			case len(probe.repositories) > 0:
				a.notifyNestedRepositories(folder, probe.repositories)
			case !probe.gitInstalled:
				a.notifyToast(appToast{
					kind: "info", title: "This folder is not a Git repository",
					description: tr("Git is not installed on the server, so it cannot be created here."),
					action:      "How to install it",
					onAction:    func() { a.openMachineGitReady(gitReadyGit) },
					timeout:     20 * time.Second,
				})
			default:
				a.notifyToast(appToast{
					kind: "info", title: "This folder is not a Git repository",
					description: tr("It is open in the Editor. Initialize Git to enable changes, history, branches and the other repository features."),
					action:      "Initialize Git",
					onAction: func() {
						if a.plainRemote != folder || generation != a.generation {
							return
						}
						a.offerInitPath = path
						a.initializeRepository()
					},
					timeout: 20 * time.Second,
				})
			}
		})
	}()
}

// notifyNestedRepositories offers to open one of the repositories inside the
// folder, which is itself not one.
func (a *app) notifyNestedRepositories(folder *plainRemoteFolder, repositories []string) {
	a.notifyToast(appToast{
		kind: "info", title: "Git repositories found",
		description: trf("%d Git repositories are inside this folder. The folder itself is not one.", len(repositories)),
		action:      "Choose",
		onAction:    func() { a.chooseNestedRepository(folder, repositories) },
		timeout:     20 * time.Second,
	})
}

func (a *app) chooseNestedRepository(folder *plainRemoteFolder, repositories []string) {
	if a.plainRemote != folder {
		return
	}
	location := a.location
	choice := new(int)
	choices := make([]confirmChoice, len(repositories))
	for i, name := range repositories {
		choices[i] = confirmChoice{label: name}
	}
	a.askConfirm(confirmRequest{
		title:        "Open a Git repository",
		message:      "Choose the repository to open. This folder stays available in the Editor.",
		confirmLabel: "Open",
		choice:       choice,
		choices:      choices,
		run: func() {
			if *choice < 0 || *choice >= len(repositories) {
				return
			}
			target := location
			target.Root = path.Join(location.Root, repositories[*choice])
			a.path = target.String()
			a.beginOpen()
		},
	})
}
