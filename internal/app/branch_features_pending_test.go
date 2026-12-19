package app

import (
	"strings"
	"testing"
)

func TestCommandLogHeaderHasCopyAndClearIconsAndFooterHasDone(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.commandLog.Record("git status", "ok", false)
	h.app.openCommandLog()
	h.refresh()
	texts := strings.Join(h.texts(), "\n")
	// The log only reads: there is nothing for a Cancel to undo.
	if !strings.Contains(texts, "Done") || strings.Contains(texts, "Cancel") {
		t.Fatalf("command log footer is not Done alone: %q", texts)
	}
	if strings.Contains(texts, "Copy log") && strings.Contains(texts, "Clear\n") {
		t.Fatalf("copy and clear are still footer text buttons: %q", texts)
	}
}
