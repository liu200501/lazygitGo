package termhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestShellsReportTheirFolder(t *testing.T) {
	store := testStore(t)
	folder := filepath.Join(t.TempDir(), "a b#1 é")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Run("progress", func(t *testing.T) {
		// Through the console, the host and its list, as for a shell no window shows.
		conn, err := store.Open(context.Background(), "root", os.TempDir(), []string{"powershell.exe", "-NoProfile", "-NoExit", "-Command", "[Console]::Write([char]27 + ']9;4;1;-1' + [char]7)"})
		show(t, conn, err)
		until(t, "the progress to be known", func() bool {
			return slices.ContainsFunc(store.List(context.Background()), func(info Info) bool { return info.Progress == "4;1;-1" })
		})
	})
	for _, name := range []string{"pwsh.exe", "powershell.exe", "cmd.exe"} {
		t.Run(name, func(t *testing.T) {
			path, err := exec.LookPath(name)
			if err != nil {
				t.Skip("not installed")
			}
			command, environment := ReportFolder([]string{path}, []string{"PROMPT=mine$G"})
			if name == "cmd.exe" {
				command = append(command, "/k", "set "+environment[0])
			}
			conn, err := store.Open(context.Background(), "root", os.TempDir(), command)
			w := show(t, conn, err)
			at := func(want string) func() bool {
				return func() bool { return strings.EqualFold(filepath.Clean(w.Dir()), filepath.Clean(want)) }
			}
			until(t, name+" to say where it starts", at(os.TempDir()))
			w.Send([]byte("cd \"" + folder + "\"\r"))
			until(t, name+" to say where it went", at(folder))
			if name == "cmd.exe" {
				w.waitFor(t, "mine>")
			} else {
				w.waitFor(t, "PS "+folder[:12])
			}
			// The folder can go only once no shell is in it.
			w.Send([]byte("cd \"" + os.TempDir() + "\"\r"))
			until(t, name+" to leave", at(os.TempDir()))
		})
	}
}
