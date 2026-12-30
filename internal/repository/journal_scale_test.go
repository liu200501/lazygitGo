package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestSafetyJournalScale times the bulk actions of the Changes page, and the
// undo of each, on thousands of changed files with the journal off and full.
// It only measures. LAZYGITAPP_JOURNAL_SCALE is the number of changed files,
// such as 3000, and LAZYGITAPP_JOURNAL_REPO a large repository such as Linux.
// Give it a throwaway copy: every uncommitted change in it is thrown away.
// LAZYGITAPP_JOURNAL_ONLY limits it to the actions whose name contains it.
func TestSafetyJournalScale(t *testing.T) {
	changes, _ := strconv.Atoi(os.Getenv("LAZYGITAPP_JOURNAL_SCALE"))
	dir := os.Getenv("LAZYGITAPP_JOURNAL_REPO")
	if changes == 0 || dir == "" {
		t.Skip("set LAZYGITAPP_JOURNAL_SCALE=3000 and LAZYGITAPP_JOURNAL_REPO to measure")
	}
	previous := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(previous) })
	write := func(name string, body []byte) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	var sources []string
	for _, name := range strings.Fields(gitOutput(t, dir, "ls-files", "drivers/*.c")) {
		sources = append(sources, name)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	round := 0
	defer func() {
		runGit(t, dir, "reset", "-q", "--hard", base)
		runGit(t, dir, "clean", "-fdq")
	}()
	modified := changes * 4 / 5
	prepare := func(staged bool) []File {
		runGit(t, dir, "reset", "-q", "--hard", base)
		runGit(t, dir, "clean", "-fdq")
		round++
		for i := range modified {
			raw, err := os.ReadFile(filepath.Join(dir, sources[i]))
			if err != nil {
				t.Fatal(err)
			}
			write(sources[i], append(raw, fmt.Sprintf("\n/* edit %d */\n", round)...))
		}
		for i := range changes - modified {
			write(fmt.Sprintf("scale-new/d%02d/n%05d.c", i%20, i), []byte(strings.Repeat(fmt.Sprintf("new source line %d %d\n", round, i), 300)))
		}
		if staged {
			runGit(t, dir, "add", "-A")
		}
		// Past the window in which a file's time cannot vouch for its content.
		time.Sleep(fileHashRacyWindow + 100*time.Millisecond)
		state, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// Linux has names that differ only in case, which stay modified on macOS.
		var files []File
		for _, file := range state.Files {
			if strings.HasPrefix(file.Path, "drivers/") || strings.HasPrefix(file.Path, "scale-new/") {
				files = append(files, file)
			}
		}
		if len(files) != changes {
			t.Fatalf("%d changed files, want %d", len(files), changes)
		}
		return files
	}
	for _, action := range []struct {
		name   string
		staged bool
		run    func([]File) error
	}{
		{"stage all", false, func([]File) error { return session.StageAll(ctx) }},
		{"stage files", false, func(files []File) error { return session.StageFiles(ctx, files) }},
		{"unstage files", true, func(files []File) error { return session.UnstageFiles(ctx, files) }},
		{"discard files", false, func(files []File) error { return session.DiscardFiles(ctx, files) }},
		{"discard staged files", true, func(files []File) error { return session.DiscardFiles(ctx, files) }},
		{"stash files", false, func(files []File) error { return session.StashSelectedFiles(ctx, "scale", files, true) }},
		{"stash everything", false, func([]File) error { return session.StashChanges(ctx, "scale", true) }},
		{"pop stash", false, func([]File) error { return session.ApplyStash(ctx, 0, true) }},
		{"commit", true, func([]File) error { return session.Commit(ctx, "scale", "", false) }},
	} {
		if !strings.Contains(action.name, os.Getenv("LAZYGITAPP_JOURNAL_ONLY")) {
			continue
		}
		var took [2]time.Duration
		var undo time.Duration
		for i, level := range []SafetyLevel{SafetyOff, SafetyFull} {
			files := prepare(action.staged)
			if action.name == "pop stash" {
				runGit(t, dir, "stash", "push", "-q", "--include-untracked")
			}
			SetSafetyLevel(level)
			if trace := os.Getenv("LAZYGITAPP_JOURNAL_TRACE"); trace != "" && level == SafetyFull {
				os.Setenv("GIT_TRACE2_EVENT", filepath.Join(trace, strings.ReplaceAll(action.name, " ", "-")+".json"))
			}
			start := time.Now()
			if err := action.run(files); err != nil {
				t.Errorf("%s (level %d): %v", action.name, level, err)
				continue
			}
			took[i] = time.Since(start)
			os.Unsetenv("GIT_TRACE2_EVENT")
			if level == SafetyOff {
				continue
			}
			records, err := session.Operations(ctx)
			if err != nil || len(records) == 0 {
				t.Fatalf("%s: no journal entry (%v)", action.name, err)
			}
			start = time.Now()
			if err := session.UndoOperation(ctx, records[0].ID); err != nil {
				t.Errorf("undo %s: %v", action.name, err)
			}
			undo = time.Since(start)
		}
		t.Logf("%-22s off %8s   full %8s   undo %8s", action.name, took[0].Round(time.Millisecond), took[1].Round(time.Millisecond), undo.Round(time.Millisecond))
	}
}
