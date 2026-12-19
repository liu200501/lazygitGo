package repository

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"strings"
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

type HistoryChangeQuery struct {
	Text        string
	Occurrences bool
	Regex       bool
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
	if !query.Occurrences && strings.Contains(query.Text, "\n") {
		return page, fmt.Errorf("use occurrence count to search for multiple lines")
	}
	if !query.Since.IsZero() && !query.Until.IsZero() && query.Until.Before(query.Since) {
		return page, fmt.Errorf("the end time is before the start time")
	}
	scope := path.Clean(query.Path)
	if path.IsAbs(scope) || scope == ".." || strings.HasPrefix(scope, "../") || strings.ContainsRune(scope, 0) {
		return page, fmt.Errorf("enter a repository-relative path")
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
		args := []string{"--literal-pathspecs", "rev-list", "--stdin", "--no-merges", "--max-count=" + strconv.Itoa(historyChangeWindow+1), "--skip=" + strconv.Itoa(cursor.offset)}
		if !query.Since.IsZero() {
			args = append(args, "--since-as-filter="+query.Since.Format(time.RFC3339))
		}
		if !query.Until.IsZero() {
			args = append(args, "--until="+query.Until.Format(time.RFC3339))
		}
		if scope != "." {
			// Only the commits that touch the path can hold a hit, and Git finds
			// them from its commit-graph without reading the others.
			args = append(args, "--", scope)
		}
		output, err := s.historyChangeGit(ctx, cursor.revisions, args...)
		if err != nil {
			return page, err
		}
		candidates = strings.Fields(output)
	}
	filter := "-S" + query.Text
	if !query.Occurrences {
		pattern := query.Text
		if !query.Regex {
			pattern = regexp.QuoteMeta(pattern)
		}
		filter = "-G" + pattern
	}
	args := []string{"--literal-pathspecs", "log", "--stdin", "--no-walk=unsorted", "--no-show-signature",
		"--no-ext-diff", "--no-textconv", "--root", "--name-only", "-z",
		"--find-renames=" + strconv.Itoa(s.renameSimilarityThreshold) + "%",
		strings.Replace(commitLogFormat, "--format=", "--format=tformat:%x00", 1), filter, "--"}
	if query.Occurrences && query.Regex {
		args = append(args[:len(args)-1], "--pickaxe-regex", "--")
	}
	if scope != "." {
		args = append(args, scope)
	}
	remote := s.remote != nil
	batchSize := historyChangeBatch
	if remote {
		batchSize = historyChangeRemoteBatch
	}
	total := min(historyChangeWindow, len(candidates))
	chunks := (total + batchSize - 1) / batchSize
	type chunkResult struct {
		output string
		err    error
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
				result.output, result.err = s.historyChangeGit(searchCtx, strings.Join(batch, "\n")+"\n", args...)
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
		hits := historyChangeHits(result.output)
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
		output, err := s.historyChangeGit(ctx, "", "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		return strings.TrimSpace(output), err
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

func (s *gitSession) historyChangeGit(ctx context.Context, stdin string, args ...string) (string, error) {
	var stdout bytes.Buffer
	if err := s.historyChangeGitTo(ctx, stdin, &stdout, args...); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// historyChangeGitTo is historyChangeGit writing the output as Git makes it.
func (s *gitSession) historyChangeGitTo(ctx context.Context, stdin string, stdout io.Writer, args ...string) error {
	command := s.cmd.New(append([]string{"git", "--no-pager"}, args...)).DontLog()
	command.AddEnvVars("GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1")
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
		configureBackgroundCommand(cmd)
		err = cmd.Run()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("search code changes: %w%s", err, commandOutputSummary(stderr.String()))
	}
	return nil
}
