package app

import (
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

func TestRequestCommitDaysKeepOrder(t *testing.T) {
	day := time.Date(2026, 3, 4, 12, 0, 0, 0, time.Local)
	days := requestCommitDays([]forge.ReviewCommit{
		{SHA: "a", AuthoredAt: day}, {SHA: "b", AuthoredAt: day.Add(-time.Hour)},
		{SHA: "c", AuthoredAt: day.AddDate(0, 0, -1)}, {SHA: "d"}, {SHA: "e"},
	})
	if len(days) != 3 || len(days[0].commits) != 2 || days[1].commits[0].SHA != "c" || len(days[2].commits) != 2 {
		t.Fatalf("days = %+v", days)
	}
}

// Every page of a request keeps the whole header: its branches and who asked.
func TestRequestHeaderStaysOnEveryTab(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	now := time.Now()
	cr.detail = &forge.Detail{
		HeadSHA: "abc",
		Commits: []forge.ReviewCommit{
			{SHA: "1111111122222222", Title: "fix(notes): polish the notes", Author: "octo", AuthoredAt: now},
			{SHA: "3333333344444444", Title: "add the notes", Author: "Sam Doe", AuthoredAt: now.Add(-time.Second)},
			{SHA: "5555555566666666", Title: "start", Author: "Sam Doe", AuthoredAt: now.AddDate(0, 0, -3)},
		},
		Files: []forge.ChangedFile{{Path: "notes.txt", Status: "modified", Patch: "@@ -1 +1 @@\n-a\n+b\n"}},
	}
	var top float32
	for tab, name := range []string{"overview", "commits", "changes"} {
		cr.tab = tab
		h.refresh()
		h.refresh()
		for _, want := range []string{"requested to merge", "into", "Ship it"} {
			if !h.tester.HasText(want) {
				t.Errorf("%s: the header lost %q: %q", name, want, h.texts())
			}
		}
		strip, ok := h.tester.Find("Commits")
		if !ok {
			t.Fatalf("%s: no tabs: %q", name, h.texts())
		}
		if tab == 0 {
			top = strip.Y
		} else if strip.Y != top {
			t.Errorf("%s: the tabs moved from %v to %v", name, top, strip.Y)
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "request-"+name, h.tester)
		}
		if name == "commits" {
			for _, want := range []string{"fix", "notes: polish the notes", "11111111", "Sam Doe"} {
				if !h.tester.HasText(want) {
					t.Errorf("commits: no %q: %q", want, h.texts())
				}
			}
			h.app.settings.HideCommitTypeTags = true
			h.refresh()
			if h.tester.HasText("notes: polish the notes") {
				t.Error("commits: the setting left the tag")
			}
			h.app.settings.HideCommitTypeTags = false
		}
	}
}
