package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/ui"
)

// shellsReadOnce is a repository with so many kept shells, the first in front,
// which are read and are not read again.
func shellsReadOnce(t *testing.T, count int) (*terminalsState, *app, *ui.Tester, *updates, []termhost.Ref) {
	t.Helper()
	s, tt, updated, repo := cardShell(t)
	st, a := &s.terminals, repo.app
	s.settings.KeepTerminals, s.activeApp().settings.KeepTerminals = true, true
	s.pushSettings(a)
	for n := 2; n <= count+1; n++ {
		a.newTerminalTab()
		terminalsWait(t, tt, updated, "another shell", func() bool { return len(a.term.sessions) == n && a.term.sessions[n-1].pane != nil })
	}
	a.closeTerminalAt(0) // it was not kept
	a.selectTerminalGroup(a.term.sessions[0].groupID)
	var refs []termhost.Ref
	terminalsWait(t, tt, updated, "the shells to be read", func() bool {
		refs = refs[:0]
		for _, session := range a.term.sessions {
			refs = append(refs, session.keptRef)
		}
		return !st.reading && !slices.ContainsFunc(refs, func(ref termhost.Ref) bool { info, ok := st.infoOf(ref); return !ok || info.PID == 0 })
	})
	st.reading = true
	return st, a, tt, updated, refs
}

// An agent that another one started is below it in the list, and a click shows
// it over the page, which stays where it is.
func TestSubAgentsShowOverThePage(t *testing.T) {
	st, a, tt, updated, refs := shellsReadOnce(t, 3)
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	found := map[int]agents.Running{}
	st.running = slices.Clone(st.running)
	for i := range st.running {
		info := &st.running[i]
		at := slices.Index(refs, info.Ref)
		if at < 0 {
			continue
		}
		found[info.PID] = agents.Running{Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: 9000 + at, Birth: 1}
		if at > 0 {
			info.Name, info.NamePID, info.Parent = []string{"", "tests", "docs"}[at], 9000+at, refs[at-1].ID
		}
	}
	original := agentRuns
	agentRuns = func(agents.Running) bool { return true }
	t.Cleanup(func() { agentRuns = original })
	st.setAgents(found)
	st.followTerminals(time.Now())
	refresh := func() {
		for range 4 {
			updated.flushPending()
			redraw()
			tt.Frame()
		}
	}
	refresh()
	keyOf := func(at int) string {
		for _, entry := range st.agentEntries() {
			if entry.ref == refs[at] {
				return entry.key
			}
		}
		t.Fatalf("agent %d is not listed", at)
		return ""
	}
	rows := func() (keys []string) {
		for _, group := range st.agentGroups() {
			keys = append(keys, group.rows...)
		}
		return keys
	}
	all := []string{keyOf(0), keyOf(1), keyOf(2)}
	if got := rows(); !slices.Equal(got, all) || st.agentDepth(all[2]) != 2 {
		t.Fatalf("rows %v, want %v", got, all)
	}
	if entry, _ := st.agentEntry(all[1]); st.agentLabel(entry) != "tests" {
		t.Fatalf("it is called %q", st.agentLabel(entry))
	}
	st.agentsByState = true
	if got := rows(); !slices.Equal(got, all) {
		t.Fatalf("by state: %v", got)
	}
	st.agentsByState = false
	cardShot(t, tt, "subagents-list")
	st.folded = map[string]bool{helpersFold(all[0]): true}
	if got := rows(); !slices.Equal(got, all[:1]) {
		t.Fatalf("folded: %v", got)
	}
	if got := st.helpersBelow(st.agentTree(), all[0]); got != 2 {
		t.Fatalf("%d below it", got)
	}
	refresh()
	cardShot(t, tt, "subagents-folded")
	st.folded = nil

	st.openAgent(all[1])
	refresh()
	if !st.peeking() || a.activeTerminal().id != a.term.sessions[0].id {
		t.Fatal("it does not show over the page")
	}
	a.term.sessions[1].pane.Send([]byte("echo pee''ked\r"))
	wait("its shell to go on", func() bool { return strings.Contains(a.term.sessions[1].pane.Text(), "peeked") })
	before := a.term.sessions[0].pane.Text()
	tt.Type("echo ty''ped")
	tt.Key(0, ui.KeyEnter)
	wait("the keyboard to be its own", func() bool { return strings.Contains(a.term.sessions[1].pane.Text(), "typed") })
	if a.term.sessions[0].pane.Text() != before {
		t.Fatal("the shell below it was typed into")
	}
	refresh()
	cardShot(t, tt, "subagents-peek")
	if err := tt.Click("Close the preview of the terminal"); err != nil {
		t.Fatal(err)
	}
	refresh()
	if st.peeking() || a.term.peeked != 0 {
		t.Fatal("it is still open")
	}
	wait("the keyboard to come back", a.terminalFocused)

	st.openAgent(all[1])
	refresh()
	if err := tt.Click("Go to its terminal"); err != nil {
		t.Fatal(err)
	}
	refresh()
	if st.peeking() || a.activeTerminal().id != a.term.sessions[1].id {
		t.Fatal("it did not go to the terminal")
	}
	// One on the page needs nothing over it, nor does the user's own agent.
	st.openAgent(all[1])
	if st.peeking() {
		t.Fatal("the one on the page shows over it too")
	}
	st.openAgent(all[0])
	if st.peeking() || a.activeTerminal().id != a.term.sessions[0].id {
		t.Fatal("the user's own agent shows over the page")
	}
	// Each below the other: the list still ends. Another agent in that shell is
	// nobody's.
	for i := range st.running {
		if st.running[i].Ref == refs[0] {
			st.running[i].Parent, st.running[i].NamePID = refs[2].ID, 9000
		}
	}
	if got := rows(); len(got) != 3 {
		t.Fatalf("in a circle: %v", got)
	}
	for i := range st.running {
		st.running[i].NamePID = 1
	}
	if got := rows(); len(got) != 3 || st.agentDepth(all[2]) != 0 {
		t.Fatalf("after the agents ended: %v", got)
	}
}

