package app

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitDateState is the form that changes the dates of one commit or of the
// commits chosen in batch selection. Nothing is read from Git while it is up.
type commitDateState struct {
	open    bool
	commits []repository.Commit
	// modeChoice and fieldsChoice index commitDateModes and commitDateFieldSets.
	modeChoice, fieldsChoice int
	at, shift, step          string
}

type commitDateModeEntry struct {
	mode  repository.CommitDateMode
	label string
	hint  string
}

// commitDateModes are the ways to change dates. A single commit has no run to
// spread, so it is offered only the first two.
var commitDateModes = []commitDateModeEntry{
	{repository.DatesShift, "Move by", "Moves every date by the same amount, so the gaps between the commits stay."},
	{repository.DatesSet, "Set to", "Gives every chosen commit the same date and time."},
	{repository.DatesSpread, "Spread", "The oldest commit gets the start, and each newer one a little more."},
}

var commitDateFieldSets = []struct {
	fields repository.CommitDateFields
	label  string
	hint   string
}{
	{repository.DatesBoth, "Both", "The author date is when the work was written; the committer date is when it entered the repository."},
	{repository.DatesAuthor, "Author date", "What the log shows. The committer date stays as it is."},
	{repository.DatesCommitter, "Committer date", "What hosting sites and --since order by. The author date stays as it is."},
}

func (a *app) commitDateModeList() []commitDateModeEntry {
	if len(a.commitDate.commits) < 2 {
		return commitDateModes[:2]
	}
	return commitDateModes
}

// openCommitDateForm opens the form for the commits given: the clicked one,
// or the selected run.
func (a *app) openCommitDateForm(commits []repository.Commit) {
	if a.actionBusy || a.session == nil || len(commits) == 0 {
		return
	}
	a.showCommitTagForm, a.showCommitBranchForm, a.showCommitRewordForm = false, false, false
	a.commitAttribute = commitAttributeState{}
	state := commitDateState{open: true, commits: commits}
	if len(commits) == 1 {
		state.modeChoice = 1
		state.at = time.Unix(commits[0].UnixTimestamp, 0).Format("2006-01-02 15:04")
	} else {
		state.at = time.Unix(commits[len(commits)-1].UnixTimestamp, 0).Format("2006-01-02 15:04")
		state.step = "1h"
	}
	a.commitDate = state
}

func (a *app) openBatchCommitDateForm() { a.openCommitDateForm(a.selectedCommitsForBatch()) }

func (a *app) closeCommitDateForm() { a.commitDate = commitDateState{} }

var dateTimeLayouts = []string{
	"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02",
}

