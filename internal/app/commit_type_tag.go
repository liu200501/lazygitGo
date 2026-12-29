package app

import (
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitTypeTag is how a commit list shows one Conventional Commits type: the
// word its author wrote, never translated, or that of the user's rule, in the
// type's own color for dark and for light themes.
type commitTypeTag struct {
	word        string
	dark, light s.Color
	// verbatim keeps the case of a word the user chose for the tag.
	verbatim bool
}

// color is the tag's color in the theme.
func (tag commitTypeTag) color(t *ui.Theme) s.Color {
	if t.Dark {
		return tag.dark
	}
	return tag.light
}

// commitTypeTags has every type the commit form offers, and merges.
var commitTypeTags = map[string]commitTypeTag{
	"feat":     {dark: s.Hex("#8fe3dc"), light: s.Hex("#0f766e")},
	"fix":      {dark: s.Hex("#f0959c"), light: s.Hex("#b42332")},
	"refactor": {dark: s.Hex("#8ab8ff"), light: s.Hex("#1f5fbf")},
	"perf":     {dark: s.Hex("#c4b5fd"), light: s.Hex("#6d3fc4")},
	"style":    {dark: s.Hex("#f5a3d0"), light: s.Hex("#ad2f78")},
	"test":     {dark: s.Hex("#f5c518"), light: s.Hex("#8a6100")},
	"build":    {dark: s.Hex("#f7a96b"), light: s.Hex("#a34e0b")},
	"ci":       {dark: s.Hex("#9fb4d8"), light: s.Hex("#47608c")},
	"docs":     {dark: s.Hex("#9fdb8b"), light: s.Hex("#3f7a1f")},
	"chore":    {dark: s.Hex("#aeb6c2"), light: s.Hex("#5b6470")},
	"revert":   {dark: s.Hex("#e0a08a"), light: s.Hex("#8f4226")},
	"merge":    {dark: s.Hex("#e87bff"), light: s.Hex("#b012d0")},
}

// commitRowsFace is what the rows of a commit list are made for; the list is
// made again when it changes, since each row is made once.
type commitRowsFace struct {
	compact  bool
	subjects commitSubjectsFace
}

// commitSubjectsFace is what a drawn subject depends on besides its words.
type commitSubjectsFace struct {
	plain bool
	rules *commitTagMatcher
}

func (a *app) commitSubjectsFace() commitSubjectsFace {
	return commitSubjectsFace{a.settings.HideCommitTypeTags, a.commitTagMatcher()}
}

func (a *app) graphRowsFace() commitRowsFace {
	return commitRowsFace{a.settings.GraphRowsCompact, a.commitSubjectsFace()}
}

func (a *app) historyRowsFace() commitRowsFace {
	return commitRowsFace{a.settings.HistoryRowsCompact, a.commitSubjectsFace()}
}

// commitSubjectText is a listed commit's subject, tagged.
func (a *app) commitSubjectText(commit repository.Commit, row ui.ListRow, style ...s.Attr) {
	a.taggedSubject(commitSubject(commit), row.Selected, smallText(2), nil).Style(style...)
}

// taggedSubject draws a commit's subject, its type as a tag of tagSize unless
// Settings leaves subjects as written. selected is nil off a list; text styles
// the words.
func (a *app) taggedSubject(subject string, selected func() bool, tagSize s.Attr, text []s.Attr) ui.Element {
	var tag commitTypeTag
	var breaking, ok bool
	var rest string
	if !a.settings.HideCommitTypeTags {
		tag, breaking, rest, ok = a.commitTagMatcher().split(subject)
	}
	if !ok {
		return ui.Text(subject).Style(s.SingleLine(true), s.MinWidth(0)).Style(text...).Tooltip(subject)
	}
	// The tag's word is smaller than the subject, so centering would lift it off
	// the line the subject stands on.
	return ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.MinWidth(0)).Children(func() {
		commitTypePill(tag, breaking, selected, tagSize)
		ui.Text(rest).Style(s.SingleLine(true), s.MinWidth(0)).Style(text...).Tooltip(subject)
	})
}

// face is the tag's fill and outline. On the chosen row's accent fill they
// cover it, so that the tag looks as it does on any other row.
func (tag commitTypeTag) face(t *ui.Theme, chosen bool) (fill, border s.Color) {
	c := tag.color(t)
	return tintOnRow(t, c, 0.18, chosen), tintOnRow(t, c, 0.45, chosen)
}

// commitTypePill draws the tag; a breaking change ends in "!". The word is in
// lower case, as the convention has it, so that Git's own "Merge" lines up
// with the others.
func commitTypePill(tag commitTypeTag, breaking bool, selected func() bool, size s.Attr) {
	text := tag.word
	if !tag.verbatim {
		text = strings.ToLower(text)
	}
	if breaking {
		text += "!"
	}
	pill := ui.Row().Style(s.Align(s.Center), s.Padding(0, 7), s.NoShrink(true), cornerRadius(9), restyled(func(t *ui.Theme) s.Attr {
		fill, border := tag.face(t, selected != nil && selected())
		return s.Of(s.Background(fill), s.BorderWidth(1), s.BorderColor(border))
	}))
	if breaking {
		pill.Tooltip(tr("Breaking change"))
	}
	pill.Children(func() {
		ui.Text(text).Style(s.FontWeight(s.Bold), s.SingleLine(true), size,
			restyled(func(t *ui.Theme) s.Attr { return s.TextColor(tag.color(t)) }))
	})
}
