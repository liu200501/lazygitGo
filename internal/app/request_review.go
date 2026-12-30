package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A review being written: comments on lines of the diff that wait here until
// they are sent together, with what the review says as a whole and its verdict.

// requestReview is what is written of the review of one request.
type requestReview struct {
	notes   []reviewNote
	body    string
	verdict forge.Verdict
	// editing is the note whose text is in the comment box, or 0.
	editing int
}

// reviewNote is a comment that waits. text is the line it is about, to find it
// again once the branch has moved; lost says that did not work out.
type reviewNote struct {
	id   int
	line forge.LineTarget
	side editor.DiffSide
	text string
	body string
	lost bool
}

// requestReviewNote is the key of a waiting comment among the annotations.
type requestReviewNote struct{ id int }

func (r *requestReview) note(id int) (reviewNote, bool) {
	at := slices.IndexFunc(r.notes, func(n reviewNote) bool { return n.id == id })
	if at < 0 {
		return reviewNote{}, false
	}
	return r.notes[at], true
}

func (r *requestReview) drop(ids ...int) {
	r.notes = slices.DeleteFunc(slices.Clone(r.notes), func(n reviewNote) bool { return slices.Contains(ids, n.id) })
	if slices.Contains(ids, r.editing) {
		r.editing = 0
	}
}

func (r *requestReview) empty() bool { return len(r.notes) == 0 && strings.TrimSpace(r.body) == "" }

// place is where a note is, as path and lines.
func (n reviewNote) place() string {
	return n.line.Path + ":" + lineSpan(n.line)
}

// lineSpan writes the lines of a comment as "12" or "10–12".
func lineSpan(line forge.LineTarget) string {
	first, last := line.StartNewLine, line.NewLine
	if last == 0 || first == 0 && line.StartOldLine > 0 {
		first, last = line.StartOldLine, line.OldLine
	}
	return spanText(first, last)
}

func spanText(first, last int) string {
	if first > 0 && first != last {
		return fmt.Sprintf("%d–%d", first, last)
	}
	return strconv.Itoa(last)
}

// follow finds the note's lines in a request that was read anew, by what the
// last of them says; the nearest one wins.
func (n *reviewNote) follow(detail forge.Detail) bool {
	at := slices.IndexFunc(detail.Files, func(f forge.ChangedFile) bool { return f.Path == n.line.Path })
	if at < 0 {
		return false
	}
	file := detail.Files[at]
	sides, texts := patchLineMap(file)
	lines := sides[n.side]
	number := func(l diffLineNumbers) int {
		if n.side == editor.DiffOld {
			return l.old
		}
		return l.new
	}
	was := number(diffLineNumbers{n.line.OldLine, n.line.NewLine})
	far := func(i int) int { return max(number(lines[i])-was, was-number(lines[i])) }
	last := -1
	for i := range lines {
		if texts[n.side][i] == n.text && (last < 0 || far(i) < far(last)) {
			last = i
		}
	}
	if last < 0 {
		return false
	}
	target := forge.LineTarget{Path: file.Path, PreviousPath: file.PreviousPath, OldLine: lines[last].old, NewLine: lines[last].new,
		Patch: file.Patch, BaseSHA: detail.BaseSHA, StartSHA: detail.StartSHA, HeadSHA: detail.HeadSHA}
	if above := number(diffLineNumbers{n.line.StartOldLine, n.line.StartNewLine}); above > 0 {
		first := last - (was - above)
		if first < 0 || number(lines[last])-number(lines[first]) != was-above {
			return false
		}
		target.StartOldLine, target.StartNewLine = lines[first].old, lines[first].new
	}
	n.line = target
	return true
}

// followLines looks for the lines of all waiting comments in what was just read
// of their request.
func (r *requestReview) followLines(detail forge.Detail) {
	if detail.HeadSHA == "" || !slices.ContainsFunc(r.notes, func(n reviewNote) bool { return n.lost || n.line.HeadSHA != detail.HeadSHA }) {
		return
	}
	r.notes = slices.Clone(r.notes)
	for i := range r.notes {
		if note := &r.notes[i]; note.lost || note.line.HeadSHA != detail.HeadSHA {
			note.lost = !note.follow(detail)
		}
	}
}

