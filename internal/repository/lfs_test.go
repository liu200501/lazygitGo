package repository

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// lfsRepo is a real repository set up for Git LFS, or a skip without git-lfs.
func lfsRepo(t *testing.T) (string, *gitSession) {
	t.Helper()
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs is not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "credential.helper", "")
	runGit(t, dir, "lfs", "install", "--local")
	return dir, openLFSSession(t, dir)
}

func openLFSSession(t *testing.T, dir string) *gitSession {
	t.Helper()
	session, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return session.(*gitSession)
}

func writeLFSFile(t *testing.T, dir, name, content string) {
	t.Helper()
	name = filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readLFSFile(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func lfsFilter(t *testing.T, dir, name string) string {
	t.Helper()
	fields := strings.Split(gitOutput(t, dir, "check-attr", "-z", "filter", "--", name), "\x00")
	return fields[2]
}

func TestLFSStatusAndInstall(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	status, err := session.LFSStatus(ctx)
	if err != nil || !status.Ready() || status.Version == "" || status.Server != "" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	runGit(t, dir, "remote", "add", "origin", "http://user:hunter2@127.0.0.1:9/team/repo.git")
	if status, err = session.LFSStatus(ctx); err != nil || !strings.Contains(status.Server, "127.0.0.1:9") || strings.Contains(status.Server, "hunter2") {
		t.Fatalf("server = %q, %v", status.Server, err)
	}

	// A hook of the user's own is reported and kept.
	hook := filepath.Join(dir, ".git", "hooks", "pre-push")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if status, _ = session.LFSStatus(ctx); status.Hooks {
		t.Fatal("a hook without git-lfs counts as set up")
	}
	if err := session.InstallLFS(ctx); !errors.Is(err, ErrLFSHookExists) {
		t.Fatalf("install over a hook: %v", err)
	}
	if content, _ := os.ReadFile(hook); !strings.Contains(string(content), "echo mine") {
		t.Fatal("the hook was replaced")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if err := session.InstallLFS(ctx); err != nil {
		t.Fatal(err)
	}
	if status, _ = session.LFSStatus(ctx); !status.Ready() {
		t.Fatalf("after install: %+v", status)
	}
}

func TestLFSTracksOneFileWhateverItsName(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	names := []string{"-dash.bin", "a dir/f 1.bin", "[ab].bin", "#hash.bin", "!bang.bin", "é.bin", "plain.bin"}
	if runtime.GOOS != "windows" {
		names = append(names, "star*.bin", `back\slash.bin`)
	}
	for _, name := range names {
		writeLFSFile(t, dir, name, "content of "+name)
		if err := session.TrackLFS(ctx, LFSTrack{Pattern: name, File: true}); err != nil {
			t.Fatalf("track %q: %v", name, err)
		}
		if got := lfsFilter(t, dir, name); got != "lfs" {
			t.Fatalf("%q has filter %q", name, got)
		}
	}
	for _, other := range []string{"a.bin", "starry.bin", "sub/plain.bin"} {
		if got := lfsFilter(t, dir, other); got == "lfs" {
			t.Fatalf("tracking single files also took %q", other)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "add")
	files, err := session.LFSFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, file := range files {
		if !file.Local || file.Size != int64(len("content of "+file.Path)) || len(file.OID) != 64 {
			t.Fatalf("file = %+v", file)
		}
		listed = append(listed, file.Path)
	}
	slices.Sort(listed)
	slices.Sort(names)
	if !slices.Equal(listed, names) {
		t.Fatalf("listed %q, want %q", listed, names)
	}

	// Every pattern the list shows can be taken out again.
	patterns, err := session.LFSPatterns(ctx)
	if err != nil || len(patterns) != len(names) {
		t.Fatalf("patterns = %+v, %v", patterns, err)
	}
	for _, pattern := range patterns {
		if err := session.UntrackLFS(ctx, pattern); err != nil {
			t.Fatalf("untrack %+v: %v", pattern, err)
		}
	}
	if left, err := session.LFSPatterns(ctx); err != nil || len(left) != 0 {
		t.Fatalf("left = %+v, %v", left, err)
	}
	// The commits still hold pointers: history was not rewritten.
	if blob := gitOutput(t, dir, "cat-file", "blob", "HEAD:plain.bin"); !strings.HasPrefix(blob, "version https://git-lfs") {
		t.Fatalf("history changed: %q", blob)
	}
}

func TestLFSPatternsAreCheckedAndUndoable(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	const original = "# mine\n*.txt text eol=lf\n"
	writeLFSFile(t, dir, ".gitattributes", original)
	for _, pattern := range []string{"", "  ", "a\nb", "!x", `"q".bin`, "[attr]x", "art/", "../x", "*"} {
		if err := session.TrackLFS(ctx, LFSTrack{Pattern: pattern}); !errors.Is(err, ErrLFSPattern) {
			t.Fatalf("pattern %q: %v", pattern, err)
		}
	}
	for _, name := range []string{"", "/etc/passwd", "../x", "a/../../x", "a\nb", `q"t`} {
		if err := session.TrackLFS(ctx, LFSTrack{Pattern: name, File: true}); err == nil {
			t.Fatalf("file %q was accepted", name)
		}
	}
	if got := readLFSFile(t, dir, ".gitattributes"); got != original {
		t.Fatalf("a refused pattern changed the file: %q", got)
	}
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "--help"}); err != nil {
		t.Fatalf("a pattern was read as an option: %v", err)
	}
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "*.psd", Lockable: true}); err != nil {
		t.Fatal(err)
	}
	patterns, err := session.LFSPatterns(ctx)
	want := []LFSPattern{{Pattern: "--help", Source: ".gitattributes"}, {Pattern: "*.psd", Source: ".gitattributes", Lockable: true}}
	if err != nil || !slices.Equal(patterns, want) {
		t.Fatalf("patterns = %+v, %v", patterns, err)
	}
	operations, err := session.Operations(ctx)
	if err != nil || len(operations) == 0 || operations[0].Kind != OperationLFSAttributes {
		t.Fatalf("operations = %+v, %v", operations, err)
	}
	if err := session.UndoOperation(ctx, operations[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := readLFSFile(t, dir, ".gitattributes"); strings.Contains(got, "psd") || !strings.HasPrefix(got, original) {
		t.Fatalf("after undo: %q", got)
	}

	// A rule deeper down wins, so the file would not go to Git LFS.
	writeLFSFile(t, dir, "sub/.gitattributes", "*.bin -filter\n")
	writeLFSFile(t, dir, "sub/a.bin", "x")
	before := readLFSFile(t, dir, ".gitattributes")
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "sub/a.bin", File: true}); err == nil {
		t.Fatal("tracking had no effect and was not reported")
	}
	if got := readLFSFile(t, dir, ".gitattributes"); got != before {
		t.Fatalf("a useless line was left: %q", got)
	}
}

