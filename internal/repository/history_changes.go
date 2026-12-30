package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const (
	// A page scans this many commits unless it finds historyChangeLimit hits
	// first. Large repositories hold tens of thousands of commits, and each page
	// ends with a manual "Continue", so a small window made a rare string cost
	// hundreds of clicks. The page timeout still ends a slow one gracefully
	// with a resumable partial result.
	historyChangeWindow = 20000
	historyChangeLimit  = 50
	// A chunk is the commits one Git process searches. Git's diff-based search
	// reads about two thousand commits a second on one core, so chunks run side
	// by side, up to historyChangeWorkers at a time, and their hits are taken in
	// history order. Over SSH every chunk is a round trip, so fewer run at once.
	historyChangeBatch       = 1000
	historyChangeRemoteBatch = 2000
	historyChangeRemoteWorks = 2
)

// historyChangeWorkers is how many chunks are searched at once.
func historyChangeWorkers(remote bool) int {
	if remote {
		return historyChangeRemoteWorks
	}
	return max(2, min(runtime.NumCPU(), 8))
}

// ErrSearchTextTooLong says Git cannot take that much text to search for.
var ErrSearchTextTooLong = errors.New("search code changes: the text is too long")

// spacelessLimit is how many places a text ignoring whitespace may allow
// blanks in: the regular expressions of macOS run out of memory past a few
// thousand more.
const spacelessLimit = 4000

// spacelessLineLimit is the most such places a text may have and still be
// looked for within single lines.
const spacelessLineLimit = 500

// searchArgumentLimit is the longest argument Git can be started with.
func searchArgumentLimit() int {
	if runtime.GOOS == "windows" {
		return 30000
	}
	return 100000
}

type HistoryChangeQuery struct {
	Text        string
	Occurrences bool
	Regex       bool
	// IgnoreSpace matches the text however the code is spaced or wrapped. It
	// has no effect on a regular expression.
	IgnoreSpace bool
	Path        string
	Ref         string
	AllBranches bool
	Since       time.Time
	Until       time.Time
}

// HistoryChangeCursor pins the refs and the position in their candidate walk.
type HistoryChangeCursor struct {
	revisions string
	offset    int
	// paths are the searched path and its earlier names, NUL between them.
	paths string
}

type HistoryChangeHit struct {
	Commit Commit
	// Path is the first matching file, the one the diff opens on. Files lists
	// every file whose change matched, Path included.
	Path  string
	Files []string
}

type HistoryChangePage struct {
	Hits    []HistoryChangeHit
	Scanned int
	More    bool
	Start   HistoryChangeCursor
	Next    HistoryChangeCursor
}

type HistoryChangeSession interface {
	SearchHistoryChanges(context.Context, HistoryChangeQuery, HistoryChangeCursor, func(HistoryChangePage)) (HistoryChangePage, error)
}

