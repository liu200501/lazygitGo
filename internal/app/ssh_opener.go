package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshpool"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// sshWorkspaceOpener is shared by the tabs of a window. Each app receives a
// lightweight binding containing its profile and secret stores, while the pool
// underneath shares only the authenticated transport.
type sshWorkspaceOpener struct {
	local repositoryOpener
	pool  *sshpool.Manager
	// Process-lifetime credentials are shared by every tab using this window's
	// profiles. They survive closing the tab that originally saved them.
	sshSecretsMu      sync.RWMutex
	sshSessionSecrets map[string]string
	// Only one unknown-host prompt can belong to a window at a time. A channel
	// makes waiting for that prompt cancelable when another handshake is asking.
	hostKeyGate chan struct{}
}

type appSSHRepositoryOpener struct {
	base *sshWorkspaceOpener
	app  *app
}

func newSSHWorkspaceOpener(local repositoryOpener) *sshWorkspaceOpener {
	return &sshWorkspaceOpener{
		local:       local,
		pool:        sshpool.NewManager(sshConnectorDialer{}),
		hostKeyGate: make(chan struct{}, 1),
	}
}

func (o *sshWorkspaceOpener) forApp(a *app) repositoryOpener {
	return appSSHRepositoryOpener{base: o, app: a}
}

// Open and Init keep the shared opener usable by the window shell. Applications
// normally receive forApp's binding; only a local path can be opened without
// that profile/credential context.
func (o *sshWorkspaceOpener) Open(ctx context.Context, reference string) (repository.Session, error) {
	location, err := workspace.Parse(reference)
	if err != nil {
		return nil, err
	}
	if location.IsRemote() {
		return nil, errors.New("open the SSH workspace through its owning application")
	}
	return o.local.Open(ctx, reference)
}

func (o *sshWorkspaceOpener) Init(ctx context.Context, reference string) error {
	location, err := workspace.Parse(reference)
	if err != nil {
		return err
	}
	if location.IsRemote() {
		return errors.New("initialize the SSH workspace through its owning application")
	}
	return o.local.Init(ctx, reference)
}

func (o *sshWorkspaceOpener) CreateWorkspaceFolder(ctx context.Context, reference string) error {
	if creator, ok := o.local.(workspaceFolderCreator); ok {
		return creator.CreateWorkspaceFolder(ctx, reference)
	}
	return errors.New("creating local workspace folders is unavailable")
}

func (o *sshWorkspaceOpener) Close() error {
	return o.pool.Close()
}

type sshInteraction struct {
	secrets        sshworkspace.SecretStore
	knownHostsPath string
	confirm        sshworkspace.HostKeyConfirmation
}

type sshInteractionKey struct{}

type sshConnectorDialer struct{}

func (sshConnectorDialer) Connect(ctx context.Context, profile sshworkspace.Profile) (*sshworkspace.Client, error) {
	interaction, ok := ctx.Value(sshInteractionKey{}).(sshInteraction)
	if !ok {
		return nil, errors.New("SSH connection is missing its credential and host-key context")
	}
	connector, err := sshworkspace.NewConnector(interaction.secrets, interaction.knownHostsPath, interaction.confirm)
	if err != nil {
		return nil, err
	}
	return connector.Connect(ctx, profile)
}

// interactionContext gives a dial its credentials and host keys. Without ask, a
// host whose key is not known is refused rather than asked about.
func (o appSSHRepositoryOpener) interactionContext(ctx context.Context, ask bool) (context.Context, error) {
	if o.app == nil {
		return nil, errors.New("SSH opener has no owning workspace")
	}
	knownHosts, err := o.app.sshKnownHostsPath()
	if err != nil {
		return nil, err
	}
	interaction := sshInteraction{secrets: o.app.sshSecrets(), knownHostsPath: knownHosts}
	if ask {
		interaction.confirm = func(info sshworkspace.HostKeyInfo) (bool, error) {
			return o.app.confirmSSHHostKeyGated(ctx, info)
		}
	}
	return context.WithValue(ctx, sshInteractionKey{}, interaction), nil
}

type sshProfileResult struct {
	profile sshworkspace.Profile
	err     error
}