func TestUntrackLFSInANestedFile(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	writeLFSFile(t, dir, "art/.gitattributes", "*.psd filter=lfs diff=lfs merge=lfs -text\n*.md text\n")
	patterns, err := session.LFSPatterns(ctx)
	if err != nil || len(patterns) != 1 || patterns[0].Source != "art/.gitattributes" {
		t.Fatalf("patterns = %+v, %v", patterns, err)
	}
	if err := session.UntrackLFS(ctx, patterns[0]); err != nil {
		t.Fatal(err)
	}
	if got := readLFSFile(t, dir, "art/.gitattributes"); got != "*.md text\n" {
		t.Fatalf("file = %q", got)
	}
	if err := session.UntrackLFS(ctx, patterns[0]); err == nil {
		t.Fatal("a pattern that is gone was removed again")
	}
	for _, source := range []string{".git/info/attributes", "../.gitattributes", "/x/.gitattributes", ""} {
		if err := session.UntrackLFS(ctx, LFSPattern{Pattern: "*.psd", Source: source}); err == nil {
			t.Fatalf("source %q was edited", source)
		}
	}
}

func TestRemoveLFSPattern(t *testing.T) {
	const lfs = " filter=lfs diff=lfs merge=lfs -text"
	for _, test := range []struct{ content, dir, pattern, want string }{
		{"*.a" + lfs + "\n*.b" + lfs + "\n", ".", "*.a", "*.b" + lfs + "\n"},
		{"*.a" + lfs + "\r\n*.b text\r\n", ".", "*.a", "*.b text\r\n"},
		{"*.a" + lfs + " lockable linguist-generated\r\n", ".", "*.a", "*.a linguist-generated\r\n"},
		{"\"a b\"" + lfs + " x=y\n", ".", "a b", "\"a b\" x=y\n"},
		{"# *.a" + lfs + "\n*.a" + lfs, ".", "*.a", "# *.a" + lfs + "\n"},
		{"/f" + lfs + "\nf" + lfs + "\n", ".", "f", "/f" + lfs + "\n"},
		{"/f" + lfs + "\n", "art", "art/f", ""},
	} {
		got, removed := removeLFSPattern(test.content, test.dir, test.pattern)
		if !removed || got != test.want {
			t.Errorf("remove %q from %q = %q, %t; want %q", test.pattern, test.content, got, removed, test.want)
		}
	}
	if _, removed := removeLFSPattern("*.a text\n", ".", "*.a"); removed {
		t.Error("a line without Git LFS was removed")
	}
}

