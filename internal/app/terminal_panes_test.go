package app

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func TestPaneDropAt(t *testing.T) {
	pane := ui.Rect{X: 100, Y: 50, W: 400, H: 200}
	for _, test := range []struct {
		x, y float32
		want paneDrop
	}{{300, 150, dropSwap}, {110, 150, dropLeft}, {490, 150, dropRight}, {300, 55, dropAbove}, {300, 245, dropBelow}, {105, 90, dropLeft}} {
		if got := paneDropAt(ui.Point{X: test.x, Y: test.y}, pane); got != test.want {
			t.Errorf("%v,%v = %d, want %d", test.x, test.y, got, test.want)
		}
	}
}

// layoutText is a layout as "(1 | (2 / 3))".
func layoutText(n *terminalLayoutNode) string {
	if n == nil {
		return "-"
	}
	if n.sessionID != 0 {
		return fmt.Sprint(n.sessionID)
	}
	between := " | "
	if n.below {
		between = " / "
	}
	return "(" + layoutText(n.first) + between + layoutText(n.second) + ")"
}

// A pane goes to any side of another, into another tab and out into its own,
// and no shell stops for it.
func TestTerminalPanesMove(t *testing.T) {
	h, peers, first := monitoredTerminalTestApp(t)
	a := h.app
	running := []monitoredTerminalPeer{first, splitMonitoredTerminal(t, h, peers, false), splitMonitoredTerminal(t, h, peers, false)}
	want := func(step, layout string, tabs int, order ...uint64) {
		t.Helper()
		h.refresh()
		if got := layoutText(a.term.layout); got != layout || len(a.terminalGroups()) != tabs {
			t.Fatalf("%s: %s in %d tabs, want %s in %d", step, got, len(a.terminalGroups()), layout, tabs)
		}
		for i, id := range order {
			if a.term.sessions[i].id != id {
				t.Fatalf("%s: the shells are out of order: %+v", step, a.term.sessions)
			}
		}
		for _, peer := range running {
			requireTerminalRunning(t, peer)
		}
		if h.tester.HasText("Handle bound to two controls in one build") || h.tester.HasText("This window hit an unexpected problem") {
			t.Fatalf("%s: %q", step, h.texts())
		}
	}
	want("split", "(1 | (2 | 3))", 1, 1, 2, 3)
	a.moveTerminalPane(3, 1, dropAbove)
	want("above", "((3 / 1) | 2)", 1, 3, 1, 2)
	a.moveTerminalPane(3, 2, dropLeft)
	want("left", "(1 | (3 | 2))", 1, 1, 3, 2)
	a.moveTerminalPane(1, 2, dropSwap)
	want("swap", "(2 | (3 | 1))", 1, 2, 3, 1)
	a.moveTerminalToNewTab(3)
	want("own tab", "3", 2, 2, 1, 3)
	if a.activeTerminal().id != 3 {
		t.Fatal("the moved shell is not in front")
	}
	a.moveTerminalGroup(a.activeTerminalGroup(), a.term.sessions[0].groupID)
	want("tab order", "3", 2, 3, 2, 1)
	a.moveTerminalToTab(3, a.term.sessions[1].groupID)
	want("into a tab", "(2 | (1 | 3))", 1, 2, 1, 3)

	// One pane can have the whole tab, until another is asked for.
	if err := h.tester.Click("Maximize terminal 3"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Select terminal 1"); found || a.zoomedTerminal() != 3 {
		t.Fatal("the pane did not take the tab")
	}
	// Its header says so, and a click there brings the others back.
	if dir := os.Getenv("LAZYGITGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "zoomed", h.tester)
		// The handle and the buttons are there with the pointer on the header,
		// not with it on the shell.
		header, _ := h.tester.Find("Select terminal 3")
		for name, down := range map[string]float32{"header-hovered": header.H / 2, "shell-hovered": header.H + 60} {
			h.tester.MoveTo(ui.Point{X: header.X + 200, Y: header.Y + down})
			h.refresh()
			h.tester.Advance(time.Second)
			saveScreenshot(t, dir, name, h.tester)
		}
	}
	if err := h.tester.Click("Zoomed · 3 panes"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Select terminal 1"); !found || a.zoomedTerminal() != 0 || a.activeTerminal().id != 3 || h.tester.HasText("Zoomed · 3 panes") {
		t.Fatal("the click did not bring the others back")
	}
	a.toggleTerminalZoom(3)
	h.refresh()
	a.focusSplit(splitLeft)
	h.refresh()
	if _, found := h.tester.Find("Select terminal 3"); !found || a.zoomedTerminal() != 0 || a.activeTerminal().id != 1 {
		t.Fatal("going to another pane left the maximized one")
	}

	// Dropped by its handle on the left edge of another.
	handle, _ := h.tester.Find("Move terminal 3")
	target, _ := h.tester.Find("Select terminal 2")
	at := ui.Point{X: target.X + 4, Y: paneMiddle(t, h.tester, 2).Y}
	h.tester.Press(ui.Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}, 0)
	h.tester.MoveTo(at)
	h.refresh()
	if !h.tester.HasText("Move terminal here") {
		t.Fatalf("no sign of where the pane goes: %q", h.texts())
	}
	h.tester.Release(at)
	want("dragged", "((3 | 2) | 1)", 1, 3, 2, 1)
}

