package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// customPatchHistoryState owns only the review form. The authoritative history
// operation is repository.HistoryPatchState in the durable journal.
type customPatchHistoryState struct {
	open        bool
	kind        repository.HistoryPatchKind
	summary     string
	description string
}

func historyPatchKindLabel(kind repository.HistoryPatchKind) string {
	switch kind {
	case repository.HistoryPatchRemove:
		return tr("Remove from original commit")
	case repository.HistoryPatchMoveIndex:
		return tr("Move out into index")
	case repository.HistoryPatchMoveCommit:
		return tr("Move to selected commit")
	case repository.HistoryPatchNewBefore:
		return tr("New commit before original")
	case repository.HistoryPatchNewAfter:
		return tr("New commit after original")
	default:
		return tr("Custom Patch history action")
	}
}

func (a *app) customPatchSourceCommit() (repository.Commit, error) {
	if len(a.customPatch.entries) == 0 {
		return repository.Commit{}, fmt.Errorf("Custom Patch is empty")
	}
	source := a.customPatch.entries[0].commit
	for _, entry := range a.customPatch.entries[1:] {
		if entry.commit.Hash != source.Hash {
			return repository.Commit{}, fmt.Errorf("history edits require one source commit; apply different sources separately instead of mixing them into one commit")
		}
	}
	if len(source.Parents) > 1 {
		return repository.Commit{}, fmt.Errorf("merge commits cannot be a Custom Patch source")
	}
	return source, nil
}

func (a *app) customPatchHistoryDisabled(kind repository.HistoryPatchKind) string {
	if a.actionBusy {
		return tr("Another repository action is in progress")
	}
	if a.snapshot.Operation != "" || a.snapshot.OperationState != nil {
		return tr("Finish or abort the active Git operation first")
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		return err.Error()
	}
	if _, ok := a.session.(repository.HistoryPatchSession); !ok {
		return tr("This session does not support resumable Custom Patch history edits")
	}
	if len(a.customPatch.entries) == 0 {
		return tr("Add at least one changed file, hunk, or line first")
	}
	if kind == repository.HistoryPatchNewBefore && len(source.Parents) == 0 {
		return tr("New-before a root commit is not supported")
	}
	if kind == repository.HistoryPatchMoveCommit {
		destination, ok := a.selectedVisibleCommit()
		if !ok {
			return tr("Select a destination commit in the current history first")
		}
		if destination.Hash == source.Hash {
			return tr("Select a destination other than the source commit")
		}
		if len(destination.Parents) > 1 {
			return tr("Merge commits cannot be a Custom Patch destination")
		}
	}
	return ""
}

func (a *app) customPatchHistoryMenu(m *ui.Menu) {
	source, sourceErr := a.customPatchSourceCommit()
	destination, chosen := a.selectedVisibleCommit()
	movable := sourceErr == nil && chosen && destination.Hash != source.Hash
	m.Item(tr("History rewrite · one source commit")).Disabled(true)
	for _, kind := range []repository.HistoryPatchKind{
		repository.HistoryPatchRemove, repository.HistoryPatchMoveIndex, repository.HistoryPatchMoveCommit,
		repository.HistoryPatchNewBefore, repository.HistoryPatchNewAfter,
	} {
		if kind == repository.HistoryPatchMoveCommit && !movable {
			continue
		}
		reason := a.customPatchHistoryDisabled(kind)
		label := historyPatchKindLabel(kind)
		if reason == "" && kind == repository.HistoryPatchMoveCommit {
			label += " " + destination.ShortHash
		}
		item := m.Item(label).Disabled(reason != "")
		if reason != "" {
			item.Tooltip(tr("Disabled") + ": " + reason)
		} else {
			item.Tooltip(tr("Review the exact source, destination and patch before rewriting history"))
		}
		item.OnClick(handler(func() { a.openCustomPatchHistoryReview(kind) }))
	}
}

func (a *app) openCustomPatchHistoryReview(kind repository.HistoryPatchKind) {
	if reason := a.customPatchHistoryDisabled(kind); reason != "" {
		a.notify("", tr("Custom Patch history action unavailable"), reason)
		return
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		a.notifyError(err)
		return
	}
	a.customPatch.history = customPatchHistoryState{open: true, kind: kind}
	if kind == repository.HistoryPatchNewBefore || kind == repository.HistoryPatchNewAfter {
		a.customPatch.history.summary = "Custom patch from " + source.ShortHash
	}
}

func (a *app) closeCustomPatchHistoryReview() {
	if a.actionBusy {
		return
	}
	a.customPatch.history.open = false
	a.customPatch.history.description = ""
}