func TestLFSTransfersAndPrune(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	if err := session.TransferLFS(ctx, LFSPush, nil); !errors.Is(err, ErrLFSNoServer) {
		t.Fatalf("push without a remote: %v", err)
	}
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare", "--initial-branch=main")
	runGit(t, dir, "remote", "add", "origin", remote)
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "*.bin"}); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"one", "two", "three"} {
		writeLFSFile(t, dir, "f.bin", content)
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "-c", "user.name=T", "commit", "-m", content, "--date=2020-01-01T00:00:00Z")
	}
	var mu sync.Mutex
	var seen []LFSProgress
	report := func(progress LFSProgress) { mu.Lock(); seen = append(seen, progress); mu.Unlock() }
	if err := session.TransferLFS(ctx, LFSPush, report); err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || seen[len(seen)-1].Phase != "Uploading" || seen[len(seen)-1].Done != 3 || seen[len(seen)-1].Total != 3 {
		t.Fatalf("progress = %+v", seen)
	}
	if err := session.TransferLFS(ctx, LFSPushAll, report); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "push", "origin", "main")

	// A clone without the content: listed as absent, then pulled.
	clone := filepath.Join(t.TempDir(), "clone")
	command := exec.Command("git", "clone", remote, clone)
	command.Env = append(os.Environ(), "GIT_LFS_SKIP_SMUDGE=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("clone: %v: %s", err, output)
	}
	runGit(t, clone, "lfs", "install", "--local")
	cloned := openLFSSession(t, clone)
	if files, err := cloned.LFSFiles(ctx); err != nil || len(files) != 1 || files[0].Local || files[0].Size != 5 {
		t.Fatalf("files = %+v, %v", files, err)
	}
	if err := cloned.TransferLFS(ctx, LFSFetch, report); err != nil {
		t.Fatal(err)
	}
	if files, _ := cloned.LFSFiles(ctx); !files[0].Local {
		t.Fatal("fetch did not download the file")
	}
	if got := readLFSFile(t, clone, "f.bin"); got == "three" {
		t.Fatal("fetch changed the working tree")
	}
	if err := cloned.TransferLFS(ctx, LFSPull, report); err != nil {
		t.Fatal(err)
	}
	if got := readLFSFile(t, clone, "f.bin"); got != "three" {
		t.Fatalf("after pull: %q", got)
	}

	// Without the recent commits kept, the two older versions can go.
	runGit(t, dir, "config", "lfs.fetchrecentrefsdays", "0")
	runGit(t, dir, "config", "lfs.fetchrecentcommitsdays", "0")
	plan, err := session.PreviewLFSPrune(ctx)
	if err != nil || len(plan.Objects) != 2 || plan.Size == "" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if again, _ := session.PreviewLFSPrune(ctx); len(again.Objects) != 2 {
		t.Fatal("the preview deleted something")
	}
	if err := session.PruneLFS(ctx, LFSPrunePlan{Objects: plan.Objects[:1]}, false, nil); !errors.Is(err, ErrLFSPruneChanged) {
		t.Fatalf("a prune beyond the approved plan: %v", err)
	}
	if err := session.PruneLFS(ctx, plan, true, nil); err != nil {
		t.Fatal(err)
	}
	if after, err := session.PreviewLFSPrune(ctx); err != nil || len(after.Objects) != 0 {
		t.Fatalf("after prune: %+v, %v", after, err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := session.TransferLFS(cancelled, LFSFetch, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled fetch: %v", err)
	}
}

// lockServer is the locking part of a Git LFS server, for one repository.
type lockServer struct {
	mu    sync.Mutex
	locks []lfsLockJSON
	next  int
	// refuse answers every request with this status, and stall blocks them.
	refuse int
	stall  chan struct{}
	forced []string
}

func (l *lockServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if l.stall != nil {
		select {
		case <-l.stall:
		case <-r.Context().Done():
		}
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	answer := func(status int, value any) {
		w.Header().Set("Content-Type", "application/vnd.git-lfs+json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}
	at := strings.TrimPrefix(r.URL.Path, "/lfs/locks")
	switch {
	case l.refuse != 0:
		answer(l.refuse, map[string]string{"message": http.StatusText(l.refuse)})
	case at == "/verify":
		ours, theirs := []lfsLockJSON{}, []lfsLockJSON{}
		for _, lock := range l.locks {
			if lock.Owner.Name == "me" {
				ours = append(ours, lock)
			} else {
				theirs = append(theirs, lock)
			}
		}
		answer(200, map[string]any{"ours": ours, "theirs": theirs})
	case at == "" && r.Method == http.MethodGet:
		found := []lfsLockJSON{}
		for _, lock := range l.locks {
			if want := r.URL.Query().Get("path"); want == "" || want == lock.Path {
				found = append(found, lock)
			}
		}
		answer(200, map[string]any{"locks": found})
	case at == "":
		var asked struct{ Path string }
		_ = json.Unmarshal(body, &asked)
		l.add(asked.Path, "me")
		answer(201, map[string]any{"lock": l.locks[len(l.locks)-1]})
	case strings.HasSuffix(at, "/unlock"):
		id := strings.Trim(strings.TrimSuffix(at, "/unlock"), "/")
		var asked struct{ Force bool }
		_ = json.Unmarshal(body, &asked)
		index := slices.IndexFunc(l.locks, func(lock lfsLockJSON) bool { return lock.ID == id })
		if index < 0 {
			answer(404, map[string]string{"message": "no such lock"})
			return
		}
		lock := l.locks[index]
		if lock.Owner.Name != "me" && !asked.Force {
			answer(403, map[string]string{"message": "held by " + lock.Owner.Name})
			return
		}
		if asked.Force {
			l.forced = append(l.forced, id)
		}
		l.locks = slices.Delete(l.locks, index, index+1)
		answer(200, map[string]any{"lock": lock})
	default:
		answer(404, map[string]string{"message": "not here"})
	}
}

func (l *lockServer) add(path, owner string) {
	l.next++
	lock := lfsLockJSON{ID: "lock-" + string(rune('0'+l.next)), Path: path, LockedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	lock.Owner.Name = owner
	l.locks = append(l.locks, lock)
}

func TestLFSLocksAgainstAServer(t *testing.T) {
	ctx := context.Background()
	dir, session := lfsRepo(t)
	if _, err := session.LFSLocks(ctx); !errors.Is(err, ErrLFSNoServer) {
		t.Fatalf("locks without a server: %v", err)
	}
	locking := &lockServer{}
	// Before the server runs, which reads the locks on goroutines of its own.
	locking.add("theirs.bin", "alice")
	server := httptest.NewServer(locking)
	defer server.Close()
	runGit(t, dir, "config", "lfs.url", server.URL+"/lfs")
	for _, name := range []string{"-dash.bin", "a [1].bin", "theirs.bin"} {
		writeLFSFile(t, dir, name, name)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "add")

	if known, err := session.KnownLFSLocks(ctx); err != nil || len(known) != 0 {
		t.Fatalf("known before asking = %+v, %v", known, err)
	}
	for _, name := range []string{"-dash.bin", "a [1].bin"} {
		if err := session.LockLFS(ctx, name); err != nil {
			t.Fatalf("lock %q: %v", name, err)
		}
	}
	if err := session.LockLFS(ctx, "../outside"); err == nil {
		t.Fatal("a path outside the repository was locked")
	}
	locks, err := session.LFSLocks(ctx)
	if err != nil || len(locks) != 3 {
		t.Fatalf("locks = %+v, %v", locks, err)
	}
	mine, theirs := locks[1], locks[2]
	if !locks[0].Ours || locks[0].Path != "-dash.bin" || !mine.Ours || mine.Path != "a [1].bin" ||
		theirs.Ours || theirs.Owner != "alice" || theirs.LockedAt.IsZero() {
		t.Fatalf("locks = %+v", locks)
	}

	// Changed files keep their lock, unless it is forced.
	writeLFSFile(t, dir, "a [1].bin", "changed")
	if err := session.UnlockLFS(ctx, mine, false); !errors.Is(err, ErrLFSLockDirty) {
		t.Fatalf("unlock a changed file: %v", err)
	}
	if err := session.UnlockLFS(ctx, locks[0], false); err != nil {
		t.Fatal(err)
	}
	if err := session.UnlockLFS(ctx, theirs, false); err == nil {
		t.Fatal("somebody else's lock went without force")
	}
	if err := session.UnlockLFS(ctx, theirs, true); err != nil {
		t.Fatal(err)
	}
	locking.mu.Lock()
	forced := slices.Clone(locking.forced)
	locking.mu.Unlock()
	if !slices.Equal(forced, []string{theirs.ID}) {
		t.Fatalf("forced = %q", forced)
	}
	if locks, err = session.LFSLocks(ctx); err != nil || len(locks) != 1 || locks[0].Path != "a [1].bin" {
		t.Fatalf("locks = %+v, %v", locks, err)
	}

	// The last answer is there with no server at all; asking says it failed.
	server.Close()
	if known, err := session.KnownLFSLocks(ctx); err != nil || len(known) != 1 {
		t.Fatalf("known = %+v, %v", known, err)
	}
	if _, err := session.LFSLocks(ctx); !errors.Is(err, ErrRemoteUnreachable) {
		t.Fatalf("locks of a stopped server: %v", err)
	}
}

func TestLFSLocksOfAServerWithoutLocking(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusNotImplemented} {
		dir, session := lfsRepo(t)
		server := httptest.NewServer(&lockServer{refuse: status})
		t.Cleanup(server.Close)
		runGit(t, dir, "config", "lfs.url", server.URL+"/lfs")
		writeLFSFile(t, dir, "a.bin", "x")
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "commit", "-m", "add")
		if _, err := session.LFSLocks(context.Background()); !errors.Is(err, ErrLFSLocking) {
			t.Errorf("status %d: locks = %v", status, err)
		}
		if err := session.LockLFS(context.Background(), "a.bin"); !errors.Is(err, ErrLFSLocking) {
			t.Errorf("status %d: lock = %v", status, err)
		}
	}
}

func TestLFSLockRequestIsCancelled(t *testing.T) {
	dir, session := lfsRepo(t)
	locking := &lockServer{stall: make(chan struct{})}
	server := httptest.NewServer(locking)
	defer server.Close()
	defer close(locking.stall)
	runGit(t, dir, "config", "lfs.url", server.URL+"/lfs")
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := session.LFSLocks(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("locks = %v", err)
	}
	if took := time.Since(started); took > 6*time.Second {
		t.Fatalf("stopping took %s", took)
	}
}

// An older git-lfs has no --json for patterns and files. The real one answers,
// behind a script that refuses the option.
func TestLFSReadsWithoutJSON(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	ctx := context.Background()
	dir, session := lfsRepo(t)
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "*.bin", Lockable: true}); err != nil {
		t.Fatal(err)
	}
	writeLFSFile(t, dir, "é 1.bin", "four")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "add")
	real, _ := exec.LookPath("git-lfs")
	bin := t.TempDir()
	script := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --json|--filename) echo \"Error: unknown flag: $a\" >&2; exit 127;; esac; done\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git-lfs"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	session = openLFSSession(t, dir)
	patterns, err := session.LFSPatterns(ctx)
	if err != nil || !slices.Equal(patterns, []LFSPattern{{Pattern: "*.bin", Source: ".gitattributes", Lockable: true}}) {
		t.Fatalf("patterns = %+v, %v", patterns, err)
	}
	files, err := session.LFSFiles(ctx)
	if err != nil || len(files) != 1 || files[0].Path != "é 1.bin" || files[0].Size != 4 || !files[0].Local || len(files[0].OID) != 64 {
		t.Fatalf("files = %+v, %v", files, err)
	}
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "one.dat", File: true}); err != nil {
		t.Fatal(err)
	}
	if err := session.TrackLFS(ctx, LFSTrack{Pattern: "[1].dat", File: true}); !errors.Is(err, ErrLFSPattern) {
		t.Fatalf("a name with wildcards: %v", err)
	}
}

