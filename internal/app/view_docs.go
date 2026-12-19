package app

import (
	"embed"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

// The user documentation: a guide for Git and one for jj, each one Markdown
// file a language. Each "## " heading is a chapter and each "### " heading a
// section of it; every language of a guide has the same ones in the same
// order, so switching language keeps the reader's place.
//
//go:embed docs/*.md
var documentationFiles embed.FS

const (
	docsNavDefaultWidth float32 = 270
	docsSearchLimit             = 100
	docsArrowSize       float32 = 11
)

// docsUpdated is the month the guides were last brought up to date; change it
// with them.
const docsUpdated = "2026-12"

// docsStamp is the running version and the month of the guides. A build that
// carries no version shows the month alone.
func docsStamp() string {
	if version := mygo.App.Version(); version != "" {
		return "v" + version + " · " + docsUpdated
	}
	return docsUpdated
}

// The guides, in the order the dialog's switch lists them.
const (
	docsGit = iota
	docsJJ
)

type docsChapter struct {
	title, text string
	sections    []string
}

// documentation is a guide's chapters in language, or in English where there
// is no translation.
func documentation(guide int, language string) []docsChapter {
	prefix := "docs/"
	if guide == docsJJ {
		prefix += "jj."
	}
	source, err := documentationFiles.ReadFile(prefix + language + ".md")
	if err != nil {
		source, _ = documentationFiles.ReadFile(prefix + "en.md")
	}
	var chapters []docsChapter
	for _, part := range strings.Split("\n"+string(source), "\n## ")[1:] {
		lines := strings.Split(part, "\n")
		chapter := docsChapter{title: strings.TrimSpace(lines[0])}
		number := strconv.Itoa(len(chapters) + 1)
		// The headings in the text carry the numbers the list shows.
		lines[0] = "## " + number + ". " + chapter.title
		for i, line := range lines {
			if section, ok := strings.CutPrefix(line, "### "); ok {
				section = strings.TrimSpace(section)
				chapter.sections = append(chapter.sections, section)
				lines[i] = "### " + docsSectionLabel(number, len(chapter.sections), section)
			}
		}
		chapter.text = strings.Join(lines, "\n")
		chapters = append(chapters, chapter)
	}
	return chapters
}

// docsSectionLabel is a section's numbered title: "2.1 Open a repository".
func docsSectionLabel(chapter string, section int, title string) string {
	return chapter + "." + strconv.Itoa(section) + " " + title
}

// docsHit is a line of the documentation that holds what was searched for.
// nth counts the matches before it in its chapter.
type docsHit struct {
	chapter, section, nth int
	line                  string
}

// docsPlain is a Markdown line as it reads on the page.
var docsPlain = strings.NewReplacer("**", "", "`", "", "|", "  ", "### ", "", "## ", "")

func searchDocumentation(chapters []docsChapter, query string) []docsHit {
	needle := strings.ToLower(strings.TrimSpace(query))
	var hits []docsHit
	if needle == "" {
		return hits
	}
	for c, chapter := range chapters {
		section, seen := -1, 0
		for _, line := range strings.Split(chapter.text, "\n") {
			if strings.HasPrefix(line, "### ") {
				section++
			}
			plain := strings.Join(strings.Fields(docsPlain.Replace(line)), " ")
			count := strings.Count(strings.ToLower(plain), needle)
			if count == 0 {
				continue
			}
			hits = append(hits, docsHit{chapter: c, section: section, nth: seen, line: plain})
			seen += count
			if len(hits) == docsSearchLimit {
				return hits
			}
		}
	}
	return hits
}

// docsPage is what the reading pane shows; it is made again when it changes.
type docsPage struct {
	chapter int
	// find is the text to scroll to, its nth occurrence; heading says it is
	// a section's title, on a line of its own.
	find    string
	nth     int
	heading bool
	// jump counts the requests, so asking for the same place scrolls again.
	jump int
}

// docsLanguageCode is the language chosen in the dialog, else the interface's.
func (a *app) docsLanguageCode() string {
	if a.docsLanguage != "" {
		return a.docsLanguage
	}
	return normalizeLanguage(a.settings.Language)
}

// openDocs shows the documentation in the language of the settings: the jj
// guide for a repository jj reads, else the Git one.
func (a *app) openDocs() {
	a.docsLanguage, a.docsQuery = "", ""
	if a.docsNavWidth == 0 {
		a.docsNavWidth = docsNavDefaultWidth
	}
	if a.docsOpenChapters == nil {
		a.docsOpenChapters = map[int]*ui.Signal[bool]{}
	}
	guide := docsGit
	if a.jjMode() {
		guide = docsJJ
	}
	a.showDocsGuide(guide)
	a.docsOpen = true
}

func (a *app) closeDocs() { a.docsOpen = false }

// showDocsGuide changes guides.
func (a *app) showDocsGuide(guide int) {
	if guide != a.docsGuide {
		a.docsGuide = guide
		a.forgetDocsPlace()
	}
}

// forgetDocsPlace goes back to the top: a place in one guide means nothing in
// the other.
func (a *app) forgetDocsPlace() {
	a.docsPage = docsPage{jump: a.docsPage.jump + 1}
	a.docsOpenChapters = map[int]*ui.Signal[bool]{}
}

func (a *app) showDocsPlace(page docsPage) {
	page.jump = a.docsPage.jump + 1
	a.docsPage = page
}

func (a *app) docsChapterOpen(index int) *ui.Signal[bool] {
	open := a.docsOpenChapters[index]
	if open == nil {
		open = ui.NewSignal(index == a.docsPage.chapter)
		a.docsOpenChapters[index] = open
	}
	return open
}

func (a *app) docsModal() {
	modalOverlay(func() bool { return a.docsOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("docs/modal-close", "Escape", tr("Close a dialog or cancel the current step")), a.closeDocs)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Documentation")).Style(s.Width(1120), s.MaxWidth(s.Percent(94)),
				s.Height(s.Percent(92)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4))
			panel.Lang(func() string { trackUI(); return cjkTextLanguage(a.docsLanguageCode()) })
			panel.OnPressOutside(handler(a.closeDocs))
			panel.Children(func() {
				ui.Watch(func() int { trackUI(); return a.docsGuide }, func(now, was int) {
					if now != was {
						a.forgetDocsPlace()
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(compassIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(live(func() string { return i18n.Tr("Documentation", a.docsLanguageCode()) })).
						Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
					ui.Text(docsStamp()).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
					recordedChoice(ui.Segmented(bind(&a.docsGuide),
						"Git", "Jujutsu").Element, &a.docsGuide, 2).Label(tr("Version control"))
					a.docsLanguageSelect()
					iconButton("Close documentation", "Escape", closeIcon, nil, a.closeDocs)
				})
				ui.Divider()
				ui.DynamicOn(func() docsShownAs {
					trackUI()
					return docsShownAs{a.docsGuide, a.docsLanguageCode()}
				}, a.docsBody)
			})
		})
	})
}

