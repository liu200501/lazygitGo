package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestListSearchFieldKeepsClearInsideInputAndOmitsStepButtons(t *testing.T) {
	previousLanguage := currentLanguage
	currentLanguage = "en"
	t.Cleanup(func() { currentLanguage = previousLanguage })

	query := "release"
	changes := 0
	var handle ui.Element
	tt := ui.NewTester(func() {
		listSearchField(&handle, &query,
			"Search repository tags", "Filter by tag name or message",
			func() (int, int) { return 1, 2 }, func() { changes++ })
	}, 420, 80)
	t.Cleanup(tt.Close)

	field, found := tt.Find("Search repository tags")
	if !found {
		t.Fatal("search field was not built")
	}
	clear, found := tt.Find("Clear")
	if !found {
		t.Fatal("non-empty search has no in-field clear action")
	}
	if clear.X < field.X || clear.Y < field.Y || clear.X+clear.W > field.X+field.W || clear.Y+clear.H > field.Y+field.H {
		t.Fatalf("clear action %#v is outside search field %#v", clear, field)
	}
	if _, found := tt.Find("Search repository tags: previous result"); found {
		t.Fatal("search field still shows the previous-result button")
	}
	if _, found := tt.Find("Search repository tags: next result"); found {
		t.Fatal("search field still shows the next-result button")
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	if query != "" || changes == 0 {
		t.Fatalf("clear left query %q after %d change callbacks", query, changes)
	}
	requireClean(t, tt)
}
