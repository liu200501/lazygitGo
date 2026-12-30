package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func noShells(t *testing.T) {
	t.Helper()
	before := newTerminal
	newTerminal = func(terminal.Options) (*terminal.Terminal, error) { return nil, errors.New("none here") }
	t.Cleanup(func() { newTerminal = before })
}

// Copies are made of layouts that changed, not more often than they should, and
// only so many stay.
func TestTerminalLayoutsAreBackedUp(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData, h.app.snapshot.Root = t.TempDir(), t.TempDir()
	h.app.settings.RestoreTerminals = true
	h.app.term.sessions = []terminalSessionState{{id: 1, groupID: 1, name: "one"}}
	h.app.saveKeptTerminals()
	store := h.app.terminalStore()
	if all := terminalBackups(store); len(all) != 1 || all[0].count() != 1 {
		t.Fatalf("%d copies after the first terminal", len(all))
	}
	h.app.term.sessions = append(h.app.term.sessions, terminalSessionState{id: 2, groupID: 2})
	h.app.saveKeptTerminals()
	if n := len(terminalBackups(store)); n != 1 {
		t.Fatalf("%d copies at once", n)
	}
	now := time.Now()
	backUpTerminals(store, now.Add(terminalBackupEvery+time.Second))
	backUpTerminals(store, now.Add(2*terminalBackupEvery+2*time.Second))
	all := terminalBackups(store)
	if len(all) != 2 || all[0].count() != 2 || all[1].count() != 1 {
		t.Fatalf("%d copies, the same one twice or none", len(all))
	}
	for i := range 60 {
		name := fmt.Sprintf("%013d.json", now.Add(-time.Duration(i+1)*time.Hour).UnixMilli())
		if err := os.WriteFile(filepath.Join(terminalBackupFolder(store), name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dropOldFiles(terminalBackupFolder(store), terminalBackupLimit)
	if n := len(numberedFiles(terminalBackupFolder(store))); n != terminalBackupLimit || len(terminalBackups(store)) != 2 {
		t.Fatalf("%d files stay", n)
	}
	// One that cannot be read is not lost with the next save.
	if err := os.WriteFile(keptTerminalsFile(store, h.app.snapshot.Root), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.app.term.sessions = nil
	h.app.restoreKeptTerminals()
	if n := len(numberedFiles(filepath.Join(store.Dir, "unreadable"))); n != 1 {
		t.Fatalf("%d unreadable files kept", n)
	}
}

// What a copy has comes back beside what is open, once.
func TestEarlierTerminalsAreBroughtBack(t *testing.T) {
	noShells(t)
	h := menuTestApp(t)
	h.app.pathUserData, h.app.snapshot.Root = t.TempDir(), t.TempDir()
	h.app.settings.RestoreTerminals = true
	a := h.app
	folder := a.snapshot.Root
	a.term.nextID, a.term.nextGroupID = 3, 2
	a.term.sessions = []terminalSessionState{{id: 1, groupID: 1, startDir: folder}, {id: 2, groupID: 2, name: "left", startDir: folder}, {id: 3, groupID: 2, startDir: folder}}
	a.term.layouts = map[uint64]*terminalLayoutNode{1: {sessionID: 1}, 2: {below: true, percent: 30, first: &terminalLayoutNode{sessionID: 2}, second: &terminalLayoutNode{sessionID: 3}}}
	a.term.layout, a.term.groupNames = a.term.layouts[1], map[uint64]string{2: "server"}
	a.saveKeptTerminals()
	backup := terminalBackups(a.terminalStore())[0]
	a.closeTerminalAt(2)
	a.closeTerminalAt(1)
	if got := a.bringBackHere(backup.Terminals[0]); got != 2 || len(a.term.sessions) != 3 {
		t.Fatalf("%d came back, %d are there", got, len(a.term.sessions))
	}
	back := a.term.sessions[1]
	layout := a.term.layouts[back.groupID]
	if back.name != "left" || back.id == 2 || a.term.sessions[2].groupID != back.groupID || a.term.groupNames[back.groupID] != "server" ||
		layout == nil || !layout.below || layout.percent != 30 || layout.first.sessionID != back.id {
		t.Fatalf("came back as %+v in %+v", back, layout)
	}
	if got := a.bringBackHere(backup.Terminals[0]); got != 0 {
		t.Fatalf("%d came back twice", got)
	}
}

func TestEarlierTerminalsOfClosedWorkspaces(t *testing.T) {
	noShells(t)
	s, _, _ := newShellTester(t, repository.Snapshot{})
	a := s.activeApp()
	a.pathUserData = t.TempDir()
	root := freeTerminalsRoot + ":abc"
	backup := terminalBackup{Time: time.Now(), Spaces: []*terminalSpace{{Root: freeTerminalsRoot}, {Root: root, Name: "api"}},
		Terminals: []keptTerminals{{Root: root, Sessions: []keptTerminal{{Session: 1, Group: 1, Key: "k"}}}, {Root: "/repo", Sessions: []keptTerminal{{Session: 4, Group: 2, Key: "r"}}}}}
	s.terminals.closedSpaces = map[string]bool{root: true}
	if got := s.bringBackTerminals(backup); got != 2 {
		t.Fatalf("%d came back", got)
	}
	if space := s.terminals.space(root); space == nil || space.Name != "api" || s.terminals.closedSpaces[root] {
		t.Fatalf("workspace %+v", space)
	}
	if got := readTerminalLayouts(a.terminalStore(), time.Now()).count(); got != 2 {
		t.Fatalf("%d in the files", got)
	}
	if got := s.bringBackTerminals(backup); got != 0 {
		t.Fatalf("%d came back twice", got)
	}
}

func TestEarlierTerminalsDialog(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.settings.RestoreTerminals = true
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.settings.Language = "zh-Hans"
	a.openSettingsSection(settingsPageTerminal)
	a.settingsUI.terminalBackupsOpen = true
	h.refresh()
	h.finishFrames()
	h.identityShot(t, "earlier-terminals-none")
	a.settingsUI.terminalBackupsOpen = false
	h.refresh()
	h.finishFrames()
	store := a.terminalStore()
	for i := range 3 {
		root := filepath.Join("work", fmt.Sprintf("project%d", i))
		data := fmt.Sprintf(`{"root":%q,"sessions":[{"session":1,"group":1},{"session":2,"group":1}]}`, root)
		if err := replaceKeptFile(keptTerminalsFile(store, root), []byte(data)); err != nil {
			t.Fatal(err)
		}
		terminalBackupChecked = map[string]time.Time{}
		backUpTerminals(store, time.Now().Add(time.Duration(i-3)*time.Hour))
	}
	var asked terminalBackup
	a.bringBackTerminals = func(backup terminalBackup) int { asked = backup; return 3 }
	a.openSettingsSection(settingsPageTerminal)
	a.settingsUI.terminalBackupsOpen = true
	h.refresh()
	h.finishFrames()
	h.identityShot(t, "earlier-terminals")
	h.click(t, tr("Bring back")+": "+time.Now().Add(-time.Hour).Format("2006-01-02 15:04"))
	if asked.count() != 6 || a.settingsUI.terminalBackupsOpen {
		t.Fatalf("asked for %d, dialog open %v", asked.count(), a.settingsUI.terminalBackupsOpen)
	}
}

func TestIntegrationsDialog(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(name, home)
	}
	for _, name := range []string{"COPILOT_HOME", "XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "QWEN_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(name, "")
	}
	for _, dir := range []string{".copilot", ".qwen", ".config/opencode", ".pi/agent"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.settings.Language = "zh-Hans"
	a.openSettingsSection(settingsPageTerminal)
	a.settingsUI.integrations.read()
	a.settingsUI.integrations.open = true
	h.refresh()
	h.finishFrames()
	h.click(t, tr("Install")+": GitHub Copilot")
	h.finishFrames()
	h.identityShot(t, "integrations-before")
	h.click(t, tr("Install skill")+": "+tr("Skill for the terminal commands"))
	h.refresh()
	h.finishFrames()
	h.identityShot(t, "integrations")
	if data, _ := os.ReadFile(filepath.Join(home, ".copilot", "settings.json")); !strings.Contains(string(data), "lazygitgo-session") {
		t.Fatalf("the settings have %s", data)
	}
	h.click(t, tr("Remove")+": GitHub Copilot")
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "lazygitgo", "SKILL.md")); err != nil {
		t.Error(err)
	}
	told, _ := json.Marshal(integrations())
	if !strings.Contains(string(told), `{"agent":"copilot","state":"not_installed"`) || !strings.Contains(string(told), `{"agent":"guide","state":"installed"`) {
		t.Errorf("%s", told)
	}
}