func (a *app) docsLanguageSelect() {
	names := make([]string, len(languageChoices))
	for index, choice := range languageChoices {
		names[index] = choice.Name
	}
	chosen := bindFunc(func() string { return languageName(a.docsLanguageCode()) }, func(name string) {
		if i := slices.Index(names, name); i >= 0 {
			a.docsLanguage = languageChoices[i].Code
		}
	})
	recordedInput(ui.Select(chosen, names)).Label(tr("Documentation language")).Style(s.Width(160))
}

// docsShownAs is what the dialog's body is made from.
type docsShownAs struct {
	guide    int
	language string
}

func (a *app) docsBody(shown docsShownAs) {
	chapters := documentation(shown.guide, shown.language)
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		collapsiblePaneSplitNested(&a.docsNavWidth, &a.docsNavCollapsed, "Expand chapter list",
			func() { a.docsNav(chapters) },
			func() { a.docsReader(chapters) })
	})
}

// docsNav is the search field over the chapter tree, or over what matches.
func (a *app) docsNav(chapters []docsChapter) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(0, 10, 0, 0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			input := ui.SearchField(bind(&a.docsQuery)).Placeholder(i18n.Tr("Search documentation", a.docsLanguageCode()))
			recordedField(input.Element).Label(tr("Search documentation")).Style(s.Grow(1), s.MinWidth(0))
			paneCollapseButton(&a.docsNavCollapsed, "Collapse chapter list")
		})
		ui.DynamicOn(func() string { trackUI(); return strings.TrimSpace(a.docsQuery) }, func(query string) {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				if query == "" {
					a.docsTree(chapters)
					return
				}
				a.docsResults(chapters, searchDocumentation(chapters, query), query)
			})
		})
	})
}

