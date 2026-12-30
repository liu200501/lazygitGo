package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestRemoteSearchIndexRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("子 目录/it's here.go", "needle one\n")
	write("-dash.txt", "needle two\n")
	write("other.txt", "nothing to see\n")
	write("tiny", "x")
	write("gbk.txt", encodeText(t, "修复错误处理的方法\n", textencoding.GB18030))
	// Binary and oversized files are not indexed; the oversized one is listed.
	write("blob", "needle\x00blob\n")
	write("huge.log", strings.Repeat("needle\n", flit.MaxFileSize/7+1))
	// Skipped by name and by .gitattributes, as in a local repository.
	write("third_party/lib.go", "needle vendored\n")
	write("gen/out.go", "needle generated\n")
	write(".gitattributes", "gen/** linguist-generated\n")
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}

	a := newApp(fakeOpener{})
	a.pathUserData, a.pathCache = t.TempDir(), t.TempDir()
	a.state = stateReady
	a.location = workspace.Location{Kind: workspace.SSH, Root: root, ProfileID: server.Profile.ID}
	a.snapshot.Root = root
	a.plainRemote = &plainRemoteFolder{client: client, root: root}
	a.workspaceTab = sectionCode
	updates := newUpdates()
	a.update = updates.update
	defer a.repositoryWork.Cancel()
	a.code.searchIndexWanted = true
	a.requestCodeFiles()
	for a.code.filesLoading || a.code.searchIndex.busy {
		updates.waitForUpdate(t)
	}
	if state := a.code.searchIndex; state.status != flit.StatusReady || state.documents != 5 {
		t.Fatalf("index status=%d documents=%d err=%q", state.status, state.documents, state.err)
	}

	// Stopping holds until the user starts it again.
	a.confirmStopCodeSearchIndex()
	a.stopCodeSearchIndex()
	a.ensureCodeSearchIndex()
	if !a.codeSearchIndexStopped() || !a.codeSearchIndexStoppedBannerShown() || a.code.searchIndex.busy || a.code.searchIndex.status == flit.StatusReady {
		t.Fatalf("the index was not stopped: status=%d busy=%v", a.code.searchIndex.status, a.code.searchIndex.busy)
	}
	if kept := normalizeFlitDisabledRepositories(a.settings.FlitStoppedRepositories); !slices.Equal(kept, []string{a.location.String()}) {
		t.Fatalf("stopped list = %q", kept)
	}
	a.startCodeSearchIndexAgain()
	for a.code.searchIndex.busy {
		updates.waitForUpdate(t)
	}
	if a.codeSearchIndexStopped() || a.code.searchIndex.status != flit.StatusReady {
		t.Fatalf("the index did not start again: status=%d err=%q", a.code.searchIndex.status, a.code.searchIndex.err)
	}

	search := func(query string, want ...string) {
		t.Helper()
		a.code.searchQuery = query
		a.beginCodeSearch()
		for a.code.searchRunning {
			updates.waitForUpdate(t)
		}
		var got []string
		for _, match := range a.code.searchResults {
			got = append(got, match.Path)
		}
		slices.Sort(got)
		if a.code.searchError != "" || a.code.searchBackend != flit.BackendFlit || !slices.Equal(got, want) {
			t.Fatalf("search %q = %q backend=%d err=%q", query, got, a.code.searchBackend, a.code.searchError)
		}
	}
	if big := a.code.searchIndex.oversized; !strings.HasPrefix(big, "huge.log (") {
		t.Fatalf("oversized files = %q", big)
	}
	// Without a ready index nothing is read over the connection; the search
	// waits, and runs once the index is there.
	// A build in flight: beginCodeSearch would otherwise start one itself,
	// whose completion could land before the search's and skip the rerun.
	a.code.searchIndex.status, a.code.searchIndex.busy = flit.StatusChecking, true
	a.code.searchQuery = "needle"
	a.beginCodeSearch()
	for a.code.searchRunning {
		updates.waitForUpdate(t)
	}
	if len(a.code.searchResults) != 0 || !a.code.searchBuffersOnly || a.code.searchNotice == "" {
		t.Fatalf("searched without an index: %d results, notice %q", len(a.code.searchResults), a.code.searchNotice)
	}
	a.code.searchIndex.busy = false
	a.ensureRemoteSearchIndex()
	for a.code.searchIndex.busy || a.code.searchRunning {
		updates.waitForUpdate(t)
	}
	if len(a.code.searchResults) != 2 {
		t.Fatalf("the waiting search did not run: %d results, notice %q, idx err %q status %d submitted %q buffersOnly %v", len(a.code.searchResults), a.code.searchNotice, a.code.searchIndex.err, a.code.searchIndex.status, a.code.searchSubmitted, a.code.searchBuffersOnly)
	}
	search("needle", "-dash.txt", "子 目录/it's here.go")
	search("错误处理", "gbk.txt")
	// Changed, new and deleted files, none of them indexed yet.
	write("other.txt", "a needle appeared\n")
	write("new.txt", "needle three\n")
	write("utf16.txt", encodeText(t, "新的内容 hello\n", textencoding.UTF16LEBOM))
	if err := os.Remove(filepath.Join(root, "-dash.txt")); err != nil {
		t.Fatal(err)
	}
	a.requestCodeFiles()
	for a.code.filesLoading {
		updates.waitForUpdate(t)
	}
	search("needle", "new.txt", "other.txt", "子 目录/it's here.go")
	search("新的内容", "utf16.txt")

	// The index is there again after a restart, with the changes patched in.
	reopened := &remoteSearchIndex{directory: remoteSearchIndexDirectory(a.pathCache, a.location.String())}
	if !reopened.open() {
		t.Fatal("the saved index did not open")
	}
	defer reopened.close()
	kept, ok, _ := reopened.narrow(ctx, client, root, a.code.files, flit.Options{Query: "appeared"})
	if !ok || !slices.Contains(kept, "other.txt") || slices.Contains(kept, "new.txt") || slices.Contains(kept, "子 目录/it's here.go") {
		t.Fatalf("narrowed to %q ok=%v", kept, ok)
	}
	// As after switching to a very different branch: too much changed to patch,
	// so the search waits for a new index and then runs.
	for i := range remoteIndexOverlayMin + 100 {
		write(fmt.Sprintf("branch/%04d.txt", i), "another branch\n")
	}
	write("branch/found.txt", "needle on the branch\n")
	a.requestCodeFiles()
	for a.code.filesLoading {
		updates.waitForUpdate(t)
	}
	a.code.searchQuery = "needle on the branch"
	a.beginCodeSearch()
	for a.code.searchRunning || a.code.searchIndex.busy {
		updates.waitForUpdate(t)
	}
	if got := a.code.searchResults; len(got) != 1 || got[0].Path != "branch/found.txt" || a.code.searchIndex.documents < remoteIndexOverlayMin {
		t.Fatalf("after the rebuild: %d results, %d documents, notice %q", len(got), a.code.searchIndex.documents, a.code.searchNotice)
	}
	if keys := codeSearchIndexKeysFor(a.location.String()); len(keys) != 1 || keys[0] != filepath.Base(reopened.directory) {
		t.Fatalf("cache cleanup keys %q do not name %q", keys, reopened.directory)
	}
}

