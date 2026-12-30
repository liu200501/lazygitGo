package app

import (
	"context"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"github.com/jesseduffield/lazygit/pkg/commands/patch"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// changeCourierState freezes source bytes, then binds one fresh preview to the
// chosen destination. A preview can never be applied through another session or
// after the destination selection has changed.
type changeCourierState struct {
	open             bool
	sourceLoading    bool
	source           string
	patchText        string
	destinations     []repository.Worktree
	destination      string
	previewLoading   bool
	preview          *repository.PatchPreview
	previewError     string
	destinationError string
	// target belongs to the dialog only while the user reviews a preview. An
	// in-flight preview owns its uninstalled session, and apply takes ownership
	// when it starts, so every terminal path has exactly one closer.
	target        repository.Session
	previewCancel context.CancelFunc
	applyCancel   context.CancelFunc
	token         uint64
}

func courierDestinations(snapshot repository.Snapshot) []repository.Worktree {
	current := filepath.Clean(snapshot.Root)
	var destinations []repository.Worktree
	for _, worktree := range snapshot.Worktrees {
		if worktree.Missing || worktree.OperationLive || filepath.Clean(worktree.Path) == current {
			continue
		}
		destinations = append(destinations, worktree)
	}
	return destinations
}

func courierDestinationLabel(worktree repository.Worktree) string {
	name := strings.TrimSpace(worktree.Branch)
	if name == "" {
		name = worktree.Name
	}
	if name == "" {
		name = filepath.Base(worktree.Path)
	}
	if worktree.Head != "" && strings.TrimSpace(worktree.Branch) == "" {
		name += " @ " + worktree.Head
	}
	return name
}

func (a *app) courierEligible() bool {
	return a.session != nil && !a.actionBusy
}

func (a *app) cancelChangeCourierOperations() {
	if a.courier.previewCancel != nil {
		a.courier.previewCancel()
		a.courier.previewCancel = nil
	}
	if a.courier.applyCancel != nil {
		a.courier.applyCancel()
		a.courier.applyCancel = nil
	}
}

func (a *app) closeChangeCourierTarget() {
	target := a.courier.target
	a.courier.target = nil
	closeRepositorySession(target)
}

func (a *app) openChangeCourier(text, source string) {
	if !a.courierEligible() || strings.TrimSpace(text) == "" {
		return
	}
	a.resetChangeCourier()
	a.courier.open = true
	a.courier.sourceLoading = false
	a.courier.source = source
	a.courier.patchText = text
	a.courier.destinations = courierDestinations(a.snapshot)
	a.courier.destination = ""
	a.courier.previewLoading = false
	a.courier.preview = nil
	a.courier.previewError = ""
	a.courier.destinationError = ""
	a.courier.target = nil
	if len(a.courier.destinations) > 0 {
		a.beginCourierDestination(a.courier.destinations[0].Path)
	}
}

func (a *app) closeChangeCourier() {
	if a.actionBusy {
		return
	}
	a.resetChangeCourier()
}

func (a *app) resetChangeCourier() {
	a.courier.token++
	a.cancelChangeCourierOperations()
	a.closeChangeCourierTarget()
	a.courier.open = false
	a.courier.sourceLoading = false
	a.courier.source = ""
	a.courier.patchText = ""
	a.courier.destinations = nil
	a.courier.destination = ""
	a.courier.previewLoading = false
	a.courier.preview = nil
	a.courier.previewError = ""
	a.courier.destinationError = ""
	a.courier.target = nil
}

func (a *app) beginCourierDestination(path string) {
	if !a.courier.open || a.actionBusy {
		return
	}
	found := false
	for _, worktree := range a.courier.destinations {
		if worktree.Path == path {
			found = true
			break
		}
	}
	if !found {
		return
	}
	a.courier.token++
	a.cancelChangeCourierOperations()
	a.closeChangeCourierTarget()
	token := a.courier.token
	generation := a.generation
	frozen := a.courier.patchText
	openPath := a.worktreeOpenPath(path)
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.courier.destination = path
	a.courier.previewLoading = true
	a.courier.preview = nil
	a.courier.previewError = ""
	a.courier.destinationError = ""
	a.courier.target = nil
	a.courier.previewCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var target repository.Session
		completionOwnsTarget := false
		defer func() {
			if !completionOwnsTarget {
				closeRepositorySession(target)
			}
		}()
		target, err := a.opener.Open(ctx, openPath)
		var preview repository.PatchPreview
		if err == nil {
			preview, err = requireChangesSession(target).PreviewPatchText(ctx, frozen)
		}
		// Once its completion is queued, that callback either installs the
		// target or closes it on an error or stale result.
		completionOwnsTarget = true
		a.update(func() {
			if token == a.courier.token {
				a.courier.previewCancel = nil
			}
			if generation != a.generation || token != a.courier.token || !a.courier.open {
				closeRepositorySession(target)
				return
			}
			a.courier.previewLoading = false
			if err != nil {
				closeRepositorySession(target)
				a.courier.destinationError = safeError(err)
				return
			}
			a.courier.target = target
			a.courier.preview = &preview
		})
	}()
}

