package app

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit/textencoding"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

type sshProviderSession struct {
	repository.Session
	client *sshworkspace.Client
}

func (s sshProviderSession) SSHClient() *sshworkspace.Client { return s.client }

func TestRemoteWorkspaceClientDispatchIsScopedToRemoteSessions(t *testing.T) {
	client, err := remoteWorkspaceClientFor(sshProviderSession{}, false)
	if err != nil || client != nil {
		t.Fatalf("local dispatch returned client=%v err=%v", client, err)
	}
	if _, err := remoteWorkspaceClientFor(nil, true); err == nil {
		t.Fatal("remote session without SSHClient was accepted")
	}
	sshClient := &sshworkspace.Client{}
	client, err = remoteWorkspaceClientFor(sshProviderSession{client: sshClient}, true)
	if err != nil || client != sshClient {
		t.Fatalf("remote dispatch did not retain the actual client: %v %v", client, err)
	}
}

func TestRemoteWorkspacePathsAndTerminalLinksStayPOSIX(t *testing.T) {
	got, err := remoteWorkspacePath("/srv/work/repo", "dir/file with space.txt")
	if err != nil || got != "/srv/work/repo/dir/file with space.txt" {
		t.Fatalf("remoteWorkspacePath = %q, %v", got, err)
	}
	for _, name := range []string{"", "../outside", "/tmp/outside", `C:\outside`, ".git/config"} {
		if _, err := remoteWorkspacePath("/srv/work/repo", name); err == nil {
			t.Errorf("unsafe remote path %q accepted", name)
		}
	}
	if _, err := remoteWorkspacePath(`C:\work\repo`, "main.go"); err == nil {
		t.Fatal("local Windows root accepted as a remote POSIX root")
	}
	for _, test := range []struct {
		link, want string
		line       int
	}{
		{"dir/main.go:12:4", "dir/main.go", 12},
		{"/srv/work/repo/README.md#L7", "README.md", 7},
		{"./README.md", "README.md", 0},
	} {
		name, line, ok := remoteTerminalFileLink("/srv/work/repo", "", test.link)
		if !ok || name != test.want || line != test.line {
			t.Errorf("remoteTerminalFileLink(%q) = %q, %d, %v; want %q, %d", test.link, name, line, ok, test.want, test.line)
		}
	}
	for _, link := range []string{"/outside/main.go:3", "../outside.go", "https://example.test/a.go"} {
		if _, _, ok := remoteTerminalFileLink("/srv/work/repo", "", link); ok {
			t.Errorf("unsafe or external terminal link %q accepted", link)
		}
	}
}

func TestRemoteTerminalLinksFollowTheShellsDirectory(t *testing.T) {
	for _, test := range []struct{ cwd, link, want string }{
		{"/srv/repo/web", "src/a.ts:3", "web/src/a.ts"},
		{"/srv/repo/web", "../go.mod", "go.mod"},
		{"/srv/repo/web", "/srv/repo/go.mod", "go.mod"},
		{"/tmp", "a.ts", ""},
	} {
		name, _, ok := remoteTerminalFileLink("/srv/repo", test.cwd, test.link)
		if name != test.want || ok != (test.want != "") {
			t.Errorf("%q in %q = %q, %v; want %q", test.link, test.cwd, name, ok, test.want)
		}
	}
}

func TestRemoteWorkingFileUsesLstatAndRejectsStaleWrites(t *testing.T) {
	client := newRemoteTestClient()
	name := "/srv/repo/link.txt"
	client.infos[name] = remoteTestFileInfo{name: name, mode: os.ModeSymlink | 0o777, size: 4}
	client.contents[name] = []byte("data")
	if _, _, err := readRemoteWorkingFile(client, "/srv/repo", "link.txt"); err == nil {
		t.Fatal("symbolic link was opened for editing")
	}
	if client.readFileCalls != 0 {
		t.Fatal("symbolic link target was read")
	}

	name = "/srv/repo/note.txt"
	client.infos[name] = remoteTestRegular(name, "old", 1)
	client.contents[name] = []byte("old")
	_, stamp, err := readRemoteWorkingFile(client, "/srv/repo", "note.txt")
	if err != nil {
		t.Fatal(err)
	}
	client.infos[name] = remoteTestRegular(name, "remote", 2)
	client.contents[name] = []byte("remote")
	if _, err := writeRemoteWorkingFile(client, "/srv/repo", "note.txt", []byte("local"), stamp, true); !errors.Is(err, errRemoteFileModified) {
		t.Fatalf("stale save error = %v", err)
	}
	if len(client.atomicWrites) != 0 {
		t.Fatal("stale save reached atomic replacement")
	}
}