// TestContainerDownloadsFiles runs against a real container, named as in
// LAZYGITGO_TEST_CONTAINER=docker:name. Try one with BusyBox, such as Alpine.
func TestContainerDownloadsFiles(t *testing.T) {
	engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_TEST_CONTAINER"), ":")
	if !ok {
		t.Skip("set LAZYGITGO_TEST_CONTAINER=engine:name to test against a container")
	}
	connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"), nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := connector.Connect(t.Context(), sshworkspace.ContainerProfile(engine, name))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := "/tmp/lazygitgo-download-" + fmt.Sprint(time.Now().UnixNano())
	defer func() { _ = client.RemoveAll(root) }()
	names := []string{"-dash", "a b/it's.txt", `back\nslash`, "子 目录/文件.go"}
	for _, name := range names {
		if err := client.MkdirAll(root + "/" + path.Dir(name)); err != nil {
			t.Fatal(err)
		}
		if err := client.WriteFileAtomic(root+"/"+name, []byte("in "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if result, err := client.Run(t.Context(), root, "ln", "./-dash", "second name"); err != nil {
		t.Fatalf("%s %v", result.Output, err)
	}
	names = append(names, "second name")
	got := map[string]string{}
	// One vanished since it was listed.
	if err := downloadRemoteFiles(t.Context(), client, root, slices.Insert(slices.Clone(names), 1, "gone"), func(name string, content []byte) error {
		got[name] = string(content)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if want := "in " + strings.Replace(name, "second name", "-dash", 1); got[name] != want {
			t.Errorf("%q = %q", name, got[name])
		}
	}
	if len(got) != len(names) {
		t.Errorf("downloaded %q", got)
	}
}

func encodeText(t *testing.T, text string, e textencoding.Encoding) string {
	t.Helper()
	data, err := textencoding.Encode([]byte(text), e)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
