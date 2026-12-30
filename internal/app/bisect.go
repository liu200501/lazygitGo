package app

import (
	"context"
	"errors"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openBisectStartForm starts a bisect with the selected commit as bad. The
// known-good revision is a separate input because choosing that boundary is
// the step that determines how much history Git must search.
func (a *app) openBisectStartForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
		a.confirmBisectMark("bad", commit.Hash)
		return
	}
	a.bisectBadCommit = commit
	a.bisectBadRef, a.bisectBadKind, a.bisectBadTip = commit.ShortHash, "Commit", ""
	a.bisectGoodKind, a.bisectGoodTip = "Branch", ""
	a.bisectGoodRef = ""
	a.bisectFormError = ""
	a.bisectStash = len(a.snapshot.Files) > 0
	a.showBisectForm = true
}

// openBisectStartFromHead starts the bisect form with the checked-out commit
// as the bad one, which is where a bug is usually noticed.
func (a *app) openBisectStartFromHead() {
	head := a.snapshot.HeadHash
	if head == "" {
		a.notify("warning", tr("Nothing to bisect"), tr("This repository has no commits yet."))
		return
	}
	commit := repository.Commit{Hash: head, ShortHash: head[:min(len(head), 7)], Subject: tr("The checked-out commit")}
	for _, known := range a.snapshot.Commits {
		if known.Hash == head {
			commit = known
			break
		}
	}
	a.openBisectStartForm(commit)
	// The bug is usually in what the branch holds now: name the branch, which
	// follows it, rather than the commit it is at.
	if branch := a.snapshot.Branch; a.showBisectForm && branch != "" && !strings.HasPrefix(branch, "(") && !strings.Contains(branch, "detached") {
		a.bisectBadRef, a.bisectBadKind = branch, "Branch"
	}
}

func (a *app) confirmBisectStart() {
	good := bisectSideRef(a.bisectGoodKind, a.bisectGoodRef, a.bisectGoodTip)
	bad := bisectSideRef(a.bisectBadKind, a.bisectBadRef, a.bisectBadTip)
	if bad == "" {
		a.bisectFormError = "Enter a known-bad commit, branch or tag."
		return
	}
	if bad == a.bisectBadCommit.ShortHash && a.bisectBadCommit.Hash != "" {
		bad = a.bisectBadCommit.Hash
	}
	if good == "" {
		a.bisectFormError = "Enter a known-good commit, branch or tag."
		return
	}
	// The form already says which is bad and which is good: no second question.
	stash := a.bisectStash && len(a.snapshot.Files) > 0
	a.beginRepositoryActionMessage(tr("Started bisect"), "",
		func(ctx context.Context, session repository.Session) error {
			if stash {
				err := requireStashSession(session).StashChanges(ctx, bisectStashMessage, false)
				switch {
				case errors.Is(err, repository.ErrNothingStashed):
					// Only untracked files: nothing was saved, so there is
					// nothing of ours to bring back.
					stash = false
				case err != nil:
					return err
				}
			}
			if err := requireHistorySession(session).BisectStart(ctx, bad, good); err != nil {
				if stash {
					// The changes come back where they were.
					if failed := requireStashSession(session).ApplyStash(ctx, 0, true); failed != nil {
						return &bisectStashError{start: err, restore: failed}
					}
				}
				return err
			}
			return nil
		}, func() {
			a.bisectRun = bisectRunUI{}
			a.showBisectForm = false
			a.bisectGoodRef = ""
			a.bisectStashed = stash
		})
}

// bisectStashError is a bisect that did not start and left the changes it had
// stashed in the stash.
type bisectStashError struct{ start, restore error }

func (e *bisectStashError) Error() string   { return e.start.Error() + "\n" + e.restore.Error() }
func (e *bisectStashError) Unwrap() []error { return []error{e.start, e.restore} }

