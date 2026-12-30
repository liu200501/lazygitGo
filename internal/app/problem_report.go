package app

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// maxReportURL keeps the address under what GitHub and the systems take.
	maxReportURL = 6000
	// maxReportText is how much of an error, or of a crash log, is filled in.
	maxReportText = 1500
)

// openReportPage opens the browser. It is a seam for tests.
var openReportPage = func(address string) error { return mygo.Shell.OpenExternal(address) }

// problemReport is an issue about the app that the user has yet to look over.
type problemReport struct {
	// happened and doing are the user's to edit. quoted says that happened was
	// filled in from an error, whose signs are not Markdown.
	happened, doing string
	quoted          bool
	git             string
}

var (
	// reportKeyPattern finds access tokens by their own form, with no name beside
	// them that says what they are.
	reportKeyPattern = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{16,}|github_pat_\w{16,}|gl[a-z]{2,6}-[\w-]{16,}|xox[a-z]-[\w-]{10,}|sk-[\w-]{16,}|A(?:KIA|SIA)[A-Z0-9]{16}|ATBB\w{16,}|eyJ[\w-]{8,}\.[\w-]{8,}\.[\w-]*)`)
	reportPEMPattern = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`)
	reportURLPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s<>"']+`)
	// reportSSHPattern is an address as SSH takes it: git@host:owner/name.
	reportSSHPattern  = regexp.MustCompile(`[\w.+-]+@[\w.-]+:[^\s<>"']+`)
	reportMailPattern = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
)

// redactReport takes out what an issue, which everyone can read, must not hold:
// secrets, addresses, and the folders of the user and of the repository.
func (a *app) redactReport(text string) string {
	text = replaceFolder(text, a.snapshot.Root, "<repository>")
	text = replaceFolder(text, a.path, "<repository>")
	if home, err := os.UserHomeDir(); err == nil {
		text = replaceFolder(text, home, "~")
	}
	text = redactDiagnostics(text)
	text = reportPEMPattern.ReplaceAllString(text, "<key>")
	text = reportKeyPattern.ReplaceAllString(text, "<key>")
	text = reportURLPattern.ReplaceAllString(text, "<address>")
	text = reportSSHPattern.ReplaceAllString(text, "<address>")
	return reportMailPattern.ReplaceAllString(text, "<email>")
}

// replaceFolder replaces a folder however its slashes and, as Windows does not
// tell them apart, its letters are written.
func replaceFolder(text, folder, with string) string {
	folder = strings.TrimRight(filepath.ToSlash(strings.TrimSpace(folder)), "/")
	if len(folder) < 4 {
		return text // a drive or the root is in every path
	}
	parts := strings.Split(folder, "/")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	mode := ""
	if runtime.GOOS == "windows" {
		mode = "(?i)"
	}
	// A folder whose name only begins the same is another one.
	pattern, err := regexp.Compile(mode + strings.Join(parts, `[/\\]+`) + `([^\pL\pN_-]|$)`)
	if err != nil {
		return text
	}
	return pattern.ReplaceAllString(text, strings.ReplaceAll(with, "$", "$$")+"${1}")
}

// reportProblem shows a report of a failure to look over. Nothing leaves the
// computer before the user opens the page.
func (a *app) reportProblem(title, description string) {
	if a.confirm != nil {
		// The question on screen stays. The report must not be lost with the notice.
		a.notifyToast(appToast{
			kind: "warning", title: "Close the open dialog first", action: "Report a problem",
			onAction: func() { a.reportProblem(title, description) }, timeout: 14 * time.Second, keepTimeout: true,
		})
		return
	}
	text := strings.TrimSpace(a.redactReport(strings.TrimSpace(title) + "\n" + strings.TrimSpace(description)))
	report := &problemReport{happened: shorten(text, maxReportText), quoted: text != ""}
	empty := func() bool {
		return strings.TrimSpace(report.happened) == "" && strings.TrimSpace(report.doing) == ""
	}
	var dialog *confirmRequest
	field := func(label string, value *string, height float32, focus bool) {
		ui.Field(tr(label), func() {
			area := textArea(bindFunc(func() string { return *value }, func(text string) {
				*value = text
				dialog.disabled = empty()
			}))
			area.Label(tr(label)).Style(s.Width(s.Fill), s.MinHeight(height), s.MaxHeight(220))
			if focus {
				area.AutoFocus()
			}
		})
	}
	a.askConfirm(confirmRequest{
		title:   "Report a problem",
		message: "Look over the report and change what you like. Passwords, tokens, addresses and your folders were taken out where the app knew them.",
		detail:  "Your browser then opens GitHub with this filled in. It is posted only when you submit it there, and everyone can read it, so take out names of files, branches or projects you want to keep to yourself.",
		badges: []confirmBadge{
			{tr("Version"), currentAppVersion()},
			{tr("Operating system"), runtime.GOOS + "/" + runtime.GOARCH},
		},
		confirmLabel: "Open on GitHub",
		icon:         logIcon,
		multiline:    true,
		tall:         true,
		disabled:     empty(),
		settled:      true,
		fields: func() {
			field("What happened", &report.happened, 110, !report.quoted)
			field("What were you doing? (optional)", &report.doing, 60, report.quoted)
		},
	})
	dialog = a.confirm
	// The report is about the app, not the repository, so it is sent whatever
	// moved behind the dialog.
	dialog.run = func() { a.openReport(report) }
	go func() {
		defer a.recoverBackground()
		version := strings.TrimPrefix(toolVersion("git"), "git version ")
		a.update(func() {
			report.git = version
			dialog.badges = append(dialog.badges, confirmBadge{"Git", version})
		})
	}()
}

