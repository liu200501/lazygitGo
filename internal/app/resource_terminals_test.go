package app

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestTerminalsAreMeasuredWithAllBelowThem(t *testing.T) {
	me := os.Getpid()
	processes := []agents.Process{{PID: 90, Parent: 1}, {PID: 100, Parent: 90}, {PID: 101, Parent: 100}, {PID: 102, Parent: 101},
		{PID: 200, Parent: me}, {PID: 201, Parent: 200}, {PID: me, Parent: 100}, {PID: 300, Parent: me}, {PID: 400, Parent: 7}}
	uses := map[int]processUse{90: {1, 5 << 20, 1}, 100: {1, 10 << 20, 2}, 101: {5, 100 << 20, 3}, 102: {0, 1 << 20, 4},
		200: {1, 20 << 20, 9}, 201: {50, 1 << 30, 8}, me: {9, 1 << 30, 5}, 300: {9, 1 << 30, 6}, 400: {1, 200 << 20, 7}}
	read := func(pid int) (processUse, bool) { use, ok := uses[pid]; return use, ok }
	shells := []terminalShell{{key: "own", name: "own", roots: []int{200, 400}}, {key: "kept", name: "kept", roots: []int{100, 101}, kept: true},
		{key: "gone", name: "gone", roots: []int{500}}}
	now := time.Now()
	first := addTerminals(shells, processes, read, nil, now)
	// The program below the shell counts once, the app and one older than its
	// parent not at all, and the host apart.
	memory := map[string]uint64{}
	for _, row := range first.Rows {
		memory[row.Key] = row.Memory >> 20
		if row.HaveCPU {
			t.Errorf("%s has a CPU use after one reading", row.Key)
		}
	}
	if len(memory) != 3 || memory["kept"] != 111 || memory["own"] != 220 || memory[terminalsHostKey] != 5 || first.Total.Memory>>20 != 336 {
		t.Fatalf("memory = %v, total %d", memory, first.Total.Memory>>20)
	}
	if first.Rows[0].Key != "own" || first.Rows[2].Key != terminalsHostKey {
		t.Fatalf("order = %+v", first.Rows)
	}

	// One second on all cores is the whole machine; a new process counts in full.
	cores := float64(runtime.NumCPU())
	uses[101] = processUse{5 + cores/4, 100 << 20, 3}
	uses[103] = processUse{cores / 4, 1 << 20, 10}
	processes = append(processes, agents.Process{PID: 103, Parent: 100})
	second := addTerminals(shells, processes, read, first, now.Add(time.Second))
	i := slices.IndexFunc(second.Rows, func(row terminalLoad) bool { return row.Key == "kept" })
	if row := second.Rows[i]; !row.HaveCPU || row.CPUPercent < 49.9 || row.CPUPercent > 50.1 || second.Total.CPUPercent != row.CPUPercent {
		t.Fatalf("CPU = %+v, total %+v", row, second.Total)
	}
	if stale := addTerminals(shells, processes, read, first, now.Add(time.Minute)); stale.Total.HaveCPU {
		t.Fatal("a reading of a minute ago told the CPU use")
	}
	if addTerminals(shells[2:], processes, read, nil, now) != nil {
		t.Fatal("a shell that ended is listed")
	}
}

func TestProcessUseIsRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix shell")
	}
	command := exec.Command("sh", "-c", "while :; do :; done")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	shells := []terminalShell{{key: "busy", name: "busy", roots: []int{command.Process.Pid}}}
	time.Sleep(100 * time.Millisecond)
	first := measureTerminals(shells, nil, time.Now())
	time.Sleep(time.Second)
	second := measureTerminals(shells, first, time.Now())
	if first == nil || second == nil {
		t.Fatal("the process was not read")
	}
	// It keeps one core busy, or a good part of it on a busy computer.
	core := 100 / float64(runtime.NumCPU())
	if use := second.Total; use.Memory < 100<<10 || use.Memory > 100<<20 || use.CPUPercent < core/5 || use.CPUPercent > core*1.3 {
		t.Fatalf("a busy shell uses %+v, where a core is %.1f%%", use, core)
	}
}

func TestTheReadoutLeavesTerminalsOut(t *testing.T) {
	t.Cleanup(func() { terminalShellPIDs.Store(nil) })
	terminalShellPIDs.Store(&[]int{100, 200})
	skip := notTheApps(map[int]bool{5: true}, func(pid int) int { return map[int]int{100: 90, 200: os.Getpid()}[pid] })
	if len(skip) != 4 || !skip[5] || !skip[90] || !skip[100] || !skip[200] {
		t.Fatalf("skipped = %v", skip)
	}
}