func (o appSSHRepositoryOpener) profile(ctx context.Context, id string) (sshworkspace.Profile, error) {
	if o.app == nil || o.app.update == nil {
		return sshworkspace.Profile{}, errors.New("SSH opener has no owning workspace")
	}
	// A container's profile is its ID: nothing is saved for it.
	if profile, ok := sshworkspace.ContainerProfileFromID(id); ok {
		return profile, nil
	}
	// Settings are UI-owned and can be edited while an earlier open is still in
	// flight. Read the selected immutable value on that thread rather than
	// racing the form from the connection goroutine.
	result := make(chan sshProfileResult, 1)
	o.app.update(func() {
		settings := o.app.settings
		if !o.app.settingsLoaded {
			settings = loadAppSettings(o.app.pathUserData)
		}
		for _, profile := range settings.SSHProfiles {
			if profile.ID != id {
				continue
			}
			if err := profile.Validate(); err != nil {
				result <- sshProfileResult{err: fmt.Errorf("SSH profile %q is invalid: %w", id, err)}
			} else {
				result <- sshProfileResult{profile: profile}
			}
			return
		}
		result <- sshProfileResult{err: fmt.Errorf("SSH profile %q no longer exists", id)}
	})
	select {
	case resolved := <-result:
		return resolved.profile, resolved.err
	case <-ctx.Done():
		return sshworkspace.Profile{}, ctx.Err()
	}
}

func (o appSSHRepositoryOpener) acquire(ctx context.Context, location workspace.Location) (*sshpool.Lease, error) {
	return o.acquireInstead(ctx, location, nil, true)
}

// acquireInstead is acquire for a workspace whose connection, stale, stopped
// answering. Without ask it fails where a question would be needed.
func (o appSSHRepositoryOpener) acquireInstead(ctx context.Context, location workspace.Location, stale *sshworkspace.Client, ask bool) (*sshpool.Lease, error) {
	profile, err := o.profile(ctx, location.ProfileID)
	if err != nil {
		return nil, err
	}
	connectionContext, err := o.interactionContext(ctx, ask)
	if err != nil {
		return nil, err
	}
	lease, err := o.base.pool.AcquireInstead(connectionContext, profile, stale)
	if err != nil {
		if profile.Container != "" {
			return nil, fmt.Errorf("open container %s: %w", profile.Container, err)
		}
		return nil, fmt.Errorf("connect SSH workspace: %w", err)
	}
	return lease, nil
}

// Clone delegates the local Git operation through the per-tab binding. Remote
// workspace support does not change where the clone form creates a repository.
func (o appSSHRepositoryOpener) Clone(ctx context.Context, options repository.CloneOptions, report func(repository.CloneProgress)) error {
	if o.base != nil {
		if cloner, ok := o.base.local.(repositoryCloner); ok {
			return cloner.Clone(ctx, options, report)
		}
	}
	return errors.New("Cloning is unavailable in this window.")
}

func (o appSSHRepositoryOpener) Open(ctx context.Context, reference string) (repository.Session, error) {
	location, err := workspace.Parse(reference)
	if err != nil {
		return nil, err
	}
	if !location.IsRemote() {
		return o.base.local.Open(ctx, reference)
	}
	lease, err := o.acquire(ctx, location)
	if err != nil {
		return nil, err
	}
	session, err := repository.OpenSSHWorkspace(ctx, lease.Client(), location, lease)
	if err != nil {
		_ = lease.Close()
		return nil, err
	}
	return session, nil
}

func (o appSSHRepositoryOpener) Init(ctx context.Context, reference string) error {
	location, err := workspace.Parse(reference)
	if err != nil {
		return err
	}
	if !location.IsRemote() {
		return o.base.local.Init(ctx, reference)
	}
	lease, err := o.acquire(ctx, location)
	if err != nil {
		return err
	}
	defer lease.Close()
	result, err := lease.Client().Run(ctx, "", "git", "init", "--", location.Root)
	if err != nil {
		if message := strings.TrimSpace(string(result.Output)); message != "" {
			return fmt.Errorf("initialize remote repository: %s", message)
		}
		return fmt.Errorf("initialize remote repository: %w", err)
	}
	return nil
}

func (o appSSHRepositoryOpener) CreateWorkspaceFolder(ctx context.Context, reference string) error {
	location, err := workspace.Parse(reference)
	if err != nil {
		return err
	}
	if location.IsRemote() {
		return errors.New("create remote folders in the SSH workspace browser")
	}
	if creator, ok := o.base.local.(workspaceFolderCreator); ok {
		return creator.CreateWorkspaceFolder(ctx, reference)
	}
	return errors.New("creating local workspace folders is unavailable")
}