func (a *app) openReport(report *problemReport) {
	address, whole := report.address()
	if err := openReportPage(address); err != nil {
		a.copyReport(report, "The browser could not be opened", tr("The report was copied. Paste it into a new issue:")+"\n"+projectRepositoryURL+"/issues")
		return
	}
	if !whole {
		a.copyReport(report, "The report was too long for the page", tr("Its end was left out there. The whole text was copied, so you can paste it."))
	}
}

func (a *app) copyReport(report *problemReport, title, description string) {
	a.keyServices.WriteClipboard(report.text())
	a.notifyToast(appToast{kind: "warning", title: title, description: description, timeout: 20 * time.Second, keepTimeout: true})
}

// text is the report as one text, for pasting.
func (r *problemReport) text() string {
	text := strings.TrimSpace(r.happened)
	if doing := strings.TrimSpace(r.doing); doing != "" {
		text += "\n\n" + doing
	}
	return strings.TrimSpace(text + "\n\nlazygitGo " + currentAppVersion() + "\n" + r.system())
}

func (r *problemReport) system() string {
	text := "System: " + runtime.GOOS + "/" + runtime.GOARCH
	if r.git != "" {
		text += "\nGit: " + r.git
	}
	return text
}

// address is the page of a new issue with the bug form filled in, by the names
// its fields have in .github/ISSUE_TEMPLATE/1-bug.yml. whole is false when a
// part had to be left out.
func (r *problemReport) address() (address string, whole bool) {
	happened, doing := strings.TrimSpace(r.happened), strings.TrimSpace(r.doing)
	title := happened
	if title == "" {
		title = doing
	}
	title, _, _ = strings.Cut(title, "\n")
	system := map[string]string{"windows": "Windows", "darwin": "macOS"}[runtime.GOOS]
	if system == "" {
		system = "Linux"
	}
	build := func(happened, doing string) string {
		if r.quoted && happened != "" {
			// Four, as the text may hold three.
			happened = "````text\n" + happened + "\n````"
		}
		return projectRepositoryURL + "/issues/new?" + url.Values{
			"template": {"1-bug.yml"}, "title": {shorten(strings.TrimSpace(title), 100)}, "what": {happened}, "steps": {doing},
			"version": {currentAppVersion()}, "system": {system}, "more": {r.system()},
		}.Encode()
	}
	address = build(happened, doing)
	for whole = true; len(address) > maxReportURL && happened+doing != ""; address = build(happened, doing) {
		whole = false
		longer := &happened
		if len(doing) > len(happened) {
			longer = &doing
		}
		*longer = firstRunes(*longer, utf8.RuneCountInString(*longer)*9/10)
	}
	return address, whole
}

func firstRunes(text string, n int) string {
	for i := range text {
		if n == 0 {
			return text[:i]
		}
		n--
	}
	return text
}

// reportCrash fills in the start of the crash log, which says what failed.
func (a *app) reportCrash(path string) {
	text := ""
	if file, err := os.Open(path); err == nil {
		data, _ := io.ReadAll(io.LimitReader(file, 8*maxReportText))
		_ = file.Close()
		text = strings.ToValidUTF8(string(data), "")
	}
	a.reportProblem(tr("lazygitGo closed unexpectedly"), text)
}
