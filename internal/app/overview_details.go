package app

import (
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	"os"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) toggleOverviewCommit(row overviewCommit) {
	o := a.overview
	if previous := o.detail; previous != nil {
		if previous.cancel != nil {
			previous.cancel()
		}
		o.detail = nil
		if previous.row.Repo == row.Repo && previous.row.Commit.Hash == row.Commit.Hash {
			return
		}
	}
	if w := a.workbench; w != nil && w.cv != nil {
		a.openWorkbenchDiffAt(w, row.Repo, row.Commit)
	}
	detail := &overviewCommitDetail{row: row}
	o.detail = detail
	if o.ctx == nil || a.opener == nil {
		return
	}
	ctx, cancel := context.WithTimeout(o.ctx, 15*time.Second)
	detail.cancel, detail.loading = cancel, true
	opener := a.opener
	go func() {
		defer a.recoverBackground()
		defer cancel()
		body, files, large, err := readOverviewCommitDetail(ctx, opener, row)
		a.update(func() {
			if a.overview != o || o.detail != detail {
				return
			}
			detail.loading, detail.cancel = false, nil
			detail.body, detail.files, detail.large = body, files, large
			detail.folders, detail.foldersOthers = overviewFolderSummary(files)
			if err != nil {
				detail.err = safeError(err)
			}
		})
	}()
}

type overviewCommitDetailSession interface {
	CommitMessage(context.Context, repository.Commit) (repository.CommitMessage, error)
	CommitFilesWithoutStats(context.Context, repository.Commit) ([]repository.CommitFile, error)
}

// readOverviewCommitDetail reads the description and the changed files. A
// commit over repository.LargeCommitFileLimit files is reported as large and
// lists none: working out a diff that size would freeze the page.
func readOverviewCommitDetail(ctx context.Context, opener repositoryOpener, row overviewCommit) (string, []repository.CommitFile, bool, error) {
	session, err := opener.Open(ctx, row.Repo)
	if err != nil {
		return "", nil, false, err
	}
	defer closeRepositorySession(session)
	reader, ok := session.(overviewCommitDetailSession)
	if !ok {
		return "", nil, false, nil
	}
	message, messageErr := reader.CommitMessage(ctx, row.Commit)
	var files []repository.CommitFile
	large := false
	if capped, ok := session.(repository.CappedCommitFilesSession); ok {
		files, large, err = capped.CommitFilesCapped(ctx, row.Commit)
		if large {
			files = nil
		}
	} else {
		files, err = reader.CommitFilesWithoutStats(ctx, row.Commit)
	}
	if err == nil {
		err = messageErr
	}
	return message.Description, files, large, err
}

func (a *app) overviewCommitPreview(o *overviewState, detail *overviewCommitDetail, made time.Time) {
	row := detail.row
	byline := made.Format("2006-01-02 15:04")
	if author := authorLabel(row.Commit.AuthorName, row.Commit.AuthorEmail); author != "" {
		byline += " · " + author
	}
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	muted := s.Of(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	search := func(query string) {
		o.query = query
		a.overviewSearchChanged(o)
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(6), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded).Children(func() {
		ui.Text(row.Commit.Subject).Style(s.FontWeight(s.Bold))
		services, hash, author := currentServices(), row.Commit.Hash, row.Commit.AuthorName
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(byline).Style(muted)
			if author != "" {
				flatIconButton("Show this author's commits", trf("Show only commits by %s", author), filterIcon, 13, 3, nil, func() {
					search(overviewSetAuthor(o.query, author))
				})
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(hash).Style(muted)
			flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 13, 3, nil,
				func() { a.notifyCopied(services, "commit hash", hash) })
		})
		if detail.loading {
			ui.Text(tr("Loading commit details…")).Style(s.TextColor(s.Palette.TextMuted))
		}
		if detail.err != "" {
			ui.Text(detail.err).Style(s.TextColor(s.Palette.Danger))
		}
		if detail.body != "" {
			// The whole description is readable; a long one scrolls in its own
			// bounded box instead of stretching the row.
			ui.ScrollView().Label(tr("Commit description")).Style(s.Width(s.Fill), s.MaxHeight(160)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0),
					themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t)+4, 0, 0) })).Children(func() {
					// The numbers in it are of another repository's issues
					// than the open one's.
					a.commitText(detail.body, issueRules{})
				})
			})
		}
		if detail.large {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), smallText(1))
					ui.Text(strconvCount(repository.LargeCommitFileLimit)+"+").Style(smallText(2), s.TextColor(s.Palette.TextMuted))
				})
				ui.Text(tr("This commit may be huge. Open its details to see more.")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			})
		} else if len(detail.files) > 0 {
			overviewPreviewFiles(detail)
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 0, 0)).Children(func() {
			quickAction := func(label, tooltip string, run func()) {
				button := navButtonBase().Label(label).Tooltip(tooltip).OnClick(handler(run))
				button.Style(s.Padding(4, 8), rounded, s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				button.Children(func() { ui.Text(label).Style(smallText(1)) })
			}
			if row.MR != "" {
				quickAction(tr("Same MR"), trf("Search every followed repository for %s", row.MR), func() { search(row.MR) })
			}
			flatIconButton("Download patch", "Save this commit as a .patch file", exportIcon, 16, 5, nil,
				func() { a.downloadOverviewPatch(row) })
			if row.Issue != "" {
				quickAction(tr("Same issue"), trf("Search every followed repository for %s", row.Issue), func() { search(row.Issue) })
			}
			ui.Box().Style(s.Grow(1))
			if w := a.workbench; w != nil {
				quickAction(tr("View diff"), tr("View diff"), func() { a.openWorkbenchDiffAt(w, row.Repo, row.Commit) })
				flatIconButton("Reveal in Workbench", "Reveal in Workbench", workbenchIcon, 16, 5, nil, func() { a.showRepositories(row.Repo) })
			}
			if a.openOverviewCommitTab != nil {
				flatIconButton("Open commit details", "Open this commit's full details in a tab", openInTabIcon, 16, 5, nil,
					func() { a.openOverviewCommitTab(row.Repo, row.Commit) })
			}
		})
	})
}