// reviewVerdicts are the verdicts the account can give the chosen request now.
func (a *app) reviewVerdicts() []forge.Verdict {
	var verdicts []forge.Verdict
	for _, one := range []struct {
		kind    forge.ActionKind
		verdict forge.Verdict
	}{
		{forge.ActionComment, forge.VerdictComment}, {forge.ActionApprove, forge.VerdictApprove},
		{forge.ActionRequestChanges, forge.VerdictChanges},
	} {
		if offer, ok := a.requestOffer(one.kind); ok && offer.Blocked == "" {
			verdicts = append(verdicts, one.verdict)
		}
	}
	return verdicts
}

// reviewBlocked is why a verdict that is offered cannot be given now: the
// author's own request, for one.
func (a *app) reviewBlocked() string {
	for _, kind := range []forge.ActionKind{forge.ActionRequestChanges, forge.ActionApprove} {
		if offer, ok := a.requestOffer(kind); ok && offer.Blocked != "" {
			return offer.Blocked
		}
	}
	return ""
}

// openReview shows the review's dialog, with a verdict to begin with where one
// is given.
func (a *app) openReview(verdict forge.Verdict) {
	cr := &a.changeRequests
	if a.confirm != nil || cr.mutationBusy || len(a.reviewVerdicts()) == 0 {
		return
	}
	if verdict != "" {
		cr.review.verdict = verdict
	}
	cr.reviewing = true
}

// addToReview puts what is in the line comment's box among the comments that
// wait.
func (a *app) addToReview() {
	cr := &a.changeRequests
	body := strings.TrimSpace(cr.lineDraft)
	if cr.lineTarget == nil || body == "" {
		return
	}
	note := reviewNote{id: cr.review.editing, line: *cr.lineTarget, side: cr.lineSide, body: body}
	if texts, ok := cr.diffLines.textOf(note.line, note.side); ok {
		note.text = texts[len(texts)-1]
	}
	cr.review.notes = slices.Clone(cr.review.notes)
	if at := slices.IndexFunc(cr.review.notes, func(n reviewNote) bool { return n.id == note.id }); at >= 0 {
		cr.review.notes[at] = note
	} else {
		cr.noteSerial++
		note.id = cr.noteSerial
		cr.review.notes = append(cr.review.notes, note)
	}
	a.closeLineComment()
}

// closeLineComment closes the comment box of a line without posting.
func (a *app) closeLineComment() {
	cr := &a.changeRequests
	cr.lineTarget, cr.lineDraft, cr.review.editing = nil, "", 0
	if state := cr.diffLines.state; state != nil {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
	}
	a.placeLineCommentBox()
}

// editReviewNote takes a waiting comment back into the box at its line.
func (a *app) editReviewNote(id int) {
	cr := &a.changeRequests
	note, ok := cr.review.note(id)
	if !ok || cr.mutationBusy {
		return
	}
	cr.reviewing = false
	a.showRequestChanges(note.line.Path)
	cr.lineReveal = &requestPlace{side: note.side, at: diffLineNumbers{note.line.OldLine, note.line.NewLine}}
	line := note.line
	cr.openLine(&line, note.side)
	if strings.TrimSpace(cr.lineDraft) == "" {
		cr.lineDraft = note.body
	}
	cr.review.editing = id
	a.placeLineCommentBox()
}

func (a *app) removeReviewNote(id int) {
	cr := &a.changeRequests
	if cr.review.editing == id {
		cr.lineTarget, cr.lineDraft = nil, ""
	}
	cr.review.drop(id)
	a.placeLineCommentBox()
}

func (a *app) confirmDiscardReview() {
	a.askConfirm(confirmRequest{
		title:        "Discard review",
		message:      "Discard the waiting comments and the text of this review?",
		detail:       "Nothing of it was sent. This cannot be undone.",
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			cr := &a.changeRequests
			cr.review, cr.reviewing = requestReview{}, false
			a.placeLineCommentBox()
		},
	})
}

// reviewProblem is what the review still lacks to be sent, or "".
func (a *app) reviewProblem(verdict forge.Verdict) string {
	review := &a.changeRequests.review
	said := strings.TrimSpace(review.body) != ""
	switch {
	case verdict == forge.VerdictChanges && !said:
		return "Say what has to change"
	case verdict == forge.VerdictComment && review.empty():
		return "Write a comment, or add some to lines of the diff"
	}
	return ""
}

