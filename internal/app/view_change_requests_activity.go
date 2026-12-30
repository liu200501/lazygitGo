package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func userDiscussionCount(discussions []forge.Discussion) int {
	count := 0
	for _, discussion := range discussions {
		if !discussion.System {
			count++
		}
	}
	return count
}

func requestTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// avatarInitial is a round letter mark standing in for a profile picture.
func (a *app) personAvatar(name, avatarURL string) {
	a.urlAvatar(name, avatarURL, a.avatarSize)
}

var (
	activityLabelIDs  = regexp.MustCompile(`~(\d+)`)
	activityLabelNote = regexp.MustCompile(`^(added|removed)\s+(?:~\d+[\s,]*(?:and\s+)?)+\s*labels?`)
)

// requestActivityEntries are the timeline entries, oldest first. The filter and
// sort run once per loaded detail instead of on every frame.
func (a *app) requestActivityEntries(detail forge.Detail) []forge.Discussion {
	cache := &a.changeRequests.activity
	system := a.requestPartVisible(requestPartActivity)
	if cache.valid && cache.of == a.changeRequests.detail && cache.system == system {
		return cache.entries
	}
	entries := make([]forge.Discussion, 0, len(detail.Discussions))
	for _, discussion := range detail.Discussions {
		if discussion.System && !system {
			continue
		}
		entries = append(entries, discussion)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		x, y := entries[i].CreatedAt, entries[j].CreatedAt
		return !x.IsZero() && !y.IsZero() && x.Before(y)
	})
	*cache = requestActivityCache{valid: true, of: a.changeRequests.detail, system: system, entries: entries}
	return entries
}

// timelineRow draws one entry beside the timeline's vertical line. node is the
// marker on the line; content fills the rest.
func (a *app) timelineRow(size func() float32, first, last bool, node, content func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		// Both are absolute and the marker comes last, so it is painted over
		// the line; an opaque backing hides the line behind it.
		// The line runs from the first marker's centre to the last's.
		ui.Box().Style(s.Position(s.Absolute), s.Left(timelineColumnWidth/2-0.5), s.Width(1), s.Background(s.Palette.Border),
			restyled(func(*ui.Theme) s.Attr {
				center := size() / 2
				if size() < 12 {
					center = 9.5
				}
				top := line0(first, center)
				if last {
					return s.Of(s.Top(top), s.Height(max(center-top, 0)))
				}
				return s.Of(s.Top(top), s.Bottom(0))
			}))
		// size is the marker's width, so it can be centered on the line by hand.
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), restyled(func(*ui.Theme) s.Attr {
			return s.Of(s.Left((timelineColumnWidth-size())/2), s.Width(size()))
		})).Children(node)
		ui.Box().Style(s.Width(timelineColumnWidth), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 14, 0)).Children(content)
	})
}

// threadOpen says whether a thread's replies are shown: resolved threads start
// folded, open ones expanded, and a click flips either.
func (a *app) threadOpen(d forge.Discussion) bool {
	open := !d.Resolved
	if a.changeRequests.threadFlip[d.ID] {
		open = !open
	}
	return open
}

func (a *app) activityThread(detail forge.Detail, d forge.Discussion, first, last bool) {
	onDiff := d.Path != ""
	said := saidAgo("commented %s", d.CreatedAt)
	if onDiff {
		where := tr("the diff")
		if d.Outdated {
			where = tr("an old version of the diff")
		}
		said = strings.TrimSpace(tr("started a thread on") + " " + where + " " + relativeTime(d.CreatedAt))
	}
	item, _ := a.selectedChangeRequest()
	card := timelineCard{
		author: d.Author, avatar: d.AuthorAvatar, said: said, when: d.CreatedAt, mine: func() bool { return a.requestCommentMine(d.Author) },
		first: first, last: last,
		badges: func() {
			if d.ID == pendingComment {
				postingMark()
				return
			}
			if d.State != "" {
				pill(tr(d.State), decisionColor(d.State), nil)
			}
			if strings.EqualFold(d.Author, item.Author) {
				pill(tr("Author"), s.Palette.TextMuted, nil)
			}
			a.ownCommentButtons(d)
		},
		body: func() {
			if onDiff && (len(d.Replies) > 0 || d.Resolved) {
				a.activityThreadToggle(d)
				ui.Show(liveBool(func() bool { return a.threadOpen(d) }), func() { a.activityThreadBody(detail, d) })
				return
			}
			a.activityThreadBody(detail, d)
		},
	}
	if d.Resolved {
		card.under = func() { ui.Text(resolvedLine(d)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)) }
	}
	a.timelineComment(card)
}

