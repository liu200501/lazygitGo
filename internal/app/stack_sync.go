package app

import (
	"errors"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sort"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// stackSyncUIState stores immutable plans/results, never MyGo elements or a
// UI context. One token rejects both obsolete Provide reads and Apply commits.
type stackSyncUIState struct {
	open       bool
	loading    bool
	applying   bool
	plan       *repository.StackSyncPlan
	result     *repository.StackSyncResult
	planError  string
	applyError string
	mode       string
	publish    bool
	token      uint64
}

func (s *stackSyncUIState) reset() {
	s.token++
	s.open = false
	s.loading = false
	s.applying = false
	s.plan = nil
	s.result = nil
	s.planError = ""
	s.applyError = ""
	s.mode = ""
	s.publish = false
}

func (a *app) openStackSync() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.stackSync.open = true
	a.stackSync.applyError = ""
	if a.stackSync.mode == "" {
		a.stackSync.mode = string(repository.StackSyncRebase)
		a.stackSync.publish = true
	}
	a.requestStackSyncPlan()
}

func (a *app) closeStackSync() {
	if a.stackSync.applying {
		return
	}
	a.stackSync.token++
	a.stackSync.open = false
	a.stackSync.loading = false
	a.stackSync.plan = nil
	a.stackSync.result = nil
	a.stackSync.planError = ""
	a.stackSync.applyError = ""
}

// requestStackSyncPlan is the UI's Provide boundary. It deliberately reads
// through the fresh-provider entry point every time, including option changes
// and stale-plan recovery; no cached Snapshot or selected branch substitutes
// for live OIDs, topology, worktrees, or operation metadata.
func (a *app) requestStackSyncPlan() {
	if !a.stackSync.open || a.stackSync.applying || a.session == nil {
		return
	}
	sync, ok := a.session.(repository.StackSyncSession)
	if !ok {
		a.stackSync.loading = false
		a.stackSync.plan = nil
		a.stackSync.planError = "this repository session does not support stack sync plans"
		return
	}
	mode := repository.StackSyncMode(a.stackSync.mode)
	if mode == "" {
		mode = repository.StackSyncRebase
	}
	a.stackSync.mode = string(mode)
	options := repository.StackSyncOptions{Mode: mode, Publish: a.stackSync.publish, Fetch: true}
	generation := a.generation
	a.stackSync.token++
	token := a.stackSync.token
	a.stackSync.loading = true
	a.stackSync.plan = nil
	a.stackSync.result = nil
	a.stackSync.planError = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		plan, err := sync.ProvideStackSync(ctx, options)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.stackSync.token {
				return false
			}
			a.stackSync.loading = false
			if err != nil {
				a.stackSync.planError = safeError(err)
				return a.stackSync.open
			}
			// plan is a fresh immutable value from this Provide call. Retain
			// an independent copy so later UI requests cannot overwrite it.
			provided := plan
			a.stackSync.plan = &provided
			return a.stackSync.open
		})
	}()
}

// beginApplyStackSync applies the plan on show. A plan that publishes is judged
// by the push hooks first, before any branch is moved.
func (a *app) beginApplyStackSync() {
	if !a.stackSync.open || a.stackSync.loading || a.stackSync.applying || a.actionBusy || a.stackSync.plan == nil || !a.stackSync.plan.CanApply() {
		return
	}
	plan := a.stackSync.plan
	a.guardPushRequests(stackSyncPushes(*plan), func() {
		if a.stackSync.plan == plan { // not another one read while the hooks ran
			a.applyStackSync()
		}
	})
}

