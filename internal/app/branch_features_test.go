package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The fake sessions the new branch actions are driven through.
func (s branchMenuSession) BackupBranch(_ context.Context, source, name string) error {
	s.calls.record("backup:" + source + ":" + name)
	return nil
}

func (s branchMenuSession) AddBranch(_ context.Context, name, base string) error {
	s.calls.record("add-branch:" + name + ":" + base)
	return nil
}

func (s branchMenuSession) SaveChangesCopy(_ context.Context, message string) (bool, error) {
	s.calls.record("save-changes-copy:" + message)
	return true, nil
}

func (s branchMenuSession) FetchRemoteBranchToLocal(_ context.Context, remote, branch string) error {
	s.calls.record("fetch-to-local:" + remote + "/" + branch)
	return nil
}

func (s branchMenuSession) FetchAndCheckoutRemoteBranch(_ context.Context, remote, branch string) error {
	s.calls.record("fetch-and-checkout:" + remote + "/" + branch)
	return nil
}

func (s branchMenuSession) BranchUnmerged(_ context.Context, name string) (bool, error) {
	return strings.HasPrefix(name, "unmerged"), nil
}

// branchWrites are the calls that change the repository, leaving out the
// background reads the app makes while it is open.
func branchWrites(calls *callRecorder) []string {
	var writes []string
	for _, call := range calls.all() {
		for _, prefix := range []string{"backup:", "delete-branch:", "fetch-", "branch:", "checkout"} {
			if strings.HasPrefix(call, prefix) {
				writes = append(writes, call)
			}
		}
	}
	return writes
}

func TestBackupNameProblem(t *testing.T) {
	branches := []repository.Branch{{Name: "main"}, {Name: "backup/main"}, {Name: "team/topic"}}
	for name, wantProblem := range map[string]bool{
		"":                   false, // nothing typed yet is not an error, just not submittable
		"backup/feature":     false,
		"backup/main":        true, // exists
		"main":               true, // exists
		"backup":             true, // folder of backup/main
		"team/topic/sub":     true, // beside a branch that would have to be a folder
		"has space":          true,
		"-leading":           true,
		"trailing/":          true,
		"double//slash":      true,
		"dots..inside":       true,
		"ends.lock":          true,
		"name~tilde":         true,
		"unrelated/branch-1": false,
	} {
		if got := backupNameProblem(name, branches) != ""; got != wantProblem {
			t.Errorf("backupNameProblem(%q) problem = %v, want %v", name, got, wantProblem)
		}
	}
	if got := backupBranchDefault("feature/x"); got != "backup/feature/x" {
		t.Fatalf("default backup name = %q", got)
	}
	// A backup of a backup keeps adding the prefix, and the dialog opens on
	// that name while it is free.
	existing := []repository.Branch{{Name: "eco"}, {Name: "backup/eco"}}
	if got := backupBranchFreeName("backup/eco", existing); got != "backup/backup/eco" {
		t.Fatalf("backup of a backup = %q, want backup/backup/eco", got)
	}
	if got := backupBranchFreeName("backup/backup/eco", append(existing, repository.Branch{Name: "backup/backup/eco"})); got != "backup/backup/backup/eco" {
		t.Fatalf("third backup = %q", got)
	}
}

func TestBackupMenuOpensTheDialogAndCreatesTheBranchWithoutCheckout(t *testing.T) {
	h, calls := openCurrentBranchMenu(t)
	h.chooseMenuItem(t, "Backup")
	if !h.app.showBackupForm || h.app.backupPlain || h.app.backupSource != "main" || h.app.backupName != "backup/main" {
		t.Fatalf("dialog state = %v plain=%v source=%q name=%q", h.app.showBackupForm, h.app.backupPlain, h.app.backupSource, h.app.backupName)
	}
	// Naming an existing branch is caught before anything runs.
	h.app.backupName = "feature"
	h.refresh()
	if backupNameProblem(h.app.backupName, h.app.snapshot.Branches) == "" {
		t.Fatal("an existing branch name was not flagged")
	}
	h.app.beginBackupBranch()
	if writes := branchWrites(calls); h.app.actionBusy || len(writes) != 0 {
		t.Fatalf("a conflicting name started an action: %v", writes)
	}
	h.app.backupName = "backup/main"
	h.refresh()
	h.clickButton(t, "Create backup")
	h.waitForCall(t, calls, "backup:main:backup/main")
	for _, call := range calls.all() {
		if strings.HasPrefix(call, "checkout") {
			t.Fatalf("a backup checked something out: %v", calls.all())
		}
	}
}