func (a *app) beginCourierApply() {
	if a.actionBusy || !a.courier.open || a.courier.target == nil ||
		a.courier.preview == nil || !a.courier.preview.Clean {
		return
	}
	target := a.courier.target
	// The apply goroutine now owns the target. Reset can cancel the operation,
	// but only the goroutine closes it after ApplyPatch has returned.
	a.courier.target = nil
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.courier.applyCancel = cancel
	preview := *a.courier.preview
	generation := a.generation
	token := a.courier.token
	destination := courierDestinationLabel(repository.Worktree{Path: a.courier.destination})
	for _, worktree := range a.courier.destinations {
		if worktree.Path == a.courier.destination {
			destination = courierDestinationLabel(worktree)
			break
		}
	}
	a.actionBusy = true
	a.actionError = ""
	go func() {
		defer a.recoverBackground()
		defer closeRepositorySession(target)
		defer cancel()
		err := requireChangesSession(target).ApplyPatch(ctx, preview)
		a.update(func() {
			if token == a.courier.token {
				a.courier.applyCancel = nil
			}
			if generation != a.generation {
				return
			}
			a.actionBusy = false
			if err != nil {
				a.actionError = safeError(err)
				if token == a.courier.token {
					// Any error can follow a completed Git write (for example, a
					// recovery-pruning failure). Require a fresh preview rather than
					// offering a blind retry of the old fingerprint.
					a.courier.preview = nil
					a.courier.previewError = safeError(err)
				}
				a.notify("error", tr("Could not deliver changes"), safeError(err))
				return
			}
			if token != a.courier.token {
				return
			}
			a.resetChangeCourier()
			a.notify("success", tr("Changes delivered"), trf("Applied to %s as unstaged changes. The source is unchanged.", destination))
		})
	}()
}

var errCourierSourceChanged = errors.New("the displayed diff is no longer current")

// courierSelectedLineContents binds numeric line identities to the change text
// the user actually selected. Canonical reads use full object IDs and binary
// headers that differ from the displayed patch, so comparing complete patch
// strings would reject an unchanged file. Comparing the selected change lines
// catches the dangerous case: the same line number now holding different work.
func courierSelectedLineContents(sourcePatch string, lines []patch.LineIdentity) ([]string, error) {
	parsed, err := editor.ParsePatch(sourcePatch)
	if err != nil || len(parsed) != 1 {
		return nil, fmt.Errorf("read the selected source patch")
	}
	filePatch := patch.Parse(sourcePatch)
	indices := patch.ChangeLineIndicesForLines(filePatch, lines)
	sort.Ints(indices)
	patchLines := filePatch.Lines()
	contents := make([]string, 0, len(indices))
	last := -1
	for _, index := range indices {
		if index < 0 || index >= len(patchLines) {
			return nil, fmt.Errorf("read the selected source lines")
		}
		if index == last {
			continue
		}
		contents = append(contents, patchLines[index].Content)
		last = index
	}
	if len(contents) == 0 {
		return nil, fmt.Errorf("the selection contains no changed lines")
	}
	return contents, nil
}

func (a *app) beginWorkingTreeCourier(file repository.File, lines []patch.LineIdentity, source string) {
	a.beginWorkingTreeCourierAtDiff(file, lines, "", source)
}

