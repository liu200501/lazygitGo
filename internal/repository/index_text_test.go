package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The index text is what an edit is compared with: the staged version, not the
// committed one nor the working tree's, with checkout line endings.
func TestIndexText(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root, session := mergeMethodFixture(t)
	reader := any(session).(IndexTextSession)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commitFileForTest(t, root, "my notes.txt", "committed\n", "notes")
	write("my notes.txt", "staged\n")
	runGit(t, root, "add", "my notes.txt")
	write("my notes.txt", "working\n")
	if text, err := reader.IndexText(ctx, "my notes.txt"); err != nil || text != "staged\n" {
		t.Fatalf("IndexText = %q, %v", text, err)
	}

	write(".gitattributes", "*.txt text eol=crlf\n")
	if text, err := reader.IndexText(ctx, "my notes.txt"); err != nil || text != "staged\r\n" {
		t.Fatalf("with CRLF checkout, IndexText = %q, %v", text, err)
	}
	if _, err := reader.IndexText(ctx, "missing.txt"); err == nil {
		t.Fatal("a file the index does not hold was read")
	}
}
