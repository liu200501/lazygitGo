package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestJJHunkActionsTakePartOfAFile(t *testing.T) {
	const before = "one\n2\n3\n4\n5\n6\n7\n8\n9\nten\n"
	const after = "ONE\n2\n3\n4\n5\n6\n7\n8\n9\nTEN\n"
	// The patch of the first of the two hunks only.
	const first = "--- a/f.txt\n+++ b/f.txt\n@@ -1,4 +1,4 @@\n-one\n+ONE\n 2\n 3\n 4\n"
	for _, test := range []struct {
		name          string
		kind          JJActionKind
		parent, child string
	}{
		{"squash", JJHunkSquash, "ONE\n2\n3\n4\n5\n6\n7\n8\n9\nten\n", after},
		{"split", JJHunkSplit, "ONE\n2\n3\n4\n5\n6\n7\n8\n9\nten\n", after},
		{"discard", JJHunkDiscard, before, "one\n2\n3\n4\n5\n6\n7\n8\n9\nTEN\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := newJJRepository(t)
			writeFile(t, filepath.Join(dir, "f.txt"), before)
			writeFile(t, filepath.Join(dir, "other.txt"), "o\n")
			runJJ(t, dir, "commit", "-m", "base")
			writeFile(t, filepath.Join(dir, "f.txt"), after)
			writeFile(t, filepath.Join(dir, "other.txt"), "changed\n")
			runJJ(t, dir, "describe", "-m", "work")
			session := openJJ(t, dir, true)
			ctx := context.Background()
			apply := func(action JJAction) {
				t.Helper()
				current, err := session.Snapshot(ctx)
				if err != nil {
					t.Fatal(err)
				}
				action.Target = current.HeadHash
				if err := session.(JJActionSession).ApplyJJAction(current.ReadContext(ctx), action); err != nil {
					t.Fatal(err)
				}
			}
			apply(JJAction{Kind: test.kind, Paths: []string{"f.txt"}, Patch: first, Description: "piece"})
			// A split leaves the chosen part in the first of the two changes.
			if got := jjFile(t, dir, "@-", "f.txt"); got != test.parent {
				t.Errorf("parent f.txt = %q, want %q", got, test.parent)
			}
			if got := jjFile(t, dir, "@", "f.txt"); got != test.child {
				t.Errorf("working copy f.txt = %q, want %q", got, test.child)
			}
			if got := jjFile(t, dir, "@", "other.txt"); got != "changed\n" {
				t.Errorf("another file was touched: %q", got)
			}
			if test.kind == JJHunkSplit {
				if got := jjFile(t, dir, "@-", "other.txt"); got != "o\n" {
					t.Errorf("split took another file: %q", got)
				}
			}
			disk, err := os.ReadFile(filepath.Join(dir, "f.txt"))
			if err != nil || string(disk) != test.child {
				t.Errorf("disk = %q, %v", disk, err)
			}
		})
	}
}

// Whole files that the change adds or removes move without a patch.
func TestJJHunkActionsTakeWholeFiles(t *testing.T) {
	dir := newJJRepository(t)
	writeFile(t, filepath.Join(dir, "gone.txt"), "g\n")
	runJJ(t, dir, "commit", "-m", "base")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "sub dir", "added.txt"), "a\n")
	session := openJJ(t, dir, true)
	ctx := context.Background()
	apply := func(kind JJActionKind, path string) {
		t.Helper()
		current, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		err = session.(JJActionSession).ApplyJJAction(current.ReadContext(ctx),
			JJAction{Kind: kind, Target: current.HeadHash, Paths: []string{path}, Whole: true})
		if err != nil {
			t.Fatal(err)
		}
	}
	apply(JJHunkSquash, "sub dir/added.txt")
	if got := jjFile(t, dir, "@-", "sub dir/added.txt"); got != "a\n" {
		t.Errorf("the added file did not move: %q", got)
	}
	apply(JJHunkDiscard, "gone.txt")
	if data, err := os.ReadFile(filepath.Join(dir, "gone.txt")); err != nil || string(data) != "g\n" {
		t.Errorf("the removed file did not come back: %q, %v", data, err)
	}
}

func jjFile(t *testing.T, dir, revision, path string) string {
	t.Helper()
	command := exec.Command("jj", "file", "show", "-r", revision, "root-file:"+strconv.Quote(path))
	command.Dir = dir
	output, err := command.Output()
	if err != nil {
		return "missing: " + strings.TrimSpace(err.Error())
	}
	return string(output)
}

func TestJJTrackAndParallelize(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", "secret.env\n")
	write("secret.env", "k=1\n")
	runJJ(t, dir, "commit", "-m", "alpha")
	write("two.txt", "2\n")
	runJJ(t, dir, "commit", "-m", "beta")
	apply := func(action JJAction) {
		t.Helper()
		snapshot, err := s.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyJJAction(snapshot.ReadContext(context.Background()), action); err != nil {
			t.Fatal(err)
		}
	}
	read := func(args ...string) string {
		t.Helper()
		command := exec.Command("jj", args...)
		command.Dir = dir
		output, err := command.Output()
		if err != nil {
			t.Fatalf("jj %v: %v", args, err)
		}
		return string(output)
	}
	apply(JJAction{Kind: JJTrack, Paths: []string{"secret.env"}})
	if files := read("file", "list"); !strings.Contains(files, "secret.env") {
		t.Fatalf("tracked files = %q", files)
	}
	commit := func(subject string) string {
		return strings.TrimSpace(read("log", "--no-graph", "-r", "subject(exact:"+jjQuote(subject)+")", "-T", "self.commit_id()"))
	}
	apply(JJAction{Kind: JJParallelize, Revisions: []string{commit("alpha"), commit("beta")}})
	parents := read("log", "--no-graph", "-r", "@-", "-T", `description.first_line() ++ ";"`)
	if parents != "alpha;beta;" && parents != "beta;alpha;" {
		t.Fatalf("parents after parallelize = %q", parents)
	}
}