// stackSyncPushes are the pushes a plan makes, as the hooks judge them. The
// commits are those from before the sync, which only moves them; the ones a
// branch takes over from a parent that is not published itself go with it.
func stackSyncPushes(plan repository.StackSyncPlan) []repository.PushHookRequest {
	if !plan.Publish {
		return nil
	}
	byName := map[string]repository.StackSyncBranch{}
	for _, branch := range plan.Branches {
		byName[branch.Name] = branch
	}
	var requests []repository.PushHookRequest
	for _, branch := range plan.Branches {
		if !branch.Publish || !branch.PublishAllowed || branch.Error != "" {
			continue
		}
		request := repository.PushHookRequest{Branch: branch.Name, Remote: branch.Upstream.Remote, Target: branch.Upstream.RemoteBranch,
			Force: branch.Action == repository.StackSyncActionRebase || branch.Relation == repository.StackSyncDiverged}
		seen := map[string]bool{branch.Name: true}
		for parent, ok := byName[branch.Parent]; ok && !seen[parent.Name]; parent, ok = byName[parent.Parent] {
			seen[parent.Name] = true
			if !parent.Publish && parent.LocalOID != "" {
				above := request
				above.Head = parent.LocalOID
				requests = append(requests, above)
			}
		}
		requests = append(requests, request)
	}
	return requests
}

func (a *app) applyStackSync() {
	if !a.stackSync.open || a.stackSync.loading || a.stackSync.applying || a.actionBusy || a.stackSync.plan == nil || !a.stackSync.plan.CanApply() {
		return
	}
	sync, ok := a.session.(repository.StackSyncSession)
	if !ok {
		a.stackSync.applyError = "this repository session cannot apply stack sync plans"
		return
	}
	// Apply captures this exact plan, not a branch name or mutable UI option.
	plan := *a.stackSync.plan
	session := a.session
	generation := a.generation
	a.stackSync.token++
	token := a.stackSync.token
	a.stackSync.applying = true
	a.stackSync.applyError = ""
	a.stackSync.result = nil
	a.actionBusy = true
	a.actionError = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		result, applyErr := sync.ApplyStackSync(ctx, plan)
		snapshot, snapshotErr := session.Snapshot(ctx)
		a.update(func() {
			if generation != a.generation || token != a.stackSync.token {
				return
			}
			a.stackSync.applying = false
			a.actionBusy = false
			// Every Apply attempt consumes the preview. Successful results are
			// shown separately; failures and CAS errors require a new source
			// read before another mutation can be approved.
			a.stackSync.plan = nil
			if len(result.Branches) > 0 || len(result.Pushes) > 0 {
				kept := result
				a.stackSync.result = &kept
			}
			if snapshotErr == nil {
				a.repositoryDetailsLoading = false
				a.snapshot = snapshot
				a.snapshotSeq++
				a.resetBranchCommits()
				a.resetCommitDetails()
				a.resetCommitPaging(snapshot)
				a.resetReflogPaging(snapshot)
			}
			if applyErr != nil {
				a.stackSync.applyError = safeError(applyErr)
				a.actionError = safeError(applyErr)
				if errors.Is(applyErr, repository.ErrStackSyncChanged) {
					a.stackSync.result = nil
					// Rejecting an old plan is not permission to keep displaying
					// it. Recompute immediately, preserving the visible reason.
					a.requestStackSyncPlan()
				}
				return
			}
			if snapshotErr != nil {
				a.stackSync.applyError = safeError(snapshotErr)
				a.actionError = safeError(snapshotErr)
			}
		})
	}()
}

func stackSyncShortOID(oid string) string {
	if len(oid) > 10 {
		return oid[:10]
	}
	if oid == "" {
		return "—"
	}
	return oid
}

func stackSyncRelationLabel(relation repository.StackSyncRelation) string {
	switch relation {
	case repository.StackSyncFastForward:
		return tr("ff")
	case repository.StackSyncRemoteRewritten:
		return tr("remote rewritten")
	case repository.StackSyncLocalAheadOnly:
		return tr("local ahead only")
	case repository.StackSyncUpToDate:
		return tr("up-to-date")
	case repository.StackSyncDiverged:
		return tr("diverged")
	case repository.StackSyncNoUpstream:
		return tr("no upstream")
	case repository.StackSyncUpstreamMissing:
		return tr("upstream missing")
	default:
		return string(relation)
	}
}

