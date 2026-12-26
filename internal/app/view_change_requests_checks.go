package app

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The Checks tab of a request: what CI said of its last commit, the log of
// each check, and running them again. What a host cannot do is not offered, and
// its checks open in the browser.

// checkLogUIState is the dialog that shows the log of one check.
type checkLogUIState struct {
	open    bool
	loading bool
	token   uint64
	check   forge.Check
	log     forge.CheckLogText
	view    *editor.State
	// problem says why there is no log to show, in the app's words; reason is
	// the server's, where it gave one.
	problem, reason string
	// at is the error last gone to, an index into log.Errors.
	at int
}

// rerunRereadPauses let the server take in a rerun before its checks are read
// again. A test makes them short.
var rerunRereadPauses = []time.Duration{3 * time.Second, 8 * time.Second}

func checkRank(check forge.Check) int {
	switch {
	case check.Status != "completed":
		return 1
	case check.Failed():
		return 0
	case check.Conclusion == "success":
		return 3
	}
	return 2
}

func checkLabel(check forge.Check) string {
	switch check.Status {
	case "completed":
	case "in_progress":
		return tr("running")
	default:
		return tr("queued")
	}
	switch check.Conclusion {
	case "success":
		return tr("passed")
	case "failure", "startup_failure":
		return tr("failed")
	case "allowed_failure":
		return tr("failed, allowed")
	case "cancelled":
		return tr("cancelled")
	case "skipped":
		return tr("skipped")
	case "timed_out":
		return tr("timed out")
	case "manual":
		return tr("started by hand")
	case "action_required":
		return tr("needs action")
	}
	return strings.ReplaceAll(check.Conclusion, "_", " ")
}

// canRerunChecks says the account may run a request's checks again. Bitbucket
// does not tell; there the forge offers it to a signed-in account only.
func (a *app) canRerunChecks(item forge.ChangeRequest) bool {
	cr := &a.changeRequests
	if !a.canWriteToHost() || cr.readOnlyReason() != "" {
		return false
	}
	return item.Provider == forge.Bitbucket || cr.standing != nil && cr.standing.CanRerun
}

// changeRequestChecks lists the CI runs of the head commit, worst first.
func (a *app) changeRequestChecks(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	item, _ := a.selectedChangeRequest()
	checks := slices.Clone(detail.Checks)
	sort.SliceStable(checks, func(i, j int) bool { return checkRank(checks[i]) < checkRank(checks[j]) })
	failed, running := 0, 0
	for _, check := range checks {
		switch checkRank(check) {
		case 0:
			failed++
		case 1:
			running++
		}
	}
	summary := trf("%d checks", len(checks))
	switch {
	case failed > 0:
		summary = trf("%d failing, %d total", failed, len(checks))
	case running > 0:
		summary = trf("%d running, %d total", running, len(checks))
	}
	allowed := liveBool(func() bool { return a.canRerunChecks(item) })
	busy := func() bool { return a.changeRequests.rerunBusy }
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(28)).Children(func() {
		ui.Text(summary).Style(muted, s.Grow(1), s.MinWidth(0))
		ui.Show(allowed, func() {
			failedOnly := forge.CanRerunFailed(checks)
			if forge.CanRerunAll(checks) {
				iconTextButtonState("Re-run all", "Run every check again", refreshIcon, !failedOnly && failed > 0, busy, func() {
					a.confirmRerun(item, checks, forge.CheckRerunAll)
				})
			}
			if failedOnly {
				iconTextButtonState("Re-run failed", "Run only the checks that failed again", refreshIcon, true, busy, func() {
					a.confirmRerun(item, checks, forge.CheckRerunFailed)
				})
			}
		})
	})
	for _, check := range checks {
		a.changeRequestCheck(item, check, allowed, busy)
	}
}

