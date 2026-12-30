package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// menuSweep is a real repository with a real remote, open in the app.
type menuSweep struct {
	*harness
	root string
}

func (m menuSweep) git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", m.root}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// state is everything an action may change in the repository or its remote.
func (m menuSweep) state(t *testing.T) string {
	t.Helper()
	parts := []string{
		m.git(t, "for-each-ref", "--format=%(refname) %(objectname)"),
		m.git(t, "rev-parse", "HEAD", "--abbrev-ref", "HEAD"),
		m.git(t, "status", "--porcelain=v2", "--branch"),
		m.git(t, "worktree", "list"),
		m.git(t, "config", "--local", "--list"),
		m.git(t, "ls-remote", "origin"),
	}
	return strings.Join(parts, "\n--\n")
}

// newMenuSweep opens main (one commit ahead of its upstream), with feature and
// published beside it, a branch only the remote has and a tag.
func newMenuSweep(t *testing.T, variant string) menuSweep {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := menuSweep{root: filepath.Join(dir, "work")}
	if out, err := exec.Command("git", "init", "-q", "--bare", "--initial-branch=main", filepath.Join(dir, "remote.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.Mkdir(m.root, 0o755); err != nil {
		t.Fatal(err)
	}
	commit := func(name string) {
		if err := os.WriteFile(filepath.Join(m.root, name+".txt"), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		m.git(t, "add", ".")
		m.git(t, "commit", "-qm", "add "+name)
	}
	m.git(t, "init", "-q", "--initial-branch=main")
	m.git(t, "config", "user.name", "Test")
	m.git(t, "config", "user.email", "test@example.com")
	m.git(t, "remote", "add", "origin", filepath.Join(dir, "remote.git"))
	commit("one")
	commit("two")
	m.git(t, "branch", "remoteonly")
	m.git(t, "push", "-q", "origin", "remoteonly")
	m.git(t, "branch", "-D", "remoteonly")
	m.git(t, "checkout", "-qb", "feature")
	commit("feat")
	m.git(t, "push", "-qu", "origin", "feature")
	commit("feat2")
	m.git(t, "checkout", "-q", "main")
	commit("three")
	m.git(t, "push", "-qu", "origin", "main")
	commit("four")
	commit("five")
	m.git(t, "tag", "v1", "HEAD~1")
	m.git(t, "branch", "spot", "HEAD~1")
	m.git(t, "fetch", "-q", "origin")
	switch variant {
	case "staged":
		if err := os.WriteFile(filepath.Join(m.root, "four.txt"), []byte("four, better\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		m.git(t, "add", ".")
	case "diverged":
		m.git(t, "reset", "-q", "--hard", "HEAD~2")
		m.git(t, "commit", "-q", "--amend", "-m", "add three, again")
	case "bisect":
		m.git(t, "bisect", "start", "HEAD", "HEAD~4")
	}

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = m.root
	a.workspaceTab = sectionHistory
	updated := newUpdates()
	a.update = updated.update
	m.harness = &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1500, 1100)}
	t.Cleanup(m.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, m.tester)
	m.settle(t)
	m.quiet(t)
	return m
}

// quiet waits until nothing the app started is still running.
func (m menuSweep) quiet(t *testing.T) {
	t.Helper()
	calm := 0
	for end := time.Now().Add(20 * time.Second); calm < 6; {
		if time.Now().After(end) {
			t.Fatalf("still busy: %v", m.app.actionBusy)
		}
		time.Sleep(15 * time.Millisecond)
		m.updates.flushPending()
		m.refresh()
		if m.app.actionBusy || (m.app.pushReview.open && (m.app.pushReview.loading || m.app.pushReview.fetching)) || m.app.repositoryDetailsLoading || m.app.state != stateReady || (m.app.confirm != nil && m.app.confirm.disabled && !m.app.confirm.settled) {
			calm = 0
		} else {
			calm++
		}
	}
}

type sweepItem struct {
	name     string
	disabled bool
	at       ui.Point
}

func (m menuSweep) items() []sweepItem {
	var out []sweepItem
	for _, info := range m.tester.AccessAll() {
		switch info.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			if info.Bounds.W > 0 {
				out = append(out, sweepItem{info.Name, info.Disabled, ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2}})
			}
		}
	}
	return out
}

// leaves lists every item of the open menu by its path, opening each submenu
// under the pointer as a person does.
func (m menuSweep) leaves(path []string, seen []sweepItem, visit func(path []string, disabled bool)) {
	known := map[string]bool{}
	for _, item := range seen {
		known[fmt.Sprint(item.at)] = true
	}
	var mine []sweepItem
	for _, item := range m.items() {
		if !known[fmt.Sprint(item.at)] {
			mine = append(mine, item)
		}
	}
	for _, item := range mine {
		here := append(slices.Clone(path), item.name)
		if item.disabled {
			visit(here, true)
			continue
		}
		m.tester.MoveTo(item.at)
		for range 4 {
			m.tester.Advance(200 * time.Millisecond)
		}
		open := m.items()
		extra := slices.ContainsFunc(open, func(other sweepItem) bool {
			return !known[fmt.Sprint(other.at)] && !slices.ContainsFunc(mine, func(i sweepItem) bool { return i.at == other.at })
		})
		if extra {
			m.leaves(here, append(slices.Clone(seen), mine...), visit)
			continue
		}
		visit(here, false)
	}
}