func stackSyncActionLabel(branch repository.StackSyncBranch) string {
	switch branch.Action {
	case repository.StackSyncActionUpdateRef:
		return trf("CAS update-ref → %s", stackSyncShortOID(branch.TargetOID))
	case repository.StackSyncActionMerge:
		if branch.Relation == repository.StackSyncFastForward {
			return trf("Real merge --ff-only → %s", stackSyncShortOID(branch.TargetOID))
		}
		return trf("Real merge → %s", stackSyncShortOID(branch.TargetOID))
	case repository.StackSyncActionRebase:
		return trf("Real rebase onto %s from %s", stackSyncShortOID(branch.TargetOID), stackSyncShortOID(branch.RebaseFromOID))
	case repository.StackSyncActionSkip:
		return tr("Skip local update")
	default:
		if branch.Publish {
			return tr("Publish with preview-OID lease")
		}
		return tr("No local change")
	}
}

func stackSyncMessageView(text string, danger bool) {
	if text == "" {
		return
	}
	color := s.Palette.Warning
	if danger {
		color = s.Palette.Danger
	}
	ui.Text(text).Selectable().Style(s.TextColor(color), smallText(1))
}

// stackSyncMuted and stackSyncLine are the plan's secondary lines.
func stackSyncMuted(text string) ui.Element {
	return ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
}

func stackSyncLine(text string) ui.Element {
	return stackSyncMuted(text).Style(s.SingleLine(true), s.MinWidth(0))
}

func stackSyncCard(gap float32) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Gap(gap), s.Padding(8, 10), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
}

func stackSyncPlanBranchView(branch repository.StackSyncBranch) {
	stackSyncCard(4).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(branchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(branch.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0)).Tooltip(branch.Ref)
			pillBadge(stackSyncRelationLabel(branch.Relation))
			ui.Spacer()
			if branch.Current {
				pillBadge(tr("Current"))
			}
		})
		action := ui.Text(stackSyncActionLabel(branch)).Style(s.SingleLine(true), s.MinWidth(0))
		richTooltip(action, richTip{Title: tr("Local and target commits"),
			Mono: []string{"local " + branch.LocalOID, "target " + branch.TargetOID}})
		ui.Row().Style(s.Gap(10)).Children(func() {
			oids := stackSyncMuted(trf("%s → %s", stackSyncShortOID(branch.LocalOID), stackSyncShortOID(branch.TargetOID)))
			richTooltip(oids, richTip{Title: tr("Local → target"), Mono: []string{branch.LocalOID, branch.TargetOID}})
			if branch.Parent != "" {
				stackSyncLine(trf("parent %s", branch.Parent)).Tooltip(branch.ParentOID)
			}
			if branch.Ahead != 0 || branch.Behind != 0 {
				stackSyncMuted(trf("ahead %d · behind %d", branch.Ahead, branch.Behind))
			}
		})
		if branch.Upstream.Ref != "" {
			upstream := stackSyncLine(trf("upstream %s/%s · %s", branch.Upstream.Remote, branch.Upstream.RemoteBranch,
				stackSyncShortOID(branch.Upstream.OID)))
			richTooltip(upstream, richTip{Title: tr("Upstream"), Mono: []string{branch.Upstream.Ref, branch.Upstream.OID}})
		}
		if branch.WorktreePath != "" {
			operation := ""
			if branch.LiveOperation != "" {
				operation = trf(" · live %s", branch.LiveOperation)
			}
			stackSyncLine(trf("worktree %s%s", branch.WorktreePath, operation)).Tooltip(branch.WorktreePath)
		}
		if branch.MayUseUpdateRefs {
			stackSyncMuted(tr("rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again."))
		}
		for _, warning := range branch.Warnings {
			stackSyncMessageView(warning, false)
		}
		stackSyncMessageView(branch.Error, true)
	})
}

