package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// codeMarkdownEditor keeps the editable preview with its file. The code
// buffer remains the model used by saving, recovery, and language services.
type codeMarkdownEditor struct {
	buffer  *editor.Buffer
	version uint64
	doc     *mdeditor.Document
	source  *richtext.MarkdownSource
	// base is the document's folder on disk, empty for a revision.
	base     string
	mdx      bool
	spelling *markdownSpelling
	// imageWidths finds the widths of the document's small pictures.
	imageWidths atomic.Pointer[func() markdownImageWidths]
	// thumbs is set once a picture of the text was decoded small, and
	// wholeImages while none is to be.
	thumbs, wholeImages bool
	// loaded has the widths the pictures of its HTML were decoded for.
	loadedMu sync.Mutex
	loaded   map[string]int
	// edited is set once the preview changed the file: its undo is its own.
	edited bool
}

// codeMarkdownShown says whether the column of id shows the preview beside a
// Markdown file, and codeMarkdownEditing whether it edits in the preview.
func (a *app) codeMarkdownShown(column int) bool {
	return columnSwitch(a.code.markdownShown, column, a.settings.MarkdownPreview)
}

func (a *app) codeMarkdownEditing(column int) bool {
	return columnSwitch(a.code.markdownEditing, column, a.settings.MarkdownEditing)
}

func (a *app) toggleCodeMarkdown(column int) {
	a.setColumnSwitch(&a.code.markdownShown, &a.settings.MarkdownPreview, column, !a.codeMarkdownShown(column))
}

func (a *app) setCodeMarkdownEditing(column int, on bool) {
	a.setColumnSwitch(&a.code.markdownEditing, &a.settings.MarkdownEditing, column, on)
}

func columnSwitch(columns map[int]bool, column int, saved bool) bool {
	if on, ok := columns[column]; ok {
		return on
	}
	return saved
}

// setColumnSwitch sets a switch of one column, the others staying as they are.
// The choice is saved as what a column opens with.
func (a *app) setColumnSwitch(columns *map[int]bool, saved *bool, column int, on bool) {
	if *columns == nil {
		*columns = map[int]bool{}
	}
	for i := range a.code.columnCount() {
		id := a.code.columnAt(i).id
		(*columns)[id] = columnSwitch(*columns, id, *saved)
	}
	(*columns)[column] = on
	*saved = on
	a.saveSettings()
}

func (a *app) codeMarkdownPreview(document *codeDocument, column int) {
	type shape struct {
		buffer           *editor.Buffer
		canEdit, edit    bool
		size, lineHeight float32
		askMedia         bool // before connecting for one of the web
		failed           string
	}
	failed := ui.NewSignal("")
	ui.DynamicOn(live(func() shape {
		var buffer *editor.Buffer
		if document.state != nil {
			buffer = document.state.Buffer
		}
		canEdit := !document.readOnly && !document.loading && document.blameRevision == ""
		return shape{buffer: buffer, canEdit: canEdit, edit: canEdit && a.codeMarkdownEditing(column),
			size: a.settings.MarkdownFontSize, lineHeight: a.markdownLineHeight(),
			askMedia: a.settings.MarkdownWebMediaOff, failed: failed.Get()}
	}), func(current shape) {
		if current.failed != "" {
			ui.Text(current.failed).Style(s.TextColor(s.Palette.Danger))
			return
		}
		if current.buffer == nil {
			return
		}
		state, err := a.codeMarkdownState(document, current.buffer, column, current.edit)
		if err != nil {
			// Construction is still part of the view: show an error already
			// available here without writing a signal in the view's body.
			ui.Text(safeError(err)).Style(s.TextColor(s.Palette.Danger))
			return
		}
		a.codeMarkdownEditorView(document, column, state, current.canEdit, current.edit, func(err error) {
			delete(document.markdownViews, column)
			document.markdown = nil
			failed.Set(safeError(err))
		})
	})
}

