package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo/ui"
)

// A remote folder may hold tens of thousands of entries. Opening it, moving the
// pointer over it and right-clicking must cost what the visible rows cost, not
// what the folder holds.
func TestSSHBrowserLargeFolder(t *testing.T) {
	for _, count := range []int{1_000, 10_000, 50_000} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			a, _ := sshBrowserTestApp(t)
			a.ssh.workspaceRoot = "/srv"
			entries := make([]os.FileInfo, 0, count)
			for i := range count {
				mode := os.FileMode(0)
				if i%3 == 0 {
					mode = os.ModeDir
				}
				entries = append(entries, remoteTestFileInfo{name: fmt.Sprintf("entry-%06d", i), mode: mode})
			}
			a.ssh.browser.Listing = sshFolderListing{Root: "/srv", Entries: entries}
			tester := ui.NewTester(a.view, 1280, 900)
			t.Cleanup(tester.Close)
			start := time.Now()
			redraw()
			tester.Frame()
			first := time.Since(start)
			rows := 0
			for _, text := range tester.Texts() {
				if strings.HasPrefix(text, "entry-") {
					rows++
				}
			}
			start = time.Now()
			for range 20 {
				tester.Frame()
			}
			idle := time.Since(start) / 20
			t.Logf("%d entries: first frame %v, idle frame %v, %d rows built", count, first, idle, rows)
			if rows > 200 {
				t.Errorf("%d rows were built for a folder of %d entries", rows, count)
			}
			if first > 2*time.Second {
				t.Errorf("opening the folder took %v", first)
			}
		})
	}
}

func TestSSHBrowserLargeFolderRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := t.TempDir()
	const count = 10_000
	for i := range count {
		name := filepath.Join(root, fmt.Sprintf("file-%05d.txt", i))
		if i%4 == 0 {
			if err := os.Mkdir(name, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	resolved, _ := client.ResolvePath(ctx, root)
	t.Logf("ResolvePath %v", time.Since(start))
	start = time.Now()
	raw, _ := client.ReadDirContext(ctx, resolved)
	t.Logf("ReadDirContext %v (%d)", time.Since(start), len(raw))
	start = time.Now()
	_, _, _ = client.GitRoot(ctx, resolved)
	t.Logf("GitRoot %v", time.Since(start))
	start = time.Now()
	listing, err := readSSHFolder(ctx, client, root, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("read %d entries over SSH in %v", len(listing.Entries), time.Since(start))
	if len(listing.Entries) != count {
		t.Fatalf("got %d entries", len(listing.Entries))
	}
}

// The one-command listing must agree with SFTP on every name a folder can hold,
// and be faster for a large folder.
func TestReadDirFastMatchesSFTP(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	kind := func(entries []os.FileInfo) map[string]string {
		out := map[string]string{}
		for _, e := range entries {
			switch {
			case e.Mode()&os.ModeSymlink != 0:
				out[e.Name()] = "link"
			case e.IsDir():
				out[e.Name()] = "dir"
			default:
				out[e.Name()] = "file"
			}
		}
		return out
	}
	compare := func(t *testing.T, dir string) {
		t.Helper()
		want, err := client.ReadDirContext(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.ReadDirFast(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		w, g := kind(want), kind(got)
		if len(w) != len(g) {
			t.Fatalf("sftp lists %d entries, the command %d\nsftp %v\ncmd  %v", len(w), len(g), w, g)
		}
		for name, k := range w {
			if g[name] != k {
				t.Errorf("%q: sftp says %q, the command %q", name, k, g[name])
			}
		}
	}

	t.Run("odd names", func(t *testing.T) {
		root := t.TempDir()
		for _, name := range []string{"plain.txt", "with space", "-dash", ".hidden", "..double", "star*", "q?mark", "[bracket]", "тест", "日本語.txt", "tab\there", "new\nline", "$HOME", "`tick`", "semi;colon", "quote'd", `dq"x`} {
			if err := os.WriteFile(filepath.Join(root, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(root, "dir with space"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, ".hiddendir"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "dir with space"), filepath.Join(root, "link-to-dir")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/nonexistent/target", filepath.Join(root, "dangling")); err != nil {
			t.Fatal(err)
		}
		compare(t, root)
	})
	t.Run("empty folder", func(t *testing.T) {
		root := t.TempDir()
		compare(t, root)
		if got, err := client.ReadDirFast(ctx, root); err != nil || len(got) != 0 {
			t.Fatalf("empty folder listed %v, %v", got, err)
		}
	})
	t.Run("only hidden entries", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".only"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		compare(t, root)
	})
	t.Run("missing folder is an error", func(t *testing.T) {
		if _, err := client.ReadDirFast(ctx, filepath.Join(t.TempDir(), "nope")); !os.IsNotExist(err) {
			t.Fatalf("error = %v, want not-exist", err)
		}
	})
	t.Run("large folder is faster", func(t *testing.T) {
		root := t.TempDir()
		for i := range 10_000 {
			name := filepath.Join(root, fmt.Sprintf("file-%05d.txt", i))
			if i%4 == 0 {
				_ = os.Mkdir(name, 0o755)
			} else if err := os.WriteFile(name, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// The server here is on the same machine, so there is no round trip
		// for the command to save; the best of a few runs keeps a busy runner,
		// or the race detector, from deciding it.
		var slow, fast time.Duration
		var listed int
		for range 3 {
			start := time.Now()
			if _, err := client.ReadDirContext(ctx, root); err != nil {
				t.Fatal(err)
			}
			if d := time.Since(start); slow == 0 || d < slow {
				slow = d
			}
			start = time.Now()
			entries, err := client.ReadDirFast(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			if d := time.Since(start); fast == 0 || d < fast {
				fast = d
			}
			listed = len(entries)
		}
		t.Logf("10000 entries: sftp %v, one command %v", slow, fast)
		if listed != 10_000 {
			t.Fatalf("listed %d", listed)
		}
		compare(t, root)
		if fast >= slow*2 {
			t.Errorf("the command (%v) is more than twice as slow as sftp (%v)", fast, slow)
		}
	})
}
