package container

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestValidName(t *testing.T) {
	for _, name := range []string{"web", "my_app-1.dev", "A1"} {
		if !ValidName(name) {
			t.Errorf("%q is a container name", name)
		}
	}
	// A name is an argument of the engine: it must never read as an option.
	for _, name := range []string{"", "-it", "--privileged", ".x", "a b", "a;b", "a/b", "a\n"} {
		if ValidName(name) {
			t.Errorf("%q was taken for a container name", name)
		}
	}
}

func TestListReadsBothCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
ps) printf 'a1\tweb\tgolang:1\tUp 2 hours\nb2\t-bad\tx\ty\nc3\tdb\tpostgres\tUp 1 day (Paused)\n' ;;
inspect) printf '/web\t/src/app\ndb\t\n' ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, Podman), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	found, err := list(context.Background(), Podman, filepath.Join(dir, Podman), "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Container{
		{ID: "a1", Engine: Podman, Name: "web", Image: "golang:1", Status: "Up 2 hours", Workdir: "/src/app"},
		{ID: "c3", Paused: true, Engine: Podman, Name: "db", Image: "postgres", Status: "Up 1 day (Paused)"},
	}
	if len(found) != len(want) || found[0] != want[0] || found[1] != want[1] {
		t.Errorf("listed %+v", found)
	}
}

// An engine that does not work is not mentioned while the other does.
func TestListSpeaksOfAFailingEngineOnlyWhenNoneWorks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engines are shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	write := func(engine, script string) {
		if err := os.WriteFile(filepath.Join(dir, engine), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(Podman, "echo 'Cannot connect to Podman' >&2; exit 125")
	write(Docker, `[ "$1" = ps ] && printf 'a1\tweb\tgolang:1\tUp\n'; exit 0`)
	if found, err := List(context.Background()); err != nil || len(found) != 1 || found[0].Engine != Docker {
		t.Errorf("one engine works: %+v, %v", found, err)
	}
	write(Docker, "exit 0")
	if found, err := List(context.Background()); err != nil || len(found) != 0 {
		t.Errorf("one engine works and runs nothing: %+v, %v", found, err)
	}
	write(Docker, "echo 'Cannot connect to the Docker daemon' >&2; exit 1")
	if _, err := List(context.Background()); err == nil {
		t.Error("neither engine works, and nothing says why")
	}
}

// Two containers of one name and image are two; one that both commands reach
// is one.
func TestListTellsContainersApartByID(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engines are shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	write := func(engine, id string) {
		script := "#!/bin/sh\n[ \"$1\" = ps ] && printf '" + id + "\\tweb\\tgolang:1\\tUp\\n'; exit 0\n"
		if err := os.WriteFile(filepath.Join(dir, engine), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(Docker, "a1")
	write(Podman, "b2")
	if found, err := List(context.Background()); err != nil || len(found) != 2 {
		t.Errorf("each engine's own: %+v, %v", found, err)
	}
	write(Podman, "a1")
	if found, err := List(context.Background()); err != nil || len(found) != 1 {
		t.Errorf("one seen twice: %+v, %v", found, err)
	}
}

// A container that ends between the two commands costs the others nothing.
func TestListKeepsFoldersWhenOneContainerIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	path := filepath.Join(t.TempDir(), Docker)
	script := `#!/bin/sh
case "$1" in
ps) printf 'a\tweb\ti\tUp\nb\tgone\ti\tUp\n' ;;
inspect) printf '/web\t/src\n'; echo 'No such container: gone' >&2; exit 1 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := list(context.Background(), Docker, path, "")
	if err != nil || len(found) != 2 || found[0].Workdir != "/src" || found[1].Workdir != "" {
		t.Errorf("listed %+v, %v", found, err)
	}
}

// What an engine's command started may hold its output open after it: neither a
// timeout nor a good answer waits for that.
func TestRunDoesNotWaitForWhatTheCommandStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	path := filepath.Join(t.TempDir(), Docker)
	for script, timeout := range map[string]time.Duration{
		"/bin/sleep 20; echo late": 200 * time.Millisecond,
		"/bin/sleep 20 & echo ok":  time.Minute,
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		start := time.Now()
		output, err := run(ctx, Docker, path, nil, "ps")
		cancel()
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: took %v", script, took)
		}
		if answered := timeout == time.Minute; answered != (err == nil) || answered && output != "ok\n" {
			t.Errorf("%s: %q, %v", script, output, err)
		}
	}
}