func (m menuSweep) openRow(t *testing.T, row sweepRow) {
	t.Helper()
	m.openSection(t, row.section)
	m.quiet(t)
	if row.batch != nil {
		row.batch(m.app)
		m.quiet(t)
	}
	if row.label == "main" { // its name is also in the header
		m.rightClickRow(t, "main")
	} else {
		m.rightClick(t, row.label)
	}
	for range 3 {
		m.tester.Advance(100 * time.Millisecond)
	}
}

type sweepRow struct {
	name    string
	section int
	label   string
	variant string
	// only, when set, keeps to the items of these groups or names.
	only []string
	// batch rows are ticked before the menu opens.
	batch func(a *app)
}

var sweepRows = []sweepRow{
	{name: "commit-head", section: sectionHistory, label: "add five"},
	{name: "commit-middle", section: sectionHistory, label: "add four"},
	{name: "commit-root", section: sectionHistory, label: "add one"},
	{name: "commit-staged", section: sectionHistory, label: "add four", variant: "staged",
		only: []string{"Amend with staged changes", "Create fixup commit from staged changes"}},
	{name: "commit-bisect", section: sectionHistory, label: "add three", variant: "bisect", only: []string{"Bisect"}},
	{name: "branch-current", section: sectionBranches, label: "main"},
	{name: "branch-diverged", section: sectionBranches, label: "main", variant: "diverged", only: []string{"Force push with lease"}},
	{name: "branch-other", section: sectionBranches, label: "feature"},
	{name: "branch-spot", section: sectionBranches, label: "spot"},
	{name: "remote-tracked", section: sectionBranches, label: "origin/feature"},
	{name: "remote-only", section: sectionBranches, label: "origin/remoteonly"},
	{name: "batch-commits", section: sectionHistory, label: "add four", only: []string{
		"Export as mailbox patches", "Revert on current branch", "Compare the two commits", "Copy commit hashes",
		"Copy as a list", "Create tags", "Add co-author", "Change author", "Reset author", "Change dates",
		"Squash", "Fixup", "Move toward HEAD", "Move toward older history", "Drop"}, batch: func(a *app) {
		for _, commit := range a.visibleCommits()[:2] {
			a.toggleCommitForBatch(commit)
		}
	}},
	{name: "batch-branches", section: sectionBranches, label: "feature", batch: func(a *app) {
		for _, name := range []string{"feature", "spot"} {
			a.toggleBranchForBatch(name)
		}
	}},
	{name: "batch-remotes", section: sectionBranches, label: "origin/feature", batch: func(a *app) {
		for _, name := range []string{"origin/feature", "origin/remoteonly"} {
			a.toggleRemoteBranchForBatch(name)
		}
	}},
}

// TestEveryMenuItemWorksOnARealRepository chooses every enabled item of the
// commit and branch menus, answers what it asks with the default, and wants an
// effect and no error. Each item gets a repository of its own.
//
// It takes minutes, so it runs only when MENU_SWEEP is set. The shards of
// sweepRows can run at the same time.
func TestEveryMenuItemWorksOnARealRepository(t *testing.T) {
	if os.Getenv("MENU_SWEEP") == "" {
		t.Skip("set MENU_SWEEP=1 to choose every menu item on a real repository")
	}
	for _, row := range sweepRows {
		t.Run(row.name, func(t *testing.T) {
			var paths [][]string
			m := newMenuSweep(t, row.variant)
			m.openRow(t, row)
			m.leaves(nil, nil, func(path []string, disabled bool) {
				if row.only != nil && !slices.ContainsFunc(path, func(p string) bool { return slices.Contains(row.only, p) }) {
					return
				}
				if disabled {
					t.Logf("SWEEP|%s|%s|disabled", row.name, strings.Join(path, " > "))
					return
				}
				paths = append(paths, path)
			})
			if len(paths) == 0 {
				t.Fatalf("no items; %q", m.texts())
			}
			for _, path := range paths {
				t.Run(strings.Join(path, ">"), func(t *testing.T) { sweepOne(t, row, path) })
			}
		})
	}
}

