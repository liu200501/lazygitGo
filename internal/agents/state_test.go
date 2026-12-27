package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// skipped stands for a screen that tells nothing for now.
const skipped State = 99

func TestReadScreen(t *testing.T) {
	const box = "\n────────\n❯\u00a0\n────────\n  ? for shortcuts"
	for _, test := range []struct {
		name, agent, title, screen string
		want                       State
	}{
		{"claude's spinner", "claude", "⠐ Fix the build", "", Working},
		{"claude's later spinner", "claude", "◐ Fix the build", "", Working},
		{"claude at its prompt", "claude", "✳ Claude Code", box, Idle},
		{"claude asks", "claude", "✳ Fix the build", "────────\n Bash command\n   rm x\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n\n Esc to cancel · Tab to amend", Waiting},
		{"claude has a question", "claude", "✳ x", "────────\n❯ 1. One\n  2. Two\n\nEnter to select · ↑/↓ to navigate · Esc to cancel", Waiting},
		{"claude quotes a question", "claude", "✳ Claude Code", "● It says: do you want to proceed?" + box, Idle},
		{"claude's timer", "claude", "", "✻ Thinking… (12s · esc to interrupt)" + box, Working},
		{"claude's transcript", "claude", "✳ x", "● Done\n  Showing detailed transcript · ctrl+o to toggle", skipped},
		{"claude waits for its agents", "claude", "✳ x", "✻ Waiting for 2 background agents to finish\n" + box, Working},
		{"codex works", "codex", "⠙ project", "", Working},
		{"codex asks", "codex", "Action Required", "", Waiting},
		{"codex asks below", "codex", "project", "Allow it?\n› 1. Yes\n\nPress enter to confirm or esc to cancel", Waiting},
		{"codex's timer", "codex", "", "• Working (1m 05s • esc to interrupt)\n\n› Ask", Working},
		{"codex at its prompt", "codex", "project", "done\n\n› Ask Codex\n", Idle},
		{"opencode works", "opencode", "", "┃  Ask anything\n  ■■■⬝⬝⬝⬝⬝  esc interrupt        ctrl+p commands", Working},
		{"opencode asks", "opencode", "", "△ Permission required\n  Allow once   Allow always   Reject", Waiting},
		{"opencode at its prompt", "opencode", "", "┃  Ask anything\n  ctrl+p commands", Idle},
		{"pi works", "pi", "", "── ⠹ Working ─────\n> \n──────\n~/x", Working},
		{"pi worked before", "pi", "", "Working on it was fun.\n──────\n> \n──────", Idle},
		{"gemini asks", "gemini", "", "│ Apply this change?\n│ ● 1. Yes", Waiting},
		{"copilot asks, in a narrow pane", "copilot", "", "│ ↑/↓ to navigate · enter\nto select · esc to cancel │", Waiting},
		{"cursor works", "cursor", "", "  ⬡ Generating", Working},
		{"oh my pi", "omp", "", "anything", Idle},
		{"another agent", "aider", "⠙ x", "esc to cancel", Unknown},
	} {
		read := ReadScreen(test.agent, Shown{Title: test.title, Screen: test.screen})
		got := read.State
		if read.Skip {
			got = skipped
		}
		if got != test.want {
			t.Errorf("%s: %+v, want %d", test.name, read, test.want)
		}
	}
}

func TestReadProgress(t *testing.T) {
	for _, test := range []struct {
		agent, title, progress string
		want                   State
	}{
		{"grok", "grok", "4;1;-1", Working},
		{"grok", "", "4;0;0", Idle},
		{"kiro", "", "4;3", Working},
		{"qwen", "", "4;3", Working},
		{"letta", "", "4;3", Waiting},
		{"claude", "", "4;0;0", Idle},
	} {
		if got := ReadScreen(test.agent, Shown{Title: test.title, Progress: test.progress}); got.State != test.want || !strings.Contains(got.Rule, "progress") {
			t.Errorf("%s, %s: %+v, want %d", test.agent, test.progress, got, test.want)
		}
	}
}

// Every rule can be read by Go, and belongs to an agent and a part of the screen
// that are known here.
func TestEveryRuleIsUnderstood(t *testing.T) {
	sets := ruleSets()
	if len(sets) != 22 {
		t.Fatalf("%d agents", len(sets))
	}
	for id, set := range sets {
		if err := set.compile(); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		if known[id].ID != id {
			t.Errorf("%s is no agent", id)
		}
		for _, rule := range set.Rules {
			if region(rule.Region, Shown{Title: "title", Progress: "4;3", Screen: "a\n────\n› x\n────\nx\n"}) == "" && rule.Region != "whole_recent_without_current_prompt_marker" {
				t.Errorf("%s: %s looks at %q", id, rule.ID, rule.Region)
			}
		}
	}
}

func BenchmarkReadScreen(b *testing.B) {
	screen := strings.Repeat("a line of what an agent printed, long enough to be one\n", 50)
	for b.Loop() {
		ReadScreen("claude", Shown{Title: "title", Screen: screen})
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
		{Running{PID: 7}, Running{PID: 7, Conversation: someID, Folder: "/r"}},
		{Running{PID: 6, child: 7}, Running{PID: 6, child: 7, Conversation: someID, Folder: "/r"}},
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
		{"claude", "", "claude --resume"}, {"claude", "x; rm -rf /", "claude --resume"}, {"", "", ""},
		{"grok", someID, "grok --resume " + someID}, {"grok", "", "grok"}, {"pi", someID, "pi --session " + someID}, {"pi", "x; y", "pi"},
		{"opencode", "ses_3ece549e7ffe5e2edpqRDCO9na", "opencode --session ses_3ece549e7ffe5e2edpqRDCO9na"}, {"opencode", "ses_1;ls", "opencode"},
		{"aider", someID, "aider"}, {"cursor", "", "cursor-agent"}, {"also:mine", "", ""},
	} {
		if got := ResumeCommand(test[0], test[1]); got != test[2] {
			t.Errorf("%q", got)
		}
	}
}
