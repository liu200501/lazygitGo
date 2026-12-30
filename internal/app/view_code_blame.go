package app

import (
	"fmt"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// codeBlameCardRoom is how tall the card of a usual commit gets, with its
// description and the change to the line.
const codeBlameCardRoom = float32(460)

func codeBlameCardWidth() float32 {
	width := ui.Untrack(ui.Current().Size().Get).Width
	return min(float32(540), max(float32(180), width-48))
}

// A blame card must not inherit the language server's smaller scrolling
// container. The editor still owns anchoring, pointer capture and Escape.
func (a *app) renderCodeBlameHover(panel ui.Element, hover *editor.HoverCard) {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	state := &a.codeBlameHover
	height := ui.Untrack(ui.Current().Size().Get).Height
	// A card that changes height moves, because the editor keeps it inside the
	// window: so it never gets shorter than it has been.
	panel.Style(s.Padding(12), s.Width(codeBlameCardWidth()+26),
		s.MinHeight(min(state.minHeight, max(float32(100), height-64)))).Selectable()
	size := panel.Size()
	ui.Watch(func() float32 { return size.Get().Height }, func(h, _ float32) {
		if h > state.minHeight {
			state.minHeight = h
		}
	})
	// It opens with little to show and grows as the commit is read: it asks for
	// the room it will take, to open on the side of the line it stays on.
	panel.SetAttachedPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 2, Room: codeBlameCardRoom})
	panel.Children(hover.Content)
	// The editor drops its hover once the pointer has left it, and tells
	// nobody: the card going is how it is known, and what it was still reading
	// stops with it.
	token, services := state.token, currentServices()
	ui.OnCleanup(safeEvent0(func() {
		services.Post(func() {
			if state.open && state.token == token {
				a.closeCodeBlameDetails()
				redraw()
			}
		})
	}))
}

// codeBlameDetailsCard stays inside the editor-owned interactive hover, so
// moving into the card keeps it open and Escape returns to the editor.
func (a *app) codeBlameDetailsCard() {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	hover := &a.codeBlameHover
	cardWidth := codeBlameCardWidth()
	window := ui.Untrack(ui.Current().Size().Get)
	// What the card shows arrives a piece at a time; it is made again as each
	// does, inside the scroll view so the reader keeps their place.
	type shown struct {
		open, loading, statsLoading, diffLoading, totals, counting, countUnknown, raw, history bool
		token                                                                                  uint64
		diff, tags, parents, count, added, deleted                                             int
		subject, description, failed, head                                                     string
	}
	content := func() {
		ui.DynamicOn(live(func() shown {
			return shown{
				open: hover.open, loading: hover.loading, statsLoading: hover.statsLoading, diffLoading: hover.lineDiffLoading,
				totals: hover.totalsLoaded, counting: hover.filesCounting, countUnknown: hover.fileCountUnknown,
				raw: hover.descriptionRaw, history: a.sectionVisible(sectionHistory), token: hover.token,
				diff: len(hover.lineDiff), tags: len(hover.commit.Tags()), parents: len(hover.commit.Parents),
				count: hover.fileCount, added: hover.linesAdded, deleted: hover.linesDel,
				subject: hover.commit.Subject, description: hover.description,
				failed: hover.loadError, head: a.snapshot.HeadHash + a.snapshot.Branch,
			}
		}), func(state shown) {
			if !state.open {
				return
			}
			ui.Column().Style(s.Width(cardWidth), s.MinWidth(0), s.Gap(9), s.Padding(4)).Children(func() {
				a.codeBlameCardBody(cardWidth, window)
			})
		})
	}
	// Another line's card starts at its top.
	ui.DynamicOn(live(func() uint64 { return hover.token }), func(uint64) {
		// Where the line has less room than that, it scrolls inside the card.
		ui.ScrollView().Label(tr("Commit details")).Style(s.Width(cardWidth),
			s.MaxHeight(max(float32(100), window.Height-64)), s.Shrink(1), s.MinHeight(0)).Children(content)
	})
}

// codeBlameCloseButton puts the card away, for a pointer that has no other way
// to dismiss it than moving off it.
func (a *app) codeBlameCloseButton() {
	flatIconButton("Close", "Close commit details", closeIcon, 16, 5, nil, func() {
		a.closeCodeBlameDetails()
		redraw()
	})
}