func TestRemoteWriteCoordinatorRejectsRetiredPhysicalWrite(t *testing.T) {
	client := newRemoteTestClient()
	filename := "/srv/repo/note.txt"
	client.infos[filename] = remoteTestRegular(filename, "original", 1)
	client.contents[filename] = []byte("original")
	stamp := stampRemoteFile(client.infos[filename])
	coordinator := remoteWriteCoordinator{}
	oldPermit := coordinator.begin(client, "/srv/repo", "note.txt")
	newPermit := coordinator.begin(client, "/srv/repo", "note.txt")
	if _, err := coordinator.write(oldPermit, client, "/srv/repo", "note.txt", []byte("old"), stamp, true); !errors.Is(err, errRemoteSaveSuperseded) {
		t.Fatalf("retired write error = %v", err)
	}
	if len(client.atomicWrites) != 0 {
		t.Fatal("retired request reached WriteFileAtomic")
	}
	if _, err := coordinator.write(newPermit, client, "/srv/repo", "note.txt", []byte("new"), stamp, true); err != nil {
		t.Fatalf("newest write failed: %v", err)
	}
	if got := string(client.contents[filename]); got != "new" {
		t.Fatalf("newest remote contents = %q", got)
	}
	coordinator.mu.Lock()
	remaining := len(coordinator.gates)
	coordinator.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("completed writes retained %d coordination entries", remaining)
	}
}

func TestRemoteWriteCoordinatorLatestSaveInheritsLastSuccessfulStamp(t *testing.T) {
	client := newRemoteTestClient()
	filename := "/srv/repo/note.txt"
	client.infos[filename] = remoteTestRegular(filename, "original", 1)
	client.contents[filename] = []byte("original")
	started := make(chan struct{})
	release := make(chan struct{})
	client.writeFile = func(_ string, data []byte, _ os.FileMode) error {
		if string(data) == "one" {
			close(started)
			<-release
		}
		return nil
	}
	coordinator := remoteWriteCoordinator{}
	stamp := stampRemoteFile(client.infos[filename])
	first := coordinator.begin(client, "/srv/repo", "note.txt")
	firstResult := make(chan error, 1)
	go func() {
		_, err := coordinator.write(first, client, "/srv/repo", "note.txt", []byte("one"), stamp, true)
		firstResult <- err
	}()
	<-started
	middle := coordinator.begin(client, "/srv/repo", "note.txt")
	latest := coordinator.begin(client, "/srv/repo", "note.txt")
	close(release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first physical save failed: %v", err)
	}
	if _, err := coordinator.write(middle, client, "/srv/repo", "note.txt", []byte("retired"), stamp, true); !errors.Is(err, errRemoteSaveSuperseded) {
		t.Fatalf("intermediate save error = %v", err)
	}
	if _, err := coordinator.write(latest, client, "/srv/repo", "note.txt", []byte("three"), stamp, true); err != nil {
		t.Fatalf("latest save did not inherit the last successful stamp: %v", err)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.atomicWrites) != 2 || string(client.atomicWrites[0]) != "one" || string(client.atomicWrites[1]) != "three" {
		t.Fatalf("physical writes = %q, want one then three", client.atomicWrites)
	}
	if got := string(client.contents[filename]); got != "three" {
		t.Fatalf("latest remote contents = %q", got)
	}
}