// codeMarkdownState is the preview's editor of buffer in a column, kept with
// its document. Columns have one each: an editor scrolls for one view only.
func (a *app) codeMarkdownState(document *codeDocument, buffer *editor.Buffer, column int, editing bool) (*codeMarkdownEditor, error) {
	if state := document.markdownViews[column]; state != nil && state.buffer == buffer && !(editing && state.thumbs) {
		state.wholeImages = editing
		document.markdown = state
		return state, nil
	}
	// MDX shows its Markdown; the rest of its source stays as code.
	mdx := isMDXDocument(document.path)
	doc := mdeditor.NewDocument("")
	if mdx {
		doc = mdeditor.NewMDXDocument("")
	}
	source, err := richtext.NewMarkdownSourceWithOptions(doc.Rich(), nil, richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true, MDX: mdx})
	if err != nil {
		return nil, err
	}
	state := &codeMarkdownEditor{buffer: buffer, doc: doc, source: source, mdx: mdx, wholeImages: editing}
	state.base = a.markdownBase(document)
	state.doc.SetImageSettings(markdownImageSettingsIn(a.markdownImageSettings(), state.base))
	if err := state.read(); err != nil {
		return nil, err
	}
	if document.markdownViews == nil {
		document.markdownViews = map[int]*codeMarkdownEditor{}
	}
	document.markdownViews[column], document.markdown = state, state
	return state, nil
}

// read gives the preview the buffer's text, keeping the reader's place.
func (m *codeMarkdownEditor) read() error {
	snapshot := m.buffer.Snapshot()
	rich := m.doc.Rich()
	anchor, caret := rich.Selection()
	viewport, shown := rich.ScrollViewport()
	// A source edit starts a new visual undo history. Undo in the preview must
	// never restore a snapshot from before that edit.
	m.source.Raw().Set(snapshot.String())
	if _, err := m.source.Sync(); err != nil {
		return err
	}
	rich.SetSelection(anchor, caret)
	if shown {
		rich.SetScrollAnchor(viewport.Anchor)
	}
	m.version = snapshot.Version()
	m.setImageWidths(snapshot.String())
	m.edited = false
	m.spelling = newMarkdownSpelling(snapshot.String(), m.mdx)
	return nil
}

// write puts what was changed in the preview into the file's buffer.
func (m *codeMarkdownEditor) write() error {
	if m.buffer.Version() != m.version {
		return nil
	}
	changes, err := m.source.Sync()
	if err != nil || !changes.RawChanged {
		return err
	}
	before, after := m.buffer.String(), m.source.Raw().String()
	if after != "" && strings.HasSuffix(before, "\n") && !strings.HasSuffix(after, "\n") {
		// Keep the file's final newline when a visual edit reaches EOF, as one
		// after a footnote's definition does at every edit. The file gets it,
		// not the editor's source: read again, that would start a new undo
		// history, and Undo would stay disabled.
		after += "\n"
	}
	after = markdownWithoutNewEmpties(before, after)
	after = markdownWithoutNewEdgeSpaces(before, after)
	after = m.spelling.keep(m.doc.Rich().Text().Markdown(), after)
	if before != after {
		m.buffer.Edit(markdownBufferEdit(before, after))
		m.version = m.buffer.Version()
		m.setImageWidths(after)
		m.edited = true
		redraw()
	}
	return nil
}

