package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestJJMetadataIsNotWorkspaceContent(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".jj/repo/config.toml", "nested/.JJ/store/objects"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
		if validCodeManagedPath(name) || !flit.DirectoryExcluded(name, nil) {
			t.Errorf("metadata exposed: %s", name)
		}
	}
	if _, ok := cleanCodeEntryName(".jj"); ok {
		t.Error("accepted a metadata directory")
	}
	if !validCodeManagedPath(".jjignore") {
		t.Error("rejected ordinary file")
	}
	found, err := scanPlainCodeFolder(root, 100)
	if err != nil || len(found.Paths) != 0 {
		t.Fatalf("plain workspace includes metadata: %v, %v", found.Paths, err)
	}
}