// SearchHistoryChanges bounds the candidate walk separately from the number of
// hits. Only the selected candidate IDs are passed to Git's diff-based search.
func (s *gitSession) SearchHistoryChanges(ctx context.Context, query HistoryChangeQuery, cursor HistoryChangeCursor, publish func(HistoryChangePage)) (HistoryChangePage, error) {
	page := HistoryChangePage{Start: cursor, Next: cursor, More: true}
	if query.Text == "" || strings.ContainsRune(query.Text, 0) {
		return page, fmt.Errorf("enter valid text to search")
	}
	spaceless := query.IgnoreSpace && !query.Regex
	if !query.Occurrences && !spaceless && strings.Contains(query.Text, "\n") {
		return page, fmt.Errorf("use occurrence count to search for multiple lines")
	}
	if !query.Since.IsZero() && !query.Until.IsZero() && query.Until.Before(query.Since) {
		return page, fmt.Errorf("the end time is before the start time")
	}
	scope := path.Clean(query.Path)
	if path.IsAbs(scope) || scope == ".." || strings.HasPrefix(scope, "../") || strings.ContainsRune(scope, 0) {
		return page, fmt.Errorf("enter a repository-relative path")
	}
	passes, err := newSearchPasses(query)
	if err != nil {
		return page, err
	}
	var candidates []string
	if s.jj.enabled() {
		// jj names the commits: the working copy and the old versions of
		// rewritten changes are not reachable from any Git ref.
		if cursor.revisions == "" {
			revisions, err := s.jjHistoryChangeCandidates(ctx, query)
			if err != nil || revisions == "" {
				page.More = err != nil
				return page, err
			}
			cursor.revisions = revisions
			page.Start, page.Next = cursor, cursor
		}
		all := strings.Fields(cursor.revisions)
		candidates = all[min(cursor.offset, len(all)):]
		candidates = candidates[:min(len(candidates), historyChangeWindow+1)]
	} else {
		if cursor.revisions == "" {
			revisions, err := s.historyChangeRevisions(ctx, query)
			if err != nil || revisions == "" {
				page.More = err != nil
				return page, err
			}
			cursor.revisions = revisions
			page.Start, page.Next = cursor, cursor
		}
		list := func(names []string) (string, error) {
			args := []string{"--literal-pathspecs", "rev-list", "--stdin", "--max-count=" + strconv.Itoa(historyChangeWindow+1), "--skip=" + strconv.Itoa(cursor.offset)}
			if !query.Since.IsZero() {
				args = append(args, "--since-as-filter="+query.Since.Format(time.RFC3339))
			}
			if !query.Until.IsZero() {
				args = append(args, "--until="+query.Until.Format(time.RFC3339))
			}
			if len(names) > 0 {
				// Only the commits that touch the path can hold a hit, and Git
				// finds them from its commit-graph without reading the others.
				// All of them: a branch whose change a merge threw away is left
				// out of the simplified history.
				args = append(append(args, "--full-history", "--parents", "--"), names...)
			}
			return s.historyChangeGit(ctx, cursor.revisions, args...)
		}
		var output string
		switch {
		case scope == ".":
			output, err = list(nil)
		case cursor.paths != "":
			output, err = list(strings.Split(cursor.paths, "\x00"))
		default:
			// Looking for earlier names walks the history as listing the
			// commits does, so both go at once: most files were never renamed.
			type listed struct {
				output string
				err    error
			}
			early := make(chan listed, 1)
			go func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						safego.Report(recovered)
						early <- listed{err: fmt.Errorf("history search panic: %v", recovered)}
					}
				}()
				output, err := list([]string{scope})
				early <- listed{output, err}
			}()
			names, failed := s.historyChangeNames(ctx, cursor.revisions, scope, func() {
				if publish != nil {
					publish(page)
				}
			})
			first := <-early
			if failed != nil {
				return page, failed
			}
			cursor.paths = strings.Join(names, "\x00")
			page.Start, page.Next = cursor, cursor
			output, err = first.output, first.err
			if len(names) > 1 && err == nil {
				if publish != nil {
					publish(page)
				}
				output, err = list(names)
			}
		}
		if err != nil {
			return page, err
		}
		// With --parents the parents follow each commit on its line.
		for line := range strings.Lines(output) {
			if hash, _, _ := strings.Cut(strings.TrimSpace(line), " "); hash != "" {
				candidates = append(candidates, hash)
			}
		}
	}
	args := []string{"--literal-pathspecs", "log", "--stdin", "--no-walk=unsorted", "--no-show-signature",
		"--no-ext-diff", "--no-textconv", "--root", "--name-only", "-z", "--remerge-diff",
		"--find-renames=" + strconv.Itoa(s.renameSimilarityThreshold) + "%",
		strings.Replace(commitLogFormat, "--format=", "--format=tformat:%x00", 1)}
	paths := []string{"--"}
	switch {
	case cursor.paths != "":
		paths = append(paths, strings.Split(cursor.paths, "\x00")...)
	case scope != ".":
		paths = append(paths, scope)
	}
	remote := s.remote != nil
	batchSize := historyChangeBatch
	if remote {
		batchSize = historyChangeRemoteBatch
	}
	total := min(historyChangeWindow, len(candidates))
	chunks := (total + batchSize - 1) / batchSize
	type chunkResult struct {
		hits map[string]HistoryChangeHit
		err  error
	}
	results := make([]chan chunkResult, chunks)
	for i := range results {
		results[i] = make(chan chunkResult, 1)
	}
	searchCtx, stop := context.WithCancel(ctx)
	defer stop()
	// A permit is held from a chunk's start until the page has taken its
	// result, so the search never runs further ahead than the workers.
	permits := make(chan struct{}, historyChangeWorkers(remote))
	go func() {
		acquired, launched := 0, 0
		defer func() {
			if recovered := recover(); recovered != nil {
				safego.Report(recovered)
				result := chunkResult{err: fmt.Errorf("history search panic: %v", recovered)}
				// Complete the producer's protocol so the page is not left
				// waiting for results or permits that would never arrive.
				for i := launched; i < chunks; i++ {
					if i >= acquired {
						select {
						case permits <- struct{}{}:
						case <-searchCtx.Done():
							return
						}
					}
					select {
					case results[i] <- result:
					case <-searchCtx.Done():
						return
					}
				}
			}
		}()
		for i := 0; i < chunks; i++ {
			select {
			case permits <- struct{}{}:
				acquired++
			case <-searchCtx.Done():
				return
			}
			go func(i int) {
				var result chunkResult
				defer func() {
					if recovered := recover(); recovered != nil {
						safego.Report(recovered)
						result.err = fmt.Errorf("history search panic: %v", recovered)
					}
					results[i] <- result
				}()
				batch := candidates[i*batchSize : min((i+1)*batchSize, total)]
				result.hits, result.err = s.searchHistoryBatch(searchCtx, batch, args, passes, paths)
			}(i)
			launched = i + 1
		}
	}()
	for i := 0; i < chunks; i++ {
		if err := ctx.Err(); err != nil {
			return page, err
		}
		var result chunkResult
		select {
		case result = <-results[i]:
		case <-ctx.Done():
			return page, ctx.Err()
		}
		<-permits
		if err := ctx.Err(); err != nil {
			return page, err
		}
		if result.err != nil {
			return page, result.err
		}
		batch := candidates[i*batchSize : min((i+1)*batchSize, total)]
		hits := result.hits
		for _, hash := range batch {
			page.Scanned++
			if hit, ok := hits[hash]; ok {
				page.Hits = append(page.Hits, hit)
				if len(page.Hits) == historyChangeLimit {
					break
				}
			}
		}
		page.Next.offset = cursor.offset + page.Scanned
		page.More = page.Scanned < len(candidates)
		if publish != nil {
			// Later chunks only append. Restrict capacity for the consumer.
			progress := page
			progress.Hits = progress.Hits[:len(progress.Hits):len(progress.Hits)]
			publish(progress)
		}
		if len(page.Hits) == historyChangeLimit {
			break
		}
	}
	page.More = page.Scanned < len(candidates)
	return page, nil
}

