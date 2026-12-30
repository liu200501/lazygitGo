package container

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A remote current context is remembered with its containers and passed to the
// engine; a local one is left to follow whatever is current.
func TestPlaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	write := func(endpoint string) {
		script := "#!/bin/sh\n" +
			"[ \"$1\" = context ] && { printf 'box\\ttrue\\t" + endpoint + "\\n-x\\tfalse\\ty\\n'; exit 0; }\n" +
			"[ \"$1\" = --context ] && { [ \"$3\" = ps ] && printf 'a\\tfar\\ti\\tUp\\n'; exit 0; }\n" +
			"[ \"$1\" = ps ] && printf 'b\\tnear\\ti\\tUp\\n'; exit 0\n"
		if err := os.WriteFile(filepath.Join(dir, Docker), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, Docker)
	write("ssh://me@server")
	got := places(context.Background(), Docker, path)
	if len(got) != 1 || got[0] != (Place{Engine: Docker, Context: "box", Current: true, Remote: true}) {
		t.Fatalf("places: %+v", got)
	}
	found, err := listCurrent(context.Background(), Docker, path)
	if err != nil || len(found) != 1 || found[0].Name != "far" || found[0].Context != "box" || found[0].Pinned != "box" {
		t.Errorf("a remote current context: %+v, %v", found, err)
	}
	write("unix:///var/run/docker.sock")
	found, err = listCurrent(context.Background(), Docker, path)
	if err != nil || len(found) != 1 || found[0].Name != "near" || found[0].Context != "" || found[0].Pinned != "box" {
		t.Errorf("a local current context: %+v, %v", found, err)
	}
	for address, remote := range map[string]bool{
		"ssh://core@127.0.0.1:49425/run/podman.sock": false,
		"tcp://10.0.0.2:2375":                        true,
		"npipe:////./pipe/docker_engine":             false,
	} {
		if remoteAddress(address) != remote {
			t.Errorf("%s: remote = %v", address, !remote)
		}
	}
}

// Podman's default connection is where its command goes only when it is remote.
func TestPodmanCurrentConnection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in engine is a shell script")
	}
	path := filepath.Join(t.TempDir(), Podman)
	for _, test := range []struct {
		name, goos, remote string
		env                map[string]string
		want               string
	}{
		{"Linux works on the machine itself", "linux", "false", nil, ""},
		{"Linux told to be remote", "linux", "true", nil, "prod"},
		{"a Mac is always remote", "darwin", "false", nil, "prod"},
		{"a connection from the environment", "linux", "true", map[string]string{"CONTAINER_CONNECTION": "lab"}, "lab"},
		{"an address from the environment", "darwin", "true", map[string]string{"CONTAINER_HOST": "ssh://x"}, ""},
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho "+test.remote+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		found := []Place{{Engine: Podman, Context: "prod", Current: true, Remote: true}, {Engine: Podman, Context: "lab", Remote: true}}
		markPodmanCurrent(context.Background(), path, test.goos, func(name string) string { return test.env[name] }, found)
		got := ""
		for _, place := range found {
			if place.Current {
				got += place.Context
			}
		}
		if got != test.want {
			t.Errorf("%s: current is %q, want %q", test.name, got, test.want)
		}
	}
}
