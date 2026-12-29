package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestTerminalDefaultShellName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell selection")
	}
	t.Setenv("SHELL", "/usr/bin/fish")
	if got := terminalDefaultShellName(); got != "fish" {
		t.Fatalf("shell name = %q, want fish", got)
	}
}

func TestTerminalWindowsShellNameUsesPluginFallbackOrder(t *testing.T) {
	const comspec = "C:/Windows/System32/cmd.exe"
	for _, test := range []struct {
		name      string
		available map[string]string
		want      string
		wantCalls []string
	}{
		{name: "pwsh", available: map[string]string{"pwsh.exe": "/tools/pwsh.exe"}, want: "pwsh", wantCalls: []string{"pwsh.exe"}},
		{name: "powershell", available: map[string]string{"powershell.exe": "/tools/powershell.exe"}, want: "powershell", wantCalls: []string{"pwsh.exe", "powershell.exe"}},
		{name: "COMSPEC", available: map[string]string{comspec: comspec}, want: "cmd", wantCalls: []string{"pwsh.exe", "powershell.exe", comspec}},
		{name: "cmd fallback", available: map[string]string{"cmd.exe": "C:/Windows/System32/cmd.exe"}, want: "cmd", wantCalls: []string{"pwsh.exe", "powershell.exe", comspec, "cmd.exe"}},
		{name: "no shell", available: map[string]string{}, wantCalls: []string{"pwsh.exe", "powershell.exe", comspec, "cmd.exe"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls []string
			lookPath := func(name string) (string, error) {
				calls = append(calls, name)
				if path := test.available[name]; path != "" {
					return path, nil
				}
				return "", errors.New("not installed")
			}
			if got := terminalWindowsShellName(comspec, lookPath); got != test.want {
				t.Fatalf("shell = %q, want %q", got, test.want)
			}
			if !slices.Equal(calls, test.wantCalls) {
				t.Fatalf("lookup order = %q, want %q", calls, test.wantCalls)
			}
		})
	}
}

func TestTerminalDisplayDirectoryAbbreviatesOnlyHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
	child := filepath.Join(home, "work", "lazygitApp")
	if got, want := terminalDisplayDirectory(child), filepath.Join("~", "work", "lazygitApp"); got != want {
		t.Fatalf("home child = %q, want %q", got, want)
	}
	outside := filepath.Join(filepath.Dir(home), filepath.Base(home)+"-elsewhere")
	if got := terminalDisplayDirectory(outside); got != outside {
		t.Fatalf("unrelated path was abbreviated to %q, want %q", got, outside)
	}
}

func TestTerminalSessionIdentityPrefersCustomNameAndReportsContext(t *testing.T) {
	session := terminalSessionState{shell: "bash", directory: "~/work/lazygitApp"}
	if got := terminalSessionLabel(&session); got != "bash" {
		t.Fatalf("default label = %q, want bash", got)
	}
	if got := terminalSessionDetail(&session); got != "~/work/lazygitApp" {
		t.Fatalf("directory detail = %q", got)
	}
	session.title = "vim main.go"
	if got := terminalSessionLabel(&session); got != "bash" {
		t.Fatalf("OSC title replaced the shell label: %q", got)
	}
	if got := terminalSessionDetail(&session); got != "vim main.go" {
		t.Fatalf("OSC title detail = %q", got)
	}
	session.name = "Build shell"
	if got := terminalSessionLabel(&session); got != "Build shell" {
		t.Fatalf("custom label = %q", got)
	}
}

func TestTerminalTitleLeavesOutTheShellsOwnPath(t *testing.T) {
	a := &app{}
	session := terminalSessionState{shell: "pwsh", directory: `C:\work\lazygit`}
	for _, title := range []string{`C:\Program Files\PowerShell\7\pwsh.exe`, `Administrator: C:\Program Files\PowerShell\7\pwsh.exe`} {
		session.title = title
		if got := terminalSessionDetail(&session); got != `C:\work\lazygit` {
			t.Errorf("detail for %q = %q", title, got)
		}
		// The folder is in the pane's header, and not on the tab.
		if got := a.terminalTabDetail(1, &session); got != "" {
			t.Errorf("tab detail for %q = %q", title, got)
		}
	}
	session.title = `C:\tools\vim.exe`
	if got := a.terminalTabDetail(1, &session); got != session.title {
		t.Errorf("another program's title became %q", got)
	}
}

