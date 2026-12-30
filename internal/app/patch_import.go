package app

import (
	"context"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// choosePatchPath is the native, single-file patch picker. Keeping the dialog
// behind a variable lets tests answer it without driving the desktop.
var choosePatchPath = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

// beginPatchImport picks and validates a patch away from the UI goroutine.
// Validation is read-only; only beginPatchApply is allowed to change Git.
func (a *app) beginPatchImport() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.patchPreviewToken++
	token := a.patchPreviewToken
	generation := a.generation
	remote := a.location.IsRemote()
	session := a.session
	ctx := a.repositoryWork.Context()
	parent := a.window
	options := mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       tr("Open patch"),
		DefaultPath: a.patchDialogDefaultPath(""),
		ButtonLabel: tr("Preview patch"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	a.patchPreviewOpen = true
	a.patchPreviewLoading = true
	a.patchPreview = nil
	a.patchPreviewError = ""

	go func() {
		defer a.recoverBackground()
		paths, err := choosePatchPath(options)
		if err != nil || len(paths) == 0 {
			a.update(func() {
				if token != a.patchPreviewToken || generation != a.generation {
					return
				}
				a.patchPreviewLoading = false
				if err != nil {
					a.patchPreviewError = safeError(err)
					return
				}
				a.closePatchPreview()
			})
			return
		}

		var preview repository.PatchPreview
		var previewErr error
		if remote {
			var data []byte
			data, previewErr = os.ReadFile(paths[0])
			if previewErr == nil {
				preview, previewErr = requireChangesSession(session).PreviewPatchText(ctx, string(data))
			}
		} else {
			preview, previewErr = requireChangesSession(session).PreviewPatch(ctx, paths[0])
		}
		a.update(func() {
			if token != a.patchPreviewToken || generation != a.generation {
				return
			}
			a.patchPreviewLoading = false
			if previewErr != nil {
				a.patchPreviewError = safeError(previewErr)
				return
			}
			a.patchPreview = &preview
		})
	}()
}

// closePatchPreview discards only the in-memory preview. The picked file is
// external input and is never removed or rewritten by this workflow.
func (a *app) closePatchPreview() {
	a.patchPreviewToken++
	a.patchPreviewOpen = false
	a.patchPreviewLoading = false
	a.patchPreview = nil
	a.patchPreviewError = ""
}

func (a *app) discardPatchPreview() {
	// Do not let Escape race an Apply click in the following rebuild. Closing
	// during Apply is harmless to Git, but keeping the dialog makes its busy
	// state and eventual result unambiguous.
	if a.actionBusy {
		return
	}
	a.closePatchPreview()
}

// beginPatchApply passes back the exact preview, including its private Git
// validation token. The repository checks the file and worktree again before
// applying anything, so repository changes while this dialog is open stop it.
func (a *app) beginPatchApply() {
	if a.actionBusy || a.session == nil || a.patchPreview == nil || !a.patchPreview.Clean {
		return
	}
	preview := *a.patchPreview
	a.beginRepositoryActionMessage(tr("Applied patch to the working tree"), "",
		func(ctx context.Context, session repository.Session) error {
			return requireChangesSession(session).ApplyPatch(ctx, preview)
		}, a.closePatchPreview)
}

func patchFileLabel(file repository.PatchFile) string {
	if file.OldPath != "" && file.OldPath != file.Path {
		return file.OldPath + " → " + file.Path
	}
	return file.Path
}

// patchPreviewModal gives the user the complete decision before mutation:
// affected files, diagnostics and patch text in a scrollable body, with only
// safe dismissal available when Git reports a conflict or an invalid patch.
func (a *app) patchPreviewModal() {
	a.actionDialog(func() bool { return a.patchPreviewOpen }, 880, "Apply Patch/Diff", a.discardPatchPreview,
		func(panel, _ ui.Element) {
			panel.Style(s.Height(680), s.MaxWidth(s.Percent(94)))
			// The panel takes the focus, so the first Escape closes the dialog
			// instead of a tooltip of its close button.
			panel.Focusable().AutoFocus()
			a.dialogHeader(importIcon, tr("Apply Patch/Diff"), func() string {
				return tr("Review every change before applying it to the working tree.")
			}, "Close patch preview", a.discardPatchPreview)
			ui.Divider()
			ui.ScrollView().Label(tr("Patch preview")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(a.patchPreviewBody)
			ui.Divider()
			a.patchPreviewFooter()
		})
}

func (a *app) patchPreviewBody() {
	type state struct {
		loading bool
		err     string
		preview *repository.PatchPreview
	}
	ui.DynamicOn(live(func() state { return state{a.patchPreviewLoading, a.patchPreviewError, a.patchPreview} }), func(now state) {
		muted := s.TextColor(s.Palette.TextMuted)
		bold := s.FontWeight(s.Bold)
		rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
		switch {
		case now.loading:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
				ui.Text(tr("Checking patch without changing the repository…")).Style(bold)
				ui.Text(tr("Git is validating the files and hunks. Your index and working tree stay untouched.")).
					Style(muted, s.TextAlign(s.Center))
			})
			return
		case now.err != "":
			ui.Column().Style(s.Gap(8), s.Padding(12)).Children(func() {
				ui.Text(tr("Could not preview patch")).Style(bold, s.TextColor(s.Palette.Danger))
				ui.Text(now.err).Selectable()
			})
			return
		case now.preview == nil:
			return
		}
		preview := now.preview
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(preview.Path).Style(s.SingleLine(true)).Tooltip(preview.Path)
			statusColor := s.Palette.Success
			status := tr("Patch applies cleanly")
			detail := tr("Apply changes the working tree only; nothing will be staged.")
			if !preview.Clean {
				statusColor = s.Palette.Danger
				status = tr("Patch cannot be applied")
				detail = tr("Resolve the reported conflicts or edit the source files, then preview the patch again. Nothing was changed.")
			}
			ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(statusColor.Alpha(0.1)), s.BorderWidth(1),
				s.BorderColor(statusColor.Alpha(0.45)), rounded).Children(func() {
				ui.Text(status).Style(bold, s.TextColor(statusColor))
				ui.Text(detail).Style(smallText(1))
				mutedNote(trf("%d files · +%d · −%d", len(preview.Files), preview.Additions, preview.Deletions))
			})
			if preview.Diagnostic != "" {
				ui.Column().Style(s.Gap(5)).Children(func() {
					ui.Text(tr("Git diagnostics")).Style(bold)
					ui.Text(preview.Diagnostic).Selectable().Style(s.TextColor(s.Palette.Danger))
				})
			}
			if len(preview.Files) > 0 {
				ui.Column().Style(s.Gap(5)).Children(func() {
					ui.Text(tr("Affected files")).Style(bold)
					for _, file := range preview.Files {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8), s.Background(s.Palette.Surface), rounded).Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(patchFileLabel(file)).Tooltip(patchFileLabel(file))
								if file.Summary != "" {
									ui.Text(file.Summary).Style(smallText(2), muted)
								}
							})
							switch {
							case file.Binary:
								pillBadge(tr("Binary"))
							case file.Additions != 0 || file.Deletions != 0:
								fileDiffStatCounts(file.Path, file.Additions, file.Deletions, false)
							}
						})
					}
				})
			}
			if preview.Text != "" {
				ui.Column().Style(s.Gap(5)).Children(func() {
					ui.Text(tr("Patch text")).Style(bold)
					ui.Text(preview.Text).Selectable().Style(smallText(1))
					if preview.TextTruncated {
						mutedNote(tr("Patch text is truncated here; Apply still validates and uses the complete file."))
					}
				})
			}
		})
	})
}

func (a *app) patchPreviewFooter() {
	busy := liveBool(func() bool { return a.actionBusy })
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Disabled(busy).OnClick(handler(a.discardPatchPreview))
		dialogSecondaryButton(tr("Discard Patch")).Tooltip(tr("Close this preview without changing or deleting the patch file")).
			Disabled(busy).OnClick(handler(a.discardPatchPreview))
		ui.Show(live(func() bool { return a.patchPreview != nil && a.patchPreview.Clean }), func() {
			navPrimaryButton(tr("Apply")).Label(tr("Apply Patch")).Tooltip(tr("Apply all changes atomically to the working tree, leaving them unstaged")).
				Disabled(liveBool(func() bool { return a.actionBusy || a.patchPreviewLoading })).
				OnClick(handler(a.beginPatchApply))
		})
	})
}
