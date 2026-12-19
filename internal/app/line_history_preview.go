package app

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// lineHistoryPreviewLimit is the largest file the form shows beside its fields.
const lineHistoryPreviewLimit = 2 << 20

// lineHistoryPreviewFile is the file the File field names exactly, or "".
func (a *app) lineHistoryPreviewFile() string {
	state := &a.lineHistory
	path := strings.TrimPrefix(strings.TrimSpace(state.pathDraft), "./")
	if !state.open || path == "" || !a.code.filesLoaded || !slices.Contains(a.code.files, path) {
		return ""
	}
	return path
}

// lineHistoryPreviewLines is the lines the fields hold now, from 1, or 0 when
// they are not numbers yet.
func (a *app) lineHistoryPreviewLines() (first, last int) {
	state := &a.lineHistory
	first, err := strconv.Atoi(strings.TrimSpace(state.firstDraft))
	if err != nil || first < 1 {
		return 0, 0
	}
	last = first
	if text := strings.TrimSpace(state.lastDraft); text != "" {
		if n, err := strconv.Atoi(text); err == nil && n >= 1 {
			last = n
		}
	}
	if last < first {
		first, last = last, first
	}
	return first, last
}

// lineHistoryPreviewState is the read-only editor of path, read from the
// working tree the first time and kept while the form is open.
func (a *app) lineHistoryPreviewState(path string) *editor.State {
	state := &a.lineHistory
	if state.preview != nil && state.previewPath == path {
		return state.preview
	}
	view := newCodeEditorState(path, nil)
	view.ReadOnly = true
	state.preview, state.previewPath = view, path
	a.applyCodeEditorPreferences(view)
	onDisk := a.workingFilePath(path)
	go func() {
		defer a.recoverBackground()
		content, err := readWorkingFile(onDisk)
		text := ""
		switch {
		case err != nil:
			text = ""
		case len(content) > lineHistoryPreviewLimit:
			text = string(content[:lineHistoryPreviewLimit])
		default:
			text = string(content)
		}
		a.updateChanged(func() bool {
			if state.preview != view {
				return false
			}
			view.Buffer.Reset(text)
			view.Buffer.SetLanguage(editor.LanguageFor(path))
			return true
		})
	}()
	return view
}

// lineHistoryPreview shows the file the form names, with the lines typed in it
// shaded, so what the search is about can be seen. Without a file it says what
// to type.
func (a *app) lineHistoryPreview(prompt string) {
	state := &a.lineHistory
	muted := s.TextColor(s.Palette.TextMuted)
	window := ui.Current()
	ui.DynamicOn(live(a.lineHistoryPreviewFile), func(path string) {
		if path == "" {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(prompt).Style(muted)
			})
			return
		}
		view := a.lineHistoryPreviewState(path)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Text(path).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				badgePill(lockIcon, tr("Read-only"), tr("This only shows the file. To edit it, open it in the Editor."), s.Palette.Accent)
			})
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				editor.View(view).Style(s.Width(s.Fill), s.Height(s.Fill))
				// Selecting code in the preview fills the line fields; typing the
				// fields shades the lines. The first run only reads the caret.
				started := false
				// The lines the selection itself put in the fields: the view is
				// already where they are, so it must not be scrolled to them.
				var fromSelection [2]int
				ui.Watch(live(func() [2]int {
					first, last := editorSelectedLines(view)
					return [2]int{first, last}
				}), func(now, _ [2]int) {
					if !started {
						started = true
						return
					}
					if now[0] > 0 && view.Buffer.Len() > 0 {
						fromSelection = now
						first, last := strconv.Itoa(now[0]), strconv.Itoa(now[1])
						if state.firstDraft != first || state.lastDraft != last {
							state.firstDraft, state.lastDraft = first, last
							// The fields read these strings on a draw, not as signals.
							redraw()
						}
					}
				})
				type shade struct {
					theme       *ui.Theme
					first, last int
					version     uint64
					path        string
				}
				ui.Watch(live(func() shade {
					first, last := a.lineHistoryPreviewLines()
					return shade{window.Theme(), first, last, view.Buffer.Version(), state.previewPath}
				}), func(now, before shade) {
					view.LineBackgrounds = nil
					if now.first == 0 {
						return
					}
					view.LineBackgrounds = []editor.LineBackground{{First: now.first - 1, Last: now.last - 1, Color: now.theme.Accent.Alpha(0.22)}}
					if (now.first != before.first || now.version != before.version) && [2]int{now.first, now.last} != fromSelection {
						view.ScrollTo(now.first - 1)
					}
				})
			})
		})
	})
}