// The host only says what its files are and sends them. A fetched file is not
// sent again until it changes, and a host without tar is read file by file.
func TestRemoteSearchFetchesAndMatchesHere(t *testing.T) {
	const root = "/srv/repo"
	client := newRemoteTestClient()
	stamps := map[string]int{}
	write := func(name, content string) {
		client.infos[root+"/"+name] = remoteTestRegular(root+"/"+name, content, 1)
		client.contents[root+"/"+name] = []byte(content)
		stamps[name]++
	}
	write("z.go", "package main\r\n// needle needle\r\n")
	write("a.go", "a needle\n")
	write("gbk.txt", encodeText(t, "修复 needle\n", textencoding.GB18030))
	write("link.go", "a linked needle\n")
	write("blob", "needle\x00")
	var sent []string
	hasTar := true
	client.runStreaming = func(_ context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
		if name != "sh" || len(args) != 2 || options.Dir != root {
			t.Fatalf("command %q %q in %q", name, args, options.Dir)
		}
		input, _ := io.ReadAll(options.Stdin)
		names := strings.Split(strings.TrimSuffix(string(input), "\x00"), "\x00")
		if args[1] == remoteStatScript {
			for _, name := range names {
				if content, ok := client.contents[path.Join(root, name)]; ok {
					fmt.Fprintf(options.Stdout, "%d %d 0 %s\n", len(content), stamps[path.Clean(name)], name)
				}
			}
			return sshworkspace.ExecResult{}, nil
		}
		if args[1] != remoteTarScript || !hasTar {
			return sshworkspace.ExecResult{ExitCode: 127}, errors.New("not found")
		}
		packed := gzip.NewWriter(options.Stdout)
		archive := tar.NewWriter(packed)
		for _, name := range names {
			sent = append(sent, path.Clean(name))
			if name == "./link.go" {
				_ = archive.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: "./other"})
				continue
			}
			content := client.contents[path.Join(root, name)]
			_ = archive.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Size: int64(len(content))})
			_, _ = archive.Write(content)
		}
		_ = archive.Close()
		return sshworkspace.ExecResult{}, packed.Close()
	}
	paths := []string{"z.go", "gone.go", "a.go", "gbk.txt", "link.go", "blob"}
	contents := &remoteContents{}
	search := func(limit int, contents *remoteContents, want string) {
		t.Helper()
		sent = nil
		matches, _, err := searchRemoteWorkspaceFiles(t.Context(), client, root, paths, flit.Options{Query: "needle"}, limit, contents)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range matches {
			got = append(got, fmt.Sprintf("%s:%d:%d", m.Path, m.Line, m.Column))
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("limit %d: %q, want %q", limit, got, want)
		}
	}
	const all = "z.go:2:4 z.go:2:11 a.go:1:3 gbk.txt:1:8 link.go:1:10"
	search(flit.AllResults, contents, all)
	if len(sent) != 5 {
		t.Fatalf("fetched %q", sent)
	}
	search(3, contents, "z.go:2:4 z.go:2:11 a.go:1:3")
	if len(sent) != 0 {
		t.Fatalf("fetched again: %q", sent)
	}
	write("a.go", "changed, one more needle\n")
	search(20, contents, strings.Replace(all, "a.go:1:3", "a.go:1:19", 1))
	if !slices.Equal(sent, []string{"a.go"}) {
		t.Fatalf("after a change fetched %q", sent)
	}
	hasTar = false
	search(20, nil, strings.Replace(all, "a.go:1:3", "a.go:1:19", 1))
	client.runStreaming = nil
	search(2, nil, "z.go:2:4 z.go:2:11")
}

func TestRemoteContentsStayBounded(t *testing.T) {
	contents := &remoteContents{}
	const size = remoteContentsLimit / 5
	for i := range 12 {
		contents.put(fmt.Sprint(i), "1", make([]byte, size))
		contents.put(fmt.Sprint(i), "2", make([]byte, size))
		if _, ok := contents.get(fmt.Sprint(i), "2"); !ok || contents.size > remoteContentsLimit || contents.size != len(contents.files)*size {
			t.Fatalf("after %d: %d files, %d bytes", i, len(contents.files), contents.size)
		}
	}
	if contents.put("big", "1", make([]byte, remoteContentsLimit/2)); len(contents.files) != 5 {
		t.Fatal("a big file took the room of the others")
	}
}

func TestRemoteCodeSaveFailureRetainsModifiedBuffer(t *testing.T) {
	h := menuTestApp(t)
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	h.app.snapshot.Root = "/srv/repo"
	client := newRemoteTestClient()
	filename := "/srv/repo/note.txt"
	client.infos[filename] = remoteTestRegular(filename, "original", 1)
	client.writeFile = func(string, []byte, os.FileMode) error { return errors.New("remote disk full") }
	state := &editor.State{Buffer: editor.NewBuffer("original")}
	state.Insert("unsaved")
	document := &codeDocument{path: "note.txt", state: state, remoteStamp: stampRemoteFile(client.infos[filename]), remoteStampKnown: true}
	h.app.code.documents = map[string]*codeDocument{"note.txt": document}
	completed := false
	h.app.saveRemoteCodeDocumentWithClient(client, document, func(ok bool) {
		if ok {
			t.Error("failed save reported success")
		}
		completed = true
	})
	h.waitFor(t, "the failed remote save", func() bool { return completed })
	if !state.Buffer.Modified() || !strings.Contains(document.saveError, "remote disk full") {
		t.Fatalf("failed save lost dirty state/error: modified=%v error=%q", state.Buffer.Modified(), document.saveError)
	}
}

