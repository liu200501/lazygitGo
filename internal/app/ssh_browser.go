package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

type sshFolderListing struct {
	Root       string
	Entries    []os.FileInfo
	Repository bool
	// NoGit is a host without Git, and Untrusted the repository Git refuses
	// to read until the user says so.
	NoGit     bool
	Untrusted string
	// Repositories are the folders in Root that are repositories themselves.
	Repositories map[string]bool
}

type sshBrowserState struct {
	Listing         sshFolderListing
	List            listState
	CreateOpen      bool
	CreateDirectory bool
	CreateName      string
	CreateRoot      string
	// Filter narrows the listed folder by name.
	Filter string
	// MenuTarget is the entry a right-click landed on, kept highlighted while
	// its menu is open.
	MenuTarget string
}

func (a *app) readSSHFolder(ctx context.Context, profile sshworkspace.Profile, root string, initialize bool) (sshFolderListing, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return sshFolderListing{}, errors.New("SSH folder browsing requires the SSH workspace opener")
	}
	lease, err := opener.acquire(ctx, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID})
	if err != nil {
		return sshFolderListing{}, err
	}
	defer lease.Close()
	return readSSHFolder(ctx, lease.Client(), root, initialize)
}

func readSSHFolder(ctx context.Context, client *sshworkspace.Client, root string, initialize bool) (sshFolderListing, error) {
	resolved, err := client.ResolvePath(ctx, root)
	if err != nil {
		return sshFolderListing{}, err
	}
	entries, err := client.ReadDirFast(ctx, resolved)
	if err != nil {
		return sshFolderListing{}, err
	}
	// Asked beside the rest, so marking them adds no wait of its own.
	marked := make(chan map[string]bool, 1)
	go func() {
		var folders map[string]bool
		defer func() { marked <- folders }()
		defer safego.Recover()
		folders = sshRepositoryFolders(ctx, client, resolved)
	}()
	_, managed, err := client.GitRoot(ctx, resolved)
	// Neither stops the folder being listed.
	noGit, untrusted := errors.Is(err, sshworkspace.ErrNoGit), ""
	var refused *sshworkspace.UntrustedError
	if errors.As(err, &refused) {
		untrusted = refused.Path
	}
	if err != nil && (initialize || !noGit && untrusted == "") {
		return sshFolderListing{}, err
	}
	if !managed && !noGit {
		// A jj repository may have no .git beside its .jj.
		managed = slices.ContainsFunc(entries, func(entry os.FileInfo) bool { return entry.Name() == ".jj" && entry.IsDir() })
	}
	if initialize && !managed {
		result, err := client.Run(ctx, resolved, "git", "init")
		if err != nil {
			return sshFolderListing{}, fmt.Errorf("initialize remote repository: %s: %w", strings.TrimSpace(string(result.Output)), err)
		}
		_, managed, err = client.GitRoot(ctx, resolved)
		if err != nil {
			return sshFolderListing{}, err
		}
		if !managed {
			return sshFolderListing{}, errors.New("remote folder is still not a Git repository after initialization")
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return entries[i].Name() < entries[j].Name()
	})
	return sshFolderListing{Root: resolved, Entries: entries, Repository: managed, NoGit: noGit, Untrusted: untrusted, Repositories: <-marked}, nil
}

// sshRepositoryFolders is which folders in root hold a repository, found in one
// command. It only decorates the list, so a host that cannot say marks none.
func sshRepositoryFolders(ctx context.Context, client *sshworkspace.Client, root string) map[string]bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result, err := client.Run(ctx, root, "sh", "-c",
		`for d in */ .[!.]*/; do if [ -e "$d.git" ] || [ -e "$d.jj" ]; then printf '%s\0' "${d%/}"; fi; done`)
	if err != nil {
		return nil
	}
	found := map[string]bool{}
	for name := range strings.SplitSeq(string(result.Output), "\x00") {
		if name != "" {
			found[name] = true
		}
	}
	return found
}

func (a *app) loadSSHFolder(root string, open, initialize bool) {
	a.startSSHFolderJob(root, open, initialize, 0, nil)
}

func (a *app) editSSHFolderPath() {
	a.ssh.browser.Listing = sshFolderListing{}
	a.ssh.browser.List = listState{}
	a.ssh.browser.CreateOpen = false
	a.startSSHFolderJob(a.ssh.workspaceRoot, false, false, 350*time.Millisecond, nil)
}

