package app

import (
	"path/filepath"
	"testing"
)

// A file of the repository has no diskPath, yet its relative links are found
// from its folder under the root.
func TestMarkdownBaseOfARepositoryFile(t *testing.T) {
	root := t.TempDir()
	a := &app{}
	a.snapshot.Root = root
	if got, want := a.markdownBase(&codeDocument{path: "docs/README.md"}), filepath.Join(root, "docs"); got != want {
		t.Fatalf("base = %q, want %q", got, want)
	}
	if got, want := a.markdownBase(&codeDocument{path: "README.md"}), root; got != want {
		t.Fatalf("root file base = %q, want %q", got, want)
	}
	if got := a.markdownBase(&codeDocument{path: "README.md", diskPath: "/x/y/README.md"}); got != filepath.FromSlash("/x/y") {
		t.Fatalf("diskPath base = %q", got)
	}
	if got := a.markdownBase(&codeDocument{path: "README.md", blameRevision: "abc"}); got != "" {
		t.Fatalf("a revision has base %q", got)
	}
}

func TestMarkdownWithoutNewEmpties(t *testing.T) {
	for _, c := range []struct{ name, before, after, want string }{
		{"a picture leaves an empty paragraph below it", "# T\n\nText.\n", "# T\n\nText.\n\n![a](a.png)\n\n<p></p>\n", "# T\n\nText.\n\n![a](a.png)\n"},
		{"several of them", "A\n", "A\n\n<p></p>\n\n<p></p>", "A\n"},
		{"between a heading and the next block", "## H\n\n## Next\n", "## H\n\n![a](a.png)\n\n![a](a.png)\n\n<p></p>\n\n## Next\n", "## H\n\n![a](a.png)\n\n![a](a.png)\n\n## Next\n"},
		{"Enter in the middle of the text", "A\n\nB\n", "A\n\n<p></p>\n\nB\n", "A\n\nB\n"},
		{"the file's own at the end stay", "A\n\n<p></p>\n", "A\n\nB\n\n<p></p>\n", "A\n\nB\n\n<p></p>\n"},
		{"the file's own in the middle stay", "A\n\n<p></p>\n\nB\n", "A\n\n<p></p>\n\nB!\n", "A\n\n<p></p>\n\nB!\n"},
		{"and in front of a block below the edit", "A\n\nB\n\n<p></p>\n\nC\n", "A!\n\nB\n\n<p></p>\n\nC\n", "A!\n\nB\n\n<p></p>\n\nC\n"},
		{"only the new one goes", "A\n\n<p></p>\n", "A\n\n<p></p>\n\n<p></p>\n", "A\n\n<p></p>\n"},
		{"no final newline in the file", "A", "A\n\n<p></p>", "A"},
		{"nothing to take out", "A\n", "A\n\nB\n", "A\n\nB\n"},
	} {
		if got := markdownWithoutNewEmpties(c.before, c.after); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestMarkdownWithoutNewEdgeSpaces(t *testing.T) {
	for _, c := range []struct{ name, before, after, want string }{
		{"a space typed at the end of a paragraph", "A\n", "A&#32;\n", "A\n"},
		{"after a mark", "A ~~b~~\n", "A ~~b~~&#32;\n", "A ~~b~~\n"},
		{"a tab and spaces", "A\n", "A&#9;&#32;\n\nB&#32;", "A\n\nB"},
		{"in the middle of a line stays", "A\n", "A &#32;b\n", "A &#32;b\n"},
		{"the file's own stay", "A&#32;\n", "A&#32;\n\nB&#32;\n", "A&#32;\n\nB&#32;\n"},
		{"nothing to take out", "A\n", "A\n\nB\n", "A\n\nB\n"},
	} {
		if got := markdownWithoutNewEdgeSpaces(c.before, c.after); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
