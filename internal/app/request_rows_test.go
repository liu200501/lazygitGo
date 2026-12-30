package app

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

func TestRequestVerdictIsOnlyWhatReviewersSaid(t *testing.T) {
	for _, test := range []struct {
		item forge.ChangeRequest
		want string
	}{
		{forge.ChangeRequest{Provider: forge.GitHub, State: forge.StateOpen, ReviewDecision: "Approved"}, "Approved"},
		{forge.ChangeRequest{Provider: forge.GitHub, State: forge.StateOpen, ReviewDecision: "Changes requested"}, "Changes requested"},
		{forge.ChangeRequest{Provider: forge.GitHub, State: forge.StateOpen, ReviewDecision: "Review required"}, ""},
		{forge.ChangeRequest{Provider: forge.GitHub, State: forge.StateMerged, ReviewDecision: "Approved"}, ""},
		{forge.ChangeRequest{Provider: forge.GitLab, State: forge.StateOpen, ReviewDecision: "Mergeable"}, ""},
		{forge.ChangeRequest{Provider: forge.GitLab, State: forge.StateOpen, ReviewDecision: "Not approved"}, ""},
		{forge.ChangeRequest{Provider: forge.GitLab, State: forge.StateOpen, ReviewDecision: "Requested changes"}, "Changes requested"},
		{forge.ChangeRequest{Provider: forge.Gerrit, State: forge.StateOpen, ReviewDecision: "Code-Review +2"}, "Code-Review +2"},
	} {
		if got, _ := requestVerdict(test.item); got != test.want {
			t.Errorf("%s %s %q = %q, want %q", test.item.Provider, test.item.State, test.item.ReviewDecision, got, test.want)
		}
	}
}

func TestRequestRowSaysTheTargetOnlyWhenUnusual(t *testing.T) {
	h, _ := actionTestApp(t)
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	page := func(n string) string { return "https://github.com/octo/project/pull/" + n }
	day := 24 * time.Hour
	blue := map[string]forge.LabelStyle{"bug": {Color: "#d73a4a"}, "platform: windows": {Color: "#0e8a16"}}
	h.app.changeRequests.items = []forge.ChangeRequest{
		{Provider: forge.GitHub, Number: 10, URL: page("10"), State: forge.StateMerged, Title: "feat: open folders via window drag-and-drop and macOS Dock icon", Author: "aoyamashou", SourceBranch: "feat/macos-folder-drop", TargetBranch: "main", EndedAt: ago(15 * day)},
		{Provider: forge.GitHub, Number: 21, URL: page("21"), State: forge.StateOpen, Title: "Backport the SSH fix", Author: "chaud", SourceBranch: "fix/ssh", TargetBranch: "release/1.51", CreatedAt: ago(90 * day), UpdatedAt: ago(2 * time.Hour), ReviewDecision: "Approved"},
		{Provider: forge.GitHub, Number: 15, State: forge.StateOpen, Draft: true, Title: "Draft: Add jj support", Author: "sascha-andres", SourceBranch: "add-jj-support", TargetBranch: "main", UpdatedAt: ago(12 * day)},
		{Provider: forge.GitHub, Number: 12, URL: page("12"), State: forge.StateOpen, Title: "Reduce Windows idle memory and stop unfocused Git polling", Author: "chaud", SourceBranch: "perf/windows-idle-and-repository-watches", TargetBranch: "main", UpdatedAt: ago(13 * day), ReviewDecision: "Changes requested", Labels: []string{"bug", "platform: windows"}, LabelStyles: blue},
		{Provider: forge.GitHub, Number: 11, URL: page("11"), State: forge.StateClosed, Title: "Fix/ssh profile default folder", Author: "a-person-with-a-remarkably-long-name", SourceBranch: "fix/ssh-profile-default-folder", TargetBranch: "release/a-remarkably-long-release-branch", EndedAt: ago(15 * day)},
	}
	opened := ""
	h.app.openExternalURL = func(address string) { opened = address }
	h.refresh()
	for _, want := range []string{"release/1.51", "Approved", "Changes requested", "Add jj support", "fix/ssh", "· opened 3 months ago", "· merged 15 days ago", "· updated 12 days ago"} {
		if !h.tester.HasText(want) {
			t.Errorf("no %q in the list: %q", want, h.texts())
		}
	}
	if err := h.tester.Click("#21"); err != nil || opened != page("21") {
		t.Errorf("the number opened %q: %v", opened, err)
	}
	for _, theme := range []string{"", "GitHub Light", "Windows 98"} {
		if theme == "Windows 98" {
			h.app.settings.AvatarSize = maxAvatarSize
		}
		rowShot(t, h, theme, "requests")
	}
}

