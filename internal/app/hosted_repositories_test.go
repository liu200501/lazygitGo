package app

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fakeHost answers for a hosting account.
type fakeHost struct {
	mu        sync.Mutex
	provider  string
	pages     [][]forge.HostedRepository
	more      bool
	err       error
	createErr error
	created   []forge.NewRepository
	inbox     map[forge.InboxKind][]forge.InboxItem
}

func (h *fakeHost) List(_ context.Context, found func([]forge.HostedRepository)) (bool, error) {
	for _, page := range h.pages {
		found(page)
	}
	return h.more, h.err
}

func (h *fakeHost) Owners(context.Context) ([]forge.RepositoryOwner, error) {
	return []forge.RepositoryOwner{{Name: "octo", Self: true}, {Name: "team"}}, h.err
}

func (h *fakeHost) Create(_ context.Context, request forge.NewRepository) (forge.HostedRepository, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.created = append(h.created, request)
	name := request.Owner.Name + "/" + request.Name
	return forge.HostedRepository{FullName: name, HTTPS: "https://github.com/" + name + ".git", SSH: "git@github.com:" + name + ".git"}, h.createErr
}

func (h *fakeHost) Inbox(_ context.Context, kind forge.InboxKind) ([]forge.InboxItem, error) {
	return h.inbox[kind], h.err
}

func (h *fakeHost) use(t *testing.T) {
	t.Helper()
	before := newHostingRepositories
	newHostingRepositories = func(provider string, _ []string) hostingRepositories {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.provider = provider
		return h
	}
	t.Cleanup(func() { newHostingRepositories = before })
}

func hostedFixtures() []forge.HostedRepository {
	at := func(name, about string, private bool, days int) forge.HostedRepository {
		return forge.HostedRepository{FullName: name, Description: about, Private: private, UpdatedAt: time.Now().AddDate(0, 0, -days),
			HTTPS: "https://github.com/" + name + ".git", SSH: "git@github.com:" + name + ".git"}
	}
	items := []forge.HostedRepository{
		at("octo/rocket", "Launch scripts and flight plans", true, 0),
		at("octo/notes", "", false, 2),
		at("team/website", "The public site, its blog and the documentation behind it", false, 9),
		at("team/legacy-api", "Kept for reference", true, 400),
	}
	items[1].Fork, items[3].Archived = true, true
	return items
}

func hostedShot(t *testing.T, name string, tt *ui.Tester) {
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, name, tt)
	}
}