func (a *app) startSSHFolderJob(root string, open, initialize bool, delay time.Duration, read func(context.Context, sshworkspace.Profile, string, bool) (sshFolderListing, error)) {
	profile, ok := a.selectedSSHProfile()
	if !ok {
		a.ssh.workspaceError = tr("Choose an SSH profile first.")
		return
	}
	root = cmp.Or(strings.TrimSpace(root), profile.DefaultRoot, defaultSSHFolder)
	a.cancelSSHWorkspaceResolve()
	a.ssh.workspaceRoot = root
	if a.ssh.browser.Listing.Root != root {
		a.ssh.browser.Listing = sshFolderListing{}
		a.ssh.browser.List = listState{}
		a.ssh.browser.Filter = ""
	}
	a.ssh.browser.CreateOpen = false
	a.ssh.workspaceError = ""
	if !validSSHRoot(root) {
		a.ssh.workspaceError = tr("Enter an absolute remote folder, ~, or a path beginning with ~/.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.ssh.workspaceResolveCancel = cancel
	a.ssh.workspaceResolving = true
	sequence := a.ssh.workspaceResolveSeq
	a.ssh.workspaceError = ""
	if read == nil {
		read = a.sshBrowseFolder
	}
	if read == nil {
		read = a.readSSHFolder
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		listing, err := read(ctx, profile, root, initialize)
		a.updateChanged(func() bool {
			if sequence != a.ssh.workspaceResolveSeq || !a.ssh.workspaceOpen {
				return false
			}
			a.ssh.workspaceResolveCancel = nil
			a.ssh.workspaceResolving = false
			if err != nil {
				if os.IsNotExist(err) {
					a.ssh.workspaceError = tr("Remote folder does not exist.")
				} else {
					a.ssh.connectError = repository.RedactSecrets(err.Error())
				}
				return true
			}
			if !path.IsAbs(listing.Root) {
				a.ssh.workspaceError = tr("The server returned an invalid remote folder.")
				return true
			}
			a.ssh.browser.Listing = listing
			a.ssh.workspaceRoot = listing.Root
			if open {
				// Any folder opens: a repository as one, anything else in the
				// Editor, with an offer to initialize Git.
				a.path = (workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: listing.Root}).String()
				a.closeSSHWorkspacePicker()
				a.openPlainNext = !listing.Repository
				a.beginOpenWithPolicy(openAllowPlainEditor)
			}
			return true
		})
	}()
}

func (a *app) beginSSHBrowserCreate(directory bool) {
	if a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" || a.ssh.workspaceRoot != a.ssh.browser.Listing.Root {
		return
	}
	a.ssh.browser.CreateOpen = true
	a.ssh.browser.CreateDirectory = directory
	a.ssh.browser.CreateRoot = a.ssh.browser.Listing.Root
	a.ssh.browser.CreateName = ""
	a.ssh.workspaceError = ""
}

func (a *app) submitSSHBrowserCreate() {
	if !a.ssh.browser.CreateOpen || a.ssh.workspaceResolving {
		return
	}
	name, ok := cleanCodeEntryName(a.ssh.browser.CreateName)
	if !ok {
		a.ssh.workspaceError = tr("Enter a valid name without path separators.")
		return
	}
	root, directory := a.ssh.browser.CreateRoot, a.ssh.browser.CreateDirectory
	if root != a.ssh.workspaceRoot || root != a.ssh.browser.Listing.Root {
		return
	}
	create := a.sshCreateEntry
	if create == nil {
		create = a.createSSHBrowserEntry
	}
	a.startSSHFolderJob(root, false, false, 0, func(ctx context.Context, profile sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		return create(ctx, profile, root, name, directory)
	})
}

func (a *app) createSSHBrowserEntry(ctx context.Context, profile sshworkspace.Profile, root, name string, directory bool) (sshFolderListing, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return sshFolderListing{}, errors.New("SSH folder browsing requires the SSH workspace opener")
	}
	lease, err := opener.acquire(ctx, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID})
	if err != nil {
		return sshFolderListing{}, err
	}
	defer lease.Close()
	return createSSHBrowserEntry(ctx, lease.Client(), root, name, directory)
}

func createSSHBrowserEntry(ctx context.Context, client *sshworkspace.Client, root, name string, directory bool) (sshFolderListing, error) {
	if _, ok := cleanCodeEntryName(name); !ok {
		return sshFolderListing{}, errors.New("invalid file or folder name")
	}
	if directory {
		result, err := client.Run(ctx, root, "mkdir", "--", name)
		if err != nil {
			return sshFolderListing{}, fmt.Errorf("create remote folder: %s: %w", strings.TrimSpace(string(result.Output)), err)
		}
	} else if err := client.CreateFileExclusive(ctx, path.Join(root, name)); err != nil {
		return sshFolderListing{}, err
	}
	return readSSHFolder(ctx, client, root, false)
}

func (a *app) refreshSSHBrowserOnSelection() {
	if _, ok := a.opener.(appSSHRepositoryOpener); ok && a.ssh.workspaceOpen && !a.ssh.profileFormOpen {
		a.loadSSHFolder(a.ssh.workspaceRoot, false, false)
	}
}