// searchHistoryBatch runs the passes over the commits and puts together what
// they find.
func (s *gitSession) searchHistoryBatch(ctx context.Context, commits, args []string, passes searchPasses, paths []string) (map[string]HistoryChangeHit, error) {
	run := func(commits []string, filters [][]string) ([]map[string]HistoryChangeHit, error) {
		found := make([]map[string]HistoryChangeHit, len(filters))
		failed := make([]error, len(filters))
		one := func(i int) {
			output, err := s.historyChangeGitEnv(ctx, passes.env, strings.Join(commits, "\n")+"\n", slices.Concat(args, filters[i], paths)...)
			found[i], failed[i] = historyChangeHits(output), err
		}
		// An SSH server limits how many commands run at once.
		if s.remote != nil || len(filters) == 1 {
			for i := range filters {
				one(i)
			}
		} else {
			var group sync.WaitGroup
			slots := make(chan struct{}, 3)
			for i := range filters {
				slots <- struct{}{}
				group.Go(func() {
					defer func() { <-slots }()
					defer func() {
						if recovered := recover(); recovered != nil {
							safego.Report(recovered)
							failed[i] = fmt.Errorf("history search panic: %v", recovered)
						}
					}()
					one(i)
				})
			}
			group.Wait()
		}
		return found, errors.Join(failed...)
	}
	filters := passes.all
	if passes.gate != nil {
		filters = append(slices.Clip(filters), passes.gate)
	}
	found, err := run(commits, filters)
	if err != nil {
		return nil, err
	}
	if passes.gate != nil {
		gated := found[len(found)-1]
		found = found[:len(found)-1]
		var within []string
		for _, hash := range commits {
			if _, ok := gated[hash]; ok {
				within = append(within, hash)
			}
		}
		if len(within) > 0 && len(passes.wide) > 0 {
			more, err := run(within, passes.wide)
			if err != nil {
				return nil, err
			}
			found = append(found, more...)
		}
	}
	all := map[string]HistoryChangeHit{}
	for _, hits := range found {
		for hash, hit := range hits {
			if earlier, ok := all[hash]; ok {
				for _, file := range hit.Files {
					if !slices.Contains(earlier.Files, file) {
						earlier.Files = append(earlier.Files, file)
					}
				}
				hit = earlier
			}
			all[hash] = hit
		}
	}
	return all, nil
}

