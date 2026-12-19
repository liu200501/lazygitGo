package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBisectRun(t *testing.T) {
	for _, mode := range []string{"finish", "cancel", "changed", "stale", "switch", "skip"} {
		t.Run(mode, func(t *testing.T) {
			dir, session := newHistoryEditingSession(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			for i := 0; i < 9; i++ {
				writeHistoryCommit(t, dir, "num", fmt.Sprint(i), fmt.Sprintf("revision %d", i))
			}
			want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD~2"))
			if err := session.BisectStart(ctx, "HEAD", "HEAD~8"); err != nil {
				t.Fatal(err)
			}
			s := session.(*gitSession)
			before, err := s.BisectState(ctx)
			if err != nil {
				t.Fatal(err)
			}
			expected := before.Current
			if mode == "stale" {
				expected = "outdated"
			}
			steps := 0
			done, err := s.BisectRun(ctx, expected, func(ctx context.Context, hash string) (string, error) {
				steps++
				if steps > 10 || hash != strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")) {
					t.Fatalf("wrong candidate %q at step %d", hash, steps)
				}
				switch mode {
				case "stale":
					t.Fatal("ran a stale candidate")
				case "switch":
					gitOutput(t, dir, "checkout", "-qb", "other")
				case "changed":
					if err := os.WriteFile(filepath.Join(dir, "num"), []byte("edited"), 0600); err != nil {
						t.Fatal(err)
					}
				case "cancel":
					cancel()
				case "skip":
					if steps == 1 {
						return "skip", nil
					}
				}
				data, err := os.ReadFile(filepath.Join(dir, "num"))
				if err != nil {
					t.Fatal(err)
				}
				if string(data) >= "6" {
					return "bad", nil
				}
				return "good", nil
			})
			after, readErr := s.BisectState(context.Background())
			if readErr != nil || !after.Active {
				t.Fatalf("lost bisect: %v %v", after, readErr)
			}
			if mode == "finish" || mode == "skip" {
				if err != nil || done != want || steps < 2 {
					t.Fatalf("got %q after %d, want %q: %v", done, steps, want, err)
				}
				return
			}
			wantedErr := map[string]error{"cancel": context.Canceled, "changed": ErrBisectDirty, "stale": ErrBisectMoved, "switch": ErrBisectMoved}[mode]
			if !errors.Is(err, wantedErr) || done != "" || after.Current != before.Current || after.Done != "" {
				t.Fatalf("unexpected result: %s, %v, %+v", done, err, after)
			}
		})
	}
}