func (a *app) notifyBisectStashKept(err *bisectStashError) {
	a.notifyToast(appToast{
		kind:  "error",
		title: "Bisect did not start, and your changes are in the stash",
		description: trf("They could not be put back, but they are not lost: the stash is named %q. Apply it from Stash.", bisectStashMessage) +
			"\n" + safeError(err.restore) + "\n" + safeError(err.start),
		action: "Open Stash",
		onAction: func() {
			// The form would cover the page.
			a.showBisectForm = false
			a.setWorkspaceTab(sectionStash)
		},
		moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
		timeout:     30 * time.Second,
		keepTimeout: true,
	})
}

func (a *app) confirmBisectMark(term, ref string) {
	if a.actionBusy || a.session == nil {
		return
	}
	// Marking is undone by marking again, and a bisect takes many marks: no question each time.
	var done string
	a.beginRepositoryActionMessage(trf("Marked commit %s", term), "",
		func(ctx context.Context, session repository.Session) error {
			var err error
			done, err = requireHistorySession(session).BisectMark(ctx, term, ref)
			return err
		}, func() {
			if done != "" {
				a.notify("success", "Bisect found the first bad commit", done)
			}
		})
}

func shortHashForBisect(ref string) string {
	// A full rev hash has a more readable short form in dialog labels.
	if len(ref) == 40 {
		return ref[:10]
	}
	return ""
}

func (a *app) confirmBisectReset() {
	if a.snapshot.Bisect == nil || !a.snapshot.Bisect.Active || a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset Bisect",
		message:      tr("Reset the current bisect and return to your original checkout?"),
		detail:       tr("The marks are discarded. This does not delete the commits or undo edits you made while testing."),
		confirmLabel: "Reset",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Reset bisect"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).BisectReset(ctx)
				}, func() {
					a.bisectRun = bisectRunUI{}
					if a.bisectStashed {
						a.bisectStashed = false
						a.notify("info", tr("Your changes are in a stash"), trf("They were stashed as %q when the bisect started. Apply it from Stash to get them back.", bisectStashMessage))
					}
				})
		},
	})
}

func (a *app) bisectBanner() {
	ui.Show(live(func() bool { return a.snapshot.Bisect != nil && a.snapshot.Bisect.Active }), func() {
		short := func(hash string) string { return hash[:min(len(hash), 10)] }
		state := func() repository.BisectState {
			if a.snapshot.Bisect == nil {
				return repository.BisectState{}
			}
			return *a.snapshot.Bisect
		}
		found := func() bool { return state().Done != "" }
		ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Accent.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.35)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Bisect in progress")).Style(s.FontWeight(s.Bold))
				ui.Show(live(func() bool { return state().StepsLeft > 0 }), func() {
					ui.Text(live(func() string { return trf("Steps left: %d", state().StepsLeft) })).
						Style(smallText(1), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.NoShrink(true),
							s.Padding(1, 8), cornerRadius(999), s.Background(s.Palette.Accent.Alpha(0.16))).
						Tooltip(tr("How many more marks it takes, at most, to find the first bad commit"))
				})
				// Once nothing is left to test, say which commit it found.
				ui.Show(live(found), func() {
					ui.Text(live(func() string { return trf("First bad commit: %s", short(state().Done)) })).
						Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Bold), s.NoShrink(true))
					ui.Text(live(func() string { return state().DoneSubject })).
						Style(s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
					services := currentServices()
					flatIconButton("Copy hash and title", "Copy the first bad commit's hash and title", copyIcon, 14, 4,
						func() bool { return false }, func() {
							a.notifyCopied(services, "hash and title", strings.TrimSpace(state().Done+" "+state().DoneSubject))
						})
				}, func() {
					ui.Text(live(func() string {
						if a.bisectRun.cancel != nil {
							return trf("Test %d · %s", a.bisectRun.step, short(a.bisectRun.current))
						}
						if current := state().Current; current != "" {
							return trf("Testing %s", short(current))
						}
						return ""
					})).Style(s.TextColor(s.Palette.TextMuted))
				})
				ui.Spacer()
				ui.Show(live(func() bool { return !found() && a.bisectRun.cancel == nil }), func() {
					for _, mark := range []struct {
						label, term, tip string
						icon             *ui.SVG
					}{
						{"Bad", "bad", "This commit has the bug", thumbDownIcon},
						{"Good", "good", "This commit does not have the bug", thumbUpIcon},
						{"Skip", "skip", "This commit cannot be tested", skipIcon},
					} {
						iconTextButtonState(mark.label, mark.tip, mark.icon, false, func() bool { return a.actionBusy },
							func() { a.confirmBisectMark(mark.term, "") })
					}
				})
				ui.Show(live(found), func() {
					iconTextButtonState("Show commit", "Open the first bad commit in History", graphIcon, false, func() bool { return a.actionBusy },
						func() { a.showCommitInHistory(state().Done) })
				})
				iconTextButtonState("Reset", "End the bisect and return to your original checkout", undoIcon, false, func() bool { return a.actionBusy },
					a.confirmBisectReset)
			})
			a.bisectRunControls()
			ui.Show(live(func() bool { return a.bisectRun.cancel == nil }), func() {
				ui.Text(live(func() string {
					marks := state()
					return trf("Marks: %d bad · %d good · %d skipped", len(marks.Bad), len(marks.Good), len(marks.Skipped))
				})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		})
	})
}

