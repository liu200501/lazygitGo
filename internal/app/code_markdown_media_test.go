package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarkdownMediaFile(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	base := filepath.Join(root, "docs")
	for _, name := range []string{
		filepath.Join(base, "clip.mp4"), filepath.Join(base, "a song.M4A"), filepath.Join(root, "top.webm"),
		filepath.Join(base, "list.m3u8"), filepath.Join(base, "note.txt"), filepath.Join(outside, "secret.mp4"),
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	linked := os.Symlink(filepath.Join(outside, "secret.mp4"), filepath.Join(base, "linked.mp4")) == nil
	for _, c := range []struct {
		root, link string
		sound, ok  bool
	}{
		{root, "clip.mp4", false, true},
		{root, "clip.mp4?v=1#t=2", false, true},
		{root, "a%20song.M4A", true, true},
		{root, "../top.webm", false, true},
		{"", "clip.mp4", false, true},
		{"", "../top.webm", false, false},
		{root, "list.m3u8", false, false},
		{root, "note.txt", false, false},
		{root, "missing.mp4", false, false},
		{root, "https://example.com/clip.mp4", false, false},
		{root, "file:clip.mp4", false, false},
		{root, "//host/share/clip.mp4", false, false},
		{root, filepath.Join(base, "clip.mp4"), false, false},
		{root, "../../" + filepath.Base(outside) + "/secret.mp4", false, false},
	} {
		_, sound, ok := markdownMediaFile(base, c.root, c.link)
		if ok != c.ok || sound != c.sound {
			t.Errorf("%q under %q: sound %v ok %v", c.link, c.root, sound, ok)
		}
	}
	if linked {
		if name, _, ok := markdownMediaFile(base, root, "linked.mp4"); ok {
			t.Errorf("a link out of the repository plays %s", name)
		}
	}
	if _, _, ok := markdownMediaFile("", root, "clip.mp4"); ok {
		t.Error("a document without a folder plays a file")
	}
}
