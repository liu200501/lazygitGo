package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestMDXFilesAreMarkdown(t *testing.T) {
	for name, mdx := range map[string]bool{"a.mdx": true, "docs/B.MDX": true, "a.md": false} {
		if !isMarkdownDocument(name) || isMDXDocument(name) != mdx {
			t.Errorf("%q: markdown %v, MDX %v", name, isMarkdownDocument(name), isMDXDocument(name))
		}
	}
	if isMarkdownDocument("a.tsx") {
		t.Error("a.tsx is not Markdown")
	}
}

// The preview of an MDX file shows the Markdown between components, and keeps
// its statements as source.
func TestCodeMarkdownPreviewReadsMDX(t *testing.T) {
	const file = "import X from './x'\n\n<Callout>\n  ## Inside\n</Callout>\n"
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"page.mdx": file})
	document := openRealCodeDocument(t, h, "page.mdx")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.refresh()
	if document.markdown == nil {
		t.Fatal("no preview of an .mdx file")
	}
	var heading, source bool
	for _, p := range document.markdown.doc.Rich().Text().Paragraphs() {
		heading = heading || p.Style.Heading == 2
		source = source || p.Style.Verbatim == richtext.MDXSource && strings.HasPrefix(p.Runs[0].Text, "import")
	}
	if !heading || !source {
		t.Fatalf("heading %v, source %v: %q", heading, source, document.markdown.doc.Rich().Text().String())
	}
	if document.state.Buffer.Modified() || document.state.Buffer.String() != file {
		t.Fatalf("showing the preview changed the file: %q", document.state.Buffer.String())
	}
}
