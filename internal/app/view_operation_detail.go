package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// operationView is what the window keeps of one jj operation read as parts:
// the commit and the file whose changes the diff shows.
type operationView struct {
	changes repository.OperationChanges
	commit  int
	file    int
	diff    *editor.DiffState
}

// startOperationView picks the commit to show first: the newest version the
// operation made that has changes of its own.
func (a *app) startOperationView(changes repository.OperationChanges) *operationView {
	view := &operationView{changes: changes, commit: -1}
	for i, commit := range changes.Commits {
		if commit.Added && len(commit.Files) > 0 {
			view.commit = i
			break
		}
	}
	if view.commit < 0 {
		for i, commit := range changes.Commits {
			if len(commit.Files) > 0 {
				view.commit = i
				break
			}
		}
	}
	if view.commit < 0 && len(changes.Commits) > 0 {
		view.commit = 0
	}
	a.buildOperationDiff(view)
	return view
}

// buildOperationDiff makes the diff of the chosen file with the diff viewer
// that History uses.
func (a *app) buildOperationDiff(view *operationView) {
	view.diff = nil
	if view.commit < 0 || view.commit >= len(view.changes.Commits) {
		return
	}
	files := view.changes.Commits[view.commit].Files
	if view.file < 0 || view.file >= len(files) {
		return
	}
	file := files[view.file]
	state, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: file.Path},
		repository.Diff{Patch: file.Patch}, repository.DiffOptions{})
	if err == nil {
		view.diff = state
	}
}

// operationDetailBody draws an operation as parts: what it was, the commits it
// added and hid, and the changes of the one chosen.
func (a *app) operationDetailBody(id repository.OperationID, view *operationView) {
	changes := view.changes
	muted := s.TextColor(s.Palette.TextMuted)
	mono := s.Font(a.settings.BufferFont)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(10)).Children(func() {
		title := strings.SplitN(changes.Description, "\n", 2)[0]
		if title != "" {
			ui.Text(title).Selectable().Style(s.FontWeight(s.Bold), s.FontSize(15))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(changes.ID).Selectable().Style(mono, smallText(1))
			flatIconButton("Copy operation ID", "Copy operation ID", copyIcon, 13, 3, nil, func() {
				a.notifyCopied(currentServices(), "operation ID", string(id))
			})
			ui.Text(changes.When).Selectable().Style(muted, smallText(1))
		})
		if changes.Args != "" {
			ui.Text(changes.Args).Selectable().Style(mono, muted, smallText(1))
		}
		if len(changes.Commits) > 0 {
			ui.Text(tr("Changed commits")).Style(s.FontWeight(s.Bold), smallText(1))
			ui.ScrollView().Style(s.MaxHeight(170), s.NoShrink(true)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					for i, commit := range changes.Commits {
						a.operationCommitRow(view, i, commit)
					}
					if changes.MoreCommits > 0 {
						ui.Text(trf("%d more commits are not shown", changes.MoreCommits)).
							Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(2, 8))
					}
				})
			})
			a.operationFiles(view)
		}
		for _, section := range changes.Sections {
			// The working copy's move repeats the commit rows above it.
			if strings.HasPrefix(section.Title, "Changed working copy") && len(changes.Commits) > 0 {
				continue
			}
			if section.Title != "" {
				ui.Text(section.Title).Style(s.FontWeight(s.Bold), smallText(1))
			}
			a.operationSectionLines(section.Lines)
		}
	})
}

func (a *app) operationCommitRow(view *operationView, index int, commit repository.OperationChange) {
	chosen := liveBool(func() bool { return view.commit == index })
	row := navButtonBase().Label(commit.ChangeID + " " + commit.Subject).Checked(chosen)
	row.Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 8),
		restyled(func(t *ui.Theme) s.Attr {
			radius := s.Radius(max(t.Radius-2, 0))
			if chosen() {
				return s.Of(radius, s.Background(t.Accent.Alpha(0.14)))
			}
			return s.Of(radius, s.Hover(s.Background(t.SurfaceHover)))
		}))
	row.OnClick(handler(func() {
		if view.commit == index {
			return
		}
		view.commit, view.file = index, 0
		a.buildOperationDiff(view)
	}))
	row.Children(func() {
		marker, color := "−", s.Palette.Danger
		if commit.Added {
			marker, color = "+", s.Palette.Success
		}
		ui.Text(marker).Style(s.FontWeight(s.Bold), s.TextColor(color), s.NoShrink(true), s.Width(10))
		mono := s.Font(a.settings.BufferFont)
		ui.Text(commit.ChangeID).Style(mono, smallText(1), s.NoShrink(true))
		ui.Text(commit.CommitID).Style(mono, smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		subject := commit.Subject
		if subject == "" {
			subject = tr("(no description set)")
		}
		ui.Text(subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if commit.Hidden {
			ui.Badge(tr("Hidden")).Style(s.NoShrink(true))
		}
		if commit.Empty {
			ui.Badge(tr("Empty")).Style(s.NoShrink(true))
		}
	})
}

// operationFiles lists the files of the chosen commit and draws the diff of
// the chosen file, or says there is none.
func (a *app) operationFiles(view *operationView) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() int { return view.commit }), func(commit int) {
		if commit < 0 || commit >= len(view.changes.Commits) || len(view.changes.Commits[commit].Files) == 0 {
			ui.Text(tr("This version has no changes of its own to show.")).Style(muted, smallText(1))
			return
		}
		files := view.changes.Commits[commit].Files
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for i, file := range files {
				chosen := liveBool(func() bool { return view.file == i })
				label := file.Path
				if label == repository.OperationDescriptionFile {
					label = tr("Description")
				}
				chip := settingsChoiceChip(label, file.Path, func() bool { return chosen() })
				chip.OnClick(handler(func() {
					view.file = i
					a.buildOperationDiff(view)
				}))
				chip.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
			}
		})
		if more := view.changes.Commits[commit].MoreFiles; more > 0 {
			ui.Text(trf("%d more files are not shown", more)).Style(muted, smallText(1))
		}
		ui.DynamicOn(live(func() *editor.DiffState { return view.diff }), func(state *editor.DiffState) {
			if state == nil {
				ui.Text(tr("No textual diff")).Style(muted)
				return
			}
			a.keyboardDiffViewer(state)
		})
	})
}

// operationSectionLines draws the lines of a report section such as the
// bookmarks an operation moved: a name, then what it pointed at before (-)
// and after (+), each with a coloured marker.
func (a *app) operationSectionLines(lines []string) {
	mono := s.Font(a.settings.BufferFont)
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Gap(2)).Children(func() {
		for _, line := range lines {
			switch {
			case strings.HasPrefix(line, "+ ") || strings.HasPrefix(line, "- "):
				color := s.Palette.Success
				if line[0] == '-' {
					color = s.Palette.Danger
				}
				text := line[2:]
				if text == "(absent)" {
					text = tr("(none)")
				}
				ui.Row().Style(s.Gap(8), s.Padding(0, 0, 0, 12)).Children(func() {
					ui.Text(string(line[0])).Style(s.FontWeight(s.Bold), s.TextColor(color), s.NoShrink(true), s.Width(10))
					ui.Text(text).Selectable().Style(mono, smallText(1), s.Grow(1), s.MinWidth(0))
				})
			case strings.HasSuffix(line, ":"):
				ui.Text(strings.TrimSuffix(line, ":")).Selectable().Style(mono, s.FontWeight(s.Bold), smallText(1))
			default:
				ui.Text(line).Selectable().Style(mono, muted, smallText(1))
			}
		}
	})
}
