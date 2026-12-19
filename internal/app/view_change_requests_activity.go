package app

import (
	"fmt"
	"regexp"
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
func (a *app) personAvatar(name, avatarURL string, size float32) {
	a.urlAvatar(name, avatarURL, size)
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
	if cache.valid && cache.token == a.changeRequests.detailToken && cache.system == system {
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
	*cache = requestActivityCache{valid: true, token: a.changeRequests.detailToken, system: system, entries: entries}
	return entries
}

// changeRequestDiscussions is GitLab's Activity: system events and discussion
// threads on one timeline, oldest first.
func (a *app) changeRequestDiscussions(detail forge.Detail) {
	entries := a.requestActivityEntries(detail)
	ui.Text(tr("Activity")).Style(s.FontWeight(s.Bold), themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize + 4) }))
	if len(entries) == 0 {
		ui.Text(tr("No discussions yet")).Style(s.TextColor(s.Palette.TextMuted))
		return
	}
	// No gap between entries, so the timeline line stays unbroken.
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for i, entry := range entries {
			first, last := i == 0, i == len(entries)-1
			if entry.System {
				a.activityEvent(detail, entry, first, last)
			} else {
				a.activityThread(detail, entry, first, last)
			}
		}
	})
}

// timelineRow draws one entry beside the timeline's vertical line. node is the
// marker on the line; content fills the rest.
func timelineRow(size float32, first, last bool, node, content func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		// Both are absolute and the marker comes last, so it is painted over
		// the line; an opaque backing hides the line behind it.
		// The line runs from the first marker's centre to the last's.
		center := size / 2
		if size < 12 {
			center = 9.5
		}
		line := ui.Box().Style(s.Position(s.Absolute), s.Left(13.5), s.Width(1), s.Background(s.Palette.Border),
			s.Top(line0(first, center)))
		if last {
			line.Style(s.Height(max(center-line0(first, center), 0)))
		} else {
			line.Style(s.Bottom(0))
		}
		// size is the marker's width, so it can be centered on the line by hand.
		ui.Column().Style(s.Position(s.Absolute), s.Left((28-size)/2), s.Top(0), s.Width(size)).Children(node)
		ui.Box().Style(s.Width(28), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(0, 0, 14, 0)).Children(content)
	})
}

func (a *app) activityEvent(detail forge.Detail, note forge.Discussion, isFirst, last bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	first, rest, _ := strings.Cut(strings.TrimSpace(htmlNoteToMarkdown(note.Body)), "\n")
	first = strings.ReplaceAll(first, "**", "")
	approved := strings.HasPrefix(first, "approved this merge request")
	markerSize := float32(9)
	if approved {
		markerSize = 22
	}
	timelineRow(markerSize, isFirst, last, func() {
		if approved {
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Background),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(22), s.Height(22),
					s.Radius(11), s.Background(s.Palette.Success.Alpha(0.2)))
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
			})
			return
		}
		ui.Box().Style(s.Width(9), s.Height(9), s.Radius(5), s.Margin(5, 0, 0, 0), s.Background(s.Palette.TextMuted),
			s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ui.Text(note.Author).Style(s.FontWeight(s.Bold))
			if ids := activityLabelIDs.FindAllStringSubmatch(first, -1); len(ids) > 0 && activityLabelNote.MatchString(first) {
				verb, _, _ := strings.Cut(first, " ")
				ui.Text(verb).Style(muted)
				for _, id := range ids {
					number, _ := strconv.ParseInt(id[1], 10, 64)
					name := detail.LabelNames[number]
					if name == "" {
						name = "~" + id[1]
					}
					a.requestLabel(name)
				}
				ui.Text(tr("label")).Style(muted)
			} else {
				ui.Text(first).Selectable().Style(muted, s.MinWidth(0))
			}
			if age := relativeTime(note.CreatedAt); age != "" {
				ui.Text(age).Style(muted).Tooltip(requestTime(note.CreatedAt))
			}
		})
		if strings.TrimSpace(rest) != "" {
			a.requestMarkdown(rest)
		}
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
	muted := s.TextColor(s.Palette.TextMuted)
	bold := s.FontWeight(s.Bold)
	onDiff := d.Path != ""
	timelineRow(28, first, last, func() {
		a.personAvatar(d.Author, d.AuthorAvatar, 28)
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(d.Author).Style(bold)
					if onDiff {
						where := tr("the diff")
						if d.Outdated {
							where = tr("an old version of the diff")
						}
						ui.Text(tr("started a thread on")).Style(muted)
						ui.Text(where).Style(bold)
					}
					if age := relativeTime(d.CreatedAt); age != "" {
						ui.Text(age).Style(muted).Tooltip(requestTime(d.CreatedAt))
					}
					if d.State != "" {
						pill(d.State, decisionColor(d.State), nil)
					}
				})
				if d.Resolved {
					line := tr("Resolved")
					if age := relativeTime(d.ResolvedAt); age != "" {
						line += " " + age
					}
					if d.ResolvedBy != "" {
						line += " " + tr("by") + " " + d.ResolvedBy
					}
					ui.Text(line).Style(muted, smallText(1))
				}
			})
			if onDiff && len(d.Replies) > 0 || onDiff && d.Resolved {
				a.activityThreadToggle(d)
				ui.Show(liveBool(func() bool { return a.threadOpen(d) }), func() { a.activityThreadBody(detail, d) })
				return
			}
			a.activityThreadBody(detail, d)
		})
	})
}

// activityThreadToggle folds and unfolds the replies of a thread on the diff.
func (a *app) activityThreadToggle(d forge.Discussion) {
	toggle := navButtonBase().Style(s.Width(s.Fill), s.Justify(s.Start), s.Gap(8), s.Padding(8, 12), s.Align(s.Center),
		s.Background(s.Palette.Surface))
	toggle.OnClick(handler(func() {
		if a.changeRequests.threadFlip == nil {
			a.changeRequests.threadFlip = map[string]bool{}
		}
		a.changeRequests.threadFlip[d.ID] = !a.changeRequests.threadFlip[d.ID]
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
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12)).Children(func() {
		if strings.TrimSpace(d.Body) != "" {
			a.requestMarkdown(d.Body)
		}
		for _, reply := range d.Replies {
			ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Padding(8, 10), s.Background(s.Palette.Surface.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				a.personAvatar(reply.Author, reply.AuthorAvatar, 24)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(reply.Author).Style(s.FontWeight(s.Bold), smallText(1))
						ui.Text(relativeTime(reply.CreatedAt)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).
							Tooltip(requestTime(reply.CreatedAt))
					})
					a.requestMarkdown(reply.Body)
				})
			})
		}
		a.discussionActions(d)
	})
}

// discussionActions are the write controls under a thread: resolve, reply and
// the reply box. A read-only token has none of them.
func (a *app) discussionActions(d forge.Discussion) {
	if a.requestReadOnly() {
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
			a.changeRequests.replyFor, a.changeRequests.replyDraft = d.ID, ""
		}))
	})
	ui.Show(liveBool(func() bool { return a.changeRequests.replyFor == d.ID }), func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.TextArea(bind(&a.changeRequests.replyDraft)).Placeholder(tr("Write a reply using Markdown")).Label(tr("Reply to discussion")).Style(s.Height(64)).AutoFocus()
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
		ui.Text(d.Path).Selectable().Style(s.FontWeight(s.Bold), smallText(1), s.Padding(8, 12), s.Background(s.Palette.Surface))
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

var rawMarkdownIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 4 2 8l3.5 4M10.5 4 14 8l-3.5 4M9 3 7 13"/></svg>`))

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