func (a *app) codeBlameCardBody(cardWidth float32, window ui.Size) {
	defer a.guardCodeBlame(a.codeBlameHover.source)
	hover := &a.codeBlameHover
	muted := s.TextColor(s.Palette.TextMuted)
	location := fmt.Sprintf("%s:%d", hover.path, hover.line)
	if uncommittedBlameHash(hover.blame.Hash) {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
			ui.Text(tr("Uncommitted changes")).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.FontWeight(s.Bold))
			a.codeBlameCloseButton()
		})
		ui.Text(tr("This line has not been committed yet.")).Style(muted)
		ui.Text(location).Style(muted, s.SingleLine(true), s.Ellipsis("…"))
		return
	}
	author, email := hover.commit.AuthorName, hover.commit.AuthorEmail
	if author == "" {
		author = hover.blame.Author
	}
	if email == "" {
		email = hover.blame.AuthorEmail
	}
	if author == "" {
		author = email
	}
	timestamp := hover.commit.UnixTimestamp
	if timestamp <= 0 {
		timestamp = hover.blame.UnixTimestamp
	}
	date := hover.blame.Date
	if timestamp > 0 {
		date = i18n.FullDateTimeLabel(time.Unix(timestamp, 0), currentLanguage)
	}
	historyDisabled := !a.sectionVisible(sectionHistory)
	historyTooltip := "Open this commit in History"
	if historyDisabled {
		historyTooltip = "History is hidden in Workspace settings"
	}
	subject := hover.commit.Subject
	if subject == "" {
		subject = hover.blame.Subject
	}
	if subject == "" {
		subject = shortBlameHash(hover.blame.Hash)
	}
	hash := hover.blame.Hash
	services := currentServices()
	hashRow := func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(commitIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(shortBlameHash(hash)).Style(s.TextColor(s.Palette.Accent), smallText(1), s.SingleLine(true)).Tooltip(hash)
			flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 14, 4, nil,
				func() { a.notifyCopied(services, "commit hash", hash) })
		})
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
		ui.Text(subject).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.FontWeight(s.Bold))
		flatIconButton("Open in History", historyTooltip, historyIcon, 16, 5,
			func() bool { return historyDisabled }, a.openCodeBlameCommitInHistory)
		a.codeBlameCloseButton()
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.authorAvatarSized(repository.Commit{Hash: hash, AuthorName: author, AuthorEmail: email}, a.avatarSize)
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(author).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0)).Tooltip(email)
			if hover.blame.Current {
				pillBadge(tr("You"))
			}
			when := date
			if relative := codeBlameRelativeTime(timestamp); relative != "" {
				when = relative + " (" + date + ")"
			}
			ui.Text(when).Style(muted, smallText(1), s.Shrink(1), s.MinWidth(0)).Tooltip(date)
		})
	})
	if hover.loading {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading commit details"))
			ui.Text(tr("Loading commit details…")).Style(muted)
		})
	}
	if hover.loadError != "" {
		ui.Text(hover.loadError).Style(s.TextColor(s.Palette.Warning))
	}
	if hover.description != "" {
		a.codeBlameDescription(window)
	}
	if a.snapshot.HeadHash == hash || len(hover.commit.Tags()) > 0 {
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			badge := func(icon *ui.SVG, name string) {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(13), muted)
					pillBadge(name)
				})
			}
			if a.snapshot.HeadHash == hash && a.snapshot.Branch != "" {
				badge(branchIcon, a.snapshot.Branch)
			}
			for _, tag := range hover.commit.Tags() {
				badge(tagsIcon, tag)
			}
		})
	}
	a.codeBlameLineChange(hover, hashRow)
	a.codeBlameSummary()
	codeBlameDivider()
	ui.Text(location).Style(muted, smallText(2), s.SingleLine(true), s.Ellipsis("…")).Tooltip(location)
}

