package app

import (
	"context"
	"errors"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// Reading what is written of requests and issues: the block editor that their
// texts are written in shows them too, read-only and as tall as they are.

// hostedReading is what the texts of one page need to show.
type hostedReading struct {
	onLink    func(link string) bool
	loadImage func(src string) (ui.ImageSource, error)
	// onTask receives a check box pressed: which of the text's, from 0, and
	// the state asked for. Nil has the boxes only show.
	onTask func(task int, checked bool)
}

// readMarkdown shows text rendered.
func (a *app) readMarkdown(text string, options hostedReading) {
	a.readMarkdownSized(text, a.issueRules(), options, a.markdownFontSize(), a.markdownLineHeight())
}

// commitTextLineHeight is the height of a commit message's lines, in ems: it
// shows in small panes, unlike a page of a server.
const commitTextLineHeight = 1.5

// commitText shows the description of a commit rendered, in the size of the
// text around it. Its pictures are not read: a history would tell the servers
// it names that it is being looked at. rules are those of its repository.
func (a *app) commitText(description string, rules issueRules) ui.Element {
	return a.readMarkdownSized(commitTextMarkdown(description), rules, hostedReading{}, ui.Untrack(ui.Current().Theme).FontSize, commitTextLineHeight)
}

var (
	linkedPicture = regexp.MustCompile(`\[!\[([^\]\n]*)\]\([^()\n]*\)\]\(`)
	shownPicture  = regexp.MustCompile(`!\[([^\]\n]*)\]\(`)
	writtenTag    = regexp.MustCompile(`</?([A-Za-z][A-Za-z0-9-]*)(?:\s[^<>]*)?/?>`)
	codeLine      = regexp.MustCompile(`^(?: {4}|\t)\s*(?:[^-*+\s]|[-*+]\S)`)
)

// commitTextMarkdown is a commit's description as it is to show: with links for
// its pictures, and with what only looks like a tag, as in List<String> or
// "the <div> overflows", for the text it is.
func commitTextMarkdown(text string) string {
	text = htmlImagesToMarkdown(strings.ReplaceAll(text, "\r\n", "\n"))
	closed := map[string]bool{"br": true, "hr": true}
	outsideCode(text, func(part string) string {
		for _, tag := range writtenTag.FindAllStringSubmatch(part, -1) {
			if strings.HasPrefix(tag[0], "</") {
				closed[strings.ToLower(tag[1])] = true
			}
		}
		return part
	})
	return outsideCode(text, func(part string) string {
		link := func(open *regexp.Regexp) {
			part = open.ReplaceAllStringFunc(part, func(mark string) string {
				name := open.FindStringSubmatch(mark)[1]
				if strings.TrimSpace(name) == "" {
					name = "image"
				}
				return "[" + name + "]("
			})
		}
		link(linkedPicture)
		link(shownPicture)
		lines := strings.Split(part, "\n")
		for i, line := range lines {
			if codeLine.MatchString(line) {
				continue
			}
			lines[i] = writtenTag.ReplaceAllStringFunc(line, func(tag string) string {
				if closed[strings.ToLower(writtenTag.FindStringSubmatch(tag)[1])] {
					return tag
				}
				return `\` + tag
			})
		}
		return strings.Join(lines, "\n")
	})
}

func (a *app) readMarkdownSized(text string, rules issueRules, options hostedReading, size, lineHeight float32) ui.Element {
	doc := mdeditor.NewDocument(hostedMarkdown(text, rules))
	if options.onTask != nil && len(writtenTasks(text)) != shownTasks(doc) {
		// Which one a box stands for would be a guess.
		options.onTask = nil
	}
	shown := mdeditor.Editor(doc, safeMarkdownOptions(mdeditor.Options{
		Preset:     mdeditor.Simple,
		Toolbar:    &mdeditor.ToolbarOptions{},
		ReadOnly:   true,
		Embedded:   true,
		NoFind:     true,
		Label:      tr("Text"),
		Theme:      &mdeditor.Theme{RichText: hostedTextTheme()},
		FontSize:   size,
		LineHeight: lineHeight,
		Messages:   markdownEditorMessages(),
		LoadImage:  options.loadImage,
		OnLink:     options.onLink,
		OnTask:     options.onTask,
	}))
	// It fills what it is in, and two of them would share the room evenly,
	// whichever has more to say.
	shown.Root.Style(s.Grow(0), s.NoShrink(true), s.Height(s.Auto))
	// A line alone is no taller than that.
	shown.Text().Style(s.MinHeight(0))
	return shown.Element.Style(s.Grow(0), s.NoShrink(true))
}

// hostedTextTheme is the look of the box the texts are written in, but that a
// task done is not struck through, as on the servers' own pages.
func hostedTextTheme() *richtext.Theme {
	return &richtext.Theme{
		ParagraphSpacing: 0.65, CodePadding: 3, PlainTasksDone: true,
		InlineCode:     s.LightDark(s.Hex("#a3123f"), s.Hex("#ff8c82")),
		CodeBackground: s.Palette.Text.Alpha(0.09),
		CalloutText:    s.Palette.Text,
	}
}

var (
	calloutMark = regexp.MustCompile(`(?im)^((?:[ \t]*>)+[ \t]*)\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*$`)
	breakLine   = regexp.MustCompile(`(?im)^[ \t]*(?:<br[ \t]*/?>[ \t]*)+$`)
	wikiMark    = regexp.MustCompile(`!?\[\[`)
	writtenTask = regexp.MustCompile(`(?m)^(?:[ \t]*>)*[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[([ xX])\][ \t]`)
)

// hostedMarkdown is a text as the block editor shows it like the server's page.
func hostedMarkdown(text string, rules issueRules) string {
	text = videosAsLinks(htmlImagesToMarkdown(withoutHTMLComments(strings.ReplaceAll(text, "\r\n", "\n"))))
	text = outsideCode(text, func(part string) string {
		// The editor tells the kinds of notes by their name, which the page has
		// as a title.
		part = calloutMark.ReplaceAllStringFunc(part, func(mark string) string {
			at := calloutMark.FindStringSubmatch(mark)
			return mark + "\n" + at[1] + "**" + tr(calloutNames[strings.ToUpper(at[2])]) + "**"
		})
		// A line of nothing but breaks is room, which paragraphs have.
		part = breakLine.ReplaceAllString(part, "")
		// Two brackets are a link to a note in the editor, and text here.
		return wikiMark.ReplaceAllStringFunc(part, func(mark string) string {
			return strings.ReplaceAll(mark, "[", `\[`)
		})
	})
	return linkIssueNumbers(text, rules)
}

var calloutNames = map[string]string{"NOTE": "Note", "TIP": "Tip", "IMPORTANT": "Important", "WARNING": "Warning", "CAUTION": "Caution"}

// writtenTasks returns where the marks between the brackets of a text's tasks
// are, those in code and comments left out.
func writtenTasks(text string) []int {
	masked := withoutCode(text)
	for at := 0; ; {
		from := strings.Index(string(masked[at:]), "<!--")
		if from < 0 {
			break
		}
		from += at
		end := strings.Index(string(masked[from:]), "-->")
		if end < 0 {
			break
		}
		at = from + end + len("-->")
		for i := from; i < at; i++ {
			if masked[i] != '\n' {
				masked[i] = ' '
			}
		}
	}
	var marks []int
	for _, task := range writtenTask.FindAllSubmatchIndex(masked, -1) {
		marks = append(marks, task[2])
	}
	return marks
}

// shownTasks is how many tasks a document shows.
func shownTasks(doc *mdeditor.Document) int {
	n := 0
	for _, paragraph := range doc.Text().Paragraphs() {
		if paragraph.Style.List == richtext.Tasks {
			n++
		}
	}
	return n
}

// withTask is text with one of its tasks done, or not.
func withTask(text string, task int, checked bool) (string, bool) {
	marks := writtenTasks(text)
	if task < 0 || task >= len(marks) {
		return text, false
	}
	mark := " "
	if checked {
		mark = "x"
	}
	at := marks[task]
	if (text[at] != ' ') == checked {
		return text, false
	}
	return text[:at] + mark + text[at+1:], true
}

// requestDescription shows a request's description, whose tasks can be ticked
// by who may edit it.
func (a *app) requestDescription(item forge.ChangeRequest, text string) {
	// Gerrit's is the commit message: a change of it is a new patch set.
	canTick := func() bool { return item.Provider != forge.Gerrit && a.canEditRequest() }
	a.tickableMarkdown(text, a.requestMarkdownOptions, canTick, func(task int, checked bool) { a.tickRequestTask(item, task, checked) })
}

// tickableMarkdown shows a text whose tasks can be ticked while canTick says so.
func (a *app) tickableMarkdown(text string, options func() *hostedReading, canTick func() bool, tick func(task int, checked bool)) {
	if len(writtenTasks(text)) == 0 {
		a.hostingMarkdown(text, options)
		return
	}
	ui.DynamicOn(live(canTick), func(can bool) {
		a.hostingMarkdown(text, func() *hostedReading {
			reading := options()
			if reading == nil || !can {
				return reading
			}
			ticking := *reading
			ticking.onTask = tick
			return &ticking
		})
	})
}

// requestCommentMarkdown shows one part of a request's comment, whose tasks its
// author can tick. before is how many tasks the parts above it have.
func (a *app) requestCommentMarkdown(d forge.Discussion, text string, before int) {
	canTick := func() bool {
		return d.CommentID != "" && d.CommentID != pendingComment && !d.System && a.requestCommentMine(d.Author) && !a.requestReadOnly()
	}
	a.tickableMarkdown(text, a.requestMarkdownOptions, canTick, func(task int, checked bool) {
		ticked, ok := withTask(d.Body, before+task, checked)
		if !ok || !canTick() {
			return
		}
		a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationEdit, Body: ticked, WasBody: d.Body, Discussion: d})
	})
}

// issueText shows an issue's description, or a comment on it, whose tasks can
// be ticked by who may edit the text.
func (a *app) issueText(detail forge.IssueDetail, comment forge.Discussion, description bool) {
	canTick := func() bool {
		if !a.canWriteIssues() {
			return false
		}
		if description {
			return detail.CanEdit
		}
		return comment.CommentID != "" && detail.Viewer != "" && strings.EqualFold(comment.Author, detail.Viewer)
	}
	a.tickableMarkdown(comment.Body, func() *hostedReading { return a.issues.md }, canTick, func(task int, checked bool) {
		ticked, ok := withTask(comment.Body, task, checked)
		if !ok || !canTick() {
			return
		}
		change := issueChange{saying: "Applying the change…", done: "Comment changed"}
		change.run = func(page context.Context, c forge.IssueClient, issue forge.Issue) error {
			ctx, cancel := hostingWriteContext(page, 0)
			defer cancel()
			if description {
				issue.Body = comment.Body
				return c.EditIssueBody(ctx, issue, ticked)
			}
			return c.EditIssueComment(ctx, issue, comment, ticked)
		}
		if description {
			change.done = "Changed the issue"
			change.expectBody = ticked
		} else {
			change.expect = func(comments []forge.Discussion, _ forge.IssueDetail) []forge.Discussion {
				for i := range comments {
					if comments[i].CommentID == comment.CommentID {
						comments[i].Body = ticked
					}
				}
				return comments
			}
		}
		a.changeIssue(change)
	})
}

// tickRequestTask changes one task of the request's description on the server,
// which refuses it when the description is no longer the one on screen.
func (a *app) tickRequestTask(item forge.ChangeRequest, task int, checked bool) {
	cr := &a.changeRequests
	if cr.detail == nil || cr.mutationBusy || !a.canEditRequest() {
		return
	}
	title, body := forge.RequestText(item, *cr.detail)
	ticked, ok := withTask(body, task, checked)
	if !ok {
		return
	}
	edit := forge.RequestEdit{Title: title, Body: ticked, WasTitle: title, WasBody: body, Target: item.TargetBranch, WasTarget: item.TargetBranch}
	a.beginRequestWrite(item, requestWrite{
		kind: forge.ActionEdit, done: "Changed the request",
		run: func(ctx context.Context, client forge.Client) error {
			err := client.EditRequest(ctx, item, edit)
			if errors.Is(err, forge.ErrEditedMeanwhile) {
				// No text of the reader's waits in a box here.
				return forge.ErrTextChanged
			}
			return err
		},
	})
}