// fakeLFSRemote runs the session's commands through the remote runner, which
// SSH and container workspaces use, with an answer made up by the test.
func fakeLFSRemote(t *testing.T, answer func(args []string) (stdout, stderr string, exit int)) (*gitSession, *fakeSSHExecutor) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	session := openLFSSession(t, dir)
	executor := &fakeSSHExecutor{}
	executor.hook = func(_ context.Context, options sshworkspace.ExecOptions) (sshworkspace.ExecResult, error) {
		executor.mu.Lock()
		args := executor.calls[len(executor.calls)-1].args
		executor.mu.Unlock()
		stdout, stderr, exit := answer(args[slices.Index(args, "git")+1:])
		_, _ = io.WriteString(options.Stdout, stdout)
		_, _ = io.WriteString(options.Stderr, stderr)
		if exit != 0 {
			return sshworkspace.ExecResult{ExitCode: exit}, errors.New("remote command failed")
		}
		return sshworkspace.ExecResult{}, nil
	}
	session.remote = sshRunnerForTest(executor)
	return session, executor
}

func TestLFSThroughTheRemoteRunner(t *testing.T) {
	ctx := context.Background()
	reply := struct {
		stdout, stderr string
		exit           int
	}{}
	session, executor := fakeLFSRemote(t, func([]string) (string, string, int) { return reply.stdout, reply.stderr, reply.exit })

	reply.stderr, reply.exit = "git: 'lfs' is not a git command. See 'git --help'.\n", 1
	if status, err := session.LFSStatus(ctx); err != nil || status.Installed {
		t.Fatalf("status = %+v, %v", status, err)
	}
	if _, err := session.LFSFiles(ctx); !errors.Is(err, ErrLFSMissing) {
		t.Fatalf("files = %v", err)
	}

	reply.stderr, reply.exit = "batch request: https://bob:hunter2@git.example.com/x: Authentication required\n", 2
	err := session.TransferLFS(ctx, LFSFetch, nil)
	if !errors.Is(err, ErrAuthentication) || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("fetch = %v", err)
	}

	reply.stdout, reply.stderr, reply.exit = "Downloading LFS objects:  50% (1/2), 1.5 MB | 2 MB/s   \rDownloading LFS objects: 100% (2/2), 3 MB | 2 MB/s, done.\n", "", 0
	var seen []LFSProgress
	if err := session.TransferLFS(ctx, LFSFetch, func(p LFSProgress) { seen = append(seen, p) }); err != nil {
		t.Fatal(err)
	}
	if want := []LFSProgress{{"Downloading", 50, 1, 2, "1.5 MB"}, {"Downloading", 100, 2, 2, "3 MB"}}; !slices.Equal(seen, want) {
		t.Fatalf("progress = %+v", seen)
	}

	// The file's name is one argument, after "--", whatever it holds.
	const name = "a $(touch x); b.bin"
	reply.stdout = ""
	if err := session.LockLFS(ctx, name); err != nil {
		t.Fatal(err)
	}
	call := executor.calls[len(executor.calls)-1]
	if tail := call.args[len(call.args)-4:]; !slices.Equal(tail, []string{"lfs", "lock", "--", name}) {
		t.Fatalf("argv = %q", call.args)
	}

	reply.stdout = "not JSON"
	if _, err := session.LFSFiles(ctx); err == nil {
		t.Fatal("damaged JSON was read as an empty list")
	}
}