// parseCommitDateTime reads a date and time in the person's own time zone.
func parseCommitDateTime(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	for _, layout := range dateTimeLayouts {
		if at, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("Write it as 2026-12-16 18:30")
}

var durationPart = regexp.MustCompile(`^(\d+)\s*([wdhms])`)

// parseCommitDuration reads "+2h", "-1d 3h 30m", "90m": a sign, then numbers
// with the units w, d, h, m and s.
func parseCommitDuration(text string) (time.Duration, error) {
	rest := strings.TrimSpace(text)
	sign := time.Duration(1)
	switch {
	case strings.HasPrefix(rest, "-"):
		sign, rest = -1, strings.TrimSpace(rest[1:])
	case strings.HasPrefix(rest, "+"):
		rest = strings.TrimSpace(rest[1:])
	}
	if rest == "" {
		return 0, fmt.Errorf("Write an amount such as +2h, -1d 3h or 90m")
	}
	var total time.Duration
	units := map[string]time.Duration{"w": 7 * 24 * time.Hour, "d": 24 * time.Hour, "h": time.Hour, "m": time.Minute, "s": time.Second}
	for rest != "" {
		match := durationPart.FindStringSubmatch(rest)
		if match == nil {
			return 0, fmt.Errorf("Write an amount such as +2h, -1d 3h or 90m")
		}
		const longest = 200 * 365 * 24 * time.Hour
		n, err := strconv.Atoi(match[1])
		if err != nil || time.Duration(n) > longest/units[match[2]] {
			return 0, fmt.Errorf("That amount is too large")
		}
		total += time.Duration(n) * units[match[2]]
		if total > longest {
			return 0, fmt.Errorf("That amount is too large")
		}
		rest = strings.TrimSpace(rest[len(match[0]):])
	}
	return sign * total, nil
}

// commitDateChange reads the form into a change, or says what is wrong with it.
func (a *app) commitDateChange() (repository.CommitDateChange, string) {
	state := a.commitDate
	modes := a.commitDateModeList()
	if state.modeChoice < 0 || state.modeChoice >= len(modes) {
		return repository.CommitDateChange{}, ""
	}
	change := repository.CommitDateChange{Mode: modes[state.modeChoice].mode, Fields: commitDateFieldSets[state.fieldsChoice].fields}
	switch change.Mode {
	case repository.DatesShift:
		d, err := parseCommitDuration(state.shift)
		if strings.TrimSpace(state.shift) == "" {
			return change, ""
		}
		if err != nil {
			return change, tr(err.Error())
		}
		if d == 0 {
			return change, tr("A shift of zero changes nothing")
		}
		change.Shift = d
	case repository.DatesSet, repository.DatesSpread:
		if strings.TrimSpace(state.at) == "" {
			return change, ""
		}
		at, err := parseCommitDateTime(state.at)
		if err != nil {
			return change, tr(err.Error())
		}
		change.At = at
		if change.Mode == repository.DatesSpread {
			step, err := parseCommitDuration(state.step)
			if err != nil || step < 0 {
				return change, tr("Write the gap as a positive amount such as 1h or 30m")
			}
			change.Step = step
		}
	}
	return change, ""
}

// commitDateReady reports whether the form holds a change that can be reviewed.
func (a *app) commitDateReady() bool {
	change, problem := a.commitDateChange()
	if problem != "" {
		return false
	}
	switch change.Mode {
	case repository.DatesShift:
		return change.Shift != 0
	case repository.DatesSet:
		return !change.At.IsZero()
	case repository.DatesSpread:
		return !change.At.IsZero() && strings.TrimSpace(a.commitDate.step) != ""
	}
	return false
}

func commitDateText(t time.Time) string {
	return t.Format("2006-01-02 15:04 -07:00")
}

func shownNames(names []string) string {
	if len(names) <= 3 {
		return strings.Join(names, ", ")
	}
	return trf("%s and %d more", strings.Join(names[:3], ", "), len(names)-3)
}

// reviewCommitDates opens the question at once, with the change held back,
// and fills in what it would do and disturb when the read arrives. Closing the
// question stops the read.
func (a *app) reviewCommitDates() {
	if a.actionBusy || a.session == nil || a.confirm != nil || !a.commitDateReady() {
		return
	}
	change, _ := a.commitDateChange()
	commits := a.commitDate.commits
	session := a.session
	generation := a.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	found := new(confirmNotice)
	request := confirmRequest{
		title:         "Change Commit Dates",
		message:       trf("Change the dates of %d commits?", len(commits)),
		confirmLabel:  "Apply",
		destructive:   true,
		disabled:      true,
		checkingLabel: tr("Checking what this changes…"),
		cancelCheck:   cancel,
		notice:        func() confirmNotice { return *found },
	}
	if len(commits) == 1 {
		request.message = trf("Change the date of %s?", commits[0].ShortHash)
	}
	request.run = func() {
		message := trf("Changed the dates of %d commits", len(commits))
		if len(commits) == 1 {
			message = trf("Changed the date of %s", commits[0].ShortHash)
		}
		a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).SetCommitDates(ctx, commits, change)
		}, func() {
			a.commitSelection = nil
			a.closeCommitDateForm()
		})
	}
	a.askConfirm(request)
	shown := a.confirm
	if shown == nil {
		cancel()
		return
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		preview, err := requireHistorySession(session).PreviewCommitDates(ctx, commits, change)
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if generation != a.generation || a.confirm != shown {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			if preview.Unchanged == len(preview.Lines) {
				a.cancelConfirm()
				a.notify("", "Nothing to change", tr("These commits already have that date."))
				return
			}
			fillCommitDateRequest(shown, found, preview, change)
		})
	}()
}

// fillCommitDateRequest shows what the change does, and every warning it
// earned, and lets Change dates go.
func fillCommitDateRequest(request *confirmRequest, found *confirmNotice, preview repository.CommitDatePreview, change repository.CommitDateChange) {
	var detail []string
	shownLines := preview.Lines
	if len(shownLines) > 6 {
		shownLines = shownLines[:6]
	}
	for _, line := range shownLines {
		text := line.ShortHash + "  "
		if change.Fields != repository.DatesCommitter {
			text += commitDateText(line.AuthorBefore) + " → " + commitDateText(line.AuthorAfter)
		} else {
			text += commitDateText(line.CommitterBefore) + " → " + commitDateText(line.CommitterAfter)
		}
		detail = append(detail, text)
	}
	if len(preview.Lines) > len(shownLines) {
		detail = append(detail, trf("… and %d more", len(preview.Lines)-len(shownLines)))
	}
	switch change.Fields {
	case repository.DatesBoth:
		detail = append(detail, "", tr("Both the author date and the committer date change."))
	case repository.DatesAuthor:
		detail = append(detail, "", tr("Only the author date changes; the committer date stays."))
	case repository.DatesCommitter:
		detail = append(detail, "", tr("Only the committer date changes; the author date stays."))
	}
	request.detail = strings.Join(detail, "\n")

	var warnings []string
	if above := preview.Rewritten - len(preview.Lines); above > 0 {
		warnings = append(warnings, trf("%d commits get new hashes: the %d chosen and the %d above them. Those above keep their author dates and get a committer date of now.",
			preview.Rewritten, len(preview.Lines), above))
	} else {
		warnings = append(warnings, tr("The chosen commits get new hashes."))
	}
	if len(preview.RemoteBranches) > 0 {
		warnings = append(warnings, trf("Already on %s. This branch must be force pushed afterwards, and anyone who has it has to reset.", shownNames(preview.RemoteBranches)))
	}
	if len(preview.OtherBranches) > 0 {
		warnings = append(warnings, trf("Other local branches hold these commits and keep the old history: %s.", shownNames(preview.OtherBranches)))
	}
	if preview.Tags > 0 {
		warnings = append(warnings, trf("%d tags point into this history and stay on the old commits.", preview.Tags))
	}
	if preview.Signed > 0 {
		warnings = append(warnings, trf("%d signed commits lose their signature unless Git is set to sign again.", preview.Signed))
	}
	if preview.SignaturesUnchecked > 0 {
		warnings = append(warnings, trf("%d commits are rewritten; too many to check for signatures.", preview.SignaturesUnchecked))
	}
	if preview.OutOfOrder {
		warnings = append(warnings, tr("A commit would be dated before its parent. Git allows it, but logs and graphs may look out of order."))
	}
	if preview.InFuture {
		warnings = append(warnings, tr("A new date is in the future."))
	}
	if preview.Unchanged > 0 {
		warnings = append(warnings, trf("%d of the chosen commits already have that date.", preview.Unchanged))
	}
	warnings = append(warnings, tr("The old dates are gone from the history afterwards. Undo is in the Safety Journal, if it is set to Full."))
	*found = confirmNotice{title: tr("Before you change them:"), items: warnings, warn: true, rows: len(warnings)}
	request.disabled, request.settled = false, true
}