func (a *app) changeRequestCheck(item forge.ChangeRequest, check forge.Check, allowed, busy func() bool) {
	muted := s.TextColor(s.Palette.TextMuted)
	color := s.Palette.TextMuted
	switch checkRank(check) {
	case 0:
		color = s.Palette.Danger
	case 1:
		color = s.Palette.Warning
	case 3:
		color = s.Palette.Success
	}
	content := func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(check.Name).Style(s.SingleLine(true)).Tooltip(check.Name)
			if sub := strings.TrimSpace(check.Summary); sub != "" {
				ui.Text(sub).Style(muted, smallText(1), s.SingleLine(true)).Tooltip(sub)
			} else if check.App != "" {
				ui.Text(check.App).Style(muted, smallText(1), s.SingleLine(true))
			}
		})
		pill(checkLabel(check), color, nil)
	}
	rerun := check.Can(forge.CheckRerun)
	if !check.Can(forge.CheckLog) && !rerun {
		a.requestLinkCard("Open check in browser", check.URL, 7, func() {
			content()
			if check.URL != "" {
				ui.Icon(externalLinkIcon).Style(s.FontSize(12), muted)
			}
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Padding(0, 6, 0, 0), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		open, tooltip := func() { a.openCheckLog(check) }, "Show the log"
		if !check.Can(forge.CheckLog) {
			open, tooltip = func() { a.openCheckPage(check) }, "Open check in browser"
		}
		row := navButtonBase().Label(check.Name).Tooltip(tr(tooltip)).OnClick(handler(open)).
			Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Padding(7, 10), s.Hover(s.Background(s.Palette.SurfaceHover)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		row.Children(content)
		if check.Can(forge.CheckLog) {
			flatIconButton("View log", "Show the log", logIcon, 13, 4, nil, func() { a.openCheckLog(check) })
		}
		if rerun {
			ui.Show(allowed, func() {
				flatIconButton("Re-run this check", "Re-run this check", refreshIcon, 13, 4, busy, func() {
					a.confirmRerun(item, []forge.Check{check}, forge.CheckRerun)
				})
			})
		}
		if check.URL != "" {
			flatIconButton("Open check in browser", "Open check in browser", externalLinkIcon, 13, 4, nil, func() { a.openCheckPage(check) })
		}
	})
}

func (a *app) openCheckPage(check forge.Check) {
	if check.URL != "" && a.openExternalURL != nil {
		a.openExternalURL(check.URL)
	}
}

// --- running again ---

func (a *app) confirmRerun(item forge.ChangeRequest, checks []forge.Check, action forge.CheckActions) {
	request := confirmRequest{
		title: "Re-run all checks", confirmLabel: "Re-run", icon: refreshIcon,
		message: requestNumberText(item) + " " + item.Title,
		detail:  "Every check runs again. This uses the project's CI minutes.",
		run:     func() { a.rerunChecks(item, checks, action) },
	}
	switch action {
	case forge.CheckRerun:
		request.title, request.message = "Re-run this check", checks[0].Name
		request.detail = "This uses the project's CI minutes."
	case forge.CheckRerunFailed:
		request.title = "Re-run failed checks"
		request.detail = "Only the checks that failed run again. This uses the project's CI minutes."
	}
	a.askConfirm(request)
}

func (a *app) rerunChecks(item forge.ChangeRequest, checks []forge.Check, action forge.CheckActions) {
	cr := &a.changeRequests
	runner, ok := a.session.(forgeCommandSession)
	if !ok || cr.rerunBusy || !a.canRerunChecks(item) {
		return
	}
	ci, ok := forge.NewCLIClient(runner).(forge.CheckRunner)
	if !ok {
		return
	}
	cr.rerunBusy = true
	key, generation, ctx := changeRequestKey(item), a.generation, a.changeRequestWorkContext()
	token := cr.token
	// shown says the request is still the one on screen.
	shown := func() (forge.ChangeRequest, bool) {
		selected, ok := a.selectedChangeRequest()
		return selected, ok && generation == a.generation && changeRequestKey(selected) == key && a.changeRequests.detail != nil
	}
	go func() {
		defer a.recoverBackground()
		writing, cancel := hostingWriteContext(ctx, 0)
		defer cancel()
		err := ci.RerunChecks(writing, item, checks, action)
		a.updateChanged(func() bool {
			if generation != a.generation || ctx.Err() != nil {
				return a.notifyLeftWrite("The checks were not all re-run", requestNumberText(item)+" "+item.Title, err)
			}
			a.changeRequests.rerunBusy = false
			switch {
			case errors.Is(err, forge.ErrNoCheckRerun):
				a.notifyTranslated("info", "These checks cannot be re-run from here", "Open the check in the browser to run it again there.")
			case err != nil:
				a.notify("warning", "The checks were not all re-run", safeError(err))
			default:
				a.notify("success", "The checks are running again", requestNumberText(item)+" "+item.Title)
			}
			// They are waiting until the server says more, and cannot be
			// started twice.
			if selected, ok := shown(); ok && err == nil {
				detail := *a.changeRequests.detail
				detail.Checks = queuedAgain(detail.Checks, checks, action)
				a.changeRequests.detail = &detail
				a.cacheRequestDetail(selected, detail)
			}
			return true
		})
		if errors.Is(err, forge.ErrNoCheckRerun) {
			return
		}
		for _, pause := range rerunRereadPauses {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
			a.updateChanged(func() bool {
				selected, ok := shown()
				if !ok || token != a.changeRequests.token || a.changeRequests.mutationBusy || a.changeRequests.detailLoading || a.changeRequests.detailRereading {
					return false
				}
				a.changeRequests.quiet = true
				a.loadChangeRequestDetail(selected, true)
				return true
			})
		}
	}()
}

// queuedAgain is the checks once those asked for have been started again.
func queuedAgain(all, chosen []forge.Check, action forge.CheckActions) []forge.Check {
	result := slices.Clone(all)
	for i, check := range result {
		again := slices.ContainsFunc(chosen, func(c forge.Check) bool {
			switch action {
			case forge.CheckRerunAll:
				return c.Can(forge.CheckRerunAll) && c.Run == check.Run
			case forge.CheckRerunFailed:
				return c == check && c.Failed() && (c.Can(forge.CheckRerunFailed) || c.Can(forge.CheckRerun))
			}
			return c == check
		})
		if again {
			result[i].Status, result[i].Conclusion, result[i].Actions = "queued", "", 0
		}
	}
	return result
}

// --- the log ---

func (a *app) openCheckLog(check forge.Check) {
	a.changeRequests.checkLog.open = true
	a.changeRequests.checkLog.check = check
	a.changeRequests.checkLog.view = nil
	a.readCheckLog()
}

func (a *app) closeCheckLog() {
	a.changeRequests.checkLog = checkLogUIState{token: a.changeRequests.checkLog.token + 1}
}

func (a *app) readCheckLog() {
	st := &a.changeRequests.checkLog
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	ci, ok := forge.NewCLIClient(runner).(forge.CheckRunner)
	if !ok {
		return
	}
	st.token++
	st.loading, st.problem, st.reason = true, "", ""
	token, check, ctx := st.token, st.check, a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		raw, err := ci.CheckLog(ctx, check)
		var log forge.CheckLogText
		if err == nil {
			log = forge.ParseCheckLog(raw)
		}
		a.updateChanged(func() bool {
			st := &a.changeRequests.checkLog
			if token != st.token || !st.open {
				return false
			}
			st.loading = false
			if err != nil {
				st.view = nil
				st.problem, st.reason = checkLogProblem(err)
				return true
			}
			a.showCheckLog(log)
			return true
		})
	}()
}

