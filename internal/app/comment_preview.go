package app

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// draftEditor is one writing box's block editor. The draft stays Markdown: the
// editor reads it, and writes it back only when the user changes something.
type draftEditor struct {
	doc *mdeditor.Document
	// synced is the draft that doc and the app last agreed on.
	synced string
	images *markdownImages
	// source is what the draft said at first.
	source draftSource
}

func (a *app) draftEditorFor(id, draft string, page func() string) *draftEditor {
	if a.draftEditors == nil {
		a.draftEditors = map[string]*draftEditor{}
	}
	e := a.draftEditors[id]
	if e != nil && e.synced == draft {
		return e
	}
	ctx := context.Background()
	if a.session != nil {
		ctx = a.repositoryWork.Context()
	}
	loader := a.commentImages(ctx, page(), nil)
	images := newMarkdownImages()
	images.fetch = func(_, address string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(loader.ctx, commentImageTimeout)
		defer cancel()
		return loader.read(ctx, address)
	}
	// A new document for a draft the app replaced, as one that was posted:
	// undo does not bring the old text back.
	doc := mdeditor.NewDocument(htmlImagesToMarkdown(draft))
	// Pictures go to the store at once, with no dialog asking for a folder.
	doc.SetImageSettings(mdeditor.ImageSettings{Folder: "upload", CopyDropped: true, AddWithoutAsking: true})
	e = &draftEditor{doc: doc, synced: draft, images: images, source: draftSource{text: draft}}
	a.draftEditors[id] = e
	return e
}

// draftToolbarHeight is what the tabs' row and the frame take of a box.
const draftToolbarHeight = 36

// writingBox is a Markdown draft, written in the block editor or as source.
// write builds the source's input.
func (a *app) writingBox(id string, draft *string, page func() string, height float32, placeholder, label string, autofocus bool, write func() *ui.TextAreaElement) {
	source := func() bool { return a.writingSource }
	tab := func(label string, on func() bool, choose func()) {
		button := navButtonBase().Label(tr(label)).OnClick(handler(choose))
		button.Style(s.Padding(3, 10), cornerRadius(6), s.NoShrink(true), s.Dynamic(func() s.Attr {
			trackUI()
			if on() {
				return s.Of(s.TextColor(s.Palette.Text), s.FontWeight(s.Bold), s.Background(s.Palette.Surface))
			}
			return s.TextColor(s.Palette.TextMuted)
		}), s.Hover(s.TextColor(s.Palette.Text)))
		button.Children(func() { ui.Text(tr(label)).Style(s.SingleLine(true)) })
	}
	// A file that misses the text by a little, on the toolbar or the tabs, is
	// for the draft too. Else the window would open it.
	var take func(paths []string)
	over := ui.NewSignal(false)
	box := ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true), cornerRadius(8), s.When(over.Get, s.Background(s.Palette.Accent.Alpha(0.08))))
	box.OnFileDragOver(safeEvent(over.Set)).OnFileDrop(safeEvent(func(paths []string) {
		over.Set(false)
		if take != nil {
			take(paths)
		}
	}))
	box.Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			tab("Rich text", func() bool { return !source() }, func() { a.writingSource = false })
			tab("Markdown", source, func() { a.writingSource = true })
			ui.Box().Style(s.Grow(1))
			ui.DynamicOn(live(a.uploads), func(kinds repository.UploadKinds) {
				hint := "Paste or drop images and files"
				switch kinds {
				case repository.UploadsNothing:
					return
				case repository.UploadsMedia:
					hint = "Paste or drop images and videos"
				}
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.MinWidth(0))
			})
		})
		ui.DynamicOn(live(source), func(asSource bool) {
			if asSource {
				take = a.sourceTakesFiles(write())
				return
			}
			a.draftBox(id, draft, page, height, placeholder, label, autofocus, &take)
		})
	})
}

