package forge

import (
	"context"
	"testing"
)

// A label's own color comes with the listing, however the host writes it, and
// a listing that gives names alone still has its labels.
func TestListingLabelColors(t *testing.T) {
	for _, c := range []struct{ tool, out, color string }{
		{"gh", `[{"number":1,"title":"a","state":"OPEN","labels":[{"id":"LA_kwDOABCD","name":"bug","color":"d73a4a"}]}]`, "#d73a4a"},
		{"glab", `[{"iid":1,"title":"a","state":"opened","labels":[{"name":"bug","color":"#d73a4a","text_color":"#FFFFFF"}]}]`, "#d73a4a"},
		{"glab", `[{"iid":1,"title":"a","state":"opened","labels":["bug"]}]`, ""},
	} {
		items, err := NewCLIClient(&fakeRunner{tool: c.tool, out: c.out}).List(context.Background(), 30)
		if err != nil || len(items) != 1 || len(items[0].Labels) != 1 || items[0].Labels[0] != "bug" {
			t.Fatalf("%s %s: %+v, %v", c.tool, c.out, items, err)
		}
		if got := items[0].LabelStyles["bug"].Color; got != c.color {
			t.Errorf("%s %s: color %q, want %q", c.tool, c.out, got, c.color)
		}
	}
}
