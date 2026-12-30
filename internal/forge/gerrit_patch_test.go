package forge

import (
	"strings"
	"testing"
)

func TestGerritDiffHeaderParsesQuotedUnicodePaths(t *testing.T) {
	oldPath, newPath := gerritDiffHeaderPaths(`diff --git "a/old \346\226\207.go" "b/new \346\226\207.go"`)
	if oldPath != "old 文.go" || newPath != "new 文.go" {
		t.Fatalf("paths = %q, %q", oldPath, newPath)
	}
}

func TestGerritPatchRenameWithoutHunksKeepsCompletePaths(t *testing.T) {
	parts := splitGerritPatch(`From abc Mon Sep 17 00:00:00 2001
---
diff --git a/old name b/new name
similarity index 100%
rename from old name
rename to new name
` + "-- \n" + `2.39.2
`)
	part, ok := parts["new name"]
	if !ok || part.previousPath != "old name" || !strings.Contains(part.patch, "rename to new name") {
		t.Fatalf("part = %#v, all = %#v", part, parts)
	}
	if strings.Contains(part.patch, "-- \n2.39.2") {
		t.Fatal("mbox signature leaked into unified patch")
	}
}

func TestGerritPatchQuotedHeaderPaths(t *testing.T) {
	parts := splitGerritPatch(`diff --git "a/old \346\226\207.go" "b/new \346\226\207.go"
similarity index 100%
rename from old 文.go
rename to new 文.go
`)
	if _, ok := parts["new 文.go"]; !ok {
		t.Fatalf("parts = %#v", parts)
	}
}