// draftBox is the block editor of a draft, with a short toolbar above it. It
// leaves in take what puts files at the caret.
func (a *app) draftBox(id string, draft *string, page func() string, height float32, placeholder, label string, autofocus bool, take *func([]string)) {
	// The app may clear or replace the draft; typing changes it through the
	// editor, which the document already has.
	type shown struct {
		editor *draftEditor
		// server takes the files, those of what repository the draft is for.
		server hostingUploader
		kinds  repository.UploadKinds
	}
	current := func() shown { return shown{a.draftEditorFor(id, *draft, page), a.uploader(), a.uploads()} }
	ui.DynamicOn(live(current), func(now shown) {
		e := now.editor
		if e == nil {
			return
		}
		options := mdeditor.Options{
			Preset:      mdeditor.Simple,
			Toolbar:     &mdeditor.ToolbarOptions{},
			Bubble:      true,
			NoFind:      true,
			Label:       label,
			Placeholder: placeholder,
			FontSize:    a.markdownFontSize(),
			LineHeight:  a.markdownLineHeight(),
			Messages:    markdownEditorMessages(),
			OnChange: func() {
				text := e.source.keep(bareLinks(e.doc.Markdown()))
				text = markdownWithoutNewEmpties(e.synced, markdownWithoutNewEdgeSpaces(e.synced, text))
				if strings.TrimSpace(text) == "" {
					text = ""
				}
				// Other line ends and more blank lines are no change.
				if text == e.synced || slices.Equal(draftBlocks(text), draftBlocks(e.synced)) {
					return
				}
				e.synced, *draft = text, text
				redraw()
			},
		}
		options.Slash = draftSlashItems(markdownEditorMessages())
		// Where the server takes no files, adding one says why.
		a.takeDraftFiles(e.doc, now.server, &options)
		*take = func(paths []string) { a.addDraftPaths(e.doc, now.server, paths) }
		over := ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(max(height, 96)+draftToolbarHeight), s.NoShrink(true), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(8),
			s.When(over.Get, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.08)))).Children(func() {
			a.draftToolbar(e.doc, now.server, now.kinds)
			images, services := e.images, currentServices()
			images.pump(services, e.doc, "", wholeMarkdownPicture)
			ui.Watch(func() int { return images.revision.Get() }, func(_, _ int) { images.pump(services, e.doc, "", wholeMarkdownPicture) })
			// The editor pads its page for a whole window; a box this small
			// takes most of that back, on both sides.
			ui.Column().Style(s.Position(s.Relative), s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				ui.Column().Style(s.Position(s.Absolute), s.Top(-20), s.Left(-14), s.Right(-14), s.Bottom(0)).Children(func() {
					view := mdeditor.Editor(e.doc, safeMarkdownOptions(options))
					view.Root.Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
					// The editor's own frame would be cut off by the box.
					view.Root.OnFileDragOver(safeEvent(over.Set))
					if autofocus {
						view.Text().AutoFocus()
					}
				})
			})
		})
	})
}

// draftSlashItems are the blocks a comment can hold.
func draftSlashItems(m *mdeditor.Messages) []mdeditor.SlashItem {
	var items []mdeditor.SlashItem
	if m != nil {
		items = m.Blocks
	}
	if len(items) == 0 {
		items = mdeditor.DefaultSlashItems()
	}
	var kept []mdeditor.SlashItem
	for _, item := range items {
		// An image needs the upload, which pasting and the toolbar do.
		if item.Kind != mdeditor.SlashImage && item.Kind != mdeditor.SlashContents {
			kept = append(kept, item)
		}
	}
	return kept
}

