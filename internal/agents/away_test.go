package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// awayRow writes a process as awayTable prints it.
func awayRow(pid, name, state, parent, group, session, foreground, start string) string {
	return pid + " (" + name + ") " + strings.Join([]string{state, parent, group, session, "34817", foreground, "0 0 0 0 0 0 0 0 0 20 0 1 0", start}, " ") + "\n"
}

func TestAwayFindsAgentsByTheMark(t *testing.T) {
	table, runs := "", []string{}
	shells := map[string]string{"10": "one", "20": "two"}
	words := map[string]string{"20": "-zsh\x02", "10": "bash\x02", "12": "node\x02/usr/lib/node_modules/@openai/codex/cli.js\x02--ask\nme\x02"}
	away := Away{Run: func(_ context.Context, script string) (string, error) {
		runs = append(runs, script)
		var out strings.Builder
		numbers := strings.Fields(strings.TrimPrefix(strings.SplitN(script, ";", 2)[0], "for p in"))
		switch {
		case strings.HasPrefix(script, "claude()"):
			if !strings.Contains(script, "codex 12 12 0; ") {
				t.Errorf("asked %s", script)
			}
			return "\x0112\x02/home/me/.codex/sessions/2026/12/27/rollout-2026-12-27T10-00-00-0199f0de-1111-7222-8333-944455556666.jsonl\n", nil
		case script == awayTable:
			return table, nil
		case strings.Contains(script, MarkerVariable):
			for _, pid := range numbers {
				out.WriteString("p " + pid + "\n")
				if mark := shells[pid]; mark != "" {
					out.WriteString(MarkerVariable + "=" + mark + "\n")
				}
			}
		default:
			for _, pid := range numbers {
				out.WriteString("\x01" + pid + "\x02\x02" + words[pid])
			}
		}
		return out.String(), nil
	}}
	find := func(held Held) map[string]Running {
		t.Helper()
		runs = nil
		found, err := away.Find(t.Context(), []AwayShell{{Mark: "one", Held: held}, {Mark: "two"}, {Mark: "gone"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	prompts := awayRow("5", "sshd", "S", "1", "5", "5", "5", "50") + awayRow("20", "zsh", "S", "5", "20", "20", "20", "200")
	table = prompts + awayRow("10", "a) (b", "S", "5", "10", "10", "12", "100") + awayRow("12", "MainThread", "S", "10", "12", "10", "12", "120")
	found := find(Held{})
	if one := found["one"]; one.ID != "codex" || one.PID != 12 || !one.Away || one.Behind || one.Conversation != "0199f0de-1111-7222-8333-944455556666" {
		t.Fatalf("one = %+v", one)
	}
	if two, ok := found["two"]; !ok || two.PID != 0 || two.Program != "" || !two.Away {
		t.Fatalf("two = %+v, %v", two, ok)
	}
	if _, ok := found["gone"]; ok {
		t.Fatal("found a shell that is not there")
	}
	// What is known is not asked for again; only the shell that is missing is.
	if find(Held{}); len(runs) != 2 || strings.Contains(runs[1], "cmdline") || strings.Contains(runs[1], " 10") {
		t.Fatalf("asked %q", runs)
	}
	// Suspended, it stays its shell's.
	table = prompts + awayRow("10", "a) (b", "S", "5", "10", "10", "10", "100") + awayRow("12", "MainThread", "T", "10", "12", "10", "10", "120")
	if one := find(Held{PID: 12, Birth: 120})["one"]; one.ID != "codex" || !one.Behind {
		t.Fatalf("suspended = %+v", one)
	}
	// Another process with the number of the agent is not the agent.
	if one := find(Held{PID: 12, Birth: 77})["one"]; one.ID != "" {
		t.Fatalf("took another process for the agent: %+v", one)
	}
	// Another process with the number of the shell is not the shell.
	table = prompts + awayRow("10", "bash", "S", "5", "10", "10", "10", "999")
	delete(shells, "10")
	if one, ok := find(Held{})["one"]; ok {
		t.Fatalf("took another process for the shell: %+v", one)
	}
	broken := Away{Run: func(context.Context, string) (string, error) { return "", errors.New("lost") }}
	if _, err := broken.Find(t.Context(), []AwayShell{{Mark: "one"}}, nil); err == nil {
		t.Fatal("no error for a lost connection")
	}
}
