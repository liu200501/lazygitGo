package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadScreen(t *testing.T) {
	for _, test := range []struct {
		name, agent, title, screen string
		want                       State
	}{
		{"claude's spinner", "claude", "⠐ Fix the build", "", Working},
		{"claude's later spinner", "claude", "◐ Fix the build", "", Working},
		{"claude at its prompt", "claude", "✳ Claude Code", "❯ \n", Idle},
		{"claude asks", "claude", "✳ Fix the build", "Do you want to proceed?\n❯ 1. Yes\n  2. No\n\nEsc to cancel · Tab to amend", Waiting},
		{"claude has a question", "claude", "", "❯ 1. One\n  2. Two\n\nEnter to select · ↑/↓ to navigate · Esc to cancel", Waiting},
		{"claude's model list", "claude", "✳ Claude Code", "Select model\n❯ 1. Default\nEnter to confirm · Esc to cancel", Idle},
		{"claude quotes a question", "claude", "✳ Claude Code", "● It says: do you want to proceed?\n❯ ", Idle},
		{"claude, no title", "claude", "", "❯ write tests\n⏵⏵ accept edits on · esc to interrupt", Working},
		{"claude just started", "claude", "", "", Unknown},
		{"codex works", "codex", "⠙ project", "", Working},
		{"codex asks", "codex", "Action Required", "", Waiting},
		{"codex asks below", "codex", "project", "Allow it?\n› 1. Yes\n\nPress enter to confirm or esc to cancel", Waiting},
		{"codex's timer", "codex", "", "• Working (1m 05s • esc to interrupt)\n\n› Ask", Working},
		{"codex at its prompt", "codex", "project", "done\n\n› Ask Codex\n", Idle},
		{"a shell's own title", "codex", `C:\pwsh.exe`, "PS C:\\>", Unknown},
		{"opencode works", "opencode", "", "┃  Ask anything\n  ■■■⬝⬝⬝⬝⬝  esc interrupt        ctrl+p commands", Working},
		{"opencode asks", "opencode", "", "△ Permission required\n  Allow once   Allow always   Reject", Waiting},
		{"opencode at its prompt", "opencode", "", "┃  Ask anything\n  ctrl+p commands", Idle},
		{"opencode just started", "opencode", "", "", Unknown},
		{"pi works", "pi", "", "── ⠹ Working ─────\n> \n──────\n~/x", Working},
		{"pi prints the word", "pi", "", "working...\n──────\n> \n──────", Idle},
		{"pi worked before", "pi", "", "Working on it was fun.\n──────\n> \n──────", Idle},
		{"another agent", "aider", "⠙ x", "esc to cancel", Unknown},
	} {
		if got := ReadScreen(test.agent, test.title, test.screen); got != test.want {
			t.Errorf("%s: %d, want %d", test.name, got, test.want)
		}
	}
}

const someID = "01a2af05-c092-7d31-8a65-0a7aeddc027a"

func TestDescribeClaude(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	note := func(pid int, text string) {
		if err := os.WriteFile(filepath.Join(folder, "sessions", fmt.Sprint(pid)+".json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	note(7, `{"pid":7,"sessionId":"`+someID+`","cwd":"/r","status":"waiting"}`)
	note(8, `{"pid":8,"sessionId":"x; rm -rf /","status":"something new"}`)
	note(9, `{"pid":7}`)
	for _, test := range []struct {
		running Running
		want    Running
	}{
		{Running{PID: 7}, Running{PID: 7, State: Waiting, Conversation: someID, Folder: "/r"}},
		{Running{PID: 6, child: 7}, Running{PID: 6, child: 7, State: Waiting, Conversation: someID, Folder: "/r"}},
		{Running{PID: 8}, Running{PID: 8}},
		{Running{PID: 9}, Running{PID: 9}},
		{Running{PID: 5}, Running{PID: 5}},
	} {
		got := test.running
		if describeClaude(&got, folder); got != test.want {
			t.Errorf("%+v, want %+v", got, test.want)
		}
	}
}

func TestCodexConversation(t *testing.T) {
	home, now := t.TempDir(), time.Date(2026, 3, 2, 0, 30, 0, 0, time.Local)
	write := func(at time.Time, id, folder, source string) {
		dir := filepath.Join(home, "sessions", at.Format("2006"), at.Format("01"), at.Format("02"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"timestamp":%q,"cwd":%q,"source":%q}}`+"\n", id, at.UTC().Format(time.RFC3339Nano), folder, source)
		if err := os.WriteFile(filepath.Join(dir, "rollout-"+id+at.Format("150405")+".jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	work, other := filepath.Join(home, "work"), filepath.Join(home, "other")
	started := now.Add(-time.Hour) // the day before
	id := func(n int) string { return fmt.Sprintf("%08d%s", n, someID[8:]) }
	write(started.Add(-time.Hour), id(1), work, "cli")
	write(started.Add(time.Minute), id(2), other, "cli")
	write(started.Add(time.Minute), id(3), work, "vscode")
	if got := codexConversation(home, work, started, true, now); got != "" {
		t.Fatalf("took another's conversation %s", got)
	}
	write(started.Add(2*time.Minute), id(4), work, "cli")
	if got := codexConversation(home, work, started, false, now); got != id(4) {
		t.Fatalf("got %q", got)
	}
	write(now.Add(-time.Minute), id(5), work, "cli")
	if got := codexConversation(home, work, started, true, now); got != id(5) {
		t.Fatalf("got %q after /new", got)
	}
	if got := codexConversation(home, work, started, false, now); got != "" {
		t.Fatalf("guessed %s of two", got)
	}
}

func TestResumeCommand(t *testing.T) {
	for _, test := range [][3]string{
		{"claude", someID, "claude --resume " + someID}, {"codex", someID, "codex resume " + someID},
		{"claude", "", "claude --resume"}, {"claude", "x; rm -rf /", "claude --resume"}, {"aider", someID, ""}, {"", "", ""},
	} {
		if got := ResumeCommand(test[0], test[1]); got != test[2] {
			t.Errorf("%q", got)
		}
	}
}
