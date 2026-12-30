//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"fmt"
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestFlitSearchSortMenu(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			h := menuTestApp(t)
			h.tester.SetDark(dark)
			h.app.pathCache = t.TempDir()
			useRealCodeWorkspace(t, h, map[string]string{"z.go": "prompt()\nprompt()", "a.go": "prompt()"})
			h.waitFor(t, "ready index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
			h.app.code.sidebar = codeSidebarSearch
			h.app.code.searchOrder = flit.ByPath
			h.app.code.searchQuery = "prompt"
			h.app.beginCodeSearch()
			h.waitFor(t, "results", func() bool { return !h.app.code.searchRunning && len(h.app.code.searchResults) == 3 })
			if h.app.code.searchResults[0].Path != "a.go" {
				t.Fatal("initial path order")
			}
			token := h.app.code.searchToken
			h.refresh()
			if err := h.tester.Click("Sort search results"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if err := h.tester.Click("Match count"); err != nil {
				t.Fatal(err)
			}
			h.waitFor(t, "match count", func() bool {
				return h.app.code.searchOrder == flit.ByMatches && !h.app.code.searchRunning && len(h.app.code.searchResults) == 3 && h.app.code.searchResults[0].Path == "z.go"
			})
			if token != h.app.code.searchToken {
				t.Fatal("sorting reran search")
			}
			h.app.resetCodeSearchIndex()
		})
	}
}