func TestClonePickerFillsTheCloneForm(t *testing.T) {
	host := &fakeHost{pages: [][]forge.HostedRepository{hostedFixtures()[:2], hostedFixtures()[2:]}}
	host.use(t)
	h := cloneTestApp(t, fakeOpener{})
	h.app.sshSecretBackend = &fakeSSHKeychain{}
	h.app.openCloneForm()
	h.app.cloneParent = "/work"
	h.refresh()
	if err := h.tester.Click("Choose from your account…"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the repositories", func() bool { return !h.app.clonePicker.loading })
	for _, want := range []string{"octo/rocket", "team/website", "Private", "Fork", "Archived"} {
		if !h.tester.HasText(want) {
			t.Errorf("the list lacks %q: %q", want, h.texts())
		}
	}
	hostedShot(t, "clone-picker", h.tester)
	// While they are read the frame is as large, and says so in its middle.
	read := h.app.clonePicker.items
	h.app.clonePicker.items, h.app.clonePicker.loading = nil, true
	h.refresh()
	hostedShot(t, "clone-picker-reading", h.tester)
	dialog, _ := h.tester.Find("Choose a repository")
	note, ok := h.tester.Find("Reading repositories…")
	if middle := note.Y + note.H/2 - dialog.Y; !ok || middle < dialog.H*0.35 || middle > dialog.H*0.75 {
		t.Errorf("the note is at %+v of %+v", note, dialog)
	}
	h.app.clonePicker.items, h.app.clonePicker.loading = read, false
	h.refresh()
	// Escape goes back to the form and no further.
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.clonePicker.open || !h.app.cloneOpen {
		t.Fatalf("Escape left picker=%v form=%v", h.app.clonePicker.open, h.app.cloneOpen)
	}
	h.app.settings.CloneOverSSH = true
	h.app.openClonePicker()
	h.waitFor(t, "the repositories", func() bool { return !h.app.clonePicker.loading })
	h.app.clonePicker.query = "BLOG site"
	h.refresh()
	if h.tester.HasText("octo/rocket") {
		t.Error("the search left a repository without its words")
	}
	if err := h.tester.Click("Choose team/website"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if h.app.clonePicker.open || !h.app.cloneOpen {
		t.Fatal("choosing did not go back to the clone form")
	}
	if h.app.cloneURL != "git@github.com:team/website.git" || !strings.HasSuffix(h.app.cloneDestination, "website") {
		t.Errorf("clone %q into %q", h.app.cloneURL, h.app.cloneDestination)
	}
	hostedShot(t, "clone-form-with-picker", h.tester)
}

func TestClonePickerSaysWhyItIsEmpty(t *testing.T) {
	host := &fakeHost{err: errors.New("gh: not signed in")}
	host.use(t)
	h := cloneTestApp(t, fakeOpener{})
	h.app.sshSecretBackend = &fakeSSHKeychain{}
	h.app.openCloneForm()
	h.app.openClonePicker()
	h.waitFor(t, "the failure", func() bool { return h.app.clonePicker.err != "" })
	if !h.tester.HasText("gh: not signed in") || h.tester.HasText("This account has no repositories") {
		t.Fatalf("texts = %q", h.texts())
	}
	hostedShot(t, "clone-picker-error", h.tester)
	host.err = nil
	if err := h.tester.Click("Try again"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the empty list", func() bool { return h.tester.HasText("This account has no repositories") })
}

// An account the settings hold stands for its host's own sign-in.
func TestHostingSources(t *testing.T) {
	a := newApp(fakeOpener{})
	keys := func() (keys []string) {
		for _, source := range a.hostingSources() {
			keys = append(keys, source.key)
		}
		return keys
	}
	if got := keys(); !slices.Equal(got, []string{"cli/github", "cli/gitlab"}) {
		t.Errorf("sources = %q", got)
	}
	a.settings.HostingAccounts = []hostingAccount{
		{ID: "a", Provider: hostingProviderGitHub, URL: "https://github.com"},
		{ID: "b", Provider: hostingProviderGerrit, URL: "https://review.example.com"},
		{ID: "c", Provider: hostingProviderGitea, URL: "http://localhost:3000"},
	}
	if got := keys(); !slices.Equal(got, []string{"a", "c", "cli/gitlab"}) {
		t.Errorf("sources = %q", got)
	}
}

// publishSession records what publishing asks of Git.
type publishSession struct {
	fakeSession
	addErr error
	mu     sync.Mutex
	did    []string
}

func (s *publishSession) record(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.did = append(s.did, what)
}

func (s *publishSession) done() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.did)
}

func (s *publishSession) AddRemote(_ context.Context, name, url string) error {
	s.record("add " + name + " " + url)
	return s.addErr
}

func (s *publishSession) Push(context.Context) error {
	s.record("push")
	return nil
}

func publishTestApp(t *testing.T, addErr error) (*harness, *publishSession) {
	t.Helper()
	h := menuTestApp(t)
	h.app.sshSecretBackend = &fakeSSHKeychain{}
	session := &publishSession{addErr: addErr, fakeSession: fakeSession{snapshot: repository.Snapshot{
		Root: "/work/My project", Branch: "main", HeadHash: "abc", Branches: []repository.Branch{{Name: "main", Head: true}}}}}
	h.app.session, h.app.snapshot = session, session.snapshot
	h.app.setWorkspaceTab(sectionBranches)
	h.refresh()
	return h, session
}

func TestPublishCreatesAddsAndPushes(t *testing.T) {
	host := &fakeHost{}
	host.use(t)
	h, session := publishTestApp(t, nil)
	h.app.openAddRemote()
	h.refresh()
	if err := h.tester.Click("Create online…"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the owners", func() bool { return !h.app.publish.loading })
	if h.app.publish.name != "My-project" || h.app.publish.visibility != forge.VisibilityPrivate {
		t.Errorf("suggests %q, %q", h.app.publish.name, h.app.publish.visibility)
	}
	hostedShot(t, "publish", h.tester)
	h.app.publish.owner = "team"
	h.refresh()
	if err := h.tester.Click("Create and push"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the push", func() bool { return slices.Contains(session.done(), "push") && !h.app.actionBusy })
	if got, want := session.done(), []string{"add origin https://github.com/team/My-project.git", "push"}; !slices.Equal(got, want) {
		t.Errorf("did %q, want %q", got, want)
	}
	if len(host.created) != 1 || host.created[0].Owner.Name != "team" || host.created[0].Visibility != forge.VisibilityPrivate {
		t.Errorf("created %+v", host.created)
	}
	if h.app.publish.open || h.app.showRemoteForm {
		t.Error("a dialog is still open")
	}
}

// The repository exists by then, so its address must not be lost.
func TestPublishKeepsTheAddressWhenTheRemoteFails(t *testing.T) {
	(&fakeHost{}).use(t)
	h, session := publishTestApp(t, errors.New("could not read Username"))
	h.app.openPublishRepository()
	h.waitFor(t, "the owners", func() bool { return !h.app.publish.loading })
	h.app.beginPublishRepository()
	h.waitFor(t, "the form", func() bool { return h.app.showRemoteForm && !h.app.actionBusy })
	if h.app.remoteName != "origin" || h.app.remoteURL != "https://github.com/octo/My-project.git" {
		t.Errorf("the form has %q, %q", h.app.remoteName, h.app.remoteURL)
	}
	if slices.Contains(session.done(), "push") {
		t.Error("pushed without a remote")
	}
}

// With another remote there, the branch may belong to that one.
func TestPublishBesideAnotherRemoteDoesNotPush(t *testing.T) {
	(&fakeHost{}).use(t)
	h, session := publishTestApp(t, nil)
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin"}}
	h.app.openPublishRepository()
	h.waitFor(t, "the owners", func() bool { return !h.app.publish.loading })
	h.refresh()
	if !h.tester.HasText("Create") || h.tester.HasText("Create and push") {
		t.Errorf("the button promises a push: %q", h.texts())
	}
	h.app.beginPublishRepository()
	h.waitFor(t, "the remote", func() bool { return len(session.done()) > 0 && !h.app.actionBusy })
	if got := session.done(); !slices.Equal(got, []string{"add origin-2 https://github.com/octo/My-project.git"}) {
		t.Errorf("did %q", got)
	}
}

func TestPublishFailureStaysInTheDialog(t *testing.T) {
	(&fakeHost{createErr: errors.New("name already exists")}).use(t)
	h, session := publishTestApp(t, nil)
	h.app.openPublishRepository()
	h.waitFor(t, "the owners", func() bool { return !h.app.publish.loading })
	h.app.beginPublishRepository()
	h.waitFor(t, "the failure", func() bool { return h.app.publish.err != "" })
	if !h.app.publish.open || !h.tester.HasText("name already exists") || len(session.done()) > 0 {
		t.Errorf("open=%v did=%q texts=%q", h.app.publish.open, session.done(), h.texts())
	}
	hostedShot(t, "publish-error", h.tester)
}

func TestSuggestedRepositoryName(t *testing.T) {
	for folder, want := range map[string]string{"My project": "My-project", "lazygitGo": "lazygitGo", "项目": "", ".dotfiles": "dotfiles", "a_b.c": "a_b.c"} {
		if got := suggestedRepositoryName(folder); got != want {
			t.Errorf("%q gives %q, want %q", folder, got, want)
		}
	}
}

func TestAutoMergeAsksAndDoesNotShowAsMerged(t *testing.T) {
	h, session := actionTestApp(t)
	h.app.changeRequests.standing = &forge.Standing{
		Offers: []forge.Offer{{Kind: forge.ActionMerge, Blocked: "Waiting for checks"}, {Kind: forge.ActionAutoMerge}}, Methods: []forge.MergeMethod{forge.MergeSquash},
		CanDeleteBranch: true, Head: "abc"}
	h.refresh()
	if err := h.tester.Click("Auto-merge…"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if h.app.confirm == nil {
		t.Fatal("auto-merge did not ask first")
	}
	if h.app.confirm.confirmLabel != "Auto-merge" {
		t.Errorf("the button says %q", h.app.confirm.confirmLabel)
	}
	hostedShot(t, "auto-merge-confirm", h.tester)
	before := len(session.recorded())
	h.app.acceptConfirm()
	h.waitFor(t, "the answer", func() bool { return !h.app.changeRequests.mutationBusy && len(session.recorded()) > before })
	if session.called("api", "--method", "PUT", "repos/{owner}/{repo}/pulls/42/merge") {
		t.Error("auto-merge merged at once")
	}
	if got := h.app.changeRequests.items[0].State; got != forge.StateOpen {
		t.Errorf("row state = %s", got)
	}
}

func TestAutoMergingRequestSaysSoAndCanBeCancelled(t *testing.T) {
	h, _ := actionTestApp(t)
	h.app.changeRequests.standing = &forge.Standing{AutoMerging: true, Head: "abc",
		Offers: []forge.Offer{{Kind: forge.ActionMerge, Blocked: "Waiting for checks"}, {Kind: forge.ActionCancelAutoMerge}}}
	h.refresh()
	for _, want := range []string{"The server merges this by itself once the required checks pass.", "Cancel auto-merge"} {
		if !h.tester.HasText(want) {
			t.Errorf("lacks %q: %q", want, h.texts())
		}
	}
	if h.tester.HasText("Auto-merge…") {
		t.Error("offers what is set already")
	}
	hostedShot(t, "auto-merging", h.tester)
}

type signedSession struct {
	fakeSession
	signature repository.CommitSignature
}

func (s signedSession) CommitSignature(context.Context, repository.Commit) (repository.CommitSignature, error) {
	return s.signature, nil
}

func TestCommitDetailsShowTheSignature(t *testing.T) {
	for label, signature := range map[string]repository.CommitSignature{
		"Verified":      {Status: repository.SignatureGood, Kind: "SSH", Signer: "octo@example.com", Fingerprint: "SHA256:abc"},
		"Bad signature": {Status: repository.SignatureBad, Kind: "GPG", Key: "ABCDEF"},
		"":              {},
	} {
		h := menuTestApp(t)
		commit := repository.Commit{Hash: "1234567890abcdef1234567890abcdef12345678", ShortHash: "1234567", Subject: "Sign it", AuthorName: "Octo", AuthorEmail: "octo@example.com", UnixTimestamp: time.Now().Unix()}
		h.app.session = signedSession{fakeSession: fakeSession{snapshot: repository.Snapshot{Commits: []repository.Commit{commit}}}, signature: signature}
		h.app.snapshot.Commits = []repository.Commit{commit}
		h.app.setWorkspaceTab(sectionHistory)
		h.app.selectedCommit = 0
		h.refresh()
		h.waitFor(t, "the signature", func() bool { return len(h.app.commitSignatures.known) > 0 })
		for _, badge := range []string{"Verified", "Bad signature", "Signed"} {
			if got := h.hasExact(badge); got != (badge == label) {
				t.Errorf("signature %q: shows %q = %v", label, badge, got)
			}
		}
		if label != "" {
			hostedShot(t, "signature-"+strings.ReplaceAll(strings.ToLower(label), " ", "-"), h.tester)
		}
	}
}