func (a *app) bisectFormModal() {
	closeForm := func() { a.showBisectForm = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.showBisectForm }, 660, "Start Bisect", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(searchIcon, tr("Start Bisect"), func() string {
			return tr("Name a commit where the bug is there and one where it is not.")
		}, "Close bisect form", closeForm)
		submit := handler(func() {
			if !a.actionBusy {
				a.confirmBisectStart()
			}
		})
		a.bisectSideForm("Known bad revision", &a.bisectBadKind, &a.bisectBadRef, &a.bisectBadTip, submit, false)
		a.bisectRevisionLine(func() string { return bisectSideRef(a.bisectBadKind, a.bisectBadRef, a.bisectBadTip) })
		a.bisectMissingLine(&a.bisectBadKind, &a.bisectBadRef)
		a.bisectSideForm("Known good revision", &a.bisectGoodKind, &a.bisectGoodRef, &a.bisectGoodTip, submit, true)
		a.bisectRevisionLine(func() string { return bisectSideRef(a.bisectGoodKind, a.bisectGoodRef, a.bisectGoodTip) })
		a.bisectMissingLine(&a.bisectGoodKind, &a.bisectGoodRef)
		ui.Show(live(func() bool { return len(a.snapshot.Files) > 0 }), func() {
			ui.Checkbox(bind(&a.bisectStash), tr("Stash my changes first, so the checkouts cannot overwrite them (if any)"))
		})
		ui.Show(live(func() bool { return a.bisectFormError != "" }), func() {
			ui.Text(live(func() string { return tr(a.bisectFormError) })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Start")).Disabled(liveBool(func() bool {
				return a.actionBusy || bisectSideRef(a.bisectGoodKind, a.bisectGoodRef, a.bisectGoodTip) == "" || bisectSideRef(a.bisectBadKind, a.bisectBadRef, a.bisectBadTip) == ""
			})).OnClick(handler(a.confirmBisectStart))
		})
	})
}

// bisectResolve finds the commit of the history shown that ref names: a hash or
// the start of one, the checked-out branch, or a branch or tag on a commit.
func (a *app) bisectResolve(ref string) (repository.Commit, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return repository.Commit{}, false
	}
	for _, commit := range a.snapshot.Commits {
		if (ref == a.snapshot.Branch && commit.Hash == a.snapshot.HeadHash) || strings.HasPrefix(commit.Hash, ref) {
			return commit, true
		}
		for _, tag := range commit.Tags() {
			if tag == ref {
				return commit, true
			}
		}
		for _, r := range commit.Refs() {
			if r.Name == ref {
				return commit, true
			}
		}
	}
	return repository.Commit{}, false
}

