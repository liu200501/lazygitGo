package app

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// reportPages records the pages opened in place of a browser.
func reportPages(t *testing.T, err error) *[]string {
	t.Helper()
	pages, old := []string{}, openReportPage
	openReportPage = func(address string) error { pages = append(pages, address); return err }
	t.Cleanup(func() { openReportPage = old })
	return &pages
}

func reportForm(t *testing.T, address string) url.Values {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, projectRepositoryURL+"/issues/new?") {
		t.Fatalf("%v: %s", err, address)
	}
	return parsed.Query()
}

func TestUnexplainedFailureOffersAReport(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	pages := reportPages(t, nil)
	a.notifyError(errors.New("merge: something odd for me@example.com at https://git.corp.example/team/secret.git"))
	h.refresh()
	hostedShot(t, "report-notice", h.tester)
	if err := h.tester.Click("Report a problem"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	h.waitFor(t, "Git's version", func() bool { return a.confirm != nil && len(a.confirm.badges) == 3 })
	h.refresh()
	hostedShot(t, "report-dialog", h.tester)
	if len(*pages) != 0 {
		t.Fatal("a page was opened before the user agreed")
	}
	if !h.tester.HasText("Open on GitHub") {
		t.Fatalf("no dialog: %q", h.texts())
	}
	// Moving to another branch meanwhile does not make the button do nothing.
	a.snapshot.Branch = "elsewhere"
	if err := h.tester.Click("Open on GitHub"); err != nil {
		t.Fatal(err)
	}
	if len(*pages) != 1 || a.confirm != nil {
		t.Fatalf("opened %q", *pages)
	}
	form := reportForm(t, (*pages)[0])
	if form.Get("title") != "Git action failed" || form.Get("template") != "1-bug.yml" || form.Get("version") != currentAppVersion() ||
		form.Get("what") != "````text\nGit action failed\nmerge: something odd for <email> at <address>\n````" ||
		!strings.Contains(form.Get("more"), runtime.GOOS) || !strings.Contains(form.Get("more"), "Git: ") {
		t.Errorf("got %q", form)
	}
}

func TestReportFormHasTheFieldsItFills(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "ISSUE_TEMPLATE", "1-bug.yml"))
	if err != nil {
		t.Fatal(err)
	}
	address, _ := (&problemReport{happened: "x"}).address()
	form := reportForm(t, address)
	for name := range form {
		if name != "template" && name != "title" && !strings.Contains(string(data), "id: "+name+"\n") && !strings.Contains(string(data), "id: "+name+"\r\n") {
			t.Errorf("the form has no field %q", name)
		}
	}
	if !strings.Contains(string(data), "- "+form.Get("system")) {
		t.Errorf("the form does not know the system %q", form.Get("system"))
	}
}

func TestExplainedFailuresOfferNoReport(t *testing.T) {
	h := menuTestApp(t)
	h.app.notifyError(repository.ErrRemoteUnreachable)
	h.app.notify("success", "Done", "")
	h.refresh()
	if h.tester.HasText("Report a problem") {
		t.Errorf("shows %q", h.texts())
	}
}

func TestReportWaitsForTheOpenDialog(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.askConfirm(confirmRequest{title: "A question"})
	question := a.confirm
	a.reportProblem("It failed", "why")
	if toast := lastToast(t, a); a.confirm != question || toast.title != "Close the open dialog first" || toast.onAction == nil {
		t.Fatalf("got %+v", toast)
	}
	a.cancelConfirm()
	lastToast(t, a).onAction()
	if a.confirm == nil || a.confirm.title != "Report a problem" {
		t.Fatal("the report was lost")
	}
}

