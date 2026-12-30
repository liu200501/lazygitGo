package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type editorScope int

const (
	scopeWorkspace editorScope = iota
	scopeOpen
	scopeChanged
	scopeStaged
	scopeUnstaged
	scopeUnreviewed
	scopeMain
	scopeBookmarked
	scopeTags
	scopeAdded
	scopeRemoved
	scopeBoth
)

func (a *app) editorScopeSelector(files bool) {
	names := []string{tr("All files"), tr("Open files on disk"), tr("Changed files"), tr("Staged files"), tr("Unstaged files"), tr("Unreviewed files"), tr("Files changed from main to HEAD"), tr("Bookmarked files"), tr("Comment tags (TODO, FIXME…)"), tr("Added lines"), tr("Removed lines"), tr("Added and removed lines")}
	selected, label := &a.code.scope, tr("Search scope")
	if !files {
		names[scopeOpen] = tr("Open tabs")
	}
	if files {
		selected, label = &a.code.explorer.scope, tr("Filter files")
		names = names[:scopeTags]
	}
	if a.editorOnlyWorkspace() {
		names = names[:2]
	}
	choice := bindFunc(func() string { return names[min(int(*selected), len(names)-1)] }, func(name string) {
		i := slices.Index(names, name)
		if i < 0 {
			return
		}
		if files {
			a.setExplorerScope(editorScope(i))
			return
		}
		a.code.scope = editorScope(i)
		a.code.searchReplaceOpen = false
		a.code.searchReplaceError = ""
		a.code.searchReplaceStatus = ""
		a.beginCodeSearch()
	})
	// Keep the native select trigger and its keyboard and popup behavior.
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		recordedButton(selectField(choice, names)).Label(label).Style(s.TextColor(s.Transparent))
		// Reserve the arrow on the right. The label gives up space before the badge.
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Left(34), s.Right(33), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Text(choice).PassThrough(true).Style(s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			count := ui.NewMemo(live(func() string { return a.editorScopeCount(files) }))
			ui.Show(func() bool { return count.Get() != "" }, func() {
				pillBadge(count.Get).PassThrough(true).Style(s.NoShrink(true))
			})
		})
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Left(11), s.Top(0), s.Bottom(0), s.Align(s.Center)).Children(func() {
			ui.Icon(filterIcon).PassThrough(true).Style(s.FontSize(15), themed(func(t *ui.Theme) s.Attr {
				if t.Dark {
					return s.TextColor(s.RGB(255, 255, 255))
				}
				return s.TextColor(s.Palette.Text)
			}))
		})
	})
}

// readOnlySearch says a scope's results are not the plain text of the query, so
// they cannot be replaced: diff lines, and comment tags found by a pattern.
func (s editorScope) readOnlySearch() bool { return s == scopeTags || s >= scopeAdded }

// codeTagMenu is the second menu of the Search tab's tag scope: which tag it
// looks for, or all of them.
func (a *app) codeTagMenu() {
	choices := codeTagChoices()
	choice := bindFunc(func() string {
		for i, tag := range codeTags {
			if tag.name == a.code.searchTag {
				return choices[i+1]
			}
		}
		return tr(choices[0])
	}, func(name string) {
		i := slices.Index(choices, name)
		if i < 0 {
			return
		}
		a.code.searchTag = ""
		if i > 0 {
			a.code.searchTag = codeTags[i-1].name
		}
		a.beginCodeSearch()
	})
	ui.Show(live(func() bool { return a.code.scope == scopeTags }), func() {
		recordedButton(selectField(choice, choices)).Label(tr("Comment tag")).Style(s.Width(s.Fill))
	})
}

func (a *app) scopedEditorFiles(scope editorScope) []repository.File {
	var files []repository.File
	if scope == scopeBookmarked {
		for _, path := range a.bookmarkedFilePaths() {
			files = append(files, repository.File{Path: path})
		}
		return files
	}
	if scope == scopeOpen {
		seen := map[string]bool{}
		for _, p := range a.code.allTabs() {
			if validCodeRelativePath(p) && !isScratchCodePath(p) && !seen[p] {
				files = append(files, repository.File{Path: p})
				seen[p] = true
			}
		}
		return files
	}
	for _, f := range a.snapshot.Files {
		if !a.matchesEditorScope(f, scope) {
			continue
		}
		files = append(files, f)
	}
	return files
}

type editorPatchMatch struct {
	patch      *editor.FilePatch
	hunk       int
	sign, kind string
}
type editorDiffReader interface {
	Diff(context.Context, repository.File, repository.DiffOptions) (repository.Diff, error)
}