var (
	draftHeadingIcon = markdownToolbarIcon(`<path d="M6 4v16"/><path d="M18 4v16"/><path d="M6 12h12"/>`)
	draftBoldIcon    = markdownToolbarIcon(`<path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8"/>`)
	draftItalicIcon  = markdownToolbarIcon(`<line x1="19" x2="10" y1="4" y2="4"/><line x1="14" x2="5" y1="20" y2="20"/><line x1="15" x2="9" y1="4" y2="20"/>`)
	draftStrikeIcon  = markdownToolbarIcon(`<path d="M16 4H9a3 3 0 0 0-2.83 4"/><path d="M14 12a4 4 0 0 1 0 8H6"/><line x1="4" x2="20" y1="12" y2="12"/>`)
	draftCodeIcon    = markdownToolbarIcon(`<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>`)
	draftBulletIcon  = markdownToolbarIcon(`<line x1="8" x2="21" y1="6" y2="6"/><line x1="8" x2="21" y1="12" y2="12"/><line x1="8" x2="21" y1="18" y2="18"/><line x1="3" x2="3.01" y1="6" y2="6"/><line x1="3" x2="3.01" y1="12" y2="12"/><line x1="3" x2="3.01" y1="18" y2="18"/>`)
	draftNumberIcon  = markdownToolbarIcon(`<line x1="10" x2="21" y1="6" y2="6"/><line x1="10" x2="21" y1="12" y2="12"/><line x1="10" x2="21" y1="18" y2="18"/><path d="M4 6h1v4"/><path d="M4 10h2"/><path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1"/>`)
	draftTaskIcon    = markdownToolbarIcon(`<path d="m3 17 2 2 4-4"/><path d="m3 7 2 2 4-4"/><path d="M13 6h8"/><path d="M13 12h8"/><path d="M13 18h8"/>`)
	draftQuoteIcon   = markdownToolbarIcon(`<path d="M17 6H3"/><path d="M21 12H8"/><path d="M21 18H8"/><path d="M3 12v6"/>`)
	draftBlockIcon   = markdownToolbarIcon(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="m10 10-2 2 2 2"/><path d="m14 14 2-2-2-2"/>`)
	draftAttachIcon  = markdownToolbarIcon(`<path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/>`)
	draftImageIcon   = markdownToolbarIcon(`<rect width="18" height="18" x="3" y="3" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.09-3.09a2 2 0 0 0-2.82 0L6 21"/>`)
)

// draftToolbar is the formatting a comment uses. "/" in the text and the menu
// over a selection have the rest.
func (a *app) draftToolbar(doc *mdeditor.Document, server hostingUploader, kinds repository.UploadKinds) {
	m := markdownEditorMessages()
	if m == nil {
		english := mdeditor.DefaultMessages()
		m = &english
	}
	rich := doc.Rich()
	button := func(icon *ui.SVG, label string, on func(richtext.Formatting) bool, run func()) {
		b := ui.Button("").KeepFocus().Label(label).Tooltip(label).OnClick(handler(run))
		b.Style(s.Padding(4, 6), s.MinWidth(26), cornerRadius(5), s.BorderWidth(0), s.Background(s.Transparent), s.Hover(s.Background(s.Palette.Surface)))
		if on != nil {
			b.Style(s.When(func() bool { return on(rich.Formatting()) }, s.Background(s.Palette.Accent.Alpha(0.18))))
		}
		b.Children(func() { ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted)) })
	}
	divider := func() { ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 4), s.Background(s.Palette.Border)) }
	formatOn := func(state richtext.FormatState) bool { return state == richtext.FormatOn }
	list := func(kind richtext.ListKind) func(richtext.Formatting) bool {
		return func(f richtext.Formatting) bool { return !f.ParagraphsMixed && f.Paragraph.List == kind }
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(1), s.Padding(3, 6), s.NoShrink(true), s.Wrap(true),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		button(draftHeadingIcon, m.ParagraphStyle, func(f richtext.Formatting) bool { return f.Paragraph.Heading > 0 }, func() {
			if rich.Formatting().Paragraph.Heading > 0 {
				rich.SetHeading(0)
			} else {
				rich.SetHeading(3)
			}
		})
		button(draftBoldIcon, m.Bold, func(f richtext.Formatting) bool { return formatOn(f.Bold) }, rich.ToggleBold)
		button(draftItalicIcon, m.Italic, func(f richtext.Formatting) bool { return formatOn(f.Italic) }, rich.ToggleItalic)
		button(draftStrikeIcon, m.Strikethrough, func(f richtext.Formatting) bool { return formatOn(f.Strikethrough) }, rich.ToggleStrikethrough)
		button(draftCodeIcon, m.InlineCode, func(f richtext.Formatting) bool { return formatOn(f.Code) }, rich.ToggleCode)
		divider()
		button(draftBulletIcon, m.BulletList, list(richtext.Bullets), func() { rich.ToggleList(richtext.Bullets) })
		button(draftNumberIcon, m.NumberedList, list(richtext.Numbers), func() { rich.ToggleList(richtext.Numbers) })
		button(draftTaskIcon, m.TaskList, list(richtext.Tasks), func() { rich.ToggleList(richtext.Tasks) })
		divider()
		button(draftQuoteIcon, m.Blockquote, func(f richtext.Formatting) bool { return f.Paragraph.Quote }, rich.ToggleQuote)
		button(draftBlockIcon, m.CodeBlock, func(f richtext.Formatting) bool { return f.Paragraph.CodeBlock }, rich.ToggleCodeBlock)
		if kinds != repository.UploadsNothing {
			button(draftImageIcon, m.AddImage, nil, func() { a.chooseDraftFiles(doc, server, draftPictureFilter()) })
			button(draftAttachIcon, tr("Attach files"), nil, func() { a.chooseDraftFiles(doc, server, draftFileFilter(kinds)) })
		}
	})
}

func draftPictureFilter() []mygo.FileFilter {
	var extensions []string
	for _, extension := range shownPictures {
		extensions = append(extensions, strings.TrimPrefix(extension, "."))
	}
	return []mygo.FileFilter{{Name: tr("Images"), Extensions: extensions}}
}