func historyChangeHits(output string) map[string]HistoryChangeHit {
	hits := make(map[string]HistoryChangeHit)
	// Git terminates paths with NUL. A second NUL starts the next commit's
	// format, so filenames containing newlines or whitespace stay intact.
	for _, record := range strings.Split(strings.TrimPrefix(output, "\x00"), "\x00\x00") {
		header, paths, ok := strings.Cut(record, "\x00\n")
		if !ok {
			continue
		}
		commits := parseCommitLog(header)
		var files []string
		for _, file := range strings.Split(paths, "\x00") {
			if file != "" {
				files = append(files, file)
			}
		}
		if len(commits) == 1 && len(files) > 0 {
			hits[commits[0].Hash] = HistoryChangeHit{Commit: commits[0], Path: files[0], Files: files}
		}
	}
	return hits
}

func (s *gitSession) historyChangeRevisions(ctx context.Context, query HistoryChangeQuery) (string, error) {
	if query.AllBranches {
		out, err := s.historyChangeGit(ctx, "", "for-each-ref", "--format=%(objectname)", "refs/heads", "refs/remotes")
		return out, err
	}
	ref := strings.TrimSpace(query.Ref)
	if ref == "" {
		ref = "HEAD"
	}
	from, to, ranged := strings.Cut(ref, "..")
	if !ranged {
		to = from
	}
	resolve := func(ref string) (string, error) {
		if ref == "" || strings.HasPrefix(ref, "-") || strings.HasPrefix(ref, ".") {
			return "", fmt.Errorf("invalid revision %q", ref)
		}
		return s.resolveHistoryRef(ctx, ref)
	}
	end, err := resolve(to)
	if err != nil {
		if ctx.Err() == nil && ref == "HEAD" && s.isUnbornBranch("HEAD") {
			return "", nil
		}
		return "", err
	}
	if !ranged {
		return end + "\n", nil
	}
	start, err := resolve(from)
	if err != nil {
		return "", err
	}
	return end + "\n^" + start + "\n", nil
}

// A typed remote such as origin/main means the remote-tracking branch,
// even if a local tag or branch has the same short name. Explicit refs
// stay explicit. Return the object ID to keep a search on one revision.
func (s *gitSession) resolveHistoryRef(ctx context.Context, ref string) (string, error) {
	resolve := func(name string) (string, error) {
		out, err := s.historyChangeGit(ctx, "", "rev-parse", "--verify", "--end-of-options", name+"^{commit}")
		return strings.TrimSpace(out), err
	}
	if !strings.HasPrefix(ref, "refs/") && strings.Contains(ref, "/") {
		if tip, err := resolve("refs/remotes/" + ref); err == nil {
			return tip, nil
		}
	}
	return resolve(ref)
}

func (s *gitSession) historyChangeGit(ctx context.Context, stdin string, args ...string) (string, error) {
	return s.historyChangeGitEnv(ctx, nil, stdin, args...)
}

func (s *gitSession) historyChangeGitEnv(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	var stdout bytes.Buffer
	if err := s.historyChangeGitTo(ctx, env, stdin, &stdout, args...); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// historyChangeGitTo is historyChangeGit writing the output as Git makes it.
func (s *gitSession) historyChangeGitTo(ctx context.Context, env []string, stdin string, stdout io.Writer, args ...string) error {
	if err := s.gitTo(ctx, env, stdin, stdout, args...); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("search code changes: %w", err)
	}
	return nil
}

// gitTo runs Git until ctx ends, writing its output as Git makes it.
func (s *gitSession) gitTo(ctx context.Context, env []string, stdin string, stdout io.Writer, args ...string) error {
	command := s.cmd.New(append([]string{"git", "--no-pager"}, args...)).DontLog()
	command.AddEnvVars(append([]string{"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1"}, env...)...)
	if err := s.jj.guard(command.Args()); err != nil {
		return err
	}
	command.SetStdin(stdin)
	built := command.GetCmd()
	var stderr bytes.Buffer
	var err error
	if s.remote != nil {
		err = s.remote.execute(ctx, command, built.Stdin, stdout, &stderr)
	} else {
		cmd := exec.CommandContext(ctx, built.Path, built.Args[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdin = built.Dir, built.Env, built.Stdin
		cmd.Stdout, cmd.Stderr = stdout, &stderr
		routeWSLGit(cmd)
		configureBackgroundCommand(cmd)
		err = cmd.Run()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%w%s", err, commandOutputSummary(stderr.String()))
	}
	return nil
}
