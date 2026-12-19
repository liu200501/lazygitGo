package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitDescriptionModalHeight is the body's height, whatever it holds: the
// dialog does not jump between a short message, a long one and their raw text.
const commitDescriptionModalHeight = float32(460)

// commitDescriptionModalState is the whole commit message shown over the
// window, for a body too long to read in its pane.
type commitDescriptionModalState struct {
	open        bool
	commit      repository.Commit
	description string
	raw         bool
	markdown    *markdown.Options
}

func (a *app) openCommitDescription(commit repository.Commit, description string, raw bool) {
	a.descriptionModal = commitDescriptionModalState{
		open: true, commit: commit, description: description, raw: raw,
		markdown: &markdown.Options{WrapCode: true},
	}
}

func (a *app) closeCommitDescription() { a.descriptionModal = commitDescriptionModalState{} }

func (a *app) commitDescriptionModal() {
	a.actionDialog(func() bool { return a.confirm == nil && a.descriptionModal.open }, 900, "Commit description", a.closeCommitDescription, func(_, _ ui.Element) {
		shown := &a.descriptionModal
		a.commitDescriptionHeader(shown.commit)
		a.commitDescriptionAuthors(shown.commit)
		ui.Divider()
		// The body's own actions sit in its top right corner, beside it, so
		// they take no row of their own.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8), s.Shrink(1), s.MinHeight(0)).Children(func() {
			ui.ScrollView().Label(tr("Commit description")).Style(s.Grow(1), s.MinWidth(0), s.Height(commitDescriptionModalHeight), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(live(func() bool { return shown.raw }), func(raw bool) {
					if raw {
						ui.Text(shown.description).Selectable().Style(s.Width(s.Fill), s.MinWidth(0))
						return
					}
					markdown.View(shown.description, shown.markdown)
				})
			})
			ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.DynamicOn(live(func() bool { return shown.raw }), func(raw bool) {
					label, icon := "Show raw commit message", fileCodeIcon
					if raw {
						label, icon = "Show rendered commit message", fileDocIcon
					}
					flatIconButton(label, label, icon, 14, 3, nil, func() { shown.raw = !shown.raw })
				})
				flatIconButton("Copy as Markdown", "Copy the commit's details, message and changed files as Markdown", copyIcon, 14, 3, nil, func() {
					a.copyCommitMarkdown(shown.commit)
				})
			})
		})
	})
}

// commitDescriptionHeader names the commit: its subject, and its hash with a
// button that copies it.
func (a *app) commitDescriptionHeader(commit repository.Commit) {
	services := currentServices()
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(fileDocIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(commit.Subject).Tooltip(commit.Subject).Style(s.FontSize(17), s.FontWeight(s.Bold))
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(shortCommitHash(commit.Hash)).Selectable().Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 13, 2, nil, func() {
					a.notifyCopied(services, "commit hash", commit.Hash)
				})
			})
		})
		iconButton("Close description", "Escape", closeIcon, nil, a.closeCommitDescription)
	})
}

// commitDescriptionAuthors says who wrote the commit, and when.
func (a *app) commitDescriptionAuthors(commit repository.Commit) {
	// Each person opens their card, as in the commit's details.
	person := func(avatar repository.Commit, label string, coAuthor bool) {
		a.authorCardTrigger(avatar, coAuthor).Children(func() {
			a.authorAvatar(avatar, 24)
			ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0))
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		who := commit.AuthorName
		switch {
		case who == "":
			who = commit.AuthorEmail
		case commit.AuthorEmail != "":
			who += " <" + commit.AuthorEmail + ">"
		}
		if who != "" {
			person(commit, who, false)
		}
		for _, other := range commitCoAuthors(a.descriptionModal.description) {
			person(repository.Commit{Hash: commit.Hash, AuthorName: other.Name, AuthorEmail: other.Email}, other.label(), true)
		}
		if at := relTime(commit.UnixTimestamp); at != "" {
			ui.Text(at).Style(s.TextColor(s.Palette.TextMuted))
		}
	})
}