// What a program says of taking it up again is kept also where it is no agent
// that is known.
func TestAnyProgramIsTakenUpAgain(t *testing.T) {
	st, a, _, _, refs := shellsReadOnce(t, 1)
	st.running = slices.Clone(st.running)
	at := slices.IndexFunc(st.running, func(info termhost.Info) bool { return info.Ref == refs[0] })
	info := &st.running[at]
	st.found = map[int]agents.Running{info.PID: {Program: "notes", PID: 70}}
	st.noteAgents()
	if note := a.term.sessions[0].agent; note != (agentNote{}) {
		t.Fatalf("one that said nothing: %+v", note)
	}
	info.Resumes = []termhost.ResumeReport{{PID: 70, Command: []string{"notes", "--open", "my list"}, Folder: "/tmp"}}
	st.noteAgents()
	note := a.term.sessions[0].agent
	if got := typedResume(note.resume(), "zsh"); got != "notes --open 'my list'" || note.Folder != "/tmp" {
		t.Fatalf("%q in %q", got, note.Folder)
	}
}

func TestNumbersGoToWorkspaces(t *testing.T) {
	st, _, tt, updated, _ := shellsReadOnce(t, 1)
	_, mods := terminalNumberMods()
	keys := st.entryKeys()
	if len(keys) != 2 || st.shownKey() != keys[1] {
		t.Fatalf("%q is on show of %q", st.shownKey(), keys)
	}
	for _, at := range []int{0, 1} {
		terminalsWait(t, tt, updated, "the keyboard", func() bool { return st.target.app.terminalFocused() })
		tt.Key(mods, ui.Key1+ui.Key(at))
		terminalsWait(t, tt, updated, "the workspace", func() bool { return st.shownKey() == keys[at] && st.target.terminalsKey() == keys[at] })
	}
}
