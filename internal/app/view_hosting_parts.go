package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What the Pull Request and the Issues pages are both made of, laid out as
// GitLab's pages are: the state badge, the conversation down one line, the
// panel beside it, and the rows of the lists.

const (
	hostingTitleSize   = 20
	hostingPanelWidth  = 236
	hostingColumnWidth = 880
)

func hostingRadius() s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })
}

// statePill is the badge saying where a request or an issue stands.
func statePill(label string, color s.Color, icon *ui.SVG) {
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Padding(3, 11), cornerRadius(12), s.Background(color), s.NoShrink(true)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.AccentText))
		ui.Text(label).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(s.Palette.AccentText))
	})
}

// markdownSourceButton turns every text of the page to its source and back.
func (a *app) markdownSourceButton() {
	flatIconButton("Show Markdown source", "Show the Markdown source", fileCodeIcon, 15, 4,
		nil, func() { a.changeRequests.rawMarkdown = !a.changeRequests.rawMarkdown })
}

// stateTabRow is the row of state tabs over a list. The tabs stay as their
// numbers change, so one keeps the focus.
func stateTabRow(label string, selected *ui.Signal[int], count int, text func(int) string) {
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(label)
	tabs.List.Style(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(4), s.NoShrink(true))
	tabs.List.Children(func() {
		for i := range count {
			label := live(func() string { return text(i) })
			tab := tabs.Tab().Label(label)
			tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(8, 12), cornerRadius(6), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				if selected.Peek() == i {
					p.Fill(ui.Rect{X: r.X + 6, Y: r.Y + r.H - 2, W: r.W - 12, H: 2}, s.Palette.Accent, 1)
				}
			}))
			tab.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
		}
	})
}

// hostingRowGap parts the rows of a hosting list, so the fill under the pointer
// stands clear of its neighbours; the hairline runs through its middle.
const hostingRowGap float32 = 8

// hostingRow is a listed request or issue: the glyph of its state, then what
// content draws, then the people on it. A hairline parts it from the next. The
// chosen one is only tinted, so its glyph and labels keep their colors.
func hostingRow(row ui.ListRow, icon *ui.SVG, color s.Color, state string, content, people func()) ui.Element {
	fill := func(t *ui.Theme) s.Color { return t.Resolve(s.Palette.Accent).Alpha(0.16).Over(t.Background) }
	row.Element().Style(restyled(func(t *ui.Theme) s.Attr {
		if !row.Selected() {
			return s.Attr{}
		}
		return s.Of(s.Background(fill(t)), s.TextColor(s.Palette.Text), s.Hover(s.Background(fill(t))))
	}))
	line := ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(9), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(9, 9+scrollbarGutter(t), 9, 9)
	}))
	line.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + 9, Y: r.Y + r.H + hostingRowGap/2 - 0.5, W: r.W - 18, H: 1}, s.Palette.Border.Alpha(0.6), 0)
	}))
	line.Children(func() {
		ui.Box().Style(s.NoShrink(true), s.Padding(2, 0, 0)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(15), s.TextColor(color)).Label(state).Tooltip(state)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(content)
		people()
	})
	return line
}

// rowWho is a listed item's author and age. A long name is cut, the age never.
func rowWho(author string, age func() string, times string) {
	muted := s.TextColor(s.Palette.TextMuted)
	if author != "" {
		ui.Text("· "+author).Style(s.SingleLine(true), s.NoShrink(true), s.MaxWidth(110), muted, smallText(1)).Tooltip(author)
	}
	if age() != "" {
		ui.Text(live(func() string { return "· " + age() })).Style(s.SingleLine(true), s.NoShrink(true), muted, smallText(1)).Tooltip(times)
	}
}

// timelineCard is one comment of a conversation.
type timelineCard struct {
	author, avatar string
	said           string // what follows the name, as "commented 2 days ago"
	when           time.Time
	mine           func() bool // the reader's own, which is tinted
	first, last    bool
	badges         func() // at the right of the head
	under          func() // a line below the head's
	body           func() // pads itself
}