// sendReview sends the waiting comments, the text and the verdict together.
// What the server did not take stays.
func (a *app) sendReview(verdict forge.Verdict) {
	cr := &a.changeRequests
	item, ok := a.selectedChangeRequest()
	runner, able := a.session.(forgeCommandSession)
	if !ok || !able || a.requestReadOnly() || cr.mutationBusy || a.reviewProblem(verdict) != "" {
		return
	}
	// A comment being written on a line belongs to the review as well.
	if cr.lineTarget != nil && strings.TrimSpace(cr.lineDraft) != "" && cr.review.editing != 0 {
		a.addToReview()
	}
	review := forge.Review{Verdict: verdict, Body: cr.review.body, HeadSHA: a.requestHead()}
	var ids, lost []int
	texts := []*string{&review.Body}
	for _, note := range cr.review.notes {
		if note.lost {
			// Its line has gone, but what it says has not.
			review.Body = strings.TrimSpace(review.Body + "\n\n`" + note.place() + "`\n\n" + note.body)
			lost = append(lost, note.id)
			continue
		}
		ids = append(ids, note.id)
		review.Comments = append(review.Comments, forge.LineComment{Line: note.line, Body: note.body})
	}
	for i := range review.Comments {
		texts = append(texts, &review.Comments[i].Body)
	}
	cr.mutationToken++
	token, generation, key := cr.mutationToken, a.generation, changeRequestKey(item)
	cacheKey := a.changeRequestCacheScope() + key
	cr.mutationBusy, cr.mutationErr, cr.quiet = true, "", false
	client := forge.NewCLIClient(runner)
	writing, uploader := a.changeRequestWorkContext(), a.uploader()
	a.placeLineCommentBox()
	go func() {
		defer a.recoverBackground()
		err := a.draftFiles.post(writing, uploader, func(ctx context.Context) error { return client.Review(ctx, item, review) }, texts...)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return a.notifyLeftWrite("The review was not sent", requestNumberText(item)+" "+item.Title, err)
			}
			cr := &a.changeRequests
			cr.mutationBusy = false
			selected, selectedOK := a.selectedChangeRequest()
			shown := selectedOK && changeRequestKey(selected) == key
			lostFiles := forge.PostedWithoutFiles(err)
			sent, said := len(ids), true
			var partly *forge.PartlySentError
			if errors.As(err, &partly) {
				sent, said = min(partly.Sent, len(ids)), partly.Text
			} else if err != nil && !lostFiles {
				sent, said = 0, false
			}
			drafts := cr.draftsOf(key)
			drafts.review.drop(ids[:sent]...)
			if said {
				drafts.review.drop(lost...)
				drafts.review.body = ""
			}
			if err == nil {
				drafts.review.verdict = ""
			} else if !lostFiles {
				drafts.err = safeError(err)
			}
			cr.setDraftsOf(key, drafts)
			subject := requestNumberText(item) + " " + item.Title
			// Its dialog says what went wrong, where it is still open.
			reading := cr.reviewing && shown
			switch {
			case err == nil:
				a.notify("success", reviewSent(verdict), changeRequestKind(item.Provider)+" "+requestNumberText(item))
			case lostFiles:
				a.notify("error", "Posted, but its files were not added", safeError(err))
			case sent > 0 || said:
				a.notify("error", "Only a part of the review was sent", subject+": "+drafts.err)
			case !reading:
				a.notify("error", "The review was not sent", subject+": "+drafts.err)
			}
			cr.reviewing = reading && err != nil && !lostFiles
			if !shown {
				delete(cr.cache.details, cacheKey)
				return true
			}
			if sent > 0 || said {
				a.loadChangeRequestDetail(item, true)
			} else {
				a.placeLineCommentBox()
			}
			return true
		})
	}()
}

func reviewSent(verdict forge.Verdict) string {
	switch verdict {
	case forge.VerdictApprove:
		return "Request approved"
	case forge.VerdictChanges:
		return "Requested changes"
	}
	return "Review sent"
}

// confirmWithdrawVerdict takes back the account's own approval or request for
// changes, after a question.
func (a *app) confirmWithdrawVerdict(item forge.ChangeRequest) {
	standing := a.changeRequests.standing
	if standing == nil || standing.Verdict == "" {
		return
	}
	verdict := standing.Verdict
	title, detail := "Take back approval", "Your approval no longer counts. You can approve again later."
	if verdict == forge.VerdictChanges {
		title, detail = "Take back request for changes", "Your request for changes no longer keeps this from being merged. What you wrote stays."
	}
	a.askConfirm(confirmRequest{
		title: title, message: requestNumberText(item) + " " + item.Title, detail: detail, confirmLabel: "Take back",
		run: func() {
			a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationWithdraw, Verdict: verdict, HeadSHA: a.requestHead()})
		},
	})
}

