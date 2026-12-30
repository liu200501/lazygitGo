package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLanguageServerStderrHelper(t *testing.T) {
	if os.Getenv("LZG_STDERR_HELPER") != "1" {
		return
	}
	for range 500 {
		fmt.Fprintln(os.Stderr, "info: tool is unavailable for the active toolchain")
	}
	fmt.Fprintln(os.Stderr, "error: infinite recursion detected")
	os.Exit(1)
}

func TestLanguageServerStartFailureSaysWhatStderrSaid(t *testing.T) {
	_, err := connectStdioLanguageServer(languageServerLaunch{
		Program:           os.Args[0],
		Arguments:         []string{"-test.run=^TestLanguageServerStderrHelper$"},
		Env:               []string{"LZG_STDERR_HELPER=1"},
		Root:              t.TempDir(),
		InitializeTimeout: 20 * time.Second,
	})
	if err == nil {
		t.Fatal("a server that exits started")
	}
	for _, want := range []string{"unavailable for the active toolchain", "infinite recursion detected"} {
		if strings.Count(err.Error(), want) != 1 {
			t.Fatalf("error should say %q once: %v", want, err)
		}
	}
}