// bisectCommitDetail is what a commit row says when hovered.
func bisectCommitDetail(commit repository.Commit) string {
	text := commit.Subject + "\n" + commit.Hash + "\n" + commit.AuthorName
	if commit.AuthorEmail != "" {
		text += " <" + commit.AuthorEmail + ">"
	}
	if commit.UnixTimestamp > 0 {
		text += "\n" + time.Unix(commit.UnixTimestamp, 0).Format("2006-01-02 15:04")
	}
	return text
}

// bisectRevisionLine shows under a side of the form the commit it names: the
// author's photo, the message and the hash, and the whole story on hover.
func (a *app) bisectRevisionLine(ref func() string) {
	ui.DynamicOn(live(func() string {
		commit, ok := a.bisectResolve(ref())
		if !ok {
			return ""
		}
		return commit.Hash
	}), func(hash string) {
		if hash == "" {
			return
		}
		commit, _ := a.bisectResolve(hash)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Tooltip(bisectCommitDetail(commit)).Children(func() {
			a.authorAvatarSized(commit, a.avatarSize)
			ui.Text(commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Text(commit.ShortHash).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.NoShrink(true))
		})
	})
}

// bisectStashMessage names the stash that keeps the changes a bisect would
// overwrite.
const bisectStashMessage = "Before bisect"

// bisectSideRef is the revision one side of the form names: the commit typed
// for a branch or tag when there is one, else the name itself.
func bisectSideRef(kind, name, tip string) string {
	name, tip = strings.TrimSpace(name), strings.TrimSpace(tip)
	if kind != "Commit" && tip != "" && name != "" {
		return tip
	}
	return name
}

// bisectKinds are what a side of the form can name, first to last.
var bisectKinds = []string{"Branch", "Tag", "Commit"}

func (a *app) bisectTagChoices() []contributorBranchChoice {
	var choices []contributorBranchChoice
	for _, tag := range a.snapshot.Tags {
		choices = append(choices, contributorBranchChoice{branch: tag.Name, label: tag.Name})
	}
	return choices
}

// bisectSideForm is one revision of the form in two steps: what kind of name it
// is, then the name, from the branches or tags there are or typed for a
// commit. For a branch or a tag a commit on it can be typed as well, which
// stands for the revision when it is not empty.
func (a *app) bisectSideForm(title string, kind, name, tip *string, submit func(), good bool) {
	if *kind == "" {
		*kind = "Branch"
	}
	// A thumb down marks the commit with the bug, a thumb up the one without.
	mark, color := thumbDownIcon, s.Palette.Danger
	if good {
		mark, color = thumbUpIcon, s.Palette.Success
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Icon(mark).Style(s.FontSize(16), s.TextColor(color))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		labels := make([]string, len(bisectKinds))
		for i, k := range bisectKinds {
			labels[i] = tr(k)
		}
		chosen := bindFunc(func() string { return tr(*kind) }, func(label string) {
			for i, k := range bisectKinds {
				if labels[i] == label && *kind != k {
					*kind, *name, *tip = k, "", ""
				}
			}
		})
		recordedInput(selectField(chosen, labels)).Label(tr(title)+" — "+tr("Kind")).Style(s.Width(96), s.Height(32))
		ui.DynamicOn(live(func() string { return *kind }), func(k string) {
			if k == "Commit" {
				a.bisectCommitPicker(title, name)
				return
			}
			choices := func() []contributorBranchChoice {
				if k == "Tag" {
					return a.bisectTagChoices()
				}
				var all []contributorBranchChoice
				for _, choice := range a.contributorBranchChoices() {
					if choice.branch != "" {
						all = append(all, choice)
					}
				}
				return all
			}
			// What is typed stays as the name, a choice or not; typed in
			// another case, it becomes the choice it names.
			typed := func(text string) {
				*name = bisectChoiceNamed(choices(), strings.TrimSpace(text))
				redraw()
			}
			placeholder := tr("Choose a branch")
			if k == "Tag" {
				placeholder = tr("Choose a tag")
			}
			a.branchPickerWith(branchPickerSpec{
				fill: true, height: 32, shown: func() string { return *name },
				label: tr(title), placeholder: placeholder, choices: choices,
				text:   func(choice contributorBranchChoice) string { return choice.branch },
				choose: func(branch, _ string) { *name = branch },
				typed:  typed,
			})
			input := textInput(bind(tip)).Placeholder(tr("Commit on it (optional)"))
			input.OnSubmit(handler(submit))
			recordedField(input.Element).Label(tr(title)+" — "+tr("Commit on it (optional)")).Style(s.Grow(1), s.MinWidth(0), s.Height(32))
		})
	})
}