func stackSyncPlanView(plan repository.StackSyncPlan) {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(trf("Base %s · %s", plan.MainBranch, stackSyncShortOID(plan.MainOID))).Style(muted).Tooltip(plan.MainOID)
		ui.Text(trf("Current %s · plan %s", plan.CurrentBranch, stackSyncShortOID(plan.SourceID))).
			Style(muted, s.SingleLine(true)).Tooltip(plan.SourceID)
		if len(plan.Merged) > 0 {
			ui.Text(trf("Excluded %d branch%s already merged into %s.", len(plan.Merged), pluralS(len(plan.Merged)), plan.MainBranch)).
				Style(muted)
		}
		if plan.RebaseUpdateRefs {
			ui.Text(tr("rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.")).
				Style(muted)
		}
		if len(plan.Branches) == 0 {
			ui.Text(tr("No unmerged local branches need review.")).Style(muted)
			return
		}
		for _, branch := range plan.Branches {
			stackSyncPlanBranchView(branch)
		}
	})
}

func stackSyncResultBranchesView(result repository.StackSyncResult) {
	if len(result.Branches) == 0 {
		return
	}
	ui.Text(tr("Local branch results")).Style(s.FontWeight(s.Bold))
	for _, branch := range result.Branches {
		stackSyncCard(3).Children(func() {
			title := branch.Name
			if branch.Updated {
				title += trf(" · %s → %s", stackSyncShortOID(branch.OldOID), stackSyncShortOID(branch.NewOID))
			} else if branch.Skipped {
				title += " · " + tr("skipped")
			}
			titleText := ui.Text(title).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			richTooltip(titleText, richTip{Title: tr("Before → after"), Mono: []string{branch.OldOID, branch.NewOID}})
			if branch.Driver != "" {
				ui.Text(branch.Driver).Style(s.TextColor(s.Palette.Accent), smallText(1))
			}
			if branch.UpdateRefsTODO != "" {
				stackSyncLine(trf("Driven by Git's actual rebase TODO: %s", branch.UpdateRefsTODO)).Tooltip(branch.UpdateRefsTODO)
			}
			for _, warning := range branch.Warnings {
				stackSyncMessageView(warning, false)
			}
			stackSyncMessageView(branch.Error, true)
		})
	}
}

// stackSyncPushGroups is display-only grouping. Applying and recording pushes
// remains independent per branch, and no group claims remote atomicity.
func stackSyncPushGroups(pushes []repository.StackSyncPushResult) [][]repository.StackSyncPushResult {
	byRemote := map[string][]repository.StackSyncPushResult{}
	for _, push := range pushes {
		byRemote[push.Remote] = append(byRemote[push.Remote], push)
	}
	remotes := make([]string, 0, len(byRemote))
	for remote := range byRemote {
		remotes = append(remotes, remote)
	}
	sort.Strings(remotes)
	groups := make([][]repository.StackSyncPushResult, 0, len(remotes))
	for _, remote := range remotes {
		group := byRemote[remote]
		sort.SliceStable(group, func(i, j int) bool { return group[i].Branch < group[j].Branch })
		groups = append(groups, group)
	}
	return groups
}

func stackSyncPushResultsView(result repository.StackSyncResult) {
	if len(result.Pushes) == 0 {
		return
	}
	ui.Text(tr("Remote publication · independent, not transactional")).Style(s.FontWeight(s.Bold))
	for _, group := range stackSyncPushGroups(result.Pushes) {
		remote := group[0].Remote
		published := 0
		for _, push := range group {
			if push.Published {
				published++
			}
		}
		stackSyncCard(5).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(remotesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
				ui.Text(remote).Style(s.FontWeight(s.Bold), s.Grow(1))
				stackSyncMuted(trf("%d/%d published", published, len(group)))
			})
			for _, push := range group {
				color, status := s.Palette.Accent, tr("Published")
				if !push.Published {
					color, status = s.Palette.Danger, tr("Failed")
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Text(trf("%s · %s → %s/%s · %s", status, push.Branch, push.Remote, push.RemoteBranch,
						stackSyncShortOID(push.LocalOID))).Style(s.TextColor(color), s.SingleLine(true)).Tooltip(push.LocalOID)
					stackSyncLine(trf("force-with-lease expected remote %s", stackSyncShortOID(push.ExpectedRemoteOID))).
						Tooltip(push.ExpectedRemoteOID)
					stackSyncMessageView(push.Error, true)
				})
			}
		})
	}
	stackSyncMuted(tr("Each remote branch was attempted independently. A failure does not roll back another remote or any local update."))
}