// postingMark is on a comment the server does not have yet.
func postingMark() {
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Spinner().Style(s.FontSize(12), s.TextColor(s.Palette.Accent)).Label(tr("Working"))
		ui.Text(tr("Posting…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
}

// resolvedLine says when a thread was resolved, and by whom.
func resolvedLine(d forge.Discussion) string {
	line := tr("Resolved")
	if age := relativeTime(d.ResolvedAt); age != "" {
		line += " " + age
	}
	if d.ResolvedBy != "" {
		line += " " + tr("by") + " " + d.ResolvedBy
	}
	return line
}

// activityThreadToggle folds and unfolds the replies of a thread on the diff.
func (a *app) activityThreadToggle(d forge.Discussion) {
	toggle := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Gap(8), s.Padding(8, 12), s.Align(s.Center),
		s.Background(s.Palette.Surface))
	toggle.OnClick(handler(func() {
		a.flipThread(d.ID)
	}))
	toggle.Children(func() {
		ui.DynamicOn(live(func() bool { return a.threadOpen(d) }), func(shown bool) {
			muted := s.TextColor(s.Palette.TextMuted)
			accent := s.TextColor(s.Palette.Accent)
			icon := chevronRightIcon
			if shown {
				icon = chevronDownIcon
			}
			ui.Icon(icon).Style(s.FontSize(12), muted)
			switch {
			case shown:
				ui.Text(tr("Collapse replies")).Style(accent)
			case len(d.Replies) > 0:
				last := d.Replies[len(d.Replies)-1]
				noun := tr("reply")
				if len(d.Replies) != 1 {
					noun = tr("replies")
				}
				ui.Text(fmt.Sprintf("%d %s", len(d.Replies), noun)).Style(accent)
				ui.Text(tr("Last reply by") + " " + last.Author + " " + relativeTime(last.CreatedAt)).Style(muted)
			default:
				ui.Text(tr("Show comment")).Style(accent)
			}
		})
	})
}

func (a *app) activityThreadBody(detail forge.Detail, d forge.Discussion) {
	if d.Path != "" {
		a.discussionSnippet(detail, d)
	}
	a.threadMessages(d)
}

// threadMessages is what was said in a thread, and the way to answer.
func (a *app) threadMessages(d forge.Discussion) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12)).Children(func() {
		a.commentText(d, d)
		for _, reply := range d.Replies {
			said := forge.Discussion{Kind: d.Kind, Author: reply.Author, Body: reply.Body, CommentID: reply.ID, ReviewID: reply.ReviewID,
				Suggestions: reply.Suggestions}
			ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Padding(8, 10), s.Background(s.Palette.Surface.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				a.personAvatar(reply.Author, reply.AuthorAvatar)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(reply.Author).Style(s.FontWeight(s.Bold), smallText(1))
						ui.Text(relativeTime(reply.CreatedAt)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).
							Tooltip(requestTime(reply.CreatedAt))
						ui.Spacer()
						if reply.ID == pendingComment {
							postingMark()
						}
						a.ownCommentButtons(said)
					})
					a.commentText(d, said)
				})
			})
		}
		a.discussionActions(d)
	})
}

// requestCommentMine says the comment is the viewer's own.
func (a *app) requestCommentMine(author string) bool {
	viewer := a.changeRequests.viewer
	if standing := a.changeRequests.standing; standing != nil && standing.Viewer != "" {
		viewer = standing.Viewer
	}
	return viewer != "" && strings.EqualFold(viewer, author)
}

func (a *app) confirmDeleteComment(d forge.Discussion) {
	a.askConfirm(confirmRequest{
		title:        "Delete comment",
		message:      textExcerpt(d.Body),
		detail:       "The comment is removed from the server. This cannot be undone.",
		confirmLabel: "Delete comment",
		destructive:  true,
		run: func() {
			a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationDelete, Discussion: d})
		},
	})
}

// textExcerpt is the first line of a text, cut to a length a row can hold.
func textExcerpt(text string) string {
	excerpt, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if runes := []rune(excerpt); len(runes) > 80 {
		excerpt = string(runes[:80]) + "…"
	}
	return excerpt
}