func (a *app) beginWorkingTreeCourierAtDiff(file repository.File, lines []patch.LineIdentity, displayedPatch, source string) {
	if !a.courierEligible() {
		return
	}
	if file.HasMergeConflicts {
		a.notify("", tr("Resolve conflicts first"), tr("Conflicted files cannot be sent as one patch."))
		return
	}
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	a.resetChangeCourier()
	token := a.courier.token
	a.courier.open = true
	a.courier.sourceLoading = true
	a.courier.source = source
	a.courier.patchText = ""
	a.courier.destinations = courierDestinations(a.snapshot)
	a.courier.destination = ""
	a.courier.preview = nil
	a.courier.previewError = ""
	a.courier.destinationError = ""
	a.courier.target = nil
	go func() {
		defer a.recoverBackground()
		text, err := requireHistorySession(session).WorkingTreeFilePatch(ctx, file)
		if err == nil && len(lines) > 0 {
			if displayedPatch != "" {
				var displayedLines, currentLines []string
				displayedLines, err = courierSelectedLineContents(displayedPatch, lines)
				if err == nil {
					currentLines, err = courierSelectedLineContents(text, lines)
				}
				if err == nil && !slices.Equal(displayedLines, currentLines) {
					err = errCourierSourceChanged
				}
			}
			if err == nil {
				text, err = patchTextForIdentities(text, file.Path, lines)
			}
		}
		a.update(func() {
			if generation != a.generation || token != a.courier.token || !a.courier.open {
				return
			}
			a.courier.sourceLoading = false
			if err != nil {
				if errors.Is(err, errCourierSourceChanged) {
					a.courier.previewError = tr("The file changed after this diff was loaded. Review the new diff and select the changes again.")
				} else {
					a.courier.previewError = safeError(err)
				}
				return
			}
			if strings.TrimSpace(text) == "" {
				a.courier.previewError = tr("The selected file has no changes to send.")
				return
			}
			a.courier.patchText = text
			if len(a.courier.destinations) > 0 {
				a.beginCourierDestination(a.courier.destinations[0].Path)
			}
		})
	}()
}

func (a *app) beginCustomPatchCourier() {
	text, err := customPatchText(a.customPatch.entries)
	if err != nil {
		a.notifyError(err)
		return
	}
	a.openChangeCourier(text, a.customPatchTitle())
}

func (a *app) beginCustomPatchPreviewCourier() {
	if a.customPatch.preview == nil {
		return
	}
	data, err := a.customPatch.preview.Bytes()
	if err != nil {
		a.notifyError(err)
		return
	}
	a.openChangeCourier(string(data), a.customPatchTitle())
}

func (a *app) changeCourierModal() {
	a.actionDialog(func() bool { return a.courier.open }, 880, "Change Courier", a.closeChangeCourier,
		func(panel, _ ui.Element) {
			panel.Style(s.Height(680), s.MaxWidth(s.Percent(94)), s.Gap(12))
			panel.Focusable().AutoFocus()
			a.dialogHeader(worktreesIcon, tr("Change Courier"), func() string {
				return tr("Copy selected changes to another worktree without committing.")
			}, "Close Change Courier", a.closeChangeCourier)
			ui.DynamicOn(live(func() string { return a.courier.source }), func(source string) {
				ui.Text(source).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(source)
			})
			ui.Divider()
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(a.changeCourierBody)
			ui.Divider()
			a.changeCourierFooter()
		})
}