// askTrustSSHFolder confirms before Git is told to read another user's
// repository, which it refuses for the sake of whoever asks.
func (a *app) askTrustSSHFolder() {
	repo, root := a.ssh.browser.Listing.Untrusted, a.ssh.browser.Listing.Root
	if repo == "" || a.ssh.workspaceResolving {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Trust folder",
		message:      trf("Let Git work in %s?", repo),
		detail:       "Another user owns it, so its hooks and settings could run commands as you. This adds it to Git's safe.directory list there.",
		confirmLabel: "Trust",
		run:          func() { a.trustSSHFolderNow(root, repo) },
	})
}

func (a *app) trustSSHFolderNow(root, repo string) {
	if a.ssh.workspaceResolving || root != a.ssh.workspaceRoot || root != a.ssh.browser.Listing.Root {
		return
	}
	a.startSSHFolderJob(root, false, false, 0, func(ctx context.Context, profile sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		opener, ok := a.opener.(appSSHRepositoryOpener)
		if !ok {
			return sshFolderListing{}, errors.New("SSH folder browsing requires the SSH workspace opener")
		}
		lease, err := opener.acquire(ctx, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID})
		if err != nil {
			return sshFolderListing{}, err
		}
		defer lease.Close()
		return trustSSHFolder(ctx, lease.Client(), root, repo)
	})
}

func trustSSHFolder(ctx context.Context, client *sshworkspace.Client, root, repo string) (sshFolderListing, error) {
	result, err := client.Run(ctx, root, "git", "config", "--global", "--add", "safe.directory", repo)
	if err != nil {
		return sshFolderListing{}, fmt.Errorf("trust %s: %s: %w", repo, strings.TrimSpace(string(result.Output)), err)
	}
	return readSSHFolder(ctx, client, root, false)
}

// askDeleteSSHBrowserEntry confirms before anything is removed from the server.
func (a *app) askDeleteSSHBrowserEntry(entry sshBrowserEntry) {
	if entry.parent || a.ssh.workspaceResolving || a.ssh.browser.Listing.Root == "" {
		return
	}
	name, root := entry.name, a.ssh.browser.Listing.Root
	if !validRemoteDeleteName(name) {
		return
	}
	title, detail := "Delete remote file", "The file is deleted from the server. This cannot be undone."
	if entry.target != "" {
		title, detail = "Delete remote folder", "The folder and everything in it are deleted from the server. This cannot be undone."
	}
	if name == ".git" || name == ".jj" {
		// Not a folder like the others: it is the repository's whole history.
		title, detail = "Delete repository data", "This holds every commit and branch of the repository. Deleting it removes the history from the server, and this cannot be undone."
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      trf("Delete %s on the server?", path.Join(root, name)),
		detail:       detail,
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteSSHBrowserEntryNow(root, name) },
	})
}

func (a *app) deleteSSHBrowserEntryNow(root, name string) {
	if a.ssh.workspaceResolving || root != a.ssh.workspaceRoot || root != a.ssh.browser.Listing.Root {
		return
	}
	remove := a.sshDeleteEntry
	if remove == nil {
		remove = a.removeSSHBrowserEntry
	}
	a.startSSHFolderJob(root, false, false, 0, func(ctx context.Context, profile sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		return remove(ctx, profile, root, name)
	})
}

func (a *app) removeSSHBrowserEntry(ctx context.Context, profile sshworkspace.Profile, root, name string) (sshFolderListing, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return sshFolderListing{}, errors.New("SSH folder browsing requires the SSH workspace opener")
	}
	lease, err := opener.acquire(ctx, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID})
	if err != nil {
		return sshFolderListing{}, err
	}
	defer lease.Close()
	return removeSSHBrowserEntry(ctx, lease.Client(), root, name)
}

// removeSSHBrowserEntry deletes one entry of root. A symbolic link is removed
// itself, never the folder it points to.
func removeSSHBrowserEntry(ctx context.Context, client *sshworkspace.Client, root, name string) (sshFolderListing, error) {
	if !validRemoteDeleteName(name) {
		return sshFolderListing{}, errors.New("invalid file or folder name")
	}
	target := path.Join(root, name)
	info, err := client.Lstat(target)
	if err != nil {
		return sshFolderListing{}, err
	}
	if info.IsDir() {
		err = client.RemoveAll(target)
	} else {
		err = client.Remove(target)
	}
	if err != nil {
		return sshFolderListing{}, fmt.Errorf("delete %s: %w", name, err)
	}
	return readSSHFolder(ctx, client, root, false)
}

// validRemoteDeleteName accepts exactly one entry of the listed folder. Unlike a
// name to create, ".git" is allowed: deleting it is the user's choice, and the
// confirmation says what it is.
func validRemoteDeleteName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}