// reviewButton opens the review from over the diff, and counts what waits.
func (a *app) reviewButton() {
	type face struct {
		waiting int
		can     bool
	}
	cr := &a.changeRequests
	ui.DynamicOn(live(func() face { return face{len(cr.review.notes), len(a.reviewVerdicts()) > 0} }), func(now face) {
		if !now.can && now.waiting == 0 {
			return
		}
		label, button := tr("Review…"), navButton
		if now.waiting > 0 {
			label, button = trf("Finish review (%d)", now.waiting), navPrimaryButton
		}
		button(label).Tooltip(tr("Comment, approve or ask for changes, and send the comments that wait")).
			Style(s.Height(iconButtonHeight), s.Padding(0, 10), smallText(1), s.NoShrink(true)).
			Disabled(liveBool(func() bool { return cr.mutationBusy || len(a.reviewVerdicts()) == 0 })).
			OnClick(handler(func() { a.openReview("") }))
	})
}

// requestReviewModal is the dialog that ends a review: the verdict, what it
// says as a whole and the comments that wait.
func (a *app) requestReviewModal() {
	cr := &a.changeRequests
	closeModal := func() { cr.reviewing = false }
	shown := func() bool {
		_, ok := a.selectedChangeRequest()
		return cr.reviewing && ok
	}
	a.hostingDialog(shown, 640, func() string { return "Review" }, closeModal, func() {
		item, _ := a.selectedChangeRequest()
		dialogHeader(pullRequestIcon, trf("Review %s", changeRequestKind(item.Provider)+" "+requestNumberText(item)), item.Title, closeModal)
		// The dialog can open before the server has said what is allowed.
		ui.DynamicOn(live(func() string {
			var key strings.Builder
			for _, verdict := range a.reviewVerdicts() {
				key.WriteString(string(verdict) + " ")
			}
			return key.String() + a.reviewBlocked()
		}), func(string) { a.reviewForm() })
	})
}

func (a *app) reviewForm() {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	verdicts := a.reviewVerdicts()
	if len(verdicts) == 0 {
		ui.Text(tr("You cannot review this request now.")).Style(muted)
		return
	}
	names := map[forge.Verdict]confirmChoice{
		forge.VerdictComment: {tr("Only comment"), tr("Say something without judging the request as a whole")},
		forge.VerdictApprove: {tr("Approve"), tr("Say that it can be merged")},
		forge.VerdictChanges: {tr("Request changes"), tr("Ask the author to change something before it is merged")},
	}
	choices := make([]confirmChoice, len(verdicts))
	for i, verdict := range verdicts {
		choices[i] = names[verdict]
	}
	chosen := max(slices.Index(verdicts, cr.review.verdict), 0)
	verdict := func() forge.Verdict { return verdicts[min(chosen, len(verdicts)-1)] }
	ui.Watch(live(verdict), func(now, _ forge.Verdict) { cr.review.verdict = now })
	form := ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.MinHeight(0))
	send := func() { a.sendReview(verdict()) }
	a.onElementShortcut(form, ui.Cmd, ui.KeyEnter, shortcut("review/send", cmdShortcutChord()+"+Enter", tr("Send review")), send)
	form.Children(func() {
		dialogProblem(func() string { return cr.mutationErr })
		choiceChips("Verdict", choices, nil, &chosen)
		if blocked := a.reviewBlocked(); blocked != "" {
			ui.Text(tr(blocked)).Style(muted, smallText(1))
		}
		a.writingBox("review", &cr.review.body, a.chosenRequestURL, 150, tr("What do you think of it as a whole?"), tr("Review text"), true, func() *ui.TextAreaElement {
			field := textArea(bind(&cr.review.body)).Placeholder(tr("What do you think of it as a whole?"))
			field.Label(tr("Review text")).Style(s.Width(s.Fill), s.Height(186)).AutoFocus()
			return field
		})
		a.reviewNoteList()
		dialogFooter(func() bool { return cr.mutationBusy }, func() string { return "Sending…" }, func() {
			ui.Show(liveBool(func() bool { return !cr.review.empty() && !cr.mutationBusy }), func() {
				dialogSecondaryButton(tr("Discard review")).OnClick(handler(a.confirmDiscardReview))
			})
		}, func() {
			ui.Text(live(func() string { return tr(a.reviewProblem(verdict())) })).Style(muted, smallText(1), s.MinWidth(0))
			dialogSecondaryButton(tr("Close")).OnClick(handler(func() { cr.reviewing = false }))
			navPrimaryButton(tr("Send review")).
				Disabled(liveBool(func() bool { return cr.mutationBusy || a.reviewProblem(verdict()) != "" })).
				OnClick(handler(send))
		})
	})
}

