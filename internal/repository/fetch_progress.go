package repository

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// FetchProgress is how far a fetch has got. Remote is empty until Git names
// the one it is on, which it only does when there are several.
type FetchProgress struct {
	Remote  string
	Phase   string
	Percent int
	Known   bool
	// Size is what has been downloaded, as Git writes it: "2.30 GiB".
	Size string
}

// ProgressFetchSession is an optional extension of Session: a fetch that says
// how far it has got and stops when its context is cancelled.
type ProgressFetchSession interface {
	// FetchWithProgress fetches remote, or every remote when it is empty.
	// report is called from another goroutine.
	FetchWithProgress(ctx context.Context, remote string, prune bool, report func(FetchProgress)) error
}

var fetchSizePattern = regexp.MustCompile(`\d+(?:\.\d+)? (?:bytes|KiB|MiB|GiB)`)

// fetchProgressWriter reads Git's progress lines, which end in a carriage
// return while they are being redrawn.
type fetchProgressWriter struct {
	pending []byte
	current FetchProgress
	report  func(FetchProgress)
}

func (w *fetchProgressWriter) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		index := bytes.IndexAny(w.pending, "\r\n")
		if index < 0 {
			if len(w.pending) > 4096 {
				w.pending = append(w.pending[:0], w.pending[len(w.pending)-4096:]...)
			}
			return len(p), nil
		}
		w.consume(strings.TrimSpace(string(w.pending[:index])))
		w.pending = w.pending[index+1:]
	}
}

func (w *fetchProgressWriter) consume(line string) {
	if name, ok := strings.CutPrefix(line, "Fetching "); ok {
		w.current = FetchProgress{Remote: name}
	} else if parsed, ok := parseCloneProgress(line); ok {
		w.current.Phase, w.current.Percent, w.current.Known = parsed.Phase, parsed.Percent, parsed.Known
		w.current.Size = fetchSizePattern.FindString(line)
	} else {
		return
	}
	if w.report != nil {
		w.report(w.current)
	}
}

func (s *gitSession) FetchWithProgress(ctx context.Context, remote string, prune bool, report func(FetchProgress)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote = strings.TrimSpace(remote)
	if strings.HasPrefix(remote, "-") {
		return fmt.Errorf("fetch: invalid remote name")
	}
	if s.jj.enabled() {
		if remote != "" {
			return s.FetchRemote(ctx, remote)
		}
		return s.Fetch(ctx)
	}
	args := []string{"git", "fetch", "--progress", "--no-write-fetch-head"}
	if prune {
		args = append(args, "--prune")
	}
	if remote == "" {
		args = append(args, "--all")
	} else {
		args = append(args, "--", remote)
	}
	if s.remote != nil {
		// Over SSH the output arrives at the end: cancellable, without figures.
		command, err := s.commandContext(ctx, args)
		if err != nil {
			return err
		}
		if _, err := s.runWithOutputContext(ctx, command.PromptOnCredentialRequest(nil)); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("fetch: %w", safeNetworkError(err, false))
		}
		return nil
	}

	original := s.cmd.New(args).GetCmd()
	command := exec.CommandContext(ctx, original.Path, original.Args[1:]...)
	command.Dir = original.Dir
	environment := original.Env
	if len(environment) == 0 {
		environment = os.Environ()
	}
	// Progress is read by its English words, and nothing may ask at a terminal.
	command.Env = append(append([]string(nil), environment...), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	routeWSLGit(command)
	configureBackgroundCommand(command)
	configureInterruptibleCommand(command)
	command.WaitDelay = 5 * time.Second
	diagnostics := &executil.BoundedOutput{Limit: cloneDiagnosticLimit}
	output := io.MultiWriter(diagnostics, &fetchProgressWriter{report: report})
	command.Stdout, command.Stderr = output, output

	objects := objectPackDirectory(ctx, command.Dir)
	before := temporaryPacks(objects)
	s.commandLog.logCommand(strings.Join(args, " "), false)
	err := command.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		removeAbandonedPacks(objects, before)
		return ctxErr
	}
	if err != nil {
		return fmt.Errorf("fetch: %w", safeNetworkError(cloneFailure("git fetch", err, diagnostics.String()), false))
	}
	return nil
}

// objectPackDirectory is where Git writes the packs it downloads, or "".
func objectPackDirectory(ctx context.Context, dir string) string {
	command := exec.CommandContext(ctx, "git", "rev-parse", "--git-path", "objects/pack")
	command.Dir = dir
	routeWSLGit(command)
	configureBackgroundCommand(command)
	output, err := command.Output()
	if err != nil {
		return ""
	}
	path := strings.TrimSpace(string(output))
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return path
}

// temporaryPacks are the unfinished downloads in directory, by size.
func temporaryPacks(directory string) map[string]int64 {
	found := map[string]int64{}
	if directory == "" {
		return found
	}
	names, _ := filepath.Glob(filepath.Join(directory, "tmp_*"))
	for _, name := range names {
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() {
			found[name] = info.Size()
		}
	}
	return found
}

// removeAbandonedPacks deletes the unfinished packs a cancelled fetch left:
// Git keeps them, and they can be gigabytes. Only files that appeared during
// the fetch and have stopped growing go, so another fetch's is left alone.
func removeAbandonedPacks(directory string, before map[string]int64) {
	first := temporaryPacks(directory)
	if len(first) == 0 {
		return
	}
	time.Sleep(time.Second)
	for name, size := range temporaryPacks(directory) {
		if _, existed := before[name]; !existed && first[name] == size {
			_ = os.Remove(name)
		}
	}
}
