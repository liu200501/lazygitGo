package app

import (
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type tagDetailsSession interface {
	TagDetails(context.Context, string) (repository.TagDetails, error)
	MergeTag(context.Context, string, string, string) error
}

type tagAction uint8

const (
	tagActionNone tagAction = iota
	tagActionCompare
	tagActionMerge
	tagActionCreateBranch
	tagActionShowInGraph
	tagActionCheckout
)

// tagDetailsUIState owns only the selected tag's preflight. Commit files and
// diffs reuse History's already-cancellable detail pipeline; only one of those
// pages is mounted at a time, so this avoids another cache of large patches.
type tagDetailsUIState struct {
	key     string
	token   uint64
	loading bool
	err     string
	detail  repository.TagDetails
	cancel  context.CancelFunc
	pending tagAction
}

func (a *app) tagDetailsKey(tag repository.Tag) string {
	return fmt.Sprintf("%d\x00%s\x00%s", a.generation, tag.Name, a.snapshot.HeadHash)
}

func (a *app) clearTagDetails(preservePending bool) {
	state := &a.tagDetails
	pending := state.pending
	if state.cancel != nil {
		state.cancel()
	}
	state.token++
	token := state.token
	*state = tagDetailsUIState{token: token}
	if preservePending {
		state.pending = pending
	}
	a.resetCommitDetails()
}

func (a *app) resetTagDetails() {
	a.clearTagDetails(false)
}

func (a *app) selectedTagDetail(tag repository.Tag) (repository.TagDetails, bool) {
	state := &a.tagDetails
	return state.detail, state.key == a.tagDetailsKey(tag) && state.detail.Name == tag.Name && state.err == ""
}

// requestTagDetails reads one tag only. A changed selection cancels the Git
// process and increments token, so a slow result cannot repaint another tag.
func (a *app) requestTagDetails(tag repository.Tag) {
	key := a.tagDetailsKey(tag)
	state := &a.tagDetails
	if a.session == nil || state.key == key {
		return
	}
	pending := state.pending
	a.clearTagDetails(false)
	state = &a.tagDetails
	state.pending = pending
	state.key = key
	state.loading = true
	state.err = ""
	token := state.token
	repositoryGeneration := a.generation
	session, ok := a.session.(tagDetailsSession)
	if !ok {
		state.loading = false
		state.err = tr("Tag details are unavailable for this repository.")
		state.pending = tagActionNone
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel

	go func() {
		defer a.recoverBackground()
		defer cancel()
		detail, err := session.TagDetails(ctx, tag.Name)
		a.updateChanged(func() bool {
			state := &a.tagDetails
			if repositoryGeneration != a.generation || token != state.token || key != state.key {
				return false
			}
			state.cancel = nil
			state.loading = false
			pending := state.pending
			state.pending = tagActionNone
			if err != nil {
				state.err = safeError(err)
				if pending != tagActionNone {
					a.notify("error", "Could not load tag details", state.err)
				}
				return a.workspaceTab == sectionTags
			}
			state.detail = detail
			if pending != tagActionNone {
				a.runTagAction(tag, detail, pending)
			}
			return a.workspaceTab == sectionTags
		})
	}()
}

// openTagAction selects the context-menu row first, then either uses the
// cached preflight or waits for that one tag's in-flight read to finish.
func (a *app) openTagAction(tag repository.Tag, action tagAction) {
	index := selectedTagIndex(a.snapshot.Tags, tag.Name)
	if index < 0 {
		return
	}
	if a.selectedTag != index {
		a.selectedTag = index
		a.syncTagRow()
		a.resetTagDetails()
	}
	if detail, ok := a.selectedTagDetail(tag); ok {
		a.runTagAction(tag, detail, action)
		return
	}
	a.tagDetails.pending = action
	// A failed read is retryable from the action that needs it.
	if a.tagDetails.err != "" {
		a.tagDetails.key = ""
	}
	a.requestTagDetails(tag)
}

func (a *app) runTagAction(tag repository.Tag, detail repository.TagDetails, action tagAction) {
	switch action {
	case tagActionCompare:
		if detail.HeadHash == "" {
			a.notify("", "Comparison unavailable", tr("The current branch does not have a commit yet."))
			return
		}
		a.startComparison(detail.HeadHash, detail.Commit.Hash, compareModeExact)
	case tagActionMerge:
		a.confirmMergeTag(tag, detail)
	case tagActionCreateBranch:
		a.openCommitBranchForm(detail.Commit)
	case tagActionShowInGraph:
		if a.sectionVisible(sectionGraph) {
			a.showCommitInSection(sectionGraph, detail.Commit.Hash)
		}
	case tagActionCheckout:
		a.confirmCheckoutCommit(detail.Commit)
	}
}

func (a *app) tagMergeBlockedReason(detail repository.TagDetails) string {
	switch {
	case a.actionBusy:
		return tr("Another repository action is still running.")
	case a.snapshot.Branch == "":
		return tr("HEAD is detached. Check out a branch first.")
	case a.snapshot.Operation != "":
		return trf("Finish or abort the %s operation first.", a.snapshot.Operation)
	case detail.HeadHash == "":
		return tr("The current branch does not have a commit yet.")
	case detail.Relation == repository.TagRelationSame || detail.Relation == repository.TagRelationContained:
		return trf("%s already contains this tag.", a.snapshot.Branch)
	case detail.Relation == repository.TagRelationUnrelated:
		return tr("The tag and current branch have unrelated histories.")
	}
	for _, file := range a.snapshot.Files {
		if file.HasMergeConflicts {
			return tr("Resolve the current conflicts before merging a tag.")
		}
	}
	return ""
}

func (a *app) confirmMergeTag(tag repository.Tag, detail repository.TagDetails) {
	if reason := a.tagMergeBlockedReason(detail); reason != "" {
		a.notify("", "Tag cannot be merged", reason)
		return
	}
	branch := a.snapshot.Branch
	relation := a.tagRelationText(detail)
	detailText := relation
	if dirty := tagDirtySummary(a.snapshot.Files); dirty != "" {
		detailText += "\n\n" + trf("Working tree: %s. Git will stop before overwriting local files.", dirty)
	}
	if repository.SafetyJournalEnabled() {
		detailText += "\n\n" + tr("A recovery snapshot is created before the merge.")
	} else {
		detailText += "\n\n" + tr("The Safety Journal is not set to Full, so this merge will not create a recovery snapshot.")
	}
	success := trf("Merged tag %s into %s", tag.Name, branch)
	if detail.Relation == repository.TagRelationFastForward {
		success = trf("Fast-forwarded %s to tag %s", branch, tag.Name)
	}
	a.askConfirm(confirmRequest{
		title:        "Merge Tag",
		message:      trf("Merge tag %s (%s) into %s?", tag.Name, detail.Commit.ShortHash, branch),
		detail:       detailText,
		confirmLabel: "Merge",
		run: func() {
			a.beginRepositoryActionMessage(success, "",
				func(ctx context.Context, session repository.Session) error {
					tags, ok := session.(tagDetailsSession)
					if !ok {
						return fmt.Errorf("merge tag: repository session does not support tag merging")
					}
					return tags.MergeTag(ctx, tag.Name, detail.Commit.Hash, detail.HeadHash)
				}, a.resetTagDetails)
		},
	})
}

func tagDirtySummary(files []repository.File) string {
	staged, unstaged, untracked := 0, 0, 0
	for _, file := range files {
		if file.Staged {
			staged++
		}
		if !file.Tracked {
			untracked++
		} else if file.Unstaged {
			unstaged++
		}
	}
	if staged+unstaged+untracked == 0 {
		return ""
	}
	return trf("%d staged, %d unstaged, %d untracked", staged, unstaged, untracked)
}

func (a *app) tagRelationText(detail repository.TagDetails) string {
	branch := a.snapshot.Branch
	if branch == "" {
		branch = tr("Detached HEAD")
	}
	switch detail.Relation {
	case repository.TagRelationSame:
		return trf("%s points at this tag.", branch)
	case repository.TagRelationContained:
		return trf("%s already contains this tag and has %d newer commit%s.", branch, detail.Ahead, pluralS(detail.Ahead))
	case repository.TagRelationFastForward:
		return trf("%s can fast-forward by %d commit%s to this tag.", branch, detail.Behind, pluralS(detail.Behind))
	case repository.TagRelationDiverged:
		return trf("%s and this tag have diverged: %d commit%s only in the branch, %d only in the tag.", branch, detail.Ahead, pluralS(detail.Ahead), detail.Behind)
	case repository.TagRelationUnrelated:
		return trf("%s and this tag have unrelated histories.", branch)
	default:
		return tr("The current branch does not have a commit yet.")
	}
}

func (a *app) tagRelationCard(detail repository.TagDetails) {
	color := s.Palette.Accent
	if detail.Relation == repository.TagRelationDiverged || detail.Relation == repository.TagRelationUnrelated {
		color = s.Palette.Warning
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Background(color.Alpha(0.08)),
		s.BorderWidth(1), s.BorderColor(color.Alpha(0.30)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Icon(mergeIcon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
		ui.Text(live(func() string { return a.tagRelationText(detail) })).Style(s.TextColor(color), s.Grow(1))
		ui.DynamicOn(live(func() string { return tagDirtySummary(a.snapshot.Files) }), func(dirty string) {
			if dirty != "" {
				pillBadge(dirty).Tooltip(tr("Uncommitted working-tree changes will be preserved unless Git reports they would be overwritten."))
			}
		})
	})
}

func tagTypeLabel(detail repository.TagDetails) string {
	if detail.Annotated {
		return tr("Annotated tag")
	}
	return tr("Lightweight tag")
}

func (a *app) tagMetadata(detail repository.TagDetails) {
	muted := s.Of(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		pillBadge(tagTypeLabel(detail))
		if detail.Annotated && (detail.TaggerName != "" || detail.TaggerEmail != "") {
			tagger := strings.TrimSpace(detail.TaggerName + " <" + detail.TaggerEmail + ">")
			tagger = strings.ReplaceAll(tagger, " <>", "")
			ui.Text(tagger).Style(muted).Tooltip(tagger)
		}
		if detail.TaggedAt > 0 {
			ui.Text(live(func() string { return relTime(detail.TaggedAt) })).Style(muted)
		}
	})
}
