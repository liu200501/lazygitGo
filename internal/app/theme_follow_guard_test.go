package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The look of a theme reaches every surface only if surfaces ask for it through
// the shared constructors. These scans keep a new one from going round them,
// which is how rounded corners and plain frames kept turning up on themes that
// have neither.
func TestSurfacesAskForTheThemeThroughTheSharedConstructors(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	type rule struct {
		name    string
		pattern *regexp.Regexp
		allow   map[string]bool
		why     string
	}
	rules := []rule{
		{"bare text field", regexp.MustCompile(`\bui\.(TextInput|SearchField|TextArea)\(`), map[string]bool{"field_chrome.go": true},
			"make it with textInput, searchField or textArea so it takes the theme's sunken edge"},
		{"bare drop-down", regexp.MustCompile(`\bui\.Select\(`), map[string]bool{"field_chrome.go": true},
			"make it with selectField so it takes the theme's sunken edge"},
		{"fixed corner radius", regexp.MustCompile(`\bst?\.Radius\([1-9][0-9.]*\)`), map[string]bool{},
			"use cornerRadius(n), which is sharp on a theme with no radius"},
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, r := range rules {
				if r.pattern.MatchString(line) && !r.allow[file] {
					t.Errorf("%s:%d: %s: %s\n\t%s", file, number+1, r.name, r.why, strings.TrimSpace(line))
				}
			}
		}
	}
}
