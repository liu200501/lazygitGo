package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestWSLURIRewrite(t *testing.T) {
	in := `{"id":9007199254740993,"uri":"file:////wsl.localhost/U/a b","changes":{"file:////wsl.localhost/U/c":[]},"text":"file:////wsl.localhost/U/d"}`
	got := string(rewriteURIs([]byte(in), "file:////wsl.localhost/U/", "file:///"))
	want := `{"changes":{"file:///c":[]},"id":9007199254740993,"text":"file:////wsl.localhost/U/d","uri":"file:///a b"}`
	if got != want {
		t.Fatal(got)
	}
}

// fakeServer answers every request with the parameters it got.
const fakeServer = `
import sys, json
while True:
    n = 0
    while True:
        line = sys.stdin.buffer.readline()
        if not line: sys.exit()
        if line == b"\r\n": break
        if line.lower().startswith(b"content-length:"): n = int(line.split(b":")[1])
    m = json.loads(sys.stdin.buffer.read(n))
    if "id" in m:
        result = {"capabilities": {}} if m["method"] == "initialize" else m["params"]
        body = json.dumps({"jsonrpc": "2.0", "id": m["id"], "result": result}).encode()
        sys.stdout.buffer.write(b"Content-Length: %d\r\n\r\n" % len(body) + body)
        sys.stdout.flush()
`

func TestWSLTools(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	_, dir, _ := repository.WSLLocation(root)
	connection, err := connectStdioLanguageServer(languageServerLaunch{Program: "python3", Arguments: []string{"-c", fakeServer}, Root: root, InitializeTimeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	server := connection.(*stdioLanguageServer)
	defer server.Close()
	uri := languageServerFileURI(root + `\a b.go`)
	raw, err := server.request("probe", map[string]any{"uri": uri}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var back struct{ URI string }
	if err := json.Unmarshal(raw, &back); err != nil || back.URI != uri {
		t.Fatalf("%s %v", raw, err)
	}
	// The server itself saw the Linux address.
	raw, err = server.request("probe", map[string]any{"seen": uri, "uri": uri}, 10*time.Second)
	if err != nil || !strings.Contains(string(raw), uri) {
		t.Fatalf("%s %v", raw, err)
	}
	out, err := runCodeFormatterCommand("sh -c 'pwd; cat; echo \"$0\"' {{file}}", root+`\a`, root, "text\n")
	if err != nil || out != dir+"\ntext\n"+dir+"/a\n" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestWSLCopyKeepsMode(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := repository.WSLLocation(root)
	in := func(line string) string {
		out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { in("rm -f copy-source copy-target") })
	in("touch copy-source && chmod 755 copy-source")
	if err := copyLocalTransferEntry(filepath.Join(root, "copy-source"), filepath.Join(root, "copy-target")); err != nil {
		t.Fatal(err)
	}
	if got := in("stat -c %a copy-target"); got != "755" {
		t.Fatal(got)
	}
}

func TestWSLCopyKeepsLinks(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := repository.WSLLocation(root)
	in := func(line string) string {
		out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { in("rm -rf copy-links copy-links-2 copy-link-3") })
	in("mkdir -p copy-links/sub && cd copy-links && echo hi >sub/f && ln -s sub/f file && ln -s sub folder && ln -s nowhere broken")
	if err := copyLocalTransferEntry(filepath.Join(root, "copy-links"), filepath.Join(root, "copy-links-2")); err != nil {
		t.Fatal(err)
	}
	if got := in("cd copy-links-2 && readlink file folder broken"); got != "sub/f\nsub\nnowhere" {
		t.Fatal(got)
	}
	// A link given by itself, as a drop does.
	if err := copyLocalTransferEntry(filepath.Join(root, "copy-links", "folder"), filepath.Join(root, "copy-link-3")); err != nil {
		t.Fatal(err)
	}
	if got := in("readlink copy-link-3"); got != "sub" {
		t.Fatal(got)
	}
	if err := copyLocalTransferEntry(filepath.Join(root, "copy-links", "file"), filepath.Join(t.TempDir(), "file")); err == nil {
		t.Fatal("a WSL link was copied out of WSL")
	}
	// A cancelled copy is removed this way.
	if err := repository.RemoveAll(filepath.Join(root, "copy-links-2")); err != nil {
		t.Fatal(err)
	}
	if got := in("ls copy-links/sub; test -e copy-links-2 || echo gone"); got != "f\ngone" {
		t.Fatal(got)
	}
}