func searchEditorDiff(ctx context.Context, reader editorDiffReader, files []repository.File, scope editorScope, opts flit.Options, limit int) ([]flit.Match, error) {
	expr, err := opts.RegularExpression()
	if err != nil {
		return nil, err
	}
	if reader == nil {
		return nil, fmt.Errorf("diff search unavailable")
	}
	var hits []flit.Match
	for _, file := range files {
		if !opts.PathIncluded(file.Path) {
			continue
		}
		sides := []repository.File{file}
		if file.Staged && file.Unstaged {
			staged := file
			staged.Unstaged = false
			sides = append(sides, staged)
		}
		for _, side := range sides {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			d, err := reader.Diff(ctx, side, repository.DiffOptions{ContextLines: 3})
			if err != nil {
				return nil, err
			}
			if d.Patch == "" {
				continue
			}
			patches, err := editor.ParsePatch(d.Patch)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file.Path, err)
			}
			for i := range patches {
				p := &patches[i]
				run := -1
				for _, h := range p.Hunks {
					inRun := false
					old, newLine := h.OldStart, h.NewStart
					for _, raw := range h.Lines {
						if ctx.Err() != nil {
							return nil, ctx.Err()
						}
						if raw == "" {
							continue
						}
						if raw[0] == ' ' {
							inRun = false
						}
						if !inRun && (raw[0] == '+' || raw[0] == '-') {
							run++
							inRun = true
						}
						var n int
						switch raw[0] {
						case ' ':
							old++
							newLine++
							continue
						case '+':
							n = newLine
							newLine++
							if scope == scopeRemoved {
								continue
							}
						case '-':
							n = old
							old++
							if scope == scopeAdded {
								continue
							}
						default:
							continue
						}
						line := strings.TrimSuffix(raw[1:], "\r")
						for _, r := range flit.LineRanges(line, opts, expr) {
							hits = append(hits, flit.Match{Path: file.Path, Line: n, Column: r[0] + 1, Text: flit.Snippet(line, r[0]), Attached: &editorPatchMatch{p, run, raw[:1], d.Kind}})
							if len(hits) >= limit {
								return hits, nil
							}
						}
					}
				}
			}
		}
	}
	return hits, nil
}

type editorCompareReader interface {
	CompareFiles(context.Context, string, string, repository.DiffOptions) ([]repository.CommitFile, error)
}

func editorMainPaths(ctx context.Context, reader editorCompareReader) ([]string, error) {
	if reader == nil {
		return nil, fmt.Errorf("branch comparison unavailable")
	}
	files, err := reader.CompareFiles(ctx, "main", "HEAD", repository.DiffOptions{})
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !strings.HasPrefix(f.Status, "D") {
			paths = append(paths, f.Path)
		}
	}
	return paths, nil
}

// Limit bulk edits to files that actually appeared in the completed search.
// Open tabs, review flags and Git status can change before confirmation.
func (a *app) editorReplaceTargets() map[string]bool {
	if a.code.scope == scopeWorkspace {
		return nil
	}
	allowed := map[string]bool{}
	for _, match := range a.code.searchResults {
		allowed[match.Path] = true
	}
	return allowed
}

func (a *app) matchesEditorScope(f repository.File, scope editorScope) bool {
	switch scope {
	case scopeStaged:
		return f.Staged
	case scopeUnstaged:
		return f.Unstaged
	case scopeUnreviewed:
		return !a.review.files[f.Path]
	default:
		return true
	}
}

// Count files in the selected scope, independently of the typed query.
func (a *app) editorScopeCount(explorer bool) string {
	scope := a.code.scope
	if explorer {
		scope = a.code.explorer.scope
	}
	if scope == scopeWorkspace || scope == scopeTags {
		return ""
	}
	folder := a.code.searchFolder
	if explorer || scope == scopeMain {
		paths := a.code.explorer.paths
		if scope == scopeMain {
			if a.code.mainScope == nil || !a.code.mainScope.ready {
				return ""
			}
			paths = a.code.mainScope.paths
		}
		if folder == "" {
			return strconv.Itoa(len(paths))
		}
		n := 0
		for _, p := range paths {
			if codePathWithin(p, folder) {
				n++
			}
		}
		return strconv.Itoa(n)
	}
	if scope == scopeOpen && folder == "" {
		return strconv.Itoa(len(a.code.allTabs()))
	}
	files := a.snapshot.Files
	if scope == scopeOpen || scope == scopeBookmarked {
		files = a.scopedEditorFiles(scope)
	}
	seen := map[string]bool{}
	for _, f := range files {
		if !a.matchesEditorScope(f, scope) || folder != "" && !codePathWithin(f.Path, folder) {
			continue
		}
		if scope < scopeAdded && f.Deleted {
			continue
		}
		if scope >= scopeAdded {
			added := f.LinesAdded+f.StagedLinesAdded+f.UnstagedLinesAdded > 0 || f.Added || !f.Tracked
			removed := f.LinesDeleted+f.StagedLinesDeleted+f.UnstagedLinesDeleted > 0 || f.Deleted
			if !(scope != scopeRemoved && added || scope != scopeAdded && removed) {
				continue
			}
		}
		seen[f.Path] = true
	}
	return strconv.Itoa(len(seen))
}