func (a *app) resolveSSHRoot(ctx context.Context, profile sshworkspace.Profile, root string) (string, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return "", errors.New("home-relative SSH roots require the SSH workspace opener")
	}
	lease, err := opener.acquire(ctx, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID})
	if err != nil {
		return "", err
	}
	defer lease.Close()
	return lease.Client().ResolvePath(ctx, root)
}

func (a *app) sshKnownHostsPath() (string, error) {
	if a == nil || a.pathUserData == "" {
		return "", errors.New("SSH known_hosts directory is unavailable")
	}
	return filepath.Join(a.pathUserData, "ssh_known_hosts"), nil
}

// sshHostKeyPrompt lives on the UI side while a handshake waits on a buffered
// response. The handshake context cancels both the modal wait and late responses.
type sshHostKeyPrompt struct {
	info     sshworkspace.HostKeyInfo
	response chan bool
	once     sync.Once
}

func (a *app) confirmSSHHostKeyGated(ctx context.Context, info sshworkspace.HostKeyInfo) (bool, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok || opener.base == nil || opener.base.hostKeyGate == nil {
		return a.confirmSSHHostKey(ctx, info)
	}
	gate := opener.base.hostKeyGate
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	return a.confirmSSHHostKey(ctx, info)
}

func (a *app) confirmSSHHostKey(ctx context.Context, info sshworkspace.HostKeyInfo) (bool, error) {
	prompt := &sshHostKeyPrompt{info: info, response: make(chan bool, 1)}
	presented := make(chan struct{})
	a.update(func() {
		a.ssh.hostKeyPrompt = prompt
		close(presented)
	})
	select {
	case <-presented:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	select {
	case accepted := <-prompt.response:
		return accepted, nil
	case <-ctx.Done():
		a.update(func() {
			if a.ssh.hostKeyPrompt == prompt {
				a.ssh.hostKeyPrompt = nil
			}
		})
		return false, ctx.Err()
	}
}

func (a *app) respondSSHHostKey(accepted bool) {
	prompt := a.ssh.hostKeyPrompt
	if prompt == nil {
		return
	}
	a.ssh.hostKeyPrompt = nil
	prompt.once.Do(func() { prompt.response <- accepted })
}

// sshDraftSecretStore supplies a credential typed into a not-yet-saved Test
// Connection form, falling through to the stable profile store for other values.
type sshDraftSecretStore struct {
	base    sshworkspace.SecretStore
	profile sshworkspace.Profile
	secrets sshProfileSecrets
}

func (s sshDraftSecretStore) Get(ref sshworkspace.SecretRef) (string, bool, error) {
	if ref == sshworkspace.PasswordSecretRef(s.profile.ID) && s.secrets.Password != "" {
		return s.secrets.Password, true, nil
	}
	if ref == sshworkspace.PassphraseSecretRef(s.profile.ID) && s.secrets.Passphrase != "" {
		return s.secrets.Passphrase, true, nil
	}
	return s.base.Get(ref)
}

func (s sshDraftSecretStore) Set(ref sshworkspace.SecretRef, value string) error {
	return s.base.Set(ref, value)
}

func (s sshDraftSecretStore) Delete(ref sshworkspace.SecretRef) error {
	return s.base.Delete(ref)
}

func (a *app) testSSHConnection(ctx context.Context, profile sshworkspace.Profile, secrets sshProfileSecrets) (err error) {
	knownHosts, err := a.sshKnownHostsPath()
	if err != nil {
		return err
	}
	connector, err := sshworkspace.NewConnector(sshDraftSecretStore{base: a.sshSecrets(), profile: profile, secrets: secrets}, knownHosts, func(info sshworkspace.HostKeyInfo) (bool, error) {
		return a.confirmSSHHostKeyGated(ctx, info)
	})
	if err != nil {
		return err
	}
	client, err := connector.Connect(ctx, profile)
	if err != nil {
		return redactSSHProfileError(err, secrets)
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	if _, err := client.HomeDirectory(ctx); err != nil {
		return redactSSHProfileError(err, secrets)
	}
	return nil
}