func rowShot(t *testing.T, h *harness, theme, name string) {
	t.Helper()
	shots := os.Getenv("MYGO_SHOTS")
	if shots == "" {
		return
	}
	if theme != "" {
		h.app.settings.Theme = theme
		h.app.applyBufferFonts()
	}
	h.refresh()
	h.tester.MoveTo(ui.Point{X: 1, Y: 1})
	h.refresh()
	saveScreenshot(t, shots, name+"-"+theme, h.tester)
}

// One moment reads the same whatever zone the server wrote it in, and shows in
// the reader's own.
func TestHostingTimesKeepTheirMoment(t *testing.T) {
	// Every time.Now reads time.Local, also in what other tests left running, so
	// each of the reader's zones has a process of its own.
	if os.Getenv("LAZYGITGO_TEST_READER_ZONE") == "" {
		for _, zone := range []string{"UTC", "America/Phoenix", "Asia/Tokyo", "Asia/Kolkata"} {
			command := exec.Command(os.Args[0], "-test.run=^TestHostingTimesKeepTheirMoment$")
			command.Env = append(os.Environ(), "TZ="+zone, "LAZYGITGO_TEST_READER_ZONE="+zone)
			if out, err := command.CombinedOutput(); err != nil {
				t.Errorf("read in %s: %v\n%s", zone, err, out)
			}
		}
		return
	}
	made := time.Now().Add(-3*time.Hour - time.Minute).Truncate(time.Second)
	for _, server := range []*time.Location{time.UTC, time.FixedZone("", 8*3600), time.FixedZone("", -11*3600)} {
		sent, err := time.Parse(time.RFC3339Nano, made.In(server).Format(time.RFC3339Nano))
		if err != nil {
			t.Fatal(err)
		}
		item := forge.ChangeRequest{State: forge.StateOpen, CreatedAt: sent, UpdatedAt: time.Now()}
		if got := requestAge(item); got != "opened 3 hours ago" {
			t.Errorf("%v: %q", server, got)
		}
		if got, want := requestTime(sent), made.In(time.Local).Format("2006-01-02 15:04"); got != want {
			t.Errorf("%v: %q, want %q", server, got, want)
		}
	}
}

func TestAgeNamesWhatItCountsFrom(t *testing.T) {
	ago := func(days int) time.Time { return time.Now().AddDate(0, 0, -days) }
	for want, item := range map[string]forge.ChangeRequest{
		"opened 20 days ago": {State: forge.StateOpen, CreatedAt: ago(20), UpdatedAt: ago(1)},
		"merged 5 days ago":  {State: forge.StateMerged, CreatedAt: ago(20), EndedAt: ago(5), UpdatedAt: ago(1)},
		"closed 5 days ago":  {State: forge.StateClosed, CreatedAt: ago(20), EndedAt: ago(5), UpdatedAt: ago(1)},
		"updated 1 day ago":  {State: forge.StateMerged, CreatedAt: ago(20), UpdatedAt: ago(1)},
		"":                   {State: forge.StateOpen},
	} {
		if got := requestAge(item); got != want {
			t.Errorf("%+v = %q, want %q", item, got, want)
		}
	}
}