func TestTerminalTitleLeavesOutTheSpinner(t *testing.T) {
	for title, want := range map[string]string{"\u280b fix the build": "fix the build", "\u2733 Claude": "Claude", "\u2026 more": "\u2026 more", "vim": "vim"} {
		if got := calmTitle(title); got != want {
			t.Errorf("calmTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestHeaderTitleLeavesOutTheFolder(t *testing.T) {
	for _, c := range [][3]string{
		{"~/work", "~/work", ""}, {"~", "~", ""}, {"~/w/lazygitGo", "~/work/lazygitGo", ""},
		{"npm run dev ~/w/lazygitGo", "~/work/lazygitGo", "npm run dev"}, {"me@mac: ~/work", "~/work", ""}, {"me@mac:~/work", "~/work", ""},
		{"~/work", "~", "~/work"}, {"vim main.go", "~/work", "vim main.go"}, {"fix the build", "~/work", "fix the build"},
		{"tail /var/log", "~/work", "tail /var/log"}, {"", "~/work", ""}, {"vim", "", "vim"}, {`C:\work\app`, `C:\work\app`, ""},
		{"/usr/l/bin", "/usr/local/bin", ""}, {"work", "~/work", "work"},
	} {
		if got := titleWithoutFolder(c[0], c[1]); got != c[2] {
			t.Errorf("titleWithoutFolder(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// A title with the home folder in full names the folder shown with ~.
func TestHeaderTitleLeavesOutTheFolderInFull(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	work := filepath.Join(home, "work")
	folder := terminalDisplayDirectory(work)
	for title, want := range map[string]string{
		work: "", home: home, "npm run dev " + work: "npm run dev", "me@pc: " + work: "", filepath.Join(work, "below"): filepath.Join(work, "below"),
	} {
		if got := titleWithoutFolder(title, folder); got != want {
			t.Errorf("titleWithoutFolder(%q, %q) = %q, want %q", title, folder, got, want)
		}
	}
	if got := titleWithoutFolder(home, "~"); got != "" {
		t.Errorf("the home folder is named twice: %q", got)
	}
}

// The header follows the shell from folder to folder, and names it once.
func TestHeaderFollowsTheShellsFolder(t *testing.T) {
	data, root := keptTerminalFolders(t)
	sub := filepath.Join(root, "below")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{Branch: "main"})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	openShellRepo(t, s, tt, updated, root)
	a := s.activeApp()
	a.openTerminal()
	terminalsWait(t, tt, updated, "the shell", func() bool {
		return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
	})
	session := &a.term.sessions[0]
	if got := a.terminalPaneDetail(session); !strings.Contains(got, filepath.Base(root)) {
		t.Fatalf("header = %q", got)
	}
	// As fish does, whatever shell this computer has.
	command := "cd below; printf '\\033]7;file://localhost%s\\007\\033]0;%s\\007' \"$PWD\" \"$PWD\"; sleep 30\r"
	if runtime.GOOS == "windows" {
		// PowerShell, which the app has report the folder with its prompt.
		command = "cd below; $Host.UI.RawUI.WindowTitle = \"$PWD\"\r"
	}
	session.pane.Send([]byte(command))
	terminalsWait(t, tt, updated, "the header to follow", func() bool {
		return strings.HasSuffix(session.title, "below") && strings.HasSuffix(terminalFolder(session), filepath.Join(filepath.Base(root), "below")) && a.terminalPaneDetail(session) == terminalFolder(session) &&
			tt.HasText(terminalFolder(session))
	})
}

func TestAgentTitleLeavesOutItsQuestion(t *testing.T) {
	for title, want := range map[string]string{"[ . ] Action Required | Fix the build | app": "Fix the build | app", "[ ! ] Action Required": "", "Fix Action Required": "Fix Action Required"} {
		if got := agentTitle(title); got != want {
			t.Errorf("agentTitle(%q) = %q, want %q", title, got, want)
		}
	}
}