// checkLogProblem says in the app's words why there is no log to show.
func checkLogProblem(err error) (problem, reason string) {
	switch {
	case errors.Is(err, forge.ErrNoCheckLog):
		return "The server has no log of this check. It may have been deleted, or not be written yet.", ""
	case errors.Is(err, forge.ErrCheckLogTooLarge):
		return "This log is too large to show here.", ""
	}
	return "The log could not be read.", safeError(err)
}

func (a *app) showCheckLog(log forge.CheckLogText) {
	st := &a.changeRequests.checkLog
	view := &editor.State{
		Buffer: editor.NewBuffer(log.Text), ReadOnly: true, NoFolding: true, NoStickyScroll: true, NoIndentGuides: true,
		Font:       selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight),
		LineHeight: float32(a.settings.DiffLineHeight), Label: tr("Log"),
	}
	a.applyCodeEditorPreferences(view)
	view.SoftWrap, view.LineNumbers = true, editor.LineNumbersOn
	st.log, st.view, st.at = log, view, 0
	if st.check.Conclusion != "success" && len(log.Errors) > 0 {
		view.GoTo(editor.Pos{Line: log.Errors[0]})
		return
	}
	view.GoTo(editor.Pos{Line: strings.Count(log.Text, "\n")})
}

// stepCheckLogError goes to the next or the previous line that reports a
// failure, around the ends.
func (a *app) stepCheckLogError(by int) {
	st := &a.changeRequests.checkLog
	if st.view == nil || len(st.log.Errors) == 0 {
		return
	}
	count := len(st.log.Errors)
	st.at = (st.at + by + count) % count
	st.view.GoTo(editor.Pos{Line: st.log.Errors[st.at]})
}