func (a *app) commitDateModal() {
	shown := func() bool { return a.confirm == nil && a.commitDate.open }
	a.actionDialog(shown, 520, "", a.closeCommitDateForm, func(_, _ ui.Element) {
		state := &a.commitDate
		a.dialogHeader(editIcon, tr("Change Commit Dates"), func() string {
			if len(state.commits) > 1 {
				return trf("%d selected commits", len(state.commits))
			}
			if len(state.commits) == 1 {
				return state.commits[0].ShortHash + " · " + state.commits[0].Subject
			}
			return ""
		}, "Close the form", a.closeCommitDateForm)

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(tr("Change")).Style(s.FontWeight(s.Bold), smallText(1))
			recordedInput(ui.Segmented(bindFunc(func() int { trackUI(); return state.fieldsChoice }, func(i int) {
				if i >= 0 && i < len(commitDateFieldSets) {
					state.fieldsChoice = i
				}
			}), func() []string {
				labels := make([]string, len(commitDateFieldSets))
				for i, f := range commitDateFieldSets {
					labels[i] = tr(f.label)
				}
				return labels
			}()...).Element).Label(tr("Which dates"))
			ui.Text(live(func() string { trackUI(); return tr(commitDateFieldSets[state.fieldsChoice].hint) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(tr("How")).Style(s.FontWeight(s.Bold), smallText(1))
			labels := make([]string, 0, 3)
			for _, m := range a.commitDateModeList() {
				labels = append(labels, tr(m.label))
			}
			recordedInput(ui.Segmented(bindFunc(func() int { trackUI(); return state.modeChoice }, func(i int) {
				if i >= 0 && i < len(a.commitDateModeList()) {
					state.modeChoice = i
				}
			}), labels...).Element).Label(tr("How the dates change"))
			ui.Text(live(func() string {
				trackUI()
				modes := a.commitDateModeList()
				if state.modeChoice < len(modes) {
					return tr(modes[state.modeChoice].hint)
				}
				return ""
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})

		modeIs := func(mode repository.CommitDateMode) func() bool {
			return func() bool {
				trackUI()
				modes := a.commitDateModeList()
				return state.modeChoice < len(modes) && modes[state.modeChoice].mode == mode
			}
		}
		submit := handler(a.reviewCommitDates)
		ui.Show(live(modeIs(repository.DatesShift)), func() {
			field := textInput(bind(&state.shift)).Placeholder(tr("+2h   -1d 3h   90m"))
			field.OnSubmit(submit)
			recordedField(field.Element).Label(tr("Move by")).AutoFocus()
		})
		ui.Show(live(func() bool { return modeIs(repository.DatesSet)() || modeIs(repository.DatesSpread)() }), func() {
			field := textInput(bind(&state.at)).Placeholder(tr("2026-12-16 18:30"))
			field.OnSubmit(submit)
			recordedField(field.Element).Label(tr("Date and time (your time zone)"))
		})
		ui.Show(live(modeIs(repository.DatesSpread)), func() {
			field := textInput(bind(&state.step)).Placeholder(tr("1h"))
			field.OnSubmit(submit)
			recordedField(field.Element).Label(tr("Gap between commits"))
		})
		ui.Show(live(func() bool { _, problem := a.commitDateChange(); return problem != "" }), func() {
			ui.Text(live(func() string { _, problem := a.commitDateChange(); return problem })).Style(s.TextColor(s.Palette.Danger))
		})
		mutedNote(tr("This rewrites history: the chosen commits and every commit above them get new hashes. You will see what it affects before anything changes."))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
				OnClick(handler(a.closeCommitDateForm))
			navPrimaryButton(tr("Review")).Label(tr("Review changes")).Disabled(liveBool(func() bool { return a.actionBusy || !a.commitDateReady() })).
				OnClick(submit)
		})
	})
}