func (a *app) timelineComment(c timelineCard) {
	muted := s.TextColor(s.Palette.TextMuted)
	a.timelineRow(a.avatarSize, c.first, c.last, func() {
		a.timelineAvatar(c.author, c.avatar)
	}, func() {
		border := restyled(func(*ui.Theme) s.Attr {
			if c.mine() {
				return s.BorderColor(s.Palette.Accent.Alpha(0.45))
			}
			return s.BorderColor(s.Palette.Border)
		})
		head := restyled(func(*ui.Theme) s.Attr {
			if c.mine() {
				return s.Background(s.Palette.Accent.Alpha(0.10))
			}
			return s.Background(s.Palette.Surface)
		})
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.Overflow(s.Clip), border, hostingRadius()).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(7, 8, 7, 14), head).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.MinHeight(22)).Children(func() {
					ui.Text(c.author).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
					if c.said != "" {
						ui.Text(c.said).Style(muted, s.SingleLine(true), s.MinWidth(0)).Tooltip(requestTime(c.when))
					}
					ui.Spacer()
					if c.badges != nil {
						c.badges()
					}
				})
				if c.under != nil {
					c.under()
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			c.body()
		})
	})
}

// saidAgo words when something was said, or nothing where that is not known.
func saidAgo(format string, when time.Time) string {
	if age := relativeTime(when); age != "" {
		return trf(format, age)
	}
	return ""
}

// pageProblem is why the last change failed, above the page so that it shows
// however far down the reader is.
func pageProblem(message func() string) {
	ui.Show(liveBool(func() bool { return message() != "" }), func() {
		ui.Text(live(message)).Selectable().Style(s.TextColor(s.Palette.Danger), s.NoShrink(true))
	})
}

// rowLabels are the first labels of a listed request or issue.
func rowLabels(names []string, styles map[string]forge.LabelStyle) {
	const most = 4
	if len(names) == 0 {
		return
	}
	ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
		for i, name := range names {
			if i == most && len(names) > most+1 {
				ui.Text(fmt.Sprintf("+%d", len(names)-most)).Style(s.TextColor(s.Palette.TextMuted), smallText(2)).
					Tooltip(strings.Join(names[most:], "\n"))
				break
			}
			styledLabel(name, styles[name])
		}
	})
}

// timelineBody pads what a comment says.
func timelineBody(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 14)).Children(content)
}

// timelineColumnWidth is the timeline column's own width: room for the largest
// picture Settings offers, whose edge would be cut off otherwise.
const timelineColumnWidth float32 = maxAvatarSize

// avatarDisc is a circle as large as the pictures of people.
func (a *app) avatarDisc() s.Attr {
	return restyled(func(*ui.Theme) s.Attr {
		size := a.avatarSize()
		return s.Of(s.Width(size), s.Height(size), s.Radius(size/2))
	})
}

// timelineAvatar is a person on the timeline. A picture with see-through parts
// gets a disc behind it, or the line would cross it and it would not look round.
func (a *app) timelineAvatar(name, avatar string) {
	ui.Column().Style(a.avatarDisc(), s.Overflow(s.Clip),
		s.Background(s.Palette.Surface)).Children(func() {
		if name != "" {
			a.personAvatar(name, avatar)
		}
	})
}

