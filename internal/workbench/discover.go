package workbench

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Discovery contains one location per common Git directory. Unreadable
// subfolders and invalid Git markers don't hide other results.
type Discovery struct {
	// Root is the resolved folder actually scanned.
	Root    string
	Repos   []Repo
	Skipped int
}

// DiscoverOptions lets a caller follow a scan while it runs.
type DiscoverOptions struct {
	// Found is called, from any goroutine, with each repository as it is
	// confirmed. A repository seen again under a better path (its primary
	// checkout rather than a linked worktree) is reported again with the same ID.
	Found func(Repo)
	// Scanned, when set, counts the folders read so far.
	Scanned *atomic.Int64
}

const (
	// discoverReaders read folders at once: listing a folder waits on the disk,
	// so a few at a time keep it busy without flooding it.
	discoverReaders = 8
	// discoverChecks run `git rev-parse` at once, one process each.
	discoverChecks = 4
)

// discoverSkipped are folders that hold dependencies, caches or build output,
// where no one keeps a repository they work in, and which are by far the most
// of what a big tree holds.
var discoverSkipped = map[string]bool{
	"node_modules": true, ".git": true, ".hg": true, ".svn": true,
	".cache": true, ".npm": true, ".yarn": true, ".pnpm-store": true, ".gradle": true, ".m2": true,
	".cargo": true, ".rustup": true, ".venv": true, "venv": true, "__pycache__": true, ".tox": true,
	".Trash": true, "DerivedData": true, "Pods": true, ".terraform": true, ".next": true, ".nuxt": true,
}

// Resolve home shorthand before CleanPath makes a relative path absolute.
// Clipboard text may have an invisible prefix, and some input methods
// produce a full-width tilde or wave dash. Only match a whole first segment.
func scanRoot(input string) (string, error) {
	trim := func(r rune) bool { return unicode.IsSpace(r) || r == '\u200b' || r == '\ufeff' }
	root := strings.TrimFunc(input, trim)
	first, rest, _ := strings.Cut(filepath.ToSlash(root), "/")
	switch strings.TrimRight(first, "\u200b\ufeff") {
	case "~", "～", "〜":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, rest)
	}
	return CleanPath(root), nil
}

// Discover checks only candidate roots with Git. Continue walking inside
// working trees so nested repositories and submodules are included.
func (g Git) Discover(ctx context.Context, root string) (Discovery, error) {
	return g.DiscoverWith(ctx, root, DiscoverOptions{})
}