// docsRow colors a row of the list when it is the place being read.
func docsRow(row ui.Element, current func() bool) ui.Element {
	row.Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(6), s.Width(s.Fill), s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if current() {
				return s.Of(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.12)))
			}
			return s.Of(s.TextColor(s.Palette.Text), s.Background(s.Transparent))
		}))
	return row
}

func (a *app) docsTree(chapters []docsChapter) {
	ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() {
		for index, chapter := range chapters {
			number := strconv.Itoa(index + 1)
			title := number + ". " + chapter.title
			show := func() { a.showDocsPlace(docsPage{chapter: index}) }
			current := func() bool { return a.docsPage.chapter == index && !a.docsPage.heading }
			label := func() {
				ui.Text(title).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
			}
			if len(chapter.sections) == 0 {
				// Nothing to fold: no arrow, only the room it would take.
				row := navButtonBase().Key(number).Label(title)
				docsRow(row, current).Style(s.Padding(6, 8)).OnClick(handler(show))
				row.Children(func() {
					ui.Box().Style(s.Width(docsArrowSize), s.NoShrink(true))
					label()
				})
				continue
			}
			open := a.docsChapterOpen(index)
			parts := ui.CollapsibleBase(open)
			docsRow(parts.Trigger.Key(number).Label(title), current).Style(s.Padding(6, 8)).OnClick(handler(func() {
				show()
				// This handler stands in for the trigger's own.
				open.Set(!open.Peek())
			})).Children(func() {
				ui.Icon(chevronDownIcon).Style(s.FontSize(docsArrowSize), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
					s.Dynamic(func() s.Attr {
						if open.Get() {
							return s.Rotate(0)
						}
						return s.Rotate(-90)
					}))
				label()
			})
			parts.Panel(func(panel ui.Element) {
				motion := ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseOut}
				if paneCollapseDuration > 0 {
					panel.Style(ui.Animate(&ui.Transition{Animation: motion}), s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)))
				}
				panel.Style(s.Gap(2), s.Width(s.Fill), s.NoShrink(true))
				for at, section := range chapter.sections {
					label := docsSectionLabel(number, at+1, section)
					row := navButtonBase().Key(label).Label(label)
					docsRow(row, func() bool {
						return a.docsPage.chapter == index && a.docsPage.heading && a.docsPage.find == label
					}).Style(s.Padding(5, 8, 5, 28)).OnClick(handler(func() {
						a.showDocsPlace(docsPage{chapter: index, find: label, heading: true})
					}))
					row.Children(func() {
						ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0))
					})
				}
			})
		}
	})
}