// timelineEvent is one line of what happened, as GitLab records it. labels
// names the labels it gives by number; more shows what follows the first line.
func (a *app) timelineEvent(note forge.Discussion, isFirst, last bool, labels map[int64]string, more func(string)) {
	muted := s.TextColor(s.Palette.TextMuted)
	first, rest, _ := strings.Cut(strings.TrimSpace(htmlNoteToMarkdown(note.Body)), "\n")
	first = strings.ReplaceAll(first, "**", "")
	first = eventLink.ReplaceAllString(first, "$1")
	approved := strings.HasPrefix(first, "approved this merge request")
	markerSize := float32(9)
	if approved {
		markerSize = 22
	}
	a.timelineRow(func() float32 { return markerSize }, isFirst, last, func() {
		if approved {
			ui.Box().Style(s.Width(22), s.Height(22), cornerRadius(11), s.Background(s.Palette.Background),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(22), s.Height(22),
					cornerRadius(11), s.Background(s.Palette.Success.Alpha(0.2)))
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
			})
			return
		}
		ui.Box().Style(s.Width(9), s.Height(9), cornerRadius(5), s.Margin(5, 0, 0, 0), s.Background(s.Palette.TextMuted),
			s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Text(note.Author).Style(s.FontWeight(s.Bold), smallText(1))
			if ids := activityLabelIDs.FindAllStringSubmatch(first, -1); len(ids) > 0 && activityLabelNote.MatchString(first) {
				verb, _, _ := strings.Cut(first, " ")
				ui.Text(verb).Style(muted, smallText(1))
				for _, id := range ids {
					number, _ := strconv.ParseInt(id[1], 10, 64)
					name := labels[number]
					if name == "" {
						name = "~" + id[1]
					}
					a.requestLabel(name)
				}
				ui.Text(tr("label")).Style(muted, smallText(1))
			} else {
				ui.Text(first).Selectable().Style(muted, s.MinWidth(0), smallText(1))
			}
			if age := relativeTime(note.CreatedAt); age != "" {
				ui.Text(age).Style(muted, smallText(1)).Tooltip(requestTime(note.CreatedAt))
			}
		})
		if more != nil && strings.TrimSpace(rest) != "" {
			more(rest)
		}
	})
}

// timelineComposer is the box at the end of a conversation.
type timelineComposer struct {
	id     string
	draft  *string
	page   func() string
	viewer func() (name, avatar string)
	busy   func() bool
	extra  func() // buttons before Post
	post   func()
}

func (a *app) timelineWriter(c timelineComposer) {
	a.timelineRow(a.avatarSize, false, true, func() {
		type person struct{ name, avatar string }
		ui.DynamicOn(live(func() person {
			name, avatar := c.viewer()
			if name == "" {
				// Not known yet, or the host does not say.
				name = tr("You")
			}
			return person{name, avatar}
		}), func(p person) { a.timelineAvatar(p.name, p.avatar) })
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(9), s.Padding(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), hostingRadius()).Children(func() {
			a.writingBox(c.id, c.draft, c.page, 140, tr("Write a comment, / for blocks"), tr("Add comment"), false, func() *ui.TextAreaElement {
				field := textArea(bind(c.draft)).Placeholder(tr("Write a comment using Markdown"))
				field.Label(tr("Add comment")).Style(s.Height(176), s.Width(s.Fill))
				return field
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr("Markdown is supported")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if c.extra != nil {
					c.extra()
				}
				navPrimaryButton(tr("Post comment")).Label(tr("Post comment")).
					Disabled(liveBool(func() bool { return c.busy() || strings.TrimSpace(*c.draft) == "" })).
					OnClick(handler(c.post))
			})
		})
	})
}

// tokenRemedy says another token would lift what a hint tells of. An archived
// repository stays closed whatever the token.
func tokenRemedy(hint string) bool { return hint != "" && hint != forge.ReadOnlyArchived }

// readOnlyLine says over a list that nothing in it can be changed, and why; a
// click leads to the token, where that is the reason.
func (a *app) readOnlyLine(reason func() string) {
	ui.DynamicOn(live(reason), func(hint string) {
		if hint == "" {
			return
		}
		line := navButtonBase().Label(tr("Read only")).Tooltip(tr(hint)).Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center),
			s.Justify(s.Start), s.Padding(4, 9), s.NoShrink(true), tintedChip(s.Palette.Warning, 0.10, 0.40),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		if tokenRemedy(hint) {
			line.OnClick(handler(a.openHostingAccess))
		}
		line.Children(func() {
			ui.Icon(lockIcon).Style(s.FontSize(12), s.NoShrink(true), s.TextColor(s.Palette.Warning))
			ui.Text(tr("Read only")).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
			ui.Text(tr(hint)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		})
	})
}