func TestMemoryPanelListsTheTerminals(t *testing.T) {
	data, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{Branch: "main"})
	t.Cleanup(s.shutdown)
	t.Cleanup(func() { resourceUsage.Set(nil); terminalShellPIDs.Store(nil) })
	s.pathUserData, s.settings.KeepTerminals = data, true
	for _, page := range s.tabs {
		page.app.pathUserData, page.app.settings.KeepTerminals = data, true
	}
	openShellRepo(t, s, tt, updated, root)
	a := s.activeApp()
	a.settings.KeepTerminals, a.settings.HiddenStatusActions = true, nil
	resourceUsage.Set(&resourceSnapshot{CPUPercent: 3, HaveCPU: true, RSSBytes: 300_000_000, TotalBytes: 16 << 30})
	a.openTerminal()
	terminalsWait(t, tt, updated, "the shell to be measurable", func() bool {
		s.readTerminals()
		return len(s.terminals.shellsToMeasure()) == 1
	})
	if err := tt.Click("CPU 3% · RAM 300.0 MB"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "the CPU use of the terminals", func() bool {
		data := a.memoryDetails.data
		return data != nil && data.Terminals != nil && data.Terminals.Total.HaveCPU
	})
	use := a.memoryDetails.data.Terminals
	if len(use.Rows) != 2 || use.Rows[1].Key != terminalsHostKey || use.Rows[0].Memory == 0 {
		t.Fatalf("rows = %+v", use.Rows)
	}
	for _, want := range []string{"Terminals (not counted above)", use.Rows[0].text(), use.Rows[0].Name, "Background process"} {
		if !tt.HasText(want) {
			t.Errorf("the panel has no %q: %q", want, tt.Texts())
		}
	}
	requireClean(t, tt)
	cardShot(t, tt, "memory-terminals")
	rows := *use
	rows.Rows = append([]terminalLoad{{"a", "Claude Code · lazygitGo · measure what the terminals use, and list it in the panel", 812 << 20, 4, true},
		{"b", "node · website · npm run dev", 341 << 20, 12, true}}, use.Rows...)
	for i := range 30 {
		rows.Rows = append(rows.Rows, terminalLoad{fmt.Sprint("more", i), fmt.Sprintf("zsh · repository %d", i), 4 << 20, 0, true})
	}
	host := rows.Rows[3]
	rows.Rows = append(slices.Delete(rows.Rows, 3, 4), host) // the last, as measured
	a.memoryDetails.data.Terminals = &rows
	a.memoryDetails.loading = true // keep the figures for the picture
	redraw()
	tt.Frame()
	requireClean(t, tt)
	cardShot(t, tt, "memory-terminals-many")
	// The panel has some, and leads to all of them in a dialog over it.
	if !tt.HasText("Background process") || !tt.HasText("zsh · repository 1") || tt.HasText("zsh · repository 2") {
		t.Errorf("the panel lists %q", tt.Texts())
	}
	// Only a name that is cut has a tip.
	tips := func(name string) int {
		count := func() (n int) {
			for _, text := range tt.Texts() {
				if text == name {
					n++
				}
			}
			return n
		}
		before := count()
		at, _ := tt.Find(name)
		tt.MoveTo(ui.Point{X: at.X + 5, Y: at.Y + 5})
		tt.Advance(time.Second)
		tt.Frame()
		shown := count() - before
		tt.MoveTo(ui.Point{X: 1, Y: 1})
		tt.Advance(time.Second)
		tt.Frame()
		return shown
	}
	if cut, whole := tips(rows.Rows[0].Name), tips("zsh · repository 1"); cut != 1 || whole != 0 {
		t.Errorf("tips: %d for a cut name, %d for a whole one", cut, whole)
	}
	if err := tt.Click("More (28)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	cardShot(t, tt, "memory-terminals-all")
	if !tt.HasText("zsh · repository 2") || !a.modalOpen() {
		t.Errorf("the dialog lists %q", tt.Texts())
	}
	list, _ := tt.Find("zsh · repository 2")
	tt.ClickAt(ui.Point{X: list.X + 5, Y: list.Y + 5})
	tt.Frame()
	if !a.memoryDetails.terminals || !a.memoryDetails.open {
		t.Error("a press in the dialog closed something")
	}
	tt.Scroll(ui.Point{X: list.X + 5, Y: list.Y + 5}, 0, 2000)
	tt.Frame()
	tt.Advance(time.Second)
	cardShot(t, tt, "memory-terminals-end")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.memoryDetails.terminals || !a.memoryDetails.open {
		t.Errorf("after Escape: dialog %v, panel %v", a.memoryDetails.terminals, a.memoryDetails.open)
	}
	a.memoryDetails.loading = false
}