// DiscoverWith is Discover that reports what it finds as it goes. Folders are
// read by several workers, so the order repositories are found in is not the
// order of the tree; the result is sorted by path.
func (g Git) DiscoverWith(ctx context.Context, root string, opts DiscoverOptions) (Discovery, error) {
	root, err := scanRoot(root)
	if err != nil {
		return Discovery{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return Discovery{}, err
	}
	if !info.IsDir() {
		return Discovery{}, &os.PathError{Op: "scan", Path: root, Err: errors.New("expected a directory")}
	}
	// Bound pending Git checks as well as running processes when a disk
	// yields candidates faster than Git can validate them.
	type candidate struct {
		dir           string
		bare, primary bool
	}
	var (
		mu       sync.Mutex
		cond     = sync.NewCond(&mu)
		stack    = []string{root}
		pending  = 1 // folders queued or being read
		fatal    error
		repos    = map[string]int{}
		out      Discovery
		skipped  atomic.Int64
		checking = make(chan candidate, 512)
		checks   sync.WaitGroup
	)
	fail := func(err error) {
		mu.Lock()
		if fatal == nil {
			fatal = err
		}
		cond.Broadcast()
		mu.Unlock()
	}
	record := func(repo Repo, primary bool) {
		mu.Lock()
		i, exists := repos[repo.ID]
		switch {
		case !exists:
			repos[repo.ID] = len(out.Repos)
			out.Repos = append(out.Repos, repo)
		case primary:
			// Prefer the primary checkout when a linked worktree was found first.
			out.Repos[i] = repo
		default:
			mu.Unlock()
			return
		}
		mu.Unlock()
		if opts.Found != nil {
			opts.Found(repo)
		}
	}
	// check asks Git about one folder that carries a marker.
	check := func(dir string, bare, primary bool) {
		data, e := g.output(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--is-bare-repository")
		if ctx.Err() != nil {
			return
		}
		if errors.Is(e, exec.ErrNotFound) {
			fail(e)
			return
		}
		common, isBare, ok := strings.Cut(strings.TrimSpace(string(data)), "\n")
		if e != nil || !ok || common == "" {
			skipped.Add(1)
			return
		}
		if bare == (strings.TrimSpace(isBare) == "true") {
			record(Repo{ID: cleanGitDir(common), Path: dir, Bare: bare}, primary || bare)
		}
	}
	// contained has a panic end the scan with an error. The worker goes on:
	// others wait for it to count its folder and to take the next candidate.
	contained := func(work func()) {
		var err error
		defer func() {
			if err != nil {
				fail(err)
			}
		}()
		defer safego.Catch(&err)
		work()
	}
	for range discoverChecks {
		checks.Go(func() {
			for c := range checking {
				if ctx.Err() != nil {
					return
				}
				contained(func() { check(c.dir, c.bare, c.primary) })
			}
		})
	}
	submit := func(c candidate) {
		select {
		case checking <- c:
		case <-ctx.Done():
		}
	}
	read := func(dir string) {
		folder, e := os.Open(dir)
		if opts.Scanned != nil {
			opts.Scanned.Add(1)
		}
		if e != nil {
			skipped.Add(1)
			return
		}
		defer folder.Close()
		var subdirs []string
		hasHead, hasObjects := false, false
		// Only the final repository list needs sorting. Limit the number of
		// directory entries held at once, including in large generated folders.
		for ctx.Err() == nil {
			entries, err := folder.ReadDir(512)
			for _, entry := range entries {
				name := entry.Name()
				switch name {
				case ".git":
					if entry.IsDir() || entry.Type().IsRegular() {
						submit(candidate{dir: dir, primary: entry.IsDir()})
					}
				case "HEAD":
					hasHead = entry.Type().IsRegular()
				case "objects":
					hasObjects = entry.IsDir()
				}
				if entry.IsDir() && entry.Type()&fs.ModeSymlink == 0 && !discoverSkipped[name] {
					subdirs = append(subdirs, filepath.Join(dir, name))
				}
			}
			if hasHead && hasObjects {
				// A bare repository: its object database is not walked.
				submit(candidate{dir: dir, bare: true, primary: true})
				return
			}
			if err != nil {
				if err != io.EOF {
					skipped.Add(1)
				}
				break
			}
		}
		if len(subdirs) > 0 {
			mu.Lock()
			stack = append(stack, subdirs...)
			pending += len(subdirs)
			cond.Broadcast()
			mu.Unlock()
		}
	}
	var workers sync.WaitGroup
	for i := 0; i < discoverReaders; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				mu.Lock()
				for len(stack) == 0 && pending > 0 && fatal == nil && ctx.Err() == nil {
					cond.Wait()
				}
				if len(stack) == 0 || fatal != nil || ctx.Err() != nil {
					cond.Broadcast()
					mu.Unlock()
					return
				}
				dir := stack[len(stack)-1]
				stack[len(stack)-1] = ""
				stack = stack[:len(stack)-1]
				mu.Unlock()
				contained(func() { read(dir) })
				mu.Lock()
				pending--
				if pending == 0 {
					cond.Broadcast()
				}
				mu.Unlock()
			}
		}()
	}
	// A cancelled scan must wake workers waiting for work.
	stop := context.AfterFunc(ctx, func() { mu.Lock(); cond.Broadcast(); mu.Unlock() })
	defer stop()
	workers.Wait()
	close(checking)
	checks.Wait()
	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}
	if fatal != nil {
		return Discovery{}, fatal
	}
	out.Root = root
	out.Skipped = int(skipped.Load())
	sort.Slice(out.Repos, func(i, j int) bool { return out.Repos[i].Path < out.Repos[j].Path })
	return out, nil
}
