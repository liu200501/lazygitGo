package app

import (
	"context"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Changes that comments propose: drawn as the lines before and after, committed
// with one press, and written from the lines a comment is about.

// commentParts draws a comment, each change it proposes as one.
func (a *app) commentParts(thread, d forge.Discussion) {
	if len(d.Suggestions) == 0 {
		a.requestCommentMarkdown(d, d.Body, 0)
		return
	}
	before := 0
	for _, part := range forge.CommentParts(d.Body) {
		at := slices.IndexFunc(d.Suggestions, func(change forge.Suggestion) bool { return part.Suggestion >= 0 && change.Index == part.Suggestion })
		if at < 0 {
			a.requestCommentMarkdown(d, part.Text, before)
			before += len(writtenTasks(part.Text))
			continue
		}
		a.suggestionCard(thread, d.CommentID, d.Suggestions[at])
	}
}

// suggestedOver are the lines a proposed change would replace, as far as the
// request's own diff has them.
func suggestedOver(detail *forge.Detail, change forge.Suggestion) []reviewPatchLine {
	if detail == nil || change.Applied || !change.Open {
		return nil
	}
	at := slices.IndexFunc(detail.Files, func(f forge.ChangedFile) bool { return f.Path == change.Path })
	if at < 0 {
		return nil
	}
	var lines []reviewPatchLine
	for _, line := range parseReviewPatch(detail.Files[at].Patch) {
		if line.newLine >= change.First && line.newLine <= change.Last {
			lines = append(lines, line)
		}
	}
	return lines
}

// suggestionCard is a change a comment proposes: the lines as they are and as
// they would be, and the way to commit it.
func (a *app) suggestionCard(thread forge.Discussion, commentID string, change forge.Suggestion) {
	muted := s.TextColor(s.Palette.TextMuted)
	was := suggestedOver(a.changeRequests.detail, change)
	code := restyled(func(*ui.Theme) s.Attr {
		return s.Of(s.Font(a.settings.DiffFont), s.FontSize(float32(a.settings.DiffFontSize)), s.FontWeight(s.Weight(a.settings.DiffFontWeight)))
	})
	row := func(mark, text string, color s.Color) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(1, 10), s.Background(color.Alpha(0.12))).Children(func() {
			ui.Text(mark).Style(s.Width(10), s.NoShrink(true), s.TextColor(color), code)
			ui.Text(text).Selectable().Style(s.Grow(1), s.MinWidth(0), code)
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), hostingRadius()).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Wrap(true), s.Padding(5, 8, 5, 12), s.MinHeight(34), s.Background(s.Palette.Surface)).Children(func() {
			ui.Icon(draftBlockIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Suggested change")).Style(s.FontWeight(s.Bold), smallText(1), s.SingleLine(true), s.NoShrink(true))
			label := "Line %s"
			if change.Last > change.First {
				label = "Lines %s"
			}
			ui.Text(trf(label, spanText(change.First, change.Last))).Style(muted, smallText(1), s.SingleLine(true), s.MinWidth(0))
			ui.Spacer()
			switch {
			case change.Applied:
				pill(tr("Applied"), s.Palette.Success, nil)
			case !change.Open:
				ui.Row().Style(s.NoShrink(true)).Tooltip(tr("The lines it is about have changed since")).Children(func() {
					pill(tr("Out of date"), s.Palette.TextMuted, nil)
				})
			default:
				a.applySuggestionButton(thread, commentID, change)
			}
		})
		for _, line := range was {
			row("−", strings.TrimSuffix(line.text[1:], "\r"), s.Palette.Danger)
		}
		for _, line := range change.Lines {
			row("+", line, s.Palette.Success)
		}
		if len(change.Lines) == 0 {
			ui.Text(tr("It deletes these lines.")).Style(muted, smallText(1), s.Padding(4, 12))
		}
	})
}

func (a *app) applySuggestionButton(thread forge.Discussion, commentID string, change forge.Suggestion) {
	type face struct {
		offered bool
		blocked string
	}
	cr := &a.changeRequests
	ui.DynamicOn(live(func() face {
		offer, ok := a.requestOffer(forge.ActionSuggestion)
		return face{ok, offer.Blocked}
	}), func(now face) {
		if !now.offered {
			return
		}
		tooltip := now.blocked
		if tooltip == "" {
			tooltip = "Commit this change to the request's branch"
		}
		navButton(tr("Apply suggestion")).Tooltip(tr(tooltip)).Style(s.Height(iconButtonHeight), s.Padding(0, 10), smallText(1), s.NoShrink(true)).
			Disabled(liveBool(func() bool { return cr.mutationBusy || now.blocked != "" })).
			OnClick(handler(func() { a.confirmApplySuggestion(thread, commentID, change) }))
	})
}

// confirmApplySuggestion asks for a commit message, then has the change
// committed to the request's branch.
func (a *app) confirmApplySuggestion(thread forge.Discussion, commentID string, change forge.Suggestion) {
	item, ok := a.selectedChangeRequest()
	head := a.requestHead()
	if !ok || head == "" {
		return
	}
	message := ""
	request := confirmRequest{
		title:        "Apply suggestion",
		message:      change.Path + ":" + spanText(change.First, change.Last),
		detail:       "The server commits the change to the request's branch. Your own files stay as they are.",
		confirmLabel: "Apply",
		icon:         commitIcon,
		run: func() {
			choice := forge.SuggestionChoice{Suggestion: change, Discussion: thread, CommentID: commentID, Message: message, HeadSHA: head}
			a.beginRequestWrite(item, requestWrite{
				kind: forge.ActionSuggestion, done: "Applied the suggestion", failed: "The suggestion was not applied", moved: true,
				run: func(ctx context.Context, client forge.Client) error { return client.ApplySuggestion(ctx, item, choice) },
			})
		},
	}
	if item.Provider == forge.Gerrit {
		request.detail = "It becomes a new patch set of the change. Your own files stay as they are."
	} else {
		request.fields = func() {
			field := textInput(bind(&message)).Placeholder(tr("Commit message (optional)"))
			recordedField(field.Element).Label(tr("Commit message (optional)")).Style(s.Width(s.Fill))
		}
	}
	a.askConfirm(request)
}

// suggestableLines are the lines being commented on, where others can be
// suggested in their place: those of the new version.
func (a *app) suggestableLines() []string {
	cr := &a.changeRequests
	if cr.lineTarget == nil {
		return nil
	}
	lines, ok := cr.diffLines.textOf(*cr.lineTarget, editor.DiffNew)
	if !ok {
		return nil
	}
	return lines
}

// insertSuggestion adds the commented lines to the comment as a suggestion, for
// the reader to write what should stand there.
func (a *app) insertSuggestion() {
	cr := &a.changeRequests
	item, ok := a.selectedChangeRequest()
	lines := a.suggestableLines()
	if !ok || lines == nil {
		return
	}
	block := forge.SuggestionBlock(item.Provider, lines, len(lines))
	if said := strings.TrimSpace(cr.lineDraft); said != "" {
		block = said + "\n\n" + block
	}
	cr.lineDraft = block
}