// discussionActions are the write controls under a thread: resolve, reply and
// the reply box. A read-only token has none of them.
func (a *app) discussionActions(d forge.Discussion) {
	if a.requestReadOnly() || d.ID == pendingComment {
		return
	}
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	closeReply := func() { a.changeRequests.replyFor, a.changeRequests.replyDraft = "", "" }
	ui.Row().Style(s.Gap(7)).Children(func() {
		if d.Resolvable {
			label := tr("Resolve")
			if d.Resolved {
				label = tr("Reopen")
			}
			navButton(label).Disabled(busy).OnClick(handler(func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationResolve, Discussion: d, Resolved: !d.Resolved})
			}))
		}
		navButton(tr("Reply")).Disabled(busy).OnClick(handler(func() {
			a.changeRequests.openReply(d.ID)
		}))
	})
	ui.Show(liveBool(func() bool { return a.changeRequests.replyFor == d.ID }), func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			a.writingBox("reply", &a.changeRequests.replyDraft, a.chosenRequestURL, 110, tr("Write a reply"), tr("Reply to discussion"), true, func() *ui.TextAreaElement {
				field := textArea(bind(&a.changeRequests.replyDraft)).Placeholder(tr("Write a reply using Markdown"))
				field.Label(tr("Reply to discussion")).Style(s.Height(146)).AutoFocus()
				return field
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(7)).Children(func() {
				navButton(tr("Cancel")).Disabled(busy).OnClick(handler(closeReply))
				navPrimaryButton(tr("Reply")).
					Disabled(liveBool(func() bool {
						return a.changeRequests.mutationBusy || strings.TrimSpace(a.changeRequests.replyDraft) == ""
					})).
					OnClick(handler(func() {
						a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationReply, Body: a.changeRequests.replyDraft, Discussion: d})
					}))
			})
		})
	})
}

// discussionSnippet shows the lines of the diff the thread is about: the file,
// then a few lines of its patch ending at the commented line.
func (a *app) discussionSnippet(detail forge.Detail, d forge.Discussion) {
	var patch string
	for _, file := range detail.Files {
		if file.Path == d.Path || file.PreviousPath == d.Path {
			patch = file.Patch
			break
		}
	}
	lines := parseReviewPatch(patch)
	target := -1
	for i, line := range lines {
		if d.Line > 0 && (d.OldSide && line.oldLine == d.Line && line.kind != '+' || !d.OldSide && line.newLine == d.Line && line.kind != '-') {
			target = i
			break
		}
	}
	code := restyled(func(*ui.Theme) s.Attr {
		return s.Of(s.Font(a.settings.DiffFont), s.FontSize(float32(a.settings.DiffFontSize)), s.FontWeight(s.Weight(a.settings.DiffFontWeight)))
	})
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 8, 4, 12), s.MinHeight(32), s.Background(s.Palette.Surface)).Children(func() {
			ui.Text(d.Path).Selectable().Style(s.FontWeight(s.Bold), smallText(1), s.MinWidth(0))
			linesLabel(spanText(d.StartLine, d.Line))
			ui.Spacer()
			if slices.ContainsFunc(detail.Files, func(f forge.ChangedFile) bool { return f.Path == d.Path || f.PreviousPath == d.Path }) {
				flatIconButton("Show in the changes", "Show this discussion at its line in the changes", openInTabIcon, 13, 4, nil,
					func() { a.showThreadInChanges(d) })
			}
		})
		if target < 0 {
			return
		}
		from := max(target-4, 0)
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i := from; i <= target; i++ {
				line := lines[i]
				if line.kind == '@' {
					continue
				}
				row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Padding(1, 8))
				switch line.kind {
				case '+':
					row.Style(s.Background(s.Palette.Success.Alpha(0.12)))
				case '-':
					row.Style(s.Background(s.Palette.Danger.Alpha(0.12)))
				}
				row.Children(func() {
					for _, number := range []int{line.oldLine, line.newLine} {
						ui.Text(patchLineNumber(number)).Style(s.Width(34), s.NoShrink(true), s.SingleLine(true), s.TextAlign(s.End),
							s.TextColor(s.Palette.TextMuted), code)
					}
					ui.Text(line.text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), code)
				})
			}
		})
	})
}

type reviewPatchLine struct {
	text    string
	oldLine int
	newLine int
	kind    byte
}

var reviewHunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func parseReviewPatch(patch string) []reviewPatchLine {
	lines := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	result := make([]reviewPatchLine, 0, len(lines))
	oldLine, newLine := 0, 0
	for _, text := range lines {
		if match := reviewHunkHeader.FindStringSubmatch(text); len(match) == 3 {
			oldLine, _ = strconv.Atoi(match[1])
			newLine, _ = strconv.Atoi(match[2])
			result = append(result, reviewPatchLine{text: text, kind: '@'})
			continue
		}
		line := reviewPatchLine{text: text}
		switch {
		case strings.HasPrefix(text, "+") && !strings.HasPrefix(text, "+++"):
			line.kind, line.newLine = '+', newLine
			newLine++
		case strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "---"):
			line.kind, line.oldLine = '-', oldLine
			oldLine++
		case strings.HasPrefix(text, " "):
			line.kind, line.oldLine, line.newLine = ' ', oldLine, newLine
			oldLine++
			newLine++
		}
		result = append(result, line)
	}
	return result
}
