package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A confirming button is a short verb. A few specific operations keep their
// full wording because it is the warning.
var longConfirmLabels = map[string]bool{
	"Pull (rebase)": true, "Pull (rebase) & Push": true, "Rewrite history": true,
	"Send as unstaged changes": true, "Enter password again": true, "Save and reload": true,
	"Release notes and downloads": true, "Delete remote tag": true, "Create and checkout": true,
	"Back to repositories": true, "Run with sudo": true, "New SSH profile": true, "Create remote entry": true, "Clone and open": true,
}

func TestConfirmButtonLabelsAreShort(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	pattern := regexp.MustCompile(`(?:navPrimaryButton|confirmButton|dangerButton|framedConfirm)\(tr\("([^"]+)"\)`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			label := match[1]
			if longConfirmLabels[label] || len(strings.Fields(label)) <= 2 {
				continue
			}
			t.Errorf("%s: confirming button %q is longer than two words", file, label)
		}
	}
}