func sweepOne(t *testing.T, row sweepRow, path []string) {
	m := newMenuSweep(t, row.variant)
	m.openRow(t, row)
	before, tab, clip := m.state(t), m.app.workspaceTab, m.tester.Clipboard()
	texts := strings.Join(m.texts(), "\n")
	for i, name := range path {
		if !clickDrawnItem(m.tester, name) {
			t.Fatalf("no item %q at %q", name, path[:i])
		}
		for range 4 {
			m.tester.Advance(100 * time.Millisecond)
		}
	}
	m.quiet(t)
	var did []string
	for range 4 { // a question may lead to another
		if m.app.confirm == nil {
			break
		}
		ask := m.app.confirm
		did = append(did, "asked “"+ask.title+"”")
		if ask.disabled {
			did = append(did, "(waits for a choice)")
			break
		}
		label := tr(ask.confirmLabel)
		if _, ok := m.tester.AccessByRole(ui.RoleButton, label); !ok {
			t.Fatalf("no button %q for %q; %q", label, ask.title, m.texts())
		}
		m.clickButton(t, label)
		m.quiet(t)
		// Some checks run before the action, without the app being busy.
		for range 60 {
			if m.app.confirm != nil || m.app.actionError != "" || m.app.openFormName(true) != "" || m.state(t) != before {
				break
			}
			time.Sleep(30 * time.Millisecond)
			m.quiet(t)
		}
		m.quiet(t)
		if m.app.confirm == ask {
			t.Fatalf("“%s” stayed open; error %q", ask.title, m.app.actionError)
		}
	}
	if form := m.app.openFormName(true); form != "" {
		did = append(did, "opened "+form)
		if form != "branchMergeCheck" {
			did = append(did, m.submitForm(t, form))
		}
	}
	if m.app.workspaceTab != tab {
		did = append(did, fmt.Sprintf("went to section %d", m.app.workspaceTab))
	}
	if got := m.tester.Clipboard(); got != clip {
		did = append(did, fmt.Sprintf("copied %.40q", got))
	}
	if m.state(t) != before {
		did = append(did, "changed the repository")
	}
	if len(did) == 0 && strings.Join(m.texts(), "\n") != texts {
		did = append(did, "changed only the view")
	}
	t.Logf("SWEEP|%s|%s|%s|err=%.300q", row.name, strings.Join(path, " > "), strings.Join(did, "; "), m.app.actionError)
	// feature has a commit its remote branch lacks: Git's refusal is right here.
	refused := strings.Contains(m.app.actionError, "is not fully merged; use force deletion") ||
		strings.Contains(m.app.actionError, "so it was left as it is")
	if m.app.actionError != "" && !refused {
		t.Errorf("error: %s", m.app.actionError)
	}
	if len(did) == 0 {
		t.Error("nothing happened")
	}
}

// submitForm types into the field a form focuses and sends it from the keyboard.
func (m menuSweep) submitForm(t *testing.T, form string) string {
	t.Helper()
	for range 3 {
		m.tester.Advance(100 * time.Millisecond)
	}
	switch form {
	case "rebase modal":
	case "showBisectForm":
		good := m.git(t, "rev-list", "--max-parents=0", "main")
		if m.app.bisectBadCommit.Hash == good {
			return "which cannot start: nothing is older"
		}
		m.app.bisectGoodKind, m.app.bisectGoodRef = "Commit", good
		m.app.confirmBisectStart()
		m.quiet(t)
		if m.app.snapshot.Bisect == nil || !m.app.snapshot.Bisect.Active {
			t.Fatalf("no bisect started: %q %q", m.app.bisectFormError, m.app.actionError)
		}
		return "and started it"
	case "pushReview":
		label := "Push"
		if _, ok := m.tester.AccessByRole(ui.RoleButton, "Force push…"); ok {
			label = "Force push…"
		}
		m.clickButton(t, label)
		m.quiet(t)
		if m.app.confirm != nil {
			m.clickButton(t, tr(m.app.confirm.confirmLabel))
			m.quiet(t)
		}
		for range 60 {
			if !m.app.pushReview.open {
				break
			}
			time.Sleep(30 * time.Millisecond)
			m.quiet(t)
		}
		if m.app.pushReview.open {
			r := m.app.pushReview.review
			t.Fatalf("the push stayed open: label %q would send %v, error %q, ahead %d behind %d", label, m.app.pushWouldSend(), m.app.actionError, r.Total, r.BehindTotal)
		}
		return "and pushed"
	case "commitAttribute":
		m.tester.Key(ui.Cmd, ui.KeyA)
		m.tester.Type("Ada <ada@example.com>")
		m.refresh()
	default:
		m.tester.Type("sweep")
		m.refresh()
	}
	for _, mods := range []ui.Modifiers{0, ui.Cmd, ui.Ctrl} {
		m.tester.Key(mods, ui.KeyEnter)
		m.quiet(t)
		for range 3 {
			if m.app.confirm == nil || m.app.confirm.disabled {
				break
			}
			m.clickButton(t, tr(m.app.confirm.confirmLabel))
			m.quiet(t)
		}
		if m.app.openFormName(true) == "" {
			return "and sent it"
		}
	}
	return "which stayed open"
}

// rightClickRow opens the menu of the leftmost list row that shows name.
func (m menuSweep) rightClickRow(t *testing.T, name string) {
	t.Helper()
	for _, info := range m.tester.AccessAll() {
		if info.Role == ui.RoleListItem && (info.Name == name || strings.HasPrefix(info.Name, name+" ")) && info.Bounds.W > 0 {
			m.tester.RightClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			m.tester.Frame()
			m.settle(t)
			return
		}
	}
	var rows []string
	for _, info := range m.tester.AccessAll() {
		if info.Role == ui.RoleListItem {
			rows = append(rows, info.Name)
		}
	}
	t.Fatalf("no row %q in %q", name, rows)
}
