package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

func TestAutoSaveIsOnByDefaultAndOlderSettingsGetIt(t *testing.T) {
	if got := defaultSettings(); got.AutoSaveDelay != defaultAutoSaveDelay || !got.AutoSaveConfigured {
		t.Fatalf("defaults: delay=%d configured=%v", got.AutoSaveDelay, got.AutoSaveConfigured)
	}
	older := normalizeSettings(appSettings{})
	if older.AutoSaveDelay != defaultAutoSaveDelay {
		t.Fatalf("settings from before auto-save have delay %d, want %d", older.AutoSaveDelay, defaultAutoSaveDelay)
	}
	off := normalizeSettings(appSettings{AutoSaveConfigured: true, AutoSaveDelay: 0})
	if off.AutoSaveDelay != 0 {
		t.Fatalf("a user's off switch became %d", off.AutoSaveDelay)
	}
	if bad := normalizeSettings(appSettings{AutoSaveConfigured: true, AutoSaveDelay: 99999}); bad.AutoSaveDelay != defaultAutoSaveDelay {
		t.Fatalf("an out-of-range delay became %d", bad.AutoSaveDelay)
	}
}

func autoSaveTestApp(t *testing.T, delay int) (*harness, string, *[]func(), *[]time.Duration) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		".editorconfig": "[*]\ntrim_trailing_whitespace = true\ninsert_final_newline = true\n",
		"a.txt":         "one\n",
	})
	h.app.settings.AutoSaveDelay, h.app.settings.AutoSaveConfigured = delay, true
	var timers []func()
	var delays []time.Duration
	original := scheduleCodeAutoSave
	scheduleCodeAutoSave = func(d time.Duration, run func()) { timers = append(timers, run); delays = append(delays, d) }
	t.Cleanup(func() { scheduleCodeAutoSave = original })
	return h, root, &timers, &delays
}

func TestAutoSaveWritesAChangedFileAfterTheDelay(t *testing.T) {
	h, root, timers, delays := autoSaveTestApp(t, 2)
	document := openRealCodeDocument(t, h, "a.txt")
	h.app.syncCodeAutoSave()
	if len(*timers) != 0 {
		t.Fatal("an unchanged file scheduled a save")
	}
	document.state.Buffer.Edit(editor.Edit{Start: 3, End: 3, Text: "  "})
	h.app.syncCodeAutoSave()
	h.app.syncCodeAutoSave()
	if len(*timers) != 1 || (*delays)[0] != 2*time.Second {
		t.Fatalf("scheduled %d saves with delays %v, want one in 2s", len(*timers), *delays)
	}
	(*timers)[0]()
	h.waitFor(t, "the auto-save", func() bool { return !document.state.Buffer.Modified() })
	data, _ := os.ReadFile(filepath.Join(root, "a.txt"))
	// Trailing white space waits for a save the user asks for: the caret may
	// be right behind it.
	if string(data) != "one  \n" {
		t.Fatalf("auto-save wrote %q, want %q", data, "one  \n")
	}
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "x"})
	h.app.saveCodeDocument(document)
	data, _ = os.ReadFile(filepath.Join(root, "a.txt"))
	if string(data) != "xone\n" {
		t.Fatalf("a save the user asked for wrote %q, want %q", data, "xone\n")
	}
}

func TestAutoSaveWaitsOutFurtherTyping(t *testing.T) {
	h, root, timers, _ := autoSaveTestApp(t, 3)
	document := openRealCodeDocument(t, h, "a.txt")
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "a"})
	h.app.syncCodeAutoSave()
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "b"})
	h.app.syncCodeAutoSave()
	if len(*timers) != 2 {
		t.Fatalf("scheduled %d saves, want one per edit", len(*timers))
	}
	(*timers)[0]() // the first timer finds newer text and leaves it to the second
	h.refresh()
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "one\n" {
		t.Fatalf("saved %q while typing continued", data)
	}
	(*timers)[1]()
	h.waitFor(t, "the auto-save", func() bool { return !document.state.Buffer.Modified() })
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "baone\n" {
		t.Fatalf("saved %q, want %q", data, "baone\n")
	}
}

func TestAutoSaveCanBeTurnedOff(t *testing.T) {
	h, root, timers, _ := autoSaveTestApp(t, 0)
	document := openRealCodeDocument(t, h, "a.txt")
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "a"})
	h.app.syncCodeAutoSave()
	if len(*timers) != 0 {
		t.Fatal("auto-save scheduled a save while off")
	}
	// A save already waiting when the switch is turned off does nothing.
	h.app.settings.AutoSaveDelay = 3
	h.app.syncCodeAutoSave()
	h.app.settings.AutoSaveDelay = 0
	(*timers)[0]()
	h.refresh()
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "one\n" || !document.state.Buffer.Modified() {
		t.Fatalf("auto-save wrote %q after it was turned off", data)
	}
}