func (a *app) stackSyncModal() {
	a.actionDialog(func() bool { return a.stackSync.open }, 780, "Sync stack", a.closeStackSync, func(_, _ ui.Element) {
		applying := func() bool { return a.stackSync.applying }
		locked := func() bool { return a.stackSync.loading || a.stackSync.applying || a.stackSync.result != nil }
		replan := func() {
			a.stackSync.applyError = ""
			a.requestStackSyncPlan()
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
				ui.Icon(branchesIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("Sync stack")).Style(s.FontWeight(s.Bold), s.FontSize(17))
				stackSyncMuted(tr("Review the frozen Git operation for every branch."))
			})
			iconButton("Close stack sync", "Escape", closeIcon, applying, a.closeStackSync)
		})
		ui.Row().Style(s.Align(s.End), s.Gap(12), s.Wrap(true)).Children(func() {
			publish := bindFunc(func() bool { return a.stackSync.publish }, func(on bool) {
				a.stackSync.publish = on
				replan()
			})
			recordedInput(ui.Checkbox(publish, tr("Publish changed branches"))).Disabled(liveBool(locked))
			mode := bindFunc(func() string { return a.stackSync.mode }, func(value string) {
				a.stackSync.mode = value
				replan()
			})
			recordedInput(selectField(mode, []string{string(repository.StackSyncRebase), string(repository.StackSyncMerge)})).
				Label(tr("Divergence strategy")).Disabled(liveBool(locked))
		})
		ui.Show(live(func() bool { return a.stackSync.publish && a.stackSync.result == nil }), func() {
			stackSyncMuted(tr("Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction."))
		})
		ui.DynamicOn(live(func() [2]string { return [2]string{a.stackSync.planError, a.stackSync.applyError} }), func(errs [2]string) {
			stackSyncMessageView(errs[0], true)
			stackSyncMessageView(errs[1], true)
		})
		ui.Show(live(func() bool { return a.stackSync.loading }), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Building a fresh stack sync plan"))
				ui.Text(tr("Reading live refs, topology, upstreams, worktrees, and operations…")).
					Style(s.TextColor(s.Palette.TextMuted))
			})
		})
		type shown struct {
			plan   *repository.StackSyncPlan
			result *repository.StackSyncResult
			empty  bool
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 6, 0, 0)).Children(func() {
				ui.DynamicOn(live(func() shown {
					return shown{a.stackSync.plan, a.stackSync.result, !a.stackSync.loading && a.stackSync.planError == ""}
				}), func(now shown) {
					switch {
					case now.result != nil:
						failures := 0
						for _, push := range now.result.Pushes {
							if !push.Published {
								failures++
							}
						}
						title, color := tr("Stack sync results"), s.Palette.Accent
						if failures > 0 {
							title = trf("Stack sync finished with %d publication failure%s", failures, pluralS(failures))
							color = s.Palette.Warning
						}
						ui.Text(title).Style(s.FontWeight(s.Bold), s.TextColor(color))
						stackSyncResultBranchesView(*now.result)
						stackSyncPushResultsView(*now.result)
					case now.plan != nil:
						stackSyncPlanView(*now.plan)
					case now.empty:
						ui.Text(tr("Provide a fresh plan to review stack synchronization.")).Style(s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Close")).Disabled(liveBool(applying)).OnClick(handler(a.closeStackSync))
			ui.DynamicOn(live(func() bool { return a.stackSync.result != nil }), func(done bool) {
				label := "Refresh plan"
				if done {
					label = "New plan"
				}
				navButton(tr(label)).Disabled(liveBool(func() bool { return a.stackSync.loading || a.stackSync.applying })).
					OnClick(handler(func() {
						a.actionError = ""
						replan()
					}))
			})
			navPrimaryButton(tr("Apply plan")).Disabled(liveBool(func() bool {
				return a.stackSync.loading || a.stackSync.applying || a.stackSync.plan == nil || !a.stackSync.plan.CanApply()
			})).OnClick(handler(a.beginApplyStackSync))
		})
	})
}