// codeBlameLineChange shows how the commit changed this line, as the hunk that
// holds it, with the commit's hash and actions as its footer. Nothing is shown
// for a line the commit's diff has no hunk for.
func (a *app) codeBlameLineChange(hover *codeBlameHoverState, footer func()) {
	if len(hover.lineDiff) == 0 {
		if hover.lineDiffLoading {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label(tr("Reading this line's change"))
				ui.Text(tr("Reading this line's change…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			return
		}
		footer()
		return
	}
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded).Children(func() {
		ui.ScrollView().Label(tr("Change to this line")).Style(s.Width(s.Fill), s.MaxHeight(180)).Children(func() {
			ui.Column().Style(s.MinWidth(s.Fill)).Children(func() {
				for _, line := range hover.lineDiff {
					row := ui.Row().Style(s.MinWidth(s.Fill), s.Gap(8), s.Padding(1, 8))
					tone := s.TextColor(s.Palette.Text)
					mark := " "
					switch line.Kind {
					case '+':
						row.Style(s.Background(s.Palette.Success.Alpha(0.14)))
						tone, mark = s.TextColor(s.Palette.Success), "+"
					case '-':
						row.Style(s.Background(s.Palette.Danger.Alpha(0.14)))
						tone, mark = s.TextColor(s.Palette.Danger), "−"
					}
					row.Children(func() {
						ui.Text(mark).Style(tone, s.NoShrink(true), s.Font(a.settings.BufferFont))
						ui.Text(line.Text).Style(tone, s.SingleLine(true), s.Font(a.settings.BufferFont))
					})
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 8)).Children(func() {
			ui.Text(tr("Changes added in")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
			footer()
		})
	})
}

// codeBlameSummary is the commit's size in one line: its files and, for a
// commit that is not huge, its inserted and deleted lines.
func (a *app) codeBlameSummary() {
	hover := &a.codeBlameHover
	muted := s.TextColor(s.Palette.TextMuted)
	theme := ui.Untrack(ui.Current().Theme)
	switch {
	case hover.filesCounting:
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Counting files"))
			ui.Text(tr("Counting files…")).Style(muted, smallText(1))
		})
	case hover.fileCountUnknown:
		ui.Text(tr("Too many files to count")).Style(muted, smallText(1))
	case hover.fileCount >= 0:
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Align(s.Center)).Children(func() {
			if hover.fileCount > repository.LargeCommitFileLimit {
				ui.Text(trf("%d files changed — a huge commit, open it in History for details", hover.fileCount)).Style(smallText(1))
				return
			}
			ui.Text(trf("%d files changed", hover.fileCount)).Style(smallText(1))
			switch {
			case hover.totalsLoaded:
				ui.Text(fmt.Sprintf(", %d %s", hover.linesAdded, tr("insertions(+)"))).Style(smallText(1), s.TextColor(theme.Success))
				ui.Text(fmt.Sprintf(", %d %s", hover.linesDel, tr("deletions(−)"))).Style(smallText(1), s.TextColor(theme.Danger))
			case hover.statsLoading:
				ui.Spinner().Label(tr("Counting changed lines")).Tooltip(tr("Counting changed lines…"))
			}
		})
	}
}

// codeBlameDescription is the commit's body: Markdown with its text
// selectable, or its source.
func (a *app) codeBlameDescription(window ui.Size) {
	hover := &a.codeBlameHover
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		label, icon := "Show raw commit message", fileCodeIcon
		if hover.descriptionRaw {
			label, icon = "Show rendered commit message", fileDocIcon
		}
		flatIconButton(label, label, icon, 14, 3, nil, func() { hover.descriptionRaw = !hover.descriptionRaw })
	})
	// A long body scrolls inside its own bounded region instead of pushing the
	// changed files out of the card.
	height := min(float32(140), max(float32(64), window.Height*0.25))
	ui.ScrollView().Label(tr("Commit description")).Style(s.Width(s.Fill), s.MaxHeight(height)).Children(func() {
		if hover.descriptionRaw {
			ui.Text(hover.description).Selectable().Style(s.Width(s.Fill), s.MinWidth(0))
			return
		}
		a.commitText(hover.description, a.issueRules())
	})
}

func codeBlameDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
}

func codeBlameDisclosure(label string, expanded bool, toggle func()) {
	button := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Align(s.Center), s.Gap(7), s.Padding(0, 0, 2, 0)).Label(label)
	button.Children(func() {
		icon := chevronDownIcon
		if !expanded {
			icon = chevronRightIcon
		}
		ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.FontWeight(s.Bold))
	})
	button.OnClick(handler(toggle))
}

func codeBlameInfoRow(label, value, tooltip string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.Width(64), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.Shrink(1), s.MinWidth(0)).Tooltip(tooltip).Selectable()
	})
}

func codeBlameStatRow(label, value string, color s.Color) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.SingleLine(true), s.NoShrink(true), s.TextColor(color))
	})
}