func (a *app) codeMarkdownEditorView(document *codeDocument, column int, state *codeMarkdownEditor, canEdit, editing bool, fail func(error)) {
	if a.markdownImages == nil {
		a.markdownImages = newMarkdownImages()
	}
	images := a.markdownImages
	services := currentServices()
	var view mdeditor.View
	follow := func() {
		if state.buffer.Version() != state.version {
			if err := state.read(); err != nil {
				fail(err)
				return
			}
		}
		images.pump(services, state.doc, state.base, state.textImageWidth)
		if view.Root.Valid() && state.outgrown() {
			// Another folder and back has the editor read its pictures again.
			view.SetImageBase(state.base + "/")
			view.SetImageBase(state.base)
		}
	}
	// A view made anew, as every column's is when one opens or closes, goes
	// back to where the column was reading.
	place, restore := document.markdownPlaces[column]
	ui.AfterFrame(safeEvent0(func() {
		rich := state.doc.Rich()
		viewport, shown := rich.ScrollViewport()
		switch {
		case !shown:
		case restore:
			restore = false
			rich.SetScrollAnchor(place)
			redraw()
		default:
			if document.markdownPlaces == nil {
				document.markdownPlaces = map[int]ui.TextScrollAnchor{}
			}
			document.markdownPlaces[column] = viewport.Anchor
		}
	}))
	type seen struct {
		images  int
		version uint64
	}
	ui.Watch(func() seen {
		// Disk reloads and direct buffer edits also publish through the app.
		// Compare the buffer version so unrelated changes skip the preview.
		trackUI()
		return seen{images.revision.Get(), document.state.Version()}
	}, func(_, _ seen) { follow() })
	preset := mdeditor.Simple
	if editing {
		preset = mdeditor.Notion
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.codeMarkdownToolbar(document, state, column, canEdit, editing)
		a.followMarkdownSpelling(state.doc)
		view = mdeditor.Editor(state.doc, safeMarkdownOptions(mdeditor.Options{
			Preset:  preset,
			Toolbar: &mdeditor.ToolbarOptions{},
			Label:   tr("Markdown preview"),
			// This toolbar is the app's own, which sets the height.
			LineHeight: a.markdownLineHeight(),
			FontSize:   a.markdownFontSize(),
			// The slider in the status bar; the choice is the app's, as the
			// size of text is, for every Markdown file.
			ContentWidth: a.settings.MarkdownContentWidth,
			OnContentWidth: func(percent float32) {
				a.settings.MarkdownContentWidth = percent
				a.saveSettings()
			},
			ReadOnly:    !editing,
			StatusBar:   true,
			Messages:    markdownEditorMessages(),
			ImageBase:   state.base,
			LoadImage:   images.small.load(state.base, state.loadingWidth),
			Media:       markdownMedia(state.base, a.snapshot.Root),
			RemoteMedia: true,
			// The setting has each one wait for a press.
			AskRemoteMedia: a.settings.MarkdownWebMediaOff,
			FullScreen:     a.markdownFullScreen(),
			ImageStore:     a.markdownImageStore(state.base, !editing),
			FileStore:      a.markdownFileStore(state.base, !editing),
			OpenLocalLink:  a.openMarkdownLocalLink(state.base),
			OpenWikiLink:   a.openMarkdownWikiLink(document),
			Completers:     a.markdownCompleters(document, state),
			Spelling:       markdownSpellcheck,
			OnSpelling:     a.setMarkdownSpelling,
			DownloadImage:  a.downloadMarkdownImage(state.base),
			OnImageSettings: func(chosen mdeditor.ImageSettings) {
				a.keepMarkdownImageSettings(chosen, state.base)
			},
			OnChange: func() {
				if err := state.write(); err != nil {
					fail(err)
				}
			},
			OnError: func(err error) {
				a.notify("error", "BlockNote Editor", safeError(err))
			},
		}))
		view.Root.Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	})
}

// markdownEdgeSpaces are a line's last spaces and tabs as the editor writes
// them: as entities, so that they survive a round trip through the preview.
var markdownEdgeSpaces = regexp.MustCompile(`(?m)(?:&#32;|&#9;)+$`)

// markdownWithoutNewEdgeSpaces is what the file gets of the preview's Markdown
// when the user ends a line with a space: the entity is for the editor, which
// keeps the space for the next letter, and the file does not need it, since
// Markdown ignores the spaces at the end of a line. A file that has such
// entities of its own keeps what the editor writes.
func markdownWithoutNewEdgeSpaces(before, after string) string {
	if !strings.Contains(after, "&#") || markdownEdgeSpaces.MatchString(before) {
		return after
	}
	return markdownEdgeSpaces.ReplaceAllString(after, "")
}

// markdownEmptyParagraph is how the editor's Markdown spells an empty paragraph.
const markdownEmptyParagraph = "<p></p>"