// timelineLocked stands where the comment box would, saying why there is none,
// beside the way to change that where it is the token.
func (a *app) timelineLocked(hint string) {
	a.timelineRow(a.avatarSize, false, true, func() {
		ui.Row().Style(a.avatarDisc(), s.Align(s.Center),
			s.Justify(s.Center), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.6))).Children(func() {
			ui.Icon(lockIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning))
		})
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.BorderWidth(1),
			s.BorderColor(s.Palette.Warning.Alpha(0.5)), s.Background(s.Palette.Warning.Alpha(0.10)), hostingRadius()).Children(func() {
			ui.Text(tr(hint)).Style(s.Grow(1), s.Basis(220), s.MinWidth(0))
			if tokenRemedy(hint) {
				navButton(tr("Git setup")).OnClick(handler(a.openHostingAccess))
			}
		})
	})
}

// conversationPage is a conversation with a panel beside it, or under it where
// there is no room.
func conversationPage(conversation, panel func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Wrap(true), s.Align(s.Start), s.Justify(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(360), s.MinWidth(0), s.MaxWidth(hostingColumnWidth)).Children(conversation)
		if panel != nil {
			ui.Column().Style(s.Width(hostingPanelWidth), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), hostingRadius()).Children(panel)
		}
	})
}

// hostingPageRoom is the least height a page has below its header: with less,
// the header scrolls away with it.
const hostingPageRoom = float32(440)

// hostingPane is a header with a page below it, the rest of a pane. The page
// scrolls under the header where the window leaves it room; in a small window
// the two scroll as one, so that the text gets the whole pane. flows says that
// the page is as tall as its content, and not one that fills the pane.
func hostingPane(scroll *ui.ScrollState, flows func() bool, header, page func()) {
	pane := ui.ScrollView().TrackScroll(scroll).KeepScrollbars(true).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	pane.Children(func() {
		content := ui.Column()
		var head ui.Element
		content.Children(func() {
			head = ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true))
			head.Children(header)
			page()
		})
		room, taken := pane.Size(), head.Size()
		content.Style(s.Width(s.Fill), s.Gap(10), restyled(func(*ui.Theme) s.Attr {
			height := room.Get().Height
			if flows() && height > 0 && height-taken.Get().Height < hostingPageRoom {
				return s.Of(s.MinHeight(height), s.NoShrink(true))
			}
			return s.Of(s.Height(height), s.NoShrink(true))
		}))
	})
}

// hostingScroll is what the page scrolls in, whose bar stays: a text cut off
// by the end of the window has to look like one that goes on.
func hostingScroll(scroll *ui.ScrollState) ui.Element {
	return ui.ScrollView().TrackScroll(scroll).KeepScrollbars(true).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
}

// panelSection is one part of the panel; all but the first have a line above.
func panelSection(title string, first bool, body func()) { panelSectionWith(title, first, nil, body) }

// panelSectionWith is a panelSection with something at the end of its heading.
func panelSectionWith(title string, first bool, trailing, body func()) {
	if !first {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(0.6)))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(11, 12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(title).Style(s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Bold), smallText(1), s.Grow(1), s.MinWidth(0))
			if trailing != nil {
				trailing()
			}
		})
		body()
	})
}

func panelNone() { ui.Text(tr("None")).Style(s.TextColor(s.Palette.TextMuted)) }

func (a *app) panelPerson(p forge.Person, trailing func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		a.personAvatar(p.Username, p.Avatar)
		name := p.Name
		if name == "" {
			name = p.Username
		}
		ui.Text(name).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip("@" + p.Username)
		if trailing != nil {
			trailing()
		}
	})
}