// draftFileFilter offers what the server takes: any file, but on GitHub.
func draftFileFilter(kinds repository.UploadKinds) []mygo.FileFilter {
	if kinds == repository.UploadsMedia {
		return []mygo.FileFilter{{Name: tr("Images and videos"), Extensions: repository.MediaExtensions()}}
	}
	return nil
}

// chooseDraftFiles asks for files and puts them at the caret.
func (a *app) chooseDraftFiles(doc *mdeditor.Document, server hostingUploader, filters []mygo.FileFilter) {
	title := tr("Attach files")
	go func() {
		defer a.recoverBackground()
		paths, err := openFiles(mygo.OpenDialogOptions{Title: title, Multiple: true, Filters: filters})
		if err != nil || len(paths) == 0 {
			return
		}
		a.addDraftPaths(doc, server, paths)
	}()
}

// addDraftPaths puts files of this computer at the caret.
func (a *app) addDraftPaths(doc *mdeditor.Document, server hostingUploader, paths []string) {
	go func() {
		defer a.recoverBackground()
		added := a.addToDraft(context.Background(), server, filesAt(paths))
		a.update(func() {
			for _, file := range added {
				insertDraftFile(doc, file)
			}
		})
	}()
}

// openFiles is the system's dialog, a seam for tests.
var openFiles = func(options mygo.OpenDialogOptions) ([]string, error) { return mygo.Dialog.Open(options) }

var selfLink = regexp.MustCompile(`(^|[\s(])\[(https?://[^\s\[\]()<>]+)\]\((https?://[^\s\[\]()<>]+)\)`)

// bareLinks writes an address that is its own link as the address alone, outside
// code: the hosting services show one of a request or a commit by its name.
func bareLinks(text string) string {
	if !strings.Contains(text, "](http") {
		return text
	}
	var out strings.Builder
	bare := func(part string) {
		at := 0
		for _, m := range selfLink.FindAllStringSubmatchIndex(part, -1) {
			address := part[m[4]:m[5]]
			// What follows must not become part of the address.
			ends := m[1] == len(part) || strings.ContainsRune(" \t\n", rune(part[m[1]]))
			if address != part[m[6]:m[7]] || !ends || strings.ContainsAny(address, "*\\") || strings.ContainsRune(".,:;!?'\"_~", rune(address[len(address)-1])) {
				continue
			}
			out.WriteString(part[at:m[4]-1] + address)
			at = m[1]
		}
		out.WriteString(part[at:])
	}
	at := 0
	for _, code := range codeSpans.FindAllStringIndex(text, -1) {
		bare(text[at:code[0]])
		out.WriteString(text[code[0]:code[1]])
		at = code[1]
	}
	bare(text[at:])
	return out.String()
}

// sourceTakesFiles has a Markdown source take pasted and dropped files as the
// block editor does, and write their Markdown at the caret. It returns what does
// that with files dropped beside it.
func (a *app) sourceTakesFiles(field *ui.TextAreaElement) func(paths []string) {
	if field == nil {
		return nil
	}
	add := func(files []mdeditor.ImageFile) {
		server := a.uploader()
		go func() {
			defer a.recoverBackground()
			added := a.addToDraft(context.Background(), server, files)
			if len(added) == 0 {
				return
			}
			a.update(func() {
				var text []string
				for _, file := range added {
					text = append(text, file.markdown())
				}
				from, to := field.TextSelection()
				field.ReplaceText(from, to, strings.Join(text, "\n\n"))
			})
		}()
	}
	window := ui.Current()
	field.OnPaste(safeEventBool(func(text string) bool {
		data := window.Clipboard().Data(transfer.FileList, transfer.URIList, transfer.PNG)
		// Copied files also leave their names as text.
		if paths, err := data.Files(); err == nil && len(paths) > 0 {
			add(filesAt(paths))
			return true
		}
		if strings.TrimSpace(text) != "" {
			return false
		}
		picture, err := data.Read(transfer.PNG)
		if err != nil || len(picture) == 0 {
			return false
		}
		add([]mdeditor.ImageFile{{Name: "image.png", Data: picture}})
		return true
	}))
	drop := func(paths []string) { add(filesAt(paths)) }
	over := ui.NewSignal(false)
	field.OnFileDrop(safeEvent(drop)).OnFileDragOver(safeEvent(over.Set))
	field.Style(s.When(over.Get, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.08))))
	return drop
}