// markdownWithoutNewEmpties is what the file gets of the preview's Markdown:
// without the empty paragraphs the file did not have. The editor leaves one
// where the caret waits, below a picture, after the Enter that began a line,
// and <p></p> is the only way to write it: noise in a file that Markdown's
// blank lines already space out. The file's own stay, as long as the blocks
// around them are the same. The preview keeps its empty paragraphs; only the
// file is without them.
func markdownWithoutNewEmpties(before, after string) string {
	if !strings.Contains(after, markdownEmptyParagraph) {
		return after
	}
	trailing := strings.HasSuffix(after, "\n") || strings.HasSuffix(before, "\n")
	// split gives the blocks, apart by blank lines, that are not an empty
	// paragraph, and gaps[k], the empty paragraphs before block k (and after
	// the last one, for k = len(blocks)).
	split := func(text string) (blocks []string, gaps []int) {
		gaps = []int{0}
		text = strings.TrimSuffix(text, "\n")
		if text == "" {
			return nil, gaps
		}
		for _, block := range strings.Split(text, "\n\n") {
			if block == markdownEmptyParagraph {
				gaps[len(gaps)-1]++
				continue
			}
			blocks = append(blocks, block)
			gaps = append(gaps, 0)
		}
		return blocks, gaps
	}
	was, wasGaps := split(before)
	now, nowGaps := split(after)
	prefix := 0
	for prefix < len(was) && prefix < len(now) && was[prefix] == now[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(was)-prefix && suffix < len(now)-prefix && was[len(was)-1-suffix] == now[len(now)-1-suffix] {
		suffix++
	}
	// kept is how many of the empty paragraphs before block k were there
	// before: those at the ends of the text, and those next to a block that is
	// the same as before, if that block had one on the same side.
	kept := func(k int) int {
		switch {
		case k == 0:
			return min(nowGaps[0], wasGaps[0])
		case k == len(now):
			return min(nowGaps[k], wasGaps[len(was)])
		case k <= prefix:
			return min(nowGaps[k], wasGaps[k])
		case k >= len(now)-suffix:
			return min(nowGaps[k], wasGaps[k-len(now)+len(was)])
		}
		return 0
	}
	var out []string
	for k := range nowGaps {
		for range kept(k) {
			out = append(out, markdownEmptyParagraph)
		}
		if k < len(now) {
			out = append(out, now[k])
		}
	}
	text := strings.Join(out, "\n\n")
	if text != "" && trailing {
		text += "\n"
	}
	return text
}

// markdownToolbarIcon is a stroked 24px icon, the style the Markdown editor's
// own toolbar draws with.
func markdownToolbarIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	markdownUndoIcon     = markdownToolbarIcon(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>`)
	markdownRedoIcon     = markdownToolbarIcon(`<path d="m15 14 5-5-5-5"/><path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13"/>`)
	markdownCopyIcon     = markdownToolbarIcon(`<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	markdownSettingsIcon = markdownToolbarIcon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	markdownDownloadIcon = markdownToolbarIcon(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	markdownFileIcon     = markdownToolbarIcon(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M8 13h8"/><path d="M8 17h5"/>`)
	markdownHTMLIcon     = markdownToolbarIcon(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="m10 13-2 2 2 2"/><path d="m14 17 2-2-2-2"/>`)
)

func markdownIconButton(icon *ui.SVG, label string, disabled func() bool, run func()) ui.Element {
	return markdownIconsButton(label, disabled, func(color s.Attr) {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), color)
	}).OnClick(handler(run))
}

// markdownIconsButton is a button of the preview's toolbar with the icons that
// draw draws in color.
func markdownIconsButton(label string, disabled func() bool, draw func(color s.Attr)) ui.Element {
	off := liveBool(disabled)
	button := ui.Button("").KeepFocus().Label(label).Tooltip(label).Disabled(off).
		Style(s.Padding(3, 7), s.MinWidth(28), iconFrame(), classicBevel(true))
	button.Children(func() {
		draw(s.Dynamic(func() s.Attr {
			if off() {
				return s.TextColor(s.Palette.TextMuted.Alpha(0.45))
			}
			return s.TextColor(s.Palette.Text)
		}))
	})
	return button
}

// codeMarkdownExportButton opens the ways to take the document elsewhere: the
// clipboard, a Markdown file and a page of HTML.
func (a *app) codeMarkdownExportButton(document *codeDocument, state *codeMarkdownEditor) {
	window := ui.Current()
	button := markdownIconsButton(tr("Export"), func() bool { return document.loading }, func(color s.Attr) {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(markdownDownloadIcon).Style(s.Width(16), s.Height(16), color)
			ui.Icon(chevronDownIcon).Style(s.Width(11), s.Height(11), color)
		})
	})
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		toolbarMenuItem(m, "Copy", markdownCopyIcon, func() {
			window.WriteClipboardThen(state.buffer.String(), safeEvent(func(err error) {
				if err != nil {
					a.notify("error", "Could not copy Markdown", safeError(err))
				} else {
					a.notifyCopy(tr("Copied Markdown"), "")
				}
				redraw()
			}))
		})
		toolbarMenuItem(m, "Download as Markdown", markdownFileIcon, func() {
			a.downloadCodeMarkdown(document.path, state.buffer.String())
		})
		toolbarMenuItem(m, "Download as HTML", markdownHTMLIcon, func() {
			a.exportCodeMarkdown(document, state)
		})
	}))
	keepStopArrows(button)
}

// codeMarkdownToolbar draws the editor's toolbar icons but exports the code
// buffer, not the editor's normalized Markdown, so Copy and Download keep the
// file's own text, unsaved edits included.
func (a *app) codeMarkdownToolbar(document *codeDocument, state *codeMarkdownEditor, column int, canEdit, editing bool) {
	loading := func() bool { return document.loading }
	history := func(can func() bool) func() bool {
		return func() bool {
			state.doc.Rich().Version()
			return !can()
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 4, 0, 0)).Children(func() {
		ui.Toolbar(func() {
			switch {
			case !canEdit:
			case editing:
				// Back replaces the edit button: the way out of the full-width editor.
				markdownIconButton(markdownFoldIcon, tr("Back to the side-by-side preview"), nil, func() {
					a.setCodeMarkdownEditing(column, false)
				})
				markdownIconButton(markdownUndoIcon, tr("Undo"), history(state.doc.Rich().CanUndo), state.doc.Rich().Undo)
				markdownIconButton(markdownRedoIcon, tr("Redo"), history(state.doc.Rich().CanRedo), state.doc.Rich().Redo)
			default:
				// Read-only shows the file: no undo or redo, just the way to edit.
				markdownIconButton(markdownEditIcon, tr("Edit Markdown preview"), nil, func() {
					a.setCodeMarkdownEditing(column, true)
				}).Tooltip(tr("Edit in the Markdown preview"))
			}
			a.markdownFontSizeControl()
			a.markdownLineHeightControl()
		}).Label(tr("Formatting")).Style(s.Grow(1), s.Width(0), s.MinWidth(0))
		ui.Toolbar(func() {
			a.codeMarkdownExportButton(document, state)
			// The editor builds the dialog; this toolbar is the app's own, so it
			// asks the editor to open it.
			markdownIconButton(markdownSettingsIcon, tr("Markdown preview settings"), loading, state.doc.OpenSettings)
			markdownIconButton(closeIcon, tr("Hide Markdown preview"), nil, func() {
				if a.codeMarkdownShown(column) {
					a.toggleCodeMarkdown(column)
				}
			})
		}).Label(tr("More document actions"))
	})
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border))
}

// The heights of the preview's lines, in tenths of an em.
const (
	markdownLineHeightDefault = 18
	markdownLineHeightMin     = 10
	markdownLineHeightMax     = 30
)

// markdownLineTenths is the height the user chose, in tenths of an em.
func (a *app) markdownLineTenths() int {
	tenths := int(math.Round(float64(a.settings.MarkdownLineHeight) * 10))
	if tenths <= 0 {
		return markdownLineHeightDefault
	}
	return min(max(tenths, markdownLineHeightMin), markdownLineHeightMax)
}

func (a *app) markdownLineHeight() float32 { return float32(a.markdownLineTenths()) / 10 }

func (a *app) setMarkdownLineTenths(tenths int) {
	a.settings.MarkdownLineHeight = float32(min(max(tenths, markdownLineHeightMin), markdownLineHeightMax)) / 10
	a.saveSettings()
}

// markdownLineHeights are the heights, in tenths of an em, that the preview's
// toolbar offers.
var markdownLineHeights = []int{10, 12, 14, 15, 16, markdownLineHeightDefault, 20, 22, 25, markdownLineHeightMax}

func (a *app) markdownLineHeightControl() {
	markdownNumberSelect(tr("Line height"), markdownLineHeights, a.markdownLineTenths,
		func(tenths int) string { return fmt.Sprintf("↕ %.1f", float32(tenths)/10) },
		a.setMarkdownLineTenths)
}

// markdownNumberSelect is a drop-down of the preview's toolbar choosing one of
// choices, ascending. A value kept from before that is not one of them is
// offered beside them.
func markdownNumberSelect(label string, choices []int, value func() int, name func(int) string, choose func(int)) {
	current := func() string {
		trackUI()
		return name(value())
	}
	selected := ui.NewSignal(name(value())).OwnedWrite()
	ui.Watch(current, func(now, _ string) { selected.Set(now) })
	offered := func() []int {
		if v := value(); !slices.Contains(choices, v) {
			all := append(slices.Clone(choices), v)
			slices.Sort(all)
			return all
		}
		return choices
	}
	names := func() []string {
		var names []string
		for _, v := range offered() {
			names = append(names, name(v))
		}
		return names
	}
	selectField(selected, names).Label(label).Tooltip(label).
		Style(s.MinWidth(0), s.Gap(4), s.Padding(3, 7), s.NoShrink(true), classicBevel(false)).
		OnChange(handler(func() {
			for _, v := range offered() {
				if name(v) == selected.Peek() {
					choose(v)
					return
				}
			}
		}))
}

// The sizes of the preview's text.
const (
	markdownFontSizeMin = 10
	markdownFontSizeMax = 32
)

// markdownFontSize is the size the user chose, or the theme's plus one.
func (a *app) markdownFontSize() float32 {
	size := float32(math.Round(float64(a.settings.MarkdownFontSize)))
	if size <= 0 {
		return ui.Untrack(ui.Current().Theme).FontSize + 1
	}
	return min(max(size, markdownFontSizeMin), markdownFontSizeMax)
}

// markdownFontSizes are the sizes that the preview's toolbar offers.
var markdownFontSizes = []int{markdownFontSizeMin, 11, 12, 13, 14, 15, 16, 18, 20, 22, 24, 28, markdownFontSizeMax}

// markdownFontSizeControl is the like of the height of lines for the size of
// the text. Choosing the theme's size follows the theme again.
func (a *app) markdownFontSizeControl() {
	markdownNumberSelect(tr("Font size"), markdownFontSizes,
		func() int { return int(math.Round(float64(a.markdownFontSize()))) },
		func(size int) string { return fmt.Sprintf("Aa %d", size) },
		func(size int) {
			a.settings.MarkdownFontSize = float32(size)
			if float32(size) == ui.Untrack(ui.Current().Theme).FontSize+1 {
				a.settings.MarkdownFontSize = 0
			}
			a.saveSettings()
		})
}

func (a *app) downloadCodeMarkdown(path, markdown string) {
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save Markdown"),
		DefaultPath: filepath.Base(path),
		ButtonLabel: tr("Save"),
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err == nil && target == "" {
			return
		}
		if err == nil {
			err = os.WriteFile(target, []byte(markdown), 0o644)
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save", safeError(err))
				return
			}
			a.notifySaved("Saved Markdown", target)
		})
	}()
}

// markdownBufferEdit retains the common prefix and suffix, keeping the code
// editor's caret, undo stack, and line endings outside the edited range.
func markdownBufferEdit(before, after string) editor.Edit {
	start := 0
	for start < min(len(before), len(after)) && before[start] == after[start] {
		start++
	}
	for start > 0 && ((start < len(before) && !utf8.RuneStart(before[start])) ||
		(start < len(after) && !utf8.RuneStart(after[start]))) {
		start--
	}
	oldEnd, newEnd := len(before), len(after)
	for oldEnd > start && newEnd > start && before[oldEnd-1] == after[newEnd-1] {
		oldEnd--
		newEnd--
	}
	for oldEnd < len(before) && newEnd < len(after) &&
		(!utf8.RuneStart(before[oldEnd]) || !utf8.RuneStart(after[newEnd])) {
		oldEnd++
		newEnd++
	}
	return editor.Edit{Start: start, End: oldEnd, Text: after[start:newEnd]}
}

// markdownImageStore lets images be dropped on the preview of a file that has
// a folder to copy them into.
func (a *app) markdownImageStore(base string, readOnly bool) mdeditor.ImageStore {
	if readOnly || base == "" {
		return nil
	}
	return markdownStoreImages(base, a.notifyMarkdownStored(base))
}

func (a *app) markdownFileStore(base string, readOnly bool) mdeditor.FileStore {
	if readOnly || base == "" {
		return nil
	}
	return markdownStoreFiles(base, a.notifyMarkdownStored(base))
}

// notifyMarkdownStored says where the files added to a document in base went:
// the folder may have been there already, and nothing else shows the copy.
func (a *app) notifyMarkdownStored(base string) markdownStored {
	return func(copied, reused int, dir string) {
		if rel, err := filepath.Rel(base, dir); err == nil && filepath.IsLocal(rel) {
			dir = filepath.ToSlash(rel)
		}
		a.update(func() {
			switch {
			case reused == 0:
				a.notify("success", "Files added", trf("%d copied to %s", copied, dir))
			case copied == 0:
				a.notify("success", "Files added", trf("%d already in %s", reused, dir))
			default:
				a.notify("success", "Files added", trf("%d copied to %s, %d already there", copied, dir, reused))
			}
		})
	}
}

// markdownBase is the folder of the document on this machine, which relative
// links and images are found from. A file of the repository has no diskPath:
// its folder is its place under the root. A remote repository, and a revision
// of a file, have none.
func (a *app) markdownBase(document *codeDocument) string {
	if document.diskPath != "" {
		return filepath.Dir(document.diskPath)
	}
	if a.location.IsRemote() || a.snapshot.Root == "" || document.blameRevision != "" {
		return ""
	}
	return filepath.Dir(a.workingFilePath(document.path))
}

// markdownImageSettings is how files brought into a Markdown file are treated:
// copied beside the document, in "assets", unless the user chose otherwise. A
// file left where it came from would be named by a path that means nothing in
// a repository, to anyone else, or on another machine.
func (a *app) markdownImageSettings() mdeditor.ImageSettings {
	if a.settings.MarkdownImages != nil {
		return *a.settings.MarkdownImages
	}
	return mdeditor.ImageSettings{CopyDropped: true, Folder: "assets", NameByContent: true}
}

// markdownImageSettingsIn is the settings as the editor of a document in the
// folder base has them: the folder in full, so that the settings show where
// the files go.
func markdownImageSettingsIn(settings mdeditor.ImageSettings, base string) mdeditor.ImageSettings {
	if base != "" && settings.Folder != "" && !filepath.IsAbs(settings.Folder) {
		settings.Folder = filepath.Join(base, filepath.FromSlash(settings.Folder))
	}
	return settings
}

// keepMarkdownImageSettings saves what the user chose in the document in base,
// and gives it to the other open documents. A folder under the document's own
// is kept relative to it: the settings are the app's, and mean the same beside
// every other document, in this repository or another.
func (a *app) keepMarkdownImageSettings(chosen mdeditor.ImageSettings, base string) {
	if base != "" && filepath.IsAbs(chosen.Folder) {
		if rel, err := filepath.Rel(base, chosen.Folder); err == nil && filepath.IsLocal(rel) {
			chosen.Folder = filepath.ToSlash(rel)
		}
	}
	a.settings.MarkdownImages = &chosen
	a.saveSettings()
	for _, document := range a.code.documents {
		if document == nil {
			continue
		}
		for _, view := range document.markdownViews {
			view.doc.SetImageSettings(markdownImageSettingsIn(chosen, view.base))
		}
	}
}
