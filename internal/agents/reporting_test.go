package agents

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// reporterHome has every agent look in a folder of the test's own.
func reporterHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	for _, name := range []string{"XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "PI_CONFIG_DIR", "HERMES_HOME", "COPILOT_HOME", "CURSOR_CONFIG_DIR",
		"KIMI_CODE_HOME", "QWEN_HOME", "QODER_CONFIG_DIR", "ANTIGRAVITY_CLI_CONFIG_DIR", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(name, "")
	}
	for _, r := range reporters {
		if err := os.MkdirAll(r.home(), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// Every agent takes the hook, says it has it, and is as before without it.
func TestReportersComeAndGo(t *testing.T) {
	home := reporterHome(t)
	before := map[string]string{
		"config.yaml": "model: x\nplugins:\n  # mine\n  enabled:\n    - other\n  disabled: []\ntools: [a]\n",
		"config.toml": "[models]\na = 1\n",
		"json":        "{\n  \"zeta\": \"<a> & b\",\n  \"hooks\": {\n    \"SessionStart\": [\n      {\n        \"command\": \"mine\"\n      }\n    ]\n  },\n  \"alpha\": 1.50\n}\n",
	}
	for _, r := range reporters {
		if !strings.HasPrefix(r.home(), home) {
			t.Fatalf("%s is at %s", r.kind, r.home())
		}
		config, text := filepath.Join(r.home(), r.config), before[r.config]
		if text == "" {
			text = before["json"]
		}
		if r.config != "" {
			if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if r.state() != ReporterAbsent {
			t.Errorf("%s before: %s", r.kind, r.state())
		}
		for range 2 {
			if err := InstallReporter(r.kind); err != nil {
				t.Fatalf("%s: %v", r.kind, err)
			}
			if r.state() != ReporterPresent {
				t.Errorf("%s: %s", r.kind, r.state())
			}
		}
		if r.config != "" {
			data, _ := os.ReadFile(config)
			if count := strings.Count(string(data), "powershell -NoProfile") + strings.Count(string(data), "sh '"); r.form != pluginListed && count != len(r.hooks()) {
				t.Errorf("%s: %d hooks in\n%s", r.kind, count, data)
			}
			if strings.HasSuffix(r.config, ".json") && (!json.Valid(data) || !bytes.Contains(data, []byte("<a> & b")) || !bytes.Contains(data, []byte("1.50")) ||
				!bytes.Contains(data, []byte(`"mine"`)) || bytes.Index(data, []byte("zeta")) > bytes.Index(data, []byte("alpha"))) {
				t.Errorf("%s: %s", r.kind, data)
			}
		}
		if err := os.WriteFile(r.script(), []byte("older"), 0o600); err != nil || r.state() != ReporterOutdated {
			t.Errorf("%s with an older script: %s, %v", r.kind, r.state(), err)
		}
		if err := UninstallReporter(r.kind); err != nil || r.state() != ReporterAbsent {
			t.Errorf("%s after: %s, %v", r.kind, r.state(), err)
		}
		if r.config != "" {
			if data, _ := os.ReadFile(config); string(data) != text && !(r.form == hookPlain && strings.Contains(string(data), `"version": 1`)) {
				t.Errorf("%s left\n%s", r.kind, data)
			}
		}
	}
}

func TestReporterLeavesWhatItCannotRead(t *testing.T) {
	reporterHome(t)
	r, _ := reporterOf("droid")
	config := filepath.Join(r.home(), r.config)
	for _, text := range []string{"{ // mine\n}", `{"hooks": []}`, `{"hooks":{"SessionStart":{}}}`} {
		if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := InstallReporter("droid"); err == nil {
			t.Errorf("%s was taken", text)
		}
		if data, _ := os.ReadFile(config); string(data) != text || r.state() != ReporterAbsent {
			t.Errorf("%s became %s, %s", text, data, r.state())
		}
	}
	for text, want := range map[string]bool{"": true, "a: 1\n": true, "plugins:\n  enabled: []\n": true, "plugins: {enabled: [x]}\n": false, "plugins:\n    enabled:\n    - x\n": true, "a: [": false} {
		after, err := configureHermes([]byte(text), true)
		if (err == nil) != want {
			t.Errorf("%q: %q, %v", text, after, err)
		}
	}
	if err := os.RemoveAll(r.home()); err != nil {
		t.Fatal(err)
	}
	if InstallReporter("droid") == nil {
		t.Error("an agent that is not there takes it")
	}
}

// The script notes the conversation where the app's terminals say to, and
// nothing elsewhere.
func TestSessionHookNotes(t *testing.T) {
	reports := t.TempDir()
	r, _ := reporterOf("cursor")
	script := filepath.Join(t.TempDir(), filepath.Base(r.script()))
	if err := os.WriteFile(script, r.source(), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(pane, said string) string {
		command := exec.Command("sh", script, "cursor")
		if runtime.GOOS == "windows" {
			command = exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "cursor")
		}
		command.Env = append(os.Environ(), "LAZYGITGO_PANE_ID="+pane, ReportsVariable+"="+reports)
		command.Stdin = strings.NewReader(said)
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if out := run("p1", "{\n \"prompt\": \"密码 \\\"session_id\\\": \\\"no\\\"\", \"session_id\" : \"0b1c-2\"}"); out != "{}" {
		t.Errorf("it says %q", out)
	}
	if out := run("", `{"session_id":"x"}`); out != "{}" {
		t.Errorf("elsewhere it says %q", out)
	}
	entries, _ := os.ReadDir(reports)
	if len(entries) != 1 || entries[0].Name() != "p1.cursor" {
		t.Fatalf("noted %v", entries)
	}
	data, _ := os.ReadFile(filepath.Join(reports, "p1.cursor"))
	if strings.Contains(string(data), "prompt") || strings.Contains(string(data), "no") {
		t.Errorf("more than the ID is noted: %s", data)
	}
	running := Running{Kind: KindOf("cursor"), PID: os.Getpid()}
	if id := Reported(reports, "p1", running); id != "0b1c-2" {
		t.Errorf("read %q", id)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(reports, "p1.cursor"), old, old); err != nil {
		t.Fatal(err)
	}
	if id := Reported(reports, "p1", running); id != "" {
		t.Errorf("one from before the agent is %q", id)
	}
	ForgetReports(reports, func(string) bool { return false })
	if entries, _ = os.ReadDir(reports); len(entries) != 0 {
		t.Errorf("left %v", entries)
	}
}

func TestReportedConversations(t *testing.T) {
	for _, c := range []struct{ agent, text, command string }{
		{"copilot", `"sessionId":"a-1"`, "copilot --resume=a-1"},
		{"cursor", `"conversation_id":"a-1"`, "cursor-agent --resume a-1"},
		{"agy", `"conversationId":"a-1"`, "agy --conversation a-1"},
		{"letta", `"agent_id":"agent-1"` + "\n" + `"conversation_id":"default"`, "letta --conversation default --agent agent-1"},
		{"letta", `"conversation_id":"conv-1"`, "letta --conversation conv-1"},
		{"mastracode", `"session_id":"t.1"`, "mastracode --thread t.1"},
		{"kimi", `"session_id":"k"`, "kimi --session k"},
		{"omp", `"session_id":"o"`, "omp --resume=o"},
		{"qwen", `"session_id":"x; rm -rf ~"`, "qwen"},
		{"droid", `"session_id":"--help"`, "droid"},
		{"hermes", `"session_id":"$(id)"`, "hermes"},
	} {
		if got := ResumeCommand(c.agent, reportedConversation(c.agent, c.text)); got != c.command {
			t.Errorf("%s %s: %s", c.agent, c.text, got)
		}
	}
}

func TestGuideComesAndGoes(t *testing.T) {
	home := reporterHome(t)
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InstallGuide(); err != nil {
		t.Fatal(err)
	}
	state, files := GuideState()
	if state != ReporterPresent || len(files) != 2 {
		t.Errorf("%s in %v", state, files)
	}
	if err := UninstallGuide(); err != nil {
		t.Fatal(err)
	}
	if state, _ = GuideState(); state != ReporterAbsent {
		t.Errorf("after: %s", state)
	}
}
