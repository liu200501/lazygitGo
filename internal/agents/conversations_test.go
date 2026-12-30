package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const otherID = "01a2b66d-7a50-7e00-abb4-a8130f85be6f"

func TestGrokConversation(t *testing.T) {
	home, dir, started := t.TempDir(), t.TempDir(), time.Now().Add(-time.Minute)
	entry := func(id string, pid int, folder string, after time.Duration) map[string]any {
		return map[string]any{"session_id": id, "pid": pid, "cwd": folder, "opened_at": started.Add(after)}
	}
	write := func(entries ...map[string]any) {
		data, _ := json.Marshal(entries)
		if err := os.WriteFile(filepath.Join(home, "active_sessions.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, want string, alone bool) {
		t.Helper()
		if got := grokConversation(home, []int{7, 0}, dir, started, alone); got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	check("no file", "", true)
	write(entry(otherID, 7, dir, 20*time.Second), entry(someID, 7, dir, time.Second), entry(someID, 8, dir, 30*time.Second))
	check("the one opened last", otherID, false)
	write(entry(someID, 7, dir, -time.Hour), entry(someID, 7, t.TempDir(), time.Second), entry("x; ls", 7, dir, time.Second))
	check("those of others", "", true)
	write(entry(someID, 9, dir, time.Second))
	check("another process, alone", someID, true)
	check("another process of two", "", false)
}

func TestPiConversation(t *testing.T) {
	sessions, dir, started := t.TempDir(), t.TempDir(), time.Now().Add(-time.Hour)
	write := func(id, folder string, began, written time.Duration) {
		data, _ := json.Marshal(map[string]any{"type": "session", "id": id, "timestamp": started.Add(began), "cwd": folder})
		file := filepath.Join(sessions, id+".jsonl")
		if err := os.WriteFile(file, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, started.Add(written), started.Add(written)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, want string, alone bool) {
		t.Helper()
		if got := piConversation(sessions, dir, started, alone); got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	write(someID, dir, -time.Hour, -time.Minute)
	check("one from before", "", true)
	write(someID, dir, -time.Hour, time.Minute)
	check("an old one taken up again", someID, true)
	check("which may be the other Pi's", "", false)
	write(otherID, dir, time.Second, 2*time.Minute)
	check("the one written last", otherID, true)
	check("the one that began with it", otherID, false)
	write(otherID, t.TempDir(), time.Second, 2*time.Minute)
	check("another folder's", someID, true)
}

func TestOpenCodeConversation(t *testing.T) {
	data, dir, started := t.TempDir(), t.TempDir(), time.Now().Add(-time.Minute)
	t.Setenv("XDG_DATA_HOME", data)
	if err := os.MkdirAll(filepath.Join(data, "opencode"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "opencode", "opencode.db-wal"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	asked := make(chan string, 10)
	real := listOpenCode
	t.Cleanup(func() { listOpenCode = real })
	listOpenCode = func(_, folder string) ([]openCodeSession, error) {
		asked <- folder
		at := func(after time.Duration) int64 { return started.Add(after).UnixMilli() }
		return []openCodeSession{{"ses_old", dir, at(-time.Hour)}, {"ses_mine", dir, at(2 * time.Second)}, {"ses_first", dir, at(time.Second)}, {"ses_other", data, at(time.Minute)}}, nil
	}
	if got := openCodeConversation("opencode", dir, started, false); got != "" || len(asked) != 0 {
		t.Fatalf("guessed %q of two", got)
	}
	var got string
	for end := time.Now().Add(5 * time.Second); got == "" && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		got = openCodeConversation("opencode", dir, started, true)
	}
	if got != "ses_mine" || len(asked) != 1 || <-asked != dir {
		t.Fatalf("got %q", got)
	}
}

// An app that was not started from a shell may not find the agent by its name.
func TestProgramOutsideThePath(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	t.Setenv("PATH", t.TempDir())
	got := Running{Kind: Kind{ID: "opencode"}, PID: os.Getpid()}.program()
	one, err := os.Stat(got)
	if err != nil {
		t.Fatalf("%q: %v", got, err)
	}
	if two, err := os.Stat(self); err != nil || !os.SameFile(one, two) {
		t.Fatalf("found %q, not %q", got, self)
	}
}
