package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func jjCompareArgs(from, to string) []string {
	return []string{"diff", "--from", jjIDRevset(from), "--to", jjIDRevset(to)}
}

func (s *gitSession) jjComparePatch(ctx context.Context, from, to string, options DiffOptions, file *CommitFile) (Diff, error) {
	if options.ContextLines < 0 {
		return Diff{}, fmt.Errorf("diff context cannot be negative")
	}
	args := append(jjCompareArgs(from, to), "--git", "--context", strconv.Itoa(options.ContextLines))
	if options.IgnoreWhitespace {
		args = append(args, "--ignore-all-space")
	}
	if file != nil {
		args = append(args, "--", "root-file:"+jjQuote(file.Path))
		if file.PreviousPath != "" {
			args = append(args, "root-file:"+jjQuote(file.PreviousPath))
		}
	}
	patch, err := s.jjRead(ctx, args...)
	return Diff{Kind: "Compare", Patch: patch}, err
}

func (s *gitSession) jjCompareFiles(ctx context.Context, from, to string, options DiffOptions) ([]CommitFile, error) {
	if options.ContextLines < 0 {
		return nil, fmt.Errorf("diff context cannot be negative")
	}
	const template = `"{\"path\":" ++ json(path) ++ ",\"previous\":" ++ json(source.path()) ++ ",\"status\":" ++ json(status_char) ++ "}\n"`
	output, err := s.jjRead(ctx, append(jjCompareArgs(from, to), "-T", template)...)
	if err != nil {
		return nil, err
	}
	entries, err := parseJSONLines[jjFileEntry](output)
	if err != nil {
		return nil, err
	}
	files := make([]CommitFile, len(entries))
	for i, e := range entries {
		files[i] = CommitFile{Status: e.Status, Path: e.Path, LinesSkipped: true}
		if e.Previous != e.Path {
			files[i].PreviousPath = e.Previous
		}
	}
	if len(files) == 0 || len(files) > MaxLineStatsFiles {
		return files, nil
	}
	// jj diff templates expose paths but not numstat. Both renderers walk
	// the same ordered entries. Never interpret unquoted patch paths.
	options.ContextLines = 0
	diff, err := s.jjComparePatch(ctx, from, to, options, nil)
	if err != nil {
		return nil, err
	}
	index := -1
	hunk := false
	for line := range strings.SplitSeq(diff.Patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			index++
			hunk = false
		case strings.HasPrefix(line, "@@ "):
			hunk = true
		case hunk && index >= 0 && index < len(files):
			if strings.HasPrefix(line, "+") {
				files[index].LinesAdded++
			}
			if strings.HasPrefix(line, "-") {
				files[index].LinesDeleted++
			}
		}
	}
	for i := range files {
		if index+1 == len(files) {
			files[i].LinesSkipped = false
		} else {
			files[i].LinesAdded, files[i].LinesDeleted = 0, 0
		}
	}
	return files, nil
}
