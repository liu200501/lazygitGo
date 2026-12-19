package app

import (
	"strings"
	"testing"
	"time"
)

// Every language has the chapters and sections of the English page, so that
// switching keeps the reader's place.
func TestDocumentationHasTheSameShapeInEveryLanguage(t *testing.T) {
	for guide, name := range []string{"Git", "jj"} {
		english := documentation(guide, "en")
		if len(english) == 0 {
			t.Fatalf("no %s guide", name)
		}
		for _, choice := range languageChoices {
			chapters := documentation(guide, choice.Code)
			if len(chapters) != len(english) {
				t.Errorf("%s %s has %d chapters, want %d", name, choice.Code, len(chapters), len(english))
				continue
			}
			for i, chapter := range chapters {
				if len(chapter.sections) != len(english[i].sections) {
					t.Errorf("%s %s: %q has %d sections, want %d", name, choice.Code, chapter.title, len(chapter.sections), len(english[i].sections))
				}
				if choice.Code != "en" && chapter.text == english[i].text {
					t.Errorf("%s %s: chapter %d is still English", name, choice.Code, i+1)
				}
			}
		}
	}
}

func TestDocumentationSearchFindsTheLineAndItsPlace(t *testing.T) {
	chapters := documentation(docsGit, "en")
	for _, heading := range []string{"## 2. Getting started\n", "\n### 2.1 Open a repository\n"} {
		if !strings.Contains(chapters[1].text, heading) {
			t.Fatalf("the text has no numbered heading %q", heading)
		}
	}
	hits := searchDocumentation(chapters, "history of these lines")
	if len(hits) == 0 || hits[0].chapter != 0 || hits[0].section != 0 {
		t.Fatalf("hits = %+v", hits)
	}
	start, end, ok := docsTextPosition("intro\nBisect\nmore bisect\n", docsPage{find: "Bisect", heading: true})
	if !ok || start != 6 || end != 12 {
		t.Fatalf("heading at %d-%d %v", start, end, ok)
	}
	start, _, ok = docsTextPosition("a fix, another fix", docsPage{find: "fix", nth: 1})
	if !ok || start != 15 {
		t.Fatalf("second match at %d %v", start, ok)
	}
}

// The dialog opens in the language of the settings, lists the numbered
// chapters and their sections, and searches them.
func TestDocumentationDialog(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.Language = "en"
	h.app.docsLanguage = "ja"
	h.app.openDocs()
	redraw()
	h.refresh()
	for _, text := range []string{"Documentation", "1. Highlights", "1.1 The history of just these lines", "2. Getting started"} {
		if !h.tester.HasText(text) {
			t.Fatalf("no %q in %q", text, h.texts())
		}
	}
	h.app.docsQuery = "worktree"
	redraw()
	h.refresh()
	if h.tester.HasText("2. Getting started") {
		t.Fatalf("the chapter list stayed during a search: %q", h.texts())
	}
	h.app.docsQuery = "no such thing at all"
	redraw()
	h.refresh()
	if !h.tester.HasText("No matching documentation") {
		t.Fatalf("no empty notice: %q", h.texts())
	}
}

// The compass opens the dialog; a chapter row shows the chapter and unfolds
// its sections, and a section row goes to it.
func TestDocumentationListIsClickable(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.Language = "en"
	settle := func() {
		for range 3 {
			redraw()
			h.refresh()
			h.tester.Advance(300 * time.Millisecond)
		}
	}
	click := func(label string) {
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("click %q: %v: %q", label, err, h.texts())
		}
		settle()
	}
	settle()
	click("Documentation")
	if !h.app.docsOpen {
		t.Fatal("the status bar button did not open the documentation")
	}
	click("2. Getting started")
	if h.app.docsPage.chapter != 1 || !h.tester.HasText("2.1 Open a repository") {
		t.Fatalf("page %+v: %q", h.app.docsPage, h.texts())
	}
	click("2.1 Open a repository")
	if !h.app.docsPage.heading || h.app.docsPage.find != "2.1 Open a repository" {
		t.Fatalf("page %+v", h.app.docsPage)
	}
	click("2. Getting started")
	if h.tester.HasText("2.1 Open a repository") {
		t.Fatalf("the chapter did not fold: %q", h.texts())
	}
}

// A repository jj reads opens its own guide; the switch reaches the other.
func TestDocumentationOpensTheGuideOfTheRepository(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = jjFakeSession{h.app.session}
	h.app.openDocs()
	for range 4 {
		h.refresh()
	}
	if h.app.docsGuide != docsJJ || !h.tester.HasText("1. Start here") || !h.tester.HasText(docsUpdated) {
		t.Fatalf("guide %d: %q", h.app.docsGuide, h.texts())
	}
	if err := h.tester.Click("Git"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		h.refresh()
	}
	if h.app.docsGuide != docsGit || !h.tester.HasText("1. Highlights") {
		t.Fatalf("guide %d: %q", h.app.docsGuide, h.texts())
	}
}

// A section of the chapter being read is scrolled to in the text on screen,
// which is not made again: that would flash the chapter's top.
func TestDocumentationKeepsTheTextWithinAChapter(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.Language = "en"
	h.app.openDocs()
	settle := func() {
		for range 6 {
			redraw()
			h.refresh()
			h.tester.Advance(300 * time.Millisecond)
		}
	}
	click := func(label string) {
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("click %q: %v: %q", label, err, h.texts())
		}
		settle()
	}
	top := func() int {
		view, ok := h.app.docsDocument.Rich().ScrollViewport()
		if !ok {
			t.Fatal("the text is not laid out")
		}
		return view.Anchor.Start
	}
	settle()
	first := h.app.docsDocument
	chapter := documentation(docsGit, "en")[0]
	section := docsSectionLabel("1", 5, chapter.sections[4])
	click(section)
	at := top()
	if h.app.docsDocument != first || at == 0 {
		t.Fatalf("section: same text %v, top %d", h.app.docsDocument == first, at)
	}
	// Its chapter's row goes back to the top of the same text.
	click("1. " + chapter.title)
	if h.app.docsDocument != first || top() != 0 {
		t.Fatalf("chapter: same text %v, top %d", h.app.docsDocument == first, top())
	}
	click("2. Getting started")
	if h.app.docsDocument == first {
		t.Fatal("another chapter kept the old text")
	}
}
