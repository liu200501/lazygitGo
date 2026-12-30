package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestBinaryFilesAreRecognisedByNameAndByLFSPointer(t *testing.T) {
	for _, name := range []string{"a/b.tar.xz", "x.PNG", "lib.so"} {
		if !binaryByName(name) {
			t.Fatalf("%s should be binary", name)
		}
	}
	for _, name := range []string{"main.go", "notes.txt", "Makefile", "x.svg"} {
		if binaryByName(name) {
			t.Fatalf("%s should be text", name)
		}
	}
	if !isLFSPointer([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:ab\nsize 1\n")) || isLFSPointer([]byte("hello")) {
		t.Fatal("LFS pointer detection")
	}
	if diffEditable(changeRow{file: repository.File{Path: "a.xz", Unstaged: true}}) {
		t.Fatal("a binary file should not offer diff editing")
	}
}