// bisectChoiceNamed is the choice text names, or text as it is.
func bisectChoiceNamed(choices []contributorBranchChoice, text string) string {
	named := text
	for _, choice := range choices {
		if choice.branch == text {
			return text
		}
		if text != "" && strings.EqualFold(choice.branch, text) {
			named = choice.branch
		}
	}
	return named
}

// bisectMissingLine says under a side of the form that the branch or tag typed
// there does not exist.
func (a *app) bisectMissingLine(kind, name *string) {
	missing := func() string {
		text := strings.TrimSpace(*name)
		if text == "" {
			return ""
		}
		switch *kind {
		case "Branch":
			for _, choice := range a.contributorBranchChoices() {
				if choice.branch == text {
					return ""
				}
			}
			return trf("No branch named %s", text)
		case "Tag":
			for _, tag := range a.snapshot.Tags {
				if tag.Name == text {
					return ""
				}
			}
			return trf("No tag named %s", text)
		}
		return ""
	}
	ui.Show(live(func() bool { return missing() != "" }), func() {
		ui.Text(live(missing)).Style(smallText(1), s.TextColor(s.Palette.Danger))
	})
}

// bisectCommitPicker is a field for a commit that is typed or chosen: the
// latest commits of the history, narrowed as the hash, the message or the
// author is typed, each with the author's photo, its message and hash.
func (a *app) bisectCommitPicker(title string, name *string) {
	commits := map[string]repository.Commit{}
	choices := func() []contributorBranchChoice {
		list := make([]contributorBranchChoice, 0, len(a.snapshot.Commits))
		for _, commit := range a.snapshot.Commits {
			commits[commit.Hash] = commit
			list = append(list, contributorBranchChoice{branch: commit.Hash, label: commit.Subject})
		}
		return list
	}
	muted := s.TextColor(s.Palette.TextMuted)
	a.branchPickerWith(branchPickerSpec{
		fill: true, height: 32, limit: 50, popupWidth: 460, icon: graphIcon,
		shown: func() string { return shortBisectHash(*name) },
		label: tr(title), placeholder: tr("Search by message, author or hash"), choices: choices,
		text: func(choice contributorBranchChoice) string { return shortBisectHash(choice.branch) },
		haystack: func(choice contributorBranchChoice) string {
			commit := commits[choice.branch]
			return commit.Hash + " " + commit.Subject + " " + commit.AuthorName
		},
		render: func(choice contributorBranchChoice) {
			commit := commits[choice.branch]
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Tooltip(bisectCommitDetail(commit)).Children(func() {
				a.authorAvatarSized(commit, a.avatarSize)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(commit.Subject).Style(s.SingleLine(true))
					ui.Text(commit.AuthorName).Style(muted, smallText(1), s.SingleLine(true))
				})
				ui.Text(commit.ShortHash).Style(muted, smallText(1), s.NoShrink(true), s.SingleLine(true))
			})
		},
		choose: func(hash, _ string) { *name = hash },
		typed:  func(text string) { *name = strings.TrimSpace(text) },
	})
}

func shortBisectHash(hash string) string {
	if len(hash) == 40 {
		return hash[:10]
	}
	return hash
}