// edit, in these three, is the button at the end of the heading, or nil.
func (a *app) panelAssignees(people []forge.Person, first bool, edit func()) {
	panelSectionWith(tr("Assignee"), first, edit, func() {
		if len(people) == 0 {
			panelNone()
		}
		for _, p := range people {
			a.panelPerson(p, nil)
		}
	})
}

func panelLabels(names []string, draw func(string), edit func()) {
	panelSectionWith(tr("Labels"), false, edit, func() {
		if len(names) == 0 {
			panelNone()
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true)).Children(func() {
			for _, name := range names {
				draw(name)
			}
		})
	})
}

func panelMilestone(title string, edit func()) {
	panelSectionWith(tr("Milestone"), false, edit, func() {
		if title == "" {
			panelNone()
			return
		}
		ui.Text(title)
	})
}

func (a *app) panelParticipants(people []forge.Person) {
	if len(people) == 0 {
		return
	}
	panelSection(fmt.Sprintf("%d %s", len(people), tr("Participants")), false, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
			for _, p := range people {
				name := "@" + p.Username
				if p.Name != "" && p.Name != p.Username {
					name = p.Name + " (" + name + ")"
				}
				ui.Row().Tooltip(name).Children(func() { a.personAvatar(p.Username, p.Avatar) })
			}
		})
	})
}

// hostingMarkdown shows a text of a request or an issue rendered, or its
// source when the reader asked for that.
func (a *app) hostingMarkdown(text string, options func() *hostedReading) {
	ui.DynamicOn(live(func() bool { return a.changeRequests.rawMarkdown }), func(raw bool) {
		if raw {
			ui.Text(text).Selectable().Style(restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.Font(a.settings.BufferFont), s.FontSize(float32(a.settings.BufferFontSize)))
			}))
			return
		}
		if opts := options(); opts != nil {
			a.readMarkdown(text, *opts)
		}
	})
}

var (
	anyHTMLTag = regexp.MustCompile(`<[^>]+>`)
	codeSpan   = regexp.MustCompile("`[^`\n]*`")
)

// withoutCode is text with its code blanked, byte for byte, to look for tags in.
func withoutCode(text string) []byte {
	masked, fence := []byte(text), ""
	for start := 0; start < len(text); {
		end := len(text)
		if at := strings.IndexByte(text[start:], '\n'); at >= 0 {
			end = start + at + 1
		}
		line := strings.TrimSpace(text[start:end])
		blank := fence != ""
		marker := ""
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			marker = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
		}
		switch {
		case fence == "" && marker != "":
			fence, blank = marker, true
		case fence != "" && strings.HasPrefix(marker, fence) && marker == line:
			fence = ""
		}
		if blank {
			for i := start; i < end; i++ {
				masked[i] = ' '
			}
		} else {
			for _, span := range codeSpan.FindAllStringIndex(text[start:end], -1) {
				for i := start + span[0]; i < start+span[1]; i++ {
					masked[i] = ' '
				}
			}
		}
		start = end
	}
	return masked
}

// withoutHTMLComments leaves out what a page never shows: the marks bots leave
// in what they write. Those in code are text.
func withoutHTMLComments(text string) string {
	if !strings.Contains(text, "<!--") {
		return text
	}
	masked, kept, at := string(withoutCode(text)), "", 0
	for {
		from := strings.Index(masked[at:], "<!--")
		if from < 0 {
			break
		}
		from += at
		end := strings.Index(masked[from:], "-->")
		if end < 0 {
			break
		}
		kept += text[at:from]
		at = from + end + len("-->")
	}
	return strings.TrimLeft(kept+text[at:], "\n")
}

// eventLink is a Markdown link in a line that is shown as plain text.
var eventLink = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\s]+\)`)
