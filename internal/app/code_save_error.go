package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// failCodeSave records why document was not written, and says so: the strip over
// its text stays until a save works, and the notification is seen from
// anywhere, as when a save of a file in another tab or over SSH fails.
func (a *app) failCodeSave(document *codeDocument, err error) {
	document.saveError = safeError(err)
	a.notifyToast(appToast{
		// Failing again replaces the notification of the last time.
		id: "code-save-failed/" + document.path, kind: "error", title: "Could not save",
		description: codePathLabel(document.path) + "\n" + document.saveProblem(), timeout: 8 * time.Second,
	})
}

// saveProblem is why the last save failed, in the user's language where it is
// known.
func (document *codeDocument) saveProblem() string {
	if document.saveError == errLocalFileModified.Error() {
		return tr("This file changed on disk after it was opened.")
	}
	return document.saveError
}

// codeDocumentProblem is what the strip over a document says.
type codeDocumentProblem struct {
	text   string
	failed bool // a save failed, which can be tried again
}

func (document *codeDocument) problem() codeDocumentProblem {
	switch {
	case document.saveError != "":
		return codeDocumentProblem{tr("Could not save") + ": " + document.saveProblem(), true}
	case document.blameNavigationError != "":
		return codeDocumentProblem{text: document.blameNavigationError}
	}
	return codeDocumentProblem{text: document.branchNotice}
}

// codeDocumentProblemStrip says what is wrong with document on a line of its own
// under the tabs, so that a long message leaves the buttons below where they are.
func (a *app) codeDocumentProblemStrip(document *codeDocument) {
	ui.DynamicOn(live(document.problem), func(problem codeDocumentProblem) {
		if problem.text == "" {
			return
		}
		color := s.Palette.Warning
		if problem.failed {
			color = s.Palette.Danger
		}
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(4, 14),
			s.Background(color.Alpha(0.12))).Children(func() {
			ui.Icon(warningIcon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
			ui.Text(problem.text).Style(s.TextColor(color), smallText(1), s.Shrink(1), s.MinWidth(0),
				s.SingleLine(true), s.Ellipsis("…")).Tooltip(problem.text)
			// Beside the text: the notification is over the right end.
			if problem.failed {
				compactTextButton(navButton(tr("Try again"))).Label(tr("Try again")).Style(s.NoShrink(true)).
					OnClick(handler(func() { a.saveCodeDocument(document) }))
			}
		})
	})
}