// reviewNoteList is the comments that go with the review.
func (a *app) reviewNoteList() {
	cr := &a.changeRequests
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() string {
		key := ""
		for _, note := range cr.review.notes {
			key += fmt.Sprintf("%d\x00%s\x00%s\x00%t\x00", note.id, note.place(), note.body, note.lost)
		}
		return key
	}), func(string) {
		if len(cr.review.notes) == 0 {
			ui.Text(tr("Comments you add to lines of the diff are sent with it.")).Style(muted, smallText(1))
			return
		}
		confirmSectionLabel(trf("%d comments on the diff", len(cr.review.notes)))
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(190), s.Shrink(1), s.MinHeight(40), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), hostingRadius()).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for i, note := range cr.review.notes {
					if i > 0 {
						ui.Divider()
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(6, 6, 6, 12)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
								ui.Text(note.place()).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(note.place())
								if note.lost {
									ui.Row().Tooltip(tr("This line is not in the diff any more. The comment goes into the text of the review.")).Children(func() {
										pill(tr("Line is gone"), s.Palette.Warning, nil)
									})
								}
							})
							ui.Text(textExcerpt(note.body)).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						})
						if !note.lost {
							iconButton("Edit comment", "Edit comment", editIcon, nil, func() { a.editReviewNote(note.id) })
						}
						iconButton("Remove from the review", "Remove from the review", trashIcon, nil, func() { a.removeReviewNote(note.id) })
					})
				}
			})
		})
	})
}

// dialogHeader is the head of a hosting dialog: what it does, to what, and the
// way out.
func dialogHeader(icon *ui.SVG, title, subject string, closeModal func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(18), s.NoShrink(true), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
			if subject != "" {
				ui.Text(subject).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(subject)
			}
		})
		iconButton("Close", "Escape", closeIcon, nil, closeModal)
	})
}

// reviewNotes are the waiting comments on file as annotations of its viewer.
func (a *app) reviewNotes(lines *requestDiffLines, file forge.ChangedFile) []editor.DiffAnnotation {
	var notes []editor.DiffAnnotation
	review := &a.changeRequests.review
	for _, note := range review.notes {
		if note.lost || note.line.Path != file.Path || note.id == review.editing {
			continue
		}
		at := slices.Index(lines.sides[note.side], diffLineNumbers{note.line.OldLine, note.line.NewLine})
		if at < 0 {
			continue
		}
		height := a.changeRequests.threadHeights[reviewNoteKey(note.id)]
		if height <= 0 {
			height = 90 + float32(24*strings.Count(note.body, "\n"))
		}
		notes = append(notes, editor.DiffAnnotation{Side: note.side, Line: at, Height: height, Key: requestReviewNote{note.id}})
	}
	return notes
}

func reviewNoteKey(id int) string { return "note\x00" + strconv.Itoa(id) }

// lineReviewNote draws a waiting comment under its line.
func (a *app) lineReviewNote(id int) {
	cr := &a.changeRequests
	a.diffNote(reviewNoteKey(id), func() {
		ui.DynamicOn(live(func() reviewNote { note, _ := cr.review.note(id); return note }), func(note reviewNote) {
			if note.id == 0 {
				return
			}
			diffNoteCard(s.Palette.Warning, func() {
				name, avatar := "", ""
				if cr.detail != nil {
					name, avatar = a.requestViewer(*cr.detail)
				}
				if name != "" {
					a.personAvatar(name, avatar)
					ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
				}
				ui.Row().Style(s.NoShrink(true)).Tooltip(tr("Sent when you finish the review")).Children(func() {
					pill(tr("Waiting"), s.Palette.Warning, nil)
				})
				linesLabel(lineSpan(note.line))
				ui.Spacer()
				ui.DynamicOn(live(func() bool { return cr.mutationBusy }), func(busy bool) {
					if busy {
						return
					}
					iconButton("Edit comment", "Edit comment", editIcon, nil, func() { a.editReviewNote(id) })
					iconButton("Remove from the review", "Remove from the review", trashIcon, nil, func() { a.removeReviewNote(id) })
				})
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12)).Children(func() { a.requestMarkdown(note.body) })
			})
		})
	})
}

// linesLabel says which lines a comment on several is about.
func linesLabel(span string) {
	if strings.Contains(span, "–") {
		ui.Text(trf("Lines %s", span)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
	}
}