func TestRemoteCodeSearchReplaceAllWritesRemoteFilesAndSavesCleanBuffer(t *testing.T) {
	h := menuTestApp(t)
	root := "/srv/repo"
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: root}
	h.app.snapshot.Root = root
	h.app.session = fakeSession{snapshot: repository.Snapshot{Root: root, Branch: "main"}}

	client := newRemoteTestClient()
	files := map[string]string{
		"closed.txt": "Needle needle\n",
		"open.txt":   "Needle\n",
		"notes.md":   "needle outside the filtered scope\n",
	}
	for name, content := range files {
		filename := root + "/" + name
		client.infos[filename] = remoteTestRegular(filename, content, 1)
		client.contents[filename] = []byte(content)
	}

	state := &editor.State{Buffer: editor.NewBuffer(files["open.txt"])}
	document := &codeDocument{
		path: "open.txt", state: state,
		remoteStamp:      stampRemoteFile(client.infos[root+"/open.txt"]),
		remoteStampKnown: true,
	}
	outsideState := &editor.State{Buffer: editor.NewBuffer(files["notes.md"])}
	outsideState.Insert("unsaved local edit ")
	outside := &codeDocument{path: "notes.md", state: outsideState}
	h.app.code.documents = map[string]*codeDocument{"open.txt": document, "notes.md": outside}
	h.app.code.tabs = []string{"open.txt", "notes.md"}
	h.app.code.files = []string{"closed.txt", "notes.md", "open.txt"}
	h.app.code.filesLoaded = true
	h.app.code.searchQuery = "needle"
	h.app.code.searchSubmitted = "needle"
	h.app.code.searchSubmittedOptions = flit.Options{Query: "needle", Include: "*.txt"}
	h.app.code.searchReplaceQuery = "other"
	h.app.code.searchPreserveCase = true

	h.app.startCodeSearchReplaceAllWithClient(client)
	h.waitFor(t, "remote closed-file and clean-buffer replacement", func() bool {
		return !h.app.code.searchReplaceRunning && h.app.code.searchReplaceStatus == "3 replacements in 2 files"
	})
	if h.app.code.searchReplaceError != "" {
		t.Fatalf("remote replacement reported a failure: %q", h.app.code.searchReplaceError)
	}
	client.mu.Lock()
	closed := string(client.contents[root+"/closed.txt"])
	notes := string(client.contents[root+"/notes.md"])
	writes := len(client.atomicWrites)
	client.mu.Unlock()
	if closed != "Other other\n" {
		t.Fatalf("remote closed file = %q, want %q", closed, "Other other\n")
	}
	if writes != 2 {
		t.Fatalf("remote replacement performed %d writes, want 2", writes)
	}
	if got := document.state.Buffer.String(); got != "Other\n" || document.state.Buffer.Modified() {
		t.Fatalf("remote open buffer = %q modified=%v, want saved replacement", got, document.state.Buffer.Modified())
	}
	if notes != files["notes.md"] || !outsideState.Buffer.Modified() ||
		outsideState.Buffer.String() != "unsaved local edit "+files["notes.md"] {
		t.Fatal("remote replacement touched or blocked an out-of-scope unsaved buffer")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remote replacement touched the local filesystem at %q: %v", root, err)
	}
}

// remoteReplacementConcurrentClient changes a file between the stable read
// and Replace All's final write-time stamp check.
type remoteReplacementConcurrentClient struct {
	*remoteTestClient
	path           string
	read           bool
	statsAfterRead int
}

func (c *remoteReplacementConcurrentClient) ReadFile(name string) ([]byte, error) {
	data, err := c.remoteTestClient.ReadFile(name)
	if name == c.path && err == nil {
		c.read = true
	}
	return data, err
}

func (c *remoteReplacementConcurrentClient) Lstat(name string) (os.FileInfo, error) {
	if c.read && name == c.path {
		c.statsAfterRead++
		if c.statsAfterRead == 2 {
			content := "concurrent remote edit\n"
			c.infos[name] = remoteTestRegular(name, content, 2)
			c.contents[name] = []byte(content)
		}
	}
	return c.remoteTestClient.Lstat(name)
}

func TestRemoteCodeSearchReplaceAllSkipsConcurrentFileChange(t *testing.T) {
	root, name := "/srv/repo", "source.txt"
	filename := root + "/" + name
	client := &remoteReplacementConcurrentClient{
		remoteTestClient: newRemoteTestClient(), path: filename,
	}
	client.infos[filename] = remoteTestRegular(filename, "needle\n", 1)
	client.contents[filename] = []byte("needle\n")

	count, err := replaceRemoteWorkspaceFile(context.Background(), client, root, name,
		flit.Options{Query: "needle", CaseSensitive: true}, "changed", false)
	if !errors.Is(err, errRemoteFileModified) {
		t.Fatalf("concurrent replacement error = %v, want %v", err, errRemoteFileModified)
	}
	if count != 0 {
		t.Fatalf("concurrent replacement reported %d changes", count)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.atomicWrites) != 0 {
		t.Fatalf("concurrent remote file was overwritten: %q", client.atomicWrites)
	}
	if got := string(client.contents[filename]); got != "concurrent remote edit\n" {
		t.Fatalf("newer remote content was lost: %q", got)
	}
}