func TestParseLFSPruneRefusesWhatItCannotRead(t *testing.T) {
	object := strings.Repeat("a", 64)
	plan, err := parseLFSPrune("5 local objects, 3 retained, done.\n1 file would be pruned (12 MB)\r\n * " + object + " (12 MB)\r\n * " + object + " (12 MB), done.\n")
	if err != nil || plan.Size != "12 MB" || plan.Kept != 3 || !slices.Equal(plan.Objects, []string{object}) {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if _, err := parseLFSPrune("7 files would be pruned (12 MB)\n * " + object + " (12 MB)\n"); err == nil {
		t.Fatal("a preview that names fewer files than it counts was accepted")
	}
}

func TestChooseLFSRemote(t *testing.T) {
	const two = "remote.up.url\nx\x00remote.fork.url\ny\x00"
	for _, test := range []struct{ config, branch, want string }{
		{"", "main", ""},
		{"remote.up.url\nx\x00", "main", "up"},
		{two, "main", ""},
		{two + "remote.origin.url\nz\x00", "main", "origin"},
		{two + "branch.main.remote\nup\x00", "main", "up"},
		{two + "branch.main.remote\nup\x00remote.pushdefault\nfork\x00", "main", "fork"},
		{two + "branch.main.remote\nup\x00branch.main.pushremote\nfork\x00", "main", "fork"},
		{two + "branch.main.remote\n.\x00", "main", ""},
	} {
		if got := chooseLFSRemote(test.config, test.branch); got != test.want {
			t.Errorf("remote of %q = %q, want %q", test.config, got, test.want)
		}
	}
}