func (a *app) docsResults(chapters []docsChapter, hits []docsHit, query string) {
	if len(hits) == 0 {
		listSearchEmpty("No matching documentation")
		return
	}
	ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
		for at, hit := range hits {
			chapter := chapters[hit.chapter]
			place := strconv.Itoa(hit.chapter+1) + ". " + chapter.title
			if hit.section >= 0 {
				place = docsSectionLabel(strconv.Itoa(hit.chapter+1), hit.section+1, chapter.sections[hit.section])
			}
			row := navButtonBase().Key(strconv.Itoa(at)).Label(hit.line)
			docsRow(row, func() bool {
				return a.docsPage.chapter == hit.chapter && !a.docsPage.heading && a.docsPage.nth == hit.nth && a.docsPage.find == query
			}).Style(s.Padding(6, 8)).OnClick(handler(func() {
				a.showDocsPlace(docsPage{chapter: hit.chapter, find: query, nth: hit.nth})
			}))
			row.Children(func() {
				ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
					ui.Text(place).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Text(docsSnippet(hit.line, query)).Style(s.SingleLine(true), s.MinWidth(0))
				})
			})
		}
	})
}

// docsSnippet starts a long line shortly before the match, so that it shows.
func docsSnippet(line, query string) string {
	const lead = 12
	lower := strings.ToLower(line)
	at := strings.Index(lower, strings.ToLower(query))
	if at < 0 {
		return line
	}
	runes := []rune(line)
	before := utf8.RuneCountInString(lower[:at])
	if before <= lead || before > len(runes) {
		return line
	}
	return "..." + string(runes[before-lead:])
}

// docsTextPosition is the rune where page's place is in the shown text.
func docsTextPosition(text string, page docsPage) (start, end int, ok bool) {
	text, find := strings.ToLower(text), strings.ToLower(page.find)
	if find == "" {
		return 0, 0, false
	}
	needle := find
	if page.heading {
		needle = "\n" + find + "\n"
	}
	at := 0
	for skip := page.nth; ; skip-- {
		next := strings.Index(text[at:], needle)
		if next < 0 {
			return 0, 0, false
		}
		at += next
		if skip <= 0 {
			break
		}
		at += len(needle)
	}
	if page.heading {
		at++
	}
	start = utf8.RuneCountInString(text[:at])
	return start, start + utf8.RuneCountInString(find), true
}

// docsReader makes the text again only when the chapter changes: a place in
// the chapter being read is scrolled to, as making it again would show the
// chapter's top for a frame.
func (a *app) docsReader(chapters []docsChapter) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() int { trackUI(); return a.docsPage.chapter }, func(chapter int) {
			if chapter < 0 || chapter >= len(chapters) {
				return
			}
			doc := mdeditor.NewDocument(chapters[chapter].text)
			a.docsDocument = doc
			// A new chapter stays unseen until it is at the place asked for.
			placed := a.docsPage.find == ""
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Dynamic(func() s.Attr {
				trackUI()
				if placed {
					return s.Opacity(1)
				}
				return s.Opacity(0)
			})).Children(func() {
				mdeditor.Editor(doc, mdeditor.Options{
					Toolbar:    &mdeditor.ToolbarOptions{},
					ReadOnly:   true,
					Label:      tr("Documentation text"),
					LineHeight: a.markdownLineHeight(),
					FontSize:   a.markdownFontSize(),
					Messages:   markdownEditorMessages(),
				})
			})
			window := ui.Current()
			pending, tries := false, 0
			// Runs now and for every place asked for in this chapter.
			ui.Watch(func() int { trackUI(); return a.docsPage.jump }, func(int, int) {
				pending, tries = true, 0
				redraw()
			})
			ui.AfterFrame(safeEvent0(func() {
				page := a.docsPage
				if !pending || page.chapter != chapter {
					return
				}
				rich := doc.Rich()
				if _, shown := rich.ScrollViewport(); !shown {
					// The text is laid out a frame or two after it is made.
					if tries++; tries < 20 {
						window.After(16*time.Millisecond, safeEvent0(redraw))
					} else {
						placed = true
						redraw()
					}
					return
				}
				pending = false
				// With nothing to find, the chapter's top.
				start, end, ok := 0, 0, page.find == ""
				if !ok {
					start, end, ok = docsTextPosition(rich.Text().String(), page)
				}
				if ok {
					rich.SetSelection(start, end)
					rich.RevealTextPosition(start, func() (float64, bool) { return 0, true })
				}
				placed = true
				redraw()
			}))
		})
	})
}