func overviewPreviewFiles(detail *overviewCommitDetail) {
	files := detail.files
	const rowHeight = 28
	const visibleRows = 5
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), smallText(1))
			ui.Text(strconvCount(len(files))).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
		})
		if len(detail.folders) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				for _, folder := range detail.folders {
					ui.Row().Tooltip(folder.Dir).Style(s.Padding(1, 6), rounded, s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
						ui.Text(overviewCount(path.Base(folder.Dir), folder.Files)).
							Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(220))
					})
				}
				if detail.foldersOthers > 0 {
					ui.Text(trf("+%d more files", detail.foldersOthers)).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
				}
			})
		}
		ui.ScrollView().Label(tr("Changed files")).Style(s.Width(s.Fill), s.Height(float32(min(len(files), visibleRows)*rowHeight+2)),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for i, file := range files {
					directory, name := path.Split(file.Path)
					tip := file.Path
					if file.PreviousPath != "" {
						tip = file.PreviousPath + " → " + file.Path
					}
					row := ui.Row().Tooltip(tip).Style(s.Width(s.Fill), s.Height(rowHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(8),
						themed(func(t *ui.Theme) s.Attr { return s.Padding(0, 8+scrollbarGutter(t), 0, 8) }))
					if i%2 != 0 {
						row.Style(s.Background(s.Palette.Surface))
					}
					row.Children(func() {
						tone := themed(func(t *ui.Theme) s.Attr {
							return s.TextColor(statusColor(t, repository.File{Added: file.Status == "A", Deleted: file.Status == "D"}))
						})
						ui.Box().Style(s.Width(22), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), rounded,
							themed(func(t *ui.Theme) s.Attr {
								return s.Background(statusColor(t, repository.File{Added: file.Status == "A", Deleted: file.Status == "D"}).Alpha(0.13))
							})).Children(func() {
							ui.Text(file.Status).Style(tone, smallText(2), s.SingleLine(true))
						})
						fileTypeMark(file.Path, 14, nil)
						ui.Text(name).Style(smallText(1), s.SingleLine(true), s.MinWidth(0))
						ui.Text(directory).Style(smallText(2), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
					})
				}
			})
		})
	})
}

func (a *app) openOverviewCommitInHistory(commit repository.Commit) {
	a.closeCommitFilter()
	if a.fileHistoryOpen {
		a.closeFileHistory()
	}
	a.closeDiffFullscreen()
	a.cancelCommitSelection()
	query := &a.historyFilter
	query.reset()
	a.clearHistoryFolds()
	query.applied = repository.CommitFilter{Query: commit.Hash}
	query.draft = query.applied
	query.limit = repository.SnapshotCommitLimit
	query.matches = []repository.Commit{commit}
	a.setWorkspaceTab(sectionHistory)
	a.commitList.Choose(0)
	a.commitList.ScrollTo(0, s.Start)
}

type overviewPatchSession interface {
	CommitPatch(context.Context, repository.Commit) (string, error)
}

// downloadOverviewPatch asks where to save first, so cancelling costs nothing,
// then has Git format the commit and writes it. Both steps run off the UI
// goroutine: a huge commit can take a while and must not freeze the page.
func (a *app) downloadOverviewPatch(row overviewCommit) {
	opener := a.opener
	if opener == nil {
		return
	}
	name := sanitizeOverviewFileName(row.Commit.ShortHash + "-" + row.Commit.Subject)
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save patch"),
		DefaultPath: name + ".patch",
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}}},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err != nil {
			a.update(func() { a.notify("error", "Could not save the patch", safeError(err)) })
			return
		}
		if target == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		session, err := opener.Open(ctx, row.Repo)
		var patch string
		if err == nil {
			defer closeRepositorySession(session)
			reader, ok := session.(overviewPatchSession)
			if !ok {
				err = errors.New("this repository cannot export patches")
			} else {
				patch, err = reader.CommitPatch(ctx, row.Commit)
			}
		}
		if err == nil {
			err = os.WriteFile(target, []byte(patch), 0o644)
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save the patch", safeError(err))
				return
			}
			a.notifySaved("Saved the patch", target)
		})
	}()
}

// sanitizeOverviewFileName keeps a commit subject usable as a file name.
func sanitizeOverviewFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			return '-'
		case r == ' ':
			return '-'
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 60 {
		name = string(runes[:60])
	}
	return strings.Trim(name, "-.")
}

// exportOverview saves the commits loaded for the current search or filter.
// Only loaded rows are written: the export never reads more history.
func (a *app) exportOverview(o *overviewState) {
	rows := append([]overviewCommit(nil), o.visibleCommits()...)
	if len(rows) == 0 {
		return
	}
	names := make(map[string]string, len(o.followed()))
	for _, repo := range o.followed() {
		names[repo.Path] = repo.displayName()
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export commits"),
		DefaultPath: "overview.md",
		ButtonLabel: tr("Save"),
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md"}},
			{Name: "CSV", Extensions: []string{"csv"}},
		},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err == nil && target != "" {
			err = os.WriteFile(target, overviewExport(target, rows, names), 0o644)
		}
		a.update(func() {
			switch {
			case err != nil:
				a.notify("error", "Could not export the commits", safeError(err))
			case target != "":
				a.notifySaved(trf("Exported %d commits", len(rows)), target)
			}
		})
	}()
}