func TestReportWrittenByHandNeedsText(t *testing.T) {
	h := menuTestApp(t)
	pages := reportPages(t, errors.New("no browser"))
	h.app.reportProblem("", "")
	h.refresh()
	if !h.app.confirm.disabled {
		t.Error("an empty report can be opened")
	}
	h.tester.Type("The list jumps")
	h.refresh()
	if h.app.confirm.disabled {
		t.Fatal("a written report cannot be opened")
	}
	h.app.acceptConfirm()
	h.refresh()
	if len(*pages) != 1 || reportForm(t, (*pages)[0]).Get("what") != "The list jumps" {
		t.Errorf("opened %q", *pages)
	}
	if !h.tester.HasText("The browser could not be opened") || !strings.Contains(h.tester.Clipboard(), "The list jumps") {
		t.Errorf("shows %q, copied %q", h.texts(), h.tester.Clipboard())
	}
}

func TestReportLeavesPrivateThingsOut(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	a.snapshot.Root = filepath.Join(home, "work", "Hidden-Project")
	for text, want := range map[string]string{
		"open " + filepath.Join(a.snapshot.Root, "a.go"):                              "open <repository>" + string(filepath.Separator) + "a.go",
		"open " + filepath.ToSlash(a.snapshot.Root) + "/a.go":                         "open <repository>/a.go",
		"in '" + a.snapshot.Root + "'":                                                "in '<repository>'",
		"in " + a.snapshot.Root + "-two":                                              "in ~" + string(filepath.Separator) + filepath.Join("work", "Hidden-Project-two"),
		"used ghp_abcdefghijklmnopqrstuvwxyz0123456789 here":                          "used <key> here",
		"used glpat-abcdefghijklmnopqrst here":                                        "used <key> here",
		"fetch git@git.corp.example:team/app.git failed":                              "fetch <address> failed",
		"by Some One <some.one@corp.example>":                                         "by Some One <<email>>",
		"at https://me:hunter2@corp.example/x?token=abc now":                          "at <address> now",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----": "<key>",
		"error: branch 'main' at HEAD@{1}: not found":                                 "error: branch 'main' at HEAD@{1}: not found",
	} {
		if got := a.redactReport(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestLongReportStillOpens(t *testing.T) {
	h := menuTestApp(t)
	pages := reportPages(t, nil)
	report := &problemReport{happened: strings.Repeat("出错了", 1500), doing: strings.Repeat("步骤", 900)}
	h.app.openReport(report)
	h.refresh()
	if len((*pages)[0]) > maxReportURL || reportForm(t, (*pages)[0]).Get("steps") == "" {
		t.Errorf("%d bytes", len((*pages)[0]))
	}
	if !h.tester.HasText("The report was too long for the page") || !strings.Contains(h.tester.Clipboard(), report.doing) {
		t.Errorf("not told, or not copied: %q", h.texts())
	}
}

func TestCrashNoticeFillsInTheCrash(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "crash.log"), []byte("panic: boom"), 0o600); err != nil {
		t.Fatal(err)
	}
	useFaultLog(t, dir)
	s.tellOfCrash()
	redraw()
	tt.Frame()
	if err := tt.Click("Report a problem"); err != nil {
		t.Fatal(err)
	}
	a := s.activeApp()
	if a.confirm == nil {
		t.Fatal("no dialog")
	}
	pages := reportPages(t, nil)
	a.acceptConfirm()
	if len(*pages) != 1 || !strings.Contains(reportForm(t, (*pages)[0]).Get("what"), "panic: boom") {
		t.Errorf("opened %q", *pages)
	}
}

func TestReportOpensOverTheSettings(t *testing.T) {
	h := menuTestApp(t)
	pages := reportPages(t, nil)
	h.app.settingsUI.page = settingsPageAbout
	h.app.settingsUI.open = true
	h.refresh()
	hostedShot(t, "settings-about", h.tester)
	if err := h.tester.Click("Report a problem on GitHub"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Type("The settings are odd")
	h.refresh()
	hostedShot(t, "report-over-settings", h.tester)
	if err := h.tester.Click("Open on GitHub"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	if len(*pages) != 1 || reportForm(t, (*pages)[0]).Get("what") != "The settings are odd" {
		t.Errorf("opened %q", *pages)
	}
}
