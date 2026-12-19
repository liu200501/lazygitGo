package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/ebitengine/purego"
)

// macOS watches with FSEvents. It follows a whole tree without opening it, so
// the size of a repository does not matter; kqueue needs a descriptor for every
// file and runs out on large ones. CoreServices is called through purego, which
// keeps the build free of cgo.
func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	api, err := loadFSEvents()
	if err != nil {
		return nil, err
	}
	paths := s.git.RepoPaths
	watch := &fsWatch{changes: make(chan struct{}, 1)}
	var roots []string
	// FSEvents names files by their real paths, so /tmp arrives as /private/tmp.
	// Matching ignores case, as the usual macOS volume does.
	resolve := func(dir string) (string, error) {
		if dir = cleanWatchPath(dir); dir == "" {
			return "", nil
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", err
		}
		roots = append(roots, real)
		return strings.ToLower(real), nil
	}
	if watch.worktree, err = resolve(paths.WorktreePath()); err != nil {
		return nil, err
	}
	for _, dir := range []string{paths.WorktreeGitDirPath(), paths.RepoGitDirPath()} {
		real, err := resolve(dir)
		if err != nil {
			return nil, err
		}
		if real != "" {
			watch.metadata = append(watch.metadata, real)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stop, err := api.start(outermostDirs(roots), watch)
	if err != nil {
		return nil, err
	}
	go func() {
		defer safego.Recover()
		defer watch.close()
		<-ctx.Done()
		stop()
	}()
	return debounceRepositoryEvents(watch.changes), nil
}

// outermostDirs drops the directories that another one in the list already
// covers, since one stream follows everything below its paths.
func outermostDirs(dirs []string) []string {
	var outer []string
	for i, dir := range dirs {
		covered := false
		for j, other := range dirs {
			if i != j && (strings.HasPrefix(dir, other+"/") || dir == other && j < i) {
				covered = true
				break
			}
		}
		if !covered {
			outer = append(outer, dir)
		}
	}
	return outer
}

// fsWatch is one repository's stream as its callback sees it. The paths are
// real and in lower case.
type fsWatch struct {
	worktree string
	metadata []string

	mu      sync.Mutex
	closed  bool
	changes chan struct{}
}

func (w *fsWatch) notify() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

func (w *fsWatch) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	close(w.changes)
}