func (a *app) changeCourierBody() {
	ui.DynamicOn(live(func() string {
		c := &a.courier
		return fmt.Sprintf("%t %t %p %q %q %q %+v", c.sourceLoading, c.previewLoading, c.preview, c.destination,
			c.previewError, c.destinationError, c.destinations)
	}), func(string) {
		muted := s.TextColor(s.Palette.TextMuted)
		bold := s.FontWeight(s.Bold)
		rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
		busy := func() bool { return a.actionBusy }
		failed := func(title, detail string, tinted bool) {
			column := ui.Column().Style(s.Gap(6))
			if tinted {
				column.Style(s.Padding(10), s.Background(s.Palette.Danger.Alpha(0.08)))
			}
			column.Children(func() {
				ui.Text(tr(title)).Style(bold, s.TextColor(s.Palette.Danger))
				ui.Text(detail).Selectable()
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			if a.courier.sourceLoading {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(30)).Children(func() {
					ui.Spinner().Label(tr("Freezing selected changes"))
					ui.Text(tr("Reading a canonical patch without changing the source…")).Style(bold)
				})
				return
			}
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(tr("Destination worktree or checked-out branch")).Style(bold)
				if len(a.courier.destinations) == 0 {
					ui.Text(tr("No other available worktrees. Create a worktree for the destination branch first.")).Style(muted)
					navButton(tr("Create worktree")).Disabled(liveBool(busy)).OnClick(handler(func() {
						a.resetChangeCourier()
						a.loadWorktreeSetup()
						a.showWorktreeForm = true
						a.worktreeOpenAfter = false
						a.worktreeBase = "HEAD"
					}))
					return
				}
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, target := range a.courier.destinations {
						label := courierDestinationLabel(target)
						var button ui.Element
						if a.courier.destination == target.Path {
							button = navPrimaryButton(label)
						} else {
							button = navButton(label)
						}
						compactTextButton(button).Label(trf("Send to %s", label)).Tooltip(target.Path).
							Disabled(liveBool(func() bool { return a.actionBusy || a.courier.previewLoading })).
							OnClick(handler(func() { a.beginCourierDestination(target.Path) }))
					}
				})
				if a.courier.destination != "" {
					ui.Text(a.courier.destination).Style(muted, smallText(2), s.SingleLine(true)).Tooltip(a.courier.destination)
				}
			})
			switch {
			case a.courier.previewError != "":
				failed("Could not prepare the delivery", a.courier.previewError, true)
				return
			case a.courier.destinationError != "":
				failed("Could not inspect the destination", a.courier.destinationError, false)
				return
			case a.courier.previewLoading:
				ui.Row().Style(s.Gap(8), s.Padding(20)).Children(func() {
					ui.Spinner().Label(tr("Checking destination"))
					ui.Text(tr("Detecting conflicts without changing the destination…"))
				})
				return
			}
			preview := a.courier.preview
			if preview == nil {
				return
			}
			statusColor, status := s.Palette.Success, tr("Delivery applies cleanly")
			detail := tr("Apply writes the destination working tree only. Nothing will be staged or committed.")
			if !preview.Clean {
				statusColor, status = s.Palette.Danger, tr("Destination conflicts with these changes")
				detail = tr("Nothing was changed. Resolve the destination or choose another worktree, then preview again.")
			}
			ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(statusColor.Alpha(0.1)), s.BorderWidth(1),
				s.BorderColor(statusColor.Alpha(0.4)), rounded).Children(func() {
				ui.Text(status).Style(bold, s.TextColor(statusColor))
				ui.Text(detail)
				ui.Text(trf("%d files · +%d · −%d", len(preview.Files), preview.Additions, preview.Deletions)).Style(muted)
			})
			if preview.Diagnostic != "" {
				ui.Text(preview.Diagnostic).Selectable().Style(s.TextColor(s.Palette.Danger))
			}
			for _, file := range preview.Files {
				ui.Row().Style(s.Gap(8), s.Padding(6, 8), s.Background(s.Palette.Surface)).Children(func() {
					ui.Text(patchFileLabel(file)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(patchFileLabel(file))
					if file.Binary {
						pillBadge(tr("Binary"))
					} else {
						fileDiffStatCounts(file.Path, file.Additions, file.Deletions, false)
					}
				})
			}
			ui.Text(tr("Patch text")).Style(bold)
			ui.Text(preview.Text).Selectable().Style(smallText(1))
			if preview.TextTruncated {
				ui.Text(tr("Patch text is truncated here; delivery still validates and uses the complete patch.")).Style(muted)
			}
		})
	})
}

func (a *app) changeCourierFooter() {
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Close")).Disabled(liveBool(func() bool { return a.actionBusy })).
			OnClick(handler(a.closeChangeCourier))
		ui.Show(live(func() bool { return a.courier.preview != nil && a.courier.preview.Clean }), func() {
			navPrimaryButton(tr("Send as unstaged changes")).
				Disabled(liveBool(func() bool { return a.actionBusy || a.courier.previewLoading })).
				OnClick(handler(a.beginCourierApply))
		})
	})
}