// The page's lists fold to a strip of colors that does what the rows do, and a
// program no one knows is an agent once it says what it is doing.
func TestTerminalsPageFoldsAndNamesReportingPrograms(t *testing.T) {
	keptTerminalFolders(t)
	original := newTerminal
	peers := make(chan monitoredTerminalPeer, terminalSessionLimit)
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.showTerminals()
	st := &s.terminals
	shell := func(count int) monitoredTerminalPeer {
		t.Helper()
		terminalsWait(t, tt, updated, "a shell", func() bool {
			return st.target != nil && len(st.target.app.term.sessions) == count && st.target.app.activeTerminal().pane != nil
		})
		peer := <-peers
		t.Cleanup(func() { _ = peer.Close() })
		return peer
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	}
	shell(1)
	general := st.target
	click("New workspace")
	peer := shell(1)
	a := st.target.app
	click(onActivePane(a, "Split terminal right"))
	shell(2)
	click("New terminal tab")
	shell(3)
	click("Terminal tab 1")
	_, _ = peer.Write([]byte("PS C:\\work> pi\r\n"))
	plus, _ := tt.Find("New terminal tab")
	last, _ := tt.Find("Close terminal tab 2")
	if gap := plus.X - (last.X + last.W); gap < 0 || gap > 12 {
		t.Fatalf("the button for a new tab is %v from the last tab", gap)
	}
	shot := func(name string) {
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, name, tt)
		}
	}
	pane := paneMiddle(t, tt, a.term.sessions[1].id)
	tt.MoveTo(pane)
	shot("terminals-panes")

	session := &a.term.sessions[0]
	session.shellPID = 70
	_, _ = peer.Write([]byte("\x1b]7501;state=working:app=mine\x1b\\"))
	terminalsWait(t, tt, updated, "the report", func() bool { return len(session.pane.ProgramStatuses()) == 1 })
	st.setAgents(map[int]agents.Running{70: {PID: 71, Program: "tool"}})
	heard := []agentNews{}
	playing := playAgentSound
	playAgentSound = func(news agentNews) { heard = append(heard, news) }
	t.Cleanup(func() { playAgentSound = playing })
	st.followTerminals(time.Now())
	if list := st.agentEntries(); len(list) != 1 || list[0].run.Name != "mine" || st.status[70].mark() != markWorking {
		t.Fatalf("agents = %+v", list)
	}
	// Codex reports that it works while its title tells of a question.
	codex := func(title string, want agentMark, sounds int) {
		t.Helper()
		_, _ = peer.Write([]byte("\x1b]0;" + title + "\x07"))
		terminalsWait(t, tt, updated, "the title", func() bool { return session.pane.Title() == title })
		st.setAgents(map[int]agents.Running{70: {Kind: agents.Kind{ID: "codex", Name: "Codex"}, PID: 73}})
		st.followTerminals(time.Now())
		if got := st.status[70].mark(); got != want || len(heard) != sounds {
			t.Fatalf("%q: mark %v, want %v; heard %v", title, got, want, heard)
		}
	}
	codex("⠙ Ask a simple question | lazygitGo", markWorking, 0)
	codex("[ . ] Action Required | Ask a simple question | lazygitGo", markWaiting, 1)
	codex("[ ! ] Action Required | Ask a simple question | lazygitGo", markWaiting, 1)
	codex("⠹ Ask a simple question | lazygitGo", markWorking, 1)
	_, _ = peer.Write([]byte("\x1b]0;\x07"))
	terminalsWait(t, tt, updated, "no title", func() bool { return session.pane.Title() == "" })
	st.setAgents(map[int]agents.Running{70: {PID: 71, Program: "tool"}})
	st.followTerminals(time.Now())
	heard, st.sounded = nil, time.Time{}
	// Another repository's agent asks: it sounds once, and the lists show it.
	other := termhost.Ref{Host: "h.sock", ID: "1"}
	st.running = []termhost.Info{{Ref: other, Root: "/work/website", Title: "✳ pricing page", PID: 7}, {Ref: termhost.Ref{Host: "h.sock", ID: "2"}, Root: "/work/website", Title: "og tags", PID: 8}}
	read := func(state agents.State, now time.Time) {
		title, screen := shows(state)
		mark, _, _ := strings.Cut(title, " ")
		st.running[0].Title, st.running[0].Screen = mark+" pricing page", screen
		st.setAgents(map[int]agents.Running{70: {PID: 71, Program: "tool"},
			7: {Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: 7}, 8: {Kind: agents.Kind{ID: "codex", Name: "Codex"}, PID: 8}})
		st.followTerminals(now)
		redraw()
		tt.Frame()
	}
	began := time.Now()
	read(agents.Working, began)
	began = began.Add(agentStartup)
	read(agents.Working, began)
	read(agents.Waiting, began)
	read(agents.Waiting, began.Add(4*time.Minute))
	if len(heard) != 1 || heard[0] != newsWaiting || !tt.HasText("4m") || !tt.HasText("pricing page") || !tt.HasText("Needs you") {
		t.Fatalf("heard %v; %q", heard, tt.Texts())
	}
	shot("terminals-agents")
	click("Collapse website")
	if tt.HasText("pricing page") {
		t.Fatal("the group did not fold")
	}
	click("Expand website")
	click("Sort agents")
	if !tt.HasText("Priority") || !tt.HasText("Grouped by workspace") {
		t.Fatalf("no menu: %q", tt.Texts())
	}
	shot("terminals-agents-menu")
	click("Priority")
	if groups := st.agentGroups(); len(groups) != 3 || groups[0].title != "Needs you" || groups[1].title != "Working" || groups[2].title != "Idle" {
		t.Fatalf("groups = %+v", groups)
	}

	// The picture behind the panels shows through a terminal only as far as the
	// setting lets it.
	picture := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, picture)
	bitmap, err := readHomeBackground(picture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { currentPicture.Store(nil); setBackdrop(appSettings{}) })
	ground := func(transparency float64) color.Color {
		for _, page := range []*app{s.activeApp(), a} {
			page.settings.TerminalTransparency, page.settings.TerminalFollowTheme = transparency, false
		}
		redraw()
		tt.Frame()
		at := paneMiddle(t, tt, a.term.sessions[1].id)
		return tt.Image().At(int(at.X), int(at.Y))
	}
	plain := ground(0)
	currentPicture.Store(&windowPicture{picture, bitmap, 1})
	setBackdrop(appSettings{BackdropEffect: "stars"})
	backdropChoices.Add(1)
	if got := ground(0); got != plain {
		t.Fatalf("an opaque terminal shows the picture: %v, not %v", got, plain)
	}
	if got := ground(0.7); got == plain {
		t.Fatal("a see-through terminal hides the picture")
	}
	shot("terminals-see-through")
	currentPicture.Store(nil)

	// So does an effect by itself.
	opened := backdropOpen
	backdropOpen = true
	t.Cleanup(func() { backdropOpen = opened; backdropClock.seconds = 0 })
	for _, effect := range []string{"stars", "rain"} {
		setBackdrop(appSettings{BackdropEffect: effect})
		backdropChoices.Add(1)
		// Well under way: it takes some seconds to come out.
		ground(0)
		backdropClock.seconds = 40
		lit := func(transparency float64) int {
			ground(transparency)
			at, image, count := paneMiddle(t, tt, a.term.sessions[1].id), tt.Image(), 0
			for x := int(at.X) - 150; x < int(at.X)+150; x++ {
				for y := int(at.Y) - 150; y < int(at.Y)+150; y++ {
					if image.At(x, y) != image.At(int(at.X)-150, int(at.Y)-150) {
						count++
					}
				}
			}
			return count
		}
		if hidden, seen := lit(0), lit(1); hidden != 0 || seen < 20 {
			t.Errorf("%s: %d points of an opaque terminal show it, and %d of a see-through one", effect, hidden, seen)
		}
		shot("terminals-effect-" + effect)
	}
	ground(0)
	setBackdrop(appSettings{})
	st.running = nil
	// What is left of its report says nothing of the next program.
	_, _ = peer.Write([]byte("\x1b]7501;state=done:app=mine\x1b\\"))
	terminalsWait(t, tt, updated, "the end", func() bool { return session.pane.ProgramStatuses()[0].State == terminal.ProgramDone })
	st.setAgents(map[int]agents.Running{70: {PID: 72, Program: "vim"}})
	if list := st.agentEntries(); len(list) != 0 {
		t.Fatalf("an editor counts as an agent: %+v", list)
	}

	click("Collapse the list")
	if tt.HasText("Agents") || !st.railCollapsed {
		t.Fatal("the lists did not fold")
	}
	shot("terminals-folded")
	click("Show terminals of Workspace")
	if st.target != general {
		t.Fatal("a color does not go to its terminals")
	}
	click("Expand the list")
	if !tt.HasText("Agents") {
		t.Fatal("the lists did not come back")
	}
}

func TestAgentSoundsAreClean(t *testing.T) {
	samples := bellSamples([]soundNote{{0, 659.26, 0.5}, {0.14, 987.77, 0.8}})
	loudest := float32(0)
	for _, sample := range samples {
		loudest = max(loudest, sample, -sample)
	}
	if last := samples[len(samples)-1]; loudest > 0.6 || loudest < 0.1 || samples[0] != 0 || last > 0.01 || last < -0.01 {
		t.Fatalf("loudest %v, from %v to %v", loudest, samples[0], last)
	}
}