func (a *app) checkLogModal() {
	st := &a.changeRequests.checkLog
	a.actionDialog(func() bool { return st.open }, 1080, "Check log", a.closeCheckLog, func(panel, back ui.Element) {
		panel.Style(s.Height(s.Percent(86)))
		panel.Focusable().AutoFocus()
		check := st.check
		window := ui.Current()
		a.dialogHeaderActions(logIcon, func() {
			ui.Text(check.Name).Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(check.Name)
			mutedNote(check.App + " · " + checkLabel(check))
		}, func() {
			ui.Show(live(func() bool { return st.view != nil && len(st.log.Errors) > 0 }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
					ui.Text(live(func() string { return trf("Error %d of %d", st.at+1, len(st.log.Errors)) })).
						Style(s.TextColor(s.Palette.Danger), smallText(1), s.SingleLine(true))
					flatIconButton("Previous error", "Previous error", chevronUpIcon, 14, 4, nil, func() { a.stepCheckLogError(-1) })
					flatIconButton("Next error", "Next error", chevronDownIcon, 14, 4, nil, func() { a.stepCheckLogError(1) })
				})
			})
			unread := func() bool { return st.view == nil }
			iconButton("Find in the log", "Find in the log", searchIcon, unread, func() {
				if st.view != nil {
					st.view.Find("")
				}
			})
			iconButton("Copy the log", "Copy the log", copyIcon, unread, func() {
				window.WriteClipboard(st.log.Text)
				a.notifyCopy(tr("Copied ")+tr("log"), check.Name)
			})
			iconButton("Read the log again", "Read the log again", refreshIcon, func() bool { return st.loading }, a.readCheckLog)
			if check.URL != "" {
				iconButton("Open check in browser", "Open check in browser", externalLinkIcon, nil, func() { a.openCheckPage(check) })
			}
		}, "Close", a.closeCheckLog)
		type page struct {
			view    *editor.State
			problem string
		}
		ui.DynamicOn(live(func() page { return page{st.view, st.problem} }), func(now page) {
			switch {
			case now.view != nil:
				a.checkLogBody(now.view)
			case now.problem != "":
				a.checkLogMissing(check)
			default:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label(tr("Reading the log…"))
					mutedNote(tr("Reading the log…"))
				})
			}
		})
	})
}

func (a *app) checkLogBody(view *editor.State) {
	log := a.changeRequests.checkLog.log
	window := ui.Current()
	if log.Cut {
		mutedNote(tr("This log is long. Only its end is shown; the browser has all of it."))
	}
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		editor.View(view).Style(s.Width(s.Fill), s.Height(s.Fill))
		ui.Watch(live(window.Theme), func(theme, _ *ui.Theme) {
			view.LineBackgrounds, view.ScrollMarks = nil, nil
			for _, line := range log.Errors {
				view.LineBackgrounds = append(view.LineBackgrounds, editor.LineBackground{First: line, Last: line, Color: theme.Danger.Alpha(0.14)})
				view.ScrollMarks = append(view.ScrollMarks, editor.ScrollMark{Start: line, End: line + 1, Color: theme.Danger})
			}
		})
	})
}

// checkLogMissing says why there is no log and leads to the host's page.
func (a *app) checkLogMissing(check forge.Check) {
	st := &a.changeRequests.checkLog
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(20)).Children(func() {
		ui.Text(tr(st.problem)).Style(s.TextAlign(s.Center))
		if st.reason != "" {
			mutedNote(st.reason).Selectable().Style(s.TextAlign(s.Center))
		}
		if check.URL != "" {
			iconTextButton("Open check in browser", "Open check in browser", externalLinkIcon, true, func() { a.openCheckPage(check) })
		}
	})
}