func TestCreateNewBranchFromHereMakesTheBranchWithoutSwitching(t *testing.T) {
	h, calls := openCurrentBranchMenu(t)
	h.chooseMenuItem(t, "Create new branch from here")
	if !h.app.showBackupForm || !h.app.backupPlain || h.app.backupName != "" {
		t.Fatalf("dialog state = %v plain=%v name=%q", h.app.showBackupForm, h.app.backupPlain, h.app.backupName)
	}
	h.tester.Type("topic/new")
	h.refresh()
	h.clickButton(t, "Create branch")
	h.waitForCall(t, calls, "add-branch:topic/new:main")
	if calls.has("branch:topic/new:main") {
		t.Fatal("the plain create path (which checks out) was used")
	}
}

func TestRemoteBranchMenuOffersFetchToLocalFetchAndCheckoutAndCopy(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.session = branchMenuSession{fakeSession: h.app.session.(fakeSession)}
	h.rightClick(t, "origin/feature/menus")
	h.requireMenuLabels(t, "Fetch and check out", "Fetch to local", "Copy branch name")
	h.chooseMenuItem(t, "Copy branch name")
	if got := h.tester.Clipboard(); got != "origin/feature/menus" {
		t.Fatalf("clipboard = %q", got)
	}

	h.rightClick(t, "origin/feature/menus")
	h.chooseMenuItem(t, "Fetch to local")
	h.waitForCall(t, calls, "fetch-to-local:origin/feature/menus")

	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })
	h.rightClick(t, "origin/feature/menus")
	h.chooseMenuItem(t, "Fetch and check out")
	h.waitFor(t, "the confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	if calls.has("fetch-and-checkout:origin/feature/menus") {
		t.Fatal("fetch and checkout ran before it was confirmed")
	}
	h.clickButton(t, "Fetch and check out")
	h.waitForCall(t, calls, "fetch-and-checkout:origin/feature/menus")
}

func TestDeletingAnUnmergedBranchAsksAgainInsteadOfFailing(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.session = branchMenuSession{fakeSession: h.app.session.(fakeSession)}
	// Near the top of the list, where the whole menu has room below the row.
	h.app.snapshot.Branches = slices.Insert(h.app.snapshot.Branches, 1, repository.Branch{Name: "unmerged-work", DisplayName: "unmerged-work"})
	h.app.branchRowsVersion++
	h.refresh()

	h.rightClick(t, "unmerged-work")
	h.chooseMenuItem(t, "Delete branch")
	h.waitFor(t, "the first confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.clickButton(t, "Delete")
	h.waitFor(t, "the second confirmation", func() bool {
		return h.app.confirm != nil && h.app.confirm.title == "Force Delete Branch"
	})
	if writes := branchWrites(calls); len(writes) != 0 || h.app.actionError != "" {
		t.Fatalf("the plain delete ran or failed first: calls=%v error=%q", writes, h.app.actionError)
	}
	h.clickButton(t, "Force delete")
	h.waitForCall(t, calls, "delete-branch:unmerged-work:true")

	// A merged branch is deleted straight away after the first confirmation.
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Delete branch")
	h.waitFor(t, "the confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.clickButton(t, "Delete")
	h.waitForCall(t, calls, "delete-branch:feature:false")
}