// relevant reports whether a change at path can alter what the app shows.
func (w *fsWatch) relevant(path string) bool {
	path = strings.ToLower(path)
	// The Git directories come first: they usually lie inside the worktree.
	// A linked worktree's private one lies inside the common one.
	inMetadata := false
	for _, dir := range w.metadata {
		rest, ok := strings.CutPrefix(path, dir)
		if !ok || rest != "" && rest[0] != '/' {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
		if first == "objects" || first == fsmonitorDaemonDir {
			return false
		}
		inMetadata = true
	}
	if inMetadata {
		return true
	}
	if rest, ok := strings.CutPrefix(path, w.worktree+"/"); ok {
		// jj takes locks under .jj on every read; its real changes also reach .git.
		for part := range strings.SplitSeq(rest, "/") {
			if part == ".git" || part == ".jj" {
				return false
			}
		}
	}
	return true
}

const (
	fsEventSinceNow = ^uint64(0)
	fsEventLatency  = 0.1 // seconds

	fsCreateNoDefer    = 0x02
	fsCreateWatchRoot  = 0x04
	fsCreateFileEvents = 0x10

	// Events that say paths were lost or a root moved: always refresh.
	fsEventRescan = 0x01 | 0x02 | 0x04 | 0x20 | 0x40 | 0x80

	cfStringEncodingUTF8 = 0x08000100
)

type fsEventStreamContext struct {
	version         int
	info            uintptr
	retain          uintptr
	release         uintptr
	copyDescription uintptr
}

type fsEventsAPI struct {
	callback       uintptr
	arrayCallbacks uintptr

	stringCreate func(uintptr, string, uint32) uintptr
	arrayCreate  func(uintptr, *uintptr, int, uintptr) uintptr
	cfRelease    func(uintptr)

	queueCreate  func(string, uintptr) uintptr
	queueRelease func(uintptr)

	create     func(uintptr, uintptr, *fsEventStreamContext, uintptr, uint64, float64, uint32) uintptr
	setQueue   func(uintptr, uintptr)
	begin      func(uintptr) bool
	stop       func(uintptr)
	invalidate func(uintptr)
	release    func(uintptr)
}

// fsWatches finds a stream's watch from the number passed as its context. A
// purego callback is never freed, so all streams share one.
var (
	fsWatches  sync.Map // uintptr -> *fsWatch
	fsWatchIDs atomic.Uintptr
)

var loadFSEvents = sync.OnceValues(func() (api *fsEventsAPI, err error) {
	services, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	api = &fsEventsAPI{}
	if api.arrayCallbacks, err = purego.Dlsym(services, "kCFTypeArrayCallBacks"); err != nil {
		return nil, err
	}
	// RegisterLibFunc panics on a missing symbol; CoreServices also resolves
	// the CoreFoundation and libdispatch ones.
	defer func() {
		if r := recover(); r != nil {
			api, err = nil, errors.New("FSEvents is not available")
		}
	}()
	for name, fn := range map[string]any{
		"CFStringCreateWithCString":     &api.stringCreate,
		"CFArrayCreate":                 &api.arrayCreate,
		"CFRelease":                     &api.cfRelease,
		"dispatch_queue_create":         &api.queueCreate,
		"dispatch_release":              &api.queueRelease,
		"FSEventStreamCreate":           &api.create,
		"FSEventStreamSetDispatchQueue": &api.setQueue,
		"FSEventStreamStart":            &api.begin,
		"FSEventStreamStop":             &api.stop,
		"FSEventStreamInvalidate":       &api.invalidate,
		"FSEventStreamRelease":          &api.release,
	} {
		purego.RegisterLibFunc(fn, services, name)
	}
	api.callback = purego.NewCallback(fsEventsCallback)
	return api, nil
})

// fsEventsCallback runs on a stream's dispatch queue. paths is a C array of
// C strings and flags an array of the same length.
func fsEventsCallback(_, info uintptr, count int, paths, flags unsafe.Pointer, _ uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			safego.Report(recovered)
		}
	}()
	value, ok := fsWatches.Load(info)
	if !ok || count <= 0 {
		return
	}
	watch := value.(*fsWatch)
	names := unsafe.Slice((**byte)(paths), count)
	for i, flag := range unsafe.Slice((*uint32)(flags), count) {
		if flag&fsEventRescan != 0 || watch.relevant(cString(names[i])) {
			watch.notify()
			return
		}
	}
}

func cString(p *byte) string {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return unsafe.String(p, n)
}

// start follows dirs until the returned function is called.
func (api *fsEventsAPI) start(dirs []string, watch *fsWatch) (func(), error) {
	values := make([]uintptr, 0, len(dirs))
	defer func() {
		for _, value := range values {
			api.cfRelease(value)
		}
	}()
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			return nil, err
		}
		value := api.stringCreate(0, dir, cfStringEncodingUTF8)
		if value == 0 {
			return nil, &os.PathError{Op: "watch", Path: dir, Err: errors.New("invalid path")}
		}
		values = append(values, value)
	}
	if len(values) == 0 {
		return nil, errors.New("no directory to watch")
	}
	array := api.arrayCreate(0, &values[0], len(values), api.arrayCallbacks)
	if array == 0 {
		return nil, errors.New("could not list the directories to watch")
	}
	defer api.cfRelease(array)

	id := fsWatchIDs.Add(1)
	fsWatches.Store(id, watch)
	stream := api.create(0, api.callback, &fsEventStreamContext{info: id}, array,
		fsEventSinceNow, fsEventLatency, fsCreateNoDefer|fsCreateWatchRoot|fsCreateFileEvents)
	if stream == 0 {
		fsWatches.Delete(id)
		return nil, errors.New("could not create the file system event stream")
	}
	queue := api.queueCreate("lazygitgo.repository-watch", 0)
	api.setQueue(stream, queue)
	release := func() {
		api.invalidate(stream)
		api.release(stream)
		api.queueRelease(queue)
		fsWatches.Delete(id)
	}
	if !api.begin(stream) {
		release()
		return nil, errors.New("could not start the file system event stream")
	}
	return func() {
		api.stop(stream)
		release()
	}, nil
}