func (a *app) beginCustomPatchHistoryApply() {
	if a.actionBusy || a.session == nil {
		return
	}
	history := a.customPatch.history
	if reason := a.customPatchHistoryDisabled(history.kind); reason != "" {
		a.notify("", tr("Custom Patch history action unavailable"), reason)
		return
	}
	source, err := a.customPatchSourceCommit()
	if err != nil {
		a.notifyError(err)
		return
	}
	text, err := customPatchText(a.customPatch.entries)
	if err != nil {
		a.notifyError(err)
		return
	}
	request := repository.HistoryPatchRequest{
		Kind: history.kind, Patch: text, SourceSHA: source.Hash,
		Summary: strings.TrimSpace(history.summary), Description: history.description,
		ExpectedHeadSHA: a.snapshot.HeadHash, ExpectedHeadRef: "refs/heads/" + a.snapshot.Branch,
	}
	if history.kind == repository.HistoryPatchMoveCommit {
		destination, ok := a.selectedVisibleCommit()
		if !ok {
			a.notify("", tr("Custom Patch history action unavailable"), tr("Select a destination commit first"))
			return
		}
		request.DestinationSHA = destination.Hash
	}
	historyPatches, ok := a.session.(repository.HistoryPatchSession)
	if !ok {
		return
	}
	// Close the proposal as Git starts. Conflicts are then owned by the live
	// Operation card, and a successful continued operation clears the basket.
	a.customPatch.history.open = false
	a.beginRepositoryActionMessage(historyPatchKindLabel(history.kind), "", func(ctx context.Context, _ repository.Session) error {
		return historyPatches.ApplyHistoryPatch(ctx, request)
	}, a.clearCustomPatch)
}

func (a *app) customPatchHistoryModal() {
	shown := func() bool { return a.confirm == nil && a.customPatch.open && a.customPatch.history.open }
	a.actionDialog(shown, 840, "Review Custom Patch history edit", a.closeCustomPatchHistoryReview, func(panel, _ ui.Element) {
		panel.Style(s.Height(650))
		history := a.customPatch.history
		source, sourceErr := a.customPatchSourceCommit()
		destination := repository.Commit{}
		if history.kind == repository.HistoryPatchMoveCommit {
			destination, _ = a.selectedVisibleCommit()
		}
		text, textErr := customPatchText(a.customPatch.entries)
		newCommit := history.kind == repository.HistoryPatchNewBefore || history.kind == repository.HistoryPatchNewAfter
		reason := func() string {
			switch {
			case textErr != nil:
				return textErr.Error()
			case sourceErr != nil:
				return sourceErr.Error()
			}
			return a.customPatchHistoryDisabled(history.kind)
		}
		a.dialogHeader(nil, historyPatchKindLabel(history.kind), func() string {
			return tr("Persistent replay · full hashes and patch digest are journaled before Git starts")
		}, "Close Custom Patch history review", a.closeCustomPatchHistoryReview)
		ui.Divider()
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
				ui.Text(tr("Source") + ": " + source.Hash).Selectable()
				ui.Text(source.Subject).Style(s.TextColor(s.Palette.TextMuted))
				if destination.Hash != "" {
					ui.Text(tr("Destination") + ": " + destination.Hash).Selectable()
					ui.Text(destination.Subject).Style(s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(tr("Expected HEAD") + ": " + a.snapshot.HeadHash + " (refs/heads/" + a.snapshot.Branch + ")").Selectable()
				ui.Text(tr("Patch SHA-256") + ": " + fmt.Sprintf("%x", sha256Summary(text))).Style(s.TextColor(s.Palette.TextMuted))
				if newCommit {
					busy := liveBool(func() bool { return a.actionBusy })
					summary := ui.TextInput(bind(&a.customPatch.history.summary))
					recordedField(summary.Element).Label(tr("New commit summary")).Disabled(busy)
					description := ui.TextArea(bind(&a.customPatch.history.description))
					description.Label(tr("Description")).Style(s.Height(90)).Disabled(busy)
				}
				ui.Show(live(func() bool { return reason() != "" }), func() {
					ui.Text(live(func() string { return tr("Disabled") + ": " + reason() })).Selectable().
						Style(s.TextColor(s.Palette.Danger))
				})
				ui.Text(tr("Patch preview")).Style(s.FontWeight(s.Bold))
				ui.Text(text).Selectable().Style(smallText(1))
			})
		})
		ui.Divider()
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
				OnClick(handler(a.closeCustomPatchHistoryReview))
			navPrimaryButton(tr("Rewrite history")).Disabled(liveBool(func() bool {
				return a.actionBusy || reason() != "" || newCommit && strings.TrimSpace(a.customPatch.history.summary) == ""
			})).OnClick(handler(a.beginCustomPatchHistoryApply))
		})
	})
}

// sha256Summary is kept tiny so the UI package does not expose the journal's
// byte storage. It returns a byte slice suitable for the existing %x formatter.
func sha256Summary(text string) []byte {
	digest := sha256.Sum256([]byte(text))
	return digest[:]
}
